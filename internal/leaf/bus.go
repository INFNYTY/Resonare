package leaf

import (
	"sync"
	"sync/atomic"
)

type Event struct {
	Type   string `json:"type"`
	TimeMs int64  `json:"timeMs"`
	Data   any    `json:"data,omitempty"`
}

type EventBus struct {
	mu      sync.RWMutex
	nextID  atomic.Uint64
	subs    map[uint64]chan Event
	bufSize int
}

func NewEventBus(bufSize int) *EventBus {
	if bufSize <= 0 {
		bufSize = DefaultEventBuffer
	}
	return &EventBus{
		subs:    make(map[uint64]chan Event),
		bufSize: bufSize,
	}
}

func (b *EventBus) Subscribe() (uint64, <-chan Event) {
	id := b.nextID.Add(1)
	ch := make(chan Event, b.bufSize)
	b.mu.Lock()
	b.subs[id] = ch
	b.mu.Unlock()
	return id, ch
}

func (b *EventBus) Unsubscribe(id uint64) {
	b.mu.Lock()
	if ch, ok := b.subs[id]; ok {
		delete(b.subs, id)
		close(ch)
	}
	b.mu.Unlock()
}

func (b *EventBus) Publish(ev Event) {
	b.mu.RLock()
	for _, ch := range b.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	b.mu.RUnlock()
}
