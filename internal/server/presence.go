package server

import (
	"encoding/hex"
	"sync"

	"github.com/INFNYTY/resonare/pkg/protocol"
)

type presenceEntry struct {
	mode       string
	hiddenFrom map[string]struct{}
}

type PresenceHub struct {
	mu      sync.RWMutex
	byRoot  map[string]presenceEntry
}

func NewPresenceHub() *PresenceHub {
	return &PresenceHub{
		byRoot: make(map[string]presenceEntry),
	}
}

func (p *PresenceHub) Set(rootPub []byte, mode string, hiddenFrom [][]byte) {
	if mode != protocol.PresenceOnline && mode != protocol.PresenceHidden && mode != protocol.PresenceOffline {
		mode = protocol.PresenceOnline
	}
	hidden := make(map[string]struct{}, len(hiddenFrom))
	for _, h := range hiddenFrom {
		hidden[hex.EncodeToString(h)] = struct{}{}
	}
	p.mu.Lock()
	p.byRoot[hex.EncodeToString(rootPub)] = presenceEntry{
		mode:       mode,
		hiddenFrom: hidden,
	}
	p.mu.Unlock()
}

func (p *PresenceHub) Remove(rootPub []byte) {
	p.mu.Lock()
	delete(p.byRoot, hex.EncodeToString(rootPub))
	p.mu.Unlock()
}

func (p *PresenceHub) VisibleState(targetRoot []byte, targetOnline bool, viewerLeaf []byte, channelKind string) string {
	if !targetOnline {
		return protocol.PresenceOffline
	}
	p.mu.RLock()
	entry, ok := p.byRoot[hex.EncodeToString(targetRoot)]
	p.mu.RUnlock()
	if !ok {
		return protocol.PresenceOnline
	}
	if entry.mode == protocol.PresenceOffline {
		return protocol.PresenceOffline
	}
	if entry.mode == protocol.PresenceHidden {
		if channelKind != protocol.ChannelKindDM {
			return protocol.PresenceOffline
		}
		if _, hidden := entry.hiddenFrom[hex.EncodeToString(viewerLeaf)]; hidden {
			return protocol.PresenceOffline
		}
	}
	return protocol.PresenceOnline
}
