package integration

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func TestMultiUserStationServerSameRelayIsolation(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	clock := func() time.Time { return now }

	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	localMedia, err := media.NewLocalStore(filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatalf("local media: %v", err)
	}
	srvPub, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	srv, err := server.New(server.Config{
		HostServer:    "multiroot.local",
		ServerPrivKey: srvPriv,
		MasterKey:     masterKey,
		Store:         st,
		MediaStore:    localMedia,
		MediaMode:     "local",
		Clock:         clock,
		SweepInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close()

	srvTS := httptest.NewServer(srv.Handler())
	defer srvTS.Close()
	wsURL := "ws" + strings.TrimPrefix(srvTS.URL, "http") + server.PathWS

	invite1, _, err := srv.CreateInvite(ctx, 1, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite 1: %v", err)
	}
	invite2, _, err := srv.CreateInvite(ctx, 1, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite 2: %v", err)
	}
	invite3, _, err := srv.CreateInvite(ctx, 1, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite 3: %v", err)
	}

	leafKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKey, Clock: clock})
	if err != nil {
		t.Fatalf("open station: %v", err)
	}
	defer svc.Close()

	rootA, err := svc.CreateRoot(ctx, "RootA")
	if err != nil {
		t.Fatalf("create rootA: %v", err)
	}
	rpA, _ := hex.DecodeString(rootA.RootPub)
	leafA, err := svc.CreateLeaf(ctx, rpA, "mainA", "Alice")
	if err != nil {
		t.Fatalf("create leafA: %v", err)
	}
	lpA, _ := hex.DecodeString(leafA.LeafPub)

	rootB, err := svc.CreateRoot(ctx, "RootB")
	if err != nil {
		t.Fatalf("create rootB: %v", err)
	}
	rpB, _ := hex.DecodeString(rootB.RootPub)
	leafB, err := svc.CreateLeaf(ctx, rpB, "mainB", "Bob")
	if err != nil {
		t.Fatalf("create leafB: %v", err)
	}
	lpB, _ := hex.DecodeString(leafB.LeafPub)

	srvA, err := svc.ConnectWithInvite(ctx, rpA, invite1, wsURL)
	if err != nil {
		t.Fatalf("connect rootA: %v", err)
	}
	wantBaseID := hex.EncodeToString(srvPub)
	if srvA.ServerID != wantBaseID {
		t.Fatalf("expected srvA ID %s, got %s", wantBaseID, srvA.ServerID)
	}

	srvB, err := svc.ConnectWithInvite(ctx, rpB, invite2, wsURL)
	if err != nil {
		t.Fatalf("connect rootB: %v", err)
	}
	if srvB.ServerID == srvA.ServerID {
		t.Fatalf("expected distinct serverIDs for rootA and rootB, both got %s", srvB.ServerID)
	}
	if strings.Contains(srvB.ServerID, ":") {
		t.Fatalf("serverID must not contain colon: %s", srvB.ServerID)
	}
	if !srvA.Connected || !srvB.Connected {
		t.Fatalf("expected both bindings connected: A=%v B=%v", srvA.Connected, srvB.Connected)
	}

	srvBAgain, err := svc.ConnectWithInvite(ctx, rpB, invite3, wsURL)
	if err != nil {
		t.Fatalf("reconnect rootB with invite3: %v", err)
	}
	if srvBAgain.ServerID != srvB.ServerID {
		t.Fatalf("expected idempotent srvB ID %s, got %s", srvB.ServerID, srvBAgain.ServerID)
	}

	if _, err := svc.RegisterLeafOnServer(ctx, srvA.ServerID, lpA); err != nil {
		t.Fatalf("register leafA: %v", err)
	}
	if _, err := svc.RegisterLeafOnServer(ctx, srvB.ServerID, lpB); err != nil {
		t.Fatalf("register leafB: %v", err)
	}

	chInfo, err := svc.CreateChannel(ctx, srvA.ServerID, lpA, "shared.lobby", protocol.ChannelKindPublic, "Shared Lobby")
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := svc.JoinChannel(ctx, srvB.ServerID, lpB, chInfo, ""); err != nil {
		t.Fatalf("join channel as rootB: %v", err)
	}
	if _, err := svc.SendMessage(ctx, srvA.ServerID, chInfo.ChannelID, lpA, nil, "hello from rootA"); err != nil {
		t.Fatalf("send message: %v", err)
	}
	if _, _, err := svc.SyncChannel(ctx, srvB.ServerID, chInfo.ChannelID); err != nil {
		t.Fatalf("sync channel as rootB: %v", err)
	}
	msgsB, err := svc.ListMessages(ctx, srvB.ServerID, chInfo.ChannelID)
	if err != nil {
		t.Fatalf("list messages as rootB: %v", err)
	}
	found := false
	for _, m := range msgsB {
		if m.Text == "hello from rootA" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected rootB to receive message from rootA, got %+v", msgsB)
	}

	if _, err := svc.SetupAdminUser(ctx, "owner", "OwnerPass123!"); err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	if err := svc.CreateLocalUser(ctx, "guest", "GuestPass123!", leaf.LocalRoleUser, []string{rootB.RootPub}); err != nil {
		t.Fatalf("create guest: %v", err)
	}
	guestSess, err := svc.LoginLocalUser(ctx, "guest", "GuestPass123!")
	if err != nil {
		t.Fatalf("login guest: %v", err)
	}

	apiTS := httptest.NewServer(svc.Handler())
	defer apiTS.Close()

	doGet := func(path string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, apiTS.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+guestSess.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return resp
	}

	srvsResp := doGet(leaf.PathAPIServers)
	defer func() { _ = srvsResp.Body.Close() }()
	if srvsResp.StatusCode != http.StatusOK {
		t.Fatalf("guest GET /api/servers status %d", srvsResp.StatusCode)
	}
	var guestSrvs []leaf.ServerView
	if err := json.NewDecoder(srvsResp.Body).Decode(&guestSrvs); err != nil {
		t.Fatalf("decode servers: %v", err)
	}
	if len(guestSrvs) != 1 || guestSrvs[0].ServerID != srvB.ServerID {
		t.Fatalf("expected guest to see only srvB %s, got %+v", srvB.ServerID, guestSrvs)
	}

	forbiddenResp := doGet(leaf.PathAPIChannels + "?serverId=" + srvA.ServerID)
	_ = forbiddenResp.Body.Close()
	if forbiddenResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for guest querying srvA channels, got %d", forbiddenResp.StatusCode)
	}

	chsResp := doGet(leaf.PathAPIChannels)
	defer func() { _ = chsResp.Body.Close() }()
	if chsResp.StatusCode != http.StatusOK {
		t.Fatalf("guest GET /api/channels status %d", chsResp.StatusCode)
	}
	var guestChs []leaf.ChannelView
	if err := json.NewDecoder(chsResp.Body).Decode(&guestChs); err != nil {
		t.Fatalf("decode channels: %v", err)
	}
	if len(guestChs) != 1 || guestChs[0].ServerID != srvB.ServerID {
		t.Fatalf("expected guest to see only srvB channel binding, got %+v", guestChs)
	}

	backupBytes, err := svc.ExportEncryptedBackup(ctx, "BackupPass123!", rpB)
	if err != nil {
		t.Fatalf("export rootB backup: %v", err)
	}

	invite4, _, err := srv.CreateInvite(ctx, 1, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite 4: %v", err)
	}
	key2, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc2, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: key2, Clock: clock})
	if err != nil {
		t.Fatalf("open station 2: %v", err)
	}
	defer svc2.Close()

	rootA2, err := svc2.CreateRoot(ctx, "RootA2")
	if err != nil {
		t.Fatalf("create rootA2: %v", err)
	}
	rpA2, _ := hex.DecodeString(rootA2.RootPub)
	srvA2, err := svc2.ConnectWithInvite(ctx, rpA2, invite4, wsURL)
	if err != nil {
		t.Fatalf("connect rootA2: %v", err)
	}
	if srvA2.ServerID != wantBaseID {
		t.Fatalf("expected srvA2 ID %s, got %s", wantBaseID, srvA2.ServerID)
	}

	if _, err := svc2.ImportEncryptedBackup(ctx, backupBytes, "BackupPass123!"); err != nil {
		t.Fatalf("import rootB backup: %v", err)
	}
	allSrvs2, err := svc2.ListServers(ctx)
	if err != nil {
		t.Fatalf("list servers on station 2: %v", err)
	}
	if len(allSrvs2) != 2 {
		t.Fatalf("expected 2 coexisting server bindings after backup import, got %+v", allSrvs2)
	}
	hasA2, hasB2 := false, false
	for _, sv := range allSrvs2 {
		if sv.ServerID == wantBaseID && sv.RootPub == rootA2.RootPub {
			hasA2 = true
		}
		if sv.ServerID != wantBaseID && sv.RootPub == rootB.RootPub && !strings.Contains(sv.ServerID, ":") {
			hasB2 = true
		}
	}
	if !hasA2 || !hasB2 {
		t.Fatalf("expected both rootA2 and rootB bindings intact, got %+v", allSrvs2)
	}
}

