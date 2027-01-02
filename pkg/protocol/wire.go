package protocol

import "github.com/fxamacker/cbor/v2"

type WireFrame struct {
	Kind     string       `cbor:"k"`
	Request  *RPCRequest  `cbor:"req,omitempty"`
	Response *RPCResponse `cbor:"res,omitempty"`
	Event    *ServerEvent `cbor:"evt,omitempty"`
	Delta    *DeltaFrame  `cbor:"dlt,omitempty"`
}

type RPCRequest struct {
	ReqID  uint64          `cbor:"id"`
	Method string          `cbor:"m"`
	Params cbor.RawMessage `cbor:"p,omitempty"`
}

type RPCResponse struct {
	ReqID  uint64          `cbor:"id"`
	OK     bool            `cbor:"ok"`
	Result cbor.RawMessage `cbor:"r,omitempty"`
	Error  *RPCError       `cbor:"e,omitempty"`
}

type RPCError struct {
	Code    string `cbor:"c"`
	Message string `cbor:"msg"`
}

type ServerEvent struct {
	Event string          `cbor:"ev"`
	Data  cbor.RawMessage `cbor:"d,omitempty"`
}

type DeltaFrame struct {
	ChannelID    [16]byte      `cbor:"ch"`
	ChannelSeq   uint64        `cbor:"seq"`
	ServerTimeMs int64         `cbor:"ts"`
	TargetLeaf   []byte        `cbor:"to,omitempty"`
	Object       *SignedObject `cbor:"obj"`
}

type HelloParams struct {
	ProtocolVersion uint16 `cbor:"v"`
}

type HelloResult struct {
	ProtocolVersion uint16        `cbor:"v"`
	ServerPub       []byte        `cbor:"sp"`
	HostServer      string        `cbor:"host,omitempty"`
	Challenge       *SignedObject `cbor:"ch"`
	Policy          *SignedObject `cbor:"pol"`
}

type AuthChallengePayload struct {
	Nonce       []byte `cbor:"n"`
	IssuedAtMs  int64  `cbor:"iat"`
	ExpiresAtMs int64  `cbor:"exp"`
}

type AuthResponsePayload struct {
	Nonce      []byte `cbor:"n"`
	RootPub    []byte `cbor:"rp"`
	ServerPub  []byte `cbor:"sp"`
	IsBot      bool   `cbor:"bot,omitempty"`
	AnsweredMs int64  `cbor:"ts"`
}

type AuthParams struct {
	Response *SignedObject `cbor:"resp"`
}

type AuthResult struct {
	Registered       bool     `cbor:"reg"`
	RootPub          []byte   `cbor:"rp"`
	RegisteredLeaves [][]byte `cbor:"reg_leaves,omitempty"`
}

type ServerPolicyPayload struct {
	Version                 uint64 `cbor:"v" json:"v"`
	AllowDME2EE             bool   `cbor:"dm_e2ee" json:"dm_e2ee"`
	RequireBotDeclaration   bool   `cbor:"bot_decl" json:"bot_decl"`
	AllowPublicCreate       bool   `cbor:"pub_create" json:"pub_create"`
	AllowPrivateCreate      bool   `cbor:"priv_create" json:"priv_create"`
	BufferRetentionSec      int64  `cbor:"ret_sec" json:"ret_sec"`
	MediaRetentionSec       int64  `cbor:"media_ret_sec,omitempty" json:"media_ret_sec"`
	MaxLeavesPerRoot        int64  `cbor:"max_leaves,omitempty" json:"max_leaves"`
	MaxChannelsPerRoot      int64  `cbor:"max_ch_root,omitempty" json:"max_ch_root"`
	MaxPersonalPerLeaf      int64  `cbor:"max_pers_leaf,omitempty" json:"max_pers_leaf"`
	MaxMediaBytes           int64  `cbor:"max_media_bytes,omitempty" json:"max_media_bytes"`
	MaxChannelCreatePerHour int64  `cbor:"ch_rate_hr,omitempty" json:"ch_rate_hr"`
	UpdatedAtMs             int64  `cbor:"ts" json:"ts"`
}

type InviteRedeemParams struct {
	Token []byte `cbor:"t"`
}

type LeafIdentityPayload struct {
	FormatVersion uint16 `cbor:"v"`
	LeafPub       []byte `cbor:"lp"`
	AgreementPub  []byte `cbor:"ap"`
	ServerPub     []byte `cbor:"sp"`
	CreatedAtMs   int64  `cbor:"ts"`
}

type LeafRegisterParams struct {
	Identity *SignedObject `cbor:"id"`
}

type ProfilePayload struct {
	Revision    uint64 `cbor:"rev"`
	DisplayName string `cbor:"name"`
	UpdatedAtMs int64  `cbor:"ts"`
}

