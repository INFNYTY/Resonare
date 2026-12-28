package integration

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func wsURLFromHTTP(httpURL string) string {
	return strings.Replace(httpURL, "http://", "ws://", 1) + server.PathWS
}

func mustDecodeHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("decode hex %q: %v", s, err)
	}
	return b
}

func waitForEvent(t *testing.T, ch <-chan leaf.Event, wantType string, wantText string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Type != wantType {
				continue
			}
			if wantText == "" {
				return
			}
			if mv, ok := ev.Data.(leaf.MessageView); ok && mv.Text == wantText {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for event %s (%q)", wantType, wantText)
		}
	}
}

func TestPhase1EndToEndRestartSyncAndGapTolerance(t *testing.T) {
	ctx := context.Background()
	srvDB := filepath.Join(t.TempDir(), "server.db")
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)

	now := time.Unix(1700000000, 0)
	clock := func() time.Time { return now }

	startServer := func(priv ed25519.PrivateKey, db string) (*server.Server, *httptest.Server, func()) {
		st, err := sqlite.Open(ctx, db)
		if err != nil {
			t.Fatalf("open server sqlite: %v", err)
		}
		srv, err := server.New(server.Config{
			HostServer:      "home.local",
			ServerPrivKey:   priv,
			MasterKey:       masterKey,
			Store:           st,
			Clock:           clock,
			BufferRetention: 2 * time.Hour,
			SweepInterval:   time.Hour,
		})
		if err != nil {
			t.Fatalf("new server: %v", err)
		}
		if err := srv.Start(ctx); err != nil {
			t.Fatalf("start server: %v", err)
		}
		hs := httptest.NewServer(srv.Handler())
		return srv, hs, func() {
			hs.Close()
			srv.Close()
			_ = st.Close()
		}
	}

	srv1, hs1, close1 := startServer(srvPriv, srvDB)
	wsURL1 := wsURLFromHTTP(hs1.URL)

	inviteCode, _, err := srv1.CreateInvite(ctx, 2, 24*time.Hour, wsURL1)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}

	leafKeyA1, _ := crypto.RandomBytes(crypto.AEADKeySize)
	leafKeyA2, _ := crypto.RandomBytes(crypto.AEADKeySize)
	leafKeyB, _ := crypto.RandomBytes(crypto.AEADKeySize)
	leafKeyC, _ := crypto.RandomBytes(crypto.AEADKeySize)

	alice1, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKeyA1, Clock: clock, ReconnectBase: 25 * time.Millisecond, ReconnectMax: 100 * time.Millisecond})
	if err != nil {
		t.Fatalf("open alice1: %v", err)
	}
	defer alice1.Close()

	alice2, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKeyA2, Clock: clock, ReconnectBase: 25 * time.Millisecond, ReconnectMax: 100 * time.Millisecond})
	if err != nil {
		t.Fatalf("open alice2: %v", err)
	}
	defer alice2.Close()

	bob, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKeyB, Clock: clock, ReconnectBase: 25 * time.Millisecond, ReconnectMax: 100 * time.Millisecond})
	if err != nil {
		t.Fatalf("open bob: %v", err)
	}
	defer bob.Close()

	charlie, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKeyC, Clock: clock})
	if err != nil {
		t.Fatalf("open charlie: %v", err)
	}
	defer charlie.Close()

	aliceRoot, err := alice1.CreateRoot(ctx, "alice")
	if err != nil {
		t.Fatalf("alice create root: %v", err)
	}
	aliceRootPub := mustDecodeHex(t, aliceRoot.RootPub)
	aliceRootPriv, err := alice1.ExportRootPriv(ctx, aliceRootPub)
	if err != nil {
		t.Fatalf("export alice root: %v", err)
	}
	if _, err := alice2.ImportRoot(ctx, aliceRootPub, aliceRootPriv, "alice-dev2"); err != nil {
		t.Fatalf("import alice root on dev2: %v", err)
	}
	bobRoot, err := bob.CreateRoot(ctx, "bob")
	if err != nil {
		t.Fatalf("bob create root: %v", err)
	}
	bobRootPub := mustDecodeHex(t, bobRoot.RootPub)
	charlieRoot, err := charlie.CreateRoot(ctx, "charlie")
	if err != nil {
		t.Fatalf("charlie create root: %v", err)
	}

	srvViewA, err := alice1.ConnectWithInvite(ctx, aliceRootPub, inviteCode, "")
	if err != nil {
		t.Fatalf("alice1 connect invite: %v", err)
	}
	srvViewA2, err := alice2.ConnectWithInvite(ctx, aliceRootPub, inviteCode, "")
	if err != nil {
		t.Fatalf("expected alice2 (same registered root) to connect without consuming invite: %v", err)
	}
	if srvViewA2.ServerID != srvViewA.ServerID {
		t.Fatalf("expected matching serverId on alice2")
	}
	if _, err := bob.ConnectWithInvite(ctx, bobRootPub, inviteCode, ""); err != nil {
		t.Fatalf("bob connect invite (2nd slot): %v", err)
	}
	if _, err := charlie.ConnectWithInvite(ctx, mustDecodeHex(t, charlieRoot.RootPub), inviteCode, ""); err == nil {
		t.Fatal("expected 3rd distinct root to fail on max_uses=2 invite")
	}

	aliceLeaf, err := alice1.CreateLeaf(ctx, aliceRootPub, "main", "Alice")
	if err != nil {
		t.Fatalf("alice create leaf: %v", err)
	}
	aliceLeafPub := mustDecodeHex(t, aliceLeaf.LeafPub)
	if _, err := alice1.RegisterLeafOnServer(ctx, srvViewA.ServerID, aliceLeafPub); err != nil {
		t.Fatalf("alice register leaf: %v", err)
	}
	if err := alice1.UpdateProfile(ctx, srvViewA.ServerID, aliceLeafPub, "Alice Prime"); err != nil {
		t.Fatalf("alice update profile: %v", err)
	}

	bobLeaf, err := bob.CreateLeaf(ctx, bobRootPub, "main", "Bob")
	if err != nil {
		t.Fatalf("bob create leaf: %v", err)
	}
	bobLeafPub := mustDecodeHex(t, bobLeaf.LeafPub)
	if _, err := bob.RegisterLeafOnServer(ctx, srvViewA.ServerID, bobLeafPub); err != nil {
		t.Fatalf("bob register leaf: %v", err)
	}

	pubCh, err := alice1.CreateChannel(ctx, srvViewA.ServerID, aliceLeafPub, "ai.agents", protocol.ChannelKindPublic, "AI Agents")
	if err != nil {
		t.Fatalf("create public channel: %v", err)
	}
	privCh, err := alice1.CreateChannel(ctx, srvViewA.ServerID, aliceLeafPub, "ops.core", protocol.ChannelKindPrivate, "Ops Core")
	if err != nil {
		t.Fatalf("create private channel: %v", err)
	}

	resolvedPub, err := bob.ResolveChannel(ctx, srvViewA.ServerID, "#ai.agents@home.local", "")
	if err != nil || resolvedPub.ChannelID != pubCh.ChannelID {
		t.Fatalf("bob resolve public failed: %+v (%v)", resolvedPub, err)
	}
	if _, err := bob.ResolveChannel(ctx, srvViewA.ServerID, "#ops.core@home.local", ""); err == nil {
		t.Fatal("expected private channel resolve without token to fail")
	}
	privAddr := (protocol.ChannelAddress{
		Slug:       "ops.core",
		HostServer: "home.local",
		Token:      privCh.JoinToken,
		Private:    true,
	}).String()
	resolvedPriv, err := bob.ResolveChannel(ctx, srvViewA.ServerID, privAddr, "")
	if err != nil || resolvedPriv.ChannelID != privCh.ChannelID {
		t.Fatalf("bob resolve private with token failed: %+v (%v)", resolvedPriv, err)
	}
	if _, err := bob.JoinChannel(ctx, srvViewA.ServerID, bobLeafPub, resolvedPub, ""); err != nil {
		t.Fatalf("bob join public failed: %v", err)
	}
	if _, err := bob.JoinChannel(ctx, srvViewA.ServerID, bobLeafPub, resolvedPriv, privCh.JoinToken); err != nil {
		t.Fatalf("bob join private failed: %v", err)
	}

	alice2SubID, alice2Events := alice2.Bus().Subscribe()
	defer alice2.Bus().Unsubscribe(alice2SubID)
	bobSubID, bobEvents := bob.Bus().Subscribe()
	defer bob.Bus().Unsubscribe(bobSubID)

	m1, err := alice1.SendMessage(ctx, srvViewA.ServerID, pubCh.ChannelID, aliceLeafPub, nil, "hello-before-restart")
	if err != nil || m1.ChannelSeq != 1 {
		t.Fatalf("send m1: %+v (%v)", m1, err)
	}
	waitForEvent(t, bobEvents, leaf.EventDelta, "hello-before-restart")
	waitForEvent(t, alice2Events, leaf.EventDelta, "hello-before-restart")

	bobAPI := httptest.NewServer(bob.Handler())
	defer bobAPI.Close()
	apiResp, err := http.Get(bobAPI.URL + leaf.PathAPIChannelsMsgs + "?serverId=" + srvViewA.ServerID + "&channelId=" + hex.EncodeToString(pubCh.ChannelID[:]))
	if err != nil || apiResp.StatusCode != http.StatusOK {
		t.Fatalf("bob api list messages failed: %v", err)
	}
	var bobAPIMsgs []leaf.MessageView
	if err := json.NewDecoder(apiResp.Body).Decode(&bobAPIMsgs); err != nil {
		t.Fatalf("decode bob api msgs: %v", err)
	}
	_ = apiResp.Body.Close()
	if len(bobAPIMsgs) != 1 || bobAPIMsgs[0].Text != "hello-before-restart" {
		t.Fatalf("unexpected bob api messages: %+v", bobAPIMsgs)
	}

	bob.DisconnectServer(srvViewA.ServerID)
	alice1.DisconnectServer(srvViewA.ServerID)
	close1()

	_, roguePriv, _ := crypto.GenerateSigningKeypair()
	_, rogueHS, closeRogue := startServer(roguePriv, filepath.Join(t.TempDir(), "rogue.db"))
	if err := bob.ConnectServer(ctx, srvViewA.ServerID, wsURLFromHTTP(rogueHS.URL)); !errors.Is(err, leaf.ErrServerPinMismatch) {
		closeRogue()
		t.Fatalf("expected ErrServerPinMismatch against rogue server, got %v", err)
	}
	closeRogue()

	srv2, hs2, close2 := startServer(srvPriv, srvDB)
	defer close2()
	wsURL2 := wsURLFromHTTP(hs2.URL)

	if err := alice1.ConnectServer(ctx, srvViewA.ServerID, wsURL2); err != nil {
		t.Fatalf("alice1 reconnect after restart: %v", err)
	}
	m2, err := alice1.SendMessage(ctx, srvViewA.ServerID, pubCh.ChannelID, aliceLeafPub, nil, "missed-while-offline-1")
	if err != nil || m2.ChannelSeq != 2 {
		t.Fatalf("expected seq 2 after restart, got %+v (%v)", m2, err)
	}
	m3, err := alice1.SendMessage(ctx, srvViewA.ServerID, pubCh.ChannelID, aliceLeafPub, nil, "missed-while-offline-2")
	if err != nil || m3.ChannelSeq != 3 {
		t.Fatalf("expected seq 3 after restart, got %+v (%v)", m3, err)
	}

	if err := bob.ConnectServer(ctx, srvViewA.ServerID, wsURL2); err != nil {
		t.Fatalf("bob reconnect without invite: %v", err)
	}
	inserted, atSeq, err := bob.SyncChannel(ctx, srvViewA.ServerID, pubCh.ChannelID)
	if err != nil || inserted != 2 || atSeq != 3 {
		t.Fatalf("expected bob sync inserted=2 atSeq=3, got inserted=%d atSeq=%d err=%v", inserted, atSeq, err)
	}
	insertedAgain, _, err := bob.SyncChannel(ctx, srvViewA.ServerID, pubCh.ChannelID)
	if err != nil || insertedAgain != 0 {
		t.Fatalf("expected idempotent dedup inserted=0, got %d (%v)", insertedAgain, err)
	}

	now = now.Add(3 * time.Hour)
	purged, _, err := srv2.SweepOnce(ctx)
	if err != nil || purged != 3 {
		t.Fatalf("expected 3 expired deltas purged, got %d (%v)", purged, err)
	}
	m4, err := alice1.SendMessage(ctx, srvViewA.ServerID, pubCh.ChannelID, aliceLeafPub, nil, "after-buffer-purge")
	if err != nil || m4.ChannelSeq != 4 {
		t.Fatalf("expected seq 4 after purge, got %+v (%v)", m4, err)
	}
	insertedGap, atSeqGap, err := bob.SyncChannel(ctx, srvViewA.ServerID, pubCh.ChannelID)
	if err != nil || atSeqGap != 4 {
		t.Fatalf("expected gap-tolerant sync atSeq=4, got inserted=%d atSeq=%d err=%v", insertedGap, atSeqGap, err)
	}
	allBobMsgs, err := bob.ListMessages(ctx, srvViewA.ServerID, pubCh.ChannelID)
	if err != nil || len(allBobMsgs) != 4 {
		t.Fatalf("expected bob to hold all 4 messages, got %d (%v)", len(allBobMsgs), err)
	}
}
