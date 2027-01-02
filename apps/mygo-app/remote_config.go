package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type savedRemoteConfig struct {
	RemoteURL string `json:"remoteUrl"`
}

type appShellConfig struct {
	OpenAtLogin bool `json:"openAtLogin"`
	CloseToTray bool `json:"closeToTray"`
}

type appStoragePaths struct {
	rootDir          string
	leafDataDir      string
	remoteConfigPath string
	legacyRemotePath string
	appConfigPath    string
	portable         bool
}

func resolveAppPaths(customDataDir string) appStoragePaths {
	if strings.TrimSpace(customDataDir) != "" {
		abs, err := filepath.Abs(customDataDir)
		if err != nil {
			abs = customDataDir
		}
		return appStoragePaths{
			rootDir:          abs,
			leafDataDir:      filepath.Join(abs, "leaf"),
			remoteConfigPath: filepath.Join(abs, remoteConfigFileName),
			appConfigPath:    filepath.Join(abs, appConfigFileName),
			portable:         true,
		}
	}

	if exePath, err := os.Executable(); err == nil && exePath != "" {
		exeDir := filepath.Dir(exePath)
		marker := filepath.Join(exeDir, portableMarkerFile)
		dataDir := filepath.Join(exeDir, portableDataDirName)
		if _, mErr := os.Stat(marker); mErr == nil {
			return appStoragePaths{
				rootDir:          dataDir,
				leafDataDir:      filepath.Join(dataDir, "leaf"),
				remoteConfigPath: filepath.Join(dataDir, remoteConfigFileName),
				appConfigPath:    filepath.Join(dataDir, appConfigFileName),
				portable:         true,
			}
		}
		if info, dErr := os.Stat(dataDir); dErr == nil && info.IsDir() {
			return appStoragePaths{
				rootDir:          dataDir,
				leafDataDir:      filepath.Join(dataDir, "leaf"),
				remoteConfigPath: filepath.Join(dataDir, remoteConfigFileName),
				appConfigPath:    filepath.Join(dataDir, appConfigFileName),
				portable:         true,
			}
		}
	}

	base, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = "."
	}
	root := filepath.Join(base, configDirName)
	legacyRemote := ""
	if legacyRoot := filepath.Join(base, legacyConfigDirName); legacyRoot != root {
		legacyRemote = filepath.Join(legacyRoot, remoteConfigFileName)
	}
	return appStoragePaths{
		rootDir:          root,
		leafDataDir:      filepath.Join(root, "leaf"),
		remoteConfigPath: filepath.Join(root, remoteConfigFileName),
		legacyRemotePath: legacyRemote,
		appConfigPath:    filepath.Join(root, appConfigFileName),
		portable:         false,
	}
}

func defaultRemoteConfigPath() string {
	return resolveAppPaths("").remoteConfigPath
}

func loadSavedRemoteURL(path string) string {
	if path == "" {
		return ""
	}
	if raw, err := os.ReadFile(path); err == nil {
		var cfg savedRemoteConfig
		if json.Unmarshal(raw, &cfg) == nil {
			return strings.TrimSpace(cfg.RemoteURL)
		}
	}
	if paths := resolveAppPaths(""); paths.legacyRemotePath != "" && paths.remoteConfigPath == path {
		if raw, err := os.ReadFile(paths.legacyRemotePath); err == nil {
			var cfg savedRemoteConfig
			if json.Unmarshal(raw, &cfg) == nil {
				return strings.TrimSpace(cfg.RemoteURL)
			}
		}
	}
	return ""
}

func saveRemoteURL(path, remoteURL string) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(savedRemoteConfig{RemoteURL: remoteURL}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func loadAppShellConfig(path string) appShellConfig {
	cfg := appShellConfig{CloseToTray: true}
	if path == "" {
		return cfg
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	return cfg
}

func saveAppShellConfig(path string, cfg appShellConfig) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
