package server

import (
	"bytes"
	"encoding/hex"
	"errors"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func (st *sessionState) handleDMRequest(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.DMRequestParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.InitiatorLeaf) {
		return
	}
	if bytes.Equal(params.InitiatorLeaf, params.TargetLeaf) {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "cannot start dm with self")
		return
	}
	if params.InitialObject != nil {
		if err := protocol.VerifySigned(params.InitialObject); err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid initial message signature")
			return
		}
		if !bytes.Equal(params.InitialObject.Signer, params.InitiatorLeaf) || !isAllowedMessageKind(params.InitialObject.Kind) {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid initial message signer or kind")
			return
		}
		if params.InitialObject.Kind == protocol.SignKindEncryptedDM {
			if pol, err := st.srv.currentPolicy(st.ctx); err != nil {
				st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
				return
			} else if !pol.AllowDME2EE {
				st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "dm e2ee disabled by server policy")
				return
			}
		}
	}
	initLeafRec, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.InitiatorLeaf)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	targetLeaf, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.TargetLeaf)
	if errors.Is(err, store.ErrNotFound) || targetLeaf.Status != store.StatusActive {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "target leaf not found")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}

	blocked, err := st.srv.cfg.Store.IsRootBlocked(st.ctx, targetLeaf.RootPub, st.rootPub)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}

	nowMs := st.srv.cfg.Clock().UnixMilli()
	expiresAtMs := nowMs + st.srv.cfg.PendingDMTTL.Milliseconds()
	chID := newUUIDv7()
	chRec := store.ChannelRecord{
		ChannelID:   chID,
		HostServer:  st.srv.cfg.HostServer,
		Slug:        "dm." + hex.EncodeToString(chID[:]),
		Kind:        protocol.ChannelKindDM,
		Title:       "dm",
		CreatedAtMs: nowMs,
	}
	dmRec := store.DMSessionRecord{
		ChannelID:      chID,
		InitiatorLeaf:  params.InitiatorLeaf,
		InitiatorRoot:  st.rootPub,
		TargetLeaf:     params.TargetLeaf,
		TargetRoot:     targetLeaf.RootPub,
		State:          protocol.DMStatePending,
		SilentRejected: blocked,
		ExpiresAtMs:    expiresAtMs,
		CreatedAtMs:    nowMs,
	}
	if err := st.srv.cfg.Store.CreateDMSession(st.ctx, chRec, dmRec); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}

	if !blocked && params.InitialObject != nil {
		msgID := extractMessageID(params.InitialObject)
		pol, _ := st.srv.currentPolicy(st.ctx)
		retExp := nowMs + st.srv.effectiveBufferRetention(pol).Milliseconds()
		_, _ = st.srv.cfg.Store.AppendDelta(st.ctx, chID, nil, msgID, params.InitiatorLeaf, nowMs, retExp, func(seq uint64) ([]byte, error) {
			return st.srv.sealDelta(chID, seq, params.InitialObject)
		})
	}

	if !blocked {
		var initProf *protocol.SignedObject
		if prof, pErr := st.srv.cfg.Store.GetProfile(st.ctx, params.InitiatorLeaf); pErr == nil {
			var sp protocol.SignedObject
			if protocol.UnmarshalCBOR(prof.SignedProfileBytes, &sp) == nil {
				initProf = &sp
			}
		}
		if raw, err := encodeEventFrame(protocol.EventDMRequest, protocol.DMRequestEvent{
			ChannelID:         chID,
			InitiatorLeaf:     params.InitiatorLeaf,
			InitiatorAgreePub: initLeafRec.AgreementPub,
			InitiatorProfile:  initProf,
			TargetLeaf:        params.TargetLeaf,
			ExpiresAtMs:       expiresAtMs,
		}); err == nil {
			st.srv.hub.FanoutRoots([][]byte{targetLeaf.RootPub}, 0, raw)
		}
	}

	st.sendOK(req.ReqID, protocol.DMRequestResult{
		ChannelID:   chID,
		State:       protocol.DMStatePending,
		ExpiresAtMs: expiresAtMs,
	})
}

func (st *sessionState) handleDMAccept(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.DMAcceptParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	dm, err := st.srv.cfg.Store.AcceptDMSession(st.ctx, params.ChannelID, st.rootPub, st.srv.cfg.Clock().UnixMilli())
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
		return
	}
	if raw, err := encodeEventFrame(protocol.EventDMState, protocol.DMStateEvent{
		ChannelID: dm.ChannelID,
		State:     protocol.DMStateActive,
	}); err == nil {
		st.srv.hub.FanoutRoots([][]byte{dm.InitiatorRoot, dm.TargetRoot}, 0, raw)
	}
	st.sendOK(req.ReqID, protocol.DMStateEvent{ChannelID: dm.ChannelID, State: protocol.DMStateActive})
}

func (st *sessionState) handleDMReject(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.DMRejectParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	dm, err := st.srv.cfg.Store.RejectDMSession(st.ctx, params.ChannelID, st.rootPub, params.Silent)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
		return
	}
	if !params.Silent {
		if raw, err := encodeEventFrame(protocol.EventDMState, protocol.DMStateEvent{
			ChannelID: dm.ChannelID,
			State:     protocol.DMStateRejected,
		}); err == nil {
			st.srv.hub.FanoutRoots([][]byte{dm.InitiatorRoot}, 0, raw)
		}
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleDMDestroy(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.DMDestroyParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	dm, err := st.srv.cfg.Store.DestroyDMSession(st.ctx, params.ChannelID, st.rootPub)
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
		return
	}
	if raw, err := encodeEventFrame(protocol.EventDMState, protocol.DMStateEvent{
		ChannelID: dm.ChannelID,
		State:     protocol.DMStateDestroyed,
	}); err == nil {
		roots := [][]byte{st.rootPub}
		if !dm.SilentRejected {
			peer := dm.TargetRoot
			if bytes.Equal(st.rootPub, dm.TargetRoot) {
				peer = dm.InitiatorRoot
			}
			roots = append(roots, peer)
		}
		st.srv.hub.FanoutRoots(roots, 0, raw)
	}
	st.sendOK(req.ReqID, protocol.DMStateEvent{ChannelID: dm.ChannelID, State: protocol.DMStateDestroyed})
}
