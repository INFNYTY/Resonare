package integration

import (
	"bytes"
	"context"
	"encoding/base64"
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

func TestAuditSecurityInvariants(t *testing.T) {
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
		HostServer:    "audit.local",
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
	invite, _, err := srv.CreateInvite(ctx, 10, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}

	openLeaf := func(name string) (*leaf.Service, []byte, []byte, leaf.ServerView) {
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
		if sv.HostServer != "audit.local" {
			t.Fatalf("expected HostServer audit.local, got %q", sv.HostServer)
		}
		if _, err := svc.RegisterLeafOnServer(ctx, sv.ServerID, lp); err != nil {
			t.Fatalf("register leaf: %v", err)
		}
		return svc, rp, lp, sv
	}

	alice, aliceRoot, aliceLeaf, aliceSrv := openLeaf("Alice")
	defer alice.Close()
	bob, _, bobLeaf, bobSrv := openLeaf("Bob")
	defer bob.Close()
	eve, _, eveLeaf, eveSrv := openLeaf("Eve")
	defer eve.Close()

	cosigned, err := alice.RegisterLeafOnServer(ctx, aliceSrv.ServerID, aliceLeaf)
	if err != nil {
		t.Fatalf("re-register leaf: %v", err)
	}
	if bytes.Contains(cosigned.Inner.Payload, aliceRoot) {
		t.Fatal("security breach: RootPub leaked in cosigned LeafIdentityPayload")
	}

	ch, err := alice.CreateChannel(ctx, aliceSrv.ServerID, aliceLeaf, "sec-room", protocol.ChannelKindPublic, "Sec")
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := bob.JoinChannel(ctx, bobSrv.ServerID, bobLeaf, ch, ""); err != nil {
		t.Fatalf("bob join: %v", err)
	}
	if _, err := eve.JoinChannel(ctx, eveSrv.ServerID, eveLeaf, ch, ""); err != nil {
		t.Fatalf("eve join: %v", err)
	}
	if err := alice.SetChannelRole(ctx, aliceSrv.ServerID, ch.ChannelID, aliceLeaf, bobLeaf, protocol.MemberRoleAdmin); err != nil {
		t.Fatalf("promote bob: %v", err)
	}
	if err := bob.BanLeaf(ctx, bobSrv.ServerID, ch.ChannelID, bobLeaf, aliceLeaf); err == nil {
		t.Fatal("admin must not be able to ban owner leaf")
	}

	dmRes, err := alice.RequestDM(ctx, aliceSrv.ServerID, aliceLeaf, bobLeaf, mustAgreePub(t, bob, bobLeaf))
	if err != nil {
		t.Fatalf("request dm: %v", err)
	}
	if _, err := eve.JoinChannel(ctx, eveSrv.ServerID, eveLeaf, protocol.ChannelInfo{
		ChannelID: dmRes.ChannelID,
		Kind:      protocol.ChannelKindDM,
		Slug:      "dm." + hex.EncodeToString(dmRes.ChannelID[:]),
	}, ""); err == nil {
		t.Fatal("third party must not be able to join DM channel")
	}

	if err := bob.AcceptDM(ctx, bobSrv.ServerID, dmRes.ChannelID, bobLeaf, aliceLeaf, mustAgreePub(t, alice, aliceLeaf)); err != nil {
		t.Fatalf("accept dm: %v", err)
	}
	attData := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, []byte("dm-img-bytes")...)
	upRes, fileKey, err := alice.UploadEncryptedMedia(ctx, aliceSrv.ServerID, dmRes.ChannelID, aliceLeaf, attData)
	if err != nil {
		t.Fatalf("dm upload encrypted media: %v", err)
	}
	dmMsg, err := alice.SendDMMessageWithOptions(ctx, aliceSrv.ServerID, dmRes.ChannelID, aliceLeaf, "secret photo", nil, []leaf.DMAttachmentRef{
		{ObjectID: hex.EncodeToString(upRes.ObjectID[:]), FileKey: hex.EncodeToString(fileKey), ContentType: "image/png"},
	}, false)
	if err != nil {
		t.Fatalf("dm send with attachment: %v", err)
	}
	_, _, err = bob.SyncChannel(ctx, bobSrv.ServerID, dmRes.ChannelID)
	if err != nil {
		t.Fatalf("bob sync dm: %v", err)
	}
	bobMsgs, err := bob.ListMessages(ctx, bobSrv.ServerID, dmRes.ChannelID)
	if err != nil || len(bobMsgs) != 1 || bobMsgs[0].Text != "secret photo" || len(bobMsgs[0].AttachmentIDs) != 1 {
		t.Fatalf("expected decrypted DM with attachment, got %+v (%v)", bobMsgs, err)
	}

	bobTS := httptest.NewServer(bob.Handler())
	defer bobTS.Close()
	dlReq, _ := http.NewRequest(http.MethodGet, bobTS.URL+leaf.PathAPIMediaDownload+"?serverId="+bobSrv.ServerID+"&channelId="+hex.EncodeToString(dmRes.ChannelID[:])+"&objectId="+bobMsgs[0].AttachmentIDs[0]+"&viewerLeaf="+hex.EncodeToString(bobLeaf), nil)
	dlResp, err := http.DefaultClient.Do(dlReq)
	if err != nil {
		t.Fatalf("bob dm media download: %v", err)
	}
	defer func() { _ = dlResp.Body.Close() }()
	if dlResp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("expected CSP sandbox header on /api/media/download")
	}
	if dlResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 downloading DM attachment via dm_media_keys, got %d", dlResp.StatusCode)
	}

	if err := bob.DestroyDM(ctx, bobSrv.ServerID, dmRes.ChannelID, bobLeaf); err != nil {
		t.Fatalf("destroy dm: %v", err)
	}
	_, _, _ = bob.SyncChannel(ctx, bobSrv.ServerID, dmRes.ChannelID)
	afterDestroy, _ := bob.ListMessages(ctx, bobSrv.ServerID, dmRes.ChannelID)
	if len(afterDestroy) > 0 && afterDestroy[0].Text != "" {
		t.Fatalf("destroyed DM text must be wiped and not resurrected, got %+v", afterDestroy[0])
	}
	_ = dmMsg

	aliceTS := httptest.NewServer(alice.Handler())
	defer aliceTS.Close()
	csrfReq, _ := http.NewRequest(http.MethodPost, aliceTS.URL+leaf.PathAPIRoots, strings.NewReader(`{"label":"evil"}`))
	csrfReq.Header.Set("Content-Type", "application/json")
	csrfReq.Header.Set("Origin", "https://evil.example")
	csrfResp, err := http.DefaultClient.Do(csrfReq)
	if err != nil {
		t.Fatalf("csrf req: %v", err)
	}
	_ = csrfResp.Body.Close()
	if csrfResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", csrfResp.StatusCode)
	}

	adminSess, err := alice.SetupAdminUser(ctx, "admin", "pw123")
	if err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	if err := alice.CreateLocalUser(ctx, "limited", "pw123", leaf.LocalRoleUser, []string{}); err != nil {
		t.Fatalf("create limited user: %v", err)
	}
	limSess, err := alice.LoginLocalUser(ctx, "limited", "pw123")
	if err != nil {
		t.Fatalf("login limited: %v", err)
	}
	bakReq, _ := http.NewRequest(http.MethodPost, aliceTS.URL+leaf.PathAPIExportBackup, strings.NewReader(`{"passphrase":"p","rootPub":""}`))
	bakReq.Header.Set("Content-Type", "application/json")
	bakReq.Header.Set("Authorization", "Bearer "+limSess.Token)
	bakResp, err := http.DefaultClient.Do(bakReq)
	if err != nil {
		t.Fatalf("limited backup req: %v", err)
	}
	_ = bakResp.Body.Close()
	if bakResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin full backup export, got %d", bakResp.StatusCode)
	}

	rootsReq, _ := http.NewRequest(http.MethodGet, aliceTS.URL+leaf.PathAPIRoots, nil)
	rootsReq.Header.Set("Authorization", "Bearer "+limSess.Token)
	rootsResp, err := http.DefaultClient.Do(rootsReq)
	if err != nil {
		t.Fatalf("limited roots req: %v", err)
	}
	var limRoots []leaf.RootView
	_ = json.NewDecoder(rootsResp.Body).Decode(&limRoots)
	_ = rootsResp.Body.Close()
	if len(limRoots) != 0 {
		t.Fatalf("expected 0 roots for user with empty allowedRoots, got %d", len(limRoots))
	}
	_ = adminSess

	pngBytes := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, []byte("stk")...)
	stk, err := alice.ImportSticker(ctx, "image/png", pngBytes, 64, 64, "hi")
	if err != nil {
		t.Fatalf("import sticker: %v", err)
	}
	stkReq, _ := http.NewRequest(http.MethodGet, aliceTS.URL+leaf.PathAPIStickersBlob+"?sha256="+stk.SHA256, nil)
	stkReq.Header.Set("Authorization", "Bearer "+adminSess.Token)
	stkResp, err := http.DefaultClient.Do(stkReq)
	if err != nil {
		t.Fatalf("sticker blob req: %v", err)
	}
	_ = stkResp.Body.Close()
	if stkResp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("expected CSP sandbox header on /api/stickers/blob")
	}

	if _, err := alice.ImportSticker(ctx, "text/html", []byte("<script>alert(1)</script>"), 64, 64, "xss"); err == nil {
		t.Fatal("expected HTML sticker import to be rejected")
	}
	_ = base64.StdEncoding.EncodeToString(pngBytes)
}

