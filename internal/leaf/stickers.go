package leaf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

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

type stickerRow struct {
	SHA256      string
	ContentType string
	Width       int
	Height      int
	Alt         string
	Favorite    bool
	SizeBytes   int64
	LastUsedMs  int64
	CreatedMs   int64
}

func isAllowedStickerMIME(ct string) bool {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	switch strings.ToLower(mt) {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif":
		return true
	default:
		return false
	}
}

func normalizeStickerMIME(declared string, data []byte) (string, error) {
	sniffed := http.DetectContentType(data)
	if isAllowedStickerMIME(sniffed) {
		mt, _, _ := mime.ParseMediaType(sniffed)
		return strings.ToLower(mt), nil
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		brand := string(data[8:12])
		if brand == "avif" || brand == "avis" {
			return "image/avif", nil
		}
	}
	if isAllowedStickerMIME(declared) {
		mt, _, _ := mime.ParseMediaType(declared)
		if !strings.HasPrefix(sniffed, "text/") && !strings.Contains(sniffed, "xml") && !strings.Contains(sniffed, "html") {
			return strings.ToLower(mt), nil
		}
	}
	return "", ErrInvalidConfig
}

func (s *Service) stickerDir() string {
	return filepath.Join(s.cfg.DataDir, StickerDirName)
}

func (s *Service) stickerFilePath(shaHex string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(shaHex))
	if len(clean) != 64 {
		return "", ErrInvalidConfig
	}
	if _, err := hex.DecodeString(clean); err != nil {
		return "", ErrInvalidConfig
	}
	return filepath.Join(s.stickerDir(), clean+".bin"), nil
}

