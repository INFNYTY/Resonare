package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func writeAdminJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAdminErr(w http.ResponseWriter, status int, msg string) {
	writeAdminJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func extractAdminToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get(HeaderAdminToken)); tok != "" {
		return tok
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

type adminRateLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newAdminRateLimiter() *adminRateLimiter {
	return &adminRateLimiter{failures: make(map[string][]time.Time)}
}

func (l *adminRateLimiter) isBlocked(key string, now time.Time) bool {
	if l == nil {
		return false
	}
	cutoff := now.Add(-AdminAuthWindow)
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.prune(key, cutoff)
	return len(kept) >= AdminAuthMaxFailures
}

func (l *adminRateLimiter) recordFailure(key string, now time.Time) {
	if l == nil {
		return
	}
	cutoff := now.Add(-AdminAuthWindow)
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := append(l.prune(key, cutoff), now)
	l.failures[key] = kept
}

func (l *adminRateLimiter) reset(key string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	delete(l.failures, key)
	l.mu.Unlock()
}

func (l *adminRateLimiter) prune(key string, cutoff time.Time) []time.Time {
	prev := l.failures[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = kept
	return kept
}

func clientIPKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func normalizeInviteAddressHint(raw, publicBaseURL, hostServer string, r *http.Request) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if base := strings.TrimSpace(publicBaseURL); base != "" {
			trimmed = base
		} else if r != nil && r.Host != "" {
			scheme := "ws"
			if r.TLS != nil {
				scheme = "wss"
			} else if xfp := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); xfp != "" {
				first, _, _ := strings.Cut(xfp, ",")
				if strings.EqualFold(strings.TrimSpace(first), "https") {
					scheme = "wss"
				}
			}
			trimmed = scheme + "://" + r.Host + PathWS
		} else if hostServer != "" {
			trimmed = "wss://" + hostServer + PathWS
		}
	}
	if trimmed == "" {
		return "", errors.New("addressHint is required")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "ws://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", errors.New("invalid addressHint")
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
		u.Scheme = strings.ToLower(u.Scheme)
	default:
		return "", errors.New("invalid addressHint scheme")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = PathWS
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.AdminToken == "" {
			writeAdminErr(w, http.StatusServiceUnavailable, "admin api disabled: missing admin token")
			return
		}
		ipKey := clientIPKey(r)
		now := s.cfg.Clock()
		if s.admRate.isBlocked(ipKey, now) {
			writeAdminErr(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
			return
		}
		got := extractAdminToken(r)
		gotSum := sha256.Sum256([]byte(got))
		wantSum := sha256.Sum256([]byte(s.cfg.AdminToken))
		if subtle.ConstantTimeCompare(gotSum[:], wantSum[:]) != 1 {
			s.admRate.recordFailure(ipKey, now)
			writeAdminErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		s.admRate.reset(ipKey)
		next(w, r)
	}
}

func (s *Server) appendAudit(r *http.Request, action, target string, detail map[string]any) {
	raw := "{}"
	if len(detail) > 0 {
		if b, err := json.Marshal(detail); err == nil {
			raw = string(b)
		}
	}
	_ = s.cfg.Store.AppendAuditLog(r.Context(), store.AuditLogRecord{
		AuditID:     newUUIDv7(),
		Action:      action,
		Actor:       "admin",
		Target:      target,
		DetailJSON:  raw,
		CreatedAtMs: s.cfg.Clock().UnixMilli(),
	})
}

func (s *Server) registerAdminRoutes() {
	s.mux.HandleFunc("GET "+PathAdminAPIStatus, s.requireAdmin(s.handleAdminStatus))
	s.mux.HandleFunc("GET "+PathAdminAPIPolicy, s.requireAdmin(s.handleAdminGetPolicy))
	s.mux.HandleFunc("PUT "+PathAdminAPIPolicy, s.requireAdmin(s.handleAdminPutPolicy))
	s.mux.HandleFunc("GET "+PathAdminAPIInvites, s.requireAdmin(s.handleAdminListInvites))
	s.mux.HandleFunc("POST "+PathAdminAPIInvites, s.requireAdmin(s.handleAdminCreateInvite))
	s.mux.HandleFunc("POST "+PathAdminAPIInvitesRevoke, s.requireAdmin(s.handleAdminRevokeInvite))
	s.mux.HandleFunc("GET "+PathAdminAPIIdentities, s.requireAdmin(s.handleAdminListIdentities))
	s.mux.HandleFunc("POST "+PathAdminAPIRootsRevoke, s.requireAdmin(s.handleAdminRevokeRoot))
	s.mux.HandleFunc("GET "+PathAdminAPIChannels, s.requireAdmin(s.handleAdminListChannels))
	s.mux.HandleFunc("GET "+PathAdminAPIAudit, s.requireAdmin(s.handleAdminListAudit))
	s.mux.HandleFunc("POST "+PathAdminAPISweep, s.requireAdmin(s.handleAdminSweep))

	s.mux.HandleFunc("GET "+PathAdminPrefix, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, PathAdminPrefix+"/", http.StatusMovedPermanently)
	})
	s.mux.HandleFunc("GET "+PathAdminPrefix+"/", s.handleAdminUI)
}

