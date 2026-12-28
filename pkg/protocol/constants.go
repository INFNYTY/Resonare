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
	SignKindEncryptedDM    = "encrypted_dm"
	SignKindRetractNotice  = "retract_notice"
	SignKindSyncOffer      = "sync_offer"
	SignKindAuthChallenge  = "auth_challenge"
	SignKindAuthResponse   = "auth_response"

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
	MethodChannelLeave   = "channel.leave"
	MethodMessageSend    = "message.send"
	MethodChannelSync    = "channel.sync"

	ErrCodeMalformed     = "malformed"
	ErrCodeUnauthorized  = "unauthorized"
	ErrCodeForbidden     = "forbidden"
	ErrCodeNotFound      = "not_found"
	ErrCodeConflict      = "conflict"
	ErrCodeRateLimited   = "rate_limited"
	ErrCodeInvalidInvite = "invalid_invite"
	ErrCodeRevoked       = "revoked"
	ErrCodeInternal      = "internal"

	ChannelKindDM       = "dm"
	ChannelKindPublic   = "public"
	ChannelKindPrivate  = "private"
	ChannelKindPersonal = "personal"

	MemberRoleOwner  = "owner"
	MemberRoleAdmin  = "admin"
	MemberRoleMember = "member"
)

var (
	ErrInvalidSignature      = errors.New("protocol: invalid signature")
	ErrInvalidInviteCode     = errors.New("protocol: invalid invite code")
	ErrInvalidChannelAddress = errors.New("protocol: invalid channel address")
	ErrFrameTooLarge         = errors.New("protocol: frame exceeds size limit")
	ErrKindMismatch          = errors.New("protocol: signed object kind mismatch")
	ErrUnsupportedVersion    = errors.New("protocol: unsupported format version")
)
