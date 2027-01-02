package server

import (
	"crypto/ed25519"
	"io/fs"
	"strings"
	"time"

	"github.com/INFNYTY/resonare/internal/server/hooks"
	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

type Config struct {
	HostServer              string
	PublicBaseURL           string
	ServerPrivKey           ed25519.PrivateKey
	MasterKey               []byte
	DisableAtRestEncryption bool
	Store                   store.Store
	MediaStore              media.BlobStore
	Hooks                   hooks.Hooks
	Clock                   func() time.Time
	ChallengeTTL            time.Duration
	BufferRetention         time.Duration
	MediaRetention          time.Duration
	PendingDMTTL            time.Duration
	SweepInterval           time.Duration
	SendQueueSize           int
	WriteTimeout            time.Duration
	IdleUnauthTimeout       time.Duration
	AdminToken              string
	AdminUI                 fs.FS
	MediaMode               string
	InitialPolicy           *protocol.ServerPolicyPayload
}

func (c *Config) ValidateAndNormalize() error {
	if len(c.ServerPrivKey) != crypto.Ed25519PrivateKeySize {
		return ErrMissingServerKey
	}
	if !c.DisableAtRestEncryption && len(c.MasterKey) != crypto.AEADKeySize {
		return ErrMissingMasterKey
	}
	if c.Store == nil {
		return ErrMissingStore
	}
	if c.HostServer == "" {
		c.HostServer = DefaultHostServer
	}
	c.HostServer = strings.ToLower(strings.TrimSpace(c.HostServer))
	if c.HostServer == "" {
		c.HostServer = DefaultHostServer
	}
	if c.Clock == nil {
		c.Clock = time.Now
	}
	if c.ChallengeTTL <= 0 {
		c.ChallengeTTL = DefaultChallengeTTL
	}
	if c.BufferRetention <= 0 {
		c.BufferRetention = DefaultBufferRetention
	}
	if c.MediaRetention <= 0 {
		c.MediaRetention = DefaultMediaRetention
	}
	if c.PendingDMTTL <= 0 {
		c.PendingDMTTL = DefaultPendingDMTTL
	}
	if c.SweepInterval <= 0 {
		c.SweepInterval = DefaultSweepInterval
	}
	if c.SendQueueSize <= 0 {
		c.SendQueueSize = DefaultSendQueueSize
	}
	if c.WriteTimeout <= 0 {
		c.WriteTimeout = DefaultWriteTimeout
	}
	if c.IdleUnauthTimeout <= 0 {
		c.IdleUnauthTimeout = DefaultIdleUnauthTimeout
	}
	return nil
}
