package server

import (
	"encoding/hex"
	"errors"

	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func (st *sessionState) handleMessageRetract(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.MessageRetractParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	notice, err := protocol.DecodeSigned[protocol.RetractNoticePayload](params.Notice, protocol.SignKindRetractNotice)
	if err != nil || notice.ChannelID != params.ChannelID || notice.TargetMessageID != params.TargetMessageID {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "invalid retract notice")
		return
	}
	senderLeaf := params.Notice.Signer
	if !st.requireOwnedActiveLeaf(req.ReqID, senderLeaf) {
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	expMs := nowMs + st.srv.cfg.BufferRetention.Milliseconds()
	deltaRec, err := st.srv.cfg.Store.RetractDelta(st.ctx, params.ChannelID, params.TargetMessageID, senderLeaf, nowMs, expMs, func(seq uint64) ([]byte, error) {
		return st.srv.sealDelta(params.ChannelID, seq, params.Notice)
	})
	if err != nil {
		if errors.Is(err, store.ErrForbidden) {
			st.sendErr(req.ReqID, protocol.ErrCodeForbidden, err.Error())
			return
		}
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}

	deltaFrame := protocol.DeltaFrame{
		ChannelID:    deltaRec.ChannelID,
		ChannelSeq:   deltaRec.ChannelSeq,
		ServerTimeMs: deltaRec.ServerTimeMs,
		Object:       params.Notice,
	}
	if rawDelta, err := protocol.MarshalCBOR(protocol.WireFrame{Kind: protocol.FrameKindDelta, Delta: &deltaFrame}); err == nil {
		if members, err := st.srv.cfg.Store.ListActiveMembers(st.ctx, params.ChannelID); err == nil {
			roots := make([][]byte, 0, len(members))
			for _, m := range members {
				roots = append(roots, m.RootPub)
			}
			excludeID := uint64(0)
			if st.conn != nil {
				excludeID = st.conn.id
			}
			st.srv.hub.FanoutRoots(roots, excludeID, rawDelta)
		}
	}
	st.sendOK(req.ReqID, map[string]any{"channel_seq": deltaRec.ChannelSeq})
}

func (st *sessionState) handleMediaUpload(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	if st.srv.cfg.MediaStore == nil {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "media storage not configured")
		return
	}
	var params protocol.MediaUploadParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if len(params.Data) > media.MaxMediaBytes {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "media too large")
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.Uploader) {
		return
	}
	mem, err := st.srv.cfg.Store.GetMember(st.ctx, params.ChannelID, params.Uploader)
	if err != nil || mem.State != store.MemberStateActive {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "not an active member")
		return
	}

	objID := newUUIDv7()
	storageKey := hex.EncodeToString(objID[:])
	if err := st.srv.cfg.MediaStore.Put(st.ctx, storageKey, params.Data, params.ContentType); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	expMs := nowMs + st.srv.cfg.MediaRetention.Milliseconds()
	if err := st.srv.cfg.Store.PutMediaObject(st.ctx, store.MediaObjectRecord{
		ObjectID:    objID,
		ChannelID:   params.ChannelID,
		StorageKey:  storageKey,
		ContentType: params.ContentType,
		SizeBytes:   int64(len(params.Data)),
		ExpiresAtMs: expMs,
		CreatedAtMs: nowMs,
	}); err != nil {
		_ = st.srv.cfg.MediaStore.Delete(st.ctx, storageKey)
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.sendOK(req.ReqID, protocol.MediaUploadResult{
		ObjectID:    objID,
		SizeBytes:   int64(len(params.Data)),
		ExpiresAtMs: expMs,
	})
}

func (st *sessionState) handleMediaDownload(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	if st.srv.cfg.MediaStore == nil {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "media storage not configured")
		return
	}
	var params protocol.MediaDownloadParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ViewerLeaf) {
		return
	}
	mem, err := st.srv.cfg.Store.GetMember(st.ctx, params.ChannelID, params.ViewerLeaf)
	if err != nil || mem.State != store.MemberStateActive {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "not an active member")
		return
	}
	rec, err := st.srv.cfg.Store.GetMediaObject(st.ctx, params.ObjectID)
	if errors.Is(err, store.ErrNotFound) || rec.ChannelID != params.ChannelID {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "media not found")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	data, err := st.srv.cfg.MediaStore.Get(st.ctx, rec.StorageKey)
	if errors.Is(err, media.ErrNotFound) {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "media purged")
		return
	}
	if err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.sendOK(req.ReqID, protocol.MediaDownloadResult{
		ObjectID:    rec.ObjectID,
		ContentType: rec.ContentType,
		Data:        data,
	})
}

func (st *sessionState) handleSyncBridgeRegister(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.SyncBridgeRegisterParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ProviderLeaf) {
		return
	}
	if st.conn == nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, "connection not attached")
		return
	}
	expMs := params.ExpiresAtMs
	if expMs <= 0 {
		expMs = st.srv.cfg.Clock().UnixMilli() + DefaultSyncOfferTTL.Milliseconds()
	}
	if !st.srv.bridge.Register(params.OfferID, params.ChannelID, params.ProviderLeaf, st.rootPub, st.conn.id, params.TargetLeaf, expMs) {
		st.sendErr(req.ReqID, protocol.ErrCodeConflict, "offer already registered")
		return
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleSyncBridgeOpen(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.SyncBridgeOpenParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ReceiverLeaf) || st.conn == nil {
		return
	}
	providerConn, chID, ok := st.srv.bridge.Open(params.OfferID, params.ReceiverLeaf, st.rootPub, st.conn.id, st.srv.cfg.Clock().UnixMilli())
	if !ok {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "sync offer unavailable or already used")
		return
	}
	if raw, err := encodeEventFrame(protocol.EventSyncBridgeOpened, protocol.SyncBridgeOpenedEvent{
		OfferID:        params.OfferID,
		ChannelID:      chID,
		ReceiverLeaf:   params.ReceiverLeaf,
		ReceiverEphPub: params.ReceiverEphPub,
	}); err == nil {
		st.srv.hub.SendToConn(providerConn, raw)
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleSyncBridgeRelay(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.SyncBridgeRelayParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if len(params.Ciphertext) > MaxSyncBridgeChunkBytes {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "relay chunk too large")
		return
	}
	if st.conn == nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, "connection not attached")
		return
	}
	peerConn, ok := st.srv.bridge.PeerConn(params.OfferID, st.conn.id)
	if !ok {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "bridge not active")
		return
	}
	if raw, err := encodeEventFrame(protocol.EventSyncBridgeData, protocol.SyncBridgeDataEvent{
		OfferID:    params.OfferID,
		Ciphertext: params.Ciphertext,
		Seq:        params.Seq,
	}); err == nil {
		st.srv.hub.SendToConn(peerConn, raw)
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}

func (st *sessionState) handleSyncBridgeClose(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.SyncBridgeCloseParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if st.conn == nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, "connection not attached")
		return
	}
	if peerConn, notify := st.srv.bridge.Close(params.OfferID, st.conn.id); notify {
		if raw, err := encodeEventFrame(protocol.EventSyncBridgeClosed, protocol.SyncBridgeClosedEvent{
			OfferID: params.OfferID,
		}); err == nil {
			st.srv.hub.SendToConn(peerConn, raw)
		}
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}
