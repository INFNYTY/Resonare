package store

import "context"

type PolicyRecord struct {
	Version                 uint64
	AllowDME2EE             bool
	RequireBotDeclaration   bool
	AllowPublicCreate       bool
	AllowPrivateCreate      bool
	BufferRetentionSec      int64
	MediaRetentionSec       int64
	MaxLeavesPerRoot        int64
	MaxChannelsPerRoot      int64
	MaxPersonalPerLeaf      int64
	MaxMediaBytes           int64
	MaxChannelCreatePerHour int64
	SignedPolicyBytes       []byte
	UpdatedAtMs             int64
}

type InviteRecord struct {
	InviteID    [16]byte
	TokenHash   [32]byte
	MaxUses     int64
	UsedCount   int64
	ExpiresAtMs int64
	Revoked     bool
	CreatedAtMs int64
}

type RootRecord struct {
	RootPub     []byte
	Status      string
	BotDeclared bool
	CreatedAtMs int64
}

type LeafRecord struct {
	LeafPub       []byte
	RootPub       []byte
	AgreementPub  []byte
	Status        string
	CosignedBytes []byte
	CreatedAtMs   int64
}

type ProfileRecord struct {
	LeafPub            []byte
	Revision           uint64
	SignedProfileBytes []byte
	UpdatedAtMs        int64
}

type ChannelRecord struct {
	ChannelID     [16]byte
	HostServer    string
	Slug          string
	Kind          string
	Title         string
	JoinTokenHash []byte
	JoinPolicy    string
	AllowSameRoot bool
	NextSeq       uint64
	CreatedAtMs   int64
}

type MemberRecord struct {
	ChannelID [16]byte
	LeafPub   []byte
	RootPub   []byte
	Role      string
	JoinedSeq uint64
	State     string
}

type DeltaRecord struct {
	ChannelID    [16]byte
	ChannelSeq   uint64
	ServerTimeMs int64
	TargetLeaf   []byte
	MessageID    [16]byte
	SenderLeaf   []byte
	SealedBytes  []byte
	ExpiresAtMs  int64
}

type BanResult struct {
	TargetRemoved     bool
	ShadowFrozenRoot  []byte
	HighPrivAlertRoot []byte
}

type DMSessionRecord struct {
	ChannelID      [16]byte
	InitiatorLeaf  []byte
	InitiatorRoot  []byte
	TargetLeaf     []byte
	TargetRoot     []byte
	State          string
	SilentRejected bool
	ExpiresAtMs    int64
	CreatedAtMs    int64
}

type MediaObjectRecord struct {
	ObjectID     [16]byte
	ChannelID    [16]byte
	StorageKey   string
	ContentType  string
	SizeBytes    int64
	UploadState  string
	UploaderLeaf []byte
	ExpiresAtMs  int64
	CreatedAtMs  int64
}

type MediaFingerprintRecord struct {
	SHA256      [32]byte
	StorageKey  string
	ContentType string
	SizeBytes   int64
	ExpiresAtMs int64
	CreatedAtMs int64
}

type AuditLogRecord struct {
	AuditID     [16]byte
	Action      string
	Actor       string
	Target      string
	DetailJSON  string
	CreatedAtMs int64
}

type AdminStats struct {
	ActiveRoots    int64
	RevokedRoots   int64
	ActiveLeaves   int64
	Channels       int64
	BufferedDeltas int64
	MediaObjects   int64
	MediaBytes     int64
	ActiveInvites  int64
}

type PolicyStore interface {
	GetPolicy(ctx context.Context) (PolicyRecord, error)
	PutPolicy(ctx context.Context, p PolicyRecord) error
}

type InviteStore interface {
	CreateInvite(ctx context.Context, inv InviteRecord) error
	RedeemInviteAndBindRoot(ctx context.Context, tokenHash [32]byte, rootPub []byte, botDeclared bool, nowMs int64) error
	RevokeInvite(ctx context.Context, inviteID [16]byte) error
	DeleteExpiredInvites(ctx context.Context, nowMs int64) (int64, error)
}

type IdentityStore interface {
	GetRoot(ctx context.Context, rootPub []byte) (RootRecord, error)
	RevokeRoot(ctx context.Context, rootPub []byte) error
	RegisterLeaf(ctx context.Context, leaf LeafRecord) error
	GetLeaf(ctx context.Context, leafPub []byte) (LeafRecord, error)
	RetireLeaf(ctx context.Context, leafPub []byte) error
	ListActiveLeavesByRoot(ctx context.Context, rootPub []byte) ([]LeafRecord, error)
	CountActiveLeavesByRoot(ctx context.Context, rootPub []byte) (int64, error)
	UpsertProfile(ctx context.Context, prof ProfileRecord) error
	GetProfile(ctx context.Context, leafPub []byte) (ProfileRecord, error)
}

