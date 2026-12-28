//go:build remote

package main

import (
	"context"
	"errors"
	"io/fs"
)

func startAppRuntime(_ context.Context, remoteURL, _ string, webFS fs.FS) (string, func(), error) {
	if remoteURL == "" {
		return "", nil, errors.New("remote mode requires -remote-url or RESONARE_REMOTE_LEAF_URL")
	}
	return startRemoteProxyServer(remoteURL, webFS)
}