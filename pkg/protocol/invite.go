package protocol

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
)

type InvitePayload struct {
	FormatVersion uint16 `cbor:"v"`
	ServerPub     []byte `cbor:"sp"`
	AddressHint   string `cbor:"addr,omitempty"`
	Token         []byte `cbor:"tok"`
	ExpiresAtMs   int64  `cbor:"exp"`
}

func EncodeInviteCode(serverPriv ed25519.PrivateKey, payload InvitePayload) (string, error) {
	if payload.FormatVersion == 0 {
		payload.FormatVersion = ProtocolVersion
	}
	if len(payload.Token) < InviteTokenLength {
		return "", ErrInvalidInviteCode
	}
	signed, err := SealSigned(SignKindInviteCode, serverPriv, payload)
	if err != nil {
		return "", err
	}
	raw, err := MarshalCBOR(signed)
	if err != nil {
		return "", err
	}
	return InviteCodePrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func DecodeAndVerifyInviteCode(code string) (InvitePayload, *SignedObject, error) {
	trimmed := strings.TrimSpace(code)
	if !strings.HasPrefix(trimmed, InviteCodePrefix) {
		return InvitePayload{}, nil, ErrInvalidInviteCode
	}
	encoded := strings.TrimPrefix(trimmed, InviteCodePrefix)
	raw, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return InvitePayload{}, nil, ErrInvalidInviteCode
	}
	var signed SignedObject
	if err := UnmarshalCBOR(raw, &signed); err != nil {
		return InvitePayload{}, nil, ErrInvalidInviteCode
	}
	payload, err := DecodeSigned[InvitePayload](&signed, SignKindInviteCode)
	if err != nil {
		return InvitePayload{}, nil, err
	}
	if payload.FormatVersion != ProtocolVersion {
		return InvitePayload{}, nil, ErrUnsupportedVersion
	}
	if len(payload.Token) < InviteTokenLength || !ed25519.PublicKey(signed.Signer).Equal(ed25519.PublicKey(payload.ServerPub)) {
		return InvitePayload{}, nil, ErrInvalidInviteCode
	}
	return payload, &signed, nil
}
