package leaf

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

func (s *Service) RequestDM(ctx context.Context, serverID string, initiatorLeaf, targetLeaf, targetAgreePub []byte) (protocol.DMRequestResult, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return protocol.DMRequestResult{}, err
	}
	var res protocol.DMRequestResult
	err = conn.Call(ctx, protocol.MethodDMRequest, protocol.DMRequestParams{
		InitiatorLeaf: initiatorLeaf,
		TargetLeaf:    targetLeaf,
	}, &res)
	if err != nil {
		return protocol.DMRequestResult{}, err
	}
	_ = s.store.upsertChannel(ctx, ChannelRow{
		ServerID:   serverID,
		ChannelID:  res.ChannelID,
		HostServer: serverID,
		Slug:       "dm." + hex.EncodeToString(res.ChannelID[:]),
		Kind:       protocol.ChannelKindDM,
		Title:      "dm",
		LeafPub:    initiatorLeaf,
	})
	_ = s.store.upsertDMKey(ctx, DMKeyRow{
		ServerID:     serverID,
		ChannelID:    res.ChannelID,
		PeerLeaf:     targetLeaf,
		PeerAgreePub: targetAgreePub,
		State:        res.State,
	})
	return res, nil
}

func (s *Service) AcceptDM(ctx context.Context, serverID string, channelID [16]byte, receiverLeaf, peerLeaf, peerAgreePub []byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	if err := conn.Call(ctx, protocol.MethodDMAccept, protocol.DMAcceptParams{
		ChannelID: channelID,
		LeafPub:   receiverLeaf,
	}, nil); err != nil {
		return err
	}
	_ = s.store.upsertChannel(ctx, ChannelRow{
		ServerID:   serverID,
		ChannelID:  channelID,
		HostServer: serverID,
		Slug:       "dm." + hex.EncodeToString(channelID[:]),
		Kind:       protocol.ChannelKindDM,
		Title:      "dm",
		LeafPub:    receiverLeaf,
	})
	return s.store.upsertDMKey(ctx, DMKeyRow{
		ServerID:     serverID,
		ChannelID:    channelID,
		PeerLeaf:     peerLeaf,
		PeerAgreePub: peerAgreePub,
		State:        protocol.DMStateActive,
	})
}

func (s *Service) RejectDM(ctx context.Context, serverID string, channelID [16]byte, receiverLeaf []byte, silent bool) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	return conn.Call(ctx, protocol.MethodDMReject, protocol.DMRejectParams{
		ChannelID: channelID,
		LeafPub:   receiverLeaf,
		Silent:    silent,
	}, nil)
}

func (s *Service) DestroyDM(ctx context.Context, serverID string, channelID [16]byte, actorLeaf []byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	if err := conn.Call(ctx, protocol.MethodDMDestroy, protocol.DMDestroyParams{
		ChannelID: channelID,
		LeafPub:   actorLeaf,
	}, nil); err != nil {
		return err
	}
	return s.store.clearDMKeySecret(ctx, serverID, channelID, protocol.DMStateDestroyed)
}

func (s *Service) SendDMMessage(ctx context.Context, serverID string, channelID [16]byte, senderLeaf []byte, text string, allowPlaintextIfForbidden bool) (MessageView, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return MessageView{}, err
	}
	pol, ok := conn.Policy()
	if !ok || !pol.AllowDME2EE {
		if !allowPlaintextIfForbidden {
			return MessageView{}, ErrE2EEForbiddenByPolicy
		}
		return s.SendMessage(ctx, serverID, channelID, senderLeaf, nil, text)
	}

	_, leafPriv, err := s.loadLeafPriv(ctx, senderLeaf)
	if err != nil {
		return MessageView{}, err
	}
	dmRow, err := s.store.getDMKey(ctx, serverID, channelID)
	if err != nil {
		return MessageView{}, err
	}

	var symKey []byte
	var ephPub, wrapped []byte
	if len(dmRow.SealedKey) == 0 {
		symKey, err = crypto.RandomBytes(crypto.AEADKeySize)
		if err != nil {
			return MessageView{}, err
		}
		defer crypto.Zeroize(symKey)
		recipPub, err := crypto.ParseAgreementPublicKey(dmRow.PeerAgreePub)
		if err != nil {
			return MessageView{}, err
		}
		ephPub, wrapped, err = crypto.WrapKeyECIES(recipPub, symKey)
		if err != nil {
			return MessageView{}, err
		}
		sealedSym, err := s.vault.Seal(symKey, []byte(VaultDMKeyAAD))
		if err != nil {
			return MessageView{}, err
		}
		dmRow.SealedKey = sealedSym
		if err := s.store.upsertDMKey(ctx, dmRow); err != nil {
			return MessageView{}, err
		}
	} else {
		symKey, err = s.vault.Open(dmRow.SealedKey, []byte(VaultDMKeyAAD))
		if err != nil {
			return MessageView{}, err
		}
		defer crypto.Zeroize(symKey)
	}

	ct, err := crypto.SealXChaCha(symKey, []byte(text), channelID[:])
	if err != nil {
		return MessageView{}, err
	}
	msgUUID, err := uuid.NewV7()
	if err != nil {
		msgUUID = uuid.New()
	}
	msgID := [16]byte(msgUUID)
	nowMs := s.clock().UnixMilli()
	obj, err := protocol.SealSigned(protocol.SignKindEncryptedDM, leafPriv, protocol.EncryptedDMPayload{
		MessageID:         msgID,
		ChannelID:         channelID,
		EphemeralPub:      ephPub,
		WrappedChannelKey: wrapped,
		Ciphertext:        ct,
		SentAtMs:          nowMs,
	})
	if err != nil {
		return MessageView{}, err
	}
	var res struct {
		ChannelSeq   uint64 `cbor:"channel_seq"`
		ServerTimeMs int64  `cbor:"server_time_ms"`
	}
	if err := conn.Call(ctx, protocol.MethodMessageSend, protocol.MessageSendParams{
		ChannelID: channelID,
		Object:    obj,
	}, &res); err != nil {
		return MessageView{}, err
	}
	row, _, err := s.persistDelta(ctx, serverID, protocol.DeltaFrame{
		ChannelID:    channelID,
		ChannelSeq:   res.ChannelSeq,
		ServerTimeMs: res.ServerTimeMs,
		Object:       obj,
	})
	if err != nil {
		return MessageView{}, err
	}
	row.Text = text
	return toMessageView(row), nil
}

