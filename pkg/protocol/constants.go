package protocol

import "errors"

const (
	ProtocolVersion   uint16 = 2
	MaxWireFrameBytes        = 4 * 1024 * 1024
	MaxCBORNesting           = 32
	MaxCBORElements          = 10000
	MaxSlugLength            = 64
	MaxHostLength            = 253
	InviteTokenLength        = 16

	InviteCodePrefix     = "RSON-INVITE-2:"
	ContactCardPrefix    = "RSON-CARD-2:"
	PublicChannelPrefix  = "#"
	PrivateChannelScheme = "rson"
	PrivateChannelHost   = "ch"
	PrivateTokenQueryKey = "k"

	SignKindRootIdentity   = "root_identity"
	SignKindLeafIdentity   = "leaf_identity"
	SignKindProfile        = "profile"
	SignKindInviteCode     = "invite_code"
	SignKindServerPolicy   = "server_policy"
	SignKindChannelMessage = "channel_message"
	SignKindCardMessage    = "card_message"
	SignKindEncryptedDM    = "encrypted_dm"
	SignKindRetractNotice  = "retract_notice"
	SignKindSyncOffer      = "sync_offer"
	SignKindAuthChallenge  = "auth_challenge"
	SignKindAuthResponse   = "auth_response"

	CardTypeContact   = "sys.contact_card"
	CardTypeSyncOffer = "sys.sync_offer"

	DMStatePending   = "pending"
	DMStateActive    = "active"
	DMStateRejected  = "rejected"
	DMStateExpired   = "expired"
	DMStateDestroyed = "destroyed"

	PresenceOnline  = "online"
	PresenceHidden  = "hidden"
	PresenceOffline = "offline"

	FrameKindRequest  = "request"
	FrameKindResponse = "response"
	FrameKindEvent    = "event"
	FrameKindDelta    = "delta"

	MethodHello          = "hello"
	MethodAuth           = "auth"
	MethodInviteRedeem   = "invite.redeem"
	MethodLeafRegister   = "leaf.register"
	MethodLeafRetire     = "leaf.retire"
	MethodProfileUpdate  = "profile.update"
	MethodChannelCreate  = "channel.create"
	MethodChannelResolve = "channel.resolve"
	MethodChannelJoin    = "channel.join"
	MethodChannelLeave       = "channel.leave"
	MethodChannelUpdate      = "channel.update"
	MethodChannelInvite      = "channel.invite"
	MethodChannelDelete      = "channel.delete"
	MethodChannelSetRole     = "channel.set_role"
	MethodChannelBan         = "channel.ban"
	MethodMessageSend        = "message.send"
	MethodMessageRetract     = "message.retract"
	MethodChannelSync        = "channel.sync"
	MethodDMRequest          = "dm.request"
	MethodDMAccept           = "dm.accept"
	MethodDMReject           = "dm.reject"
	MethodDMDestroy          = "dm.destroy"
	MethodBlockAdd           = "block.add"
	MethodBlockRemove        = "block.remove"
	MethodPresenceSet        = "presence.set"
	MethodPresenceQuery      = "presence.query"
	MethodMediaUpload        = "media.upload"
	MethodMediaDownload      = "media.download"
	MethodMediaUploadInit    = "media.upload_init"
	MethodMediaUploadCommit  = "media.upload_commit"
	MethodMediaDownloadURL   = "media.download_url"
	MethodSyncBridgeRegister = "sync_bridge.register"
	MethodSyncBridgeOpen     = "sync_bridge.open"
	MethodSyncBridgeRelay    = "sync_bridge.relay"
	MethodSyncBridgeClose    = "sync_bridge.close"

	EventChannelMemberRemoved = "channel.member_removed"
	EventChannelBanned        = "channel.banned"
	EventAdminAlert           = "channel.admin_alert"
	EventChannelUpdated       = "channel.updated"
	EventChannelDeleted       = "channel.deleted"
	EventChannelInvited       = "channel.invited"
	EventDMRequest            = "dm.request"
	EventDMState              = "dm.state"
	EventSyncBridgeOpened     = "sync_bridge.opened"
	EventSyncBridgeData       = "sync_bridge.data"
	EventSyncBridgeClosed     = "sync_bridge.closed"

	ErrCodeMalformed     = "malformed"
	ErrCodeUnauthorized  = "unauthorized"
	ErrCodeForbidden     = "forbidden"
	ErrCodeNotFound      = "not_found"
	ErrCodeConflict      = "conflict"
	ErrCodeRateLimited   = "rate_limited"
	ErrCodeQuotaExceeded = "quota_exceeded"
	ErrCodeInvalidInvite = "invalid_invite"

	MediaModePresigned = "presigned"
	MediaModeInline    = "inline"
	MediaModeDeduped   = "deduped"
	ErrCodeRevoked       = "revoked"
	ErrCodeInternal      = "internal"

	ChannelKindDM       = "dm"
	ChannelKindPublic   = "public"
	ChannelKindPrivate  = "private"
	ChannelKindPersonal = "personal"

	MemberRoleOwner  = "owner"
	MemberRoleAdmin  = "admin"
	MemberRoleMember = "member"

	JoinPolicyToken      = "token"
	JoinPolicyInviteOnly = "invite_only"
)

var (
	ErrInvalidSignature      = errors.New("protocol: invalid signature")
	ErrInvalidInviteCode     = errors.New("protocol: invalid invite code")
	ErrInvalidContactCard    = errors.New("protocol: invalid contact card")
	ErrInvalidChannelAddress = errors.New("protocol: invalid channel address")
	ErrFrameTooLarge         = errors.New("protocol: frame exceeds size limit")
	ErrKindMismatch          = errors.New("protocol: signed object kind mismatch")
	ErrUnsupportedVersion    = errors.New("protocol: unsupported format version")
)
