package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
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

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isLoopbackBindAddr(addr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return false
	}
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func staticWebHandler(webDir string, apiHandler http.Handler) http.Handler {
	absDir, err := filepath.Abs(webDir)
	if err != nil {
		return apiHandler
	}
	fsrv := http.FileServer(http.Dir(absDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		clean := filepath.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		target := filepath.Join(absDir, strings.TrimPrefix(clean, "/"))
		rel, relErr := filepath.Rel(absDir, target)
		if relErr == nil && !strings.HasPrefix(rel, "..") {
			if info, err := os.Stat(target); err == nil && !info.IsDir() {
				fsrv.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(absDir, "index.html"))
	})
}

func main() {
	addr := flag.String("addr", envString("RESONARE_LEAF_ADDR", ""), "Leaf API listen address")
	dataDir := flag.String("data-dir", envString("RESONARE_LEAF_DATA_DIR", "./leaf-data"), "local data directory")
	configPath := flag.String("config", envString("RESONARE_LEAF_CONFIG", ""), "optional station.json config path")
	passphrase := flag.String("passphrase", envString("RESONARE_LEAF_PASSPHRASE", ""), "vault passphrase (prefer RESONARE_LEAF_PASSPHRASE env)")
	webDir := flag.String("web-dir", envString("RESONARE_WEB_DIR", ""), "optional static web client directory")
	lanDiscovery := flag.Bool("lan-discovery", false, "enable privacy-safe LAN thin broadcast discovery")
	lanPort := flag.Int("lan-port", envInt("RESONARE_LEAF_LAN_PORT", 0), "LAN UDP discovery port")
	allowedOrigins := flag.String("allowed-origins", envString("RESONARE_LEAF_ALLOWED_ORIGINS", ""), "comma-separated CORS origins allowed for standalone web clients")
	trustProxy := flag.Bool("trust-proxy", false, "trust X-Forwarded-Host from reverse proxies")
	allowedMediaHosts := flag.String("allowed-media-hosts", envString("RESONARE_LEAF_MEDIA_HOSTS", ""), "comma-separated trusted media/S3 hosts or CIDRs")
	tlsCert := flag.String("tls-cert", envString("RESONARE_LEAF_TLS_CERT", ""), "optional TLS certificate path")
	tlsKey := flag.String("tls-key", envString("RESONARE_LEAF_TLS_KEY", ""), "optional TLS key path")
	caCert := flag.String("ca-cert", envString("RESONARE_LEAF_CA_CERT", ""), "optional custom CA PEM path for relay WSS connections")
	flag.Parse()

	cfgFile := *configPath
	if cfgFile == "" {
		cfgFile = filepath.Join(*dataDir, "station.json")
	}
	fc, err := loadStationFileConfig(cfgFile)
	if err != nil {
		log.Fatalf("load station config: %v", err)
	}

	effectiveAddr := firstNonEmpty(*addr, fc.Addr, leaf.DefaultListenAddr)
	effectiveWebDir := firstNonEmpty(*webDir, fc.WebDir)
	effectiveLAN := *lanDiscovery || envBool("RESONARE_LEAF_LAN_DISCOVERY", fc.LANDiscovery)
	effectiveLANPort := *lanPort
	if effectiveLANPort <= 0 {
		effectiveLANPort = fc.LANPort
	}
	if effectiveLANPort <= 0 {
		effectiveLANPort = leaf.DefaultLANBroadcastPort
	}
	effectiveOrigins := fc.AllowedOrigins
	if *allowedOrigins != "" {
		effectiveOrigins = splitCSV(*allowedOrigins)
	}
	effectiveTrustProxy := *trustProxy || envBool("RESONARE_LEAF_TRUST_PROXY", fc.TrustProxy)
	effectiveMediaHosts := fc.AllowedMediaHosts
	if *allowedMediaHosts != "" {
		effectiveMediaHosts = splitCSV(*allowedMediaHosts)
	}
	effectiveTLSCert := firstNonEmpty(*tlsCert, fc.TLSCert)
	effectiveTLSKey := firstNonEmpty(*tlsKey, fc.TLSKey)
	if (effectiveTLSCert != "") != (effectiveTLSKey != "") {
		log.Fatal("both -tls-cert and -tls-key must be provided together")
	}
	effectiveCACert := firstNonEmpty(*caCert, fc.CACert)

	var customCAPEM []byte
	if effectiveCACert != "" {
		customCAPEM, err = os.ReadFile(effectiveCACert)
		if err != nil {
			log.Fatalf("read ca-cert: %v", err)
		}
	}

	var masterKey []byte
	if keyHex := os.Getenv("RESONARE_LEAF_KEY"); keyHex != "" {
		masterKey, err = decodeHexKey32(keyHex)
		if err != nil {
			log.Fatal(err)
		}
	} else if *passphrase == "" {
		var created bool
		masterKey, created, err = loadOrCreateLeafVaultKey(*dataDir)
		if err != nil {
			log.Fatalf("init vault key: %v", err)
		}
		if created {
			log.Printf("initialized station vault key in %s", filepath.Join(*dataDir, "vault.key"))
		}
	}

	if _, statErr := os.Stat(cfgFile); os.IsNotExist(statErr) {
		_ = saveStationFileConfig(cfgFile, stationFileConfig{
			Addr:              effectiveAddr,
			WebDir:            effectiveWebDir,
			LANDiscovery:      effectiveLAN,
			LANPort:           effectiveLANPort,
			AllowedOrigins:    effectiveOrigins,
			TrustProxy:        effectiveTrustProxy,
			AllowedMediaHosts: effectiveMediaHosts,
			TLSCert:           effectiveTLSCert,
			TLSKey:            effectiveTLSKey,
			CACert:            effectiveCACert,
		})
	}

	var cfgMu sync.Mutex
	persistedCfg := stationFileConfig{
		Addr:              effectiveAddr,
		WebDir:            effectiveWebDir,
		LANDiscovery:      effectiveLAN,
		LANPort:           effectiveLANPort,
		AllowedOrigins:    effectiveOrigins,
		TrustProxy:        effectiveTrustProxy,
		AllowedMediaHosts: effectiveMediaHosts,
		TLSCert:           effectiveTLSCert,
		TLSKey:            effectiveTLSKey,
		CACert:            effectiveCACert,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	svc, err := leaf.Open(ctx, leaf.Config{
		DataDir:           *dataDir,
		MasterKey:         masterKey,
		Passphrase:        *passphrase,
		AllowedOrigins:    effectiveOrigins,
		TrustProxy:        effectiveTrustProxy,
		AllowedMediaHosts: effectiveMediaHosts,
		CustomCAPEM:       customCAPEM,
		StationConfigPath: cfgFile,
		OnStationConfigSet: func(view leaf.StationRuntimeConfig) error {
			cfgMu.Lock()
			defer cfgMu.Unlock()
			persistedCfg.AllowedOrigins = view.AllowedOrigins
			persistedCfg.TrustProxy = view.TrustProxy
			persistedCfg.AllowedMediaHosts = view.AllowedMediaHosts
			return saveStationFileConfig(cfgFile, persistedCfg)
		},
	})
	if err != nil {
		log.Fatalf("open leaf service: %v", err)
	}
	defer svc.Close()

	if adminUser, adminPass := strings.TrimSpace(os.Getenv("RESONARE_LEAF_ADMIN_USER")), os.Getenv("RESONARE_LEAF_ADMIN_PASS"); adminUser != "" && adminPass != "" {
		if enabled, aErr := svc.AuthEnabled(ctx); aErr == nil && !enabled {
			if _, sErr := svc.SetupAdminUser(ctx, adminUser, adminPass); sErr != nil {
				log.Printf("bootstrap admin skipped: %v", sErr)
			} else {
				log.Printf("bootstrapped initial admin user: %s", adminUser)
			}
		}
	}

	if effectiveLAN {
		if isLoopbackBindAddr(effectiveAddr) {
			log.Printf("lan discovery skipped: listening on loopback address %s (bind 0.0.0.0:<port> to enable LAN broadcast)", effectiveAddr)
		} else {
			_, portStr, splitErr := net.SplitHostPort(effectiveAddr)
			apiPort := 8080
			if splitErr == nil {
				if p, pErr := strconv.Atoi(portStr); pErr == nil && p > 0 {
					apiPort = p
				}
			}
			if err := svc.StartLANDiscovery(ctx, effectiveLANPort, uint16(apiPort)); err != nil {
				log.Printf("lan discovery disabled: %v", err)
			}
		}
	}

	handler := svc.Handler()
	if effectiveWebDir != "" {
		handler = staticWebHandler(effectiveWebDir, handler)
	}

	httpSrv := &http.Server{
		Addr:              effectiveAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	scheme := "http"
	if effectiveTLSCert != "" && effectiveTLSKey != "" {
		scheme = "https"
	}
	log.Printf("resonare-leaf listening on %s://%s (data=%s, config=%s, web=%s)", scheme, effectiveAddr, *dataDir, cfgFile, effectiveWebDir)
	if effectiveTLSCert != "" && effectiveTLSKey != "" {
		err = httpSrv.ListenAndServeTLS(effectiveTLSCert, effectiveTLSKey)
	} else {
		err = httpSrv.ListenAndServe()
	}
	if err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}
