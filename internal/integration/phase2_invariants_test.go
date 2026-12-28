package integration

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

type phase2Env struct {
	t      *testing.T
	ctx    context.Context
	srv    *server.Server
	hs     *httptest.Server
	wsURL  string
	invite string
	now    time.Time
	media  *media.LocalStore
	close  func()
}

func newPhase2Env(t *testing.T, allowDME2EE bool) *phase2Env {
	t.Helper()
	ctx := context.Background()
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	ms, err := media.NewLocalStore(filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatalf("open media: %v", err)
	}
	env := &phase2Env{
		t:     t,
		ctx:   ctx,
		now:   time.Unix(1700000000, 0),
		media: ms,
	}
	srv, err := server.New(server.Config{
		HostServer:      "home.local",
		ServerPrivKey:   srvPriv,
		MasterKey:       masterKey,
		Store:           st,
		MediaStore:      ms,
		Clock:           func() time.Time { return env.now },
		BufferRetention: 2 * time.Hour,
		MediaRetention:  time.Hour,
		PendingDMTTL:    time.Hour,
		SweepInterval:   time.Hour,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	if !allowDME2EE {
		if err := srv.UpdatePolicy(ctx, protocol.ServerPolicyPayload{
			Version:               2,
			AllowDME2EE:           false,
			AllowPublicCreate:     true,
			BufferRetentionSec:    7200,
			UpdatedAtMs:           env.now.UnixMilli(),
		}); err != nil {
			t.Fatalf("update policy: %v", err)
		}
	}
	hs := httptest.NewServer(srv.Handler())
	wsURL := wsURLFromHTTP(hs.URL)
	inv, _, err := srv.CreateInvite(ctx, 20, 24*time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	env.srv = srv
	env.hs = hs
	env.wsURL = wsURL
	env.invite = inv
	env.close = func() {
		hs.Close()
		srv.Close()
		_ = st.Close()
	}
	t.Cleanup(env.close)
	return env
}

type actor struct {
	svc      *leaf.Service
	serverID string
	rootPub  []byte
	leafPub  []byte
	agreePub []byte
	cosigned *protocol.CosignedObject
}

func (e *phase2Env) newActor(name string) *actor {
	e.t.Helper()
	key, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := leaf.Open(e.ctx, leaf.Config{
		DataDir:   e.t.TempDir(),
		MasterKey: key,
		Clock:     func() time.Time { return e.now },
	})
	if err != nil {
		e.t.Fatalf("open leaf %s: %v", name, err)
	}
	e.t.Cleanup(svc.Close)

	root, err := svc.CreateRoot(e.ctx, name)
	if err != nil {
		e.t.Fatalf("create root %s: %v", name, err)
	}
	rootPub := mustDecodeHex(e.t, root.RootPub)
	srvView, err := svc.ConnectWithInvite(e.ctx, rootPub, e.invite, "")
	if err != nil {
		e.t.Fatalf("connect %s: %v", name, err)
	}
	lf, err := svc.CreateLeaf(e.ctx, rootPub, "main", name)
	if err != nil {
		e.t.Fatalf("create leaf %s: %v", name, err)
	}
	leafPub := mustDecodeHex(e.t, lf.LeafPub)
	agreePub := mustDecodeHex(e.t, lf.AgreementPub)
	cosigned, err := svc.RegisterLeafOnServer(e.ctx, srvView.ServerID, leafPub)
	if err != nil {
		e.t.Fatalf("register leaf %s: %v", name, err)
	}
	return &actor{
		svc:      svc,
		serverID: srvView.ServerID,
		rootPub:  rootPub,
		leafPub:  leafPub,
		agreePub: agreePub,
		cosigned: cosigned,
	}
}

func (e *phase2Env) addLeaf(a *actor, label string) ([]byte, []byte) {
	e.t.Helper()
	lf, err := a.svc.CreateLeaf(e.ctx, a.rootPub, label, label)
	if err != nil {
		e.t.Fatalf("create extra leaf %s: %v", label, err)
	}
	pub := mustDecodeHex(e.t, lf.LeafPub)
	agr := mustDecodeHex(e.t, lf.AgreementPub)
	if _, err := a.svc.RegisterLeafOnServer(e.ctx, a.serverID, pub); err != nil {
		e.t.Fatalf("register extra leaf %s: %v", label, err)
	}
	return pub, agr
}

func assertNoEvent(t *testing.T, ch <-chan leaf.Event, forbiddenType string, wait time.Duration) {
	t.Helper()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case ev := <-ch:
			if ev.Type == forbiddenType {
				t.Fatalf("unexpected forbidden event %s: %+v", forbiddenType, ev)
			}
		case <-timer.C:
			return
		}
	}
}

func waitForEventType(t *testing.T, ch <-chan leaf.Event, wantType string) leaf.Event {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Type == wantType {
				return ev
			}
		case <-deadline:
			t.Fatalf("timed out waiting for event %s", wantType)
		}
	}
}

