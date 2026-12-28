package protocol

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"strings"
)

type CardMessagePayload struct {
	MessageID    [16]byte       `cbor:"mid"`
	ChannelID    [16]byte       `cbor:"ch"`
	CardType     string         `cbor:"type"`
	Version      uint16         `cbor:"v"`
	Data         map[string]any `cbor:"data,omitempty"`
	FallbackText string         `cbor:"fb"`
	SentAtMs     int64          `cbor:"ts"`
}

type ContactCard struct {
	Identity *CosignedObject `cbor:"id"`
	Profile  *SignedObject   `cbor:"prof,omitempty"`
	Note     string          `cbor:"note,omitempty"`
}

func EncodeContactCard(card ContactCard) (string, error) {
	if card.Identity == nil {
		return "", ErrInvalidContactCard
	}
	raw, err := MarshalCBOR(card)
	if err != nil {
		return "", err
	}
	return ContactCardPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func DecodeContactCard(encoded string, expectedServerPub ed25519.PublicKey) (ContactCard, error) {
	trimmed := strings.TrimSpace(encoded)
	if !strings.HasPrefix(trimmed, ContactCardPrefix) {
		return ContactCard{}, ErrInvalidContactCard
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(trimmed, ContactCardPrefix))
	if err != nil {
		return ContactCard{}, ErrInvalidContactCard
	}
	var card ContactCard
	if err := UnmarshalCBOR(raw, &card); err != nil {
		return ContactCard{}, ErrInvalidContactCard
	}
	if err := VerifyCosigned(card.Identity, SignKindLeafIdentity, expectedServerPub); err != nil {
		return ContactCard{}, err
	}
	if card.Identity.Inner.Kind != SignKindLeafIdentity {
		return ContactCard{}, ErrKindMismatch
	}
	if card.Profile != nil {
		if err := VerifySigned(card.Profile); err != nil {
			return ContactCard{}, err
		}
		if card.Profile.Kind != SignKindProfile {
			return ContactCard{}, ErrKindMismatch
		}
		if !bytes.Equal(card.Profile.Signer, card.Identity.Inner.Signer) {
			return ContactCard{}, ErrInvalidSignature
		}
	}
	return card, nil
}

type SyncOfferPayload struct {
	OfferID        [16]byte `cbor:"oid"`
	ChannelID      [16]byte `cbor:"ch"`
	ProviderLeaf   []byte   `cbor:"prov"`
	ProviderEphPub []byte   `cbor:"eph"`
	FromSeq        uint64   `cbor:"from"`
	ToSeq          uint64   `cbor:"to"`
	ExpiresAtMs    int64    `cbor:"exp"`
}
