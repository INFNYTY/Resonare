package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"

	"github.com/coder/websocket"
)

type remoteProxyState struct {
	mu         sync.RWMutex
	target     *url.URL
	proxy      *httputil.ReverseProxy
	configPath string
}

func (s *remoteProxyState) setTarget(u *url.URL) {
	rp := buildReverseProxy(u)
	s.mu.Lock()
	s.target = u
	s.proxy = rp
	s.mu.Unlock()
}

func (s *remoteProxyState) current() (*url.URL, *httputil.ReverseProxy) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.target, s.proxy
}

func buildReverseProxy(target *url.URL) *httputil.ReverseProxy {
	rp := httputil.NewSingleHostReverseProxy(target)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.Host = target.Host
	}
	return rp
}

func normalizeRemoteBaseURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("station server URL is empty")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "http://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid station server URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q: use http or https", parsed.Scheme)
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return nil, errors.New("invalid station server URL: missing host")
	}
	return &url.URL{
		Scheme: scheme,
		Host:   parsed.Host,
	}, nil
}

func probeStationHealth(ctx context.Context, target *url.URL) error {
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, target.String()+leafHealthPath, nil)
	if err != nil {
		return err
	}
	hc := &http.Client{Timeout: probeTimeout}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected health status: %d", resp.StatusCode)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func startRemoteProxyServer(initialRemoteURL, configPath string, webFS fs.FS) (string, func(), error) {
	state := &remoteProxyState{configPath: configPath}
	if strings.TrimSpace(initialRemoteURL) != "" {
		u, err := normalizeRemoteBaseURL(initialRemoteURL)
		if err != nil {
			return "", nil, err
		}
		state.setTarget(u)
	} else if configPath != "" {
		if saved := loadSavedRemoteURL(configPath); saved != "" {
			if u, err := normalizeRemoteBaseURL(saved); err == nil {
				state.setTarget(u)
			}
		}
	}

	fileServer := http.FileServer(http.FS(webFS))

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+remoteSetupPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(remoteSetupPageHTML))
	})
	mux.HandleFunc("GET "+remoteConfigPath, func(w http.ResponseWriter, _ *http.Request) {
		target, _ := state.current()
		configured := target != nil
		remoteStr := ""
		if configured {
			remoteStr = target.String()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"configured": configured,
			"remoteUrl":  remoteStr,
		})
	})
	mux.HandleFunc("POST "+remoteConnectPath, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RemoteURL string `json:"remoteUrl"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request body"})
			return
		}
		u, err := normalizeRemoteBaseURL(body.RemoteURL)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := probeStationHealth(r.Context(), u); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if state.configPath != "" {
			if err := saveRemoteURL(state.configPath, u.String()); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		state.setTarget(u)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "remoteUrl": u.String()})
	})
	mux.HandleFunc("GET /api/ws", func(w http.ResponseWriter, r *http.Request) {
		target, _ := state.current()
		if target == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxyWebSocket(w, r, target)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		_, rp := state.current()
		if rp == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "station server not configured"})
			return
		}
		rp.ServeHTTP(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		target, _ := state.current()
		if target == nil {
			http.Redirect(w, r, remoteSetupPath, http.StatusFound)
			return
		}
		if r.URL.Path != "/" {
			if _, err := fs.Stat(webFS, strings.TrimPrefix(r.URL.Path, "/")); err != nil {
				r.URL.Path = "/"
			}
		}
		fileServer.ServeHTTP(w, r)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: proxyReadHeaderTimeout,
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), proxyShutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	return "http://" + ln.Addr().String() + "/", cleanup, nil
}

func proxyWebSocket(w http.ResponseWriter, r *http.Request, target *url.URL) {
	scheme := "ws"
	if target.Scheme == "https" {
		scheme = "wss"
	}
	upstreamURL := url.URL{
		Scheme:   scheme,
		Host:     target.Host,
		Path:     r.URL.Path,
		RawQuery: r.URL.RawQuery,
	}
	ctx := r.Context()
	var dialOpts *websocket.DialOptions
	if auth := r.Header.Get("Authorization"); auth != "" {
		hdr := http.Header{}
		hdr.Set("Authorization", auth)
		dialOpts = &websocket.DialOptions{HTTPHeader: hdr}
	}
	upstream, _, err := websocket.Dial(ctx, upstreamURL.String(), dialOpts)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	upstream.SetReadLimit(wsMaxReadBytes)
	defer func() { _ = upstream.CloseNow() }()

	client, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	client.SetReadLimit(wsMaxReadBytes)
	defer func() { _ = client.CloseNow() }()

	done := make(chan struct{}, 2)
	pump := func(src, dst *websocket.Conn) {
		defer func() { done <- struct{}{} }()
		for {
			msgType, data, err := src.Read(ctx)
			if err != nil {
				return
			}
			if err := dst.Write(ctx, msgType, data); err != nil {
				return
			}
		}
	}
	go pump(client, upstream)
	go pump(upstream, client)
	<-done
}

const remoteSetupPageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>Resonare</title>
<style>
:root {
  color-scheme: light dark;
  --bg: #f6f7fa;
  --card: #ffffff;
  --border: #e2e6ef;
  --text: #181c26;
  --muted: #647084;
  --pink: #fa86c4;
  --blue: #87ceeb;
  --danger: #d9465f;
}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #0f1117;
    --card: #171b24;
    --border: #2a3140;
    --text: #edf1f7;
    --muted: #8c99ad;
    --danger: #f87171;
  }
}
* { box-sizing: border-box; }
body {
  margin: 0;
  min-height: 100vh;
  display: grid;
  place-items: center;
  background: var(--bg);
  color: var(--text);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
  padding: 20px;
}
.card {
  width: 100%;
  max-width: 420px;
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 18px;
  padding: 28px;
  box-shadow: 0 18px 42px rgba(0, 0, 0, 0.08);
}
.brand {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 18px;
}
h1 {
  margin: 0;
  font-size: 20px;
  font-weight: 650;
}
p.desc {
  margin: 0 0 18px;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--muted);
}
label {
  display: block;
  font-size: 12.5px;
  color: var(--muted);
  margin-bottom: 6px;
}
input {
  width: 100%;
  padding: 11px 13px;
  border-radius: 10px;
  border: 1px solid var(--border);
  background: transparent;
  color: var(--text);
  font-size: 14px;
  outline: none;
}
input:focus {
  border-color: var(--blue);
  box-shadow: 0 0 0 3px rgba(135, 206, 235, 0.25);
}
button {
  margin-top: 14px;
  width: 100%;
  border: 0;
  border-radius: 10px;
  padding: 11px 16px;
  font-size: 14px;
  font-weight: 600;
  color: #141821;
  background: linear-gradient(120deg, var(--pink), var(--blue));
  cursor: pointer;
}
button:disabled { opacity: 0.6; cursor: wait; }
.hint {
  margin-top: 10px;
  font-size: 12px;
  color: var(--muted);
}
.err {
  margin-top: 12px;
  font-size: 12.5px;
  color: var(--danger);
  min-height: 18px;
  word-break: break-word;
}
</style>
</head>
<body>
<div class="card">
  <div class="brand">
    <svg viewBox="0 0 64 64" width="32" height="32" fill="none" aria-label="Resonare">
      <defs>
        <linearGradient id="g" x1="26" y1="26" x2="38" y2="38" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stop-color="#FA86C4" />
          <stop offset="100%" stop-color="#87CEEB" />
        </linearGradient>
      </defs>
      <path d="M 9.5 36.8 A 23 23 0 0 1 36.8 9.5" stroke="#FA86C4" stroke-width="5" stroke-linecap="round" />
      <path d="M 54.5 27.2 A 23 23 0 0 1 27.2 54.5" stroke="#87CEEB" stroke-width="5" stroke-linecap="round" />
      <path d="M 30.0 18.1 A 14 14 0 0 1 45.9 30.0" stroke="#87CEEB" stroke-width="4.5" stroke-linecap="round" />
      <path d="M 34.0 45.9 A 14 14 0 0 1 18.1 34.0" stroke="#FA86C4" stroke-width="4.5" stroke-linecap="round" />
      <circle cx="32" cy="32" r="5.5" fill="url(#g)" />
    </svg>
    <h1 id="title">连接电台服务器</h1>
  </div>
  <p class="desc" id="desc">请输入局域网或远程电台服务器（resonare-leaf）的地址，连接后将自动保存。</p>
  <form id="form">
    <label for="url" id="label">电台服务器地址</label>
    <input id="url" type="text" placeholder="192.168.0.16:8099" autocomplete="url" required />
    <button id="btn" type="submit">测试并连接</button>
  </form>
  <div class="hint" id="hint">支持直接填写 IP:端口（如 192.168.0.16:8099），省略协议时默认使用 http://。</div>
  <div class="err" id="err"></div>
</div>
<script>
const isEn = !(navigator.language || "").toLowerCase().startsWith("zh");
const dict = isEn ? {
  title: "Connect to Station Server",
  desc: "Enter the address of your LAN or remote Station Server (resonare-leaf). It will be saved after connecting.",
  label: "Station Server Address",
  btn: "Test & Connect",
  connecting: "Connecting...",
  hint: "Bare host:port (e.g. 192.168.0.16:8099) is supported and defaults to http://.",
  fail: "Connection failed: "
} : {
  title: "连接电台服务器",
  desc: "请输入局域网或远程电台服务器（resonare-leaf）的地址，连接成功后将自动保存。",
  label: "电台服务器地址",
  btn: "测试并连接",
  connecting: "正在连接...",
  hint: "支持直接填写 IP:端口（如 192.168.0.16:8099），省略协议时默认使用 http://。",
  fail: "连接失败："
};
document.documentElement.lang = isEn ? "en" : "zh-CN";
document.getElementById("title").textContent = dict.title;
document.getElementById("desc").textContent = dict.desc;
document.getElementById("label").textContent = dict.label;
document.getElementById("btn").textContent = dict.btn;
document.getElementById("hint").textContent = dict.hint;

const input = document.getElementById("url");
const btn = document.getElementById("btn");
const errEl = document.getElementById("err");

fetch("/_remote/config").then(r => r.json()).then(cfg => {
  if (cfg && cfg.remoteUrl) input.value = cfg.remoteUrl;
}).catch(() => {});

document.getElementById("form").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  errEl.textContent = "";
  btn.disabled = true;
  btn.textContent = dict.connecting;
  try {
    const res = await fetch("/_remote/connect", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ remoteUrl: input.value.trim() })
    });
    const data = await res.json();
    if (!res.ok || !data.ok) {
      throw new Error((data && data.error) || ("HTTP " + res.status));
    }
    window.location.href = "/";
  } catch (e) {
    errEl.textContent = dict.fail + (e && e.message ? e.message : String(e));
    btn.disabled = false;
    btn.textContent = dict.btn;
  }
});
</script>
</body>
</html>
`
