package leaf

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

type DMAttachmentRef struct {
	ObjectID    string `json:"objectId"`
	FileKey     string `json:"fileKey"`
	ContentType string `json:"contentType"`
}

type dmEnvelopeAttachment struct {
	ObjectID    [16]byte `cbor:"oid"`
	FileKey     []byte   `cbor:"fk"`
	ContentType string   `cbor:"ct"`
}

type dmEnvelopePayload struct {
	Text        string                 `cbor:"txt"`
	ReplyTo     []byte                 `cbor:"re,omitempty"`
	Attachments []dmEnvelopeAttachment `cbor:"att,omitempty"`
}

func encodeDMPlaintext(text string, replyTo []byte, atts []dmEnvelopeAttachment) (string, []byte, error) {
	if len(replyTo) == 0 && len(atts) == 0 {
		return text, []byte(text), nil
	}
	raw, err := protocol.MarshalCBOR(dmEnvelopePayload{
		Text:        text,
		ReplyTo:     replyTo,
		Attachments: atts,
	})
	if err != nil {
		return "", nil, err
	}
	out := make([]byte, 0, len(DMContentPrefixV2)+len(raw))
	out = append(out, []byte(DMContentPrefixV2)...)
	out = append(out, raw...)
	return text, out, nil
}

func decodeDMPlaintext(plain []byte) (string, []byte, []dmEnvelopeAttachment) {
	if bytes.HasPrefix(plain, []byte(DMContentPrefixV2)) {
		var env dmEnvelopePayload
		if protocol.UnmarshalCBOR(plain[len(DMContentPrefixV2):], &env) == nil {
			return env.Text, env.ReplyTo, env.Attachments
		}
	}
	return string(plain), nil, nil
}

func (s *Service) resolveServerHost(ctx context.Context, serverID string) string {
	if conn, err := s.getConn(serverID); err == nil {
		if h := conn.HostServer(); h != "" {
			return h
		}
	}
	if row, err := s.store.getServer(ctx, serverID); err == nil && row.HostServer != "" {
		return row.HostServer
	}
	return serverID
}

func (s *Service) lookupPeerAgreePub(ctx context.Context, serverID string, peerLeaf []byte) []byte {
	if c, err := s.store.getContact(ctx, peerLeaf); err == nil && len(c.CosignedBytes) > 0 {
		var cosigned protocol.CosignedObject
		if protocol.UnmarshalCBOR(c.CosignedBytes, &cosigned) == nil && cosigned.Inner != nil {
			var id protocol.LeafIdentityPayload
			if protocol.UnmarshalCBOR(cosigned.Inner.Payload, &id) == nil && len(id.AgreementPub) == crypto.X25519KeySize {
				return id.AgreementPub
			}
		}
	}
	s.mu.RLock()
	agree := s.peerAgree[hex.EncodeToString(peerLeaf)]
	s.mu.RUnlock()
	if len(agree) == crypto.X25519KeySize {
		return append([]byte(nil), agree...)
	}
	return nil
}

func (s *Service) cachePeerAgreePub(leafPub, agreePub []byte) {
	if len(leafPub) == 0 || len(agreePub) != crypto.X25519KeySize {
		return
	}
	s.mu.Lock()
	if s.peerAgree == nil {
		s.peerAgree = make(map[string][]byte)
	}
	s.peerAgree[hex.EncodeToString(leafPub)] = append([]byte(nil), agreePub...)
	s.mu.Unlock()
}

func (s *Service) cachePeerName(leafPub []byte, name string) {
	clean := strings.TrimSpace(name)
	if len(leafPub) == 0 || clean == "" {
		return
	}
	s.mu.Lock()
	if s.peerNames == nil {
		s.peerNames = make(map[string]string)
	}
	s.peerNames[hex.EncodeToString(leafPub)] = clean
	s.mu.Unlock()
}

func (s *Service) lookupPeerName(ctx context.Context, leafPub []byte) string {
	if len(leafPub) == 0 {
		return ""
	}
	if l, err := s.store.getLeaf(ctx, leafPub); err == nil && strings.TrimSpace(l.DisplayName) != "" {
		return strings.TrimSpace(l.DisplayName)
	}
	if c, err := s.store.getContact(ctx, leafPub); err == nil && strings.TrimSpace(c.DisplayName) != "" {
		return strings.TrimSpace(c.DisplayName)
	}
	s.mu.RLock()
	name := s.peerNames[hex.EncodeToString(leafPub)]
	s.mu.RUnlock()
	return name
}

func verifySignedProfileName(leafPub []byte, prof *protocol.SignedObject) string {
	if prof == nil || len(leafPub) == 0 || prof.Kind != protocol.SignKindProfile {
		return ""
	}
	if !bytes.Equal(prof.Signer, leafPub) || protocol.VerifySigned(prof) != nil {
		return ""
	}
	var payload protocol.ProfilePayload
	if protocol.UnmarshalCBOR(prof.Payload, &payload) != nil {
		return ""
	}
	return strings.TrimSpace(payload.DisplayName)
}

