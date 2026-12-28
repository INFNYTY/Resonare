package leaf

import (
	"errors"
	"time"
)

const (
	DefaultListenAddr     = "127.0.0.1:8080"
	DefaultRPCTimeout     = 15 * time.Second
	DefaultReconnectBase  = 500 * time.Millisecond
	DefaultReconnectMax   = 30 * time.Second
	DefaultEventBuffer    = 128
	DefaultWriteTimeout   = 10 * time.Second
	DefaultSyncOfferTTL   = 15 * time.Minute
	DefaultSQLiteFileName = "leaf.db"
	DefaultSQLitePragmas  = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	VaultCheckerPlaintext = "resonare-leaf-vault-v2"
	VaultCheckerAAD       = "resonare-vault-meta"
	VaultRootAAD          = "resonare-root-key"
	VaultLeafSignAAD      = "resonare-leaf-sign-key"
	VaultLeafAgreeAAD     = "resonare-leaf-agree-key"
	VaultDMKeyAAD         = "resonare-dm-key"

	SyncBridgeSalt    = "resonare/sync-bridge/v2"
	SyncBridgeKeyInfo = "sync-bridge-aead-key"

	EventConnected    = "server.connected"
	EventDisconnected = "server.disconnected"
	EventDelta        = "channel.delta"
	EventSynced       = "channel.synced"
	EventDMRequest    = "dm.request"
	EventDMState      = "dm.state"
	EventChannelBan   = "channel.banned"
	EventAdminAlert   = "channel.admin_alert"
	EventRetracted    = "message.retracted"

	PathAPIHealth          = "/api/health"
	PathAPIWS              = "/api/ws"
	PathAPIRoots           = "/api/roots"
	PathAPILeaves          = "/api/leaves"
	PathAPIServers         = "/api/servers"
	PathAPIServersInvite   = "/api/servers/invite"
	PathAPIChannels        = "/api/channels"
	PathAPIChannelsResolve = "/api/channels/resolve"
	PathAPIChannelsJoin    = "/api/channels/join"
	PathAPIChannelsMsgs    = "/api/channels/messages"
	PathAPIChannelsSync    = "/api/channels/sync"
	PathAPIContacts        = "/api/contacts"
	PathAPIMutes           = "/api/mutes"
	PathAPIBlocks          = "/api/blocks"
	PathAPIDM              = "/api/dm"
	PathAPIPresence        = "/api/presence"
	PathAPIRetract         = "/api/messages/retract"
	PathAPIMedia           = "/api/media"
)

var (
	ErrVaultLocked          = errors.New("leaf: vault is locked")
	ErrWrongPassphrase      = errors.New("leaf: wrong passphrase or key")
	ErrServerPinMismatch    = errors.New("leaf: server public key mismatch")
	ErrNotConnected         = errors.New("leaf: server not connected")
	ErrNotFound             = errors.New("leaf: not found")
	ErrInvalidConfig        = errors.New("leaf: invalid config")
	ErrE2EEForbiddenByPolicy = errors.New("leaf: dm e2ee disabled by server policy")
	ErrSyncOfferExpired     = errors.New("leaf: sync offer expired")
)
