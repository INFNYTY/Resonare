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

	BackupMagic         = "RSONEXP2"
	BackupFormatVersion = uint16(2)
	BackupKDFName       = "argon2id-v1"
	BackupCipherName    = "xchacha20-poly1305"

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

	PathAPIHealth            = "/api/health"
	PathAPIWS                = "/api/ws"
	PathAPIRoots             = "/api/roots"
	PathAPILeaves            = "/api/leaves"
	PathAPILeavesRegister    = "/api/leaves/register"
	PathAPILeavesProfile     = "/api/leaves/profile"
	PathAPIServers           = "/api/servers"
	PathAPIServersInvite     = "/api/servers/invite"
	PathAPIServersConnect    = "/api/servers/connect"
	PathAPIServersDisconnect = "/api/servers/disconnect"
	PathAPIChannels          = "/api/channels"
	PathAPIChannelsResolve   = "/api/channels/resolve"
	PathAPIChannelsJoin      = "/api/channels/join"
	PathAPIChannelsLeave     = "/api/channels/leave"
	PathAPIChannelsMembers   = "/api/channels/members"
	PathAPIChannelsRole      = "/api/channels/role"
	PathAPIChannelsBan       = "/api/channels/ban"
	PathAPIChannelsMsgs      = "/api/channels/messages"
	PathAPIChannelsCards     = "/api/channels/cards"
	PathAPIChannelsSync      = "/api/channels/sync"
	PathAPIChannelsSyncOffer = "/api/channels/sync/offer"
	PathAPIChannelsSyncAcc   = "/api/channels/sync/accept"
	PathAPIContacts          = "/api/contacts"
	PathAPIContactsExport    = "/api/contacts/export"
	PathAPIContactsImport    = "/api/contacts/import"
	PathAPIMutes             = "/api/mutes"
	PathAPIBlocks            = "/api/blocks"
	PathAPIDM                = "/api/dm"
	PathAPIDMRequest         = "/api/dm/request"
	PathAPIDMAccept          = "/api/dm/accept"
	PathAPIDMReject          = "/api/dm/reject"
	PathAPIDMDestroy         = "/api/dm/destroy"
	PathAPIDMSend            = "/api/dm/send"
	PathAPIPresence          = "/api/presence"
	PathAPIPresenceQuery     = "/api/presence/query"
	PathAPIRetract           = "/api/messages/retract"
	PathAPIMedia             = "/api/media"
	PathAPIMediaUpload       = "/api/media/upload"
	PathAPIMediaDownload     = "/api/media/download"
	PathAPIStylePacks        = "/api/style-packs"
	PathAPIStyleSlots        = "/api/style-slots"
	PathAPIExportBackup      = "/api/export/backup"
	PathAPIImportBackup      = "/api/import/backup"
	PathAPIExportArchive     = "/api/export/archive"
)

var (
	ErrVaultLocked          = errors.New("leaf: vault is locked")
	ErrWrongPassphrase      = errors.New("leaf: wrong passphrase or key")
	ErrServerPinMismatch    = errors.New("leaf: server public key mismatch")
	ErrNotConnected         = errors.New("leaf: server not connected")
	ErrNotFound             = errors.New("leaf: not found")
	ErrInvalidConfig        = errors.New("leaf: invalid config")
	ErrInvalidBackup        = errors.New("leaf: invalid backup container")
	ErrE2EEForbiddenByPolicy = errors.New("leaf: dm e2ee disabled by server policy")
	ErrSyncOfferExpired     = errors.New("leaf: sync offer expired")
)
