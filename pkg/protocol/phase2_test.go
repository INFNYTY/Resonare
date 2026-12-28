package protocol

import (
	"bytes"
	"errors"
	"testing"

	"github.com/INFNYTY/resonare/pkg/crypto"
)

func TestContactCardEncodeDecodeAndTamper(t *testing.T) {
	srvPub, srvPriv, _ := crypto.GenerateSigningKeypair()
	rootPub, _, _ := crypto.GenerateSigningKeypair()
	leafPub, leafPriv, _ := crypto.GenerateSigningKeypair()
	agr, _ := crypto.GenerateAgreementKeypair()

	idObj, err := SealSigned(SignKindLeafIdentity, leafPriv, LeafIdentityPayload{
		FormatVersion: ProtocolVersion,
		LeafPub:       leafPub,
		AgreementPub:  agr.PublicKey().Bytes(),
		ServerPub:     srvPub,
		CreatedAtMs:   1000,
	})
	if err != nil {
		t.Fatalf("seal id: %v", err)
	}
	cosigned, err := CosignObject(idObj, SignKindLeafIdentity, srvPriv)
	if err != nil {
		t.Fatalf("cosign: %v", err)
	}
	profObj, err := SealSigned(SignKindProfile, leafPriv, ProfilePayload{
		Revision:    1,
		DisplayName: "Luna",
		UpdatedAtMs: 1000,
	})
	if err != nil {
		t.Fatalf("seal profile: %v", err)
	}

	encoded, err := EncodeContactCard(ContactCard{Identity: cosigned, Profile: profObj, Note: "hi"})
	if err != nil {
		t.Fatalf("encode card: %v", err)
	}
	decoded, err := DecodeContactCard(" "+encoded+"\n", srvPub)
	if err != nil {
		t.Fatalf("decode card: %v", err)
	}
	if decoded.Note != "hi" || !bytes.Equal(decoded.Identity.Inner.Signer, leafPub) {
		t.Fatalf("unexpected decoded card: %+v", decoded)
	}
	if _, err := DecodeContactCard("RSON-CARD-1:abc", srvPub); !errors.Is(err, ErrInvalidContactCard) {
		t.Fatalf("expected ErrInvalidContactCard, got %v", err)
	}
	if _, err := DecodeContactCard(encoded, rootPub); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for wrong server pub, got %v", err)
	}
	_, otherPriv, _ := crypto.GenerateSigningKeypair()
	spoofProf, _ := SealSigned(SignKindProfile, otherPriv, ProfilePayload{
		Revision:    1,
		DisplayName: "Spoof",
		UpdatedAtMs: 2000,
	})
	spoofEncoded, err := EncodeContactCard(ContactCard{Identity: cosigned, Profile: spoofProf})
	if err != nil {
		t.Fatalf("encode spoof card: %v", err)
	}
	if _, err := DecodeContactCard(spoofEncoded, srvPub); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for mismatched profile signer, got %v", err)
	}
}

func TestPhase2SignedPayloads(t *testing.T) {
	_, priv, _ := crypto.GenerateSigningKeypair()
	eph, _ := crypto.GenerateAgreementKeypair()

	offerObj, err := SealSigned(SignKindSyncOffer, priv, SyncOfferPayload{
		OfferID:        [16]byte{1},
		ChannelID:      [16]byte{2},
		ProviderEphPub: eph.PublicKey().Bytes(),
		FromSeq:        1,
		ToSeq:          10,
		ExpiresAtMs:    99999,
	})
	if err != nil {
		t.Fatalf("seal offer: %v", err)
	}
	offer, err := DecodeSigned[SyncOfferPayload](offerObj, SignKindSyncOffer)
	if err != nil || offer.ToSeq != 10 {
		t.Fatalf("decode offer: %+v (%v)", offer, err)
	}

	cardObj, err := SealSigned(SignKindCardMessage, priv, CardMessagePayload{
		MessageID:    [16]byte{3},
		ChannelID:    [16]byte{2},
		CardType:     CardTypeSyncOffer,
		Version:      1,
		FallbackText: "sync offer",
		SentAtMs:     1000,
	})
	if err != nil {
		t.Fatalf("seal card msg: %v", err)
	}
	cardMsg, err := DecodeSigned[CardMessagePayload](cardObj, SignKindCardMessage)
	if err != nil || cardMsg.CardType != CardTypeSyncOffer {
		t.Fatalf("decode card msg: %+v (%v)", cardMsg, err)
	}

	dmObj, err := SealSigned(SignKindEncryptedDM, priv, EncryptedDMPayload{
		MessageID:    [16]byte{4},
		ChannelID:    [16]byte{5},
		EphemeralPub: eph.PublicKey().Bytes(),
		Ciphertext:   []byte("ct"),
		SentAtMs:     1000,
	})
	if err != nil {
		t.Fatalf("seal dm: %v", err)
	}
	dm, err := DecodeSigned[EncryptedDMPayload](dmObj, SignKindEncryptedDM)
	if err != nil || string(dm.Ciphertext) != "ct" {
		t.Fatalf("decode dm: %+v (%v)", dm, err)
	}

	retObj, err := SealSigned(SignKindRetractNotice, priv, RetractNoticePayload{
		NoticeID:        [16]byte{6},
		ChannelID:       [16]byte{2},
		TargetMessageID: [16]byte{3},
		RetractedAtMs:   2000,
	})
	if err != nil {
		t.Fatalf("seal retract: %v", err)
	}
	ret, err := DecodeSigned[RetractNoticePayload](retObj, SignKindRetractNotice)
	if err != nil || ret.TargetMessageID != ([16]byte{3}) {
		t.Fatalf("decode retract: %+v (%v)", ret, err)
	}
}
