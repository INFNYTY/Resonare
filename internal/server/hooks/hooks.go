package hooks

import (
	"context"

	"github.com/INFNYTY/resonare/pkg/protocol"
)

type PublishContext struct {
	ChannelID  [16]byte
	RootPub    []byte
	LeafPub    []byte
	TargetLeaf []byte
	Object     *protocol.SignedObject
}

type BeforePublishHook func(ctx context.Context, event PublishContext) error
type AfterDeltaHook func(ctx context.Context, frame protocol.DeltaFrame)

type Hooks struct {
	BeforePublish BeforePublishHook
	AfterDelta    AfterDeltaHook
}

func (h Hooks) RunBeforePublish(ctx context.Context, event PublishContext) error {
	if h.BeforePublish == nil {
		return nil
	}
	return h.BeforePublish(ctx, event)
}

func (h Hooks) RunAfterDelta(ctx context.Context, frame protocol.DeltaFrame) {
	if h.AfterDelta == nil {
		return
	}
	h.AfterDelta(ctx, frame)
}
