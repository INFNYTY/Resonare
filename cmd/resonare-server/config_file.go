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

type serverFileConfig struct {
	Addr             string `json:"addr,omitempty"`
	Host             string `json:"host,omitempty"`
	PublicBaseURL    string `json:"publicBaseUrl,omitempty"`
	DBDriver         string `json:"dbDriver,omitempty"`
	DSN              string `json:"dsn,omitempty"`
	MediaDir         string `json:"mediaDir,omitempty"`
	TLSCert          string `json:"tlsCert,omitempty"`
	TLSKey           string `json:"tlsKey,omitempty"`
	S3Endpoint       string `json:"s3Endpoint,omitempty"`
	S3PublicEndpoint string `json:"s3PublicEndpoint,omitempty"`
	S3Bucket         string `json:"s3Bucket,omitempty"`
	S3Region         string `json:"s3Region,omitempty"`
	S3AccessKey      string `json:"s3AccessKey,omitempty"`
	S3SecretKey      string `json:"s3SecretKey,omitempty"`
	S3VirtualHost    bool   `json:"s3VirtualHost,omitempty"`
}

type serverSecretsFile struct {
	ServerKeyHex string `json:"serverKey"`
	MasterKeyHex string `json:"masterKey"`
	AdminToken   string `json:"adminToken"`
}

func loadServerFileConfig(path string) (serverFileConfig, error) {
	var cfg serverFileConfig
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

func randomHexBytes(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func ensureServerSecrets(dataDir, envServerKey, envMasterKey, envAdminToken string) (serverSecretsFile, bool, error) {
	if envServerKey != "" && envMasterKey != "" && envAdminToken != "" {
		return serverSecretsFile{
			ServerKeyHex: envServerKey,
			MasterKeyHex: envMasterKey,
			AdminToken:   envAdminToken,
		}, false, nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return serverSecretsFile{}, false, err
	}
	secPath := filepath.Join(dataDir, "server-secrets.json")
	var sec serverSecretsFile
	created := false
	if raw, err := os.ReadFile(secPath); err == nil {
		_ = json.Unmarshal(raw, &sec)
	} else if !errors.Is(err, os.ErrNotExist) {
		return serverSecretsFile{}, false, err
	}
	if envServerKey != "" {
		sec.ServerKeyHex = envServerKey
	} else if strings.TrimSpace(sec.ServerKeyHex) == "" {
		v, err := randomHexBytes(32)
		if err != nil {
			return serverSecretsFile{}, false, err
		}
		sec.ServerKeyHex = v
		created = true
	}
	if envMasterKey != "" {
		sec.MasterKeyHex = envMasterKey
	} else if strings.TrimSpace(sec.MasterKeyHex) == "" {
		v, err := randomHexBytes(32)
		if err != nil {
			return serverSecretsFile{}, false, err
		}
		sec.MasterKeyHex = v
		created = true
	}
	if envAdminToken != "" {
		sec.AdminToken = envAdminToken
	} else if strings.TrimSpace(sec.AdminToken) == "" {
		v, err := randomHexBytes(24)
		if err != nil {
			return serverSecretsFile{}, false, err
		}
		sec.AdminToken = v
		created = true
	}
	if created {
		raw, err := json.MarshalIndent(sec, "", "  ")
		if err != nil {
			return serverSecretsFile{}, false, err
		}
		if err := os.WriteFile(secPath, raw, 0o600); err != nil {
			return serverSecretsFile{}, false, err
		}
	}
	return sec, created, nil
}
