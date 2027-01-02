package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/INFNYTY/resonare/internal/server/hooks"
	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/coder/websocket"
)

type sessionState struct {
	srv            *Server
	ws             *websocket.Conn
	ctx            context.Context
	cancel         context.CancelFunc
	writeCh        chan []byte
	closeOnce      sync.Once
	challengeNonce []byte
	challengeExpMs int64
	challengeUsed  bool
	authenticated  atomic.Bool
	registered     bool
	botDeclared    bool
	rootPub        []byte
	httpOrigin     string
	connPtr        atomic.Pointer[clientConn]
	connReadyCh    chan struct{}
}

func (st *sessionState) close() {
	st.closeOnce.Do(func() {
		st.cancel()
		_ = st.ws.CloseNow()
	})
}

func (st *sessionState) enqueue(raw []byte) {
	select {
	case st.writeCh <- raw:
	default:
		st.close()
	}
}

func (st *sessionState) sendFrame(frame protocol.WireFrame) {
	raw, err := protocol.MarshalCBOR(frame)
	if err != nil {
		return
	}
	st.enqueue(raw)
}

func (st *sessionState) sendOK(reqID uint64, result any) {
	var raw []byte
	if result != nil {
		var err error
		raw, err = protocol.MarshalCBOR(result)
		if err != nil {
			st.sendErr(reqID, protocol.ErrCodeInternal, err.Error())
			return
		}
	}
	st.sendFrame(protocol.WireFrame{
		Kind: protocol.FrameKindResponse,
		Response: &protocol.RPCResponse{
			ReqID:  reqID,
			OK:     true,
			Result: raw,
		},
	})
}

func (st *sessionState) sendErr(reqID uint64, code, msg string) {
	st.sendFrame(protocol.WireFrame{
		Kind: protocol.FrameKindResponse,
		Response: &protocol.RPCResponse{
			ReqID: reqID,
			OK:    false,
			Error: &protocol.RPCError{Code: code, Message: msg},
		},
	})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(protocol.MaxWireFrameBytes)

	s.wg.Add(1)
	defer s.wg.Done()

	ctx, cancel := context.WithCancel(s.baseContext())
	origin := s.cfg.PublicBaseURL
	if origin == "" && r.Host != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		} else if xfp := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); xfp != "" {
			first, _, _ := strings.Cut(xfp, ",")
			if strings.EqualFold(strings.TrimSpace(first), "https") {
				scheme = "https"
			}
		}
		origin = scheme + "://" + r.Host
	}
	st := &sessionState{
		srv:         s,
		ws:          ws,
		ctx:         ctx,
		cancel:      cancel,
		writeCh:     make(chan []byte, s.cfg.SendQueueSize),
		httpOrigin:  strings.TrimRight(origin, "/"),
		connReadyCh: make(chan struct{}, 1),
	}
	defer func() {
		if c := st.connPtr.Load(); c != nil {
			for _, item := range s.bridge.DisconnectConn(c.id) {
				if raw, err := encodeEventFrame(protocol.EventSyncBridgeClosed, protocol.SyncBridgeClosedEvent{
					OfferID: item.OfferID,
				}); err == nil {
					s.hub.SendToConn(item.PeerConn, raw)
				}
			}
			stillOnline, rootPub := s.hub.Unregister(c)
			if !stillOnline && len(rootPub) > 0 {
				s.presence.Remove(rootPub)
			}
		}
		st.close()
	}()

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		st.writerLoop()
	}()

	pingDone := make(chan struct{})
	go func() {
		defer close(pingDone)
		ticker := time.NewTicker(WSPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pCtx, pCancel := context.WithTimeout(ctx, WSPongTimeout)
				err := ws.Ping(pCtx)
				pCancel()
				if err != nil {
					st.close()
					return
				}
			}
		}
	}()

	idleTimer := time.AfterFunc(s.cfg.IdleUnauthTimeout, func() {
		if !st.authenticated.Load() {
			st.close()
		}
	})
	defer idleTimer.Stop()

	for {
		msgType, data, err := ws.Read(ctx)
		if err != nil {
			break
		}
		if msgType != websocket.MessageBinary {
			st.sendErr(0, protocol.ErrCodeMalformed, "binary cbor frame required")
			continue
		}
		var frame protocol.WireFrame
		if err := protocol.UnmarshalCBOR(data, &frame); err != nil {
			st.sendErr(0, protocol.ErrCodeMalformed, err.Error())
			continue
		}
		if frame.Kind != protocol.FrameKindRequest || frame.Request == nil {
			st.sendErr(0, protocol.ErrCodeMalformed, "expected request frame")
			continue
		}
		wasAuthed := st.authenticated.Load()
		st.handleRequest(frame.Request)
		if !wasAuthed && st.authenticated.Load() {
			idleTimer.Stop()
		}
	}

	st.close()
	<-pingDone
	<-writerDone
}

func (st *sessionState) writerLoop() {
	for {
		c := st.connPtr.Load()
		if c != nil {
			select {
			case <-st.ctx.Done():
				return
			case raw := <-st.writeCh:
				if !st.writeBinary(raw) {
					return
				}
			case raw := <-c.sendCh:
				if len(raw) == 0 {
					continue
				}
				if !st.writeBinary(raw) {
					return
				}
			}
		} else {
			select {
			case <-st.ctx.Done():
				return
			case <-st.connReadyCh:
			case raw := <-st.writeCh:
				if !st.writeBinary(raw) {
					return
				}
			}
		}
	}
}

