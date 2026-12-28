package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/internal/server/store/storetest"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func TestSQLiteContract(t *testing.T) {
	storetest.RunContract(t, func(t *testing.T) store.Store {
		t.Helper()
		dsn := filepath.Join(t.TempDir(), "server.db")
		s, err := Open(context.Background(), dsn)
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		return s
	})
}

func TestSQLiteReopenPersistsChannelSeq(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "persist.db")
	s1, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open 1: %v", err)
	}
	chID := [16]byte{7}
	root := make([]byte, 32)
	leaf := make([]byte, 32)
	root[0], leaf[0] = 1, 2
	tok := [32]byte{9}
	_ = s1.CreateInvite(ctx, store.InviteRecord{InviteID: [16]byte{1}, TokenHash: tok, MaxUses: 1, ExpiresAtMs: 99999, CreatedAtMs: 1})
	_ = s1.RedeemInviteAndBindRoot(ctx, tok, root, false, 2)
	_ = s1.RegisterLeaf(ctx, store.LeafRecord{LeafPub: leaf, RootPub: root, AgreementPub: leaf, CosignedBytes: []byte("id"), CreatedAtMs: 3})
	_ = s1.CreateChannel(ctx, store.ChannelRecord{ChannelID: chID, HostServer: "h", Slug: "general", Kind: protocol.ChannelKindPublic, Title: "General", CreatedAtMs: 4}, store.MemberRecord{ChannelID: chID, LeafPub: leaf, RootPub: root, Role: protocol.MemberRoleOwner})
	if _, err := s1.AppendDelta(ctx, chID, nil, [16]byte{1}, leaf, 10, 99999, func(seq uint64) ([]byte, error) { return []byte("a"), nil }); err != nil {
		t.Fatalf("append 1: %v", err)
	}
	_ = s1.Close()

	s2, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open 2: %v", err)
	}
	defer func() { _ = s2.Close() }()
	d2, err := s2.AppendDelta(ctx, chID, nil, [16]byte{2}, leaf, 20, 99999, func(seq uint64) ([]byte, error) { return []byte("b"), nil })
	if err != nil || d2.ChannelSeq != 2 {
		t.Fatalf("expected seq 2 after reopen, got %+v (%v)", d2, err)
	}
}