type adminPolicyView struct {
	Version                 uint64 `json:"version"`
	AllowDME2EE             bool   `json:"allowDME2EE"`
	RequireBotDeclaration   bool   `json:"requireBotDeclaration"`
	AllowPublicCreate       bool   `json:"allowPublicCreate"`
	AllowPrivateCreate      bool   `json:"allowPrivateCreate"`
	BufferRetentionSec      int64  `json:"bufferRetentionSec"`
	MediaRetentionSec       int64  `json:"mediaRetentionSec"`
	MaxLeavesPerRoot        int64  `json:"maxLeavesPerRoot"`
	MaxChannelsPerRoot      int64  `json:"maxChannelsPerRoot"`
	MaxPersonalPerLeaf      int64  `json:"maxPersonalPerLeaf"`
	MaxMediaBytes           int64  `json:"maxMediaBytes"`
	MaxChannelCreatePerHour int64  `json:"maxChannelCreatePerHour"`
	UpdatedAtMs             int64  `json:"updatedAtMs"`
}

func toAdminPolicyView(p store.PolicyRecord) adminPolicyView {
	return adminPolicyView{
		Version:                 p.Version,
		AllowDME2EE:             p.AllowDME2EE,
		RequireBotDeclaration:   p.RequireBotDeclaration,
		AllowPublicCreate:       p.AllowPublicCreate,
		AllowPrivateCreate:      p.AllowPrivateCreate,
		BufferRetentionSec:      p.BufferRetentionSec,
		MediaRetentionSec:       p.MediaRetentionSec,
		MaxLeavesPerRoot:        p.MaxLeavesPerRoot,
		MaxChannelsPerRoot:      p.MaxChannelsPerRoot,
		MaxPersonalPerLeaf:      p.MaxPersonalPerLeaf,
		MaxMediaBytes:           p.MaxMediaBytes,
		MaxChannelCreatePerHour: p.MaxChannelCreatePerHour,
		UpdatedAtMs:             p.UpdatedAtMs,
	}
}

type adminInviteView struct {
	InviteID    string `json:"inviteId"`
	MaxUses     int64  `json:"maxUses"`
	UsedCount   int64  `json:"usedCount"`
	ExpiresAtMs int64  `json:"expiresAtMs"`
	Revoked     bool   `json:"revoked"`
	CreatedAtMs int64  `json:"createdAtMs"`
}

func toAdminInviteView(rec store.InviteRecord) adminInviteView {
	return adminInviteView{
		InviteID:    hex.EncodeToString(rec.InviteID[:]),
		MaxUses:     rec.MaxUses,
		UsedCount:   rec.UsedCount,
		ExpiresAtMs: rec.ExpiresAtMs,
		Revoked:     rec.Revoked,
		CreatedAtMs: rec.CreatedAtMs,
	}
}

