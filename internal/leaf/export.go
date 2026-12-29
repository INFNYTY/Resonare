package leaf

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

type BackupHeader struct {
	Version     uint16 `cbor:"v"`
	KDF         string `cbor:"kdf"`
	Cipher      string `cbor:"cipher"`
	Salt        []byte `cbor:"salt"`
	CreatedAtMs int64  `cbor:"ts"`
	RootScoped  bool   `cbor:"scoped,omitempty"`
}

type BackupEnvelope struct {
	HeaderBytes []byte `cbor:"hdr"`
	Ciphertext  []byte `cbor:"ct"`
}

type BackupRootItem struct {
	RootPub   []byte `cbor:"pub"`
	RootPriv  []byte `cbor:"priv"`
	Label     string `cbor:"lbl"`
	CreatedMs int64  `cbor:"ts"`
}

type BackupLeafItem struct {
	LeafPub      []byte `cbor:"pub"`
	RootPub      []byte `cbor:"rp"`
	AgreementPub []byte `cbor:"ap"`
	SignPriv     []byte `cbor:"sp"`
	AgreePriv    []byte `cbor:"agp"`
	Label        string `cbor:"lbl"`
	DisplayName  string `cbor:"name"`
	Revision     uint64 `cbor:"rev"`
	CreatedMs    int64  `cbor:"ts"`
}

type BackupServerItem struct {
	ServerID   string `cbor:"id"`
	ServerPub  []byte `cbor:"pub"`
	HostServer string `cbor:"host"`
	WSURL      string `cbor:"url"`
	RootPub    []byte `cbor:"rp"`
	CreatedMs  int64  `cbor:"ts"`
}

type BackupChannelItem struct {
	ServerID   string   `cbor:"sid"`
	ChannelID  [16]byte `cbor:"ch"`
	HostServer string   `cbor:"host"`
	Slug       string   `cbor:"slug"`
	Kind       string   `cbor:"kind"`
	Title      string   `cbor:"title"`
	LeafPub    []byte   `cbor:"lp"`
	LastSeq    uint64   `cbor:"seq"`
}

type BackupMessageItem struct {
	ServerID     string   `cbor:"sid"`
	ChannelID    [16]byte `cbor:"ch"`
	MessageID    [16]byte `cbor:"mid"`
	ChannelSeq   uint64   `cbor:"seq"`
	ServerTimeMs int64    `cbor:"ts"`
	SenderLeaf   []byte   `cbor:"sl"`
	TargetLeaf   []byte   `cbor:"tl,omitempty"`
	Kind         string   `cbor:"k"`
	Text         string   `cbor:"txt"`
	RawSigned    []byte   `cbor:"raw"`
	Retracted    bool     `cbor:"ret,omitempty"`
}

type BackupDMKeyItem struct {
	ServerID     string   `cbor:"sid"`
	ChannelID    [16]byte `cbor:"ch"`
	RawKey       []byte   `cbor:"key,omitempty"`
	PeerLeaf     []byte   `cbor:"pl"`
	PeerAgreePub []byte   `cbor:"pap,omitempty"`
	State        string   `cbor:"st"`
}

type BackupContactItem struct {
	LeafPub       []byte `cbor:"lp"`
	ServerPub     []byte `cbor:"sp"`
	DisplayName   string `cbor:"name"`
	CosignedBytes []byte `cbor:"cos"`
	ProfileBytes  []byte `cbor:"prof,omitempty"`
	Note          string `cbor:"note"`
	CreatedMs     int64  `cbor:"ts"`
}

type BackupStylePackItem struct {
	PackID       string `cbor:"id"`
	Enabled      bool   `cbor:"on"`
	Priority     int    `cbor:"pri"`
	ManifestJSON string `cbor:"json"`
	UpdatedMs    int64  `cbor:"ts"`
}

type BackupStickerItem struct {
	SHA256      string `cbor:"sha"`
	ContentType string `cbor:"ct"`
	Width       int    `cbor:"w"`
	Height      int    `cbor:"h"`
	Alt         string `cbor:"alt"`
	Data        []byte `cbor:"data"`
}