func TestPhase2DME2EEPolicyAndKeyRotation(t *testing.T) {
	env := newPhase2Env(t, true)
	alice := env.newActor("Alice")
	bob := env.newActor("Bob")

	card, err := bob.svc.ExportContactCard(env.ctx, bob.cosigned, bob.leafPub, "bob card")
	if err != nil {
		t.Fatalf("export contact card: %v", err)
	}
	imported, err := alice.svc.ImportContactCard(env.ctx, card, env.srv.ServerPub())
	if err != nil || imported.DisplayName != "Bob" {
		t.Fatalf("import contact card: %+v (%v)", imported, err)
	}

	bobSub, bobCh := bob.svc.Bus().Subscribe()
	defer bob.svc.Bus().Unsubscribe(bobSub)

	dmRes, err := alice.svc.RequestDM(env.ctx, alice.serverID, alice.leafPub, bob.leafPub, bob.agreePub)
	if err != nil || dmRes.State != protocol.DMStatePending {
		t.Fatalf("request dm: %+v (%v)", dmRes, err)
	}
	waitForEventType(t, bobCh, leaf.EventDMRequest)

	if err := bob.svc.AcceptDM(env.ctx, bob.serverID, dmRes.ChannelID, bob.leafPub, alice.leafPub, alice.agreePub); err != nil {
		t.Fatalf("accept dm: %v", err)
	}

	if _, err := alice.svc.SendDMMessage(env.ctx, alice.serverID, dmRes.ChannelID, alice.leafPub, "top-secret-dm", false); err != nil {
		t.Fatalf("send e2ee dm: %v", err)
	}
	waitForEvent(t, bobCh, leaf.EventDelta, "top-secret-dm")

	if err := alice.svc.DestroyDM(env.ctx, alice.serverID, dmRes.ChannelID, alice.leafPub); err != nil {
		t.Fatalf("destroy dm: %v", err)
	}
	if alice.svc.DMKeyPresent(env.ctx, alice.serverID, dmRes.ChannelID) {
		t.Fatal("expected dm key purged after destroy")
	}

	envNoE2EE := newPhase2Env(t, false)
	a2 := envNoE2EE.newActor("Alice2")
	b2 := envNoE2EE.newActor("Bob2")
	dm2, err := a2.svc.RequestDM(envNoE2EE.ctx, a2.serverID, a2.leafPub, b2.leafPub, b2.agreePub)
	if err != nil {
		t.Fatalf("request dm2: %v", err)
	}
	if err := b2.svc.AcceptDM(envNoE2EE.ctx, b2.serverID, dm2.ChannelID, b2.leafPub, a2.leafPub, a2.agreePub); err != nil {
		t.Fatalf("accept dm2: %v", err)
	}
	if _, err := a2.svc.SendDMMessage(envNoE2EE.ctx, a2.serverID, dm2.ChannelID, a2.leafPub, "blocked-e2ee", false); !errors.Is(err, leaf.ErrE2EEForbiddenByPolicy) {
		t.Fatalf("expected ErrE2EEForbiddenByPolicy without silent downgrade, got %v", err)
	}
	if _, err := a2.svc.SendDMMessage(envNoE2EE.ctx, a2.serverID, dm2.ChannelID, a2.leafPub, "explicit-plaintext", true); err != nil {
		t.Fatalf("explicit plaintext allowed by policy failed: %v", err)
	}
}