func (st *sessionState) writeBinary(raw []byte) bool {
	wCtx, cancel := context.WithTimeout(st.ctx, st.srv.cfg.WriteTimeout)
	err := st.ws.Write(wCtx, websocket.MessageBinary, raw)
	cancel()
	if err != nil {
		st.close()
		return false
	}
	return true
}

func (st *sessionState) handleRequest(req *protocol.RPCRequest) {
	switch req.Method {
	case protocol.MethodHello:
		st.handleHello(req)
	case protocol.MethodAuth:
		st.handleAuth(req)
	case protocol.MethodInviteRedeem:
		st.handleInviteRedeem(req)
	case protocol.MethodLeafRegister:
		st.handleLeafRegister(req)
	case protocol.MethodLeafRetire:
		st.handleLeafRetire(req)
	case protocol.MethodProfileUpdate:
		st.handleProfileUpdate(req)
	case protocol.MethodChannelCreate:
		st.handleChannelCreate(req)
	case protocol.MethodChannelResolve:
		st.handleChannelResolve(req)
	case protocol.MethodChannelJoin:
		st.handleChannelJoin(req)
	case protocol.MethodChannelLeave:
		st.handleChannelLeave(req)
	case protocol.MethodChannelUpdate:
		st.handleChannelUpdate(req)
	case protocol.MethodChannelInvite:
		st.handleChannelInvite(req)
	case protocol.MethodChannelDelete:
		st.handleChannelDelete(req)
	case protocol.MethodChannelSetRole:
		st.handleChannelSetRole(req)
	case protocol.MethodChannelBan:
		st.handleChannelBan(req)
	case protocol.MethodMessageSend:
		st.handleMessageSend(req)
	case protocol.MethodMessageRetract:
		st.handleMessageRetract(req)
	case protocol.MethodChannelSync:
		st.handleChannelSync(req)
	case protocol.MethodDMRequest:
		st.handleDMRequest(req)
	case protocol.MethodDMAccept:
		st.handleDMAccept(req)
	case protocol.MethodDMReject:
		st.handleDMReject(req)
	case protocol.MethodDMDestroy:
		st.handleDMDestroy(req)
	case protocol.MethodBlockAdd:
		st.handleBlockAdd(req)
	case protocol.MethodBlockRemove:
		st.handleBlockRemove(req)
	case protocol.MethodPresenceSet:
		st.handlePresenceSet(req)
	case protocol.MethodPresenceQuery:
		st.handlePresenceQuery(req)
	case protocol.MethodMediaUpload:
		st.handleMediaUpload(req)
	case protocol.MethodMediaDownload:
		st.handleMediaDownload(req)
	case protocol.MethodMediaUploadInit:
		st.handleMediaUploadInit(req)
	case protocol.MethodMediaUploadCommit:
		st.handleMediaUploadCommit(req)
	case protocol.MethodMediaDownloadURL:
		st.handleMediaDownloadURL(req)
	case protocol.MethodSyncBridgeRegister:
		st.handleSyncBridgeRegister(req)
	case protocol.MethodSyncBridgeOpen:
		st.handleSyncBridgeOpen(req)
	case protocol.MethodSyncBridgeRelay:
		st.handleSyncBridgeRelay(req)
	case protocol.MethodSyncBridgeClose:
		st.handleSyncBridgeClose(req)
	default:
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "unknown method")
	}
}

func (st *sessionState) handleHello(req *protocol.RPCRequest) {
	if st.authenticated.Load() {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "already authenticated")
		return
	}
	var params protocol.HelloParams
	if len(req.Params) > 0 {
		if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
			return
		}
		if params.ProtocolVersion != protocol.ProtocolVersion {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "unsupported protocol version")
			return
		}
	}

	nonce, err := crypto.RandomBytes(ChallengeNonceBytes)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	expMs := nowMs + st.srv.cfg.ChallengeTTL.Milliseconds()
	challengeObj, err := protocol.SealSigned(protocol.SignKindAuthChallenge, st.srv.cfg.ServerPrivKey, protocol.AuthChallengePayload{
		Nonce:       nonce,
		IssuedAtMs:  nowMs,
		ExpiresAtMs: expMs,
	})
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	policyObj, err := st.srv.SignedPolicy(st.ctx)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.challengeNonce = nonce
	st.challengeExpMs = expMs
	st.challengeUsed = false
	st.sendOK(req.ReqID, protocol.HelloResult{
		ProtocolVersion: protocol.ProtocolVersion,
		ServerPub:       st.srv.ServerPub(),
		HostServer:      st.srv.cfg.HostServer,
		Challenge:       challengeObj,
		Policy:          policyObj,
	})
}

