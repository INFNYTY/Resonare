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
	WSPingInterval           = 25 * time.Second
	WSPongTimeout            = 10 * time.Second

	DefaultAllowPublicCreate       = true
	DefaultAllowPrivateCreate      = true
	DefaultMaxLeavesPerRoot        = int64(8)
	DefaultMaxChannelsPerRoot      = int64(10)
	DefaultMaxPersonalPerLeaf      = int64(1)
	DefaultMaxMediaBytes           = int64(10 * 1024 * 1024)
	DefaultMaxChannelCreatePerHour = int64(10)
	MediaTicketTTL                 = 5 * time.Minute
	MediaTicketHKDFInfo            = "resonare-media-ticket-v1"
	MediaUploadPending             = "pending"
	MediaUploadCommitted           = "committed"
	MaxInlineMediaBytes            = 2 * 1024 * 1024
	DefaultSyncLimit               = 200
	MaxSyncLimit                   = 500
	MaxSyncOffersPerRoot           = 8
	DefaultMaxAdminBodyBytes       = int64(64 * 1024)
	MaxInviteTTLHours              = int64(87600)
	AdminAuthMaxFailures           = 10
	AdminAuthWindow                = time.Minute

	PathWS        = "/ws"
	PathHealthz   = "/healthz"
	PathMediaBlob = "/media/blob"

	PathAdminPrefix          = "/admin"
	PathAdminAPIStatus       = "/admin/api/status"
	PathAdminAPIPolicy       = "/admin/api/policy"
	PathAdminAPIInvites      = "/admin/api/invites"
	PathAdminAPIInvitesRevoke = "/admin/api/invites/revoke"
	PathAdminAPIIdentities   = "/admin/api/identities"
	PathAdminAPIRootsRevoke  = "/admin/api/roots/revoke"
	PathAdminAPIChannels     = "/admin/api/channels"
	PathAdminAPIAudit        = "/admin/api/audit"
	PathAdminAPISweep        = "/admin/api/sweep"

	HeaderAdminToken     = "X-Resonare-Admin-Token"
	DefaultAuditLogLimit = 100

	ChallengeNonceBytes     = 32
	JoinTokenBytes          = 16
	MaxSyncBridgeChunkBytes = 512 * 1024
)

var (
	ErrMissingServerKey = errors.New("server: missing ed25519 server private key")
	ErrMissingMasterKey = errors.New("server: missing at-rest encryption master key")
	ErrMissingStore     = errors.New("server: missing store")
)