func TestPhase2SilentRejectAndOpaqueRootBlock(t *testing.T) {
	env := newPhase2Env(t, true)
	alice := env.newActor("Alice")
	bob := env.newActor("Bob")
	bobAlt, _ := env.addLeaf(bob, "bob-alt")

	aliceSub, aliceCh := alice.svc.Bus().Subscribe()
	defer alice.svc.Bus().Unsubscribe(aliceSub)
	bobSub, bobCh := bob.svc.Bus().Subscribe()
	defer bob.svc.Bus().Unsubscribe(bobSub)

	if err := alice.svc.BlockRootByLeaf(env.ctx, alice.serverID, bob.leafPub); err != nil {
		t.Fatalf("block root: %v", err)
	}
	dmRes, err := bob.svc.RequestDM(env.ctx, bob.serverID, bobAlt, alice.leafPub, alice.agreePub)
	if err != nil || dmRes.State != protocol.DMStatePending {
		t.Fatalf("expected fake-pending response to blocked alt leaf, got %+v (%v)", dmRes, err)
	}
	assertNoEvent(t, aliceCh, leaf.EventDMRequest, 120*time.Millisecond)
	assertNoEvent(t, bobCh, leaf.EventDMState, 120*time.Millisecond)

	env.now = env.now.Add(2 * time.Hour)
	_, _, _ = env.srv.SweepOnce(env.ctx)
	ev := waitForEventType(t, bobCh, leaf.EventDMState)
	if stateEv, ok := ev.Data.(protocol.DMStateEvent); !ok || stateEv.State != protocol.DMStateExpired {
		t.Fatalf("expected delayed EXPIRED event after TTL, got %+v", ev)
	}
}

func TestPhase2ShadowFreezeAndHighPrivImmunity(t *testing.T) {
	env := newPhase2Env(t, true)
	owner := env.newActor("Owner")
	ownerAlt, _ := env.addLeaf(owner, "owner-alt")
	admin := env.newActor("Admin")
	bad := env.newActor("Bad")
	bad2, _ := env.addLeaf(bad, "bad-2")
	bad3, _ := env.addLeaf(bad, "bad-3")

	ch, err := owner.svc.CreateChannel(env.ctx, owner.serverID, owner.leafPub, "gov.room", protocol.ChannelKindPublic, "Gov")
	if err != nil {
		t.Fatalf("create ch: %v", err)
	}
	for _, m := range []struct {
		a    *actor
		leaf []byte
	}{
		{owner, ownerAlt},
		{admin, admin.leafPub},
		{bad, bad.leafPub},
		{bad, bad2},
	} {
		if _, err := m.a.svc.JoinChannel(env.ctx, m.a.serverID, m.leaf, ch, ""); err != nil {
			t.Fatalf("join ch: %v", err)
		}
	}
	if err := owner.svc.SetChannelRole(env.ctx, owner.serverID, ch.ChannelID, owner.leafPub, admin.leafPub, protocol.MemberRoleAdmin); err != nil {
		t.Fatalf("promote admin: %v", err)
	}

	ownerSub, ownerCh := owner.svc.Bus().Subscribe()
	defer owner.svc.Bus().Unsubscribe(ownerSub)
	badSub, badCh := bad.svc.Bus().Subscribe()
	defer bad.svc.Bus().Unsubscribe(badSub)

	if err := admin.svc.BanLeaf(env.ctx, admin.serverID, ch.ChannelID, admin.leafPub, ownerAlt); err != nil {
		t.Fatalf("expected silent high-priv immunity OK, got %v", err)
	}
	waitForEventType(t, ownerCh, leaf.EventAdminAlert)
	if _, err := owner.svc.SendMessage(env.ctx, owner.serverID, ch.ChannelID, owner.leafPub, nil, "still-owner"); err != nil {
		t.Fatalf("owner must stay active: %v", err)
	}

	if err := admin.svc.BanLeaf(env.ctx, admin.serverID, ch.ChannelID, admin.leafPub, bad.leafPub); err != nil {
		t.Fatalf("ban bad leaf1: %v", err)
	}
	waitForEventType(t, badCh, leaf.EventChannelBan)
	if _, err := bad.svc.SendMessage(env.ctx, bad.serverID, ch.ChannelID, bad2, nil, "should-fail"); err == nil {
		t.Fatal("expected shadow-frozen sibling leaf to be blocked from sending")
	}
	if _, err := bad.svc.JoinChannel(env.ctx, bad.serverID, bad3, ch, ""); err == nil {
		t.Fatal("expected root-banned user unable to rejoin with new leaf")
	}
}

