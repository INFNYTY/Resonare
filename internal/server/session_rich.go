package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func (st *sessionState) requireActiveMediaChannel(reqID uint64, chID [16]byte, leaf []byte) bool {
	if !st.requireOwnedActiveLeaf(reqID, leaf) {
		return false
	}
	mem, err := st.srv.cfg.Store.GetMember(st.ctx, chID, leaf)
	if err != nil || mem.State != store.MemberStateActive {
		st.sendErr(reqID, protocol.ErrCodeForbidden, "not an active member")
		return false
	}
	ch, err := st.srv.cfg.Store.GetChannelByID(st.ctx, chID)
	if err != nil {
		st.sendErr(reqID, protocol.ErrCodeNotFound, "channel not found")
		return false
	}
	if ch.Kind == protocol.ChannelKindDM {
		dm, err := st.srv.cfg.Store.GetDMSession(st.ctx, chID)
		if err != nil || dm.State != protocol.DMStateActive || dm.SilentRejected {
			st.sendErr(reqID, protocol.ErrCodeForbidden, "dm session not active")
			return false
		}
	}
	return true
}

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
	if !st.requireActiveMediaChannel(req.ReqID, params.ChannelID, senderLeaf) {
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	pol, _ := st.srv.currentPolicy(st.ctx)
	expMs := nowMs + st.srv.effectiveBufferRetention(pol).Milliseconds()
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
			st.srv.hub.FanoutRoots(roots, st.connID(), rawDelta)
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
	pol, _ := st.srv.cfg.Store.GetPolicy(st.ctx)
	maxBytes := st.srv.effectiveMaxMediaBytes(pol)
	if int64(len(params.Data)) > maxBytes {
		st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "media exceeds relay size limit")
		return
	}
	if !st.requireActiveMediaChannel(req.ReqID, params.ChannelID, params.Uploader) {
		return
	}

	objID := newUUIDv7()
	storageKey := hex.EncodeToString(objID[:])
	if err := st.srv.cfg.MediaStore.Put(st.ctx, storageKey, params.Data, params.ContentType); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	expMs := nowMs + st.srv.effectiveMediaRetention(pol).Milliseconds()
	if err := st.srv.cfg.Store.PutMediaObject(st.ctx, store.MediaObjectRecord{
		ObjectID:     objID,
		ChannelID:    params.ChannelID,
		StorageKey:   storageKey,
		ContentType:  params.ContentType,
		SizeBytes:    int64(len(params.Data)),
		UploadState:  MediaUploadCommitted,
		UploaderLeaf: params.Uploader,
		ExpiresAtMs:  expMs,
		CreatedAtMs:  nowMs,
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
	if !st.requireActiveMediaChannel(req.ReqID, params.ChannelID, params.ViewerLeaf) {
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
	if rec.SizeBytes > MaxInlineMediaBytes {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "media too large for inline download; use media.download_url")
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
	if len(data) > MaxInlineMediaBytes {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "media too large for inline download; use media.download_url")
		return
	}
	st.sendOK(req.ReqID, protocol.MediaDownloadResult{
		ObjectID:    rec.ObjectID,
		ContentType: rec.ContentType,
		Data:        data,
	})
}

func (st *sessionState) handleMediaUploadInit(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	if st.srv.cfg.MediaStore == nil {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "media storage not configured")
		return
	}
	var params protocol.MediaUploadInitParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	pol, _ := st.srv.cfg.Store.GetPolicy(st.ctx)
	maxBytes := st.srv.effectiveMaxMediaBytes(pol)
	if params.SizeBytes < 0 || params.SizeBytes > maxBytes {
		st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "media exceeds relay size limit")
		return
	}
	if !st.requireActiveMediaChannel(req.ReqID, params.ChannelID, params.Uploader) {
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	expMs := nowMs + st.srv.effectiveMediaRetention(pol).Milliseconds()

	if params.Dedupe && len(params.SHA256) == 32 {
		var sha [32]byte
		copy(sha[:], params.SHA256)
		objID := newUUIDv7()
		if _, ok, dedupErr := st.srv.cfg.Store.CreateDedupMediaObject(st.ctx, sha, nowMs, store.MediaObjectRecord{
			ObjectID:     objID,
			ChannelID:    params.ChannelID,
			UploaderLeaf: params.Uploader,
			ExpiresAtMs:  expMs,
			CreatedAtMs:  nowMs,
		}); dedupErr == nil && ok {
			st.sendOK(req.ReqID, protocol.MediaUploadInitResult{
				Mode:        protocol.MediaModeDeduped,
				ObjectID:    objID,
				ExpiresAtMs: expMs,
			})
			return
		}
	}

	objID := newUUIDv7()
	storageKey := hex.EncodeToString(objID[:])
	var uploadURL string
	var uploadHeaders map[string]string
	mode := protocol.MediaModeInline
	pendingExpMs := nowMs + MediaTicketTTL.Milliseconds()

	if cp, ok := st.srv.cfg.MediaStore.(media.ConstrainedPresigner); ok {
		u, hdrs, err := cp.PresignPutWithMeta(storageKey, media.DefaultPresignPutTTL, params.SizeBytes, params.ContentType)
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		uploadURL = u
		uploadHeaders = hdrs
		mode = protocol.MediaModePresigned
	} else if presigner, ok := st.srv.cfg.MediaStore.(media.Presigner); ok {
		u, hdrs, err := presigner.PresignPut(storageKey, media.DefaultPresignPutTTL)
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		uploadURL = u
		uploadHeaders = hdrs
		mode = protocol.MediaModePresigned
	} else if st.httpOrigin != "" {
		limit := maxBytes
		if params.SizeBytes > 0 && params.SizeBytes < limit {
			limit = params.SizeBytes
		}
		u, err := st.srv.buildMediaTicketURL(st.httpOrigin, mediaTicket{
			Op:          "put",
			StorageKey:  storageKey,
			ContentType: params.ContentType,
			MaxBytes:    limit,
			ExpiresAtMs: pendingExpMs,
		})
		if err == nil {
			uploadURL = u
			uploadHeaders = map[string]string{}
			mode = protocol.MediaModePresigned
		}
	}

	if err := st.srv.cfg.Store.PutMediaObject(st.ctx, store.MediaObjectRecord{
		ObjectID:     objID,
		ChannelID:    params.ChannelID,
		StorageKey:   storageKey,
		ContentType:  params.ContentType,
		SizeBytes:    params.SizeBytes,
		UploadState:  MediaUploadPending,
		UploaderLeaf: params.Uploader,
		ExpiresAtMs:  pendingExpMs,
		CreatedAtMs:  nowMs,
	}); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	st.sendOK(req.ReqID, protocol.MediaUploadInitResult{
		Mode:          mode,
		ObjectID:      objID,
		UploadURL:     uploadURL,
		UploadHeaders: uploadHeaders,
		ExpiresAtMs:   expMs,
	})
}

