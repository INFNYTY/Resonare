package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/egoist/mygo"
)

//go:embed all:webdist
var embeddedWeb embed.FS

type healthResponse struct {
	OK      bool   `json:"ok"`
	Runtime string `json:"runtime"`
	TimeMs  int64  `json:"timeMs"`
}

func startLoopbackLeafServer() (string, func(), error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(healthResponse{
			OK:      true,
			Runtime: "mygo-embedded-leaf-poc",
			TimeMs:  time.Now().UnixMilli(),
		})
	})

	mux.HandleFunc("GET /api/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			log.Printf("ws accept: %v", err)
			return
		}
		defer func() { _ = conn.CloseNow() }()

		ctx := r.Context()
		for {
			msgType, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if msgType != websocket.MessageText {
				continue
			}
			var echo map[string]any
			if err := json.Unmarshal(data, &echo); err == nil {
				echo["type"] = "pong"
				echo["serverTimeMs"] = time.Now().UnixMilli()
				if out, err := json.Marshal(echo); err == nil {
					data = out
				}
			}
			if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
				return
			}
		}
	})

	webFS, err := fs.Sub(embeddedWeb, "webdist")
	if err != nil {
		_ = ln.Close()
		return "", nil, err
	}
	mux.Handle("/", http.FileServer(http.FS(webFS)))

	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("leaf loopback server error: %v", err)
		}
	}()

	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	return "http://" + ln.Addr().String() + "/", cleanup, nil
}

func main() {
	url, cleanup, err := startLoopbackLeafServer()
	if err != nil {
		log.Fatalf("start embedded leaf server: %v", err)
	}
	defer cleanup()

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Resonare — Phase 0 PoC",
			URL:       url,
			Width:     960,
			Height:    640,
			MinWidth:  640,
			MinHeight: 480,
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
