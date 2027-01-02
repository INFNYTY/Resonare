package main

import "time"

const (
	configDirName          = "resonare"
	legacyConfigDirName    = "Resonare"
	portableMarkerFile     = "portable"
	portableDataDirName    = "data"
	remoteConfigFileName   = "remote.json"
	appConfigFileName      = "app.json"
	embeddedPreferredAddr  = "127.0.0.1:41921"
	remotePreferredAddr    = "127.0.0.1:41922"
	remoteSetupPath        = "/_remote/setup"
	remoteConnectPath      = "/_remote/connect"
	remoteConfigPath       = "/_remote/config"
	shellSettingsPath      = "/_shell/settings"
	leafHealthPath         = "/api/health"
	leafRuntimeName        = "resonare-leaf"
	probeTimeout           = 5 * time.Second
	proxyShutdownTimeout   = 2 * time.Second
	proxyReadHeaderTimeout = 10 * time.Second
	wsMaxReadBytes         = 4 * 1024 * 1024
)
