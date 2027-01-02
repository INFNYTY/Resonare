package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type stationFileConfig struct {
	Addr              string   `json:"addr,omitempty"`
	WebDir            string   `json:"webDir,omitempty"`
	LANDiscovery      bool     `json:"lanDiscovery,omitempty"`
	LANPort           int      `json:"lanPort,omitempty"`
	AllowedOrigins    []string `json:"allowedOrigins,omitempty"`
	TrustProxy        bool     `json:"trustProxy,omitempty"`
	AllowedMediaHosts []string `json:"allowedMediaHosts,omitempty"`
	TLSCert           string   `json:"tlsCert,omitempty"`
	TLSKey            string   `json:"tlsKey,omitempty"`
	CACert            string   `json:"caCert,omitempty"`
}

func loadStationFileConfig(path string) (stationFileConfig, error) {
	var cfg stationFileConfig
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, nil
}

func saveStationFileConfig(path string, cfg stationFileConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func loadOrCreateLeafVaultKey(dataDir string) ([]byte, bool, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, false, err
	}
	keyPath := filepath.Join(dataDir, "vault.key")
	if raw, err := os.ReadFile(keyPath); err == nil && len(raw) == 32 {
		return raw, false, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, false, err
	}
	if err := os.WriteFile(keyPath, key, 0o600); err != nil {
		return nil, false, err
	}
	return key, true, nil
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func decodeHexKey32(raw string) ([]byte, error) {
	b, err := hex.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(b) != 32 {
		return nil, errors.New("RESONARE_LEAF_KEY must be a 32-byte hex key")
	}
	return b, nil
}
