package main

import (
	"context"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func startRemoteProxyServer(remoteBaseURL string, webFS fs.FS) (string, func(), error) {
	target, err := url.Parse(strings.TrimRight(remoteBaseURL, "/"))
	if err != nil {
		return "", nil, err
	}
	rp := httputil.NewSingleHostReverseProxy(target)
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.Host = target.Host
	}
	fileServer := http.FileServer(http.FS(webFS))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ws", func(w http.ResponseWriter, r *http.Request) {
		proxyWebSocket(w, r, target)
	})
	mux.Handle("/api/", rp)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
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
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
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
	upstream.SetReadLimit(4 * 1024 * 1024)
	defer func() { _ = upstream.CloseNow() }()

	client, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	client.SetReadLimit(4 * 1024 * 1024)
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