func (st *sessionState) handleAuth(req *protocol.RPCRequest) {
	if st.authenticated.Load() {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "already authenticated")
		return
	}
	if st.challengeNonce == nil || st.challengeUsed {
		st.sendErr(req.ReqID, protocol.ErrCodeUnauthorized, "challenge missing or already used")
		return
	}
	if st.srv.cfg.Clock().UnixMilli() > st.challengeExpMs {
		st.sendErr(req.ReqID, protocol.ErrCodeUnauthorized, "challenge expired")
		return
	}

	var params protocol.AuthParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	payload, err := protocol.DecodeSigned[protocol.AuthResponsePayload](params.Response, protocol.SignKindAuthResponse)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeUnauthorized, "invalid auth signature")
		return
	}
	if len(payload.RootPub) != crypto.Ed25519PublicKeySize ||
		!bytes.Equal(payload.RootPub, params.Response.Signer) ||
		!bytes.Equal(payload.ServerPub, st.srv.pub) ||
		subtle.ConstantTimeCompare(payload.Nonce, st.challengeNonce) != 1 {
		st.sendErr(req.ReqID, protocol.ErrCodeUnauthorized, "auth challenge mismatch")
		return
	}
	st.challengeUsed = true

	rootRec, err := st.srv.cfg.Store.GetRoot(st.ctx, payload.RootPub)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if err == nil && rootRec.Status == store.StatusRevoked {
		st.sendErr(req.ReqID, protocol.ErrCodeRevoked, "root identity revoked")
		return
	}

	st.authenticated.Store(true)
	st.registered = err == nil
	st.botDeclared = payload.IsBot
	st.rootPub = append([]byte(nil), payload.RootPub...)
	var regLeaves [][]byte
	if st.registered {
		st.attachHub()
		if leaves, lErr := st.srv.cfg.Store.ListActiveLeavesByRoot(st.ctx, st.rootPub); lErr == nil {
			regLeaves = make([][]byte, 0, len(leaves))
			for _, lf := range leaves {
				regLeaves = append(regLeaves, lf.LeafPub)
			}
		}
	}
	st.sendOK(req.ReqID, protocol.AuthResult{
		Registered:       st.registered,
		RootPub:          st.rootPub,
		RegisteredLeaves: regLeaves,
	})
}

func (st *sessionState) attachHub() {
	if st.connPtr.Load() != nil {
		return
	}
	c := st.srv.hub.Register(st.rootPub, st.srv.cfg.SendQueueSize, st.close)
	st.connPtr.Store(c)
	select {
	case st.connReadyCh <- struct{}{}:
	default:
	}
}

func (st *sessionState) connID() uint64 {
	if c := st.connPtr.Load(); c != nil {
		return c.id
	}
	return 0
}

func (st *sessionState) requireAuth(reqID uint64) bool {
	if !st.authenticated.Load() {
		st.sendErr(reqID, protocol.ErrCodeUnauthorized, "authentication required")
		return false
	}
	return true
}

func (st *sessionState) requireRegistered(reqID uint64) bool {
	if !st.requireAuth(reqID) {
		return false
	}
	if !st.registered {
		st.sendErr(reqID, protocol.ErrCodeForbidden, "invite redemption required")
		return false
	}
	return true
}

func (st *sessionState) handleInviteRedeem(req *protocol.RPCRequest) {
	if !st.requireAuth(req.ReqID) {
		return
	}
	var params protocol.InviteRedeemParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil || len(params.Token) < protocol.InviteTokenLength {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid invite token")
		return
	}
	tokHash := crypto.HashToken(params.Token)
	nowMs := st.srv.cfg.Clock().UnixMilli()
	err := st.srv.cfg.Store.RedeemInviteAndBindRoot(st.ctx, tokHash, st.rootPub, st.botDeclared, nowMs)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidToken), errors.Is(err, store.ErrInviteExhausted),
			errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			st.sendErr(req.ReqID, protocol.ErrCodeInvalidInvite, err.Error())
		case errors.Is(err, store.ErrRootRevoked):
			st.sendErr(req.ReqID, protocol.ErrCodeRevoked, err.Error())
		case errors.Is(err, store.ErrConflict):
			st.sendErr(req.ReqID, protocol.ErrCodeConflict, err.Error())
		default:
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		}
		return
	}
	st.registered = true
	st.attachHub()
	st.sendOK(req.ReqID, protocol.AuthResult{Registered: true, RootPub: st.rootPub})
}

func (st *sessionState) handleLeafRegister(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.LeafRegisterParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	payload, err := protocol.DecodeSigned[protocol.LeafIdentityPayload](params.Identity, protocol.SignKindLeafIdentity)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid leaf identity signature")
		return
	}
	if payload.FormatVersion != protocol.ProtocolVersion ||
		len(payload.LeafPub) != ed25519.PublicKeySize ||
		!bytes.Equal(payload.LeafPub, params.Identity.Signer) ||
		!bytes.Equal(payload.ServerPub, st.srv.pub) ||
		len(payload.AgreementPub) != crypto.X25519KeySize {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "leaf identity fields mismatch")
		return
	}
	existing, getErr := st.srv.cfg.Store.GetLeaf(st.ctx, payload.LeafPub)
	if getErr == nil {
		if !bytes.Equal(existing.RootPub, st.rootPub) {
			st.sendErr(req.ReqID, protocol.ErrCodeConflict, "leaf already registered")
			return
		}
		if existing.Status != store.StatusActive {
			st.sendErr(req.ReqID, protocol.ErrCodeRevoked, "leaf identity retired")
			return
		}
		var prev protocol.CosignedObject
		if protocol.UnmarshalCBOR(existing.CosignedBytes, &prev) == nil {
			st.sendOK(req.ReqID, &prev)
			return
		}
	}
	pol, polErr := st.srv.cfg.Store.GetPolicy(st.ctx)
	if polErr != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, polErr.Error())
		return
	}
	if pol.MaxLeavesPerRoot > 0 {
		count, cErr := st.srv.cfg.Store.CountActiveLeavesByRoot(st.ctx, st.rootPub)
		if cErr != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, cErr.Error())
			return
		}
		if count >= pol.MaxLeavesPerRoot {
			st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "callsign limit reached for license")
			return
		}
	}
	cosigned, err := protocol.CosignObject(params.Identity, protocol.SignKindLeafIdentity, st.srv.cfg.ServerPrivKey)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	cosignedBytes, err := protocol.MarshalCBOR(cosigned)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	err = st.srv.cfg.Store.RegisterLeaf(st.ctx, store.LeafRecord{
		LeafPub:       payload.LeafPub,
		RootPub:       st.rootPub,
		AgreementPub:  payload.AgreementPub,
		Status:        store.StatusActive,
		CosignedBytes: cosignedBytes,
		CreatedAtMs:   st.srv.cfg.Clock().UnixMilli(),
	})
	if errors.Is(err, store.ErrConflict) {
		existing, getErr := st.srv.cfg.Store.GetLeaf(st.ctx, payload.LeafPub)
		if getErr == nil && bytes.Equal(existing.RootPub, st.rootPub) {
			var prev protocol.CosignedObject
			if protocol.UnmarshalCBOR(existing.CosignedBytes, &prev) == nil {
				st.sendOK(req.ReqID, &prev)
				return
			}
		}
		st.sendErr(req.ReqID, protocol.ErrCodeConflict, "leaf already registered")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.sendOK(req.ReqID, cosigned)
}

