package leafembed

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/pkg/crypto"
)

const DefaultEmbeddedListenAddr = "127.0.0.1:41921"

type Options struct {
	DataDir            string
	WebFS              fs.FS
	ListenAddr         string
	Passphrase         string
	EnableLANDiscovery bool
	LANDiscoveryPort   int
	WrapHandler        func(http.Handler) http.Handler
}

type Instance struct {
	svc     *leaf.Service
	httpSrv *http.Server
	url     string
	dataDir string
}

func loadOrCreateMasterKey(dataDir string) ([]byte, error) {
	if envHex := os.Getenv("RESONARE_LEAF_KEY"); envHex != "" {
		raw, err := hex.DecodeString(envHex)
		if err != nil || len(raw) != 32 {
			return nil, errors.New("leafembed: RESONARE_LEAF_KEY must be a 32-byte hex key")
		}
		return raw, nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dataDir, "vault.key")
	if raw, err := os.ReadFile(keyPath); err == nil && len(raw) == 32 {
		return raw, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func wrapWithWebFS(webFS fs.FS, apiHandler http.Handler) http.Handler {
	if webFS == nil {
		return apiHandler
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}
		rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if rel == "" {
			rel = "index.html"
		}
		if info, err := fs.Stat(webFS, rel); err != nil || info.IsDir() {
			if strings.HasPrefix(rel, "assets/") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			rel = "index.html"
		}
		data, err := fs.ReadFile(webFS, rel)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch {
		case strings.HasSuffix(rel, ".html"):
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case strings.HasSuffix(rel, ".js"):
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		case strings.HasSuffix(rel, ".css"):
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		case strings.HasSuffix(rel, ".svg"):
			w.Header().Set("Content-Type", "image/svg+xml")
		case strings.HasSuffix(rel, ".png"):
			w.Header().Set("Content-Type", "image/png")
		case strings.HasSuffix(rel, ".webp"):
			w.Header().Set("Content-Type", "image/webp")
		case strings.HasSuffix(rel, ".woff2"):
			w.Header().Set("Content-Type", "font/woff2")
		case strings.HasSuffix(rel, ".wasm"):
			w.Header().Set("Content-Type", "application/wasm")
		case strings.HasSuffix(rel, ".json"):
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})
}

func listenPreferredOrRandom(addr string) (net.Listener, error) {
	if addr != "" {
		if ln, err := net.Listen("tcp", addr); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func Start(ctx context.Context, opts Options) (*Instance, error) {
	if opts.DataDir == "" {
		home, err := os.UserConfigDir()
		if err != nil || strings.TrimSpace(home) == "" {
			home = "."
		}
		opts.DataDir = filepath.Join(home, "resonare", "leaf")
	}

	var masterKey []byte
	var err error
	if opts.Passphrase == "" {
		masterKey, err = loadOrCreateMasterKey(opts.DataDir)
		if err != nil {
			return nil, err
		}
	}

	svc, err := leaf.Open(ctx, leaf.Config{
		DataDir:    opts.DataDir,
		MasterKey:  masterKey,
		Passphrase: opts.Passphrase,
		Embedded:   true,
	})
	crypto.Zeroize(masterKey)
	if err != nil {
		return nil, err
	}

	preferredAddr := opts.ListenAddr
	if preferredAddr == "" {
		preferredAddr = DefaultEmbeddedListenAddr
	}
	ln, err := listenPreferredOrRandom(preferredAddr)
	if err != nil {
		svc.Close()
		return nil, err
	}

	if opts.EnableLANDiscovery {
		tcpAddr, _ := ln.Addr().(*net.TCPAddr)
		if tcpAddr != nil && tcpAddr.Port > 0 {
			_ = svc.StartLANDiscovery(ctx, opts.LANDiscoveryPort, uint16(tcpAddr.Port))
		}
	}

	handler := wrapWithWebFS(opts.WebFS, svc.Handler())
	if opts.WrapHandler != nil {
		handler = opts.WrapHandler(handler)
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()

	return &Instance{
		svc:     svc,
		httpSrv: srv,
		url:     "http://" + ln.Addr().String() + "/",
		dataDir: opts.DataDir,
	}, nil
}

func (i *Instance) URL() string {
	return i.url
}

func (i *Instance) DataDir() string {
	return i.dataDir
}

func (i *Instance) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = i.httpSrv.Shutdown(ctx)
	i.svc.Close()
}
