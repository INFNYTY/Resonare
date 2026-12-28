package leaf

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func TestLANBeaconContainsNoIdentityOrChannelData(t *testing.T) {
	instID := [16]byte{1, 2, 3, 4}
	raw, err := EncodeLANBeacon(instID, 8080, 123456)
	if err != nil {
		t.Fatalf("encode beacon: %v", err)
	}
	if len(raw) > 96 {
		t.Fatalf("beacon unexpectedly large: %d bytes", len(raw))
	}
	decoded, err := DecodeLANBeacon(raw)
	if err != nil {
		t.Fatalf("decode beacon: %v", err)
	}
	if decoded.InstanceID != instID || decoded.APIPort != 8080 || decoded.Magic != LANBeaconMagic {
		t.Fatalf("unexpected beacon: %+v", decoded)
	}
	if bytes.Contains(raw, []byte("secret-channel")) || bytes.Contains(raw, []byte("alice")) {
		t.Fatal("beacon leaked sensitive data")
	}
}

func TestLANPairingAndRootAnchoredSync(t *testing.T) {
	ctx := context.Background()
	keyA, _ := crypto.RandomBytes(crypto.AEADKeySize)
	keyB, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svcA, err := Open(ctx, Config{DataDir: t.TempDir(), MasterKey: keyA})
	if err != nil {
		t.Fatalf("open svcA: %v", err)
	}
	defer svcA.Close()
	svcB, err := Open(ctx, Config{DataDir: t.TempDir(), MasterKey: keyB})
	if err != nil {
		t.Fatalf("open svcB: %v", err)
	}
	defer svcB.Close()

	tsA := httptest.NewServer(svcA.Handler())
	defer tsA.Close()
	tsB := httptest.NewServer(svcB.Handler())
	defer tsB.Close()

	sharedRoot, _ := svcA.CreateRoot(ctx, "Shared")
	sharedPub, _ := hex.DecodeString(sharedRoot.RootPub)
	sharedPriv, _ := svcA.ExportRootPriv(ctx, sharedPub)
	if _, err := svcB.ImportRoot(ctx, sharedPub, sharedPriv, "Shared"); err != nil {
		t.Fatalf("import shared root on B: %v", err)
	}

	privateRoot, _ := svcA.CreateRoot(ctx, "PrivateOnlyA")
	privatePub, _ := hex.DecodeString(privateRoot.RootPub)
	privLeaf, _ := svcA.CreateLeaf(ctx, privatePub, "priv", "PrivLeaf")
	privLeafPub, _ := hex.DecodeString(privLeaf.LeafPub)

	sharedLeaf, _ := svcA.CreateLeaf(ctx, sharedPub, "main", "Aria")
	sharedLeafPub, _ := hex.DecodeString(sharedLeaf.LeafPub)
	_, sharedLeafPriv, _ := svcA.loadLeafPriv(ctx, sharedLeafPub)

	srvPub, _, _ := crypto.GenerateSigningKeypair()
	serverID := hex.EncodeToString(srvPub)
	_ = svcA.store.upsertServer(ctx, ServerRow{ServerID: serverID, ServerPub: srvPub, HostServer: "lan.local", WSURL: "ws://127.0.0.1:1/ws", RootPub: sharedPub, CreatedMs: 1})
	chID := [16]byte{0x44, 0x55}
	_ = svcA.store.upsertChannel(ctx, ChannelRow{ServerID: serverID, ChannelID: chID, HostServer: "lan.local", Slug: "shared-room", Kind: protocol.ChannelKindPublic, Title: "Shared", LeafPub: sharedLeafPub, LastSeq: 1})
	msgObj, _ := protocol.SealSigned(protocol.SignKindChannelMessage, sharedLeafPriv, protocol.ChannelMessagePayload{
		MessageID: [16]byte{0x91},
		ChannelID: chID,
		Text:      "synced over lan",
		SentAtMs:  1000,
	})
	_, _, _ = svcA.persistDelta(ctx, serverID, protocol.DeltaFrame{ChannelID: chID, ChannelSeq: 1, ServerTimeMs: 1000, Object: msgObj})

	_ = svcA.store.upsertServer(ctx, ServerRow{ServerID: "priv-srv", ServerPub: srvPub, HostServer: "priv.local", WSURL: "ws://127.0.0.1:2/ws", RootPub: privatePub, CreatedMs: 1})
	_ = svcA.store.upsertChannel(ctx, ChannelRow{ServerID: "priv-srv", ChannelID: [16]byte{0x99}, HostServer: "priv.local", Slug: "secret", Kind: protocol.ChannelKindPublic, Title: "Secret", LeafPub: privLeafPub, LastSeq: 1})

	sess, err := svcA.StartLANPairing(ctx)
	if err != nil {
		t.Fatalf("start pairing: %v", err)
	}
	if _, err := svcB.CompleteLANPairing(ctx, tsA.URL, "WRONG1", sess.Nonce, sess.InstanceID, tsB.URL, "DeviceA"); err == nil {
		t.Fatal("expected wrong pairing code to fail")
	}
	peerView, err := svcB.CompleteLANPairing(ctx, tsA.URL, sess.Code, sess.Nonce, sess.InstanceID, tsB.URL, "DeviceA")
	if err != nil {
		t.Fatalf("complete pairing: %v", err)
	}

	syncRes, err := svcB.SyncWithLANPeer(ctx, peerView.PeerID)
	if err != nil {
		t.Fatalf("sync with peer: %v", err)
	}
	if syncRes.MatchedRoots != 1 || syncRes.Leaves != 1 || syncRes.Channels != 1 || syncRes.Messages != 1 {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}
	msgs, _ := svcB.ListMessages(ctx, serverID, chID)
	if len(msgs) != 1 || msgs[0].Text != "synced over lan" {
		t.Fatalf("unexpected synced messages on B: %+v", msgs)
	}
	leavesB, _ := svcB.ListLeaves(ctx)
	if len(leavesB) != 1 || leavesB[0].LeafPub != sharedLeaf.LeafPub {
		t.Fatalf("unshared root leaf leaked to B: %+v", leavesB)
	}
	syncAgain, err := svcB.SyncWithLANPeer(ctx, peerView.PeerID)
	if err != nil || syncAgain.Messages != 0 {
		t.Fatalf("expected idempotent re-sync with 0 new messages, got %+v (%v)", syncAgain, err)
	}
}

