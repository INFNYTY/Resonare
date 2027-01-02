package leaf

import (
	"context"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/google/uuid"
)

type bridgeRecvResult struct {
	inserted int
	err      error
}

type providerOfferState struct {
	offerID     [16]byte
	channelID   [16]byte
	ephPriv     *ecdh.PrivateKey
	expiresAtMs int64
}

type receiverOfferState struct {
	offerID      [16]byte
	channelID    [16]byte
	providerLeaf []byte
	sharedKey    []byte
	inserted     int
	lastErr      error
	done         chan bridgeRecvResult
}

type bridgeManager struct {
	mu        sync.Mutex
	providers map[[16]byte]*providerOfferState
	receivers map[[16]byte]*receiverOfferState
}

func newBridgeManager() *bridgeManager {
	return &bridgeManager{
		providers: make(map[[16]byte]*providerOfferState),
		receivers: make(map[[16]byte]*receiverOfferState),
	}
}

func deriveBridgeKey(priv *ecdh.PrivateKey, peerPubBytes []byte) ([]byte, error) {
	peerPub, err := crypto.ParseAgreementPublicKey(peerPubBytes)
	if err != nil {
		return nil, err
	}
	shared, err := priv.ECDH(peerPub)
	if err != nil {
		return nil, err
	}
	defer crypto.Zeroize(shared)
	return hkdf.Key(sha256.New, shared, []byte(SyncBridgeSalt), SyncBridgeKeyInfo, crypto.AEADKeySize)
}

func (s *Service) IssueSyncOffer(ctx context.Context, serverID string, channelID [16]byte, providerLeaf, targetLeaf []byte, ttl time.Duration) (*protocol.SignedObject, [16]byte, error) {
	if ttl <= 0 {
		ttl = DefaultSyncOfferTTL
	}
	_, leafPriv, err := s.loadLeafPriv(ctx, providerLeaf)
	if err != nil {
		return nil, [16]byte{}, err
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return nil, [16]byte{}, err
	}
	ephPriv, err := crypto.GenerateAgreementKeypair()
	if err != nil {
		return nil, [16]byte{}, err
	}
	msgs, err := s.store.listMessages(ctx, serverID, channelID)
	if err != nil {
		return nil, [16]byte{}, err
	}
	var fromSeq, toSeq uint64
	if len(msgs) > 0 {
		fromSeq = msgs[0].ChannelSeq
		toSeq = msgs[len(msgs)-1].ChannelSeq
	}
	offerUUID, err := uuid.NewV7()
	if err != nil {
		offerUUID = uuid.New()
	}
	offerID := [16]byte(offerUUID)
	expMs := s.clock().UnixMilli() + ttl.Milliseconds()

	if err := conn.Call(ctx, protocol.MethodSyncBridgeRegister, protocol.SyncBridgeRegisterParams{
		OfferID:      offerID,
		ChannelID:    channelID,
		ProviderLeaf: providerLeaf,
		TargetLeaf:   targetLeaf,
		ExpiresAtMs:  expMs,
	}, nil); err != nil {
		return nil, [16]byte{}, err
	}

	nowMs := s.clock().UnixMilli()
	s.bridges.mu.Lock()
	for id, st := range s.bridges.providers {
		if st.expiresAtMs > 0 && nowMs >= st.expiresAtMs {
			delete(s.bridges.providers, id)
		}
	}
	s.bridges.providers[offerID] = &providerOfferState{
		offerID:     offerID,
		channelID:   channelID,
		ephPriv:     ephPriv,
		expiresAtMs: expMs,
	}
	s.bridges.mu.Unlock()

	offerObj, err := protocol.SealSigned(protocol.SignKindSyncOffer, leafPriv, protocol.SyncOfferPayload{
		OfferID:        offerID,
		ChannelID:      channelID,
		ProviderLeaf:   providerLeaf,
		ProviderEphPub: ephPriv.PublicKey().Bytes(),
		FromSeq:        fromSeq,
		ToSeq:          toSeq,
		ExpiresAtMs:    expMs,
	})
	if err != nil {
		return nil, [16]byte{}, err
	}
	rawOffer, err := protocol.MarshalCBOR(offerObj)
	if err != nil {
		return nil, [16]byte{}, err
	}
	_, _ = s.SendCardMessage(ctx, serverID, channelID, providerLeaf, targetLeaf, protocol.CardTypeSyncOffer, map[string]any{
		"offer": hex.EncodeToString(rawOffer),
		"from":  fromSeq,
		"to":    toSeq,
	}, "history sync offer")
	return offerObj, offerID, nil
}

