package server

import (
	"context"
	"time"

	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

type Sweeper struct {
	store     store.Store
	media     media.BlobStore
	hub       *Hub
	bridge    *SyncBridgeHub
	chRate    *channelRateLimiter
	clock     func() time.Time
	interval  time.Duration
}

func NewSweeper(s store.Store, m media.BlobStore, h *Hub, b *SyncBridgeHub, clock func() time.Time, interval time.Duration) *Sweeper {
	return &Sweeper{
		store:    s,
		media:    m,
		hub:      h,
		bridge:   b,
		clock:    clock,
		interval: interval,
	}
}

func (sw *Sweeper) SweepOnce(ctx context.Context) (int64, int64, error) {
	nowMs := sw.clock().UnixMilli()
	deltas, err := sw.store.DeleteExpiredDeltas(ctx, nowMs)
	if err != nil {
		return 0, 0, err
	}
	_, err = sw.store.DeleteExpiredInvites(ctx, nowMs)
	if err != nil {
		return deltas, 0, err
	}
	_, _ = sw.store.DeleteExpiredMediaFingerprints(ctx, nowMs)
	expiredMedia, err := sw.store.DeleteExpiredMediaObjects(ctx, nowMs)
	var deletedMedia int64
	if err == nil {
		seen := make(map[string]struct{}, len(expiredMedia))
		for _, obj := range expiredMedia {
			if _, ok := seen[obj.StorageKey]; ok {
				continue
			}
			seen[obj.StorageKey] = struct{}{}
			activeRefs, refErr := sw.store.CountActiveMediaByStorageKey(ctx, obj.StorageKey, nowMs)
			if refErr != nil || activeRefs > 0 {
				continue
			}
			deletedMedia++
			if sw.media != nil {
				_ = sw.media.Delete(ctx, obj.StorageKey)
			}
		}
	}
	expiredDMs, err := sw.store.SweepExpiredDMSessions(ctx, nowMs)
	if err == nil && sw.hub != nil {
		for _, dm := range expiredDMs {
			raw, encErr := encodeEventFrame(protocol.EventDMState, protocol.DMStateEvent{
				ChannelID: dm.ChannelID,
				State:     protocol.DMStateExpired,
			})
			if encErr != nil {
				continue
			}
			roots := [][]byte{dm.InitiatorRoot}
			if !dm.SilentRejected {
				roots = append(roots, dm.TargetRoot)
			}
			sw.hub.FanoutRoots(roots, 0, raw)
		}
	}
	if sw.bridge != nil {
		sw.bridge.PurgeExpired(nowMs)
	}
	if sw.chRate != nil {
		sw.chRate.Prune(nowMs)
	}
	return deltas, deletedMedia, nil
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
