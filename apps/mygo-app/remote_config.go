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

func defaultRemoteConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	return filepath.Join(dir, configDirName, remoteConfigFileName)
}

func loadSavedRemoteURL(path string) string {
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var cfg savedRemoteConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.RemoteURL)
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
