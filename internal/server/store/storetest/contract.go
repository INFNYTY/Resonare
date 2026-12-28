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

		d1, err := s.AppendDelta(ctx, chID, nil, [16]byte{1}, leafA, 100, 1000, func(seq uint64) ([]byte, error) {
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

		_, err = s.AppendDelta(ctx, chID, leafA, [16]byte{2}, leafA, 200, 5000, func(seq uint64) ([]byte, error) {
			return []byte("directed-to-A"), nil
		})
		if err != nil {
			t.Fatalf("append d2: %v", err)
		}
		_, err = s.AppendDelta(ctx, chID, nil, [16]byte{3}, leafA, 300, 5000, func(seq uint64) ([]byte, error) {
			return []byte("m3-public"), nil
		})
		if err != nil {
			t.Fatalf("append d3: %v", err)
		}

		atSeq, _, members, deltasB, err := s.ReadSyncSnapshot(ctx, chID, leafB, 0, 200)
		if err != nil {
			t.Fatalf("sync B: %v", err)
		}
		if atSeq != 3 || len(members) != 2 || len(deltasB) != 1 || string(deltasB[0].SealedBytes) != "m3-public" {
			t.Fatalf("unexpected sync B: atSeq=%d members=%d deltas=%+v", atSeq, len(members), deltasB)
		}

		_, _, _, deltasA, err := s.ReadSyncSnapshot(ctx, chID, leafA, 0, 200)
		if err != nil || len(deltasA) != 3 {
			t.Fatalf("expected 3 deltas for A, got %d (%v)", len(deltasA), err)
		}

		if n, err := s.DeleteExpiredDeltas(ctx, 1500); err != nil || n != 1 {
			t.Fatalf("expected 1 expired delta deleted, got %d (%v)", n, err)
		}
		_, _, _, deltasAAfter, err := s.ReadSyncSnapshot(ctx, chID, leafA, 0, 200)
		if err != nil || len(deltasAAfter) != 2 || deltasAAfter[0].ChannelSeq != 2 {
			t.Fatalf("expected seq gap [2,3] after purge, got %+v (%v)", deltasAAfter, err)
		}

		if err := s.LeaveChannel(ctx, chID, leafB); err != nil {
			t.Fatalf("leave B: %v", err)
		}
		if _, _, _, _, err := s.ReadSyncSnapshot(ctx, chID, leafB, 0, 200); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("expected ErrNotFound after leaving, got %v", err)
		}
		if err := s.LeaveChannel(ctx, chID, leafA); !errors.Is(err, store.ErrCannotLeaveAsOwner) {
			t.Fatalf("expected ErrCannotLeaveAsOwner, got %v", err)
		}
	})

	t.Run("Phase2RolesShadowFreezeDMBlockRetractMedia", func(t *testing.T) {
		s := open(t)
		defer func() { _ = s.Close() }()

		ownerRoot, _, _ := crypto.GenerateSigningKeypair()
		adminRoot, _, _ := crypto.GenerateSigningKeypair()
		badRoot, _, _ := crypto.GenerateSigningKeypair()

		ownerLeaf, _, _ := crypto.GenerateSigningKeypair()
		ownerAlt, _, _ := crypto.GenerateSigningKeypair()
		adminLeaf, _, _ := crypto.GenerateSigningKeypair()
		badLeaf1, _, _ := crypto.GenerateSigningKeypair()
		badLeaf2, _, _ := crypto.GenerateSigningKeypair()

		tokHash := crypto.HashToken([]byte("p2-tok"))
		_ = s.CreateInvite(ctx, store.InviteRecord{InviteID: [16]byte{50}, TokenHash: tokHash, MaxUses: 10, ExpiresAtMs: 99999, CreatedAtMs: 1})
		for _, r := range [][]byte{ownerRoot, adminRoot, badRoot} {
			_ = s.RedeemInviteAndBindRoot(ctx, tokHash, r, false, 2)
		}
		for _, l := range []store.LeafRecord{
			{LeafPub: ownerLeaf, RootPub: ownerRoot, AgreementPub: ownerLeaf, CosignedBytes: []byte("o1"), CreatedAtMs: 3},
			{LeafPub: ownerAlt, RootPub: ownerRoot, AgreementPub: ownerAlt, CosignedBytes: []byte("o2"), CreatedAtMs: 3},
			{LeafPub: adminLeaf, RootPub: adminRoot, AgreementPub: adminLeaf, CosignedBytes: []byte("a1"), CreatedAtMs: 3},
			{LeafPub: badLeaf1, RootPub: badRoot, AgreementPub: badLeaf1, CosignedBytes: []byte("b1"), CreatedAtMs: 3},
			{LeafPub: badLeaf2, RootPub: badRoot, AgreementPub: badLeaf2, CosignedBytes: []byte("b2"), CreatedAtMs: 3},
		} {
			if err := s.RegisterLeaf(ctx, l); err != nil {
				t.Fatalf("reg leaf: %v", err)
			}
		}

		chID := [16]byte{88}
		_ = s.CreateChannel(ctx, store.ChannelRecord{ChannelID: chID, HostServer: "h", Slug: "gov", Kind: protocol.ChannelKindPublic, Title: "Gov", CreatedAtMs: 4},
			store.MemberRecord{ChannelID: chID, LeafPub: ownerLeaf, RootPub: ownerRoot, Role: protocol.MemberRoleOwner})
		_, _ = s.JoinChannel(ctx, store.MemberRecord{ChannelID: chID, LeafPub: ownerAlt, RootPub: ownerRoot})
		_, _ = s.JoinChannel(ctx, store.MemberRecord{ChannelID: chID, LeafPub: adminLeaf, RootPub: adminRoot})
		_, _ = s.JoinChannel(ctx, store.MemberRecord{ChannelID: chID, LeafPub: badLeaf1, RootPub: badRoot})
		_, _ = s.JoinChannel(ctx, store.MemberRecord{ChannelID: chID, LeafPub: badLeaf2, RootPub: badRoot})

		if err := s.SetMemberRole(ctx, chID, ownerLeaf, adminLeaf, protocol.MemberRoleAdmin); err != nil {
			t.Fatalf("promote admin: %v", err)
		}
		immRes, err := s.BanLeafWithShadowFreeze(ctx, chID, adminLeaf, ownerAlt, 10)
		if err != nil || !immRes.TargetRemoved || len(immRes.HighPrivAlertRoot) == 0 || len(immRes.ShadowFrozenRoot) != 0 {
			t.Fatalf("expected high-priv immunity, got %+v (%v)", immRes, err)
		}
		if banned, _ := s.IsRootBanned(ctx, chID, ownerRoot); banned {
			t.Fatal("owner root must not be banned by admin")
		}

		banRes, err := s.BanLeafWithShadowFreeze(ctx, chID, adminLeaf, badLeaf1, 11)
		if err != nil || !banRes.TargetRemoved || len(banRes.ShadowFrozenRoot) == 0 {
			t.Fatalf("expected shadow freeze, got %+v (%v)", banRes, err)
		}
		mem2, err := s.GetMember(ctx, chID, badLeaf2)
		if err != nil || mem2.State != store.MemberStateShadowFrozen {
			t.Fatalf("expected sibling leaf shadow_frozen, got %+v (%v)", mem2, err)
		}

		if err := s.AddRootBlock(ctx, ownerRoot, badRoot, 12); err != nil {
			t.Fatalf("add root block: %v", err)
		}
		if blocked, _ := s.IsRootBlocked(ctx, ownerRoot, badRoot); !blocked {
			t.Fatal("expected root block true")
		}

		dmID := [16]byte{99}
		_ = s.CreateDMSession(ctx, store.ChannelRecord{ChannelID: dmID, HostServer: "h", Slug: "dm-99", Kind: protocol.ChannelKindDM, CreatedAtMs: 13},
			store.DMSessionRecord{ChannelID: dmID, InitiatorLeaf: badLeaf1, InitiatorRoot: badRoot, TargetLeaf: ownerLeaf, TargetRoot: ownerRoot, State: protocol.DMStatePending, ExpiresAtMs: 5000, CreatedAtMs: 13})
		_, _ = s.AppendDelta(ctx, dmID, nil, [16]byte{77}, badLeaf1, 14, 9000, func(seq uint64) ([]byte, error) { return []byte("staged"), nil })
		if _, err := s.RejectDMSession(ctx, dmID, ownerRoot, true); err != nil {
			t.Fatalf("silent reject: %v", err)
		}
		expired, err := s.SweepExpiredDMSessions(ctx, 6000)
		if err != nil || len(expired) != 1 || expired[0].State != protocol.DMStateExpired {
			t.Fatalf("expected 1 expired dm, got %+v (%v)", expired, err)
		}

		_, _ = s.AppendDelta(ctx, chID, nil, [16]byte{55}, ownerLeaf, 15, 9000, func(seq uint64) ([]byte, error) { return []byte("orig"), nil })
		if _, err := s.RetractDelta(ctx, chID, [16]byte{55}, ownerLeaf, 16, 9000, func(seq uint64) ([]byte, error) { return []byte("retract-notice"), nil }); err != nil {
			t.Fatalf("retract: %v", err)
		}
		_, _, _, deltas, _ := s.ReadSyncSnapshot(ctx, chID, ownerLeaf, 0, 200)
		if len(deltas) != 1 || string(deltas[0].SealedBytes) != "retract-notice" {
			t.Fatalf("expected original deleted and notice kept, got %+v", deltas)
		}

		if err := s.PutMediaObject(ctx, store.MediaObjectRecord{ObjectID: [16]byte{66}, ChannelID: chID, StorageKey: "k66", ContentType: "image/png", SizeBytes: 12, ExpiresAtMs: 1000, CreatedAtMs: 10}); err != nil {
			t.Fatalf("put media: %v", err)
		}
		delMedia, err := s.DeleteExpiredMediaObjects(ctx, 2000)
		if err != nil || len(delMedia) != 1 || delMedia[0].StorageKey != "k66" {
			t.Fatalf("expected 1 expired media deleted, got %+v (%v)", delMedia, err)
		}
	})

	t.Run("AdminListingAuditAndStats", func(t *testing.T) {
		s := open(t)
		defer func() { _ = s.Close() }()

		rootA, _, _ := crypto.GenerateSigningKeypair()
		leafA, _, _ := crypto.GenerateSigningKeypair()
		tokHash := crypto.HashToken([]byte("adm-tok"))
		if err := s.CreateInvite(ctx, store.InviteRecord{InviteID: [16]byte{71}, TokenHash: tokHash, MaxUses: 3, ExpiresAtMs: 99999, CreatedAtMs: 10}); err != nil {
			t.Fatalf("create invite: %v", err)
		}
		if err := s.RedeemInviteAndBindRoot(ctx, tokHash, rootA, true, 11); err != nil {
			t.Fatalf("bind rootA: %v", err)
		}
		if err := s.RegisterLeaf(ctx, store.LeafRecord{LeafPub: leafA, RootPub: rootA, AgreementPub: leafA, CosignedBytes: []byte("cos"), CreatedAtMs: 12}); err != nil {
			t.Fatalf("register leafA: %v", err)
		}
		chID := [16]byte{72}
		if err := s.CreateChannel(ctx, store.ChannelRecord{ChannelID: chID, HostServer: "h", Slug: "adm-ch", Kind: protocol.ChannelKindPublic, Title: "Adm", CreatedAtMs: 13},
			store.MemberRecord{ChannelID: chID, LeafPub: leafA, RootPub: rootA, Role: protocol.MemberRoleOwner}); err != nil {
			t.Fatalf("create channel: %v", err)
		}
		if err := s.PutMediaObject(ctx, store.MediaObjectRecord{ObjectID: [16]byte{73}, ChannelID: chID, StorageKey: "m73", ContentType: "image/png", SizeBytes: 256, ExpiresAtMs: 99999, CreatedAtMs: 14}); err != nil {
			t.Fatalf("put media: %v", err)
		}
		if err := s.AppendAuditLog(ctx, store.AuditLogRecord{AuditID: [16]byte{74}, Action: "invite.create", Actor: "admin", Target: "inv", DetailJSON: `{"maxUses":3}`, CreatedAtMs: 15}); err != nil {
			t.Fatalf("append audit: %v", err)
		}
		if err := s.AppendAuditLog(ctx, store.AuditLogRecord{AuditID: [16]byte{75}, Action: "policy.update", Actor: "admin", Target: "policy", DetailJSON: `{"v":2}`, CreatedAtMs: 16}); err != nil {
			t.Fatalf("append audit 2: %v", err)
		}

		invites, err := s.ListInvites(ctx)
		if err != nil || len(invites) != 1 || invites[0].UsedCount != 1 {
			t.Fatalf("unexpected invites: %+v (%v)", invites, err)
		}
		roots, err := s.ListRoots(ctx)
		if err != nil || len(roots) != 1 || !roots[0].BotDeclared {
			t.Fatalf("unexpected roots: %+v (%v)", roots, err)
		}
		leaves, err := s.ListAllLeaves(ctx)
		if err != nil || len(leaves) != 1 {
			t.Fatalf("unexpected leaves: %+v (%v)", leaves, err)
		}
		channels, err := s.ListChannels(ctx)
		if err != nil || len(channels) != 1 || channels[0].Slug != "adm-ch" {
			t.Fatalf("unexpected channels: %+v (%v)", channels, err)
		}
		logs, err := s.ListAuditLogs(ctx, 10)
		if err != nil || len(logs) != 2 || logs[0].Action != "policy.update" {
			t.Fatalf("unexpected audit logs: %+v (%v)", logs, err)
		}
		stats, err := s.GetAdminStats(ctx, 20)
		if err != nil {
			t.Fatalf("get stats: %v", err)
		}
		if stats.ActiveRoots != 1 || stats.ActiveLeaves != 1 || stats.Channels != 1 || stats.MediaObjects != 1 || stats.MediaBytes != 256 || stats.ActiveInvites != 1 {
			t.Fatalf("unexpected stats: %+v", stats)
		}
	})
}
