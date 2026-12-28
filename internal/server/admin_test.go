package server_test

import (
	"bytes"
	"context"
	"encoding/hex"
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
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
)

func adminReq(t *testing.T, method, url, token string, body any) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do req %s %s: %v", method, url, err)
	}
	return resp
}

func TestAdminAPIAndEmbeddedUI(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	const adminTok = "secret-admin-token-123"

	uiFS := fstest.MapFS{
		"index.html": {Data: []byte("<html>admin-ok</html>")},
		"app.js":     {Data: []byte("console.log('ok')")},
	}

	srv, err := server.New(server.Config{
		HostServer:    "adm.local",
		ServerPrivKey: srvPriv,
		MasterKey:     masterKey,
		Store:         st,
		AdminToken:    adminTok,
		AdminUI:       uiFS,
		MediaMode:     "local",
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + server.PathWS

	resp := adminReq(t, http.MethodGet, ts.URL+server.PathAdminAPIStatus, "", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	resp = adminReq(t, http.MethodGet, ts.URL+server.PathAdminAPIStatus, "wrong", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", resp.StatusCode)
	}

	resp = adminReq(t, http.MethodGet, ts.URL+"/admin/index.html", "", nil)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "admin-ok") {
		t.Fatalf("unexpected admin ui response: %d %q", resp.StatusCode, string(body))
	}

	resp = adminReq(t, http.MethodGet, ts.URL+"/admin/invites", "", nil)
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "admin-ok") {
		t.Fatalf("expected spa fallback for /admin/invites, got %d %q", resp.StatusCode, string(body))
	}

	resp = adminReq(t, http.MethodGet, ts.URL+"/admin/api/unknown", adminTok, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown admin api route, got %d", resp.StatusCode)
	}

	resp = adminReq(t, http.MethodPut, ts.URL+server.PathAdminAPIPolicy, adminTok, map[string]any{
		"allowDME2EE":           true,
		"requireBotDeclaration": true,
		"allowPublicCreate":     false,
		"bufferRetentionSec":    3600,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put policy status %d", resp.StatusCode)
	}
	var polOut struct {
		Version               uint64 `json:"version"`
		RequireBotDeclaration bool   `json:"requireBotDeclaration"`
		BufferRetentionSec    int64  `json:"bufferRetentionSec"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&polOut)
	_ = resp.Body.Close()
	if polOut.Version != 2 || !polOut.RequireBotDeclaration || polOut.BufferRetentionSec != 3600 {
		t.Fatalf("unexpected policy output: %+v", polOut)
	}

	resp = adminReq(t, http.MethodPost, ts.URL+server.PathAdminAPIInvites, adminTok, map[string]any{
		"maxUses":     2,
		"ttlHours":    12,
		"addressHint": wsURL,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create invite status %d", resp.StatusCode)
	}
	var invOut struct {
		Code   string `json:"code"`
		Invite struct {
			InviteID string `json:"inviteId"`
		} `json:"invite"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&invOut)
	_ = resp.Body.Close()
	if invOut.Code == "" || invOut.Invite.InviteID == "" {
		t.Fatalf("unexpected invite output: %+v", invOut)
	}

	leafKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: leafKey})
	if err != nil {
		t.Fatalf("open leaf: %v", err)
	}
	defer svc.Close()

	root, _ := svc.CreateRoot(ctx, "Alice")
	rootPub, _ := hex.DecodeString(root.RootPub)
	lf, _ := svc.CreateLeaf(ctx, rootPub, "main", "Alice")
	leafPub, _ := hex.DecodeString(lf.LeafPub)
	sv, err := svc.ConnectWithInvite(ctx, rootPub, invOut.Code, wsURL)
	if err != nil {
		t.Fatalf("connect with admin invite: %v", err)
	}
	if _, err := svc.RegisterLeafOnServer(ctx, sv.ServerID, leafPub); err != nil {
		t.Fatalf("register leaf: %v", err)
	}

	resp = adminReq(t, http.MethodGet, ts.URL+server.PathAdminAPIIdentities, adminTok, nil)
	var idOut struct {
		Roots []struct {
			RootPub string `json:"rootPub"`
			Online  bool   `json:"online"`
			Leaves  []struct {
				LeafPub string `json:"leafPub"`
			} `json:"leaves"`
		} `json:"roots"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&idOut)
	_ = resp.Body.Close()
	if len(idOut.Roots) != 1 || idOut.Roots[0].RootPub != root.RootPub || !idOut.Roots[0].Online || len(idOut.Roots[0].Leaves) != 1 {
		t.Fatalf("unexpected identities view: %+v", idOut)
	}

	resp = adminReq(t, http.MethodPost, ts.URL+server.PathAdminAPIRootsRevoke, adminTok, map[string]any{
		"rootPub": root.RootPub,
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke root status %d", resp.StatusCode)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		list, _ := svc.ListServers(ctx)
		if len(list) == 1 && !list[0].Connected {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err := svc.ConnectServer(ctx, sv.ServerID, wsURL); err == nil {
		t.Fatal("expected revoked root reconnect to fail")
	}

	resp = adminReq(t, http.MethodPost, ts.URL+server.PathAdminAPIInvitesRevoke, adminTok, map[string]any{
		"inviteId": invOut.Invite.InviteID,
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke invite status %d", resp.StatusCode)
	}

	resp = adminReq(t, http.MethodPost, ts.URL+server.PathAdminAPISweep, adminTok, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sweep status %d", resp.StatusCode)
	}

	resp = adminReq(t, http.MethodGet, ts.URL+server.PathAdminAPIAudit, adminTok, nil)
	var auditOut struct {
		Logs []struct {
			Action string `json:"action"`
		} `json:"logs"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&auditOut)
	_ = resp.Body.Close()
	if len(auditOut.Logs) < 4 {
		t.Fatalf("expected at least 4 audit logs, got %+v", auditOut.Logs)
	}
}