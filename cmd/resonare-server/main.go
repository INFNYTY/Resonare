package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/internal/server/store/postgres"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func envString(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes"
}

func envInt64(key string, fallback int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return n
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	if sec, err := strconv.ParseInt(v, 10, 64); err == nil && sec > 0 {
		return time.Duration(sec) * time.Second
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func main() {
	dataDir := flag.String("data-dir", envString("RESONARE_DATA_DIR", "./server-data"), "server data directory")
	configPath := flag.String("config", envString("RESONARE_CONFIG", ""), "optional server.json config path")
	addr := flag.String("addr", envString("RESONARE_ADDR", ""), "listen address")
	host := flag.String("host", envString("RESONARE_HOST", ""), "server domain identifier")
	publicBaseURL := flag.String("public-url", envString("RESONARE_PUBLIC_URL", ""), "public HTTP base URL for local media tickets")
	dbDriver := flag.String("db-driver", envString("RESONARE_DB_DRIVER", ""), "database driver (sqlite or postgres)")
	dsn := flag.String("dsn", envString("RESONARE_DSN", ""), "database DSN or SQLite path")
	mediaDir := flag.String("media-dir", envString("RESONARE_MEDIA_DIR", ""), "local media buffer directory")
	adminToken := flag.String("admin-token", envString("RESONARE_ADMIN_TOKEN", ""), "admin panel API bearer token")
	printInvite := flag.Int64("print-invite", 0, "create and print an invite code with max uses and exit")
	inviteAddr := flag.String("invite-addr", "", "optional ws/wss URL hint embedded in invite")
	tlsCert := flag.String("tls-cert", envString("RESONARE_TLS_CERT", ""), "TLS certificate path")
	tlsKey := flag.String("tls-key", envString("RESONARE_TLS_KEY", ""), "TLS key path")
	flag.Parse()

	cfgFile := *configPath
	if cfgFile == "" {
		cfgFile = filepath.Join(*dataDir, "server.json")
	}
	fc, err := loadServerFileConfig(cfgFile)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	effectiveAddr := firstNonEmpty(*addr, fc.Addr, server.DefaultListenAddr)
	effectiveHost := strings.ToLower(firstNonEmpty(*host, fc.Host, server.DefaultHostServer))
	effectivePublicURL := firstNonEmpty(*publicBaseURL, fc.PublicBaseURL)
	effectiveDriver := strings.ToLower(firstNonEmpty(*dbDriver, fc.DBDriver, "sqlite"))
	effectiveDSN := firstNonEmpty(*dsn, fc.DSN)
	if effectiveDSN == "" && effectiveDriver == "sqlite" {
		effectiveDSN = filepath.Join(*dataDir, "resonare-server.db")
	}
	effectiveMediaDir := firstNonEmpty(*mediaDir, fc.MediaDir, filepath.Join(*dataDir, "media"))
	effectiveTLSCert := firstNonEmpty(*tlsCert, fc.TLSCert)
	effectiveTLSKey := firstNonEmpty(*tlsKey, fc.TLSKey)
	if (effectiveTLSCert != "") != (effectiveTLSKey != "") {
		log.Fatal("both -tls-cert and -tls-key must be provided together")
	}

	secrets, createdSecrets, err := ensureServerSecrets(
		*dataDir,
		strings.TrimSpace(os.Getenv("RESONARE_SERVER_KEY")),
		strings.TrimSpace(os.Getenv("RESONARE_MASTER_KEY")),
		strings.TrimSpace(*adminToken),
	)
	if err != nil {
		log.Fatalf("init secrets: %v", err)
	}
	if createdSecrets {
		log.Printf("initialized server secrets in %s", filepath.Join(*dataDir, "server-secrets.json"))
		log.Printf("initial admin token: %s", secrets.AdminToken)
	}

	serverSeed, err := hex.DecodeString(secrets.ServerKeyHex)
	if err != nil || len(serverSeed) != ed25519.SeedSize {
		log.Fatal("RESONARE_SERVER_KEY must be a 32-byte hex seed")
	}
	masterKey, err := hex.DecodeString(secrets.MasterKeyHex)
	if err != nil || len(masterKey) != 32 {
		log.Fatal("RESONARE_MASTER_KEY must be a 32-byte hex key")
	}

	if effectiveDriver == "sqlite" && filepath.Dir(effectiveDSN) != "" {
		if err := os.MkdirAll(filepath.Dir(effectiveDSN), 0o700); err != nil {
			log.Fatalf("create db dir: %v", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var st store.Store
	switch effectiveDriver {
	case "sqlite":
		st, err = sqlite.Open(ctx, effectiveDSN)
	case "postgres":
		st, err = postgres.Open(ctx, effectiveDSN)
	default:
		log.Fatalf("unsupported db driver: %s", effectiveDriver)
	}
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	var mediaStore media.BlobStore
	mediaMode := "none"
	s3Endpoint := firstNonEmpty(os.Getenv("RESONARE_S3_ENDPOINT"), fc.S3Endpoint)
	s3Bucket := firstNonEmpty(os.Getenv("RESONARE_S3_BUCKET"), fc.S3Bucket)
	s3AccessKey := firstNonEmpty(os.Getenv("RESONARE_S3_ACCESS_KEY"), fc.S3AccessKey)
	s3SecretKey := firstNonEmpty(os.Getenv("RESONARE_S3_SECRET_KEY"), fc.S3SecretKey)
	if s3Endpoint != "" && s3Bucket != "" {
		if s3AccessKey == "" || s3SecretKey == "" {
			log.Fatal("S3 storage requires both access key and secret key")
		}
		mediaStore = media.NewS3Store(media.S3Config{
			Endpoint:         s3Endpoint,
			PublicEndpoint:   firstNonEmpty(os.Getenv("RESONARE_S3_PUBLIC_ENDPOINT"), fc.S3PublicEndpoint),
			Bucket:           s3Bucket,
			Region:           firstNonEmpty(os.Getenv("RESONARE_S3_REGION"), fc.S3Region),
			AccessKey:        s3AccessKey,
			SecretKey:        s3SecretKey,
			VirtualHostStyle: envBool("RESONARE_S3_VIRTUAL_HOST", fc.S3VirtualHost),
		})
		mediaMode = "s3-direct"
	} else if effectiveMediaDir != "" {
		mediaStore, err = media.NewLocalStore(effectiveMediaDir)
		if err != nil {
			log.Fatalf("open local media store: %v", err)
		}
		mediaMode = "local-http"
	}

	bufRet := envDuration("RESONARE_BUFFER_RETENTION", server.DefaultBufferRetention)
	mediaRet := envDuration("RESONARE_MEDIA_RETENTION", server.DefaultMediaRetention)
	maxMediaMB := envInt64("RESONARE_MAX_MEDIA_MB", server.DefaultMaxMediaBytes/(1024*1024))
	if maxMediaMB <= 0 {
		maxMediaMB = 10
	}

	initialPol := &protocol.ServerPolicyPayload{
		AllowDME2EE:             envBool("RESONARE_ALLOW_DM_E2EE", true),
		RequireBotDeclaration:   envBool("RESONARE_REQUIRE_BOT_DECLARATION", false),
		AllowPublicCreate:       envBool("RESONARE_ALLOW_PUBLIC_CREATE", server.DefaultAllowPublicCreate),
		AllowPrivateCreate:      envBool("RESONARE_ALLOW_PRIVATE_CREATE", server.DefaultAllowPrivateCreate),
		BufferRetentionSec:      int64(bufRet.Seconds()),
		MediaRetentionSec:       int64(mediaRet.Seconds()),
		MaxLeavesPerRoot:        envInt64("RESONARE_MAX_LEAVES_PER_ROOT", server.DefaultMaxLeavesPerRoot),
		MaxChannelsPerRoot:      envInt64("RESONARE_MAX_CHANNELS_PER_ROOT", server.DefaultMaxChannelsPerRoot),
		MaxPersonalPerLeaf:      envInt64("RESONARE_MAX_PERSONAL_PER_LEAF", server.DefaultMaxPersonalPerLeaf),
		MaxMediaBytes:           maxMediaMB * 1024 * 1024,
		MaxChannelCreatePerHour: envInt64("RESONARE_CHANNEL_RATE_PER_HOUR", server.DefaultMaxChannelCreatePerHour),
	}

	srv, err := server.New(server.Config{
		HostServer:      effectiveHost,
		PublicBaseURL:   effectivePublicURL,
		ServerPrivKey:   ed25519.NewKeyFromSeed(serverSeed),
		MasterKey:       masterKey,
		Store:           st,
		MediaStore:      mediaStore,
		MediaMode:       mediaMode,
		BufferRetention: bufRet,
		MediaRetention:  mediaRet,
		InitialPolicy:   initialPol,
		AdminToken:      secrets.AdminToken,
		AdminUI:         embeddedAdminUI(),
	})
	if err != nil {
		log.Fatalf("create server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		log.Fatalf("start server: %v", err)
	}
	defer srv.Close()

	if *printInvite > 0 {
		code, _, err := srv.CreateInvite(ctx, *printInvite, server.DefaultInviteTTL, *inviteAddr)
		if err != nil {
			log.Fatalf("create invite: %v", err)
		}
		fmt.Println(code)
		return
	}

	httpSrv := &http.Server{
		Addr:              effectiveAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	log.Printf("resonare-server listening on %s (host=%s, db=%s, media=%s, data=%s)", effectiveAddr, effectiveHost, effectiveDriver, mediaMode, *dataDir)
	if effectiveTLSCert != "" && effectiveTLSKey != "" {
		err = httpSrv.ListenAndServeTLS(effectiveTLSCert, effectiveTLSKey)
	} else {
		err = httpSrv.ListenAndServe()
	}
	if err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}
