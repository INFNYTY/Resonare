package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/INFNYTY/resonare-bot-adapter/pkg/adapter"
	"github.com/INFNYTY/resonare-bot-adapter/pkg/leafclient"
)

func main() {
	leafURL := flag.String("leaf-url", "http://127.0.0.1:8080", "Resonare Leaf API URL")
	leafToken := flag.String("leaf-token", os.Getenv("RESONARE_LEAF_TOKEN"), "Optional Leaf bearer token")
	botLeaf := flag.String("bot-leaf", os.Getenv("RESONARE_BOT_LEAF"), "Bot speaking leaf public key hex")
	listen := flag.String("listen", "127.0.0.1:9090", "HTTP bridge listen address")
	webhookURL := flag.String("webhook-url", os.Getenv("RESONARE_WEBHOOK_URL"), "Optional outbound webhook URL")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := leafclient.New(*leafURL, *leafToken)
	rt := adapter.New(client, *botLeaf)
	rt.WebhookURL = *webhookURL

	httpSrv := &http.Server{
		Addr:              *listen,
		Handler:           rt.BridgeHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("resonare-bot-adapter bridge listening on %s -> %s", *listen, *leafURL)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("bridge serve: %v", err)
		}
	}()
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	_ = rt.Run(ctx)
}