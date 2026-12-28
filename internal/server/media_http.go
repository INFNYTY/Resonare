package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

type mediaTicket struct {
	Op          string `cbor:"op"`
	StorageKey  string `cbor:"k"`
	ContentType string `cbor:"ct,omitempty"`
	MaxBytes    int64  `cbor:"max,omitempty"`
	ExpiresAtMs int64  `cbor:"exp"`
}

type channelRateLimiter struct {
	mu      sync.Mutex
	history map[string][]int64
}

func newChannelRateLimiter() *channelRateLimiter {
	return &channelRateLimiter{history: make(map[string][]int64)}
}

func (l *channelRateLimiter) Allow(rootPub []byte, maxPerHour int64, nowMs int64) bool {
	if maxPerHour <= 0 {
		return true
	}
	key := hex.EncodeToString(rootPub)
	cutoff := nowMs - 3600*1000
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.history[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts > cutoff {
			kept = append(kept, ts)
		}
	}
	if int64(len(kept)) >= maxPerHour {
		l.history[key] = kept
		return false
	}
	l.history[key] = append(kept, nowMs)
	return true
}

func (s *Server) ticketSecret() []byte {
	if len(s.cfg.MasterKey) > 0 {
		return s.cfg.MasterKey
	}
	return s.cfg.ServerPrivKey[:32]
}

func (s *Server) signMediaTicket(t mediaTicket) (string, string, error) {
	raw, err := protocol.MarshalCBOR(t)
	if err != nil {
		return "", "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, s.ticketSecret())
	mac.Write([]byte(enc))
	sig := hex.EncodeToString(mac.Sum(nil))
	return enc, sig, nil
}

func (s *Server) verifyMediaTicket(enc, sig string, expectOp string) (mediaTicket, error) {
	var t mediaTicket
	if enc == "" || sig == "" {
		return t, errors.New("missing ticket")
	}
	mac := hmac.New(sha256.New, s.ticketSecret())
	mac.Write([]byte(enc))
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(sig)), []byte(want)) {
		return t, errors.New("invalid ticket signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return t, err
	}
	if err := protocol.UnmarshalCBOR(raw, &t); err != nil {
		return t, err
	}
	if t.Op != expectOp || t.ExpiresAtMs <= s.cfg.Clock().UnixMilli() {
		return t, errors.New("ticket expired or op mismatch")
	}
	return t, nil
}

func (s *Server) buildMediaTicketURL(baseOrigin string, t mediaTicket) (string, error) {
	enc, sig, err := s.signMediaTicket(t)
	if err != nil {
		return "", err
	}
	base := strings.TrimRight(baseOrigin, "/")
	q := url.Values{}
	q.Set("t", enc)
	q.Set("sig", sig)
	return base + PathMediaBlob + "?" + q.Encode(), nil
}

func (s *Server) handleMediaBlobPut(w http.ResponseWriter, r *http.Request) {
	if s.cfg.MediaStore == nil {
		http.Error(w, "media storage disabled", http.StatusNotFound)
		return
	}
	t, err := s.verifyMediaTicket(r.URL.Query().Get("t"), r.URL.Query().Get("sig"), "put")
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	limit := t.MaxBytes
	if limit <= 0 || limit > media.MaxMediaBytes {
		limit = media.MaxMediaBytes
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if int64(len(data)) > limit {
		http.Error(w, "media exceeds size limit", http.StatusRequestEntityTooLarge)
		return
	}
	ct := t.ContentType
	if ct == "" {
		ct = r.Header.Get("Content-Type")
	}
	if err := s.cfg.MediaStore.Put(r.Context(), t.StorageKey, data, ct); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleMediaBlobGet(w http.ResponseWriter, r *http.Request) {
	if s.cfg.MediaStore == nil {
		http.Error(w, "media storage disabled", http.StatusNotFound)
		return
	}
	t, err := s.verifyMediaTicket(r.URL.Query().Get("t"), r.URL.Query().Get("sig"), "get")
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	data, err := s.cfg.MediaStore.Get(r.Context(), t.StorageKey)
	if errors.Is(err, media.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if t.ContentType != "" {
		w.Header().Set("Content-Type", t.ContentType)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
