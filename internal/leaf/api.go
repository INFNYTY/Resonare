package leaf

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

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
			"ok":      true,
			"runtime": "resonare-leaf",
			"timeMs":  s.clock().UnixMilli(),
		})
	})

	mux.HandleFunc("GET "+PathAPIWS, s.handleAPIWS)

	mux.HandleFunc("GET "+PathAPIRoots, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListRoots(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIRoots, func(w http.ResponseWriter, r *http.Request) {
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
		writeJSON(w, http.StatusCreated, out)
	})

	mux.HandleFunc("GET "+PathAPILeaves, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListLeaves(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPILeaves, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RootPub     string `json:"rootPub"`
			Label       string `json:"label"`
			DisplayName string `json:"displayName"`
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
		out, err := s.CreateLeaf(r.Context(), rootPub, req.Label, req.DisplayName)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, out)
	})

	mux.HandleFunc("GET "+PathAPIServers, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListServers(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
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
		out, err := s.ConnectWithInvite(r.Context(), rootPub, req.InviteCode, req.WSURL)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("GET "+PathAPIChannels, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListChannels(r.Context(), r.URL.Query().Get("serverId"))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+PathAPIChannels, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			LeafPub  string `json:"leafPub"`
			Slug     string `json:"slug"`
			Kind     string `json:"kind"`
			Title    string `json:"title"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		info, err := s.CreateChannel(r.Context(), req.ServerID, leafPub, req.Slug, req.Kind, req.Title)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"serverId":   req.ServerID,
			"channelId":  hex.EncodeToString(info.ChannelID[:]),
			"hostServer": info.HostServer,
			"slug":       info.Slug,
			"kind":       info.Kind,
			"title":      info.Title,
			"joinToken":  info.JoinToken,
		})
	})

	mux.HandleFunc("POST "+PathAPIChannelsResolve, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			Address  string `json:"address"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		info, err := s.ResolveChannel(r.Context(), req.ServerID, req.Address)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"channelId":  hex.EncodeToString(info.ChannelID[:]),
			"hostServer": info.HostServer,
			"slug":       info.Slug,
			"kind":       info.Kind,
			"title":      info.Title,
		})
	})

	mux.HandleFunc("POST "+PathAPIChannelsJoin, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			LeafPub    string `json:"leafPub"`
			ChannelID  string `json:"channelId"`
			HostServer string `json:"hostServer"`
			Slug       string `json:"slug"`
			Kind       string `json:"kind"`
			Title      string `json:"title"`
			Token      string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		leafPub, err := hex.DecodeString(req.LeafPub)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		chID, err := decodeHexID(req.ChannelID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		joinedSeq, err := s.JoinChannel(r.Context(), req.ServerID, leafPub, protocol.ChannelInfo{
			ChannelID:  chID,
			HostServer: req.HostServer,
			Slug:       req.Slug,
			Kind:       req.Kind,
			Title:      req.Title,
		}, req.Token)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"joinedSeq": joinedSeq})
	})

	mux.HandleFunc("GET "+PathAPIChannelsMsgs, func(w http.ResponseWriter, r *http.Request) {
		chID, err := decodeHexID(r.URL.Query().Get("channelId"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		out, err := s.ListMessages(r.Context(), r.URL.Query().Get("serverId"), chID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("POST "+PathAPIChannelsMsgs, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID   string `json:"serverId"`
			ChannelID  string `json:"channelId"`
			SenderLeaf string `json:"senderLeaf"`
			TargetLeaf string `json:"targetLeaf"`
			Text       string `json:"text"`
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
		out, err := s.SendMessage(r.Context(), req.ServerID, chID, sender, target, req.Text)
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

	mux.HandleFunc("GET "+PathAPIContacts, func(w http.ResponseWriter, r *http.Request) {
		out, err := s.ListContacts(r.Context())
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

	mux.HandleFunc("POST "+PathAPIPresence, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ServerID string `json:"serverId"`
			Mode     string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.SetPresence(r.Context(), req.ServerID, req.Mode, nil); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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
		if err := s.RetractMessage(r.Context(), req.ServerID, chID, msgID, sender); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	return mux
}

func (s *Service) handleAPIWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = ws.CloseNow() }()

	subID, evCh := s.bus.Subscribe()
	defer s.bus.Unsubscribe(subID)

	ctx := r.Context()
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
					_ = ws.Write(ctx, websocket.MessageText, out)
				}
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case ev, ok := <-evCh:
			if !ok {
				return
			}
			out, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			if err := ws.Write(ctx, websocket.MessageText, out); err != nil {
				return
			}
		}
	}
}