func mustAgreePub(t *testing.T, svc *leaf.Service, leafPub []byte) []byte {
	t.Helper()
	leaves, err := svc.ListLeaves(context.Background())
	if err != nil {
		t.Fatalf("list leaves: %v", err)
	}
	target := hex.EncodeToString(leafPub)
	for _, l := range leaves {
		if l.LeafPub == target {
			raw, _ := hex.DecodeString(l.AgreementPub)
			return raw
		}
	}
	t.Fatalf("leaf agree pub not found")
	return nil
}

func TestE2ERegressionFixes(t *testing.T) {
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
		HostServer:    "e2e.local",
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
	invite, _, err := srv.CreateInvite(ctx, 10, time.Hour, wsURL)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}

	openLeaf := func(name string) (*leaf.Service, []byte, []byte, leaf.ServerView) {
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
		return svc, rp, lp, sv
	}

	alice, aliceRoot, aliceLeaf, aliceSrv := openLeaf("Alice")
	defer alice.Close()
	bob, _, bobLeaf, bobSrv := openLeaf("Bob")
	defer bob.Close()

	privCh, err := alice.CreateChannel(ctx, aliceSrv.ServerID, aliceLeaf, "", protocol.ChannelKindPrivate, "Secret Lounge")
	if err != nil {
		t.Fatalf("create private channel: %v", err)
	}
	if _, err := bob.ResolveChannel(ctx, bobSrv.ServerID, "#"+privCh.Slug, "wrong-token"); err == nil {
		t.Fatal("expected wrong token to fail")
	}
	r1, err := bob.ResolveChannel(ctx, bobSrv.ServerID, "#"+privCh.Slug, privCh.JoinToken)
	if err != nil || r1.ChannelID != privCh.ChannelID {
		t.Fatalf("resolve #slug + token failed: %+v (%v)", r1, err)
	}
	r2, err := bob.ResolveChannel(ctx, bobSrv.ServerID, privCh.Slug, privCh.JoinToken)
	if err != nil || r2.ChannelID != privCh.ChannelID {
		t.Fatalf("resolve bare slug + token failed: %+v (%v)", r2, err)
	}
	fullLink := (protocol.ChannelAddress{
		Slug:       privCh.Slug,
		HostServer: privCh.HostServer,
		Token:      privCh.JoinToken,
		Private:    true,
	}).String()
	r3, err := bob.ResolveChannel(ctx, bobSrv.ServerID, fullLink, "")
	if err != nil || r3.ChannelID != privCh.ChannelID {
		t.Fatalf("resolve rson link failed: %+v (%v)", r3, err)
	}

	pubCh, err := alice.CreateChannel(ctx, aliceSrv.ServerID, aliceLeaf, "tea.room", protocol.ChannelKindPublic, "Tea Room")
	if err != nil {
		t.Fatalf("create public channel: %v", err)
	}
	echoView, err := alice.CreateLeaf(ctx, aliceRoot, "work", "Echo")
	if err != nil {
		t.Fatalf("create echo leaf: %v", err)
	}
	echoLeaf, _ := hex.DecodeString(echoView.LeafPub)
	if _, err := alice.RegisterLeafOnServer(ctx, aliceSrv.ServerID, echoLeaf); err != nil {
		t.Fatalf("register echo: %v", err)
	}
	if _, err := alice.JoinChannel(ctx, aliceSrv.ServerID, echoLeaf, pubCh, ""); err != nil {
		t.Fatalf("echo join tea room: %v", err)
	}
	aliceChs, err := alice.ListChannels(ctx, aliceSrv.ServerID)
	if err != nil {
		t.Fatalf("list channels: %v", err)
	}
	var teaLeaf string
	for _, c := range aliceChs {
		if c.ChannelID == hex.EncodeToString(pubCh.ChannelID[:]) {
			teaLeaf = c.LeafPub
		}
	}
	if teaLeaf != hex.EncodeToString(aliceLeaf) {
		t.Fatalf("expected channel bound leaf to stay owner Alice %x, got %s", aliceLeaf, teaLeaf)
	}

	if _, err := bob.JoinChannel(ctx, bobSrv.ServerID, bobLeaf, pubCh, ""); err != nil {
		t.Fatalf("bob join tea room: %v", err)
	}
	if _, _, err := bob.SyncChannel(ctx, bobSrv.ServerID, pubCh.ChannelID); err != nil {
		t.Fatalf("bob sync tea room: %v", err)
	}
	members := bob.ListChannelMembers(bobSrv.ServerID, pubCh.ChannelID)
	foundAlice := false
	foundEcho := false
	for _, m := range members {
		if m.LeafPub == hex.EncodeToString(aliceLeaf) && m.DisplayName == "Alice" {
			foundAlice = true
		}
		if m.LeafPub == hex.EncodeToString(echoLeaf) && m.DisplayName == "Echo" {
			foundEcho = true
		}
	}
	if !foundAlice || !foundEcho {
		t.Fatalf("expected Alice and Echo display names in synced members, got %+v", members)
	}

	bcCh, err := alice.CreateChannel(ctx, aliceSrv.ServerID, aliceLeaf, "", protocol.ChannelKindPersonal, "Alice Radio")
	if err != nil {
		t.Fatalf("create personal broadcast: %v", err)
	}
	if _, err := alice.SendMessageWithOptions(ctx, leaf.SendMessageOptions{
		ServerID:   aliceSrv.ServerID,
		ChannelID:  bcCh.ChannelID,
		SenderLeaf: aliceLeaf,
		Text:       "first broadcast before bob joined",
	}); err != nil {
		t.Fatalf("alice post broadcast: %v", err)
	}
	if _, err := bob.JoinChannel(ctx, bobSrv.ServerID, bobLeaf, bcCh, ""); err != nil {
		t.Fatalf("bob join broadcast: %v", err)
	}
	inserted, _, err := bob.SyncChannel(ctx, bobSrv.ServerID, bcCh.ChannelID)
	if err != nil || inserted != 1 {
		t.Fatalf("expected bob broadcast backfill inserted=1, got %d (%v)", inserted, err)
	}
	bobBcMsgs, err := bob.ListMessages(ctx, bobSrv.ServerID, bcCh.ChannelID)
	if err != nil || len(bobBcMsgs) != 1 || bobBcMsgs[0].Text != "first broadcast before bob joined" {
		t.Fatalf("unexpected bob broadcast msgs: %+v (%v)", bobBcMsgs, err)
	}

	aliceSub, aliceEvs := alice.Bus().Subscribe()
	defer alice.Bus().Unsubscribe(aliceSub)
	dmReq, err := bob.RequestDM(ctx, bobSrv.ServerID, bobLeaf, aliceLeaf, mustAgreePub(t, alice, aliceLeaf))
	if err != nil {
		t.Fatalf("bob request dm: %v", err)
	}
	deadline := time.After(3 * time.Second)
	gotInitName := ""
	for gotInitName == "" {
		select {
		case ev := <-aliceEvs:
			if ev.Type == leaf.EventDMRequest {
				if m, ok := ev.Data.(map[string]any); ok {
					gotInitName, _ = m["initiatorName"].(string)
				}
			}
		case <-deadline:
			t.Fatal("timed out waiting for EventDMRequest with initiatorName")
		}
	}
	if gotInitName != "Bob" {
		t.Fatalf("expected initiatorName Bob, got %q", gotInitName)
	}
	if err := alice.AcceptDM(ctx, aliceSrv.ServerID, dmReq.ChannelID, aliceLeaf, bobLeaf, mustAgreePub(t, bob, bobLeaf)); err != nil {
		t.Fatalf("alice accept dm: %v", err)
	}
	aliceDMs, err := alice.ListDMs(ctx)
	if err != nil || len(aliceDMs) == 0 || aliceDMs[0].PeerName != "Bob" {
		t.Fatalf("expected alice DM PeerName Bob, got %+v (%v)", aliceDMs, err)
	}
}