func (st *sessionState) handleLeafRetire(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params struct {
		LeafPub []byte `cbor:"leaf"`
	}
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	leaf, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.LeafPub)
	if errors.Is(err, store.ErrNotFound) || !bytes.Equal(leaf.RootPub, st.rootPub) {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "leaf not owned by caller")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if err := st.srv.cfg.Store.RetireLeaf(st.ctx, params.LeafPub); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleProfileUpdate(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ProfileUpdateParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	payload, err := protocol.DecodeSigned[protocol.ProfilePayload](params.Profile, protocol.SignKindProfile)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid profile signature")
		return
	}
	leaf, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.Profile.Signer)
	if err != nil || !bytes.Equal(leaf.RootPub, st.rootPub) || leaf.Status != store.StatusActive {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "leaf not usable")
		return
	}
	raw, err := protocol.MarshalCBOR(params.Profile)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	err = st.srv.cfg.Store.UpsertProfile(st.ctx, store.ProfileRecord{
		LeafPub:            params.Profile.Signer,
		Revision:           payload.Revision,
		SignedProfileBytes: raw,
		UpdatedAtMs:        st.srv.cfg.Clock().UnixMilli(),
	})
	if errors.Is(err, store.ErrConflict) {
		st.sendErr(req.ReqID, protocol.ErrCodeConflict, "stale profile revision")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.sendOK(req.ReqID, map[string]any{"revision": payload.Revision})
}

func (st *sessionState) requireOwnedActiveLeaf(reqID uint64, leafPub []byte) bool {
	leaf, err := st.srv.cfg.Store.GetLeaf(st.ctx, leafPub)
	if errors.Is(err, store.ErrNotFound) || !bytes.Equal(leaf.RootPub, st.rootPub) || leaf.Status != store.StatusActive {
		st.sendErr(reqID, protocol.ErrCodeForbidden, "leaf not owned or inactive")
		return false
	}
	if err != nil {
		st.sendErr(reqID, protocol.ErrCodeInternal, err.Error())
		return false
	}
	return true
}

func (st *sessionState) handleChannelCreate(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelCreateParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if params.Kind != protocol.ChannelKindPublic && params.Kind != protocol.ChannelKindPrivate && params.Kind != protocol.ChannelKindPersonal {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "unsupported channel kind")
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.CreatorLeaf) {
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	pol, polErr := st.srv.cfg.Store.GetPolicy(st.ctx)
	if polErr != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, polErr.Error())
		return
	}
	if params.Kind == protocol.ChannelKindPublic && !pol.AllowPublicCreate {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "public channel creation disabled by relay policy")
		return
	}
	if params.Kind == protocol.ChannelKindPrivate && !pol.AllowPrivateCreate {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "private channel creation disabled by relay policy")
		return
	}
	if params.Kind == protocol.ChannelKindPersonal && pol.MaxPersonalPerLeaf > 0 {
		n, err := st.srv.cfg.Store.CountOwnedPersonalByLeaf(st.ctx, params.CreatorLeaf)
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		if n >= pol.MaxPersonalPerLeaf {
			st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "personal broadcast limit reached for callsign")
			return
		}
	}
	if (params.Kind == protocol.ChannelKindPublic || params.Kind == protocol.ChannelKindPrivate) && pol.MaxChannelsPerRoot > 0 {
		n, err := st.srv.cfg.Store.CountOwnedChannelsByRoot(st.ctx, st.rootPub)
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		if n >= pol.MaxChannelsPerRoot {
			st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "channel quota reached for license")
			return
		}
	}

	rawSlug := strings.TrimSpace(params.Slug)
	if rawSlug == "" {
		rnd, err := crypto.RandomBytes(4)
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		prefix := "ch-"
		if params.Kind == protocol.ChannelKindPersonal {
			prefix = "bc-"
		}
		rawSlug = prefix + hex.EncodeToString(rnd)
	}
	addr, err := protocol.ParseChannelAddress(protocol.PublicChannelPrefix + rawSlug)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid channel slug")
		return
	}
	if pol.MaxChannelCreatePerHour > 0 && !st.srv.allowChannelCreate(st.rootPub, pol.MaxChannelCreatePerHour, nowMs) {
		st.sendErr(req.ReqID, protocol.ErrCodeRateLimited, "channel creation rate limit exceeded")
		return
	}
	title := strings.TrimSpace(params.Title)
	if title == "" {
		title = addr.Slug
	}

	joinPolicy := strings.TrimSpace(params.JoinPolicy)
	if joinPolicy == "" {
		joinPolicy = protocol.JoinPolicyToken
	}
	if joinPolicy != protocol.JoinPolicyToken && joinPolicy != protocol.JoinPolicyInviteOnly {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid join policy")
		return
	}
	allowSameRoot := params.AllowSameRoot

	var joinToken string
	var joinTokenHash []byte
	if params.Kind == protocol.ChannelKindPrivate {
		if joinPolicy == protocol.JoinPolicyToken {
			if len(params.JoinTokenHash) > 0 {
				if len(params.JoinTokenHash) != 32 {
					st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid join token hash length")
					return
				}
				joinTokenHash = append([]byte(nil), params.JoinTokenHash...)
			} else {
				tokBytes, err := crypto.RandomBytes(JoinTokenBytes)
				if err != nil {
					st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
					return
				}
				joinToken = encodeBase64URL(tokBytes)
				h := crypto.HashToken([]byte(joinToken))
				joinTokenHash = h[:]
			}
		}
	} else {
		joinPolicy = protocol.JoinPolicyToken
		allowSameRoot = false
	}

	chID := newUUIDv7()
	rec := store.ChannelRecord{
		ChannelID:     chID,
		HostServer:    st.srv.cfg.HostServer,
		Slug:          addr.Slug,
		Kind:          params.Kind,
		Title:         title,
		JoinTokenHash: joinTokenHash,
		JoinPolicy:    joinPolicy,
		AllowSameRoot: allowSameRoot,
		NextSeq:       0,
		CreatedAtMs:   nowMs,
	}
	owner := store.MemberRecord{
		ChannelID: chID,
		LeafPub:   params.CreatorLeaf,
		RootPub:   st.rootPub,
		Role:      protocol.MemberRoleOwner,
		JoinedSeq: 0,
		State:     store.MemberStateActive,
	}
	if err := st.srv.cfg.Store.CreateChannel(st.ctx, rec, owner); err != nil {
		if pol.MaxChannelCreatePerHour > 0 {
			st.srv.chRate.Refund(st.rootPub)
		}
		if errors.Is(err, store.ErrConflict) {
			st.sendErr(req.ReqID, protocol.ErrCodeConflict, "channel slug already exists")
			return
		}
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	info := channelInfoFromRecord(rec, params.CreatorLeaf)
	info.JoinToken = joinToken
	st.sendOK(req.ReqID, info)
}

