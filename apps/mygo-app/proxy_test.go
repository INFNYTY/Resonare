package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
)

func TestNormalizeRemoteBaseURL(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "192.168.0.16:8099", want: "http://192.168.0.16:8099"},
		{in: "192.168.0.16", want: "http://192.168.0.16"},
		{in: "http://192.168.0.16:8099/", want: "http://192.168.0.16:8099"},
		{in: "https://station.example.com:8443/sub", want: "https://station.example.com:8443"},
		{in: "[::1]:8099", want: "http://[::1]:8099"},
		{in: "", wantErr: true},
		{in: "   ", wantErr: true},
		{in: "ftp://192.168.0.16:8099", wantErr: true},
		{in: "ws://192.168.0.16:8099", wantErr: true},
		{in: "http://", wantErr: true},
	}
	for _, tc := range cases {
		got, err := normalizeRemoteBaseURL(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("normalizeRemoteBaseURL(%q) expected error, got %q", tc.in, got.String())
			}
			continue
		}
		if err != nil {
			t.Fatalf("normalizeRemoteBaseURL(%q) unexpected error: %v", tc.in, err)
		}
		if got.String() != tc.want {
			t.Fatalf("normalizeRemoteBaseURL(%q) = %q, want %q", tc.in, got.String(), tc.want)
		}
	}
}

func newMockLeafServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "runtime": "resonare-leaf"})
			return
		}
		if r.URL.Path == "/api/roots" && r.Method == http.MethodPost {
			origin := r.Header.Get("Origin")
			if origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(u.Host, r.Host) {
					w.WriteHeader(http.StatusForbidden)
					_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "cross-origin request blocked"})
					return
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "origin": origin, "host": r.Host})
			return
		}
		if r.URL.Path == "/api/ws" {
			origin := r.Header.Get("Origin")
			if origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(u.Host, r.Host) {
					w.WriteHeader(http.StatusForbidden)
					return
				}
			}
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
}

func TestRemoteProxyHTTPAndWSAndOriginRewrite(t *testing.T) {
	upstream := newMockLeafServer(t)
	defer upstream.Close()

	bareHostPort := strings.TrimPrefix(upstream.URL, "http://")
	webFS := fstest.MapFS{"index.html": {Data: []byte("<html>ok</html>")}}
	proxyURL, cleanup, err := startRemoteProxyServer(bareHostPort, "", webFS)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer cleanup()

	resp, err := http.Get(proxyURL + "api/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	var health map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&health)
	_ = resp.Body.Close()
	if health["runtime"] != "resonare-leaf" {
		t.Fatalf("unexpected proxied health: %+v", health)
	}

	req, err := http.NewRequest(http.MethodPost, proxyURL+"api/roots", bytes.NewReader([]byte(`{"label":"main"}`)))
	if err != nil {
		t.Fatalf("new post req: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", strings.TrimRight(proxyURL, "/"))
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	postResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post with origin: %v", err)
	}
	defer func() { _ = postResp.Body.Close() }()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on proxied POST with Origin, got %d", postResp.StatusCode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(proxyURL, "http") + "api/ws"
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

func TestRemoteProxySetupRejectsNonResonareAndPersistsValid(t *testing.T) {
	fakeSite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>router admin</html>"))
	}))
	defer fakeSite.Close()

	upstream := newMockLeafServer(t)
	defer upstream.Close()

	cfgPath := filepath.Join(t.TempDir(), "resonare", "remote.json")
	webFS := fstest.MapFS{"index.html": {Data: []byte("<html>ok</html>")}}
	proxyURL, cleanup, err := startRemoteProxyServer("", cfgPath, webFS)
	if err != nil {
		t.Fatalf("start empty proxy: %v", err)
	}

	noRedirect := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := noRedirect.Get(proxyURL)
	if err != nil {
		cleanup()
		t.Fatalf("get root before setup: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != remoteSetupPath {
		cleanup()
		t.Fatalf("expected redirect to %s, got %d %q", remoteSetupPath, resp.StatusCode, resp.Header.Get("Location"))
	}

	badBody, _ := json.Marshal(map[string]string{"remoteUrl": fakeSite.URL})
	badResp, err := http.Post(proxyURL+strings.TrimPrefix(remoteConnectPath, "/"), "application/json", bytes.NewReader(badBody))
	if err != nil {
		cleanup()
		t.Fatalf("post fake connect: %v", err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode == http.StatusOK {
		cleanup()
		t.Fatalf("expected non-resonare target to be rejected")
	}

	bareHostPort := strings.TrimPrefix(upstream.URL, "http://")
	body, _ := json.Marshal(map[string]string{"remoteUrl": bareHostPort})
	connResp, err := http.Post(proxyURL+strings.TrimPrefix(remoteConnectPath, "/"), "application/json", bytes.NewReader(body))
	if err != nil {
		cleanup()
		t.Fatalf("post connect: %v", err)
	}
	var connResult map[string]any
	_ = json.NewDecoder(connResp.Body).Decode(&connResult)
	_ = connResp.Body.Close()
	cleanup()
	if connResp.StatusCode != http.StatusOK || connResult["ok"] != true || connResult["remoteUrl"] != upstream.URL {
		t.Fatalf("unexpected connect result: %d %+v", connResp.StatusCode, connResult)
	}

	reloadedURL, cleanup2, err := startRemoteProxyServer("", cfgPath, webFS)
	if err != nil {
		t.Fatalf("restart proxy from saved config: %v", err)
	}
	defer cleanup2()

	rootResp, err := noRedirect.Get(reloadedURL)
	if err != nil {
		t.Fatalf("get root after reload: %v", err)
	}
	_ = rootResp.Body.Close()
	if rootResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after reload from saved config, got %d", rootResp.StatusCode)
	}
}
