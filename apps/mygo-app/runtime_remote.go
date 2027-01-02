//go:build remote

package main

import (
	"context"
	"io/fs"
)

func startAppRuntime(_ context.Context, remoteURL string, paths appStoragePaths, webFS fs.FS) (string, bool, *shellRuntimeState, func(), error) {
	shellState := newShellRuntimeState("remote", paths, nil)
	urlStr, stop, err := startRemoteProxyServer(remoteURL, paths.remoteConfigPath, webFS, shellState)
	return urlStr, true, shellState, stop, err
}
