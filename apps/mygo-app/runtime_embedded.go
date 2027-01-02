//go:build !remote

package main

import (
	"context"
	"io/fs"
	"net/http"
	"strings"

	"github.com/INFNYTY/resonare/pkg/leafembed"
)

func startAppRuntime(ctx context.Context, remoteURL string, paths appStoragePaths, webFS fs.FS) (string, bool, *shellRuntimeState, func(), error) {
	if strings.TrimSpace(remoteURL) != "" {
		shellState := newShellRuntimeState("remote", paths, nil)
		urlStr, stop, err := startRemoteProxyServer(remoteURL, paths.remoteConfigPath, webFS, shellState)
		return urlStr, true, shellState, stop, err
	}
	shellState := newShellRuntimeState("embedded", paths, nil)
	shellMux := http.NewServeMux()
	registerShellSettingsRoutes(shellMux, shellState)
	inst, err := leafembed.Start(ctx, leafembed.Options{
		DataDir:            paths.leafDataDir,
		WebFS:              webFS,
		ListenAddr:         embeddedPreferredAddr,
		EnableLANDiscovery: false,
		WrapHandler: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, shellPathPrefix) {
					shellMux.ServeHTTP(w, r)
					return
				}
				next.ServeHTTP(w, r)
			})
		},
	})
	if err != nil {
		return "", false, nil, nil, err
	}
	return inst.URL(), false, shellState, inst.Close, nil
}
