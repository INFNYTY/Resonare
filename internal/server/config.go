package server

import (
	"crypto/ed25519"
	"time"

	"github.com/INFNYTY/resonare/internal/server/hooks"
	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/crypto"
)

type Config struct {
	HostServer              string
	ServerPrivKey           ed25519.PrivateKey
	MasterKey               []byte
	DisableAtRestEncryption bool
	Store                   store.Store
	Hooks                   hooks.Hooks
	Clock                   func() time.Time
	ChallengeTTL            time.Duration
	BufferRetention         time.Duration
	SweepInterval           time.Duration
	SendQueueSize           int
	WriteTimeout            time.Duration
	IdleUnauthTimeout       time.Duration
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
	if c.Clock == nil {
		c.Clock = time.Now
	}
	if c.ChallengeTTL <= 0 {
		c.ChallengeTTL = DefaultChallengeTTL
	}
	if c.BufferRetention <= 0 {
		c.BufferRetention = DefaultBufferRetention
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