func channelInfoFromRecord(ch store.ChannelRecord, ownerLeaf []byte) protocol.ChannelInfo {
	jp := ch.JoinPolicy
	if jp == "" {
		jp = protocol.JoinPolicyToken
	}
	return protocol.ChannelInfo{
		ChannelID:     ch.ChannelID,
		HostServer:    ch.HostServer,
		Slug:          ch.Slug,
		Kind:          ch.Kind,
		Title:         ch.Title,
		OwnerLeaf:     ownerLeaf,
		JoinPolicy:    jp,
		AllowSameRoot: ch.AllowSameRoot,
		HasJoinToken:  len(ch.JoinTokenHash) == 32,
		NextSeq:       ch.NextSeq,
	}
}

func (st *sessionState) findChannelOwnerLeaf(channelID [16]byte) []byte {
	members, err := st.srv.cfg.Store.ListActiveMembers(st.ctx, channelID)
	if err != nil {
		return nil
	}
	for _, m := range members {
		if m.Role == protocol.MemberRoleOwner {
			return m.LeafPub
		}
	}
	return nil
}

func (st *sessionState) pushEventToRoots(roots [][]byte, eventName string, data any) {
	rawData, err := protocol.MarshalCBOR(data)
	if err != nil {
		return
	}
	rawFrame, err := protocol.MarshalCBOR(protocol.WireFrame{
		Kind: protocol.FrameKindEvent,
		Event: &protocol.ServerEvent{
			Event: eventName,
			Data:  rawData,
		},
	})
	if err != nil {
		return
	}
	st.srv.hub.FanoutRoots(roots, 0, rawFrame)
}

func (st *sessionState) handleChannelResolve(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelResolveParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	addr, err := protocol.ParseChannelAddress(params.Address)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if addr.HostServer != "" && addr.HostServer != st.srv.cfg.HostServer {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel belongs to another host server")
		return
	}
	ch, err := st.srv.cfg.Store.ResolveChannelBySlug(st.ctx, addr.Slug)
	if errors.Is(err, store.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if ch.Kind == protocol.ChannelKindDM {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if ch.Kind == protocol.ChannelKindPrivate {
		allowedSameRoot := false
		if banned, bErr := st.srv.cfg.Store.IsRootBanned(st.ctx, ch.ChannelID, st.rootPub); bErr == nil && !banned {
			if existing, eErr := st.srv.cfg.Store.ListActiveMembersByRoot(st.ctx, ch.ChannelID, st.rootPub); eErr == nil && len(existing) > 0 {
				allowedSameRoot = true
			}
		}
		if !allowedSameRoot {
			if ch.JoinPolicy == protocol.JoinPolicyInviteOnly || len(ch.JoinTokenHash) != 32 {
				st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "channel is invite-only")
				return
			}
			tok := strings.TrimSpace(addr.Token)
			if tok == "" {
				tok = strings.TrimSpace(params.Token)
			}
			h := crypto.HashToken([]byte(tok))
			if tok == "" || subtle.ConstantTimeCompare(h[:], ch.JoinTokenHash) != 1 {
				st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "invalid private channel token")
				return
			}
		}
	}
	st.sendOK(req.ReqID, channelInfoFromRecord(ch, st.findChannelOwnerLeaf(ch.ChannelID)))
}