func (s *Service) handleBridgeOpened(serverID string, ev protocol.SyncBridgeOpenedEvent) {
	s.bridges.mu.Lock()
	state, ok := s.bridges.providers[ev.OfferID]
	if ok {
		delete(s.bridges.providers, ev.OfferID)
	}
	s.bridges.mu.Unlock()
	if !ok {
		return
	}
	if state.expiresAtMs > 0 && s.clock().UnixMilli() >= state.expiresAtMs {
		return
	}

	ctx := s.ctx
	key, err := deriveBridgeKey(state.ephPriv, ev.ReceiverEphPub)
	if err != nil {
		return
	}
	defer crypto.Zeroize(key)

	conn, err := s.getConn(serverID)
	if err != nil {
		return
	}
	msgs, err := s.store.listMessages(ctx, serverID, state.channelID)
	if err != nil {
		return
	}

	deltas := make([]protocol.DeltaFrame, 0, len(msgs))
	for _, m := range msgs {
		var obj protocol.SignedObject
		if err := protocol.UnmarshalCBOR(m.RawSigned, &obj); err != nil {
			continue
		}
		deltas = append(deltas, protocol.DeltaFrame{
			ChannelID:    m.ChannelID,
			ChannelSeq:   m.ChannelSeq,
			ServerTimeMs: m.ServerTimeMs,
			TargetLeaf:   m.TargetLeaf,
			Object:       &obj,
		})
	}
	chunk := make([]protocol.DeltaFrame, 0, len(deltas))
	seq := uint64(1)
	flush := func() bool {
		if len(chunk) == 0 {
			return true
		}
		batchBytes, mErr := protocol.MarshalCBOR(chunk)
		if mErr != nil {
			return false
		}
		ct, sErr := crypto.SealXChaCha(key, batchBytes, ev.OfferID[:])
		if sErr != nil {
			return false
		}
		if callErr := conn.Call(ctx, protocol.MethodSyncBridgeRelay, protocol.SyncBridgeRelayParams{
			OfferID:    ev.OfferID,
			Ciphertext: ct,
			Seq:        seq,
		}, nil); callErr != nil {
			return false
		}
		seq++
		chunk = chunk[:0]
		return true
	}
	approxSize := 0
	for _, d := range deltas {
		raw, mErr := protocol.MarshalCBOR(d)
		if mErr != nil {
			continue
		}
		if len(chunk) > 0 && approxSize+len(raw) > SyncBridgeChunkBytes {
			if !flush() {
				break
			}
			approxSize = 0
		}
		chunk = append(chunk, d)
		approxSize += len(raw)
	}
	flush()
	_ = conn.Call(ctx, protocol.MethodSyncBridgeClose, protocol.SyncBridgeCloseParams{
		OfferID: ev.OfferID,
	}, nil)
}

