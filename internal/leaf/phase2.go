package leaf

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

type ContactView struct {
	LeafPub     string `json:"leafPub"`
	ServerPub   string `json:"serverPub"`
	DisplayName string `json:"displayName"`
	Note        string `json:"note"`
}

func (s *Service) MuteLeaf(ctx context.Context, leafPub []byte) error {
	return s.store.addLeafMute(ctx, leafPub, s.clock().UnixMilli())
}

func (s *Service) UnmuteLeaf(ctx context.Context, leafPub []byte) error {
	return s.store.removeLeafMute(ctx, leafPub)
}

func (s *Service) IsLeafMuted(ctx context.Context, leafPub []byte) (bool, error) {
	return s.store.isLeafMuted(ctx, leafPub)
}

func (s *Service) BlockRootByLeaf(ctx context.Context, serverID string, targetLeaf []byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	return conn.Call(ctx, protocol.MethodBlockAdd, protocol.BlockParams{TargetLeaf: targetLeaf}, nil)
}

func (s *Service) UnblockRootByLeaf(ctx context.Context, serverID string, targetLeaf []byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	return conn.Call(ctx, protocol.MethodBlockRemove, protocol.BlockParams{TargetLeaf: targetLeaf}, nil)
}

func (s *Service) SetChannelRole(ctx context.Context, serverID string, channelID [16]byte, actorLeaf, targetLeaf []byte, role string) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	return conn.Call(ctx, protocol.MethodChannelSetRole, protocol.ChannelSetRoleParams{
		ChannelID:  channelID,
		ActorLeaf:  actorLeaf,
		TargetLeaf: targetLeaf,
		Role:       role,
	}, nil)
}

func (s *Service) BanLeaf(ctx context.Context, serverID string, channelID [16]byte, actorLeaf, targetLeaf []byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	return conn.Call(ctx, protocol.MethodChannelBan, protocol.ChannelBanParams{
		ChannelID:  channelID,
		ActorLeaf:  actorLeaf,
		TargetLeaf: targetLeaf,
	}, nil)
}

func (s *Service) SetPresence(ctx context.Context, serverID, mode string, hiddenFrom [][]byte) error {
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	return conn.Call(ctx, protocol.MethodPresenceSet, protocol.PresenceSetParams{
		Mode:       mode,
		HiddenFrom: hiddenFrom,
	}, nil)
}

func (s *Service) QueryPresence(ctx context.Context, serverID string, contextChannelID [16]byte, targetLeaf []byte) (string, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return "", err
	}
	var res protocol.PresenceQueryResult
	if err := conn.Call(ctx, protocol.MethodPresenceQuery, protocol.PresenceQueryParams{
		ContextChannelID: contextChannelID,
		TargetLeaf:       targetLeaf,
	}, &res); err != nil {
		return "", err
	}
	return res.State, nil
}

func (s *Service) RetractMessage(ctx context.Context, serverID string, channelID, targetMessageID [16]byte, senderLeaf []byte) error {
	_, leafPriv, err := s.loadLeafPriv(ctx, senderLeaf)
	if err != nil {
		return err
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return err
	}
	nUUID, err := uuid.NewV7()
	if err != nil {
		nUUID = uuid.New()
	}
	notice, err := protocol.SealSigned(protocol.SignKindRetractNotice, leafPriv, protocol.RetractNoticePayload{
		NoticeID:        [16]byte(nUUID),
		ChannelID:       channelID,
		TargetMessageID: targetMessageID,
		RetractedAtMs:   s.clock().UnixMilli(),
	})
	if err != nil {
		return err
	}
	if err := conn.Call(ctx, protocol.MethodMessageRetract, protocol.MessageRetractParams{
		ChannelID:       channelID,
		TargetMessageID: targetMessageID,
		Notice:          notice,
	}, nil); err != nil {
		return err
	}
	return s.store.markMessageRetracted(ctx, serverID, channelID, targetMessageID)
}

