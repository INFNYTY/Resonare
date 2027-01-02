package server

import (
	"encoding/hex"
	"sync"
	"sync/atomic"
)

type clientConn struct {
	id      uint64
	rootKey string
	rootPub []byte
	sendCh  chan []byte
	closeFn func()
}

func (c *clientConn) enqueue(raw []byte) {
	select {
	case c.sendCh <- raw:
	default:
		if c.closeFn != nil {
			c.closeFn()
		}
	}
}

type Hub struct {
	mu     sync.RWMutex
	nextID atomic.Uint64
	byRoot map[string]map[uint64]*clientConn
	byID   map[uint64]*clientConn
}

func NewHub() *Hub {
	return &Hub{
		byRoot: make(map[string]map[uint64]*clientConn),
		byID:   make(map[uint64]*clientConn),
	}
}

func (h *Hub) Register(rootPub []byte, queueSize int, closeFn func()) *clientConn {
	id := h.nextID.Add(1)
	key := hex.EncodeToString(rootPub)
	conn := &clientConn{
		id:      id,
		rootKey: key,
		rootPub: append([]byte(nil), rootPub...),
		sendCh:  make(chan []byte, queueSize),
		closeFn: closeFn,
	}
	h.mu.Lock()
	group := h.byRoot[key]
	if group == nil {
		group = make(map[uint64]*clientConn)
		h.byRoot[key] = group
	}
	group[id] = conn
	h.byID[id] = conn
	h.mu.Unlock()
	return conn
}

func (h *Hub) Unregister(conn *clientConn) (bool, []byte) {
	if conn == nil {
		return false, nil
	}
	h.mu.Lock()
	group := h.byRoot[conn.rootKey]
	if group != nil {
		delete(group, conn.id)
		if len(group) == 0 {
			delete(h.byRoot, conn.rootKey)
		}
	}
	delete(h.byID, conn.id)
	stillOnline := len(h.byRoot[conn.rootKey]) > 0
	h.mu.Unlock()
	return stillOnline, conn.rootPub
}

func (h *Hub) IsRootOnline(rootPub []byte) bool {
	h.mu.RLock()
	online := len(h.byRoot[hex.EncodeToString(rootPub)]) > 0
	h.mu.RUnlock()
	return online
}

func (h *Hub) OnlineStats() (int, int) {
	h.mu.RLock()
	roots := len(h.byRoot)
	conns := len(h.byID)
	h.mu.RUnlock()
	return roots, conns
}

func (h *Hub) DisconnectRoot(rootPub []byte) int {
	key := hex.EncodeToString(rootPub)
	var closers []func()
	h.mu.Lock()
	group := h.byRoot[key]
	for id, conn := range group {
		if conn.closeFn != nil {
			closers = append(closers, conn.closeFn)
		}
		delete(h.byID, id)
	}
	delete(h.byRoot, key)
	h.mu.Unlock()
	for _, fn := range closers {
		fn()
	}
	return len(closers)
}

func (h *Hub) CloseAll() int {
	var closers []func()
	h.mu.Lock()
	for id, conn := range h.byID {
		if conn.closeFn != nil {
			closers = append(closers, conn.closeFn)
		}
		delete(h.byID, id)
	}
	h.byRoot = make(map[string]map[uint64]*clientConn)
	h.mu.Unlock()
	for _, fn := range closers {
		fn()
	}
	return len(closers)
}

func (h *Hub) SendToConn(connID uint64, raw []byte) bool {
	h.mu.RLock()
	conn := h.byID[connID]
	h.mu.RUnlock()
	if conn == nil {
		return false
	}
	conn.enqueue(raw)
	return true
}

func (h *Hub) FanoutRoots(roots [][]byte, excludeConnID uint64, raw []byte) {
	seen := make(map[string]struct{}, len(roots))
	var targets []*clientConn

	h.mu.RLock()
	for _, root := range roots {
		key := hex.EncodeToString(root)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		for id, conn := range h.byRoot[key] {
			if excludeConnID != 0 && id == excludeConnID {
				continue
			}
			targets = append(targets, conn)
		}
	}
	h.mu.RUnlock()

	for _, conn := range targets {
		conn.enqueue(raw)
	}
}
