package main

import "time"

const (
	configDirName          = "Resonare"
	remoteConfigFileName   = "remote.json"
	remoteSetupPath        = "/_remote/setup"
	remoteConnectPath      = "/_remote/connect"
	remoteConfigPath       = "/_remote/config"
	leafHealthPath         = "/api/health"
	defaultStationHint     = "http://127.0.0.1:8080"
	probeTimeout           = 5 * time.Second
	proxyShutdownTimeout   = 2 * time.Second
	proxyReadHeaderTimeout = 10 * time.Second
	wsMaxReadBytes         = 4 * 1024 * 1024
)