func (st *sessionState) handleMediaUploadCommit(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	var params protocol.MediaUploadCommitParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireActiveMediaChannel(req.ReqID, params.ChannelID, params.Uploader) {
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
	if len(rec.UploaderLeaf) > 0 && !bytes.Equal(rec.UploaderLeaf, params.Uploader) {
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "only uploader can commit media object")
		return
	}
	if rec.UploadState == MediaUploadCommitted {
		st.sendOK(req.ReqID, protocol.MediaUploadResult{
			ObjectID:    rec.ObjectID,
			SizeBytes:   rec.SizeBytes,
			ExpiresAtMs: rec.ExpiresAtMs,
		})
		return
	}
	pol, _ := st.srv.cfg.Store.GetPolicy(st.ctx)
	maxBytes := st.srv.effectiveMaxMediaBytes(pol)
	actualSize := rec.SizeBytes
	var verifiedSHA [32]byte
	hasSHA := false
	if st.srv.cfg.MediaStore != nil {
		if !params.Dedupe {
			if statter, ok := st.srv.cfg.MediaStore.(media.Statter); ok {
				sz, statErr := statter.Stat(st.ctx, rec.StorageKey)
				if errors.Is(statErr, media.ErrNotFound) {
					st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "uploaded media blob missing")
					return
				}
				if statErr != nil {
					st.sendErr(req.ReqID, protocol.ErrCodeInternal, statErr.Error())
					return
				}
				if sz > maxBytes {
					_ = st.srv.cfg.MediaStore.Delete(st.ctx, rec.StorageKey)
					_ = st.srv.cfg.Store.DeleteMediaObject(st.ctx, rec.ObjectID)
					st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "uploaded media exceeds relay limit")
					return
				}
				actualSize = sz
			} else {
				data, getErr := st.srv.cfg.MediaStore.Get(st.ctx, rec.StorageKey)
				if errors.Is(getErr, media.ErrTooLarge) {
					_ = st.srv.cfg.MediaStore.Delete(st.ctx, rec.StorageKey)
					_ = st.srv.cfg.Store.DeleteMediaObject(st.ctx, rec.ObjectID)
					st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "uploaded media exceeds limit")
					return
				}
				if getErr != nil {
					st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "uploaded media blob missing")
					return
				}
				if int64(len(data)) > maxBytes {
					_ = st.srv.cfg.MediaStore.Delete(st.ctx, rec.StorageKey)
					_ = st.srv.cfg.Store.DeleteMediaObject(st.ctx, rec.ObjectID)
					st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "uploaded media exceeds relay limit")
					return
				}
				actualSize = int64(len(data))
				verifiedSHA = sha256.Sum256(data)
				hasSHA = true
			}
		} else {
			data, getErr := st.srv.cfg.MediaStore.Get(st.ctx, rec.StorageKey)
			if errors.Is(getErr, media.ErrTooLarge) {
				_ = st.srv.cfg.MediaStore.Delete(st.ctx, rec.StorageKey)
				_ = st.srv.cfg.Store.DeleteMediaObject(st.ctx, rec.ObjectID)
				st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "uploaded media exceeds limit")
				return
			}
			if getErr != nil {
				st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "uploaded media blob missing")
				return
			}
			if int64(len(data)) > maxBytes {
				_ = st.srv.cfg.MediaStore.Delete(st.ctx, rec.StorageKey)
				_ = st.srv.cfg.Store.DeleteMediaObject(st.ctx, rec.ObjectID)
				st.sendErr(req.ReqID, protocol.ErrCodeQuotaExceeded, "uploaded media exceeds relay limit")
				return
			}
			actualSize = int64(len(data))
			verifiedSHA = sha256.Sum256(data)
			hasSHA = true
		}
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	expMs := nowMs + st.srv.effectiveMediaRetention(pol).Milliseconds()
	if err := st.srv.cfg.Store.CommitMediaObject(st.ctx, rec.ObjectID, actualSize, expMs); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
		return
	}
	if params.Dedupe && hasSHA {
		if len(params.SHA256) == 32 && !bytes.Equal(params.SHA256, verifiedSHA[:]) {
			st.sendErr(req.ReqID, protocol.ErrCodeMalformed, "media sha256 mismatch")
			return
		}
		_ = st.srv.cfg.Store.PutMediaFingerprint(st.ctx, store.MediaFingerprintRecord{
			SHA256:      verifiedSHA,
			StorageKey:  rec.StorageKey,
			ContentType: rec.ContentType,
			SizeBytes:   actualSize,
			ExpiresAtMs: expMs,
			CreatedAtMs: nowMs,
		})
	}
	st.sendOK(req.ReqID, protocol.MediaUploadResult{
		ObjectID:    rec.ObjectID,
		SizeBytes:   actualSize,
		ExpiresAtMs: expMs,
	})
}

