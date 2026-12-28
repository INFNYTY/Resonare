package protocol

type ChannelSetRoleParams struct {
	ChannelID  [16]byte `cbor:"ch"`
	ActorLeaf  []byte   `cbor:"actor"`
	TargetLeaf []byte   `cbor:"target"`
	Role       string   `cbor:"role"`
}

type ChannelBanParams struct {
	ChannelID  [16]byte `cbor:"ch"`
	ActorLeaf  []byte   `cbor:"actor"`
	TargetLeaf []byte   `cbor:"target"`
}

type DMRequestParams struct {
	InitiatorLeaf []byte        `cbor:"from"`
	TargetLeaf    []byte        `cbor:"to"`
	InitialObject *SignedObject `cbor:"init,omitempty"`
}

type DMRequestResult struct {
	ChannelID   [16]byte `cbor:"ch"`
	State       string   `cbor:"state"`
	ExpiresAtMs int64    `cbor:"exp"`
}

type DMAcceptParams struct {
	ChannelID [16]byte `cbor:"ch"`
	LeafPub   []byte   `cbor:"leaf"`
}

type DMRejectParams struct {
	ChannelID [16]byte `cbor:"ch"`
	LeafPub   []byte   `cbor:"leaf"`
	Silent    bool     `cbor:"silent,omitempty"`
}

type DMDestroyParams struct {
	ChannelID [16]byte `cbor:"ch"`
	LeafPub   []byte   `cbor:"leaf"`
}

type EncryptedDMPayload struct {
	MessageID         [16]byte `cbor:"mid"`
	ChannelID         [16]byte `cbor:"ch"`
	EphemeralPub      []byte   `cbor:"eph,omitempty"`
	WrappedChannelKey []byte   `cbor:"wkey,omitempty"`
	Ciphertext        []byte   `cbor:"ct"`
	SentAtMs          int64    `cbor:"ts"`
}

type BlockParams struct {
	TargetLeaf []byte `cbor:"target"`
}

type PresenceSetParams struct {
	Mode       string   `cbor:"mode"`
	HiddenFrom [][]byte `cbor:"hidden,omitempty"`
}

type PresenceQueryParams struct {
	ContextChannelID [16]byte `cbor:"ch"`
	TargetLeaf       []byte   `cbor:"target"`
}

type PresenceQueryResult struct {
	TargetLeaf []byte `cbor:"target"`
	State      string `cbor:"state"`
}

type RetractNoticePayload struct {
	NoticeID        [16]byte `cbor:"nid"`
	ChannelID       [16]byte `cbor:"ch"`
	TargetMessageID [16]byte `cbor:"mid"`
	RetractedAtMs   int64    `cbor:"ts"`
}

type MessageRetractParams struct {
	ChannelID       [16]byte      `cbor:"ch"`
	TargetMessageID [16]byte      `cbor:"mid"`
	Notice          *SignedObject `cbor:"notice"`
}

type MediaUploadParams struct {
	ChannelID   [16]byte `cbor:"ch"`
	Uploader    []byte   `cbor:"up"`
	ContentType string   `cbor:"ct"`
	Data        []byte   `cbor:"data"`
}

type MediaUploadResult struct {
	ObjectID    [16]byte `cbor:"oid"`
	SizeBytes   int64    `cbor:"size"`
	ExpiresAtMs int64    `cbor:"exp"`
}

type MediaDownloadParams struct {
	ChannelID  [16]byte `cbor:"ch"`
	ViewerLeaf []byte   `cbor:"viewer"`
	ObjectID   [16]byte `cbor:"oid"`
}

type MediaDownloadResult struct {
	ObjectID    [16]byte `cbor:"oid"`
	ContentType string   `cbor:"ct"`
	Data        []byte   `cbor:"data"`
}

type MediaUploadInitParams struct {
	ChannelID   [16]byte `cbor:"ch"`
	Uploader    []byte   `cbor:"up"`
	ContentType string   `cbor:"ct"`
	SizeBytes   int64    `cbor:"size"`
	SHA256      []byte   `cbor:"sha,omitempty"`
	Dedupe      bool     `cbor:"dedupe,omitempty"`
}

