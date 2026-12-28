package integration

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/leaf"
	"github.com/INFNYTY/resonare/internal/server"
	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func TestPhase4ArchiveBotSyncOfferEndToEnd(t *testing.T) {
	ctx := context.Background()
	var clockMu sync.Mutex
	clockNow := time.Now().UTC()
	clock := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clockNow
	}

	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	srv, err := server.New(server.Config{
		HostServer:      "p4.local",
		ServerPrivKey:   srvPriv,
		MasterKey:       masterKey,
		Store:           st,
		Clock:           clock,
		BufferRetention: 2 * time.Minute,
		SweepInterval:   time.Hour,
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

	makeLeaf := func(name string) (*leaf.Service, []byte, []byte, string) {
		k, _ := crypto.RandomBytes(crypto.AEADKeySize)
		svc, err := leaf.Open(ctx, leaf.Config{DataDir: t.TempDir(), MasterKey: k, Clock: clock})
		if err != nil {
			t.Fatalf("open leaf %s: %v", name, err)
		}
		rt, _ := svc.CreateRoot(ctx, name)
		rp, _ := hex.DecodeString(rt.RootPub)
		lf, _ := svc.CreateLeaf(ctx, rp, "main", name)
		lp, _ := hex.DecodeString(lf.LeafPub)
		sv, err := svc.ConnectWithInvite(ctx, rp, invite, wsURL)
		if err != nil {
			t.Fatalf("connect %s: %v", name, err)
		}
		if _, err := svc.RegisterLeafOnServer(ctx, sv.ServerID, lp); err != nil {
			t.Fatalf("reg leaf %s: %v", name, err)
		}
		return svc, rp, lp, sv.ServerID
	}

	alice, _, aliceLeaf, serverID := makeLeaf("Alice")
	defer alice.Close()
	bot, _, botLeaf, _ := makeLeaf("ArchiveBot")
	defer bot.Close()
	bob, _, bobLeaf, _ := makeLeaf("Bob")
	defer bob.Close()

	chInfo, err := alice.CreateChannel(ctx, serverID, aliceLeaf, "archive-room", protocol.ChannelKindPublic, "Archive")
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := bot.JoinChannel(ctx, serverID, botLeaf, chInfo, ""); err != nil {
		t.Fatalf("bot join: %v", err)
	}

	botSubID, botEvCh := bot.Bus().Subscribe()
	defer bot.Bus().Unsubscribe(botSubID)

	for _, text := range []string{"hist-a", "hist-b", "hist-c"} {
		if _, err := alice.SendMessage(ctx, serverID, chInfo.ChannelID, aliceLeaf, nil, text); err != nil {
			t.Fatalf("alice send %s: %v", text, err)
		}
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		msgs, _ := bot.ListMessages(ctx, serverID, chInfo.ChannelID)
		if len(msgs) == 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	botMsgs, _ := bot.ListMessages(ctx, serverID, chInfo.ChannelID)
	if len(botMsgs) != 3 {
		t.Fatalf("expected archive bot to persist 3 messages, got %d", len(botMsgs))
	}

	clockMu.Lock()
	clockNow = clockNow.Add(5 * time.Minute)
	clockMu.Unlock()
	purged, _, err := srv.SweepOnce(ctx)
	if err != nil || purged != 3 {
		t.Fatalf("expected 3 purged deltas on server, got %d (%v)", purged, err)
	}

	if _, err := bob.JoinChannel(ctx, serverID, bobLeaf, chInfo, ""); err != nil {
		t.Fatalf("bob join late: %v", err)
	}
	bobSubID, bobEvCh := bob.Bus().Subscribe()
	defer bob.Bus().Unsubscribe(bobSubID)

	if _, err := bob.SendMessage(ctx, serverID, chInfo.ChannelID, bobLeaf, nil, "!sync"); err != nil {
		t.Fatalf("bob send !sync: %v", err)
	}

	botTS := httptest.NewServer(bot.Handler())
	defer botTS.Close()

	var offered bool
	waitBot := time.After(3 * time.Second)
	for !offered {
		select {
		case ev := <-botEvCh:
			if ev.Type == leaf.EventDelta {
				mv, ok := ev.Data.(leaf.MessageView)
				if ok && mv.Text == "!sync" {
					status, _ := httpJSON(t, http.MethodPost, botTS.URL+leaf.PathAPIChannelsSyncOffer, "", map[string]any{
						"serverId":     serverID,
						"channelId":    hex.EncodeToString(chInfo.ChannelID[:]),
						"providerLeaf": hex.EncodeToString(botLeaf),
						"targetLeaf":   mv.SenderLeaf,
						"ttlMinutes":   15,
					})
					if status != http.StatusCreated {
						t.Fatalf("bot issue sync offer failed: %d", status)
					}
					offered = true
				}
			}
		case <-waitBot:
			t.Fatal("archive bot did not observe !sync")
		}
	}

	bobTS := httptest.NewServer(bob.Handler())
	defer bobTS.Close()

	var offerHex string
	waitBob := time.After(3 * time.Second)
	for offerHex == "" {
		select {
		case ev := <-bobEvCh:
			if ev.Type == leaf.EventDelta {
				mv, ok := ev.Data.(leaf.MessageView)
				if ok && mv.Card != nil && mv.Card.CardType == protocol.CardTypeSyncOffer {
					offerHex, _ = mv.Card.Data["offer"].(string)
				}
			}
		case <-waitBob:
			t.Fatal("bob did not receive sys.sync_offer card")
		}
	}

	status, raw := httpJSON(t, http.MethodPost, bobTS.URL+leaf.PathAPIChannelsSyncAcc, "", map[string]any{
		"serverId":     serverID,
		"receiverLeaf": hex.EncodeToString(bobLeaf),
		"offerHex":     offerHex,
	})
	if status != http.StatusOK {
		t.Fatalf("bob accept sync offer failed: %d %s", status, string(raw))
	}
	var accRes struct {
		Inserted int `json:"inserted"`
	}
	_ = json.Unmarshal(raw, &accRes)
	if accRes.Inserted < 3 {
		t.Fatalf("expected bob to recover at least 3 purged messages, got %d", accRes.Inserted)
	}

	finalMsgs, _ := bob.ListMessages(ctx, serverID, chInfo.ChannelID)
	seen := make(map[string]bool)
	for _, m := range finalMsgs {
		seen[m.Text] = true
	}
	for _, want := range []string{"hist-a", "hist-b", "hist-c"} {
		if !seen[want] {
			t.Fatalf("missing recovered historical message %q in %+v", want, finalMsgs)
		}
	}
}