package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
)

func TestRemoteProxyHTTPAndWS(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "runtime": "mock-leaf"})
			return
		}
		if r.URL.Path == "/api/ws" {
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = ws.CloseNow() }()
			mt, data, err := ws.Read(r.Context())
			if err != nil {
				return
			}
			_ = ws.Write(r.Context(), mt, data)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()

	webFS := fstest.MapFS{"index.html": {Data: []byte("<html>ok</html>")}}
	url, cleanup, err := startRemoteProxyServer(upstream.URL, webFS)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer cleanup()

	resp, err := http.Get(url + "api/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	var health map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&health)
	_ = resp.Body.Close()
	if health["runtime"] != "mock-leaf" {
		t.Fatalf("unexpected proxied health: %+v", health)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(url, "http") + "api/ws"
	ws, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial proxied ws: %v", err)
	}
	defer func() { _ = ws.CloseNow() }()
	if err := ws.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatalf("ws write: %v", err)
	}
	_, msg, err := ws.Read(ctx)
	if err != nil || string(msg) != `{"type":"ping"}` {
		t.Fatalf("unexpected ws echo: %q (%v)", string(msg), err)
	}
}