type ProfileUpdateParams struct {
	Profile *SignedObject `cbor:"prof"`
}

type ChannelInfo struct {
	ChannelID     [16]byte `cbor:"ch"`
	HostServer    string   `cbor:"host"`
	Slug          string   `cbor:"slug"`
	Kind          string   `cbor:"kind"`
	Title         string   `cbor:"title"`
	OwnerLeaf     []byte   `cbor:"owner,omitempty"`
	JoinToken     string   `cbor:"tok,omitempty"`
	JoinPolicy    string   `cbor:"jpol,omitempty"`
	AllowSameRoot bool     `cbor:"same_root,omitempty"`
	HasJoinToken  bool     `cbor:"has_tok,omitempty"`
	NextSeq       uint64   `cbor:"seq"`
}

type ChannelCreateParams struct {
	Slug          string `cbor:"slug"`
	Kind          string `cbor:"kind"`
	Title         string `cbor:"title"`
	CreatorLeaf   []byte `cbor:"leaf"`
	JoinTokenHash []byte `cbor:"tok_hash,omitempty"`
	JoinPolicy    string `cbor:"jpol,omitempty"`
	AllowSameRoot bool   `cbor:"same_root,omitempty"`
}

type ChannelUpdateParams struct {
	ChannelID     [16]byte `cbor:"ch"`
	ActorLeaf     []byte   `cbor:"leaf"`
	Title         *string  `cbor:"title,omitempty"`
	JoinPolicy    *string  `cbor:"jpol,omitempty"`
	AllowSameRoot *bool    `cbor:"same_root,omitempty"`
	SetTokenHash  bool     `cbor:"set_tok,omitempty"`
	JoinTokenHash []byte   `cbor:"tok_hash,omitempty"`
}

type ChannelInviteParams struct {
	ChannelID  [16]byte `cbor:"ch"`
	ActorLeaf  []byte   `cbor:"leaf"`
	TargetLeaf []byte   `cbor:"target"`
}

type ChannelDeleteParams struct {
	ChannelID [16]byte `cbor:"ch"`
	ActorLeaf []byte   `cbor:"leaf"`
}

type ChannelInvitedEvent struct {
	Channel    ChannelInfo `cbor:"channel"`
	TargetLeaf []byte      `cbor:"target"`
}

type ChannelDeletedEvent struct {
	ChannelID [16]byte `cbor:"ch"`
}

type ChannelResolveParams struct {
	Address string `cbor:"addr"`
	Token   string `cbor:"tok,omitempty"`
}

type ChannelJoinParams struct {
	ChannelID [16]byte `cbor:"ch"`
	LeafPub   []byte   `cbor:"leaf"`
	Token     string   `cbor:"tok,omitempty"`
}

type ChannelLeaveParams struct {
	ChannelID [16]byte `cbor:"ch"`
	LeafPub   []byte   `cbor:"leaf"`
}

type StickerRef struct {
	SHA256      []byte   `cbor:"sha"`
	ObjectID    [16]byte `cbor:"oid,omitempty"`
	ContentType string   `cbor:"ct"`
	Width       int      `cbor:"w,omitempty"`
	Height      int      `cbor:"h,omitempty"`
	Alt         string   `cbor:"alt,omitempty"`
}

type ChannelMessagePayload struct {
	MessageID     [16]byte    `cbor:"mid"`
	ChannelID     [16]byte    `cbor:"ch"`
	Text          string      `cbor:"txt"`
	ReplyTo       []byte      `cbor:"re,omitempty"`
	Mentions      [][]byte    `cbor:"men,omitempty"`
	AttachmentIDs [][16]byte  `cbor:"att,omitempty"`
	Sticker       *StickerRef `cbor:"stk,omitempty"`
	SentAtMs      int64       `cbor:"ts"`
}

type MessageSendParams struct {
	ChannelID  [16]byte      `cbor:"ch"`
	TargetLeaf []byte        `cbor:"to,omitempty"`
	Object     *SignedObject `cbor:"obj"`
}

type SyncRequestParams struct {
	ChannelID [16]byte `cbor:"ch"`
	SinceSeq  uint64   `cbor:"since"`
	Limit     int      `cbor:"limit,omitempty"`
}

type MemberSummary struct {
	LeafPub  []byte          `cbor:"leaf"`
	Role     string          `cbor:"role"`
	Identity *CosignedObject `cbor:"id,omitempty"`
	Profile  *SignedObject   `cbor:"prof,omitempty"`
}

type SyncSnapshotResult struct {
	ChannelID [16]byte        `cbor:"ch"`
	AtSeq     uint64          `cbor:"at_seq"`
	HasMore   bool            `cbor:"more,omitempty"`
	Members   []MemberSummary `cbor:"members"`
	Deltas    []DeltaFrame    `cbor:"deltas"`
}
