//go:build !remote

package main

import (
	"context"
	"io/fs"

	"github.com/INFNYTY/resonare/pkg/leafembed"
)

func startAppRuntime(ctx context.Context, remoteURL, dataDir string, webFS fs.FS) (string, func(), error) {
	if remoteURL != "" {
		return startRemoteProxyServer(remoteURL, "", webFS)
	}
	inst, err := leafembed.Start(ctx, leafembed.Options{
		DataDir:            dataDir,
		WebFS:              webFS,
		EnableLANDiscovery: false,
	})
	if err != nil {
		return "", nil, err
	}
	return inst.URL(), inst.Close, nil
}
