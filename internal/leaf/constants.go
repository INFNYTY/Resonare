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
	WSPingInterval        = 25 * time.Second
	WSPongTimeout         = 10 * time.Second
	LoginRateMaxFailures  = 10
	LoginRateWindow       = time.Minute
	SyncBridgeChunkBytes  = 256 * 1024
	DefaultSQLiteFileName = "leaf.db"
	DefaultSQLitePragmas  = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	VaultCheckerPlaintext = "resonare-leaf-vault-v2"
	VaultCheckerAAD       = "resonare-vault-meta"
	VaultRootAAD          = "resonare-root-key"
	VaultLeafSignAAD      = "resonare-leaf-sign-key"
	VaultLeafAgreeAAD     = "resonare-leaf-agree-key"
	VaultDMKeyAAD         = "resonare-dm-key"
	VaultLANKeyAAD        = "resonare-lan-key"
	VaultJoinTokenAAD     = "resonare-join-token"
	LocalJoinTokenBytes   = 16

	BackupMagic         = "RSONEXP2"
	BackupFormatVersion = uint16(2)
	BackupKDFName       = "argon2id-v1"
	BackupCipherName    = "xchacha20-poly1305"

	LANBeaconMagic          = "RSRLAN2"
	LANBeaconVersion        = uint16(2)
	DefaultLANBroadcastPort = 41920
	DefaultLANPairingTTL    = 5 * time.Minute
	DefaultLANDiscoverTTL   = 30 * time.Second
	DefaultSessionTTL       = 7 * 24 * time.Hour
	MaxLANPairingFailures   = 5
	LANSyncMaxClockSkew     = 60 * time.Second
	LANPairHMACContext      = "resonare/lan-pair/v2"
	LANPairRespHMACContext  = "resonare/lan-pair-resp/v2"
	LANSyncSalt             = "resonare/lan-sync/v2"
	LANSyncKeyInfo          = "lan-sync-aead-key"
	DMContentPrefixV2       = "RDM2"
	HeaderFileKey           = "X-Resonare-File-Key"
	MaxAPIRequestBytes      = int64(24 * 1024 * 1024)
	MaxLANP2PBodyBytes      = int64(32 * 1024 * 1024)
	LocalRoleAdmin          = "admin"
	LocalRoleUser           = "user"

	SyncBridgeSalt    = "resonare/sync-bridge/v2"
	SyncBridgeKeyInfo = "sync-bridge-aead-key"

	EventConnected    = "server.connected"
	EventDisconnected = "server.disconnected"
	EventDelta        = "channel.delta"
	EventSynced       = "channel.synced"
	EventDMRequest    = "dm.request"
	EventDMState      = "dm.state"
	EventChannelBan     = "channel.banned"
	EventAdminAlert     = "channel.admin_alert"
	EventChannelUpdated = "channel.updated"
	EventChannelDeleted = "channel.deleted"
	EventChannelInvited = "channel.invited"
	EventRetracted    = "message.retracted"
	EventStateChanged = "station.state_changed"

	PathAPIHealth            = "/api/health"
	PathAPIWS                = "/api/ws"
	PathAPIStationConfig     = "/api/station/config"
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
	PathAPIChannelsUpdate    = "/api/channels/update"
	PathAPIChannelsInvite    = "/api/channels/invite"
	PathAPIChannelsDelete    = "/api/channels/delete"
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
	PathAPIStickers          = "/api/stickers"
	PathAPIStickersImport    = "/api/stickers/import"
	PathAPIStickersFavorite  = "/api/stickers/favorite"
	PathAPIStickersSend      = "/api/stickers/send"
	PathAPIStickersBlob      = "/api/stickers/blob"
	PathAPIStylePacks        = "/api/style-packs"

	MaxStickerBytes      = 2 * 1024 * 1024
	MaxStickerCacheBytes = 200 * 1024 * 1024
	StickerDirName       = "stickers"
	PathAPIStyleSlots        = "/api/style-slots"
	PathAPIExportBackup      = "/api/export/backup"
	PathAPIImportBackup      = "/api/import/backup"
	PathAPIExportArchive     = "/api/export/archive"
	PathAPIAuthStatus        = "/api/auth/status"
	PathAPIAuthSetup         = "/api/auth/setup"
	PathAPIAuthLogin         = "/api/auth/login"
	PathAPIAuthLogout        = "/api/auth/logout"
	PathAPIAuthPassword      = "/api/auth/password"
	PathAPIAuthUsers         = "/api/auth/users"
	PathAPILANPeers          = "/api/lan/peers"
	PathAPILANDiscovered     = "/api/lan/discovered"
	PathAPILANPairStart      = "/api/lan/pair/start"
	PathAPILANPairComplete   = "/api/lan/pair/complete"
	PathAPILANSync           = "/api/lan/sync"
	PathAPILANP2PPair        = "/api/lan/p2p/pair"
	PathAPILANP2PSync        = "/api/lan/p2p/sync"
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
	ErrUnauthorized         = errors.New("leaf: unauthorized")
	ErrConflict             = errors.New("leaf: conflict")
	ErrInvalidPairingCode   = errors.New("leaf: invalid pairing code")
	ErrPeerNotPaired        = errors.New("leaf: peer not paired")
)
