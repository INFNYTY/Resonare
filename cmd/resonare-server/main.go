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

func main() {
	addr := flag.String("addr", server.DefaultListenAddr, "listen address")
	host := flag.String("host", server.DefaultHostServer, "server domain identifier")
	publicBaseURL := flag.String("public-url", os.Getenv("RESONARE_PUBLIC_URL"), "public HTTP base URL for local media tickets")
	dbDriver := flag.String("db-driver", "sqlite", "database driver (sqlite or postgres)")
	dsn := flag.String("dsn", "resonare-server.db", "database DSN or SQLite path")
	mediaDir := flag.String("media-dir", os.Getenv("RESONARE_MEDIA_DIR"), "local media buffer directory")
	adminToken := flag.String("admin-token", os.Getenv("RESONARE_ADMIN_TOKEN"), "admin panel API bearer token")
	printInvite := flag.Int64("print-invite", 0, "create and print an invite code with max uses")
	inviteAddr := flag.String("invite-addr", "", "optional ws/wss URL hint embedded in invite")
	tlsCert := flag.String("tls-cert", "", "TLS certificate path")
	tlsKey := flag.String("tls-key", "", "TLS key path")
	flag.Parse()

	serverSeedHex := os.Getenv("RESONARE_SERVER_KEY")
	masterKeyHex := os.Getenv("RESONARE_MASTER_KEY")
	serverSeed, err := hex.DecodeString(serverSeedHex)
	if err != nil || len(serverSeed) != ed25519.SeedSize {
		log.Fatal("RESONARE_SERVER_KEY must be a 32-byte hex seed")
	}
	masterKey, err := hex.DecodeString(masterKeyHex)
	if err != nil || len(masterKey) != 32 {
		log.Fatal("RESONARE_MASTER_KEY must be a 32-byte hex key")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var st store.Store
	switch *dbDriver {
	case "sqlite":
		st, err = sqlite.Open(ctx, *dsn)
	case "postgres":
		st, err = postgres.Open(ctx, *dsn)
	default:
		log.Fatalf("unsupported db driver: %s", *dbDriver)
	}
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	var mediaStore media.BlobStore
	mediaMode := "none"
	s3Endpoint := os.Getenv("RESONARE_S3_ENDPOINT")
	s3Bucket := os.Getenv("RESONARE_S3_BUCKET")
	if s3Endpoint != "" && s3Bucket != "" {
		mediaStore = media.NewS3Store(media.S3Config{
			Endpoint:       s3Endpoint,
			PublicEndpoint: os.Getenv("RESONARE_S3_PUBLIC_ENDPOINT"),
			Bucket:         s3Bucket,
			Region:         os.Getenv("RESONARE_S3_REGION"),
			AccessKey:      os.Getenv("RESONARE_S3_ACCESS_KEY"),
			SecretKey:      os.Getenv("RESONARE_S3_SECRET_KEY"),
		})
		mediaMode = "s3-direct"
	} else if *mediaDir != "" {
		mediaStore, err = media.NewLocalStore(*mediaDir)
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
		HostServer:      *host,
		PublicBaseURL:   *publicBaseURL,
		ServerPrivKey:   ed25519.NewKeyFromSeed(serverSeed),
		MasterKey:       masterKey,
		Store:           st,
		MediaStore:      mediaStore,
		MediaMode:       mediaMode,
		BufferRetention: bufRet,
		MediaRetention:  mediaRet,
		InitialPolicy:   initialPol,
		AdminToken:      *adminToken,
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
	}

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	log.Printf("resonare-server listening on %s (host=%s, db=%s, media=%s)", *addr, *host, *dbDriver, mediaMode)
	if *tlsCert != "" && *tlsKey != "" {
		err = httpSrv.ListenAndServeTLS(*tlsCert, *tlsKey)
	} else {
		err = httpSrv.ListenAndServe()
	}
	if err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}
