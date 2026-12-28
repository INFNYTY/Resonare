package main

import (
	"context"
	"encoding/hex"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
)

func main() {
	addr := flag.String("addr", leaf.DefaultListenAddr, "Leaf API listen address")
	dataDir := flag.String("data-dir", "./leaf-data", "local data directory")
	passphrase := flag.String("passphrase", "", "vault passphrase (when RESONARE_LEAF_KEY is unset)")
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

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           svc.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	log.Printf("resonare-leaf listening on %s (data=%s)", *addr, *dataDir)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}