func (st *sessionState) handleChannelJoin(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelJoinParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.LeafPub) {
		return
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, params.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if ch.Kind == protocol.ChannelKindDM {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "cannot join dm channel")
		return
	}
	if ch.Kind == protocol.ChannelKindPrivate {
		if banned, bErr := st.srv.cfg.Store.IsRootBanned(st.ctx, params.ChannelID, st.rootPub); bErr != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, bErr.Error())
			return
		} else if banned {
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "banned from channel")
			return
		}
		allowWithoutToken := false
		if existing, eErr := st.srv.cfg.Store.ListActiveMembersByRoot(st.ctx, params.ChannelID, st.rootPub); eErr == nil && len(existing) > 0 {
			for _, em := range existing {
				if em.Role == protocol.MemberRoleOwner || em.Role == protocol.MemberRoleAdmin {
					allowWithoutToken = true
					break
				}
			}
			if !allowWithoutToken && ch.AllowSameRoot {
				allowWithoutToken = true
			}
		}
		if !allowWithoutToken {
			if ch.JoinPolicy == protocol.JoinPolicyInviteOnly || len(ch.JoinTokenHash) != 32 {
				st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "channel is invite-only")
				return
			}
			h := crypto.HashToken([]byte(params.Token))
			if params.Token == "" || subtle.ConstantTimeCompare(h[:], ch.JoinTokenHash) != 1 {
				st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "invalid private channel token")
				return
			}
		}
	}
	joinedSeq, err := st.srv.cfg.Store.JoinChannel(st.ctx, store.MemberRecord{
		ChannelID: params.ChannelID,
		LeafPub:   params.LeafPub,
		RootPub:   st.rootPub,
		Role:      protocol.MemberRoleMember,
		State:     store.MemberStateActive,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrChannelBanned):
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "banned from channel")
		case errors.Is(err, store.ErrConflict):
			st.sendErr(req.ReqID, protocol.ErrCodeConflict, "already a member")
		default:
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		}
		return
	}
	st.sendOK(req.ReqID, map[string]any{"joined_seq": joinedSeq})
}

func (st *sessionState) handleChannelUpdate(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelUpdateParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ActorLeaf) {
		return
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, params.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if ch.Kind == protocol.ChannelKindDM {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "cannot update dm channel")
		return
	}
	mem, err := st.srv.cfg.Store.GetMember(st.ctx, params.ChannelID, params.ActorLeaf)
	if err != nil || mem.State != store.MemberStateActive || (mem.Role != protocol.MemberRoleOwner && mem.Role != protocol.MemberRoleAdmin) {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "only owner or admin can update channel")
		return
	}

	nextTitle := ch.Title
	if params.Title != nil {
		trimmed := strings.TrimSpace(*params.Title)
		if trimmed != "" {
			nextTitle = trimmed
		}
	}
	nextPolicy := ch.JoinPolicy
	if nextPolicy == "" {
		nextPolicy = protocol.JoinPolicyToken
	}
	if params.JoinPolicy != nil {
		jp := strings.TrimSpace(*params.JoinPolicy)
		if jp != protocol.JoinPolicyToken && jp != protocol.JoinPolicyInviteOnly {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid join policy")
			return
		}
		if ch.Kind == protocol.ChannelKindPrivate {
			nextPolicy = jp
		}
	}
	nextSameRoot := ch.AllowSameRoot
	if params.AllowSameRoot != nil && ch.Kind == protocol.ChannelKindPrivate {
		nextSameRoot = *params.AllowSameRoot
	}

	updateTokenHash := false
	var nextTokenHash []byte
	if ch.Kind == protocol.ChannelKindPrivate {
		if nextPolicy == protocol.JoinPolicyInviteOnly {
			updateTokenHash = true
			nextTokenHash = nil
		} else if params.SetTokenHash {
			if len(params.JoinTokenHash) != 0 && len(params.JoinTokenHash) != 32 {
				st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid join token hash length")
				return
			}
			updateTokenHash = true
			nextTokenHash = append([]byte(nil), params.JoinTokenHash...)
		}
		finalHashEmpty := (updateTokenHash && len(nextTokenHash) != 32) || (!updateTokenHash && len(ch.JoinTokenHash) != 32)
		if nextPolicy == protocol.JoinPolicyToken && finalHashEmpty {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "token hash required for token join policy")
			return
		}
	}

	updated, err := st.srv.cfg.Store.UpdateChannel(st.ctx, params.ChannelID, nextTitle, nextPolicy, nextSameRoot, updateTokenHash, nextTokenHash)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	info := channelInfoFromRecord(updated, st.findChannelOwnerLeaf(updated.ChannelID))
	if members, mErr := st.srv.cfg.Store.ListActiveMembers(st.ctx, updated.ChannelID); mErr == nil {
		roots := make([][]byte, 0, len(members))
		for _, m := range members {
			roots = append(roots, m.RootPub)
		}
		st.pushEventToRoots(roots, protocol.EventChannelUpdated, info)
	}
	st.sendOK(req.ReqID, info)
}

