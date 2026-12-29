package leaf

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/INFNYTY/resonare/pkg/crypto"
)

func TestStationAuthManagementAndEmbeddedStatus(t *testing.T) {
	ctx := context.Background()
	key, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := Open(ctx, Config{
		DataDir:   t.TempDir(),
		MasterKey: key,
		Embedded:  true,
	})
	if err != nil {
		t.Fatalf("open leaf: %v", err)
	}
	defer svc.Close()

	ts := httptest.NewServer(svc.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + PathAPIAuthStatus)
	if err != nil {
		t.Fatalf("auth status: %v", err)
	}
	var st struct {
		Enabled       bool `json:"enabled"`
		Authenticated bool `json:"authenticated"`
		Embedded      bool `json:"embedded"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&st)
	_ = resp.Body.Close()
	if st.Enabled || !st.Authenticated || !st.Embedded {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	rootA, _ := svc.CreateRoot(ctx, "A")
	rootB, _ := svc.CreateRoot(ctx, "B")

	adminSess, err := svc.SetupAdminUser(ctx, "owner", "init-pass")
	if err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	if err := svc.UpdateLocalUser(ctx, "owner", LocalRoleUser, []string{}); err != ErrConflict {
		t.Fatalf("expected last admin demotion to return ErrConflict, got %v", err)
	}
	if err := svc.DeleteLocalUser(ctx, "owner"); err != ErrConflict {
		t.Fatalf("expected last admin delete to return ErrConflict, got %v", err)
	}

	if err := svc.CreateLocalUser(ctx, "guest", "guest-pass", LocalRoleUser, []string{rootA.RootPub}); err != nil {
		t.Fatalf("create guest: %v", err)
	}
	guestSess, err := svc.LoginLocalUser(ctx, "guest", "guest-pass")
	if err != nil {
		t.Fatalf("login guest: %v", err)
	}
	if !svc.eventAllowedForUser(ctx, Event{Type: EventStateChanged, Data: map[string]any{"scope": "leaves", "rootPub": rootA.RootPub}}, guestSess.User, true) {
		t.Fatal("guest should receive state_changed for allowed rootA")
	}
	if svc.eventAllowedForUser(ctx, Event{Type: EventStateChanged, Data: map[string]any{"scope": "leaves", "rootPub": rootB.RootPub}}, guestSess.User, true) {
		t.Fatal("guest must not receive state_changed for disallowed rootB")
	}
	if !svc.eventAllowedForUser(ctx, Event{Type: EventStateChanged, Data: map[string]any{"scope": "stickers"}}, guestSess.User, true) {
		t.Fatal("guest should receive state_changed for stickers")
	}

	putBody, _ := json.Marshal(map[string]any{"role": LocalRoleUser, "allowedRoots": []string{rootB.RootPub}})
	req, _ := http.NewRequest(http.MethodPut, ts.URL+PathAPIAuthUsers+"/guest", bytes.NewReader(putBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminSess.Token)
	putResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("update guest: %v", err)
	}
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating guest, got %d", putResp.StatusCode)
	}

	if _, err := svc.ChangeLocalPassword(ctx, "guest", "wrong-old", "new-pass"); err != ErrUnauthorized {
		t.Fatalf("expected wrong old password to return ErrUnauthorized, got %v", err)
	}
	newSess, err := svc.ChangeLocalPassword(ctx, "guest", "guest-pass", "new-pass")
	if err != nil {
		t.Fatalf("change password: %v", err)
	}
	if _, err := svc.AuthenticateToken(ctx, guestSess.Token); err != ErrUnauthorized {
		t.Fatalf("expected old token invalidated after password change, got %v", err)
	}
	if newUser, err := svc.AuthenticateToken(ctx, newSess.Token); err != nil || !newUser.CanAccessRoot(rootB.RootPub) || newUser.CanAccessRoot(rootA.RootPub) {
		t.Fatalf("expected updated allowedRoots=[rootB], got %+v (%v)", newUser, err)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+PathAPIAuthUsers+"/guest", nil)
	delReq.Header.Set("Authorization", "Bearer "+adminSess.Token)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("delete guest: %v", err)
	}
	_ = delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting guest, got %d", delResp.StatusCode)
	}
}
