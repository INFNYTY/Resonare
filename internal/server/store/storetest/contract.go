package storetest

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func RunContract(t *testing.T, open func(t *testing.T) store.Store) {
	t.Helper()
	ctx := context.Background()

	t.Run("PolicyRoundTrip", func(t *testing.T) {
		s := open(t)
		defer func() { _ = s.Close() }()

		if _, err := s.GetPolicy(ctx); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
		want := store.PolicyRecord{
			Version:               1,
			AllowDME2EE:           true,
			RequireBotDeclaration: false,
			AllowPublicCreate:     true,
			BufferRetentionSec:    604800,
			SignedPolicyBytes:     []byte("pol-1"),
			UpdatedAtMs:           1000,
		}
		if err := s.PutPolicy(ctx, want); err != nil {
			t.Fatalf("put policy: %v", err)
		}
		got, err := s.GetPolicy(ctx)
		if err != nil {
			t.Fatalf("get policy: %v", err)
		}
		if got.Version != want.Version || !got.AllowDME2EE || !bytes.Equal(got.SignedPolicyBytes, want.SignedPolicyBytes) {
			t.Fatalf("policy mismatch: got %+v", got)
		}
	})

	t.Run("InviteRedeemAndRootLifecycle", func(t *testing.T) {
		s := open(t)
		defer func() { _ = s.Close() }()

		rootA, _, _ := crypto.GenerateSigningKeypair()
		rootB, _, _ := crypto.GenerateSigningKeypair()
		rootC, _, _ := crypto.GenerateSigningKeypair()

		invID := [16]byte{1}
		tokHash := crypto.HashToken([]byte("token-max-2"))
		if err := s.CreateInvite(ctx, store.InviteRecord{
			InviteID:    invID,
			TokenHash:   tokHash,
			MaxUses:     2,
			ExpiresAtMs: 5000,
			CreatedAtMs: 1000,
		}); err != nil {
			t.Fatalf("create invite: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, tokHash, rootA, false, 1500); err != nil {
			t.Fatalf("redeem A: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, tokHash, rootA, false, 1600); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("expected ErrConflict for duplicate root, got %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, tokHash, rootB, true, 1700); err != nil {
			t.Fatalf("redeem B: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, tokHash, rootC, false, 1800); !errors.Is(err, store.ErrInviteExhausted) {
			t.Fatalf("expected ErrInviteExhausted, got %v", err)
		}

		expHash := crypto.HashToken([]byte("token-expired"))
		if err := s.CreateInvite(ctx, store.InviteRecord{
			InviteID:    [16]byte{2},
			TokenHash:   expHash,
			MaxUses:     1,
			ExpiresAtMs: 2000,
			CreatedAtMs: 1000,
		}); err != nil {
			t.Fatalf("create expiring invite: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, expHash, rootC, false, 2001); !errors.Is(err, store.ErrInviteExpired) {
			t.Fatalf("expected ErrInviteExpired, got %v", err)
		}
		if deleted, err := s.DeleteExpiredInvites(ctx, 2500); err != nil || deleted != 1 {
			t.Fatalf("expected 1 expired invite deleted, got %d (%v)", deleted, err)
		}

		revID := [16]byte{3}
		revHash := crypto.HashToken([]byte("token-revoked"))
		if err := s.CreateInvite(ctx, store.InviteRecord{
			InviteID:    revID,
			TokenHash:   revHash,
			MaxUses:     1,
			ExpiresAtMs: 9000,
			CreatedAtMs: 1000,
		}); err != nil {
			t.Fatalf("create revocable invite: %v", err)
		}
		if err := s.RevokeInvite(ctx, revID); err != nil {
			t.Fatalf("revoke invite: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, revHash, rootC, false, 1500); !errors.Is(err, store.ErrInviteRevoked) {
			t.Fatalf("expected ErrInviteRevoked, got %v", err)
		}

		if err := s.RevokeRoot(ctx, rootB); err != nil {
			t.Fatalf("revoke rootB: %v", err)
		}
		gotB, err := s.GetRoot(ctx, rootB)
		if err != nil || gotB.Status != store.StatusRevoked || !gotB.BotDeclared {
			t.Fatalf("unexpected rootB state: %+v (%v)", gotB, err)
		}
	})

	t.Run("ChannelsProfilesSyncAndExpiry", func(t *testing.T) {
		s := open(t)
		defer func() { _ = s.Close() }()

		rootA, _, _ := crypto.GenerateSigningKeypair()
		rootB, _, _ := crypto.GenerateSigningKeypair()
		leafA, _, _ := crypto.GenerateSigningKeypair()
		leafB, _, _ := crypto.GenerateSigningKeypair()
		agrA, _ := crypto.GenerateAgreementKeypair()
		agrB, _ := crypto.GenerateAgreementKeypair()

		tokHash := crypto.HashToken([]byte("ch-tok"))
		if err := s.CreateInvite(ctx, store.InviteRecord{InviteID: [16]byte{10}, TokenHash: tokHash, MaxUses: 5, ExpiresAtMs: 99999, CreatedAtMs: 1}); err != nil {
			t.Fatalf("invite: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, tokHash, rootA, false, 2); err != nil {
			t.Fatalf("bind A: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, tokHash, rootB, false, 3); err != nil {
			t.Fatalf("bind B: %v", err)
		}
		if err := s.RegisterLeaf(ctx, store.LeafRecord{LeafPub: leafA, RootPub: rootA, AgreementPub: agrA.PublicKey().Bytes(), CosignedBytes: []byte("idA"), CreatedAtMs: 4}); err != nil {
			t.Fatalf("reg leafA: %v", err)
		}
		if err := s.RegisterLeaf(ctx, store.LeafRecord{LeafPub: leafB, RootPub: rootB, AgreementPub: agrB.PublicKey().Bytes(), CosignedBytes: []byte("idB"), CreatedAtMs: 5}); err != nil {
			t.Fatalf("reg leafB: %v", err)
		}

		if err := s.UpsertProfile(ctx, store.ProfileRecord{LeafPub: leafA, Revision: 2, SignedProfileBytes: []byte("p2"), UpdatedAtMs: 6}); err != nil {
			t.Fatalf("upsert profile rev2: %v", err)
		}
		if err := s.UpsertProfile(ctx, store.ProfileRecord{LeafPub: leafA, Revision: 1, SignedProfileBytes: []byte("p1"), UpdatedAtMs: 7}); !errors.Is(err, store.ErrConflict) {
			t.Fatalf("expected ErrConflict for stale profile revision, got %v", err)
		}

		chID := [16]byte{42}
		if err := s.CreateChannel(ctx, store.ChannelRecord{
			ChannelID:   chID,
			HostServer:  "home.local",
			Slug:        "ai.agents",
			Kind:        protocol.ChannelKindPublic,
			Title:       "AI Agents",
			CreatedAtMs: 10,
		}, store.MemberRecord{
			ChannelID: chID,
			LeafPub:   leafA,
			RootPub:   rootA,
			Role:      protocol.MemberRoleOwner,
			JoinedSeq: 0,
		}); err != nil {
			t.Fatalf("create channel: %v", err)
		}

		d1, err := s.AppendDelta(ctx, chID, nil, 100, 1000, func(seq uint64) ([]byte, error) {
			if seq != 1 {
				t.Fatalf("expected seq 1, got %d", seq)
			}
			return []byte("m1"), nil
		})
		if err != nil || d1.ChannelSeq != 1 {
			t.Fatalf("append d1: %+v (%v)", d1, err)
		}

		joinedSeq, err := s.JoinChannel(ctx, store.MemberRecord{ChannelID: chID, LeafPub: leafB, RootPub: rootB})
		if err != nil || joinedSeq != 1 {
			t.Fatalf("join B: seq=%d err=%v", joinedSeq, err)
		}

		_, err = s.AppendDelta(ctx, chID, leafA, 200, 5000, func(seq uint64) ([]byte, error) {
			return []byte("directed-to-A"), nil
		})
		if err != nil {
			t.Fatalf("append d2: %v", err)
		}
		_, err = s.AppendDelta(ctx, chID, nil, 300, 5000, func(seq uint64) ([]byte, error) {
			return []byte("m3-public"), nil
		})
		if err != nil {
			t.Fatalf("append d3: %v", err)
		}

		atSeq, members, deltasB, err := s.ReadSyncSnapshot(ctx, chID, leafB, 0)
		if err != nil {
			t.Fatalf("sync B: %v", err)
		}
		if atSeq != 3 || len(members) != 2 || len(deltasB) != 1 || string(deltasB[0].SealedBytes) != "m3-public" {
			t.Fatalf("unexpected sync B: atSeq=%d members=%d deltas=%+v", atSeq, len(members), deltasB)
		}

		_, _, deltasA, err := s.ReadSyncSnapshot(ctx, chID, leafA, 0)
		if err != nil || len(deltasA) != 3 {
			t.Fatalf("expected 3 deltas for A, got %d (%v)", len(deltasA), err)
		}

		if n, err := s.DeleteExpiredDeltas(ctx, 1500); err != nil || n != 1 {
			t.Fatalf("expected 1 expired delta deleted, got %d (%v)", n, err)
		}
		_, _, deltasAAfter, err := s.ReadSyncSnapshot(ctx, chID, leafA, 0)
		if err != nil || len(deltasAAfter) != 2 || deltasAAfter[0].ChannelSeq != 2 {
			t.Fatalf("expected seq gap [2,3] after purge, got %+v (%v)", deltasAAfter, err)
		}

		if err := s.LeaveChannel(ctx, chID, leafB); err != nil {
			t.Fatalf("leave B: %v", err)
		}
		if _, _, _, err := s.ReadSyncSnapshot(ctx, chID, leafB, 0); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("expected ErrNotFound after leaving, got %v", err)
		}
	})
}