func (st *sessionState) handleChannelInvite(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelInviteParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ActorLeaf) {
		return
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, params.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if ch.Kind == protocol.ChannelKindDM || ch.Kind == protocol.ChannelKindPersonal {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "cannot invite to this channel kind")
		return
	}
	actorMem, err := st.srv.cfg.Store.GetMember(st.ctx, params.ChannelID, params.ActorLeaf)
	if err != nil || actorMem.State != store.MemberStateActive || (actorMem.Role != protocol.MemberRoleOwner && actorMem.Role != protocol.MemberRoleAdmin) {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "only owner or admin can invite members")
		return
	}
	targetLeaf, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.TargetLeaf)
	if errors.Is(err, store.ErrNotFound) || targetLeaf.Status != store.StatusActive {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "target callsign not registered on this relay")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if banned, bErr := st.srv.cfg.Store.IsRootBanned(st.ctx, params.ChannelID, targetLeaf.RootPub); bErr != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, bErr.Error())
		return
	} else if banned {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "target is banned from channel")
		return
	}
	joinedSeq, err := st.srv.cfg.Store.JoinChannel(st.ctx, store.MemberRecord{
		ChannelID: params.ChannelID,
		LeafPub:   targetLeaf.LeafPub,
		RootPub:   targetLeaf.RootPub,
		Role:      protocol.MemberRoleMember,
		State:     store.MemberStateActive,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrChannelBanned):
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "target is banned from channel")
		case errors.Is(err, store.ErrConflict):
			st.sendErr(req.ReqID, protocol.ErrCodeConflict, "already a member")
		default:
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		}
		return
	}
	info := channelInfoFromRecord(ch, st.findChannelOwnerLeaf(ch.ChannelID))
	st.pushEventToRoots([][]byte{targetLeaf.RootPub}, protocol.EventChannelInvited, protocol.ChannelInvitedEvent{
		Channel:    info,
		TargetLeaf: targetLeaf.LeafPub,
	})
	st.sendOK(req.ReqID, map[string]any{
		"joined_seq": joinedSeq,
		"channel":    info,
	})
}

func (st *sessionState) handleChannelDelete(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelDeleteParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ActorLeaf) {
		return
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, params.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if ch.Kind == protocol.ChannelKindDM {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "cannot delete dm channel")
		return
	}
	actorMem, err := st.srv.cfg.Store.GetMember(st.ctx, params.ChannelID, params.ActorLeaf)
	if err != nil || actorMem.State != store.MemberStateActive || actorMem.Role != protocol.MemberRoleOwner {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "only channel owner can delete channel")
		return
	}
	members, _ := st.srv.cfg.Store.ListActiveMembers(st.ctx, params.ChannelID)
	roots := make([][]byte, 0, len(members))
	for _, m := range members {
		roots = append(roots, m.RootPub)
	}
	if err := st.srv.cfg.Store.DeleteChannel(st.ctx, params.ChannelID); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.pushEventToRoots(roots, protocol.EventChannelDeleted, protocol.ChannelDeletedEvent{
		ChannelID: params.ChannelID,
	})
	st.sendOK(req.ReqID, map[string]bool{"deleted": true})
}

func (st *sessionState) handleChannelLeave(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelLeaveParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.LeafPub) {
		return
	}
	if err := st.srv.cfg.Store.LeaveChannel(st.ctx, params.ChannelID, params.LeafPub); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "not a member")
		case errors.Is(err, store.ErrCannotLeaveAsOwner), errors.Is(err, store.ErrForbidden):
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
		default:
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		}
		return
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleMessageSend(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.MessageSendParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if err := protocol.VerifySigned(params.Object); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid message signature")
		return
	}
	if !isAllowedMessageKind(params.Object.Kind) {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "disallowed message kind")
		return
	}
	payloadChID, ok := extractPayloadChannelID(params.Object)
	if !ok || payloadChID != params.ChannelID {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "message channel mismatch")
		return
	}
	senderLeaf := params.Object.Signer
	if !st.requireOwnedActiveLeaf(req.ReqID, senderLeaf) {
		return
	}
	if len(params.TargetLeaf) > 0 {
		tMem, tErr := st.srv.cfg.Store.GetMember(st.ctx, params.ChannelID, params.TargetLeaf)
		if tErr != nil || tMem.State != store.MemberStateActive {
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "target leaf is not an active member")
			return
		}
	}
	mem, err := st.srv.cfg.Store.GetMember(st.ctx, params.ChannelID, senderLeaf)
	if errors.Is(err, store.ErrNotFound) || mem.State != store.MemberStateActive {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "not an active channel member")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, params.ChannelID)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if ch.Kind == protocol.ChannelKindPersonal && mem.Role != protocol.MemberRoleOwner && !isPersonalFeedComment(params.Object) {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "only owner can post to personal feed")
		return
	}
	if ch.Kind == protocol.ChannelKindDM {
		dm, err := st.srv.cfg.Store.GetDMSession(st.ctx, params.ChannelID)
		if err != nil || dm.State == protocol.DMStateDestroyed || dm.State == protocol.DMStateRejected || dm.State == protocol.DMStateExpired {
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "dm session not active")
			return
		}
		if dm.SilentRejected && !bytes.Equal(st.rootPub, dm.InitiatorRoot) {
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "dm session not active")
			return
		}
	}
	if params.Object.Kind == protocol.SignKindEncryptedDM {
		if ch.Kind != protocol.ChannelKindDM {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "encrypted_dm only allowed in dm channel")
			return
		}
		if pol, err := st.srv.currentPolicy(st.ctx); err == nil && !pol.AllowDME2EE {
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "dm e2ee disabled by server policy")
			return
		}
	}
	if err := st.srv.cfg.Hooks.RunBeforePublish(st.ctx, hooks.PublishContext{
		ChannelID:  params.ChannelID,
		RootPub:    st.rootPub,
		LeafPub:    senderLeaf,
		TargetLeaf: params.TargetLeaf,
		Object:     params.Object,
	}); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
		return
	}

	nowMs := st.srv.cfg.Clock().UnixMilli()
	pol, _ := st.srv.currentPolicy(st.ctx)
	expiresAtMs := nowMs + st.srv.effectiveBufferRetention(pol).Milliseconds()
	msgID := extractMessageID(params.Object)
	deltaRec, err := st.srv.cfg.Store.AppendDelta(st.ctx, params.ChannelID, params.TargetLeaf, msgID, senderLeaf, nowMs, expiresAtMs, func(seq uint64) ([]byte, error) {
		return st.srv.sealDelta(params.ChannelID, seq, params.Object)
	})
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			st.sendErr(req.ReqID, protocol.ErrCodeConflict, "duplicate message id")
			return
		}
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}

	deltaFrame := protocol.DeltaFrame{
		ChannelID:    deltaRec.ChannelID,
		ChannelSeq:   deltaRec.ChannelSeq,
		ServerTimeMs: deltaRec.ServerTimeMs,
		TargetLeaf:   deltaRec.TargetLeaf,
		Object:       params.Object,
	}
	st.srv.cfg.Hooks.RunAfterDelta(st.ctx, deltaFrame)

	if ch.Kind == protocol.ChannelKindDM {
		if dm, err := st.srv.cfg.Store.GetDMSession(st.ctx, params.ChannelID); err == nil && dm.State == protocol.DMStatePending {
			st.sendOK(req.ReqID, map[string]any{
				"channel_seq":    deltaRec.ChannelSeq,
				"server_time_ms": deltaRec.ServerTimeMs,
			})
			return
		}
	}

	rawDelta, err := protocol.MarshalCBOR(protocol.WireFrame{
		Kind:  protocol.FrameKindDelta,
		Delta: &deltaFrame,
	})
	if err == nil {
		var roots [][]byte
		if len(params.TargetLeaf) > 0 {
			if target, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.TargetLeaf); err == nil {
				roots = append(roots, target.RootPub)
			}
			roots = append(roots, st.rootPub)
		} else {
			members, err := st.srv.cfg.Store.ListActiveMembers(st.ctx, params.ChannelID)
			if err == nil {
				roots = make([][]byte, 0, len(members))
				for _, m := range members {
					roots = append(roots, m.RootPub)
				}
			}
		}
		excludeID := st.connID()
		st.srv.hub.FanoutRoots(roots, excludeID, rawDelta)
	}

	st.sendOK(req.ReqID, map[string]any{
		"channel_seq":    deltaRec.ChannelSeq,
		"server_time_ms": deltaRec.ServerTimeMs,
	})
}

