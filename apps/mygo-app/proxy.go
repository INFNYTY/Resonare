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
	"github.com/egoist/mygo"
)

type shellRuntimeState struct {
	mu          sync.RWMutex
	mode        string
	portable    bool
	dataDir     string
	appCfgPath  string
	closeToTray bool
	openAtLogin bool
	remoteURLFn func() string
	win         *mygo.Window
}

func (s *shellRuntimeState) attachWindow(w *mygo.Window) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.win = w
	s.mu.Unlock()
}

func (s *shellRuntimeState) window() *mygo.Window {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.win
}

func newShellRuntimeState(mode string, paths appStoragePaths, remoteURLFn func() string) *shellRuntimeState {
	cfg := loadAppShellConfig(paths.appConfigPath)
	openLogin := cfg.OpenAtLogin
	if supportsDesktopAutostart {
		openLogin = currentOpenAtLogin() || cfg.OpenAtLogin
	}
	return &shellRuntimeState{
		mode:        mode,
		portable:    paths.portable,
		dataDir:     paths.rootDir,
		appCfgPath:  paths.appConfigPath,
		closeToTray: cfg.CloseToTray,
		openAtLogin: openLogin,
		remoteURLFn: remoteURLFn,
	}
}

func (s *shellRuntimeState) isCloseToTray() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closeToTray
}

func (s *shellRuntimeState) snapshot() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	remoteStr := ""
	if s.remoteURLFn != nil {
		remoteStr = s.remoteURLFn()
	}
	return map[string]any{
		"shell":             true,
		"mode":              s.mode,
		"portable":          s.portable,
		"dataDir":           s.dataDir,
		"remoteUrl":         remoteStr,
		"openAtLogin":       s.openAtLogin,
		"closeToTray":       s.closeToTray,
		"supportsTray":      supportsDesktopTray,
		"supportsAutostart": supportsDesktopAutostart,
		"customTitleBar":    supportsCustomTitleBar,
	}
}

func (s *shellRuntimeState) applyUpdate(openAtLogin *bool, closeToTray *bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if openAtLogin != nil && supportsDesktopAutostart {
		if err := applyOpenAtLogin(*openAtLogin); err != nil {
			return err
		}
		s.openAtLogin = *openAtLogin
	}
	if closeToTray != nil {
		s.closeToTray = *closeToTray
	}
	return saveAppShellConfig(s.appCfgPath, appShellConfig{
		OpenAtLogin: s.openAtLogin,
		CloseToTray: s.closeToTray,
	})
}