func (s *Server) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	nowMs := s.cfg.Clock().UnixMilli()
	stats, err := s.cfg.Store.GetAdminStats(r.Context(), nowMs)
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	pol, err := s.cfg.Store.GetPolicy(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	onlineRoots, onlineConns := s.hub.OnlineStats()
	mediaMode := s.cfg.MediaMode
	if mediaMode == "" {
		if s.cfg.MediaStore != nil {
			mediaMode = "configured"
		} else {
			mediaMode = "none"
		}
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"host":            s.cfg.HostServer,
		"serverPub":       hex.EncodeToString(s.pub),
		"onlineRoots":     onlineRoots,
		"onlineConns":     onlineConns,
		"mediaMode":       mediaMode,
		"atRestEncrypted": !s.cfg.DisableAtRestEncryption,
		"serverTimeMs":    nowMs,
		"policy":          toAdminPolicyView(pol),
		"stats": map[string]int64{
			"activeRoots":    stats.ActiveRoots,
			"revokedRoots":   stats.RevokedRoots,
			"activeLeaves":   stats.ActiveLeaves,
			"channels":       stats.Channels,
			"bufferedDeltas": stats.BufferedDeltas,
			"mediaObjects":   stats.MediaObjects,
			"mediaBytes":     stats.MediaBytes,
			"activeInvites":  stats.ActiveInvites,
		},
	})
}

