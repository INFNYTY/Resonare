package leaf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/coder/websocket"
)

func TestVaultPassphraseAndLock(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	svc, err := Open(ctx, Config{DataDir: dir, Passphrase: "strong-password"})
	if err != nil {
		t.Fatalf("open leaf: %v", err)
	}
	root, err := svc.CreateRoot(ctx, "main")
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	svc.Close()

	if _, err := Open(ctx, Config{DataDir: dir, Passphrase: "wrong-password"}); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("expected ErrWrongPassphrase, got %v", err)
	}
	reopened, err := Open(ctx, Config{DataDir: dir, Passphrase: "strong-password"})
	if err != nil {
		t.Fatalf("reopen leaf: %v", err)
	}
	defer reopened.Close()
	roots, err := reopened.ListRoots(ctx)
	if err != nil || len(roots) != 1 || roots[0].RootPub != root.RootPub {
		t.Fatalf("unexpected roots after reopen: %+v (%v)", roots, err)
	}
}

func TestLeafAPIHealthRootsAndWSPing(t *testing.T) {
	ctx := context.Background()
	key, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc, err := Open(ctx, Config{DataDir: t.TempDir(), MasterKey: key})
	if err != nil {
		t.Fatalf("open leaf: %v", err)
	}
	defer svc.Close()

	hs := httptest.NewServer(svc.Handler())
	defer hs.Close()

	resp, err := http.Get(hs.URL + PathAPIHealth)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("health check failed: %v", err)
	}
	_ = resp.Body.Close()

	createResp, err := http.Post(hs.URL+PathAPIRoots, "application/json", bytes.NewBufferString(`{"label":"agent"}`))
	if err != nil || createResp.StatusCode != http.StatusCreated {
		t.Fatalf("create root failed: %v", err)
	}
	var root RootView
	if err := json.NewDecoder(createResp.Body).Decode(&root); err != nil {
		t.Fatalf("decode root: %v", err)
	}
	_ = createResp.Body.Close()
	if root.Label != "agent" || len(root.RootPub) != 64 {
		t.Fatalf("unexpected root view: %+v", root)
	}

	wsURL := strings.Replace(hs.URL, "http://", "ws://", 1) + PathAPIWS
	ws, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial api ws: %v", err)
	}
	defer func() { _ = ws.CloseNow() }()

	if err := ws.Write(ctx, websocket.MessageText, []byte(`{"type":"ping","id":1}`)); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	_, data, err := ws.Read(ctx)
	if err != nil {
		t.Fatalf("read pong: %v", err)
	}
	var pong map[string]any
	if err := json.Unmarshal(data, &pong); err != nil || pong["type"] != "pong" {
		t.Fatalf("unexpected pong payload: %s (%v)", data, err)
	}
}