type BackupPayload struct {
	Roots      []BackupRootItem      `cbor:"roots"`
	Leaves     []BackupLeafItem      `cbor:"leaves"`
	Servers    []BackupServerItem    `cbor:"servers"`
	Channels   []BackupChannelItem   `cbor:"channels"`
	Messages   []BackupMessageItem   `cbor:"messages"`
	DMKeys     []BackupDMKeyItem     `cbor:"dm_keys"`
	Contacts   []BackupContactItem   `cbor:"contacts"`
	Mutes      [][]byte              `cbor:"mutes"`
	StylePacks []BackupStylePackItem `cbor:"packs"`
	SlotPrefs  map[string]string     `cbor:"slots"`
	Stickers   []BackupStickerItem   `cbor:"stickers,omitempty"`
}

type BackupImportSummary struct {
	Roots      int `json:"roots"`
	Leaves     int `json:"leaves"`
	Servers    int `json:"servers"`
	Channels   int `json:"channels"`
	Messages   int `json:"messages"`
	Contacts   int `json:"contacts"`
	StylePacks int `json:"stylePacks"`
	Stickers   int `json:"stickers"`
}

func (s *Service) ExportEncryptedBackup(ctx context.Context, passphrase string, rootPubFilter []byte) ([]byte, error) {
	if passphrase == "" {
		return nil, ErrInvalidConfig
	}
	if !s.vault.IsUnlocked() {
		return nil, ErrVaultLocked
	}
	filterHex := ""
	if len(rootPubFilter) > 0 {
		filterHex = hex.EncodeToString(rootPubFilter)
	}

	rootRows, err := s.store.listRoots(ctx)
	if err != nil {
		return nil, err
	}
	leafRows, err := s.store.listLeaves(ctx)
	if err != nil {
		return nil, err
	}
	srvRows, err := s.store.listServers(ctx)
	if err != nil {
		return nil, err
	}
	chRows, err := s.store.listChannels(ctx, "")
	if err != nil {
		return nil, err
	}
	msgRows, err := s.store.listAllMessages(ctx)
	if err != nil {
		return nil, err
	}
	dmRows, err := s.store.listDMKeys(ctx)
	if err != nil {
		return nil, err
	}
	contactRows, err := s.store.listContacts(ctx)
	if err != nil {
		return nil, err
	}
	mutes, err := s.store.listLeafMutes(ctx)
	if err != nil {
		return nil, err
	}
	packRows, err := s.store.listStylePacks(ctx)
	if err != nil {
		return nil, err
	}
	slotPrefs, err := s.store.listStyleSlotPrefs(ctx)
	if err != nil {
		return nil, err
	}

	allowedRoots := make(map[string]bool)
	var payload BackupPayload
	for _, r := range rootRows {
		rk := hex.EncodeToString(r.RootPub)
		if filterHex != "" && rk != filterHex {
			continue
		}
		priv, err := s.vault.Open(r.SealedPriv, []byte(VaultRootAAD))
		if err != nil {
			return nil, err
		}
		allowedRoots[rk] = true
		payload.Roots = append(payload.Roots, BackupRootItem{
			RootPub:   r.RootPub,
			RootPriv:  priv,
			Label:     r.Label,
			CreatedMs: r.CreatedMs,
		})
	}
	defer func() {
		for i := range payload.Roots {
			crypto.Zeroize(payload.Roots[i].RootPriv)
		}
		for i := range payload.Leaves {
			crypto.Zeroize(payload.Leaves[i].SignPriv)
			crypto.Zeroize(payload.Leaves[i].AgreePriv)
		}
		for i := range payload.DMKeys {
			crypto.Zeroize(payload.DMKeys[i].RawKey)
		}
	}()

	allowedLeaves := make(map[string]bool)
	for _, l := range leafRows {
		if !allowedRoots[hex.EncodeToString(l.RootPub)] {
			continue
		}
		signPriv, err := s.vault.Open(l.SealedSign, []byte(VaultLeafSignAAD))
		if err != nil {
			return nil, err
		}
		agreePriv, err := s.vault.Open(l.SealedAgree, []byte(VaultLeafAgreeAAD))
		if err != nil {
			return nil, err
		}
		allowedLeaves[hex.EncodeToString(l.LeafPub)] = true
		payload.Leaves = append(payload.Leaves, BackupLeafItem{
			LeafPub:      l.LeafPub,
			RootPub:      l.RootPub,
			AgreementPub: l.AgreementPub,
			SignPriv:     signPriv,
			AgreePriv:    agreePriv,
			Label:        l.Label,
			DisplayName:  l.DisplayName,
			Revision:     l.Revision,
			CreatedMs:    l.CreatedMs,
		})
	}

	allowedServers := make(map[string]bool)
	for _, sv := range srvRows {
		if !allowedRoots[hex.EncodeToString(sv.RootPub)] {
			continue
		}
		allowedServers[sv.ServerID] = true
		payload.Servers = append(payload.Servers, BackupServerItem{
			ServerID:   sv.ServerID,
			ServerPub:  sv.ServerPub,
			HostServer: sv.HostServer,
			WSURL:      sv.WSURL,
			RootPub:    sv.RootPub,
			CreatedMs:  sv.CreatedMs,
		})
	}

	allowedChannels := make(map[string]bool)
	for _, ch := range chRows {
		if !allowedServers[ch.ServerID] || !allowedLeaves[hex.EncodeToString(ch.LeafPub)] {
			continue
		}
		allowedChannels[memberCacheKey(ch.ServerID, ch.ChannelID)] = true
		payload.Channels = append(payload.Channels, BackupChannelItem{
			ServerID:   ch.ServerID,
			ChannelID:  ch.ChannelID,
			HostServer: ch.HostServer,
			Slug:       ch.Slug,
			Kind:       ch.Kind,
			Title:      ch.Title,
			LeafPub:    ch.LeafPub,
			LastSeq:    ch.LastSeq,
		})
	}

	for _, m := range msgRows {
		if !allowedChannels[memberCacheKey(m.ServerID, m.ChannelID)] {
			continue
		}
		payload.Messages = append(payload.Messages, BackupMessageItem{
			ServerID:     m.ServerID,
			ChannelID:    m.ChannelID,
			MessageID:    m.MessageID,
			ChannelSeq:   m.ChannelSeq,
			ServerTimeMs: m.ServerTimeMs,
			SenderLeaf:   m.SenderLeaf,
			TargetLeaf:   m.TargetLeaf,
			Kind:         m.Kind,
			Text:         m.Text,
			RawSigned:    m.RawSigned,
			Retracted:    m.Retracted,
		})
	}

	for _, dm := range dmRows {
		if !allowedChannels[memberCacheKey(dm.ServerID, dm.ChannelID)] {
			continue
		}
		var rawKey []byte
		if len(dm.SealedKey) > 0 {
			rawKey, err = s.vault.Open(dm.SealedKey, []byte(VaultDMKeyAAD))
			if err != nil {
				return nil, err
			}
		}
		payload.DMKeys = append(payload.DMKeys, BackupDMKeyItem{
			ServerID:     dm.ServerID,
			ChannelID:    dm.ChannelID,
			RawKey:       rawKey,
			PeerLeaf:     dm.PeerLeaf,
			PeerAgreePub: dm.PeerAgreePub,
			State:        dm.State,
		})
	}

	if filterHex == "" {
		for _, c := range contactRows {
			payload.Contacts = append(payload.Contacts, BackupContactItem{
				LeafPub:       c.LeafPub,
				ServerPub:     c.ServerPub,
				DisplayName:   c.DisplayName,
				CosignedBytes: c.CosignedBytes,
				ProfileBytes:  c.ProfileBytes,
				Note:          c.Note,
				CreatedMs:     c.CreatedMs,
			})
		}
		payload.Mutes = mutes
		for _, p := range packRows {
			payload.StylePacks = append(payload.StylePacks, BackupStylePackItem{
				PackID:       p.PackID,
				Enabled:      p.Enabled,
				Priority:     p.Priority,
				ManifestJSON: p.ManifestJSON,
				UpdatedMs:    p.UpdatedMs,
			})
		}
		payload.SlotPrefs = slotPrefs
		if favs, fErr := s.store.listFavoriteStickers(ctx); fErr == nil {
			for _, st := range favs {
				p, pErr := s.stickerFilePath(st.SHA256)
				if pErr != nil {
					continue
				}
				rawBlob, rErr := os.ReadFile(p)
				if rErr != nil || len(rawBlob) == 0 {
					continue
				}
				payload.Stickers = append(payload.Stickers, BackupStickerItem{
					SHA256:      st.SHA256,
					ContentType: st.ContentType,
					Width:       st.Width,
					Height:      st.Height,
					Alt:         st.Alt,
					Data:        rawBlob,
				})
			}
		}
	}

	salt, err := crypto.RandomBytes(crypto.Argon2SaltSize)
	if err != nil {
		return nil, err
	}
	key := crypto.DerivePassphraseKey([]byte(passphrase), salt)
	defer crypto.Zeroize(key)

	header := BackupHeader{
		Version:     BackupFormatVersion,
		KDF:         BackupKDFName,
		Cipher:      BackupCipherName,
		Salt:        salt,
		CreatedAtMs: s.clock().UnixMilli(),
		RootScoped:  filterHex != "",
	}
	headerBytes, err := protocol.MarshalCBOR(header)
	if err != nil {
		return nil, err
	}
	plain, err := protocol.MarshalCBOR(payload)
	if err != nil {
		return nil, err
	}
	defer crypto.Zeroize(plain)

	ct, err := crypto.SealXChaCha(key, plain, headerBytes)
	if err != nil {
		return nil, err
	}
	envBytes, err := protocol.MarshalCBOR(BackupEnvelope{
		HeaderBytes: headerBytes,
		Ciphertext:  ct,
	})
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(BackupMagic)+len(envBytes))
	out = append(out, BackupMagic...)
	out = append(out, envBytes...)
	return out, nil
}

