package leaf

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/coder/websocket"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"ok": false, "error": err.Error()})
}

func decodeHexID(s string) ([16]byte, error) {
	var id [16]byte
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != 16 {
		return id, ErrInvalidConfig
	}
	copy(id[:], raw)
	return id, nil
}

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+PathAPIHealth, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"runtime":  "resonare-leaf",
			"embedded": s.cfg.Embedded,
			"timeMs":   s.clock().UnixMilli(),
		})
	})

	mux.HandleFunc("GET "+PathAPIStationConfig, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, s.StationConfig())
	})
	mux.HandleFunc("PUT "+PathAPIStationConfig, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		var req struct {
			AllowedOrigins    []string `json:"allowedOrigins"`
			TrustProxy        bool     `json:"trustProxy"`
			AllowedMediaHosts []string `json:"allowedMediaHosts"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		view, err := s.UpdateStationConfig(req.AllowedOrigins, req.TrustProxy, req.AllowedMediaHosts)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	})

	mux.HandleFunc("GET "+PathAPIWS, s.handleAPIWS)

	mux.HandleFunc("GET "+PathAPIRoots, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListRoots(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if u, ok := userFromContext(r.Context()); ok {
			filtered := make([]RootView, 0, len(out))
			for _, item := range out {
				if u.CanAccessRoot(item.RootPub) {
					filtered = append(filtered, item)
				}
			}
			out = filtered
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIRoots, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		var req struct {
			Label string `json:"label"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		out, err := s.CreateRoot(r.Context(), req.Label)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		s.publishStateChanged("roots", "", out.RootPub)
		writeJSON(w, http.StatusCreated, out)
	})

	mux.HandleFunc("GET "+PathAPILeaves, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListLeaves(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if u, ok := userFromContext(r.Context()); ok {
			filtered := make([]LeafView, 0, len(out))
			for _, item := range out {
				if u.CanAccessRoot(item.RootPub) {
					filtered = append(filtered, item)
				}
			}
			out = filtered
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPILeaves, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RootPub              string `json:"rootPub"`
			Label                string `json:"label"`
			DisplayName          string `json:"displayName"`
			AutoRegisterServerID string `json:"autoRegisterServerId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rootPub, err := hex.DecodeString(req.RootPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireRootAccess(w, r, req.RootPub) {
			return
		}
		out, err := s.CreateLeaf(r.Context(), rootPub, req.Label, req.DisplayName)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if srvID := strings.TrimSpace(req.AutoRegisterServerID); srvID != "" && s.requireServerAccessNoWrite(r, srvID) {
			if leafPub, decErr := hex.DecodeString(out.LeafPub); decErr == nil {
				if _, regErr := s.RegisterLeafOnServer(r.Context(), srvID, leafPub); regErr == nil {
					out.RegisteredServers = append(out.RegisteredServers, srvID)
				}
			}
		}
		s.publishStateChanged("leaves", "", req.RootPub)
		writeJSON(w, http.StatusCreated, out)
	})
	mux.HandleFunc("POST "+PathAPILeavesRegister, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			LeafPub  string `json:"leafPub"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		if _, err := s.RegisterLeafOnServer(r.Context(), req.ServerID, leafPub); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPILeavesProfile, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID    string `json:"serverId"`
			LeafPub     string `json:"leafPub"`
			DisplayName string `json:"displayName"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		if err := s.UpdateProfile(r.Context(), req.ServerID, leafPub, req.DisplayName); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("profile", req.ServerID, "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET "+PathAPIServers, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListServers(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if u, ok := userFromContext(r.Context()); ok {
			filtered := make([]ServerView, 0, len(out))
			for _, item := range out {
				if u.CanAccessRoot(item.RootPub) {
					filtered = append(filtered, item)
				}
			}
			out = filtered
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIServersInvite, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RootPub    string `json:"rootPub"`
			InviteCode string `json:"inviteCode"`
			WSURL      string `json:"wsUrl"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rootPub, err := hex.DecodeString(req.RootPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireRootAccess(w, r, req.RootPub) {
			return
		}
		out, err := s.ConnectWithInvite(r.Context(), rootPub, req.InviteCode, req.WSURL)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("servers", out.ServerID, req.RootPub)
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIServersConnect, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			WSURL    string `json:"wsUrl"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		if err := s.ConnectServer(r.Context(), req.ServerID, req.WSURL); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIServersDisconnect, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		s.DisconnectServer(req.ServerID)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET "+PathAPIChannels, func(w http.ResponseWriter, r *http.Request) {
		srvID := r.URL.Query().Get("serverId")
		if srvID != "" && !s.requireServerAccess(w, r, srvID) {
			return
		}
		out, err := s.ListChannels(r.Context(), srvID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if u, ok := userFromContext(r.Context()); ok && u.Role != LocalRoleAdmin {
			allowed := s.allowedServerSet(r.Context(), u)
			filtered := make([]ChannelView, 0, len(out))
			for _, ch := range out {
				if allowed[ch.ServerID] {
					filtered = append(filtered, ch)
				}
			}
			out = filtered
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIChannels, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID      string `json:"serverId"`
			LeafPub       string `json:"leafPub"`
			Slug          string `json:"slug"`
			Kind          string `json:"kind"`
			Title         string `json:"title"`
			JoinPolicy    string `json:"joinPolicy"`
			AllowSameRoot bool   `json:"allowSameRoot"`
			JoinToken     string `json:"joinToken"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		info, err := s.CreateChannelWithOptions(r.Context(), CreateChannelOptions{
			ServerID:      req.ServerID,
			LeafPub:       leafPub,
			Slug:          req.Slug,
			Kind:          req.Kind,
			Title:         req.Title,
			JoinPolicy:    req.JoinPolicy,
			AllowSameRoot: req.AllowSameRoot,
			JoinToken:     req.JoinToken,
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("channels", req.ServerID, "")
		writeJSON(w, http.StatusCreated, map[string]any{
			"serverId":      req.ServerID,
			"channelId":     hex.EncodeToString(info.ChannelID[:]),
			"hostServer":    info.HostServer,
			"slug":          info.Slug,
			"kind":          info.Kind,
			"title":         info.Title,
			"ownerLeaf":     hex.EncodeToString(info.OwnerLeaf),
			"joinToken":     info.JoinToken,
			"joinPolicy":    info.JoinPolicy,
			"allowSameRoot": info.AllowSameRoot,
			"hasJoinToken":  info.HasJoinToken,
		})
	})
	mux.HandleFunc("POST "+PathAPIChannelsUpdate, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID      string  `json:"serverId"`
			ChannelID     string  `json:"channelId"`
			ActorLeaf     string  `json:"actorLeaf"`
			Title         *string `json:"title"`
			JoinPolicy    *string `json:"joinPolicy"`
			AllowSameRoot *bool   `json:"allowSameRoot"`
			RotateToken   bool    `json:"rotateToken"`
			JoinToken     string  `json:"joinToken"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ActorLeaf) {
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		actorLeaf, err := hex.DecodeString(req.ActorLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		info, newTok, err := s.UpdateChannel(r.Context(), UpdateChannelOptions{
			ServerID:      req.ServerID,
			ChannelID:     chID,
			ActorLeaf:     actorLeaf,
			Title:         req.Title,
			JoinPolicy:    req.JoinPolicy,
			AllowSameRoot: req.AllowSameRoot,
			RotateToken:   req.RotateToken,
			JoinToken:     req.JoinToken,
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("channels", req.ServerID, "")
		writeJSON(w, http.StatusOK, map[string]any{
			"channelId":     hex.EncodeToString(info.ChannelID[:]),
			"hostServer":    info.HostServer,
			"slug":          info.Slug,
			"kind":          info.Kind,
			"title":         info.Title,
			"ownerLeaf":     hex.EncodeToString(info.OwnerLeaf),
			"joinPolicy":    info.JoinPolicy,
			"allowSameRoot": info.AllowSameRoot,
			"hasJoinToken":  info.HasJoinToken,
			"joinToken":     newTok,
		})
	})
	mux.HandleFunc("POST "+PathAPIChannelsInvite, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			ChannelID  string `json:"channelId"`
			ActorLeaf  string `json:"actorLeaf"`
			TargetLeaf string `json:"targetLeaf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ActorLeaf) {
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		actorLeaf, err := hex.DecodeString(req.ActorLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		targetLeaf, err := hex.DecodeString(req.TargetLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		info, err := s.InviteToChannel(r.Context(), req.ServerID, chID, actorLeaf, targetLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("channels", req.ServerID, "")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"channelId":     hex.EncodeToString(info.ChannelID[:]),
			"joinPolicy":    info.JoinPolicy,
			"allowSameRoot": info.AllowSameRoot,
			"hasJoinToken":  info.HasJoinToken,
		})
	})
	mux.HandleFunc("POST "+PathAPIChannelsDelete, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID  string `json:"serverId"`
			ChannelID string `json:"channelId"`
			ActorLeaf string `json:"actorLeaf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ActorLeaf) {
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		actorLeaf, err := hex.DecodeString(req.ActorLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.DeleteChannel(r.Context(), req.ServerID, chID, actorLeaf); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("channels", req.ServerID, "")
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	})
	mux.HandleFunc("POST "+PathAPIChannelsResolve, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			Address  string `json:"address"`
			Token    string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		info, err := s.ResolveChannel(r.Context(), req.ServerID, req.Address, req.Token)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"channelId":     hex.EncodeToString(info.ChannelID[:]),
			"hostServer":    info.HostServer,
			"slug":          info.Slug,
			"kind":          info.Kind,
			"title":         info.Title,
			"ownerLeaf":     hex.EncodeToString(info.OwnerLeaf),
			"joinPolicy":    info.JoinPolicy,
			"allowSameRoot": info.AllowSameRoot,
			"hasJoinToken":  info.HasJoinToken,
		})
	})
	mux.HandleFunc("POST "+PathAPIChannelsJoin, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID      string `json:"serverId"`
			LeafPub       string `json:"leafPub"`
			ChannelID     string `json:"channelId"`
			HostServer    string `json:"hostServer"`
			Slug          string `json:"slug"`
			Kind          string `json:"kind"`
			Title         string `json:"title"`
			OwnerLeaf     string `json:"ownerLeaf"`
			JoinPolicy    string `json:"joinPolicy"`
			AllowSameRoot bool   `json:"allowSameRoot"`
			HasJoinToken  bool   `json:"hasJoinToken"`
			Token         string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var ownerLeaf []byte
		if req.OwnerLeaf != "" {
			ownerLeaf, _ = hex.DecodeString(req.OwnerLeaf)
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		joinedSeq, err := s.JoinChannel(r.Context(), req.ServerID, leafPub, protocol.ChannelInfo{
			ChannelID:     chID,
			HostServer:    req.HostServer,
			Slug:          req.Slug,
			Kind:          req.Kind,
			Title:         req.Title,
			OwnerLeaf:     ownerLeaf,
			JoinPolicy:    req.JoinPolicy,
			AllowSameRoot: req.AllowSameRoot,
			HasJoinToken:  req.HasJoinToken,
		}, req.Token)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("channels", req.ServerID, "")
		writeJSON(w, http.StatusOK, map[string]any{"joinedSeq": joinedSeq})
	})
	mux.HandleFunc("POST "+PathAPIChannelsLeave, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID  string `json:"serverId"`
			ChannelID string `json:"channelId"`
			LeafPub   string `json:"leafPub"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.LeaveChannel(r.Context(), req.ServerID, chID, leafPub); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("channels", req.ServerID, "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET "+PathAPIChannelsMembers, func(w http.ResponseWriter, r *http.Request) {
		srvID := r.URL.Query().Get("serverId")
		if !s.requireServerAccess(w, r, srvID) {
			return
		}
		chID, err := decodeHexID(r.URL.Query().Get("channelId"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, s.ListChannelMembers(srvID, chID))
	})
	mux.HandleFunc("POST "+PathAPIChannelsRole, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			ChannelID  string `json:"channelId"`
			ActorLeaf  string `json:"actorLeaf"`
			TargetLeaf string `json:"targetLeaf"`
			Role       string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		actor, err := hex.DecodeString(req.ActorLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		target, err := hex.DecodeString(req.TargetLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ActorLeaf) {
			return
		}
		if err := s.SetChannelRole(r.Context(), req.ServerID, chID, actor, target, req.Role); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIChannelsBan, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			ChannelID  string `json:"channelId"`
			ActorLeaf  string `json:"actorLeaf"`
			TargetLeaf string `json:"targetLeaf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		actor, err := hex.DecodeString(req.ActorLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		target, err := hex.DecodeString(req.TargetLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ActorLeaf) {
			return
		}
		if err := s.BanLeaf(r.Context(), req.ServerID, chID, actor, target); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET "+PathAPIChannelsMsgs, func(w http.ResponseWriter, r *http.Request) {
		srvID := r.URL.Query().Get("serverId")
		if !s.requireServerAccess(w, r, srvID) {
			return
		}
		chID, err := decodeHexID(r.URL.Query().Get("channelId"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		out, err := s.ListMessages(r.Context(), srvID, chID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIChannelsMsgs, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID      string   `json:"serverId"`
			ChannelID     string   `json:"channelId"`
			SenderLeaf    string   `json:"senderLeaf"`
			TargetLeaf    string   `json:"targetLeaf"`
			Text          string   `json:"text"`
			ReplyTo       string   `json:"replyTo"`
			Mentions      []string `json:"mentions"`
			AttachmentIDs []string `json:"attachmentIds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sender, err := hex.DecodeString(req.SenderLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var target []byte
		if req.TargetLeaf != "" {
			target, err = hex.DecodeString(req.TargetLeaf)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		var replyTo []byte
		if req.ReplyTo != "" {
			replyTo, err = hex.DecodeString(req.ReplyTo)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		var mentions [][]byte
		for _, mHex := range req.Mentions {
			raw, err := hex.DecodeString(mHex)
			if err == nil && len(raw) > 0 {
				mentions = append(mentions, raw)
			}
		}
		var atts [][16]byte
		for _, aHex := range req.AttachmentIDs {
			aid, err := decodeHexID(aHex)
			if err == nil {
				atts = append(atts, aid)
			}
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.SenderLeaf) {
			return
		}
		out, err := s.SendMessageWithOptions(r.Context(), SendMessageOptions{
			ServerID:      req.ServerID,
			ChannelID:     chID,
			SenderLeaf:    sender,
			TargetLeaf:    target,
			Text:          req.Text,
			ReplyTo:       replyTo,
			Mentions:      mentions,
			AttachmentIDs: atts,
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, out)
	})
	mux.HandleFunc("POST "+PathAPIChannelsCards, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID     string         `json:"serverId"`
			ChannelID    string         `json:"channelId"`
			SenderLeaf   string         `json:"senderLeaf"`
			TargetLeaf   string         `json:"targetLeaf"`
			CardType     string         `json:"cardType"`
			Data         map[string]any `json:"data"`
			FallbackText string         `json:"fallbackText"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.SenderLeaf) {
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sender, err := hex.DecodeString(req.SenderLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var target []byte
		if req.TargetLeaf != "" {
			target, err = hex.DecodeString(req.TargetLeaf)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		out, err := s.SendCardMessage(r.Context(), req.ServerID, chID, sender, target, req.CardType, req.Data, req.FallbackText)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, out)
	})
	mux.HandleFunc("POST "+PathAPIChannelsSync, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID  string `json:"serverId"`
			ChannelID string `json:"channelId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		inserted, atSeq, err := s.SyncChannel(r.Context(), req.ServerID, chID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"inserted": inserted, "atSeq": atSeq})
	})
	mux.HandleFunc("POST "+PathAPIChannelsSyncOffer, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID     string `json:"serverId"`
			ChannelID    string `json:"channelId"`
			ProviderLeaf string `json:"providerLeaf"`
			TargetLeaf   string `json:"targetLeaf"`
			TTLMinutes   int64  `json:"ttlMinutes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		prov, err := hex.DecodeString(req.ProviderLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var target []byte
		if req.TargetLeaf != "" {
			target, err = hex.DecodeString(req.TargetLeaf)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		ttl := DefaultSyncOfferTTL
		if req.TTLMinutes > 0 {
			ttl = time.Duration(req.TTLMinutes) * time.Minute
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ProviderLeaf) {
			return
		}
		offerObj, offerID, err := s.IssueSyncOffer(r.Context(), req.ServerID, chID, prov, target, ttl)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		raw, _ := protocol.MarshalCBOR(offerObj)
		writeJSON(w, http.StatusCreated, map[string]any{
			"offerId": hex.EncodeToString(offerID[:]),
			"offer":   hex.EncodeToString(raw),
		})
	})
	mux.HandleFunc("POST "+PathAPIChannelsSyncAcc, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID     string `json:"serverId"`
			ReceiverLeaf string `json:"receiverLeaf"`
			OfferHex     string `json:"offerHex"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		recv, err := hex.DecodeString(req.ReceiverLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		raw, err := hex.DecodeString(req.OfferHex)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var offerObj protocol.SignedObject
		if err := protocol.UnmarshalCBOR(raw, &offerObj); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ReceiverLeaf) {
			return
		}
		inserted, err := s.AcceptSyncOffer(r.Context(), req.ServerID, recv, &offerObj)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"inserted": inserted})
	})

	mux.HandleFunc("GET "+PathAPIContacts, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListContacts(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIContactsExport, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			LeafPub  string `json:"leafPub"`
			Note     string `json:"note"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.LeafPub) {
			return
		}
		card, err := s.ExportContactCardForServer(r.Context(), req.ServerID, leafPub, req.Note)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"card": card})
	})
	mux.HandleFunc("POST "+PathAPIContactsImport, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			Card     string `json:"card"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		srvRow, err := s.store.getServer(r.Context(), req.ServerID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		view, err := s.ImportContactCard(r.Context(), req.Card, srvRow.ServerPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("contacts", "", "")
		writeJSON(w, http.StatusCreated, view)
	})

	mux.HandleFunc("GET "+PathAPIMutes, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListMutedLeaves(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIMutes, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			LeafPub string `json:"leafPub"`
			Muted   bool   `json:"muted"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if req.Muted {
			err = s.MuteLeaf(r.Context(), pub)
		} else {
			err = s.UnmuteLeaf(r.Context(), pub)
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		s.publishStateChanged("mutes", "", "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST "+PathAPIBlocks, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			TargetLeaf string `json:"targetLeaf"`
			Blocked    bool   `json:"blocked"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pub, err := hex.DecodeString(req.TargetLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		if req.Blocked {
			err = s.BlockRootByLeaf(r.Context(), req.ServerID, pub)
		} else {
			err = s.UnblockRootByLeaf(r.Context(), req.ServerID, pub)
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET "+PathAPIDM, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListDMs(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if u, ok := userFromContext(r.Context()); ok && u.Role != LocalRoleAdmin {
			allowed := s.allowedServerSet(r.Context(), u)
			filtered := make([]DMView, 0, len(out))
			for _, item := range out {
				if allowed[item.ServerID] {
					filtered = append(filtered, item)
				}
			}
			out = filtered
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIDMRequest, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID      string `json:"serverId"`
			InitiatorLeaf string `json:"initiatorLeaf"`
			TargetLeaf    string `json:"targetLeaf"`
			TargetAgree   string `json:"targetAgreePub"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		initPub, err := hex.DecodeString(req.InitiatorLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		targetPub, err := hex.DecodeString(req.TargetLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var targetAgree []byte
		if req.TargetAgree != "" {
			targetAgree, err = hex.DecodeString(req.TargetAgree)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.InitiatorLeaf) {
			return
		}
		res, err := s.RequestDM(r.Context(), req.ServerID, initPub, targetPub, targetAgree)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"channelId":   hex.EncodeToString(res.ChannelID[:]),
			"state":       res.State,
			"expiresAtMs": res.ExpiresAtMs,
		})
	})
	mux.HandleFunc("POST "+PathAPIDMAccept, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID     string `json:"serverId"`
			ChannelID    string `json:"channelId"`
			ReceiverLeaf string `json:"receiverLeaf"`
			PeerLeaf     string `json:"peerLeaf"`
			PeerAgree    string `json:"peerAgreePub"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		recvPub, err := hex.DecodeString(req.ReceiverLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		peerPub, err := hex.DecodeString(req.PeerLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var peerAgree []byte
		if req.PeerAgree != "" {
			peerAgree, err = hex.DecodeString(req.PeerAgree)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ReceiverLeaf) {
			return
		}
		if err := s.AcceptDM(r.Context(), req.ServerID, chID, recvPub, peerPub, peerAgree); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIDMReject, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID     string `json:"serverId"`
			ChannelID    string `json:"channelId"`
			ReceiverLeaf string `json:"receiverLeaf"`
			Silent       bool   `json:"silent"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		recvPub, err := hex.DecodeString(req.ReceiverLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ReceiverLeaf) {
			return
		}
		if err := s.RejectDM(r.Context(), req.ServerID, chID, recvPub, req.Silent); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIDMDestroy, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID  string `json:"serverId"`
			ChannelID string `json:"channelId"`
			ActorLeaf string `json:"actorLeaf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		actorPub, err := hex.DecodeString(req.ActorLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.ActorLeaf) {
			return
		}
		if err := s.DestroyDM(r.Context(), req.ServerID, chID, actorPub); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIDMSend, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID                  string            `json:"serverId"`
			ChannelID                 string            `json:"channelId"`
			SenderLeaf                string            `json:"senderLeaf"`
			Text                      string            `json:"text"`
			ReplyTo                   string            `json:"replyTo"`
			Attachments               []DMAttachmentRef `json:"attachments"`
			AllowPlaintextIfForbidden bool              `json:"allowPlaintextIfForbidden"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.SenderLeaf) {
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sender, err := hex.DecodeString(req.SenderLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var replyTo []byte
		if req.ReplyTo != "" {
			replyTo, err = hex.DecodeString(req.ReplyTo)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		out, err := s.SendDMMessageWithOptions(r.Context(), req.ServerID, chID, sender, req.Text, replyTo, req.Attachments, req.AllowPlaintextIfForbidden)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, out)
	})

	mux.HandleFunc("POST "+PathAPIPresence, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			Mode     string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		if err := s.SetPresence(r.Context(), req.ServerID, req.Mode, nil); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIPresenceQuery, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID         string `json:"serverId"`
			ContextChannelID string `json:"contextChannelId"`
			TargetLeaf       string `json:"targetLeaf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ContextChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		target, err := hex.DecodeString(req.TargetLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) {
			return
		}
		state, err := s.QueryPresence(r.Context(), req.ServerID, chID, target)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"state": state})
	})

	mux.HandleFunc("POST "+PathAPIRetract, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			ChannelID  string `json:"channelId"`
			MessageID  string `json:"messageId"`
			SenderLeaf string `json:"senderLeaf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		msgID, err := decodeHexID(req.MessageID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sender, err := hex.DecodeString(req.SenderLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.SenderLeaf) {
			return
		}
		if err := s.RetractMessage(r.Context(), req.ServerID, chID, msgID, sender); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST "+PathAPIMediaUpload, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID     string `json:"serverId"`
			ChannelID    string `json:"channelId"`
			UploaderLeaf string `json:"uploaderLeaf"`
			ContentType  string `json:"contentType"`
			DataBase64   string `json:"dataBase64"`
			Encrypt      bool   `json:"encrypt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		uploader, err := hex.DecodeString(req.UploaderLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.UploaderLeaf) {
			return
		}
		raw, err := base64.StdEncoding.DecodeString(req.DataBase64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if req.Encrypt {
			res, fileKey, err := s.UploadEncryptedMedia(r.Context(), req.ServerID, chID, uploader, raw)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{
				"objectId":    hex.EncodeToString(res.ObjectID[:]),
				"sizeBytes":   res.SizeBytes,
				"expiresAtMs": res.ExpiresAtMs,
				"fileKey":     hex.EncodeToString(fileKey),
			})
			return
		}
		res, err := s.UploadMedia(r.Context(), req.ServerID, chID, uploader, req.ContentType, raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"objectId":    hex.EncodeToString(res.ObjectID[:]),
			"sizeBytes":   res.SizeBytes,
			"expiresAtMs": res.ExpiresAtMs,
		})
	})
	mux.HandleFunc("GET "+PathAPIMediaDownload, func(w http.ResponseWriter, r *http.Request) {
		chID, err := decodeHexID(r.URL.Query().Get("channelId"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		objID, err := decodeHexID(r.URL.Query().Get("objectId"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		viewer, err := hex.DecodeString(r.URL.Query().Get("viewerLeaf"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		serverID := r.URL.Query().Get("serverId")
		viewerHex := r.URL.Query().Get("viewerLeaf")
		if !s.requireServerAccess(w, r, serverID) || !s.requireLeafAccess(w, r, viewerHex) {
			return
		}
		fkHex := strings.TrimSpace(r.Header.Get(HeaderFileKey))
		if fkHex == "" {
			fkHex = r.URL.Query().Get("fileKey")
		}
		if fkHex == "" {
			if sealedFK, ct, kErr := s.store.getDMMediaKey(r.Context(), serverID, chID, objID); kErr == nil && len(sealedFK) > 0 {
				if fk, oErr := s.vault.Open(sealedFK, []byte(VaultDMKeyAAD)); oErr == nil {
					data, decErr := s.DownloadEncryptedMedia(r.Context(), serverID, chID, objID, viewer, fk)
					crypto.Zeroize(fk)
					if decErr != nil {
						writeErr(w, http.StatusBadRequest, decErr)
						return
					}
					writeSafeBlobHeaders(w, ct)
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write(data)
					return
				}
			}
		}
		if fkHex != "" {
			fk, err := hex.DecodeString(fkHex)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			data, err := s.DownloadEncryptedMedia(r.Context(), serverID, chID, objID, viewer, fk)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeSafeBlobHeaders(w, "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
		res, err := s.DownloadMedia(r.Context(), serverID, chID, objID, viewer)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeSafeBlobHeaders(w, res.ContentType)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(res.Data)
	})

	mux.HandleFunc("GET "+PathAPIStickers, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListFavoriteStickers(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIStickersImport, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ContentType string `json:"contentType"`
			DataBase64  string `json:"dataBase64"`
			Width       int    `json:"width"`
			Height      int    `json:"height"`
			Alt         string `json:"alt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(req.DataBase64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		view, err := s.ImportSticker(r.Context(), req.ContentType, raw, req.Width, req.Height, req.Alt)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("stickers", "", "")
		writeJSON(w, http.StatusCreated, view)
	})
	mux.HandleFunc("POST "+PathAPIStickersFavorite, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SHA256   string `json:"sha256"`
			Favorite bool   `json:"favorite"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.SetStickerFavorite(r.Context(), req.SHA256, req.Favorite); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("stickers", "", "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIStickersSend, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			ChannelID  string `json:"channelId"`
			SenderLeaf string `json:"senderLeaf"`
			TargetLeaf string `json:"targetLeaf"`
			SHA256     string `json:"sha256"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sender, err := hex.DecodeString(req.SenderLeaf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var target []byte
		if req.TargetLeaf != "" {
			target, err = hex.DecodeString(req.TargetLeaf)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		if !s.requireServerAccess(w, r, req.ServerID) || !s.requireLeafAccess(w, r, req.SenderLeaf) {
			return
		}
		msg, err := s.SendStickerMessage(r.Context(), req.ServerID, chID, sender, target, req.SHA256)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, msg)
	})
	mux.HandleFunc("GET "+PathAPIStickersBlob, func(w http.ResponseWriter, r *http.Request) {
		shaHex := r.URL.Query().Get("sha256")
		serverID := r.URL.Query().Get("serverId")
		var chID, objID [16]byte
		if v := r.URL.Query().Get("channelId"); v != "" {
			chID, _ = decodeHexID(v)
		}
		if v := r.URL.Query().Get("objectId"); v != "" {
			objID, _ = decodeHexID(v)
		}
		var viewer []byte
		if v := r.URL.Query().Get("viewerLeaf"); v != "" {
			viewer, _ = hex.DecodeString(v)
		}
		if serverID != "" {
			if !s.requireServerAccess(w, r, serverID) {
				return
			}
		}
		data, ct, hit, err := s.GetStickerBlob(r.Context(), shaHex, serverID, chID, objID, viewer)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		if hit {
			w.Header().Set("X-Sticker-Cache", "hit")
		} else {
			w.Header().Set("X-Sticker-Cache", "miss")
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		writeSafeBlobHeaders(w, ct)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})

	mux.HandleFunc("GET "+PathAPIStylePacks, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListStylePacks(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIStylePacks, func(w http.ResponseWriter, r *http.Request) {
		var req StylePackView
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.UpsertStylePack(r.Context(), req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("styles", "", "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("DELETE "+PathAPIStylePacks, func(w http.ResponseWriter, r *http.Request) {
		packID := r.URL.Query().Get("packId")
		if packID == "" {
			writeErr(w, http.StatusBadRequest, ErrInvalidConfig)
			return
		}
		if err := s.DeleteStylePack(r.Context(), packID); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		s.publishStateChanged("styles", "", "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET "+PathAPIStyleSlots, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.GetStyleSlotPrefs(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIStyleSlots, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Slot   string `json:"slot"`
			PackID string `json:"packId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.SetStyleSlotPref(r.Context(), req.Slot, req.PackID); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.publishStateChanged("styles", "", "")
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST "+PathAPIExportBackup, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Passphrase string `json:"passphrase"`
			RootPub    string `json:"rootPub"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if req.RootPub == "" {
			if !s.requireAdminUser(w, r) {
				return
			}
		} else {
			if !s.requireRootAccess(w, r, req.RootPub) {
				return
			}
		}
		var filter []byte
		if req.RootPub != "" {
			var err error
			filter, err = hex.DecodeString(req.RootPub)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		raw, err := s.ExportEncryptedBackup(r.Context(), req.Passphrase, filter)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="resonare-backup.rsonexp2"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("POST "+PathAPIImportBackup, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		var req struct {
			Passphrase string `json:"passphrase"`
			DataBase64 string `json:"dataBase64"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(req.DataBase64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sum, err := s.ImportEncryptedBackup(r.Context(), raw, req.Passphrase)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, sum)
	})
	mux.HandleFunc("GET "+PathAPIExportArchive, func(w http.ResponseWriter, r *http.Request) {
		chID, err := decodeHexID(r.URL.Query().Get("channelId"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		serverID := r.URL.Query().Get("serverId")
		if !s.requireServerAccess(w, r, serverID) {
			return
		}
		format := r.URL.Query().Get("format")
		if format == "md" || format == "markdown" {
			md, err := s.ExportChannelArchiveMarkdown(r.Context(), serverID, chID)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="channel-archive.md"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(md))
			return
		}
		raw, err := s.ExportChannelArchiveJSON(r.Context(), serverID, chID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="channel-archive.json"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})

	mux.HandleFunc("GET "+PathAPIAuthStatus, func(w http.ResponseWriter, r *http.Request) {
		enabled, err := s.AuthEnabled(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		var userPtr *LocalUserContext
		if enabled {
			if u, err := s.AuthenticateToken(r.Context(), extractBearerOrQueryToken(r)); err == nil {
				userPtr = &u
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":       enabled,
			"authenticated": !enabled || userPtr != nil,
			"embedded":      s.cfg.Embedded,
			"user":          userPtr,
		})
	})
	mux.HandleFunc("POST "+PathAPIAuthSetup, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sess, err := s.SetupAdminUser(r.Context(), req.Username, req.Password)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, sess)
	})
	mux.HandleFunc("POST "+PathAPIAuthLogin, func(w http.ResponseWriter, r *http.Request) {
		ipKey := requestClientIP(r)
		now := s.clock()
		if s.loginRate.isBlocked(ipKey, now) {
			writeErr(w, http.StatusTooManyRequests, errTooManyLoginAttempts)
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sess, err := s.LoginLocalUser(r.Context(), req.Username, req.Password)
		if err != nil {
			s.loginRate.recordFailure(ipKey, now)
			writeErr(w, http.StatusUnauthorized, err)
			return
		}
		s.loginRate.reset(ipKey)
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST "+PathAPIAuthLogout, func(w http.ResponseWriter, r *http.Request) {
		_ = s.LogoutToken(r.Context(), extractBearerOrQueryToken(r))
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET "+PathAPIAuthUsers, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		out, err := s.ListLocalUsers(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIAuthUsers, func(w http.ResponseWriter, r *http.Request) {
		if u, ok := userFromContext(r.Context()); ok && u.Role != LocalRoleAdmin {
			writeErr(w, http.StatusForbidden, ErrUnauthorized)
			return
		}
		var req struct {
			Username     string   `json:"username"`
			Password     string   `json:"password"`
			Role         string   `json:"role"`
			AllowedRoots []string `json:"allowedRoots"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.CreateLocalUser(r.Context(), req.Username, req.Password, req.Role, req.AllowedRoots); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
	})
	mux.HandleFunc("PUT "+PathAPIAuthUsers+"/{username}", func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		username := r.PathValue("username")
		var req struct {
			Role         string   `json:"role"`
			AllowedRoots []string `json:"allowedRoots"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.UpdateLocalUser(r.Context(), username, req.Role, req.AllowedRoots); err != nil {
			status := http.StatusBadRequest
			if err == ErrConflict {
				status = http.StatusConflict
			} else if err == ErrNotFound {
				status = http.StatusNotFound
			}
			writeErr(w, status, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("DELETE "+PathAPIAuthUsers+"/{username}", func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		username := r.PathValue("username")
		if err := s.DeleteLocalUser(r.Context(), username); err != nil {
			status := http.StatusBadRequest
			if err == ErrConflict {
				status = http.StatusConflict
			} else if err == ErrNotFound {
				status = http.StatusNotFound
			}
			writeErr(w, status, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST "+PathAPIAuthPassword, func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			writeErr(w, http.StatusUnauthorized, ErrUnauthorized)
			return
		}
		var req struct {
			OldPassword string `json:"oldPassword"`
			NewPassword string `json:"newPassword"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		sess, err := s.ChangeLocalPassword(r.Context(), user.Username, req.OldPassword, req.NewPassword)
		if err != nil {
			status := http.StatusBadRequest
			if err == ErrUnauthorized {
				status = http.StatusUnauthorized
			}
			writeErr(w, status, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})

	mux.HandleFunc("GET "+PathAPILANDiscovered, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.ListDiscoveredLANPeers())
	})
	mux.HandleFunc("GET "+PathAPILANPeers, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListPairedPeers(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPILANPairStart, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		sess, err := s.StartLANPairing(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST "+PathAPILANPairComplete, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		var req struct {
			PeerAddr    string `json:"peerAddr"`
			Code        string `json:"code"`
			Nonce       string `json:"nonce"`
			ResponderID string `json:"responderId"`
			SelfAddr    string `json:"selfAddr"`
			Label       string `json:"label"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		peer, err := s.CompleteLANPairing(r.Context(), req.PeerAddr, req.Code, req.Nonce, req.ResponderID, req.SelfAddr, req.Label)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, peer)
	})
	mux.HandleFunc("POST "+PathAPILANSync, func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAdminUser(w, r) {
			return
		}
		var req struct {
			PeerID string `json:"peerId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := s.SyncWithLANPeer(r.Context(), req.PeerID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST "+PathAPILANP2PPair, func(w http.ResponseWriter, r *http.Request) {
		var req lanPairRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := s.handleLANP2PPair(r.Context(), req, r.RemoteAddr)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST "+PathAPILANP2PSync, func(w http.ResponseWriter, r *http.Request) {
		var req lanSyncRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := s.handleLANP2PSync(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	return bodyLimitMiddleware(s.authMiddleware(mux))
}

func (s *Service) handleAPIWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: s.wsOriginPatterns(r),
	})
	if err != nil {
		return
	}
	defer func() { _ = ws.CloseNow() }()

	user, hasUser := userFromContext(r.Context())
	subID, evCh := s.bus.Subscribe()
	defer s.bus.Unsubscribe(subID)

	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			msgType, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			if msgType != websocket.MessageText {
				continue
			}
			var msg map[string]any
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
			if msg["type"] == "ping" {
				msg["type"] = "pong"
				msg["serverTimeMs"] = time.Now().UnixMilli()
				if out, err := json.Marshal(msg); err == nil {
					wCtx, wCancel := context.WithTimeout(ctx, DefaultWriteTimeout)
					_ = ws.Write(wCtx, websocket.MessageText, out)
					wCancel()
				}
			}
		}
	}()

	pingTicker := time.NewTicker(WSPingInterval)
	defer pingTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.ctx.Done():
			return
		case <-done:
			return
		case <-pingTicker.C:
			pCtx, pCancel := context.WithTimeout(ctx, WSPongTimeout)
			err := ws.Ping(pCtx)
			pCancel()
			if err != nil {
				return
			}
		case ev, ok := <-evCh:
			if !ok {
				return
			}
			if !s.eventAllowedForUser(ctx, ev, user, hasUser) {
				continue
			}
			out, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			wCtx, wCancel := context.WithTimeout(ctx, DefaultWriteTimeout)
			err = ws.Write(wCtx, websocket.MessageText, out)
			wCancel()
			if err != nil {
				return
			}
		}
	}
}