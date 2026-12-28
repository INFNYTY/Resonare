package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/media"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
)

func httpJSON(t *testing.T, method, url, bearer string, body any) (int, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal %s %s: %v", method, url, err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do req %s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, out
}

func TestPhase3AdminLeafAPIAndBackupRestore(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatalf("open server sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	mediaStore, err := media.NewLocalStore(filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatalf("open media store: %v", err)
	}
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	const adminToken = "phase3-admin-token"

	srv, err := server.New(server.Config{
		HostServer:    "p3.local",
		ServerPrivKey: srvPriv,
		MasterKey:     masterKey,
		Store:         st,
		MediaStore:    mediaStore,
		MediaMode:     "local",
		AdminToken:    adminToken,
		AdminUI: fstest.MapFS{
			"index.html": {Data: []byte("<html>Resonare Admin</html>")},
		},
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

	status, _ := httpJSON(t, http.MethodPut, srvTS.URL+server.PathAdminAPIPolicy, adminToken, map[string]any{
		"allowDME2EE":           true,
		"requireBotDeclaration": false,
		"allowPublicCreate":     true,
		"bufferRetentionSec":    86400,
	})
	if status != http.StatusOK {
		t.Fatalf("update policy failed: %d", status)
	}

	status, raw := httpJSON(t, http.MethodPost, srvTS.URL+server.PathAdminAPIInvites, adminToken, map[string]any{
		"maxUses":     2,
		"ttlHours":    24,
		"addressHint": wsURL,
	})
	if status != http.StatusCreated {
		t.Fatalf("create invite failed: %d %s", status, string(raw))
	}
	var invResp struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &invResp)

	leafKey1, _ := crypto.RandomBytes(crypto.AEADKeySize)
	leaf1, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKey1})
	if err != nil {
		t.Fatalf("open leaf1: %v", err)
	}
	defer leaf1.Close()
	leafTS1 := httptest.NewServer(leaf1.Handler())
	defer leafTS1.Close()

	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPIRoots, "", map[string]any{"label": "Alice"})
	if status != http.StatusCreated {
		t.Fatalf("create root: %d %s", status, string(raw))
	}
	var rootView leaf.RootView
	_ = json.Unmarshal(raw, &rootView)

	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPILeaves, "", map[string]any{
		"rootPub":     rootView.RootPub,
		"label":       "main",
		"displayName": "Aria",
	})
	if status != http.StatusCreated {
		t.Fatalf("create leaf: %d %s", status, string(raw))
	}
	var lfView leaf.LeafView
	_ = json.Unmarshal(raw, &lfView)

	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPILeaves, "", map[string]any{
		"rootPub":     rootView.RootPub,
		"label":       "alt",
		"displayName": "Echo",
	})
	if status != http.StatusCreated {
		t.Fatalf("create leaf 2: %d %s", status, string(raw))
	}
	var lfView2 leaf.LeafView
	_ = json.Unmarshal(raw, &lfView2)

	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPIServersInvite, "", map[string]any{
		"rootPub":    rootView.RootPub,
		"inviteCode": invResp.Code,
		"wsUrl":      wsURL,
	})
	if status != http.StatusOK {
		t.Fatalf("connect invite: %d %s", status, string(raw))
	}
	var srvView leaf.ServerView
	_ = json.Unmarshal(raw, &srvView)

	for _, pub := range []string{lfView.LeafPub, lfView2.LeafPub} {
		status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPILeavesRegister, "", map[string]any{
			"serverId": srvView.ServerID,
			"leafPub":  pub,
		})
		if status != http.StatusOK {
			t.Fatalf("register leaf: %d %s", status, string(raw))
		}
	}

	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPIChannels, "", map[string]any{
		"serverId": srvView.ServerID,
		"leafPub":  lfView.LeafPub,
		"slug":     "general",
		"kind":     "public",
		"title":    "General",
	})
	if status != http.StatusCreated {
		t.Fatalf("create channel: %d %s", status, string(raw))
	}
	var chResp struct {
		ChannelID string `json:"channelId"`
	}
	_ = json.Unmarshal(raw, &chResp)

	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPIChannelsMsgs, "", map[string]any{
		"serverId":   srvView.ServerID,
		"channelId":  chResp.ChannelID,
		"senderLeaf": lfView.LeafPub,
		"text":       "hello phase3",
	})
	if status != http.StatusCreated {
		t.Fatalf("send msg: %d %s", status, string(raw))
	}

	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPIChannelsCards, "", map[string]any{
		"serverId":     srvView.ServerID,
		"channelId":    chResp.ChannelID,
		"senderLeaf":   lfView.LeafPub,
		"cardType":     "bot.deploy_status.v1",
		"data":         map[string]any{"title": "Build", "version": "0.3.0"},
		"fallbackText": "build 0.3.0",
	})
	if status != http.StatusCreated {
		t.Fatalf("send card: %d %s", status, string(raw))
	}

	mediaPayload := []byte("png-sample-bytes")
	status, raw = httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPIMediaUpload, "", map[string]any{
		"serverId":     srvView.ServerID,
		"channelId":    chResp.ChannelID,
		"uploaderLeaf": lfView.LeafPub,
		"contentType":  "image/png",
		"dataBase64":   base64.StdEncoding.EncodeToString(mediaPayload),
	})
	if status != http.StatusCreated {
		t.Fatalf("upload media: %d %s", status, string(raw))
	}
	var medResp struct {
		ObjectID string `json:"objectId"`
	}
	_ = json.Unmarshal(raw, &medResp)

	dlURL := leafTS1.URL + leaf.PathAPIMediaDownload +
		"?serverId=" + srvView.ServerID +
		"&channelId=" + chResp.ChannelID +
		"&objectId=" + medResp.ObjectID +
		"&viewerLeaf=" + lfView.LeafPub
	status, dlBytes := httpJSON(t, http.MethodGet, dlURL, "", nil)
	if status != http.StatusOK || !bytes.Equal(dlBytes, mediaPayload) {
		t.Fatalf("download media mismatch: status=%d bytes=%q", status, string(dlBytes))
	}

	status, raw = httpJSON(t, http.MethodGet, srvTS.URL+server.PathAdminAPIIdentities, adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("admin identities: %d", status)
	}
	var idsOut struct {
		Roots []struct {
			RootPub string `json:"rootPub"`
			Leaves  []any  `json:"leaves"`
		} `json:"roots"`
	}
	_ = json.Unmarshal(raw, &idsOut)
	if len(idsOut.Roots) != 1 || len(idsOut.Roots[0].Leaves) != 2 {
		t.Fatalf("expected 1 root with 2 leaves, got %+v", idsOut)
	}

	status, backupBytes := httpJSON(t, http.MethodPost, leafTS1.URL+leaf.PathAPIExportBackup, "", map[string]any{
		"passphrase": "backup-password-123",
	})
	if status != http.StatusOK || !bytes.HasPrefix(backupBytes, []byte(leaf.BackupMagic)) {
		t.Fatalf("export backup failed: status=%d len=%d", status, len(backupBytes))
	}

	archURL := leafTS1.URL + leaf.PathAPIExportArchive + "?serverId=" + srvView.ServerID + "&channelId=" + chResp.ChannelID + "&format=md"
	status, mdBytes := httpJSON(t, http.MethodGet, archURL, "", nil)
	if status != http.StatusOK || !strings.Contains(string(mdBytes), "hello phase3") {
		t.Fatalf("export md archive failed: status=%d", status)
	}

	leafKey2, _ := crypto.RandomBytes(crypto.AEADKeySize)
	leaf2, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKey2})
	if err != nil {
		t.Fatalf("open leaf2: %v", err)
	}
	defer leaf2.Close()
	leafTS2 := httptest.NewServer(leaf2.Handler())
	defer leafTS2.Close()

	status, raw = httpJSON(t, http.MethodPost, leafTS2.URL+leaf.PathAPIImportBackup, "", map[string]any{
		"passphrase": "backup-password-123",
		"dataBase64": base64.StdEncoding.EncodeToString(backupBytes),
	})
	if status != http.StatusOK {
		t.Fatalf("import backup failed: %d %s", status, string(raw))
	}
	var sum leaf.BackupImportSummary
	_ = json.Unmarshal(raw, &sum)
	if sum.Roots != 1 || sum.Leaves != 2 || sum.Channels != 1 || sum.Messages != 2 {
		t.Fatalf("unexpected backup restore summary: %+v", sum)
	}

	status, _ = httpJSON(t, http.MethodPost, srvTS.URL+server.PathAdminAPIRootsRevoke, adminToken, map[string]any{
		"rootPub": rootView.RootPub,
	})
	if status != http.StatusOK {
		t.Fatalf("revoke root failed: %d", status)
	}
	deadline := time.Now().Add(2 * time.Second)
	disconnected := false
	for time.Now().Before(deadline) {
		list, _ := leaf1.ListServers(ctx)
		if len(list) == 1 && !list[0].Connected {
			disconnected = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !disconnected {
		t.Fatal("expected active leaf session to disconnect after root revocation")
	}

	status, raw = httpJSON(t, http.MethodGet, srvTS.URL+server.PathAdminAPIAudit, adminToken, nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "root.revoke") {
		t.Fatalf("expected root.revoke audit log, got %d %s", status, string(raw))
	}
}