func (st *sessionState) handleMediaDownloadURL(req *protocol.RPCRequest) {
	if !st.requireRegistered(req.ReqID) {
		return
	}
	if st.srv.cfg.MediaStore == nil {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "media storage not configured")
		return
	}
	var params protocol.MediaDownloadURLParams
	if err := protocol.UnmarshalCBOR(req.Params, &params); err != nil {
		st.sendErr(req.ReqID, protocol.ErrCodeMalformed, err.Error())
		return
	}
	if !st.requireActiveMediaChannel(req.ReqID, params.ChannelID, params.ViewerLeaf) {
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
	nowMs := st.srv.cfg.Clock().UnixMilli()
	var dlURL string
	var expMs int64
	if presigner, ok := st.srv.cfg.MediaStore.(media.Presigner); ok {
		u, err := presigner.PresignGet(rec.StorageKey, media.DefaultPresignGetTTL)
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		dlURL = u
		expMs = nowMs + media.DefaultPresignGetTTL.Milliseconds()
	} else if st.httpOrigin != "" {
		u, err := st.srv.buildMediaTicketURL(st.httpOrigin, mediaTicket{
			Op:          "get",
			StorageKey:  rec.StorageKey,
			ContentType: rec.ContentType,
			ExpiresAtMs: nowMs + MediaTicketTTL.Milliseconds(),
		})
		if err != nil {
			st.sendErr(req.ReqID, protocol.ErrCodeInternal, err.Error())
			return
		}
		dlURL = u
		expMs = nowMs + MediaTicketTTL.Milliseconds()
	} else {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "direct download url unavailable")
		return
	}
	st.sendOK(req.ReqID, protocol.MediaDownloadURLResult{
		ObjectID:    rec.ObjectID,
		URL:         dlURL,
		ContentType: rec.ContentType,
		SizeBytes:   rec.SizeBytes,
		ExpiresAtMs: expMs,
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
	if !st.requireActiveMediaChannel(req.ReqID, params.ChannelID, params.ProviderLeaf) {
		return
	}
	connID := st.connID()
	if connID == 0 {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, "connection not attached")
		return
	}
	nowMs := st.srv.cfg.Clock().UnixMilli()
	maxExp := nowMs + DefaultSyncOfferTTL.Milliseconds()
	expMs := params.ExpiresAtMs
	if expMs <= nowMs || expMs > maxExp {
		expMs = maxExp
	}
	if !st.srv.bridge.Register(params.OfferID, params.ChannelID, params.ProviderLeaf, st.rootPub, connID, params.TargetLeaf, expMs) {
		st.sendErr(req.ReqID, protocol.ErrCodeConflict, "offer already registered or quota reached")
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
	connID := st.connID()
	if !st.requireOwnedActiveLeaf(req.ReqID, params.ReceiverLeaf) || connID == 0 {
		return
	}
	providerConn, chID, ok := st.srv.bridge.Open(params.OfferID, params.ReceiverLeaf, st.rootPub, connID, st.srv.cfg.Clock().UnixMilli())
	if !ok {
		st.sendErr(req.ReqID, protocol.ErrCodeNotFound, "sync offer unavailable or already used")
		return
	}
	if mem, err := st.srv.cfg.Store.GetMember(st.ctx, chID, params.ReceiverLeaf); err != nil || mem.State != store.MemberStateActive {
		st.srv.bridge.Close(params.OfferID, connID)
		st.sendErr(req.ReqID, protocol.ErrCodeForbidden, "not an active channel member")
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
	connID := st.connID()
	if connID == 0 {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, "connection not attached")
		return
	}
	peerConn, ok := st.srv.bridge.PeerConn(params.OfferID, connID, st.srv.cfg.Clock().UnixMilli())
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
	connID := st.connID()
	if connID == 0 {
		st.sendErr(req.ReqID, protocol.ErrCodeInternal, "connection not attached")
		return
	}
	if peerConn, notify := st.srv.bridge.Close(params.OfferID, connID); notify {
		if raw, err := encodeEventFrame(protocol.EventSyncBridgeClosed, protocol.SyncBridgeClosedEvent{
			OfferID: params.OfferID,
		}); err == nil {
			st.srv.hub.SendToConn(peerConn, raw)
		}
	}
	st.sendOK(req.ReqID, map[string]bool{"ok": true})
}
