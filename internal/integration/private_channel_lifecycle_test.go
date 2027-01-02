package integration

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func TestPrivateChannelLifecycleAndRegistrationStatus(t *testing.T) {
	ctx := context.Background()
	srvDB := filepath.Join(t.TempDir(), "server.db")
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	st, err := sqlite.Open(ctx, srvDB)
	if err != nil {
		t.Fatalf("open server sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	srv, err := server.New(server.Config{
		HostServer:      "relay.test",
		ServerPrivKey:   srvPriv,
		MasterKey:       masterKey,
		Store:           st,
		BufferRetention: 2 * time.Hour,
		SweepInterval:   time.Hour,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close()
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	wsURL := wsURLFromHTTP(hs.URL)

	inviteCode, _, err := srv.CreateInvite(ctx, 5, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}

	keyA, _ := crypto.RandomBytes(crypto.AEADKeySize)
	keyB, _ := crypto.RandomBytes(crypto.AEADKeySize)
	keyC, _ := crypto.RandomBytes(crypto.AEADKeySize)
	alice, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: keyA})
	if err != nil {
		t.Fatalf("open alice: %v", err)
	}
	defer alice.Close()
	bob, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: keyB})
	if err != nil {
		t.Fatalf("open bob: %v", err)
	}
	defer bob.Close()
	charlie, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: keyC})
	if err != nil {
		t.Fatalf("open charlie: %v", err)
	}
	defer charlie.Close()

	aliceRoot, err := alice.CreateRoot(ctx, "AliceRoot")
	if err != nil {
		t.Fatalf("alice root: %v", err)
	}
	bobRoot, err := bob.CreateRoot(ctx, "BobRoot")
	if err != nil {
		t.Fatalf("bob root: %v", err)
	}
	charlieRoot, err := charlie.CreateRoot(ctx, "CharlieRoot")
	if err != nil {
		t.Fatalf("charlie root: %v", err)
	}
	aliceSrv, err := alice.ConnectWithInvite(ctx, mustDecodeHex(t, aliceRoot.RootPub), inviteCode, wsURL)
	if err != nil {
		t.Fatalf("alice connect: %v", err)
	}
	bobSrv, err := bob.ConnectWithInvite(ctx, mustDecodeHex(t, bobRoot.RootPub), inviteCode, wsURL)
	if err != nil {
		t.Fatalf("bob connect: %v", err)
	}
	charlieSrv, err := charlie.ConnectWithInvite(ctx, mustDecodeHex(t, charlieRoot.RootPub), inviteCode, wsURL)
	if err != nil {
		t.Fatalf("charlie connect: %v", err)
	}

	aliceLeaf1, _ := alice.CreateLeaf(ctx, mustDecodeHex(t, aliceRoot.RootPub), "primary", "Alice1")
	aliceLeaf2, _ := alice.CreateLeaf(ctx, mustDecodeHex(t, aliceRoot.RootPub), "alt", "Alice2")
	bobLeaf1, _ := bob.CreateLeaf(ctx, mustDecodeHex(t, bobRoot.RootPub), "primary", "Bob1")
	bobLeaf2, _ := bob.CreateLeaf(ctx, mustDecodeHex(t, bobRoot.RootPub), "alt", "Bob2")
	charlieLeaf, _ := charlie.CreateLeaf(ctx, mustDecodeHex(t, charlieRoot.RootPub), "primary", "Charlie1")

	aliceLeaf1Pub := mustDecodeHex(t, aliceLeaf1.LeafPub)
	aliceLeaf2Pub := mustDecodeHex(t, aliceLeaf2.LeafPub)
	bobLeaf1Pub := mustDecodeHex(t, bobLeaf1.LeafPub)
	bobLeaf2Pub := mustDecodeHex(t, bobLeaf2.LeafPub)
	charlieLeafPub := mustDecodeHex(t, charlieLeaf.LeafPub)

	if _, err := alice.RegisterLeafOnServer(ctx, aliceSrv.ServerID, aliceLeaf1Pub); err != nil {
		t.Fatalf("register alice1: %v", err)
	}
	if _, err := alice.RegisterLeafOnServer(ctx, aliceSrv.ServerID, aliceLeaf2Pub); err != nil {
		t.Fatalf("register alice2: %v", err)
	}
	if _, err := bob.RegisterLeafOnServer(ctx, bobSrv.ServerID, bobLeaf1Pub); err != nil {
		t.Fatalf("register bob1: %v", err)
	}
	if _, err := bob.RegisterLeafOnServer(ctx, bobSrv.ServerID, bobLeaf2Pub); err != nil {
		t.Fatalf("register bob2: %v", err)
	}
	if _, err := charlie.RegisterLeafOnServer(ctx, charlieSrv.ServerID, charlieLeafPub); err != nil {
		t.Fatalf("register charlie: %v", err)
	}

	leaves, err := alice.ListLeaves(ctx)
	if err != nil || len(leaves) != 2 {
		t.Fatalf("list leaves: %v %v", leaves, err)
	}
	for _, lv := range leaves {
		if len(lv.RegisteredServers) != 1 || lv.RegisteredServers[0] != aliceSrv.ServerID {
			t.Fatalf("unexpected registeredServers for %s: %v", lv.DisplayName, lv.RegisteredServers)
		}
	}

	customTok := "my-secret-pass-42"
	ch, err := alice.CreateChannelWithOptions(ctx, leaf.CreateChannelOptions{
		ServerID:      aliceSrv.ServerID,
		LeafPub:       aliceLeaf1Pub,
		Slug:          "secret-ops",
		Kind:          protocol.ChannelKindPrivate,
		Title:         "Secret Ops",
		JoinPolicy:    protocol.JoinPolicyToken,
		AllowSameRoot: true,
		JoinToken:     customTok,
	})
	if err != nil {
		t.Fatalf("create private channel: %v", err)
	}
	if ch.Slug != "secret-ops" || ch.JoinToken != customTok || !ch.HasJoinToken {
		t.Fatalf("unexpected created channel: %+v", ch)
	}

	rec, err := st.GetChannelByID(ctx, ch.ChannelID)
	if err != nil {
		t.Fatalf("get channel record: %v", err)
	}
	wantHash := crypto.HashToken([]byte(customTok))
	if !bytes.Equal(rec.JoinTokenHash, wantHash[:]) {
		t.Fatalf("relay did not store expected sha256 hash")
	}
	if bytes.Contains(rec.JoinTokenHash, []byte(customTok)) {
		t.Fatalf("relay stored plaintext token")
	}

	listed, err := alice.ListChannels(ctx, aliceSrv.ServerID)
	if err != nil || len(listed) != 1 || listed[0].SavedJoinToken != customTok {
		t.Fatalf("expected savedJoinToken on creator station, got %+v err=%v", listed, err)
	}

	if _, err := bob.ResolveChannel(ctx, bobSrv.ServerID, "#secret-ops", "wrong"); err == nil {
		t.Fatalf("expected wrong token to fail resolve")
	}
	resolved, err := bob.ResolveChannel(ctx, bobSrv.ServerID, "#secret-ops", customTok)
	if err != nil {
		t.Fatalf("bob resolve with custom token: %v", err)
	}
	if _, err := bob.JoinChannel(ctx, bobSrv.ServerID, bobLeaf1Pub, resolved, customTok); err != nil {
		t.Fatalf("bob join with custom token: %v", err)
	}

	if _, err := bob.JoinChannel(ctx, bobSrv.ServerID, bobLeaf2Pub, resolved, ""); err != nil {
		t.Fatalf("bob2 same-root join without token should succeed: %v", err)
	}

	newTitle := "Secret Ops V2"
	sameRootOff := false
	updInfo, rotatedTok, err := alice.UpdateChannel(ctx, leaf.UpdateChannelOptions{
		ServerID:      aliceSrv.ServerID,
		ChannelID:     ch.ChannelID,
		ActorLeaf:     aliceLeaf1Pub,
		Title:         &newTitle,
		AllowSameRoot: &sameRootOff,
		RotateToken:   true,
	})
	if err != nil {
		t.Fatalf("rotate token: %v", err)
	}
	if rotatedTok == "" || rotatedTok == customTok || updInfo.Title != newTitle {
		t.Fatalf("unexpected rotated result: info=%+v tok=%q", updInfo, rotatedTok)
	}
	if _, err := charlie.ResolveChannel(ctx, charlieSrv.ServerID, "#secret-ops", customTok); err == nil {
		t.Fatalf("old token should fail for non-member after rotation")
	}
	if _, err := charlie.ResolveChannel(ctx, charlieSrv.ServerID, "#secret-ops", rotatedTok); err != nil {
		t.Fatalf("new token should succeed for non-member after rotation: %v", err)
	}
	if _, err := bob.SendMessage(ctx, bobSrv.ServerID, ch.ChannelID, bobLeaf1Pub, nil, "still here"); err != nil {
		t.Fatalf("existing member should keep sending after rotation: %v", err)
	}

	inviteOnly := protocol.JoinPolicyInviteOnly
	if _, _, err := alice.UpdateChannel(ctx, leaf.UpdateChannelOptions{
		ServerID:   aliceSrv.ServerID,
		ChannelID:  ch.ChannelID,
		ActorLeaf:  aliceLeaf1Pub,
		JoinPolicy: &inviteOnly,
	}); err != nil {
		t.Fatalf("switch to invite_only: %v", err)
	}
	if _, err := charlie.ResolveChannel(ctx, charlieSrv.ServerID, "#secret-ops", rotatedTok); err == nil {
		t.Fatalf("non-member resolve should fail in invite_only")
	}
	if _, err := alice.ResolveChannel(ctx, aliceSrv.ServerID, "#secret-ops", rotatedTok); err != nil {
		t.Fatalf("owner same-root resolve should still work in invite_only: %v", err)
	}
	if _, err := alice.InviteToChannel(ctx, aliceSrv.ServerID, ch.ChannelID, aliceLeaf1Pub, aliceLeaf2Pub); err != nil {
		t.Fatalf("invite alice2: %v", err)
	}
	if _, err := alice.SendMessage(ctx, aliceSrv.ServerID, ch.ChannelID, aliceLeaf2Pub, nil, "hi from alt"); err != nil {
		t.Fatalf("alice2 send after invite: %v", err)
	}
	charlieSubID, charlieEv := charlie.Bus().Subscribe()
	defer charlie.Bus().Unsubscribe(charlieSubID)
	if _, err := alice.InviteToChannel(ctx, aliceSrv.ServerID, ch.ChannelID, aliceLeaf1Pub, charlieLeafPub); err != nil {
		t.Fatalf("invite charlie: %v", err)
	}
	waitForEvent(t, charlieEv, leaf.EventChannelInvited, "")
	if _, err := charlie.SendMessage(ctx, charlieSrv.ServerID, ch.ChannelID, charlieLeafPub, nil, "hi from charlie"); err != nil {
		t.Fatalf("charlie send after invite: %v", err)
	}

	if err := alice.DeleteChannel(ctx, aliceSrv.ServerID, ch.ChannelID, bobLeaf1Pub); err == nil {
		t.Fatalf("non-owner delete should fail")
	}
	bobSubID, bobEv := bob.Bus().Subscribe()
	defer bob.Bus().Unsubscribe(bobSubID)
	if err := alice.DeleteChannel(ctx, aliceSrv.ServerID, ch.ChannelID, aliceLeaf1Pub); err != nil {
		t.Fatalf("owner delete: %v", err)
	}
	waitForEvent(t, bobEv, leaf.EventChannelDeleted, "")
	chIDHex := hex.EncodeToString(ch.ChannelID[:])
	if list, _ := alice.ListChannels(ctx, aliceSrv.ServerID); len(list) != 0 {
		t.Fatalf("expected channel deleted locally on owner, got %+v for %s", list, chIDHex)
	}
}