func (s *Service) RequestDM(ctx context.Context, serverID string, initiatorLeaf, targetLeaf, targetAgreePub []byte) (protocol.DMRequestResult, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return protocol.DMRequestResult{}, err
	}
	if len(targetAgreePub) == 0 {
		targetAgreePub = s.lookupPeerAgreePub(ctx, serverID, targetLeaf)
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
		HostServer: s.resolveServerHost(ctx, serverID),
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
	if len(peerAgreePub) == 0 {
		peerAgreePub = s.lookupPeerAgreePub(ctx, serverID, peerLeaf)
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
		HostServer: s.resolveServerHost(ctx, serverID),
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
	if err := conn.Call(ctx, protocol.MethodDMReject, protocol.DMRejectParams{
		ChannelID: channelID,
		LeafPub:   receiverLeaf,
		Silent:    silent,
	}, nil); err != nil {
		return err
	}
	_ = s.store.updateDMKeyState(ctx, serverID, channelID, protocol.DMStateRejected)
	return nil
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
	return s.SendDMMessageWithOptions(ctx, serverID, channelID, senderLeaf, text, nil, nil, allowPlaintextIfForbidden)
}

func (s *Service) SendDMMessageWithOptions(ctx context.Context, serverID string, channelID [16]byte, senderLeaf []byte, text string, replyTo []byte, attachments []DMAttachmentRef, allowPlaintextIfForbidden bool) (MessageView, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return MessageView{}, err
	}
	dmRow, err := s.store.getDMKey(ctx, serverID, channelID)
	if err != nil {
		return MessageView{}, err
	}
	if dmRow.State == protocol.DMStateDestroyed || dmRow.State == protocol.DMStateRejected || dmRow.State == protocol.DMStateExpired {
		return MessageView{}, errors.New("leaf: dm session is not active")
	}
	pol, ok := conn.Policy()
	if !ok {
		return MessageView{}, ErrNotConnected
	}
	if !pol.AllowDME2EE {
		if !allowPlaintextIfForbidden {
			return MessageView{}, ErrE2EEForbiddenByPolicy
		}
		attIDs := make([][16]byte, 0, len(attachments))
		for _, a := range attachments {
			if id, idErr := decodeHexID(a.ObjectID); idErr == nil {
				attIDs = append(attIDs, id)
			}
		}
		return s.SendMessageWithOptions(ctx, SendMessageOptions{
			ServerID:      serverID,
			ChannelID:     channelID,
			SenderLeaf:    senderLeaf,
			Text:          text,
			ReplyTo:       replyTo,
			AttachmentIDs: attIDs,
		})
	}

	_, leafPriv, err := s.loadLeafPriv(ctx, senderLeaf)
	if err != nil {
		return MessageView{}, err
	}

	var symKey []byte
	var ephPub, wrapped []byte
	var pendingSealedKey []byte
	if len(dmRow.SealedKey) == 0 {
		symKey, err = crypto.RandomBytes(crypto.AEADKeySize)
		if err != nil {
			return MessageView{}, err
		}
		defer crypto.Zeroize(symKey)
		peerAgree := dmRow.PeerAgreePub
		if len(peerAgree) == 0 {
			peerAgree = s.lookupPeerAgreePub(ctx, serverID, dmRow.PeerLeaf)
		}
		recipPub, err := crypto.ParseAgreementPublicKey(peerAgree)
		if err != nil {
			return MessageView{}, err
		}
		ephPub, wrapped, err = crypto.WrapKeyECIES(recipPub, symKey)
		if err != nil {
			return MessageView{}, err
		}
		pendingSealedKey, err = s.vault.Seal(symKey, []byte(VaultDMKeyAAD))
		if err != nil {
			return MessageView{}, err
		}
		dmRow.PeerAgreePub = peerAgree
	} else {
		symKey, err = s.vault.Open(dmRow.SealedKey, []byte(VaultDMKeyAAD))
		if err != nil {
			return MessageView{}, err
		}
		defer crypto.Zeroize(symKey)
	}

	envAtts := make([]dmEnvelopeAttachment, 0, len(attachments))
	attIDHexes := make([]string, 0, len(attachments))
	for _, a := range attachments {
		oid, oidErr := decodeHexID(a.ObjectID)
		fk, fkErr := hex.DecodeString(a.FileKey)
		if oidErr != nil || fkErr != nil || len(fk) != crypto.AEADKeySize {
			continue
		}
		envAtts = append(envAtts, dmEnvelopeAttachment{
			ObjectID:    oid,
			FileKey:     fk,
			ContentType: a.ContentType,
		})
		attIDHexes = append(attIDHexes, a.ObjectID)
		if sealedFK, sealErr := s.vault.Seal(fk, []byte(VaultDMKeyAAD)); sealErr == nil {
			_ = s.store.upsertDMMediaKey(ctx, serverID, channelID, oid, sealedFK, a.ContentType)
		}
	}

	displayText, plainBytes, err := encodeDMPlaintext(text, replyTo, envAtts)
	if err != nil {
		return MessageView{}, err
	}
	ct, err := crypto.SealXChaCha(symKey, plainBytes, channelID[:])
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
	if len(pendingSealedKey) > 0 {
		dmRow.SealedKey = pendingSealedKey
		_ = s.store.upsertDMKey(ctx, dmRow)
	}
	row, inserted, err := s.persistDelta(ctx, serverID, protocol.DeltaFrame{
		ChannelID:    channelID,
		ChannelSeq:   res.ChannelSeq,
		ServerTimeMs: res.ServerTimeMs,
		Object:       obj,
	})
	if err != nil {
		return MessageView{}, err
	}
	row.Text = displayText
	view := toMessageView(row)
	view.Text = displayText
	view.Encrypted = true
	if len(replyTo) > 0 {
		view.ReplyTo = hex.EncodeToString(replyTo)
	}
	if len(attIDHexes) > 0 {
		view.AttachmentIDs = attIDHexes
	}
	if inserted {
		s.bus.Publish(Event{Type: EventDelta, TimeMs: s.clock().UnixMilli(), Data: view})
	}
	return view, nil
}