func TestMultiUserAuthAndRootScoping(t *testing.T) {
	ctx := context.Background()
	key, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := Open(ctx, Config{DataDir: t.TempDir(), MasterKey: key})
	if err != nil {
		t.Fatalf("open svc: %v", err)
	}
	defer svc.Close()

	ts := httptest.NewServer(svc.Handler())
	defer ts.Close()

	rootA, _ := svc.CreateRoot(ctx, "RootA")
	rootB, _ := svc.CreateRoot(ctx, "RootB")

	resp, err := http.Get(ts.URL + PathAPIRoots)
	if err != nil {
		t.Fatalf("get roots open mode: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected open default mode 200, got %d", resp.StatusCode)
	}

	adminSess, err := svc.SetupAdminUser(ctx, "admin", "admin-pass")
	if err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	if err := svc.CreateLocalUser(ctx, "guest", "guest-pass", LocalRoleUser, []string{rootA.RootPub}); err != nil {
		t.Fatalf("create guest: %v", err)
	}

	resp, _ = http.Get(ts.URL + PathAPIRoots)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when auth enabled without token, got %d", resp.StatusCode)
	}

	guestSess, err := svc.LoginLocalUser(ctx, "guest", "guest-pass")
	if err != nil {
		t.Fatalf("login guest: %v", err)
	}
	req, _ := http.NewRequest(http.MethodGet, ts.URL+PathAPIRoots, nil)
	req.Header.Set("Authorization", "Bearer "+guestSess.Token)
	resp, _ = http.DefaultClient.Do(req)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	var guestRoots []RootView
	_ = json.Unmarshal(body, &guestRoots)
	if len(guestRoots) != 1 || guestRoots[0].RootPub != rootA.RootPub || guestRoots[0].RootPub == rootB.RootPub {
		t.Fatalf("expected guest to see only rootA, got %+v", guestRoots)
	}

	reqAdmin, _ := http.NewRequest(http.MethodGet, ts.URL+PathAPIRoots, nil)
	reqAdmin.Header.Set("Authorization", "Bearer "+adminSess.Token)
	respAdmin, _ := http.DefaultClient.Do(reqAdmin)
	bodyAdmin, _ := io.ReadAll(respAdmin.Body)
	_ = respAdmin.Body.Close()
	var adminRoots []RootView
	_ = json.Unmarshal(bodyAdmin, &adminRoots)
	if len(adminRoots) != 2 {
		t.Fatalf("expected admin to see 2 roots, got %+v", adminRoots)
	}

	_ = svc.LogoutToken(ctx, guestSess.Token)
	reqAfter, _ := http.NewRequest(http.MethodGet, ts.URL+PathAPIRoots, nil)
	reqAfter.Header.Set("Authorization", "Bearer "+guestSess.Token)
	respAfter, _ := http.DefaultClient.Do(reqAfter)
	_ = respAfter.Body.Close()
	if respAfter.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", respAfter.StatusCode)
	}
}