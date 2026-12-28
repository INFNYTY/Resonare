package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/INFNYTY/resonare-bot-adapter/pkg/adapter"
	"github.com/INFNYTY/resonare-bot-adapter/pkg/leafclient"
)

func main() {
	leafURL := flag.String("leaf-url", "http://127.0.0.1:8080", "Resonare Leaf API URL")
	leafToken := flag.String("leaf-token", os.Getenv("RESONARE_LEAF_TOKEN"), "Optional Leaf bearer token")
	botLeaf := flag.String("bot-leaf", os.Getenv("RESONARE_BOT_LEAF"), "Archive bot leaf public key hex")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := leafclient.New(*leafURL, *leafToken)
	rt := adapter.New(client, *botLeaf)
	rt.Handlers = append(rt.Handlers, adapter.ArchiveSyncHandler(*botLeaf))

	log.Printf("archive-sync-bot listening on %s (send !sync in channel)", *leafURL)
	_ = rt.Run(ctx)
}