func (st *sessionState) handleChannelSync(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params struct {
		ChannelID [16]byte `cbor:"ch"`
		LeafPub   []byte   `cbor:"leaf"`
		SinceSeq  uint64   `cbor:"since"`
		Limit     int      `cbor:"limit,omitempty"`
	}
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.LeafPub) {
		return
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, params.ChannelID)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "channel not found")
		return
	}
	if ch.Kind == protocol.ChannelKindDM {
		if dm, err := st.srv.cfg.Store.GetDMSession(st.ctx, params.ChannelID); err == nil && dm.State != protocol.DMStateActive && dm.State != protocol.DMStateDestroyed {
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "dm session not active")
			return
		}
	}
	limit := params.Limit
	if limit <= 0 {
		limit = DefaultSyncLimit
	}
	if limit > MaxSyncLimit {
		limit = MaxSyncLimit
	}
	atSeq, hasMore, members, deltas, err := st.srv.cfg.Store.ReadSyncSnapshot(st.ctx, params.ChannelID, params.LeafPub, params.SinceSeq, limit)
	if errors.Is(err, store.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "not an active channel member")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}

	summaries := make([]protocol.MemberSummary, 0, len(members))
	for _, m := range members {
		sum := protocol.MemberSummary{
			LeafPub: m.LeafPub,
			Role:    m.Role,
		}
		if leaf, err := st.srv.cfg.Store.GetLeaf(st.ctx, m.LeafPub); err == nil {
			var cosigned protocol.CosignedObject
			if protocol.UnmarshalCBOR(leaf.CosignedBytes, &cosigned) == nil {
				sum.Identity = &cosigned
			}
		}
		if prof, err := st.srv.cfg.Store.GetProfile(st.ctx, m.LeafPub); err == nil {
			var signedProf protocol.SignedObject
			if protocol.UnmarshalCBOR(prof.SignedProfileBytes, &signedProf) == nil {
				sum.Profile = &signedProf
			}
		}
		summaries = append(summaries, sum)
	}

	outDeltas := make([]protocol.DeltaFrame, 0, len(deltas))
	for _, d := range deltas {
		obj, err := st.srv.openDelta(d.ChannelID, d.ChannelSeq, d.SealedBytes)
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		outDeltas = append(outDeltas, protocol.DeltaFrame{
			ChannelID:    d.ChannelID,
			ChannelSeq:   d.ChannelSeq,
			ServerTimeMs: d.ServerTimeMs,
			TargetLeaf:   d.TargetLeaf,
			Object:       obj,
		})
	}
	st.sendOK(req.ReqID, protocol.SyncSnapshotResult{
		ChannelID: params.ChannelID,
		AtSeq:     atSeq,
		HasMore:   hasMore,
		Members:   summaries,
		Deltas:    outDeltas,
	})
}

func isPersonalFeedComment(obj *protocol.SignedObject) bool {
	if obj == nil || obj.Kind != protocol.SignKindChannelMessage {
		return false
	}
	var payload protocol.ChannelMessagePayload
	if err := protocol.UnmarshalCBOR(obj.Payload, &payload); err != nil {
		return false
	}
	return len(payload.ReplyTo) > 0
}

var _ = ed25519.PublicKeySize
