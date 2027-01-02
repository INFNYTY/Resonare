package leaf

import (
	"context"
	"encoding/hex"
	"net/http"
	"strings"
)

func (s *Service) requireAdminUser(w http.ResponseWriter, r *http.Request) bool {
	if u, ok := userFromContext(r.Context()); ok && u.Role != LocalRoleAdmin {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	return true
}

func (s *Service) requireRootAccess(w http.ResponseWriter, r *http.Request, rootPubHex string) bool {
	u, ok := userFromContext(r.Context())
	if !ok || u.Role == LocalRoleAdmin {
		return true
	}
	if !u.CanAccessRoot(strings.ToLower(strings.TrimSpace(rootPubHex))) {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	return true
}

func (s *Service) requireServerAccessNoWrite(r *http.Request, serverID string) bool {
	u, ok := userFromContext(r.Context())
	if !ok || u.Role == LocalRoleAdmin {
		return true
	}
	if serverID == "" {
		return false
	}
	srv, err := s.store.getServer(r.Context(), serverID)
	if err != nil {
		return false
	}
	return u.CanAccessRoot(hex.EncodeToString(srv.RootPub))
}

func (s *Service) requireServerAccess(w http.ResponseWriter, r *http.Request, serverID string) bool {
	u, ok := userFromContext(r.Context())
	if !ok || u.Role == LocalRoleAdmin {
		return true
	}
	if serverID == "" {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	srv, err := s.store.getServer(r.Context(), serverID)
	if err != nil {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	if !u.CanAccessRoot(hex.EncodeToString(srv.RootPub)) {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	return true
}

func (s *Service) requireLeafAccess(w http.ResponseWriter, r *http.Request, leafPubHex string) bool {
	u, ok := userFromContext(r.Context())
	if !ok || u.Role == LocalRoleAdmin {
		return true
	}
	raw, err := hex.DecodeString(leafPubHex)
	if err != nil {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	leafRow, err := s.store.getLeaf(r.Context(), raw)
	if err != nil {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	if !u.CanAccessRoot(hex.EncodeToString(leafRow.RootPub)) {
		writeErr(w, http.StatusForbidden, ErrUnauthorized)
		return false
	}
	return true
}

func (s *Service) allowedServerSet(ctx context.Context, u LocalUserContext) map[string]bool {
	out := make(map[string]bool)
	srvs, err := s.store.listServers(ctx)
	if err != nil {
		return out
	}
	for _, sv := range srvs {
		if u.CanAccessRoot(hex.EncodeToString(sv.RootPub)) {
			out[sv.ServerID] = true
		}
	}
	return out
}

func (s *Service) publishStateChanged(scope, serverID, rootPub string) {
	s.bus.Publish(Event{
		Type:   EventStateChanged,
		TimeMs: s.clock().UnixMilli(),
		Data: map[string]any{
			"scope":    scope,
			"serverId": serverID,
			"rootPub":  strings.ToLower(strings.TrimSpace(rootPub)),
		},
	})
}

func (s *Service) eventAllowedForUser(ctx context.Context, ev Event, u LocalUserContext, hasUser bool) bool {
	if !hasUser || u.Role == LocalRoleAdmin {
		return true
	}
	if ev.Type == EventStateChanged {
		m, ok := ev.Data.(map[string]any)
		if !ok {
			return false
		}
		if scope, _ := m["scope"].(string); scope == "stickers" || scope == "styles" || scope == "contacts" || scope == "mutes" {
			return true
		}
		if rp, _ := m["rootPub"].(string); rp != "" {
			return u.CanAccessRoot(rp)
		}
		if sid, _ := m["serverId"].(string); sid != "" {
			srv, err := s.store.getServer(ctx, sid)
			if err != nil {
				return false
			}
			return u.CanAccessRoot(hex.EncodeToString(srv.RootPub))
		}
		return false
	}
	var srvID string
	switch d := ev.Data.(type) {
	case MessageView:
		srvID = d.ServerID
	case map[string]string:
		srvID = d["serverId"]
	case map[string]any:
		if v, ok := d["serverId"].(string); ok {
			srvID = v
		}
	}
	if srvID == "" {
		return false
	}
	srv, err := s.store.getServer(ctx, srvID)
	if err != nil {
		return false
	}
	return u.CanAccessRoot(hex.EncodeToString(srv.RootPub))
}

func writeSafeBlobHeaders(w http.ResponseWriter, ct string) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if isAllowedStickerMIME(ct) {
		w.Header().Set("Content-Type", ct)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment")
}

func bodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
			limit := MaxAPIRequestBytes
			if strings.HasPrefix(r.URL.Path, "/api/lan/p2p/") {
				limit = MaxLANP2PBodyBytes
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}