func TestBroadcastOwnershipAndUnsubscribe(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	clock := func() time.Time { return now }

	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	localMedia, err := media.NewLocalStore(filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatalf("local media: %v", err)
	}
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	srv, err := server.New(server.Config{
		HostServer:    "bc.local",
		ServerPrivKey: srvPriv,
		MasterKey:     masterKey,
		Store:         st,
		MediaStore:    localMedia,
		MediaMode:     "local",
		Clock:         clock,
		SweepInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close()

	srvTS := httptest.NewServer(srv.Handler())
	defer srvTS.Close()
	wsURL := "ws" + strings.TrimPrefix(srvTS.URL, "http") + server.PathWS
	invite, _, err := srv.CreateInvite(ctx, 5, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}

	openNode := func(name string) (*leaf.Service, []byte, leaf.ServerView) {
		k, _ := crypto.RandomBytes(crypto.AEADKeySize)
		svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: k, Clock: clock})
		if err != nil {
			t.Fatalf("open leaf: %v", err)
		}
		rt, _ := svc.CreateRoot(ctx, name)
		rp, _ := hex.DecodeString(rt.RootPub)
		lf, _ := svc.CreateLeaf(ctx, rp, "main", name)
		lp, _ := hex.DecodeString(lf.LeafPub)
		sv, err := svc.ConnectWithInvite(ctx, rp, invite, wsURL)
		if err != nil {
			t.Fatalf("connect: %v", err)
		}
		if _, err := svc.RegisterLeafOnServer(ctx, sv.ServerID, lp); err != nil {
			t.Fatalf("register leaf: %v", err)
		}
		return svc, lp, sv
	}

	alice, aliceLeaf, aliceSrv := openNode("Alice")
	defer alice.Close()
	bob, bobLeaf, bobSrv := openNode("Bob")
	defer bob.Close()

	bc, err := alice.CreateChannel(ctx, aliceSrv.ServerID, aliceLeaf, "", protocol.ChannelKindPersonal, "Alice Radio")
	if err != nil {
		t.Fatalf("create personal broadcast: %v", err)
	}
	aliceHex := hex.EncodeToString(aliceLeaf)
	bobHex := hex.EncodeToString(bobLeaf)
	if hex.EncodeToString(bc.OwnerLeaf) != aliceHex {
		t.Fatalf("expected create ownerLeaf %s, got %x", aliceHex, bc.OwnerLeaf)
	}

	aliceChs, err := alice.ListChannels(ctx, aliceSrv.ServerID)
	if err != nil || len(aliceChs) != 1 || aliceChs[0].OwnerLeaf != aliceHex {
		t.Fatalf("expected alice channel ownerLeaf %s, got %+v err=%v", aliceHex, aliceChs, err)
	}

	resolved, err := bob.ResolveChannel(ctx, bobSrv.ServerID, "#"+bc.Slug+"@"+bc.HostServer, "")
	if err != nil {
		t.Fatalf("bob resolve broadcast: %v", err)
	}
	if hex.EncodeToString(resolved.OwnerLeaf) != aliceHex {
		t.Fatalf("expected resolved ownerLeaf %s, got %x", aliceHex, resolved.OwnerLeaf)
	}
	if _, err := bob.JoinChannel(ctx, bobSrv.ServerID, bobLeaf, resolved, ""); err != nil {
		t.Fatalf("bob join broadcast: %v", err)
	}
	bobChs, err := bob.ListChannels(ctx, bobSrv.ServerID)
	if err != nil || len(bobChs) != 1 {
		t.Fatalf("expected bob to have 1 broadcast, got %+v err=%v", bobChs, err)
	}
	if bobChs[0].OwnerLeaf != aliceHex || bobChs[0].LeafPub != bobHex {
		t.Fatalf("expected bob ownerLeaf=%s leafPub=%s, got %+v", aliceHex, bobHex, bobChs[0])
	}

	if err := bob.LeaveChannel(ctx, bobSrv.ServerID, bc.ChannelID, bobLeaf); err != nil {
		t.Fatalf("bob unsubscribe broadcast: %v", err)
	}
	afterBob, err := bob.ListChannels(ctx, bobSrv.ServerID)
	if err != nil || len(afterBob) != 0 {
		t.Fatalf("expected bob broadcast list empty after unsubscribe, got %+v err=%v", afterBob, err)
	}

	if err := alice.LeaveChannel(ctx, aliceSrv.ServerID, bc.ChannelID, aliceLeaf); err == nil {
		t.Fatalf("expected owner leaving own broadcast to fail")
	}
}
