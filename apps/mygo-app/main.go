package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"os"

	"github.com/egoist/mygo"
)

//go:embed all:webdist
var embeddedWeb embed.FS

func main() {
	remoteURL := flag.String("remote-url", os.Getenv("RESONARE_REMOTE_LEAF_URL"), "optional remote resonare-leaf URL")
	dataDir := flag.String("data-dir", os.Getenv("RESONARE_DATA_DIR"), "local embedded leaf data directory")
	flag.Parse()

	webFS, err := fs.Sub(embeddedWeb, "webdist")
	if err != nil {
		log.Fatalf("load webdist: %v", err)
	}

	var cleanup func()
	defer func() {
		if cleanup != nil {
			cleanup()
		}
	}()

	mygo.App.WhenReady(func() {
		url, stop, err := startAppRuntime(context.Background(), *remoteURL, *dataDir, webFS)
		if err != nil {
			log.Fatalf("start resonare runtime: %v", err)
		}
		cleanup = stop
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Resonare",
			URL:       url,
			Width:     1180,
			Height:    760,
			MinWidth:  420,
			MinHeight: 540,
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}