func (s *Service) SendCardMessage(ctx context.Context, serverID string, channelID [16]byte, senderLeaf, targetLeaf []byte, cardType string, data map[string]any, fallback string) (MessageView, error) {
	_, leafPriv, err := s.loadLeafPriv(ctx, senderLeaf)
	if err != nil {
		return MessageView{}, err
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return MessageView{}, err
	}
	msgUUID, err := uuid.NewV7()
	if err != nil {
		msgUUID = uuid.New()
	}
	obj, err := protocol.SealSigned(protocol.SignKindCardMessage, leafPriv, protocol.CardMessagePayload{
		MessageID:    [16]byte(msgUUID),
		ChannelID:    channelID,
		CardType:     cardType,
		Version:      1,
		Data:         data,
		FallbackText: fallback,
		SentAtMs:     s.clock().UnixMilli(),
	})
	if err != nil {
		return MessageView{}, err
	}
	var res struct {
		ChannelSeq   uint64 `cbor:"channel_seq"`
		ServerTimeMs int64  `cbor:"server_time_ms"`
	}
	if err := conn.Call(ctx, protocol.MethodMessageSend, protocol.MessageSendParams{
		ChannelID:  channelID,
		TargetLeaf: targetLeaf,
		Object:     obj,
	}, &res); err != nil {
		return MessageView{}, err
	}
	row, _, err := s.persistDelta(ctx, serverID, protocol.DeltaFrame{
		ChannelID:    channelID,
		ChannelSeq:   res.ChannelSeq,
		ServerTimeMs: res.ServerTimeMs,
		TargetLeaf:   targetLeaf,
		Object:       obj,
	})
	if err != nil {
		return MessageView{}, err
	}
	return toMessageView(row), nil
}

func (s *Service) UploadMedia(ctx context.Context, serverID string, channelID [16]byte, uploaderLeaf []byte, contentType string, data []byte) (protocol.MediaUploadResult, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return protocol.MediaUploadResult{}, err
	}
	var res protocol.MediaUploadResult
	err = conn.Call(ctx, protocol.MethodMediaUpload, protocol.MediaUploadParams{
		ChannelID:   channelID,
		Uploader:    uploaderLeaf,
		ContentType: contentType,
		Data:        data,
	}, &res)
	return res, err
}

func (s *Service) DownloadMedia(ctx context.Context, serverID string, channelID, objectID [16]byte, viewerLeaf []byte) (protocol.MediaDownloadResult, error) {
	conn, err := s.getConn(serverID)
	if err != nil {
		return protocol.MediaDownloadResult{}, err
	}
	var res protocol.MediaDownloadResult
	err = conn.Call(ctx, protocol.MethodMediaDownload, protocol.MediaDownloadParams{
		ChannelID:  channelID,
		ViewerLeaf: viewerLeaf,
		ObjectID:   objectID,
	}, &res)
	return res, err
}

func (s *Service) UploadEncryptedMedia(ctx context.Context, serverID string, channelID [16]byte, uploaderLeaf []byte, data []byte) (protocol.MediaUploadResult, []byte, error) {
	fileKey, err := crypto.RandomBytes(crypto.AEADKeySize)
	if err != nil {
		return protocol.MediaUploadResult{}, nil, err
	}
	ct, err := crypto.SealXChaCha(fileKey, data, channelID[:])
	if err != nil {
		crypto.Zeroize(fileKey)
		return protocol.MediaUploadResult{}, nil, err
	}
	res, err := s.UploadMedia(ctx, serverID, channelID, uploaderLeaf, "application/octet-stream", ct)
	if err != nil {
		crypto.Zeroize(fileKey)
		return protocol.MediaUploadResult{}, nil, err
	}
	return res, fileKey, nil
}

func (s *Service) DownloadEncryptedMedia(ctx context.Context, serverID string, channelID, objectID [16]byte, viewerLeaf, fileKey []byte) ([]byte, error) {
	res, err := s.DownloadMedia(ctx, serverID, channelID, objectID, viewerLeaf)
	if err != nil {
		return nil, err
	}
	return crypto.OpenXChaCha(fileKey, res.Data, channelID[:])
}

func (s *Service) ExportContactCard(ctx context.Context, cosigned *protocol.CosignedObject, leafPub []byte, note string) (string, error) {
	leafRow, leafPriv, err := s.loadLeafPriv(ctx, leafPub)
	if err != nil {
		return "", err
	}
	profObj, err := protocol.SealSigned(protocol.SignKindProfile, leafPriv, protocol.ProfilePayload{
		Revision:    leafRow.Revision,
		DisplayName: leafRow.DisplayName,
		UpdatedAtMs: s.clock().UnixMilli(),
	})
	if err != nil {
		return "", err
	}
	return protocol.EncodeContactCard(protocol.ContactCard{
		Identity: cosigned,
		Profile:  profObj,
		Note:     note,
	})
}