type MediaUploadInitResult struct {
	Mode          string            `cbor:"mode"`
	ObjectID      [16]byte          `cbor:"oid"`
	UploadURL     string            `cbor:"url,omitempty"`
	UploadHeaders map[string]string `cbor:"hdr,omitempty"`
	ExpiresAtMs   int64             `cbor:"exp"`
}

type MediaUploadCommitParams struct {
	ChannelID [16]byte `cbor:"ch"`
	Uploader  []byte   `cbor:"up"`
	ObjectID  [16]byte `cbor:"oid"`
	SHA256    []byte   `cbor:"sha,omitempty"`
	Dedupe    bool     `cbor:"dedupe,omitempty"`
}

type MediaDownloadURLParams struct {
	ChannelID  [16]byte `cbor:"ch"`
	ViewerLeaf []byte   `cbor:"viewer"`
	ObjectID   [16]byte `cbor:"oid"`
}

type MediaDownloadURLResult struct {
	ObjectID    [16]byte `cbor:"oid"`
	URL         string   `cbor:"url"`
	ContentType string   `cbor:"ct"`
	SizeBytes   int64    `cbor:"size"`
	ExpiresAtMs int64    `cbor:"exp"`
}

type SyncBridgeRegisterParams struct {
	OfferID      [16]byte `cbor:"oid"`
	ChannelID    [16]byte `cbor:"ch"`
	ProviderLeaf []byte   `cbor:"prov"`
	TargetLeaf   []byte   `cbor:"target"`
	ExpiresAtMs  int64    `cbor:"exp"`
}

type SyncBridgeOpenParams struct {
	OfferID        [16]byte `cbor:"oid"`
	ReceiverLeaf   []byte   `cbor:"recv"`
	ReceiverEphPub []byte   `cbor:"eph"`
}

type SyncBridgeRelayParams struct {
	OfferID    [16]byte `cbor:"oid"`
	Ciphertext []byte   `cbor:"ct"`
	Seq        uint64   `cbor:"seq"`
}

type SyncBridgeCloseParams struct {
	OfferID [16]byte `cbor:"oid"`
}

type MemberRemovedEvent struct {
	ChannelID  [16]byte `cbor:"ch"`
	TargetLeaf []byte   `cbor:"target"`
	Reason     string   `cbor:"reason"`
}

type ChannelBannedEvent struct {
	ChannelID  [16]byte `cbor:"ch"`
	BannedAtMs int64    `cbor:"ts"`
}

type AdminAlertEvent struct {
	ChannelID  [16]byte `cbor:"ch"`
	ActorLeaf  []byte   `cbor:"actor"`
	TargetLeaf []byte   `cbor:"target"`
	Action     string   `cbor:"action"`
}

type DMRequestEvent struct {
	ChannelID         [16]byte      `cbor:"ch"`
	InitiatorLeaf     []byte        `cbor:"from"`
	InitiatorAgreePub []byte        `cbor:"fap,omitempty"`
	InitiatorProfile  *SignedObject `cbor:"ip,omitempty"`
	TargetLeaf        []byte        `cbor:"to"`
	ExpiresAtMs       int64         `cbor:"exp"`
}

type DMStateEvent struct {
	ChannelID [16]byte `cbor:"ch"`
	State     string   `cbor:"state"`
}

type SyncBridgeOpenedEvent struct {
	OfferID        [16]byte `cbor:"oid"`
	ChannelID      [16]byte `cbor:"ch"`
	ReceiverLeaf   []byte   `cbor:"recv"`
	ReceiverEphPub []byte   `cbor:"eph"`
}

type SyncBridgeDataEvent struct {
	OfferID    [16]byte `cbor:"oid"`
	Ciphertext []byte   `cbor:"ct"`
	Seq        uint64   `cbor:"seq"`
}

type SyncBridgeClosedEvent struct {
	OfferID [16]byte `cbor:"oid"`
}