func (s *Service) ImportEncryptedBackup(ctx context.Context, data []byte, passphrase string) (BackupImportSummary, error) {
	var summary BackupImportSummary
	if !s.vault.IsUnlocked() {
		return summary, ErrVaultLocked
	}
	if !bytes.HasPrefix(data, []byte(BackupMagic)) {
		return summary, ErrInvalidBackup
	}
	var env BackupEnvelope
	if err := protocol.UnmarshalCBOR(data[len(BackupMagic):], &env); err != nil {
		return summary, ErrInvalidBackup
	}
	var header BackupHeader
	if err := protocol.UnmarshalCBOR(env.HeaderBytes, &header); err != nil {
		return summary, ErrInvalidBackup
	}
	if header.Version != BackupFormatVersion || len(header.Salt) != crypto.Argon2SaltSize {
		return summary, ErrInvalidBackup
	}
	key := crypto.DerivePassphraseKey([]byte(passphrase), header.Salt)
	defer crypto.Zeroize(key)

	plain, err := crypto.OpenXChaCha(key, env.Ciphertext, env.HeaderBytes)
	if err != nil {
		return summary, ErrWrongPassphrase
	}
	defer crypto.Zeroize(plain)

	var payload BackupPayload
	if err := protocol.UnmarshalCBOR(plain, &payload); err != nil {
		return summary, ErrInvalidBackup
	}

	for _, r := range payload.Roots {
		if _, err := s.store.getRoot(ctx, r.RootPub); err == nil {
			continue
		}
		sealed, err := s.vault.Seal(r.RootPriv, []byte(VaultRootAAD))
		if err != nil {
			return summary, err
		}
		if err := s.store.insertRoot(ctx, RootRow{
			RootPub:    r.RootPub,
			SealedPriv: sealed,
			Label:      r.Label,
			CreatedMs:  r.CreatedMs,
		}); err != nil {
			return summary, err
		}
		summary.Roots++
	}

	for _, l := range payload.Leaves {
		if _, err := s.store.getLeaf(ctx, l.LeafPub); err == nil {
			continue
		}
		sealedSign, err := s.vault.Seal(l.SignPriv, []byte(VaultLeafSignAAD))
		if err != nil {
			return summary, err
		}
		sealedAgree, err := s.vault.Seal(l.AgreePriv, []byte(VaultLeafAgreeAAD))
		if err != nil {
			return summary, err
		}
		if err := s.store.insertLeaf(ctx, LeafRow{
			LeafPub:      l.LeafPub,
			RootPub:      l.RootPub,
			AgreementPub: l.AgreementPub,
			SealedSign:   sealedSign,
			SealedAgree:  sealedAgree,
			Label:        l.Label,
			DisplayName:  l.DisplayName,
			Revision:     l.Revision,
			CreatedMs:    l.CreatedMs,
		}); err != nil {
			return summary, err
		}
		summary.Leaves++
	}

	serverIDRemap := make(map[string]string)
	remapServerID := func(id string) string {
		if mapped, ok := serverIDRemap[id]; ok {
			return mapped
		}
		return id
	}
	for _, sv := range payload.Servers {
		targetID := sv.ServerID
		if existing, err := s.store.getServer(ctx, targetID); err == nil && len(existing.RootPub) > 0 && !bytes.Equal(existing.RootPub, sv.RootPub) {
			resolvedID, rErr := s.resolveServerBindingID(ctx, sv.ServerPub, sv.RootPub)
			if rErr != nil {
				return summary, rErr
			}
			serverIDRemap[sv.ServerID] = resolvedID
			targetID = resolvedID
		}
		if err := s.store.upsertServer(ctx, ServerRow{
			ServerID:   targetID,
			ServerPub:  sv.ServerPub,
			HostServer: sv.HostServer,
			WSURL:      sv.WSURL,
			RootPub:    sv.RootPub,
			CreatedMs:  sv.CreatedMs,
		}); err != nil {
			return summary, err
		}
		summary.Servers++
	}

	for _, ch := range payload.Channels {
		if err := s.store.upsertChannel(ctx, ChannelRow{
			ServerID:   remapServerID(ch.ServerID),
			ChannelID:  ch.ChannelID,
			HostServer: ch.HostServer,
			Slug:       ch.Slug,
			Kind:       ch.Kind,
			Title:      ch.Title,
			LeafPub:    ch.LeafPub,
			LastSeq:    ch.LastSeq,
		}); err != nil {
			return summary, err
		}
		summary.Channels++
	}

	for _, m := range payload.Messages {
		sid := remapServerID(m.ServerID)
		inserted, err := s.store.insertMessageDedup(ctx, MessageRow{
			ServerID:     sid,
			ChannelID:    m.ChannelID,
			MessageID:    m.MessageID,
			ChannelSeq:   m.ChannelSeq,
			ServerTimeMs: m.ServerTimeMs,
			SenderLeaf:   m.SenderLeaf,
			TargetLeaf:   m.TargetLeaf,
			Kind:         m.Kind,
			Text:         m.Text,
			RawSigned:    m.RawSigned,
			Retracted:    m.Retracted,
		})
		if err != nil {
			return summary, err
		}
		if m.Retracted {
			_ = s.store.markMessageRetracted(ctx, sid, m.ChannelID, m.MessageID)
		}
		if inserted {
			summary.Messages++
		}
	}

	for _, dm := range payload.DMKeys {
		sid := remapServerID(dm.ServerID)
		if dm.State == "destroyed" {
			_ = s.store.upsertDMKey(ctx, DMKeyRow{
				ServerID:     sid,
				ChannelID:    dm.ChannelID,
				PeerLeaf:     dm.PeerLeaf,
				PeerAgreePub: dm.PeerAgreePub,
				State:        "destroyed",
			})
			_ = s.store.clearDMKeySecret(ctx, sid, dm.ChannelID, "destroyed")
			continue
		}
		var sealed []byte
		if len(dm.RawKey) > 0 {
			var err error
			sealed, err = s.vault.Seal(dm.RawKey, []byte(VaultDMKeyAAD))
			if err != nil {
				return summary, err
			}
		}
		_ = s.store.upsertDMKey(ctx, DMKeyRow{
			ServerID:     sid,
			ChannelID:    dm.ChannelID,
			SealedKey:    sealed,
			PeerLeaf:     dm.PeerLeaf,
			PeerAgreePub: dm.PeerAgreePub,
			State:        dm.State,
		})
	}

	for _, c := range payload.Contacts {
		if err := s.store.upsertContact(ctx, ContactRow{
			LeafPub:       c.LeafPub,
			ServerPub:     c.ServerPub,
			DisplayName:   c.DisplayName,
			CosignedBytes: c.CosignedBytes,
			ProfileBytes:  c.ProfileBytes,
			Note:          c.Note,
			CreatedMs:     c.CreatedMs,
		}); err != nil {
			return summary, err
		}
		summary.Contacts++
	}

	for _, pub := range payload.Mutes {
		_ = s.store.addLeafMute(ctx, pub, s.clock().UnixMilli())
	}

	for _, p := range payload.StylePacks {
		if err := s.store.upsertStylePack(ctx, StylePackRow{
			PackID:       p.PackID,
			Enabled:      p.Enabled,
			Priority:     p.Priority,
			ManifestJSON: p.ManifestJSON,
			UpdatedMs:    p.UpdatedMs,
		}); err != nil {
			return summary, err
		}
		summary.StylePacks++
	}

	for slot, packID := range payload.SlotPrefs {
		_ = s.store.setStyleSlotPref(ctx, slot, packID)
	}

	for _, st := range payload.Stickers {
		if len(st.Data) == 0 || len(st.Data) > MaxStickerBytes {
			continue
		}
		if err := s.persistStickerFile(ctx, st.SHA256, st.ContentType, st.Data, st.Width, st.Height, st.Alt, true); err == nil {
			summary.Stickers++
		}
	}

	return summary, nil
}