func (s *localStore) upsertSticker(ctx context.Context, r stickerRow) error {
	fav := 0
	if r.Favorite {
		fav = 1
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO stickers (sha256, content_type, width, height, alt, favorite, size_bytes, last_used_ms, created_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (sha256) DO UPDATE SET
		   content_type = CASE WHEN excluded.content_type != '' THEN excluded.content_type ELSE stickers.content_type END,
		   width = CASE WHEN excluded.width > 0 THEN excluded.width ELSE stickers.width END,
		   height = CASE WHEN excluded.height > 0 THEN excluded.height ELSE stickers.height END,
		   alt = CASE WHEN excluded.alt != '' THEN excluded.alt ELSE stickers.alt END,
		   favorite = CASE WHEN excluded.favorite = 1 THEN 1 ELSE stickers.favorite END,
		   size_bytes = CASE WHEN excluded.size_bytes > 0 THEN excluded.size_bytes ELSE stickers.size_bytes END,
		   last_used_ms = excluded.last_used_ms`,
		r.SHA256, r.ContentType, r.Width, r.Height, r.Alt, fav, r.SizeBytes, r.LastUsedMs, r.CreatedMs,
	)
	return err
}

func (s *localStore) getSticker(ctx context.Context, shaHex string) (stickerRow, error) {
	var r stickerRow
	var fav int
	err := s.db.QueryRowContext(
		ctx,
		`SELECT sha256, content_type, width, height, alt, favorite, size_bytes, last_used_ms, created_ms
		 FROM stickers WHERE sha256 = ?`,
		shaHex,
	).Scan(&r.SHA256, &r.ContentType, &r.Width, &r.Height, &r.Alt, &fav, &r.SizeBytes, &r.LastUsedMs, &r.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	r.Favorite = fav != 0
	return r, err
}

func (s *localStore) setStickerFavorite(ctx context.Context, shaHex string, favorite bool, nowMs int64) error {
	fav := 0
	if favorite {
		fav = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE stickers SET favorite = ?, last_used_ms = ? WHERE sha256 = ?`, fav, nowMs, shaHex)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *localStore) listFavoriteStickers(ctx context.Context) ([]stickerRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT sha256, content_type, width, height, alt, favorite, size_bytes, last_used_ms, created_ms
		 FROM stickers WHERE favorite = 1 ORDER BY last_used_ms DESC, created_ms DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []stickerRow
	for rows.Next() {
		var r stickerRow
		var fav int
		if err := rows.Scan(&r.SHA256, &r.ContentType, &r.Width, &r.Height, &r.Alt, &fav, &r.SizeBytes, &r.LastUsedMs, &r.CreatedMs); err != nil {
			return nil, err
		}
		r.Favorite = fav != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *localStore) touchSticker(ctx context.Context, shaHex string, nowMs int64) {
	_, _ = s.db.ExecContext(ctx, `UPDATE stickers SET last_used_ms = ? WHERE sha256 = ?`, nowMs, shaHex)
}

func (s *localStore) evictNonFavoriteStickers(ctx context.Context, maxBytes int64) ([]string, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM stickers`).Scan(&total); err != nil || total <= maxBytes {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT sha256, size_bytes FROM stickers WHERE favorite = 0 ORDER BY last_used_ms ASC`)
	if err != nil {
		return nil, err
	}
	var evicted []string
	for rows.Next() && total > maxBytes {
		var sha string
		var sz int64
		if err := rows.Scan(&sha, &sz); err != nil {
			break
		}
		evicted = append(evicted, sha)
		total -= sz
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, sha := range evicted {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM stickers WHERE sha256 = ?`, sha)
	}
	return evicted, nil
}

func (s *Service) persistStickerFile(ctx context.Context, shaHex, contentType string, data []byte, width, height int, alt string, favorite bool) error {
	p, err := s.stickerFilePath(shaHex)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if info, statErr := os.Stat(p); statErr != nil || info.Size() == 0 {
		f, err := os.CreateTemp(filepath.Dir(p), shaHex+".*.tmp")
		if err != nil {
			return err
		}
		tmp := f.Name()
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if err := os.Chmod(tmp, 0o600); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if err := os.Rename(tmp, p); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	nowMs := s.clock().UnixMilli()
	if err := s.store.upsertSticker(ctx, stickerRow{
		SHA256:      shaHex,
		ContentType: contentType,
		Width:       width,
		Height:      height,
		Alt:         alt,
		Favorite:    favorite,
		SizeBytes:   int64(len(data)),
		LastUsedMs:  nowMs,
		CreatedMs:   nowMs,
	}); err != nil {
		return err
	}
	if evicted, err := s.store.evictNonFavoriteStickers(ctx, MaxStickerCacheBytes); err == nil {
		for _, old := range evicted {
			if oldPath, pathErr := s.stickerFilePath(old); pathErr == nil {
				_ = os.Remove(oldPath)
			}
		}
	}
	return nil
}

func (s *Service) ImportSticker(ctx context.Context, contentType string, data []byte, width, height int, alt string) (StickerView, error) {
	if len(data) == 0 || len(data) > MaxStickerBytes {
		return StickerView{}, ErrInvalidConfig
	}
	normalizedCT, err := normalizeStickerMIME(contentType, data)
	if err != nil {
		return StickerView{}, err
	}
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	if err := s.persistStickerFile(ctx, shaHex, normalizedCT, data, width, height, alt, true); err != nil {
		return StickerView{}, err
	}
	return StickerView{
		SHA256:      shaHex,
		ContentType: normalizedCT,
		Width:       width,
		Height:      height,
		Alt:         alt,
		Favorite:    true,
		SizeBytes:   int64(len(data)),
		Cached:      true,
	}, nil
}

func (s *Service) ListFavoriteStickers(ctx context.Context) ([]StickerView, error) {
	rows, err := s.store.listFavoriteStickers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StickerView, 0, len(rows))
	for _, r := range rows {
		cached := false
		if p, pathErr := s.stickerFilePath(r.SHA256); pathErr == nil {
			if info, statErr := os.Stat(p); statErr == nil && info.Size() > 0 {
				cached = true
			}
		}
		out = append(out, StickerView{
			SHA256:      r.SHA256,
			ContentType: r.ContentType,
			Width:       r.Width,
			Height:      r.Height,
			Alt:         r.Alt,
			Favorite:    r.Favorite,
			SizeBytes:   r.SizeBytes,
			Cached:      cached,
		})
	}
	return out, nil
}

func (s *Service) SetStickerFavorite(ctx context.Context, shaHex string, favorite bool) error {
	clean := strings.ToLower(strings.TrimSpace(shaHex))
	if _, err := s.stickerFilePath(clean); err != nil {
		return err
	}
	if err := s.store.setStickerFavorite(ctx, clean, favorite, s.clock().UnixMilli()); err != nil {
		return err
	}
	if !favorite {
		if evicted, err := s.store.evictNonFavoriteStickers(ctx, MaxStickerCacheBytes); err == nil {
			for _, old := range evicted {
				if oldPath, pathErr := s.stickerFilePath(old); pathErr == nil {
					_ = os.Remove(oldPath)
				}
			}
		}
	}
	return nil
}

func (s *Service) GetStickerBlob(ctx context.Context, shaHex, serverID string, channelID, objectID [16]byte, viewerLeaf []byte) ([]byte, string, bool, error) {
	clean := strings.ToLower(strings.TrimSpace(shaHex))
	p, err := s.stickerFilePath(clean)
	if err != nil {
		return nil, "", false, err
	}
	wantSHA, _ := hex.DecodeString(clean)
	if data, readErr := os.ReadFile(p); readErr == nil && len(data) > 0 {
		declared := ""
		if row, gErr := s.store.getSticker(ctx, clean); gErr == nil {
			declared = row.ContentType
		}
		ct, normErr := normalizeStickerMIME(declared, data)
		if normErr != nil {
			return nil, "", false, normErr
		}
		s.store.touchSticker(ctx, clean, s.clock().UnixMilli())
		return data, ct, true, nil
	}
	if serverID == "" || objectID == ([16]byte{}) || len(viewerLeaf) == 0 {
		return nil, "", false, ErrNotFound
	}
	dl, err := s.DownloadMedia(ctx, serverID, channelID, objectID, viewerLeaf)
	if err != nil {
		return nil, "", false, err
	}
	if len(dl.Data) == 0 || len(dl.Data) > MaxStickerBytes {
		return nil, "", false, errors.New("leaf: sticker exceeds max size")
	}
	sum := sha256.Sum256(dl.Data)
	if !bytes.Equal(sum[:], wantSHA) {
		return nil, "", false, errors.New("leaf: sticker sha256 mismatch")
	}
	ct, normErr := normalizeStickerMIME(dl.ContentType, dl.Data)
	if normErr != nil {
		return nil, "", false, normErr
	}
	_ = s.persistStickerFile(ctx, clean, ct, dl.Data, 0, 0, "", false)
	return dl.Data, ct, false, nil
}

func (s *Service) SendStickerMessage(ctx context.Context, serverID string, channelID [16]byte, senderLeaf, targetLeaf []byte, shaHex string) (MessageView, error) {
	if ch, chErr := s.store.getChannel(ctx, serverID, channelID); chErr == nil && ch.Kind == protocol.ChannelKindDM {
		return MessageView{}, errors.New("leaf: stickers are not supported in encrypted dm channels yet")
	}
	clean := strings.ToLower(strings.TrimSpace(shaHex))
	p, err := s.stickerFilePath(clean)
	if err != nil {
		return MessageView{}, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return MessageView{}, ErrNotFound
	}
	meta, err := s.store.getSticker(ctx, clean)
	if err != nil {
		meta = stickerRow{SHA256: clean, ContentType: "image/png"}
	}
	upRes, err := s.UploadMediaWithDedupe(ctx, serverID, channelID, senderLeaf, meta.ContentType, data, true)
	if err != nil {
		return MessageView{}, err
	}
	_, leafPriv, err := s.loadLeafPriv(ctx, senderLeaf)
	if err != nil {
		return MessageView{}, err
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return MessageView{}, err
	}
	shaBytes, _ := hex.DecodeString(clean)
	msgUUID, err := uuid.NewV7()
	if err != nil {
		msgUUID = uuid.New()
	}
	obj, err := protocol.SealSigned(protocol.SignKindChannelMessage, leafPriv, protocol.ChannelMessagePayload{
		MessageID: [16]byte(msgUUID),
		ChannelID: channelID,
		Text:      meta.Alt,
		Sticker: &protocol.StickerRef{
			SHA256:      shaBytes,
			ObjectID:    upRes.ObjectID,
			ContentType: meta.ContentType,
			Width:       meta.Width,
			Height:      meta.Height,
			Alt:         meta.Alt,
		},
		SentAtMs: s.clock().UnixMilli(),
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
	s.store.touchSticker(ctx, clean, s.clock().UnixMilli())
	row, inserted, err := s.persistDelta(ctx, serverID, protocol.DeltaFrame{
		ChannelID:    channelID,
		ChannelSeq:   res.ChannelSeq,
		ServerTimeMs: res.ServerTimeMs,
		TargetLeaf:   targetLeaf,
		Object:       obj,
	})
	if err != nil {
		return MessageView{}, err
	}
	view := toMessageView(row)
	if inserted {
		s.bus.Publish(Event{Type: EventDelta, TimeMs: s.clock().UnixMilli(), Data: view})
	}
	return view, nil
}
