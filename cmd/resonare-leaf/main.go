package main

import (
	"context"
	"encoding/hex"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
)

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
	addr := flag.String("addr", leaf.DefaultListenAddr, "Leaf API listen address")
	dataDir := flag.String("data-dir", "./leaf-data", "local data directory")
	passphrase := flag.String("passphrase", "", "vault passphrase (when RESONARE_LEAF_KEY is unset)")
	webDir := flag.String("web-dir", os.Getenv("RESONARE_WEB_DIR"), "optional static web client directory")
	lanDiscovery := flag.Bool("lan-discovery", false, "enable privacy-safe LAN thin broadcast discovery")
	lanPort := flag.Int("lan-port", leaf.DefaultLANBroadcastPort, "LAN UDP discovery port")
	flag.Parse()

	var masterKey []byte
	if keyHex := os.Getenv("RESONARE_LEAF_KEY"); keyHex != "" {
		var err error
		masterKey, err = hex.DecodeString(keyHex)
		if err != nil || len(masterKey) != 32 {
			log.Fatal("RESONARE_LEAF_KEY must be a 32-byte hex key")
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	svc, err := leaf.Open(ctx, leaf.Config{
		DataDir:    *dataDir,
		MasterKey:  masterKey,
		Passphrase: *passphrase,
	})
	if err != nil {
		log.Fatalf("open leaf service: %v", err)
	}
	defer svc.Close()

	if *lanDiscovery {
		_, portStr, err := net.SplitHostPort(*addr)
		apiPort := 8080
		if err == nil {
			if p, pErr := strconv.Atoi(portStr); pErr == nil && p > 0 {
				apiPort = p
			}
		}
		if err := svc.StartLANDiscovery(ctx, *lanPort, uint16(apiPort)); err != nil {
			log.Printf("lan discovery disabled: %v", err)
		}
	}

	handler := svc.Handler()
	if *webDir != "" {
		handler = staticWebHandler(*webDir, handler)
	}

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	log.Printf("resonare-leaf listening on %s (data=%s, web=%s)", *addr, *dataDir, *webDir)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}