func TestPhase2LeafMuteAndPresenceAntiProbing(t *testing.T) {
	env := newPhase2Env(t, true)
	alice := env.newActor("Alice")
	bob := env.newActor("Bob")
	bob2, _ := env.addLeaf(bob, "bob-2")
	charlie := env.newActor("Charlie")

	ch, err := alice.svc.CreateChannel(env.ctx, alice.serverID, alice.leafPub, "chat.room", protocol.ChannelKindPublic, "Chat")
	if err != nil {
		t.Fatalf("create ch: %v", err)
	}
	_, _ = bob.svc.JoinChannel(env.ctx, bob.serverID, bob.leafPub, ch, "")
	_, _ = bob.svc.JoinChannel(env.ctx, bob.serverID, bob2, ch, "")

	if err := alice.svc.MuteLeaf(env.ctx, bob.leafPub); err != nil {
		t.Fatalf("mute bob1: %v", err)
	}
	aliceSub, aliceCh := alice.svc.Bus().Subscribe()
	defer alice.svc.Bus().Unsubscribe(aliceSub)

	_, _ = bob.svc.SendMessage(env.ctx, bob.serverID, ch.ChannelID, bob.leafPub, nil, "muted-msg")
	assertNoEvent(t, aliceCh, leaf.EventDelta, 120*time.Millisecond)
	_, _ = bob.svc.SendMessage(env.ctx, bob.serverID, ch.ChannelID, bob2, nil, "visible-from-bob2")
	waitForEvent(t, aliceCh, leaf.EventDelta, "visible-from-bob2")

	stateOnline, err := alice.svc.QueryPresence(env.ctx, alice.serverID, ch.ChannelID, bob.leafPub)
	if err != nil || stateOnline != protocol.PresenceOnline {
		t.Fatalf("expected online, got %q (%v)", stateOnline, err)
	}
	if err := bob.svc.SetPresence(env.ctx, bob.serverID, protocol.PresenceHidden, nil); err != nil {
		t.Fatalf("set hidden: %v", err)
	}
	stateHidden, err := alice.svc.QueryPresence(env.ctx, alice.serverID, ch.ChannelID, bob.leafPub)
	if err != nil || stateHidden != protocol.PresenceOffline {
		t.Fatalf("expected hidden -> offline in group, got %q (%v)", stateHidden, err)
	}
	stateNoShare, err := alice.svc.QueryPresence(env.ctx, alice.serverID, ch.ChannelID, charlie.leafPub)
	if err != nil || stateNoShare != protocol.PresenceOffline {
		t.Fatalf("expected non-shared target -> offline, got %q (%v)", stateNoShare, err)
	}
}

