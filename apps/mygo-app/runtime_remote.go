//go:build remote

package main

import (
	"context"
	"io/fs"
)

func startAppRuntime(_ context.Context, remoteURL, _ string, webFS fs.FS) (string, func(), error) {
	return startRemoteProxyServer(remoteURL, defaultRemoteConfigPath(), webFS)
}