func (s *Service) decryptDMObject(ctx context.Context, serverID string, channelID [16]byte, obj *protocol.SignedObject) ([16]byte, string, error) {
	payload, err := protocol.DecodeSigned[protocol.EncryptedDMPayload](obj, protocol.SignKindEncryptedDM)
	if err != nil {
		return [16]byte{}, "", err
	}
	var symKey []byte
	dmRow, dmErr := s.store.getDMKey(ctx, serverID, channelID)
	if dmErr == nil && len(dmRow.SealedKey) > 0 {
		symKey, err = s.vault.Open(dmRow.SealedKey, []byte(VaultDMKeyAAD))
		if err != nil {
			return payload.MessageID, "", err
		}
		defer crypto.Zeroize(symKey)
	} else if len(payload.EphemeralPub) > 0 && len(payload.WrappedChannelKey) > 0 {
		ch, err := s.store.getChannel(ctx, serverID, channelID)
		if err != nil {
			return payload.MessageID, "", err
		}
		leafRow, err := s.store.getLeaf(ctx, ch.LeafPub)
		if err != nil {
			return payload.MessageID, "", err
		}
		agrRaw, err := s.vault.Open(leafRow.SealedAgree, []byte(VaultLeafAgreeAAD))
		if err != nil {
			return payload.MessageID, "", err
		}
		defer crypto.Zeroize(agrRaw)
		agrPriv, err := crypto.ParseAgreementPrivateKey(agrRaw)
		if err != nil {
			return payload.MessageID, "", err
		}
		symKey, err = crypto.UnwrapKeyECIES(agrPriv, payload.EphemeralPub, payload.WrappedChannelKey)
		if err != nil {
			return payload.MessageID, "", err
		}
		defer crypto.Zeroize(symKey)
		sealedSym, err := s.vault.Seal(symKey, []byte(VaultDMKeyAAD))
		if err != nil {
			return payload.MessageID, "", err
		}
		_ = s.store.upsertDMKey(ctx, DMKeyRow{
			ServerID:  serverID,
			ChannelID: channelID,
			SealedKey: sealedSym,
			PeerLeaf:  obj.Signer,
			State:     protocol.DMStateActive,
		})
	} else {
		return payload.MessageID, "", ErrNotFound
	}
	plain, err := crypto.OpenXChaCha(symKey, payload.Ciphertext, channelID[:])
	if err != nil {
		return payload.MessageID, "", err
	}
	return payload.MessageID, string(plain), nil
}

func (s *Service) ServerPolicy(serverID string) (protocol.ServerPolicyPayload, bool) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return protocol.ServerPolicyPayload{}, false
	}
	return conn.Policy()
}

func (s *Service) DMKeyPresent(ctx context.Context, serverID string, channelID [16]byte) bool {
	row, err := s.store.getDMKey(ctx, serverID, channelID)
	return err == nil && len(row.SealedKey) > 0
}

func (s *Service) ListDMs(ctx context.Context) ([]DMView, error) {
	rows, err := s.store.listDMKeys(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DMView, 0, len(rows))
	for _, r := range rows {
		var agree string
		if len(r.PeerAgreePub) > 0 {
			agree = hex.EncodeToString(r.PeerAgreePub)
		}
		out = append(out, DMView{
			ServerID:     r.ServerID,
			ChannelID:    hex.EncodeToString(r.ChannelID[:]),
			PeerLeaf:     hex.EncodeToString(r.PeerLeaf),
			PeerAgreePub: agree,
			State:        r.State,
			HasKey:       len(r.SealedKey) > 0,
		})
	}
	return out, nil
}

var _ = ed25519.PublicKeySize