func (s *Service) AcceptSyncOffer(ctx context.Context, serverID string, receiverLeaf []byte, offerObj *protocol.SignedObject) (int, error) {
	offer, err := protocol.DecodeSigned[protocol.SyncOfferPayload](offerObj, protocol.SignKindSyncOffer)
	if err != nil {
		return 0, err
	}
	if offer.ExpiresAtMs > 0 && s.clock().UnixMilli() >= offer.ExpiresAtMs {
		return 0, ErrSyncOfferExpired
	}
	conn, err := s.getConn(serverID)
	if err != nil {
		return 0, err
	}
	ephPriv, err := crypto.GenerateAgreementKeypair()
	if err != nil {
		return 0, err
	}
	sharedKey, err := deriveBridgeKey(ephPriv, offer.ProviderEphPub)
	if err != nil {
		return 0, err
	}
	done := make(chan bridgeRecvResult, 1)
	s.bridges.mu.Lock()
	s.bridges.receivers[offer.OfferID] = &receiverOfferState{
		offerID:      offer.OfferID,
		channelID:    offer.ChannelID,
		providerLeaf: offer.ProviderLeaf,
		sharedKey:    sharedKey,
		done:         done,
	}
	s.bridges.mu.Unlock()

	if err := conn.Call(ctx, protocol.MethodSyncBridgeOpen, protocol.SyncBridgeOpenParams{
		OfferID:        offer.OfferID,
		ReceiverLeaf:   receiverLeaf,
		ReceiverEphPub: ephPriv.PublicKey().Bytes(),
	}, nil); err != nil {
		s.bridges.mu.Lock()
		_, removed := s.bridges.receivers[offer.OfferID]
		if removed {
			delete(s.bridges.receivers, offer.OfferID)
		}
		s.bridges.mu.Unlock()
		if removed {
			crypto.Zeroize(sharedKey)
		}
		return 0, err
	}

	select {
	case res := <-done:
		return res.inserted, res.err
	case <-ctx.Done():
		s.bridges.mu.Lock()
		_, removed := s.bridges.receivers[offer.OfferID]
		if removed {
			delete(s.bridges.receivers, offer.OfferID)
		}
		s.bridges.mu.Unlock()
		if removed {
			crypto.Zeroize(sharedKey)
		}
		return 0, ctx.Err()
	}
}

func (s *Service) handleBridgeData(serverID string, ev protocol.SyncBridgeDataEvent) {
	s.bridges.mu.Lock()
	state, ok := s.bridges.receivers[ev.OfferID]
	var keyCopy []byte
	if ok {
		keyCopy = append([]byte(nil), state.sharedKey...)
	}
	s.bridges.mu.Unlock()
	if !ok {
		return
	}
	defer crypto.Zeroize(keyCopy)

	plain, err := crypto.OpenXChaCha(keyCopy, ev.Ciphertext, ev.OfferID[:])
	if err != nil {
		s.bridges.mu.Lock()
		if cur, still := s.bridges.receivers[ev.OfferID]; still && cur.lastErr == nil {
			cur.lastErr = err
		}
		s.bridges.mu.Unlock()
		return
	}
	var deltas []protocol.DeltaFrame
	if err := protocol.UnmarshalCBOR(plain, &deltas); err != nil {
		s.bridges.mu.Lock()
		if cur, still := s.bridges.receivers[ev.OfferID]; still && cur.lastErr == nil {
			cur.lastErr = err
		}
		s.bridges.mu.Unlock()
		return
	}
	inserted := 0
	for _, d := range deltas {
		if d.ChannelID != state.channelID {
			continue
		}
		_, ok, err := s.persistDelta(context.Background(), serverID, d)
		if err == nil && ok {
			inserted++
		}
	}
	s.bridges.mu.Lock()
	if cur, still := s.bridges.receivers[ev.OfferID]; still {
		cur.inserted += inserted
	}
	s.bridges.mu.Unlock()
}

func (s *Service) handleBridgeClosed(offerID [16]byte) {
	s.bridges.mu.Lock()
	state, ok := s.bridges.receivers[offerID]
	if ok {
		delete(s.bridges.receivers, offerID)
	}
	s.bridges.mu.Unlock()
	if !ok {
		return
	}
	crypto.Zeroize(state.sharedKey)
	state.done <- bridgeRecvResult{inserted: state.inserted, err: state.lastErr}
}
