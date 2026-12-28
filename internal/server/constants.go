package server

import (
	"errors"
	"time"
)

const (
	DefaultListenAddr        = ":8443"
	DefaultHostServer        = "localhost"
	DefaultChallengeTTL      = 60 * time.Second
	DefaultBufferRetention   = 7 * 24 * time.Hour
	DefaultMediaRetention    = 24 * time.Hour
	DefaultPendingDMTTL      = 72 * time.Hour
	DefaultSyncOfferTTL      = 15 * time.Minute
	DefaultSweepInterval     = time.Minute
	DefaultSendQueueSize     = 256
	DefaultWriteTimeout      = 10 * time.Second
	DefaultIdleUnauthTimeout = 30 * time.Second
	DefaultInviteTTL         = 24 * time.Hour

	PathWS      = "/ws"
	PathHealthz = "/healthz"

	ChallengeNonceBytes     = 32
	JoinTokenBytes          = 16
	MaxSyncBridgeChunkBytes = 512 * 1024
)

var (
	ErrMissingServerKey = errors.New("server: missing ed25519 server private key")
	ErrMissingMasterKey = errors.New("server: missing at-rest encryption master key")
	ErrMissingStore     = errors.New("server: missing store")
)