func (s *Service) ExportChannelArchiveJSON(ctx context.Context, serverID string, channelID [16]byte) ([]byte, error) {
	ch, err := s.store.getChannel(ctx, serverID, channelID)
	if err != nil {
		return nil, err
	}
	msgs, err := s.ListMessages(ctx, serverID, channelID)
	if err != nil {
		return nil, err
	}
	doc := map[string]any{
		"format":       "resonare-archive-v2",
		"exportedAtMs": s.clock().UnixMilli(),
		"channel": ChannelView{
			ServerID:   ch.ServerID,
			ChannelID:  hex.EncodeToString(ch.ChannelID[:]),
			HostServer: ch.HostServer,
			Slug:       ch.Slug,
			Kind:       ch.Kind,
			Title:      ch.Title,
			LeafPub:    hex.EncodeToString(ch.LeafPub),
			LastSeq:    ch.LastSeq,
		},
		"messages": msgs,
	}
	return json.MarshalIndent(doc, "", "  ")
}

func (s *Service) ExportChannelArchiveMarkdown(ctx context.Context, serverID string, channelID [16]byte) (string, error) {
	ch, err := s.store.getChannel(ctx, serverID, channelID)
	if err != nil {
		return "", err
	}
	msgs, err := s.ListMessages(ctx, serverID, channelID)
	if err != nil {
		return "", err
	}
	names := make(map[string]string)
	if leaves, err := s.store.listLeaves(ctx); err == nil {
		for _, l := range leaves {
			names[hex.EncodeToString(l.LeafPub)] = l.DisplayName
		}
	}
	if contacts, err := s.store.listContacts(ctx); err == nil {
		for _, c := range contacts {
			if c.DisplayName != "" {
				names[hex.EncodeToString(c.LeafPub)] = c.DisplayName
			}
		}
	}

	var b strings.Builder
	title := ch.Title
	if title == "" {
		title = ch.Slug
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "- Channel: `%s@%s` (%s)\n", ch.Slug, ch.HostServer, ch.Kind)
	fmt.Fprintf(&b, "- Exported: `%s`\n", s.clock().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "- Messages: %d\n\n---\n\n", len(msgs))

	for _, m := range msgs {
		ts := time.UnixMilli(m.ServerTimeMs).UTC().Format("2006-01-02 15:04:05 UTC")
		sender := m.SenderLeaf
		if len(sender) > 10 {
			sender = sender[:10]
		}
		if dn := names[m.SenderLeaf]; dn != "" {
			sender = dn
		}
		tag := ""
		if m.TargetLeaf != "" {
			tag = " *(directed)*"
		}
		if m.Encrypted {
			tag += " *(e2ee)*"
		}
		fmt.Fprintf(&b, "### %s · `%s`%s (#%d)\n\n", sender, ts, tag, m.ChannelSeq)
		if m.Retracted {
			b.WriteString("*[retracted]*\n\n")
			continue
		}
		if m.Sticker != nil {
			alt := m.Sticker.Alt
			if alt == "" {
				alt = "sticker"
			}
			fmt.Fprintf(&b, "*[%s: `%s`]*\n\n", alt, m.Sticker.SHA256)
			continue
		}
		if m.Card != nil {
			fmt.Fprintf(&b, "> Card `%s`: %s\n\n", m.Card.CardType, m.Card.FallbackText)
			continue
		}
		if m.Text != "" {
			fmt.Fprintf(&b, "%s\n\n", m.Text)
		}
		if len(m.AttachmentIDs) > 0 {
			fmt.Fprintf(&b, "*[Attachments: %s]*\n\n", strings.Join(m.AttachmentIDs, ", "))
		}
	}
	return b.String(), nil
}