func registerShellSettingsRoutes(mux *http.ServeMux, state *shellRuntimeState) {
	mux.HandleFunc("GET "+shellSettingsPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, state.snapshot())
	})
	mux.HandleFunc("PUT "+shellSettingsPath, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OpenAtLogin *bool `json:"openAtLogin"`
			CloseToTray *bool `json:"closeToTray"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request body"})
			return
		}
		if err := state.applyUpdate(req.OpenAtLogin, req.CloseToTray); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, state.snapshot())
	})
	mux.HandleFunc("GET "+shellWindowStatePath, func(w http.ResponseWriter, _ *http.Request) {
		win := state.window()
		if win == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "window unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"maximized":      win.IsMaximized(),
			"customTitleBar": supportsCustomTitleBar,
		})
	})
	mux.HandleFunc("POST "+shellWindowMinimizePath, func(w http.ResponseWriter, _ *http.Request) {
		win := state.window()
		if win == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "window unavailable"})
			return
		}
		win.Minimize()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST "+shellWindowToggleMaximizePath, func(w http.ResponseWriter, _ *http.Request) {
		win := state.window()
		if win == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "window unavailable"})
			return
		}
		next := !win.IsMaximized()
		if next {
			win.Maximize()
		} else {
			win.Unmaximize()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "maximized": next})
	})
	mux.HandleFunc("POST "+shellWindowClosePath, func(w http.ResponseWriter, _ *http.Request) {
		win := state.window()
		if win == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "window unavailable"})
			return
		}
		win.Close()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}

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

func (s *remoteProxyState) currentURLString() string {
	t, _ := s.current()
	if t == nil {
		return ""
	}
	return t.String()
}

func rewriteRefererForTarget(rawRef string, target *url.URL) string {
	u, err := url.Parse(strings.TrimSpace(rawRef))
	if err != nil {
		return target.String() + "/"
	}
	u.Scheme = target.Scheme
	u.Host = target.Host
	return u.String()
}

func buildReverseProxy(target *url.URL) *httputil.ReverseProxy {
	rp := httputil.NewSingleHostReverseProxy(target)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.Host = target.Host
		if req.Header.Get("Origin") != "" {
			req.Header.Set("Origin", target.String())
		}
		if ref := req.Header.Get("Referer"); ref != "" {
			req.Header.Set("Referer", rewriteRefererForTarget(ref, target))
		}
		if req.Header.Get("Sec-Fetch-Site") != "" {
			req.Header.Set("Sec-Fetch-Site", "same-origin")
		}
	}
	rp.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"ok":    false,
			"error": "station unreachable: " + err.Error(),
		})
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
	hc := &http.Client{
		Timeout: probeTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected health status: %d", resp.StatusCode)
	}
	var payload struct {
		OK      bool   `json:"ok"`
		Runtime string `json:"runtime"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 4096)).Decode(&payload); err != nil {
		return errors.New("target is not a Resonare station server (invalid health JSON)")
	}
	if !payload.OK || payload.Runtime != leafRuntimeName {
		return errors.New("target is not a Resonare station server")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func listenPreferredOrRandom(addr string) (net.Listener, error) {
	if addr != "" {
		if ln, err := net.Listen("tcp", addr); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func startRemoteProxyServer(initialRemoteURL, configPath string, webFS fs.FS, shellState ...*shellRuntimeState) (string, func(), error) {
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

	var activeShell *shellRuntimeState
	if len(shellState) > 0 && shellState[0] != nil {
		activeShell = shellState[0]
		activeShell.remoteURLFn = state.currentURLString
	}

	fileServer := http.FileServer(http.FS(webFS))

	mux := http.NewServeMux()
	if activeShell != nil {
		registerShellSettingsRoutes(mux, activeShell)
	}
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
		rel := strings.TrimPrefix(r.URL.Path, "/")
		if rel == "" {
			w.Header().Set("Cache-Control", "no-cache")
			fileServer.ServeHTTP(w, r)
			return
		}
		info, err := fs.Stat(webFS, rel)
		if err != nil || info.IsDir() {
			if strings.HasPrefix(rel, "assets/") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			r.URL.Path = "/"
			w.Header().Set("Cache-Control", "no-cache")
		} else if strings.HasSuffix(rel, ".html") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})

	ln, err := listenPreferredOrRandom(remotePreferredAddr)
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
	hdr := http.Header{}
	hdr.Set("Origin", target.String())
	if auth := r.Header.Get("Authorization"); auth != "" {
		hdr.Set("Authorization", auth)
	}
	dialOpts := &websocket.DialOptions{HTTPHeader: hdr}
	upstream, resp, err := websocket.Dial(ctx, upstreamURL.String(), dialOpts)
	if err != nil {
		status := http.StatusBadGateway
		if resp != nil && resp.StatusCode >= 400 {
			status = resp.StatusCode
		}
		w.WriteHeader(status)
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
  min-height: 100dvh;
  display: flex;
  align-items: safe center;
  justify-content: center;
  overflow-y: auto;
  background: var(--bg);
  color: var(--text);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
  padding: 20px;
}
.card {
  width: 100%;
  max-width: 420px;
  margin: auto 0;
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
.titlebar {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  height: 34px;
  display: none;
  align-items: center;
  justify-content: space-between;
  padding-left: 12px;
  background: transparent;
  user-select: none;
  --app-region: drag;
  -webkit-app-region: drag;
}
.titlebar.active { display: flex; }
.titlebar-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
}
.titlebar-controls {
  display: flex;
  height: 100%;
  --app-region: no-drag;
  -webkit-app-region: no-drag;
}
.win-btn {
  margin: 0;
  width: 42px;
  height: 100%;
  padding: 0;
  border-radius: 0;
  border: 0;
  background: transparent;
  color: var(--text);
  font-size: 13px;
  font-weight: 400;
  display: grid;
  place-items: center;
  cursor: pointer;
}
.win-btn:hover { background: rgba(128, 138, 160, 0.16); }
.win-btn.close:hover { background: var(--danger); color: #fff; }
</style>
</head>
<body>
<div class="titlebar" id="titlebar">
  <span class="titlebar-title">Resonare</span>
  <div class="titlebar-controls">
    <button type="button" class="win-btn" id="win-min" aria-label="Minimize">−</button>
    <button type="button" class="win-btn" id="win-max" aria-label="Maximize">□</button>
    <button type="button" class="win-btn close" id="win-close" aria-label="Close">×</button>
  </div>
</div>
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
    <input id="url" type="text" placeholder="127.0.0.1:8080" autocomplete="url" required />
    <button id="btn" type="submit">测试并连接</button>
  </form>
  <div class="hint" id="hint">支持直接填写 IP:端口 或 域名:端口（如 station.local:8080），省略协议时默认使用 http://。</div>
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
  hint: "Bare host:port (e.g. station.local:8080) is supported and defaults to http://.",
  fail: "Connection failed: "
} : {
  title: "连接电台服务器",
  desc: "请输入局域网或远程电台服务器（resonare-leaf）的地址，连接成功后将自动保存。",
  label: "电台服务器地址",
  btn: "测试并连接",
  connecting: "正在连接...",
  hint: "支持直接填写 IP:端口 或 域名:端口（如 station.local:8080），省略协议时默认使用 http://。",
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

fetch("/_shell/window/state").then(r => r.json()).then(st => {
  if (st && st.ok && st.customTitleBar) {
    document.getElementById("titlebar").classList.add("active");
    const call = (p) => fetch(p, { method: "POST" }).catch(() => {});
    document.getElementById("win-min").addEventListener("click", () => call("/_shell/window/minimize"));
    document.getElementById("win-max").addEventListener("click", () => call("/_shell/window/toggle-maximize"));
    document.getElementById("win-close").addEventListener("click", () => call("/_shell/window/close"));
    document.getElementById("titlebar").addEventListener("dblclick", (e) => {
      if (!e.target.closest("button")) call("/_shell/window/toggle-maximize");
    });
  }
}).catch(() => {});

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
