package server

import (
	"context"
	"time"

	"github.com/INFNYTY/resonare/internal/server/store"
)

type Sweeper struct {
	store    store.Store
	clock    func() time.Time
	interval time.Duration
}

func NewSweeper(s store.Store, clock func() time.Time, interval time.Duration) *Sweeper {
	return &Sweeper{store: s, clock: clock, interval: interval}
}

func (sw *Sweeper) SweepOnce(ctx context.Context) (int64, int64, error) {
	nowMs := sw.clock().UnixMilli()
	deltas, err := sw.store.DeleteExpiredDeltas(ctx, nowMs)
	if err != nil {
		return 0, 0, err
	}
	invites, err := sw.store.DeleteExpiredInvites(ctx, nowMs)
	if err != nil {
		return deltas, 0, err
	}
	return deltas, invites, nil
}

func (sw *Sweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(sw.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _, _ = sw.SweepOnce(ctx)
		}
	}
}