func (s *Service) ImportContactCard(ctx context.Context, encoded string, expectedServerPub ed25519.PublicKey) (ContactView, error) {
	card, err := protocol.DecodeContactCard(encoded, expectedServerPub)
	if err != nil {
		return ContactView{}, err
	}
	cosignedBytes, err := protocol.MarshalCBOR(card.Identity)
	if err != nil {
		return ContactView{}, err
	}
	var profBytes []byte
	var displayName string
	if card.Profile != nil {
		profBytes, _ = protocol.MarshalCBOR(card.Profile)
		if prof, err := protocol.DecodeSigned[protocol.ProfilePayload](card.Profile, protocol.SignKindProfile); err == nil {
			displayName = prof.DisplayName
		}
	}
	row := ContactRow{
		LeafPub:       card.Identity.Inner.Signer,
		ServerPub:     card.Identity.ServerSigner,
		DisplayName:   displayName,
		CosignedBytes: cosignedBytes,
		ProfileBytes:  profBytes,
		Note:          card.Note,
		CreatedMs:     s.clock().UnixMilli(),
	}
	if err := s.store.upsertContact(ctx, row); err != nil {
		return ContactView{}, err
	}
	return ContactView{
		LeafPub:     hex.EncodeToString(row.LeafPub),
		ServerPub:   hex.EncodeToString(row.ServerPub),
		DisplayName: row.DisplayName,
		Note:        row.Note,
	}, nil
}

func (s *Service) ListContacts(ctx context.Context) ([]ContactView, error) {
	rows, err := s.store.listContacts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ContactView, 0, len(rows))
	for _, r := range rows {
		out = append(out, ContactView{
			LeafPub:     hex.EncodeToString(r.LeafPub),
			ServerPub:   hex.EncodeToString(r.ServerPub),
			DisplayName: r.DisplayName,
			Note:        r.Note,
		})
	}
	return out, nil
}

func (s *Service) ExportContactCardForServer(ctx context.Context, serverID string, leafPub []byte, note string) (string, error) {
	raw, err := s.store.getLeafRegistration(ctx, serverID, leafPub)
	var cosigned protocol.CosignedObject
	if err == nil {
		if err := protocol.UnmarshalCBOR(raw, &cosigned); err != nil {
			return "", err
		}
		return s.ExportContactCard(ctx, &cosigned, leafPub, note)
	}
	reg, err := s.RegisterLeafOnServer(ctx, serverID, leafPub)
	if err != nil {
		return "", err
	}
	return s.ExportContactCard(ctx, reg, leafPub, note)
}

func (s *Service) ListMutedLeaves(ctx context.Context) ([]string, error) {
	rows, err := s.store.listLeafMutes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, pub := range rows {
		out = append(out, hex.EncodeToString(pub))
	}
	return out, nil
}

func (s *Service) ListStylePacks(ctx context.Context) ([]StylePackView, error) {
	rows, err := s.store.listStylePacks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StylePackView, 0, len(rows))
	for _, r := range rows {
		out = append(out, StylePackView{
			PackID:       r.PackID,
			Enabled:      r.Enabled,
			Priority:     r.Priority,
			ManifestJSON: r.ManifestJSON,
			UpdatedMs:    r.UpdatedMs,
		})
	}
	return out, nil
}

func (s *Service) UpsertStylePack(ctx context.Context, v StylePackView) error {
	if v.PackID == "" || v.ManifestJSON == "" {
		return ErrInvalidConfig
	}
	return s.store.upsertStylePack(ctx, StylePackRow{
		PackID:       v.PackID,
		Enabled:      v.Enabled,
		Priority:     v.Priority,
		ManifestJSON: v.ManifestJSON,
		UpdatedMs:    s.clock().UnixMilli(),
	})
}

func (s *Service) DeleteStylePack(ctx context.Context, packID string) error {
	return s.store.deleteStylePack(ctx, packID)
}

func (s *Service) GetStyleSlotPrefs(ctx context.Context) (map[string]string, error) {
	return s.store.listStyleSlotPrefs(ctx)
}

func (s *Service) SetStyleSlotPref(ctx context.Context, slot, packID string) error {
	if slot == "" {
		return ErrInvalidConfig
	}
	return s.store.setStyleSlotPref(ctx, slot, packID)
}