type ChannelStore interface {
	CreateChannel(ctx context.Context, ch ChannelRecord, owner MemberRecord) error
	UpdateChannel(ctx context.Context, channelID [16]byte, title string, joinPolicy string, allowSameRoot bool, updateTokenHash bool, tokenHash []byte) (ChannelRecord, error)
	DeleteChannel(ctx context.Context, channelID [16]byte) error
	GetChannelByID(ctx context.Context, channelID [16]byte) (ChannelRecord, error)
	ResolveChannelBySlug(ctx context.Context, slug string) (ChannelRecord, error)
	ListPublicChannels(ctx context.Context) ([]ChannelRecord, error)
	ListChannelsByRoot(ctx context.Context, rootPub []byte) ([]ChannelRecord, error)
	JoinChannel(ctx context.Context, m MemberRecord) (uint64, error)
	LeaveChannel(ctx context.Context, channelID [16]byte, leafPub []byte) error
	GetMember(ctx context.Context, channelID [16]byte, leafPub []byte) (MemberRecord, error)
	ListActiveMembers(ctx context.Context, channelID [16]byte) ([]MemberRecord, error)
	ListActiveMembersByRoot(ctx context.Context, channelID [16]byte, rootPub []byte) ([]MemberRecord, error)
	SetMemberRole(ctx context.Context, channelID [16]byte, actorLeaf, targetLeaf []byte, newRole string) error
	BanLeafWithShadowFreeze(ctx context.Context, channelID [16]byte, actorLeaf, targetLeaf []byte, nowMs int64) (BanResult, error)
	IsRootBanned(ctx context.Context, channelID [16]byte, rootPub []byte) (bool, error)
	SharesContextChannel(ctx context.Context, viewerRoot, targetLeaf []byte, contextChannelID [16]byte) (bool, error)
	CountOwnedChannelsByRoot(ctx context.Context, rootPub []byte) (int64, error)
	CountOwnedPersonalByLeaf(ctx context.Context, leafPub []byte) (int64, error)
}

type DMStore interface {
	CreateDMSession(ctx context.Context, ch ChannelRecord, dm DMSessionRecord) error
	GetDMSession(ctx context.Context, channelID [16]byte) (DMSessionRecord, error)
	AcceptDMSession(ctx context.Context, channelID [16]byte, targetRoot []byte, nowMs int64) (DMSessionRecord, error)
	RejectDMSession(ctx context.Context, channelID [16]byte, targetRoot []byte, silent bool) (DMSessionRecord, error)
	DestroyDMSession(ctx context.Context, channelID [16]byte, actorRoot []byte) (DMSessionRecord, error)
	SweepExpiredDMSessions(ctx context.Context, nowMs int64) ([]DMSessionRecord, error)
}

type BlockStore interface {
	AddRootBlock(ctx context.Context, blockerRoot, blockedRoot []byte, nowMs int64) error
	RemoveRootBlock(ctx context.Context, blockerRoot, blockedRoot []byte) error
	IsRootBlocked(ctx context.Context, blockerRoot, blockedRoot []byte) (bool, error)
}

type BufferStore interface {
	AppendDelta(ctx context.Context, channelID [16]byte, targetLeaf []byte, messageID [16]byte, senderLeaf []byte, serverTimeMs, expiresAtMs int64, seal func(seq uint64) ([]byte, error)) (DeltaRecord, error)
	RetractDelta(ctx context.Context, channelID, targetMessageID [16]byte, senderLeaf []byte, serverTimeMs, expiresAtMs int64, sealNotice func(seq uint64) ([]byte, error)) (DeltaRecord, error)
	ReadSyncSnapshot(ctx context.Context, channelID [16]byte, viewerLeaf []byte, sinceSeq uint64, limit int) (uint64, bool, []MemberRecord, []DeltaRecord, error)
	DeleteExpiredDeltas(ctx context.Context, nowMs int64) (int64, error)
}

type MediaMetaStore interface {
	PutMediaObject(ctx context.Context, obj MediaObjectRecord) error
	GetMediaObject(ctx context.Context, objectID [16]byte) (MediaObjectRecord, error)
	UpdateMediaObjectByKey(ctx context.Context, storageKey string, sizeBytes int64, uploadState string) (bool, error)
	CommitMediaObject(ctx context.Context, objectID [16]byte, sizeBytes int64, expiresAtMs int64) error
	DeleteExpiredMediaObjects(ctx context.Context, nowMs int64) ([]MediaObjectRecord, error)
	DeleteMediaObject(ctx context.Context, objectID [16]byte) error
	PutMediaFingerprint(ctx context.Context, fp MediaFingerprintRecord) error
	GetMediaFingerprintBySHA256(ctx context.Context, sha [32]byte, nowMs int64) (MediaFingerprintRecord, error)
	ExtendMediaFingerprintTTL(ctx context.Context, sha [32]byte, expiresAtMs int64) error
	CreateDedupMediaObject(ctx context.Context, sha [32]byte, nowMs int64, obj MediaObjectRecord) (MediaObjectRecord, bool, error)
	DeleteExpiredMediaFingerprints(ctx context.Context, nowMs int64) (int64, error)
	CountActiveMediaByStorageKey(ctx context.Context, storageKey string, nowMs int64) (int64, error)
}

type AdminStore interface {
	ListInvites(ctx context.Context) ([]InviteRecord, error)
	ListRoots(ctx context.Context) ([]RootRecord, error)
	ListAllLeaves(ctx context.Context) ([]LeafRecord, error)
	ListChannels(ctx context.Context) ([]ChannelRecord, error)
	AppendAuditLog(ctx context.Context, rec AuditLogRecord) error
	ListAuditLogs(ctx context.Context, limit int) ([]AuditLogRecord, error)
	GetAdminStats(ctx context.Context, nowMs int64) (AdminStats, error)
}

type Store interface {
	PolicyStore
	InviteStore
	IdentityStore
	ChannelStore
	DMStore
	BlockStore
	BufferStore
	MediaMetaStore
	AdminStore
	Close() error
}