func (s *Service) decryptDMObject(ctx context.Context, serverID string, channelID [16]byte, obj *protocol.SignedObject) ([16]byte, string, error) {
	payload, err := protocol.DecodeSigned[protocol.EncryptedDMPayload](obj, protocol.SignKindEncryptedDM)
	if err != nil {
		return [16]byte{}, "", err
	}
	if payload.ChannelID != channelID {
		return payload.MessageID, "", protocol.ErrInvalidSignature
	}
	dmRow, dmErr := s.store.getDMKey(ctx, serverID, channelID)
	if dmErr == nil && dmRow.State == protocol.DMStateDestroyed {
		return payload.MessageID, "", ErrNotFound
	}
	unwrapFromPayload := func() ([]byte, error) {
		ch, err := s.store.getChannel(ctx, serverID, channelID)
		if err != nil {
			return nil, err
		}
		leafRow, err := s.store.getLeaf(ctx, ch.LeafPub)
		if err != nil {
			return nil, err
		}
		agrRaw, err := s.vault.Open(leafRow.SealedAgree, []byte(VaultLeafAgreeAAD))
		if err != nil {
			return nil, err
		}
		defer crypto.Zeroize(agrRaw)
		agrPriv, err := crypto.ParseAgreementPrivateKey(agrRaw)
		if err != nil {
			return nil, err
		}
		symKey, err := crypto.UnwrapKeyECIES(agrPriv, payload.EphemeralPub, payload.WrappedChannelKey)
		if err != nil {
			return nil, err
		}
		sealedSym, sealErr := s.vault.Seal(symKey, []byte(VaultDMKeyAAD))
		if sealErr == nil {
			_ = s.store.upsertDMKey(ctx, DMKeyRow{
				ServerID:  serverID,
				ChannelID: channelID,
				SealedKey: sealedSym,
				PeerLeaf:  obj.Signer,
				State:     protocol.DMStateActive,
			})
		}
		return symKey, nil
	}

	var plain []byte
	var openErr error
	if dmErr == nil && len(dmRow.SealedKey) > 0 {
		symKey, err := s.vault.Open(dmRow.SealedKey, []byte(VaultDMKeyAAD))
		if err == nil {
			plain, openErr = crypto.OpenXChaCha(symKey, payload.Ciphertext, channelID[:])
			crypto.Zeroize(symKey)
		} else {
			openErr = err
		}
	} else {
		openErr = ErrNotFound
	}

	if openErr != nil && len(payload.EphemeralPub) > 0 && len(payload.WrappedChannelKey) > 0 {
		symKey, unwrapErr := unwrapFromPayload()
		if unwrapErr != nil {
			return payload.MessageID, "", unwrapErr
		}
		defer crypto.Zeroize(symKey)
		plain, openErr = crypto.OpenXChaCha(symKey, payload.Ciphertext, channelID[:])
	}
	if openErr != nil {
		return payload.MessageID, "", openErr
	}

	text, _, atts := decodeDMPlaintext(plain)
	for _, a := range atts {
		if len(a.FileKey) == crypto.AEADKeySize {
			if sealedFK, sealErr := s.vault.Seal(a.FileKey, []byte(VaultDMKeyAAD)); sealErr == nil {
				_ = s.store.upsertDMMediaKey(ctx, serverID, channelID, a.ObjectID, sealedFK, a.ContentType)
			}
		}
	}
	return payload.MessageID, text, nil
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
			PeerName:     s.lookupPeerName(ctx, r.PeerLeaf),
			PeerAgreePub: agree,
			State:        r.State,
			HasKey:       len(r.SealedKey) > 0,
		})
	}
	return out, nil
}

var _ = ed25519.PublicKeySize
