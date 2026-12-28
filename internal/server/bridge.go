package server

import (
	"bytes"
	"sync"
)

type bridgeSession struct {
	offerID      [16]byte
	channelID    [16]byte
	providerLeaf []byte
	providerRoot []byte
	providerConn uint64
	targetLeaf   []byte
	receiverRoot []byte
	receiverConn uint64
	opened       bool
	expiresAtMs  int64
}

type SyncBridgeHub struct {
	mu       sync.Mutex
	sessions map[[16]byte]*bridgeSession
}

func NewSyncBridgeHub() *SyncBridgeHub {
	return &SyncBridgeHub{
		sessions: make(map[[16]byte]*bridgeSession),
	}
}

func (b *SyncBridgeHub) Register(offerID, channelID [16]byte, providerLeaf, providerRoot []byte, providerConn uint64, targetLeaf []byte, expiresAtMs int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, exists := b.sessions[offerID]; exists {
		return false
	}
	count := 0
	for _, s := range b.sessions {
		if bytes.Equal(s.providerRoot, providerRoot) {
			count++
		}
	}
	if count >= MaxSyncOffersPerRoot {
		return false
	}
	b.sessions[offerID] = &bridgeSession{
		offerID:      offerID,
		channelID:    channelID,
		providerLeaf: append([]byte(nil), providerLeaf...),
		providerRoot: append([]byte(nil), providerRoot...),
		providerConn: providerConn,
		targetLeaf:   append([]byte(nil), targetLeaf...),
		expiresAtMs:  expiresAtMs,
	}
	return true
}

func (b *SyncBridgeHub) Open(offerID [16]byte, receiverLeaf, receiverRoot []byte, receiverConn uint64, nowMs int64) (uint64, [16]byte, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.sessions[offerID]
	if !ok || s.opened || (s.expiresAtMs > 0 && nowMs >= s.expiresAtMs) {
		return 0, [16]byte{}, false
	}
	if len(s.targetLeaf) > 0 && !bytes.Equal(s.targetLeaf, receiverLeaf) {
		return 0, [16]byte{}, false
	}
	s.opened = true
	s.receiverRoot = append([]byte(nil), receiverRoot...)
	s.receiverConn = receiverConn
	return s.providerConn, s.channelID, true
}

func (b *SyncBridgeHub) PeerConn(offerID [16]byte, senderConn uint64, nowMs int64) (uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.sessions[offerID]
	if !ok || !s.opened || (s.expiresAtMs > 0 && nowMs >= s.expiresAtMs) {
		return 0, false
	}
	if senderConn == s.providerConn {
		return s.receiverConn, true
	}
	if senderConn == s.receiverConn {
		return s.providerConn, true
	}
	return 0, false
}

func (b *SyncBridgeHub) Close(offerID [16]byte, senderConn uint64) (uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.sessions[offerID]
	if !ok {
		return 0, false
	}
	if senderConn != s.providerConn && senderConn != s.receiverConn {
		return 0, false
	}
	delete(b.sessions, offerID)
	if senderConn == s.providerConn {
		return s.receiverConn, s.opened
	}
	return s.providerConn, true
}

type BridgeDisconnectNotice struct {
	OfferID  [16]byte
	PeerConn uint64
}

func (b *SyncBridgeHub) DisconnectConn(connID uint64) []BridgeDisconnectNotice {
	b.mu.Lock()
	defer b.mu.Unlock()
	var notify []BridgeDisconnectNotice
	for id, s := range b.sessions {
		if s.providerConn == connID {
			if s.opened && s.receiverConn != 0 {
				notify = append(notify, BridgeDisconnectNotice{OfferID: id, PeerConn: s.receiverConn})
			}
			delete(b.sessions, id)
		} else if s.receiverConn == connID {
			if s.providerConn != 0 {
				notify = append(notify, BridgeDisconnectNotice{OfferID: id, PeerConn: s.providerConn})
			}
			delete(b.sessions, id)
		}
	}
	return notify
}

func (b *SyncBridgeHub) PurgeExpired(nowMs int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, s := range b.sessions {
		if s.expiresAtMs > 0 && nowMs >= s.expiresAtMs {
			delete(b.sessions, id)
		}
	}
}
