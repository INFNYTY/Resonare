package main

import (
	"context"
	"embed"
	"flag"
	"html"
	"io/fs"
	"log"
	"net/url"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

//go:embed all:webdist
var embeddedWeb embed.FS

func errorPageDataURL(err error) string {
	msg := html.EscapeString(err.Error())
	doc := `<!doctype html><html><head><meta charset="utf-8"><title>Resonare</title><style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font-family:system-ui,sans-serif;background:#0f1117;color:#edf1f7;padding:24px}.box{max-width:480px;border:1px solid #2a3140;background:#171b24;border-radius:16px;padding:24px}h1{margin:0 0 12px;font-size:18px;color:#fa86c4}pre{margin:0;white-space:pre-wrap;word-break:break-word;font-size:13px;color:#cbd5e1;background:#0f1117;padding:12px;border-radius:10px}</style></head><body><div class="box"><h1>Resonare failed to start</h1><pre>` + msg + `</pre></div></body></html>`
	return "data:text/html;charset=utf-8," + url.PathEscape(doc)
}

func main() {
	remoteURL := flag.String("remote-url", os.Getenv("RESONARE_REMOTE_LEAF_URL"), "optional remote resonare-leaf URL")
	dataDir := flag.String("data-dir", os.Getenv("RESONARE_DATA_DIR"), "local data directory")
	_ = flag.CommandLine.Parse(os.Args[1:])

	var mainWin *mygo.Window
	if !requestSingleInstanceLock(func() {
		if mainWin != nil {
			mainWin.Show()
			mainWin.Focus()
		}
	}) {
		return
	}

	webFS, err := fs.Sub(embeddedWeb, "webdist")
	if err != nil {
		log.Fatalf("load webdist: %v", err)
	}

	var cleanup func()
	var tray *mygo.Tray
	defer func() {
		if tray != nil {
			tray.Destroy()
		}
		if cleanup != nil {
			cleanup()
		}
	}()

	paths := resolveAppPaths(*dataDir)

	mygo.App.WhenReady(func() {
		baseURL, isRemote, shellState, stop, startErr := startAppRuntime(context.Background(), *remoteURL, paths, webFS)
		if startErr != nil {
			errOpts := mygo.WindowOptions{
				Title:     "Resonare",
				URL:       errorPageDataURL(startErr),
				Width:     640,
				Height:    420,
				MinWidth:  420,
				MinHeight: 300,
			}
			applyDesktopWindowOptions(&errOpts)
			mainWin = mygo.NewWindow(errOpts)
			shellState.attachWindow(mainWin)
			return
		}
		cleanup = stop
		opts := mygo.WindowOptions{
			Title:     "Resonare",
			URL:       baseURL,
			Width:     1180,
			Height:    760,
			MinWidth:  420,
			MinHeight: 540,
		}
		applyDesktopWindowOptions(&opts)
		mainWin = mygo.NewWindow(opts)
		shellState.attachWindow(mainWin)
		tray = setupDesktopTray(mainWin, isRemote, shellState, func() {
			if mainWin != nil {
				_ = mainWin.Page().LoadURL(strings.TrimRight(baseURL, "/") + remoteSetupPath)
			}
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