func (s *Server) handleAdminGetPolicy(w http.ResponseWriter, r *http.Request) {
	pol, err := s.cfg.Store.GetPolicy(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAdminJSON(w, http.StatusOK, toAdminPolicyView(pol))
}

func (s *Server) handleAdminPutPolicy(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, DefaultMaxAdminBodyBytes)
	cur, err := s.cfg.Store.GetPolicy(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req struct {
		AllowDME2EE             *bool  `json:"allowDME2EE"`
		RequireBotDeclaration   *bool  `json:"requireBotDeclaration"`
		AllowPublicCreate       *bool  `json:"allowPublicCreate"`
		AllowPrivateCreate      *bool  `json:"allowPrivateCreate"`
		BufferRetentionSec      *int64 `json:"bufferRetentionSec"`
		MediaRetentionSec       *int64 `json:"mediaRetentionSec"`
		MaxLeavesPerRoot        *int64 `json:"maxLeavesPerRoot"`
		MaxChannelsPerRoot      *int64 `json:"maxChannelsPerRoot"`
		MaxPersonalPerLeaf      *int64 `json:"maxPersonalPerLeaf"`
		MaxMediaBytes           *int64 `json:"maxMediaBytes"`
		MaxChannelCreatePerHour *int64 `json:"maxChannelCreatePerHour"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminErr(w, http.StatusBadRequest, err.Error())
		return
	}
	allowDM := cur.AllowDME2EE
	if req.AllowDME2EE != nil {
		allowDM = *req.AllowDME2EE
	}
	requireBot := cur.RequireBotDeclaration
	if req.RequireBotDeclaration != nil {
		requireBot = *req.RequireBotDeclaration
	}
	allowPub := cur.AllowPublicCreate
	if req.AllowPublicCreate != nil {
		allowPub = *req.AllowPublicCreate
	}
	allowPrivate := cur.AllowPrivateCreate
	if req.AllowPrivateCreate != nil {
		allowPrivate = *req.AllowPrivateCreate
	}
	bufRet := cur.BufferRetentionSec
	if req.BufferRetentionSec != nil {
		if *req.BufferRetentionSec <= 0 {
			writeAdminErr(w, http.StatusBadRequest, "bufferRetentionSec must be positive")
			return
		}
		bufRet = *req.BufferRetentionSec
	}
	if bufRet <= 0 {
		bufRet = int64(s.cfg.BufferRetention.Seconds())
	}
	mediaRet := cur.MediaRetentionSec
	if req.MediaRetentionSec != nil {
		if *req.MediaRetentionSec <= 0 {
			writeAdminErr(w, http.StatusBadRequest, "mediaRetentionSec must be positive")
			return
		}
		mediaRet = *req.MediaRetentionSec
	}
	if mediaRet <= 0 {
		mediaRet = int64(s.cfg.MediaRetention.Seconds())
	}
	maxLeaves := cur.MaxLeavesPerRoot
	if req.MaxLeavesPerRoot != nil {
		if *req.MaxLeavesPerRoot < 0 {
			writeAdminErr(w, http.StatusBadRequest, "maxLeavesPerRoot must be non-negative")
			return
		}
		maxLeaves = *req.MaxLeavesPerRoot
	}
	maxChannels := cur.MaxChannelsPerRoot
	if req.MaxChannelsPerRoot != nil {
		if *req.MaxChannelsPerRoot < 0 {
			writeAdminErr(w, http.StatusBadRequest, "maxChannelsPerRoot must be non-negative")
			return
		}
		maxChannels = *req.MaxChannelsPerRoot
	}
	maxPersonal := cur.MaxPersonalPerLeaf
	if req.MaxPersonalPerLeaf != nil {
		if *req.MaxPersonalPerLeaf < 0 {
			writeAdminErr(w, http.StatusBadRequest, "maxPersonalPerLeaf must be non-negative")
			return
		}
		maxPersonal = *req.MaxPersonalPerLeaf
	}
	maxMedia := cur.MaxMediaBytes
	if req.MaxMediaBytes != nil {
		if *req.MaxMediaBytes <= 0 {
			writeAdminErr(w, http.StatusBadRequest, "maxMediaBytes must be positive")
			return
		}
		maxMedia = *req.MaxMediaBytes
	}
	if maxMedia <= 0 {
		maxMedia = DefaultMaxMediaBytes
	}
	if maxMedia > mediaMaxBytesCeiling() {
		maxMedia = mediaMaxBytesCeiling()
	}
	chRate := cur.MaxChannelCreatePerHour
	if req.MaxChannelCreatePerHour != nil {
		if *req.MaxChannelCreatePerHour < 0 {
			writeAdminErr(w, http.StatusBadRequest, "maxChannelCreatePerHour must be non-negative")
			return
		}
		chRate = *req.MaxChannelCreatePerHour
	}

	nextVersion := cur.Version + 1
	nowMs := s.cfg.Clock().UnixMilli()
	payload := protocol.ServerPolicyPayload{
		Version:                 nextVersion,
		AllowDME2EE:             allowDM,
		RequireBotDeclaration:   requireBot,
		AllowPublicCreate:       allowPub,
		AllowPrivateCreate:      allowPrivate,
		BufferRetentionSec:      bufRet,
		MediaRetentionSec:       mediaRet,
		MaxLeavesPerRoot:        maxLeaves,
		MaxChannelsPerRoot:      maxChannels,
		MaxPersonalPerLeaf:      maxPersonal,
		MaxMediaBytes:           maxMedia,
		MaxChannelCreatePerHour: chRate,
		UpdatedAtMs:             nowMs,
	}
	if err := s.UpdatePolicy(r.Context(), payload); err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.appendAudit(r, "policy.update", "server_policy", map[string]any{
		"version":                 nextVersion,
		"allowDME2EE":             payload.AllowDME2EE,
		"requireBotDeclaration":   payload.RequireBotDeclaration,
		"allowPublicCreate":       payload.AllowPublicCreate,
		"allowPrivateCreate":      payload.AllowPrivateCreate,
		"bufferRetentionSec":      payload.BufferRetentionSec,
		"mediaRetentionSec":       payload.MediaRetentionSec,
		"maxLeavesPerRoot":        payload.MaxLeavesPerRoot,
		"maxChannelsPerRoot":      payload.MaxChannelsPerRoot,
		"maxPersonalPerLeaf":      payload.MaxPersonalPerLeaf,
		"maxMediaBytes":           payload.MaxMediaBytes,
		"maxChannelCreatePerHour": payload.MaxChannelCreatePerHour,
	})
	writeAdminJSON(w, http.StatusOK, adminPolicyView{
		Version:                 payload.Version,
		AllowDME2EE:             payload.AllowDME2EE,
		RequireBotDeclaration:   payload.RequireBotDeclaration,
		AllowPublicCreate:       payload.AllowPublicCreate,
		AllowPrivateCreate:      payload.AllowPrivateCreate,
		BufferRetentionSec:      payload.BufferRetentionSec,
		MediaRetentionSec:       payload.MediaRetentionSec,
		MaxLeavesPerRoot:        payload.MaxLeavesPerRoot,
		MaxChannelsPerRoot:      payload.MaxChannelsPerRoot,
		MaxPersonalPerLeaf:      payload.MaxPersonalPerLeaf,
		MaxMediaBytes:           payload.MaxMediaBytes,
		MaxChannelCreatePerHour: payload.MaxChannelCreatePerHour,
		UpdatedAtMs:             payload.UpdatedAtMs,
	})
}

func (s *Server) handleAdminListInvites(w http.ResponseWriter, r *http.Request) {
	rows, err := s.cfg.Store.ListInvites(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]adminInviteView, 0, len(rows))
	for _, rec := range rows {
		out = append(out, toAdminInviteView(rec))
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{"invites": out})
}

func (s *Server) handleAdminCreateInvite(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, DefaultMaxAdminBodyBytes)
	var req struct {
		MaxUses     int64  `json:"maxUses"`
		TTLHours    int64  `json:"ttlHours"`
		AddressHint string `json:"addressHint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MaxUses <= 0 {
		req.MaxUses = 1
	}
	ttl := DefaultInviteTTL
	if req.TTLHours > 0 {
		if req.TTLHours > MaxInviteTTLHours {
			req.TTLHours = MaxInviteTTLHours
		}
		ttl = time.Duration(req.TTLHours) * time.Hour
	}
	addrHint, err := normalizeInviteAddressHint(req.AddressHint, s.cfg.PublicBaseURL, s.cfg.HostServer, r)
	if err != nil {
		writeAdminErr(w, http.StatusBadRequest, err.Error())
		return
	}
	code, rec, err := s.CreateInvite(r.Context(), req.MaxUses, ttl, addrHint)
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	view := toAdminInviteView(rec)
	s.appendAudit(r, "invite.create", view.InviteID, map[string]any{
		"maxUses":  rec.MaxUses,
		"ttlHours": int64(ttl.Hours()),
	})
	writeAdminJSON(w, http.StatusCreated, map[string]any{
		"code":   code,
		"invite": view,
	})
}

func (s *Server) handleAdminRevokeInvite(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, DefaultMaxAdminBodyBytes)
	var req struct {
		InviteID string `json:"inviteId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := hex.DecodeString(req.InviteID)
	if err != nil || len(raw) != 16 {
		writeAdminErr(w, http.StatusBadRequest, "invalid inviteId")
		return
	}
	var id [16]byte
	copy(id[:], raw)
	if err := s.RevokeInvite(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeAdminErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.appendAudit(r, "invite.revoke", req.InviteID, nil)
	writeAdminJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListIdentities(w http.ResponseWriter, r *http.Request) {
	roots, err := s.cfg.Store.ListRoots(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	leaves, err := s.cfg.Store.ListAllLeaves(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type leafView struct {
		LeafPub      string `json:"leafPub"`
		AgreementPub string `json:"agreementPub"`
		Status       string `json:"status"`
		CreatedAtMs  int64  `json:"createdAtMs"`
	}
	type rootView struct {
		RootPub     string     `json:"rootPub"`
		Status      string     `json:"status"`
		BotDeclared bool       `json:"botDeclared"`
		Online      bool       `json:"online"`
		CreatedAtMs int64      `json:"createdAtMs"`
		Leaves      []leafView `json:"leaves"`
	}
	byRoot := make(map[string][]leafView)
	for _, l := range leaves {
		rk := hex.EncodeToString(l.RootPub)
		byRoot[rk] = append(byRoot[rk], leafView{
			LeafPub:      hex.EncodeToString(l.LeafPub),
			AgreementPub: hex.EncodeToString(l.AgreementPub),
			Status:       l.Status,
			CreatedAtMs:  l.CreatedAtMs,
		})
	}
	out := make([]rootView, 0, len(roots))
	for _, rt := range roots {
		rk := hex.EncodeToString(rt.RootPub)
		lv := byRoot[rk]
		if lv == nil {
			lv = []leafView{}
		}
		out = append(out, rootView{
			RootPub:     rk,
			Status:      rt.Status,
			BotDeclared: rt.BotDeclared,
			Online:      s.hub.IsRootOnline(rt.RootPub),
			CreatedAtMs: rt.CreatedAtMs,
			Leaves:      lv,
		})
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{"roots": out})
}

func (s *Server) handleAdminRevokeRoot(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, DefaultMaxAdminBodyBytes)
	var req struct {
		RootPub string `json:"rootPub"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAdminErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := hex.DecodeString(req.RootPub)
	if err != nil || len(raw) != 32 {
		writeAdminErr(w, http.StatusBadRequest, "invalid rootPub")
		return
	}
	if err := s.RevokeRoot(r.Context(), raw); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeAdminErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.appendAudit(r, "root.revoke", req.RootPub, nil)
	writeAdminJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListChannels(w http.ResponseWriter, r *http.Request) {
	rows, err := s.cfg.Store.ListChannels(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type chView struct {
		ChannelID   string `json:"channelId"`
		HostServer  string `json:"hostServer"`
		Slug        string `json:"slug"`
		Kind        string `json:"kind"`
		Title       string `json:"title"`
		NextSeq     uint64 `json:"nextSeq"`
		CreatedAtMs int64  `json:"createdAtMs"`
	}
	out := make([]chView, 0, len(rows))
	for _, ch := range rows {
		out = append(out, chView{
			ChannelID:   hex.EncodeToString(ch.ChannelID[:]),
			HostServer:  ch.HostServer,
			Slug:        ch.Slug,
			Kind:        ch.Kind,
			Title:       ch.Title,
			NextSeq:     ch.NextSeq,
			CreatedAtMs: ch.CreatedAtMs,
		})
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{"channels": out})
}

func (s *Server) handleAdminListAudit(w http.ResponseWriter, r *http.Request) {
	limit := DefaultAuditLogLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 500 {
			limit = v
		}
	}
	rows, err := s.cfg.Store.ListAuditLogs(r.Context(), limit)
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type logView struct {
		AuditID     string `json:"auditId"`
		Action      string `json:"action"`
		Actor       string `json:"actor"`
		Target      string `json:"target"`
		DetailJSON  string `json:"detailJson"`
		CreatedAtMs int64  `json:"createdAtMs"`
	}
	out := make([]logView, 0, len(rows))
	for _, rec := range rows {
		out = append(out, logView{
			AuditID:     hex.EncodeToString(rec.AuditID[:]),
			Action:      rec.Action,
			Actor:       rec.Actor,
			Target:      rec.Target,
			DetailJSON:  rec.DetailJSON,
			CreatedAtMs: rec.CreatedAtMs,
		})
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{"logs": out})
}

func (s *Server) handleAdminSweep(w http.ResponseWriter, r *http.Request) {
	deltas, mediaCount, err := s.SweepOnce(r.Context())
	if err != nil {
		writeAdminErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.appendAudit(r, "sweeper.manual", "buffer", map[string]any{
		"deletedDeltas": deltas,
		"deletedMedia":  mediaCount,
	})
	writeAdminJSON(w, http.StatusOK, map[string]int64{
		"deletedDeltas": deltas,
		"deletedMedia":  mediaCount,
	})
}

func (s *Server) handleAdminUI(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, PathAdminPrefix+"/api/") {
		writeAdminErr(w, http.StatusNotFound, "not found")
		return
	}
	if s.cfg.AdminUI == nil {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("admin ui not embedded"))
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, PathAdminPrefix+"/")
	rel = path.Clean("/" + rel)
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		rel = "index.html"
	}
	info, err := fs.Stat(s.cfg.AdminUI, rel)
	if err != nil || info.IsDir() {
		if strings.HasPrefix(rel, "assets/") || path.Ext(rel) != "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if _, idxErr := fs.Stat(s.cfg.AdminUI, "index.html"); idxErr != nil {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("admin ui not built"))
			return
		}
		rel = "index.html"
	}
	raw, err := fs.ReadFile(s.cfg.AdminUI, rel)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch {
	case strings.HasSuffix(rel, ".html"):
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(rel, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(rel, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(rel, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasSuffix(rel, ".png"):
		w.Header().Set("Content-Type", "image/png")
	case strings.HasSuffix(rel, ".webp"):
		w.Header().Set("Content-Type", "image/webp")
	case strings.HasSuffix(rel, ".ico"):
		w.Header().Set("Content-Type", "image/x-icon")
	case strings.HasSuffix(rel, ".woff2"):
		w.Header().Set("Content-Type", "font/woff2")
	case strings.HasSuffix(rel, ".json"):
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}