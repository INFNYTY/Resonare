package server

import (
	"errors"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func (st *sessionState) handleChannelSetRole(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelSetRoleParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ActorLeaf) {
		return
	}
	if err := st.srv.cfg.Store.SetMemberRole(st.ctx, params.ChannelID, params.ActorLeaf, params.TargetLeaf, params.Role); err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
		case errors.Is(err, store.ErrNotFound):
			st.sendErr(req.ReqID, protocol.ErrCodeNotFound, err.Error())
		default:
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		}
		return
	}
	st.sendOK(req.ReqID, map[string]any{"role": params.Role})
}

func (st *sessionState) handleChannelBan(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.ChannelBanParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ActorLeaf) {
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	res, err := st.srv.cfg.Store.BanLeafWithShadowFreeze(st.ctx, params.ChannelID, params.ActorLeaf, params.TargetLeaf, nowMs)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
		case errors.Is(err, store.ErrNotFound):
			st.sendErr(req.ReqID, protocol.ErrCodeNotFound, err.Error())
		default:
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		}
		return
	}

	if members, err := st.srv.cfg.Store.ListActiveMembers(st.ctx, params.ChannelID); err == nil {
		roots := make([][]byte, 0, len(members))
		for _, m := range members {
			roots = append(roots, m.RootPub)
		}
		if raw, err := encodeEventFrame(protocol.EventChannelMemberRemoved, protocol.MemberRemovedEvent{
			ChannelID:  params.ChannelID,
			TargetLeaf: params.TargetLeaf,
			Reason:     "removed",
		}); err == nil {
			st.srv.hub.FanoutRoots(roots, 0, raw)
		}
	}

	if len(res.ShadowFrozenRoot) > 0 {
		if raw, err := encodeEventFrame(protocol.EventChannelBanned, protocol.ChannelBannedEvent{
			ChannelID:  params.ChannelID,
			BannedAtMs: nowMs,
		}); err == nil {
			st.srv.hub.FanoutRoots([][]byte{res.ShadowFrozenRoot}, 0, raw)
		}
	}
	if len(res.HighPrivAlertRoot) > 0 {
		if raw, err := encodeEventFrame(protocol.EventAdminAlert, protocol.AdminAlertEvent{
			ChannelID:  params.ChannelID,
			ActorLeaf:  params.ActorLeaf,
			TargetLeaf: params.TargetLeaf,
			Action:     "ban_ignored_high_privilege",
		}); err == nil {
			st.srv.hub.FanoutRoots([][]byte{res.HighPrivAlertRoot}, 0, raw)
		}
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleBlockAdd(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.BlockParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	target, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.TargetLeaf)
	if err != nil {
		st.sendOK(req.ReqID, map[string]bool{"ok": true})
		return
	}
	if err := st.srv.cfg.Store.AddRootBlock(st.ctx, st.rootPub, target.RootPub, st.srv.cfg.Clock().UnixMilli()); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleBlockRemove(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.BlockParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	target, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.TargetLeaf)
	if err == nil {
		_ = st.srv.cfg.Store.RemoveRootBlock(st.ctx, st.rootPub, target.RootPub)
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handlePresenceSet(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.PresenceSetParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	st.srv.presence.Set(st.rootPub, params.Mode, params.HiddenFrom)
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handlePresenceQuery(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.PresenceQueryParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	offline := protocol.PresenceQueryResult{
		TargetLeaf: params.TargetLeaf,
		State:      protocol.PresenceOffline,
	}
	shared, err := st.srv.cfg.Store.SharesContextChannel(st.ctx, st.rootPub, params.TargetLeaf, params.ContextChannelID)
	if err != nil || !shared {
		st.sendOK(req.ReqID, offline)
		return
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, params.ContextChannelID)
	if err != nil {
		st.sendOK(req.ReqID, offline)
		return
	}
	targetLeaf, err := st.srv.cfg.Store.GetLeaf(st.ctx, params.TargetLeaf)
	if err != nil {
		st.sendOK(req.ReqID, offline)
		return
	}
	viewerLeaves, err := st.srv.cfg.Store.ListActiveMembersByRoot(st.ctx, params.ContextChannelID, st.rootPub)
	if err != nil || len(viewerLeaves) == 0 {
		st.sendOK(req.ReqID, offline)
		return
	}
	if blocked, bErr := st.srv.cfg.Store.IsRootBlocked(st.ctx, targetLeaf.RootPub, st.rootPub); bErr == nil && blocked {
		st.sendOK(req.ReqID, offline)
		return
	}
	online := st.srv.hub.IsRootOnline(targetLeaf.RootPub)
	state := st.srv.presence.VisibleState(targetLeaf.RootPub, online, viewerLeaves[0].LeafPub, ch.Kind)
	st.sendOK(req.ReqID, protocol.PresenceQueryResult{
		TargetLeaf: params.TargetLeaf,
		State:      state,
	})
}