func TestPhase2PersonalFeedRetractAndMediaTTL(t *testing.T) {
	env := newPhase2Env(t, true)
	alice := env.newActor("Alice")
	bob := env.newActor("Bob")

	feed, err := alice.svc.CreateChannel(env.ctx, alice.serverID, alice.leafPub, "alice.feed", protocol.ChannelKindPersonal, "Alice Feed")
	if err != nil {
		t.Fatalf("create personal feed: %v", err)
	}
	_, _ = bob.svc.JoinChannel(env.ctx, bob.serverID, bob.leafPub, feed, "")
	if _, err := bob.svc.SendMessage(env.ctx, bob.serverID, feed.ChannelID, bob.leafPub, nil, "hijack"); err == nil {
		t.Fatal("expected non-owner write to personal feed rejected")
	}

	bobSub, bobCh := bob.svc.Bus().Subscribe()
	defer bob.svc.Bus().Unsubscribe(bobSub)

	m1, err := alice.svc.SendMessage(env.ctx, alice.serverID, feed.ChannelID, alice.leafPub, nil, "retract-me")
	if err != nil {
		t.Fatalf("send m1: %v", err)
	}
	waitForEvent(t, bobCh, leaf.EventDelta, "retract-me")

	msgID := mustDecodeHex(t, m1.MessageID)
	var mid [16]byte
	copy(mid[:], msgID)
	if err := alice.svc.RetractMessage(env.ctx, alice.serverID, feed.ChannelID, mid, alice.leafPub); err != nil {
		t.Fatalf("retract: %v", err)
	}
	waitForEventType(t, bobCh, leaf.EventRetracted)

	payload := []byte("super-secret-image-bytes")
	upRes, fileKey, err := alice.svc.UploadEncryptedMedia(env.ctx, alice.serverID, feed.ChannelID, alice.leafPub, payload)
	if err != nil {
		t.Fatalf("upload encrypted media: %v", err)
	}
	got, err := bob.svc.DownloadEncryptedMedia(env.ctx, bob.serverID, feed.ChannelID, upRes.ObjectID, bob.leafPub, fileKey)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("download encrypted media mismatch: %q (%v)", got, err)
	}

	env.now = env.now.Add(2 * time.Hour)
	_, _, _ = env.srv.SweepOnce(env.ctx)
	if _, err := bob.svc.DownloadEncryptedMedia(env.ctx, bob.serverID, feed.ChannelID, upRes.ObjectID, bob.leafPub, fileKey); err == nil {
		t.Fatal("expected expired media to be purged")
	}
}

func TestPhase2SyncOfferBlindBridgeE2E(t *testing.T) {
	env := newPhase2Env(t, true)
	archiver := env.newActor("ArchiveBot")
	bob := env.newActor("Bob")

	ch, err := archiver.svc.CreateChannel(env.ctx, archiver.serverID, archiver.leafPub, "history.room", protocol.ChannelKindPublic, "History")
	if err != nil {
		t.Fatalf("create ch: %v", err)
	}
	for _, txt := range []string{"hist-1", "hist-2", "hist-3"} {
		if _, err := archiver.svc.SendMessage(env.ctx, archiver.serverID, ch.ChannelID, archiver.leafPub, nil, txt); err != nil {
			t.Fatalf("send %s: %v", txt, err)
		}
	}

	env.now = env.now.Add(3 * time.Hour)
	purged, _, err := env.srv.SweepOnce(env.ctx)
	if err != nil || purged != 3 {
		t.Fatalf("expected 3 purged deltas, got %d (%v)", purged, err)
	}

	if _, err := bob.svc.JoinChannel(env.ctx, bob.serverID, bob.leafPub, ch, ""); err != nil {
		t.Fatalf("bob join late: %v", err)
	}
	offerObj, _, err := archiver.svc.IssueSyncOffer(env.ctx, archiver.serverID, ch.ChannelID, archiver.leafPub, bob.leafPub, 15*time.Minute)
	if err != nil {
		t.Fatalf("issue sync offer: %v", err)
	}

	syncCtx, cancel := context.WithTimeout(env.ctx, 5*time.Second)
	defer cancel()
	inserted, err := bob.svc.AcceptSyncOffer(syncCtx, bob.serverID, bob.leafPub, offerObj)
	if err != nil || inserted < 3 {
		t.Fatalf("expected at least 3 historical messages synced via blind bridge, got inserted=%d err=%v", inserted, err)
	}
	bobMsgs, err := bob.svc.ListMessages(env.ctx, bob.serverID, ch.ChannelID)
	if err != nil || len(bobMsgs) != 4 {
		t.Fatalf("expected bob to hold all 4 messages (3 hist + 1 offer card), got %d (%+v) (%v)", len(bobMsgs), bobMsgs, err)
	}
	wantTexts := map[string]bool{"hist-1": false, "hist-2": false, "hist-3": false}
	for _, m := range bobMsgs {
		if _, ok := wantTexts[m.Text]; ok {
			wantTexts[m.Text] = true
		}
	}
	for txt, found := range wantTexts {
		if !found {
			t.Fatalf("expected historical message %q in bob local store", txt)
		}
	}
	if _, err := bob.svc.AcceptSyncOffer(syncCtx, bob.serverID, bob.leafPub, offerObj); err == nil {
		t.Fatal("expected one-time sync offer reuse to fail")
	}
}
