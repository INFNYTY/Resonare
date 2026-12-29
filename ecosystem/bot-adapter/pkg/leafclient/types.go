package leafclient

import "encoding/json"

type Event struct {
	Type   string          `json:"type"`
	TimeMs int64           `json:"timeMs"`
	Data   json.RawMessage `json:"data"`
}

type CardView struct {
	CardType     string         `json:"cardType"`
	Version      uint16         `json:"version"`
	Data         map[string]any `json:"data,omitempty"`
	FallbackText string         `json:"fallbackText"`
}

type StickerView struct {
	SHA256      string `json:"sha256"`
	ObjectID    string `json:"objectId,omitempty"`
	ContentType string `json:"contentType"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	Alt         string `json:"alt,omitempty"`
	Favorite    bool   `json:"favorite,omitempty"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
	Cached      bool   `json:"cached,omitempty"`
}

type MessageView struct {
	ServerID      string       `json:"serverId"`
	ChannelID     string       `json:"channelId"`
	MessageID     string       `json:"messageId"`
	ChannelSeq    uint64       `json:"channelSeq"`
	ServerTimeMs  int64        `json:"serverTimeMs"`
	SenderLeaf    string       `json:"senderLeaf"`
	TargetLeaf    string       `json:"targetLeaf,omitempty"`
	Kind          string       `json:"kind"`
	Text          string       `json:"text"`
	Retracted     bool         `json:"retracted,omitempty"`
	Encrypted     bool         `json:"encrypted,omitempty"`
	ReplyTo       string       `json:"replyTo,omitempty"`
	Mentions      []string     `json:"mentions,omitempty"`
	AttachmentIDs []string     `json:"attachmentIds,omitempty"`
	Sticker       *StickerView `json:"sticker,omitempty"`
	Card          *CardView    `json:"card,omitempty"`
}

type SendMessageRequest struct {
	ServerID      string   `json:"serverId"`
	ChannelID     string   `json:"channelId"`
	SenderLeaf    string   `json:"senderLeaf"`
	TargetLeaf    string   `json:"targetLeaf,omitempty"`
	Text          string   `json:"text"`
	ReplyTo       string   `json:"replyTo,omitempty"`
	Mentions      []string `json:"mentions,omitempty"`
	AttachmentIDs []string `json:"attachmentIds,omitempty"`
}

type SendCardRequest struct {
	ServerID     string         `json:"serverId"`
	ChannelID    string         `json:"channelId"`
	SenderLeaf   string         `json:"senderLeaf"`
	TargetLeaf   string         `json:"targetLeaf,omitempty"`
	CardType     string         `json:"cardType"`
	Data         map[string]any `json:"data,omitempty"`
	FallbackText string         `json:"fallbackText"`
}

type SyncOfferRequest struct {
	ServerID     string `json:"serverId"`
	ChannelID    string `json:"channelId"`
	ProviderLeaf string `json:"providerLeaf"`
	TargetLeaf   string `json:"targetLeaf,omitempty"`
	TTLMinutes   int64  `json:"ttlMinutes,omitempty"`
}

type SyncOfferResult struct {
	OfferID string `json:"offerId"`
	Offer   string `json:"offer"`
}

type SyncAcceptRequest struct {
	ServerID     string `json:"serverId"`
	ReceiverLeaf string `json:"receiverLeaf"`
	OfferHex     string `json:"offerHex"`
}

type SyncAcceptResult struct {
	Inserted int `json:"inserted"`
}

type ChannelView struct {
	ServerID   string `json:"serverId"`
	ChannelID  string `json:"channelId"`
	HostServer string `json:"hostServer"`
	Slug       string `json:"slug"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	LeafPub    string `json:"leafPub"`
	OwnerLeaf  string `json:"ownerLeaf,omitempty"`
	LastSeq    uint64 `json:"lastSeq"`
}

type LeafView struct {
	LeafPub      string `json:"leafPub"`
	RootPub      string `json:"rootPub"`
	AgreementPub string `json:"agreementPub"`
	Label        string `json:"label"`
	DisplayName  string `json:"displayName"`
	Revision     uint64 `json:"revision"`
	CreatedMs    int64  `json:"createdMs"`
}