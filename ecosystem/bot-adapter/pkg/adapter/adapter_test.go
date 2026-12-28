package adapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/INFNYTY/resonare-bot-adapter/pkg/adapter"
	"github.com/INFNYTY/resonare-bot-adapter/pkg/leafclient"
)

func TestAdapterWebhookBridgeArchiveAndAgent(t *testing.T) {
	var sentText string
	var sentTargetLeaf string
	var syncTarget string
	var webhookGot bool

	mockLeaf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case leafclient.PathChannelMessages:
			var req leafclient.SendMessageRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			sentText = req.Text
			sentTargetLeaf = req.TargetLeaf
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(leafclient.MessageView{Text: req.Text, TargetLeaf: req.TargetLeaf})
		case leafclient.PathSyncOffer:
			var req leafclient.SyncOfferRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			syncTarget = req.TargetLeaf
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(leafclient.SyncOfferResult{OfferID: "oid1", Offer: "deadbeef"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockLeaf.Close()

	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		webhookGot = true
		w.WriteHeader(http.StatusOK)
	}))
	defer webhook.Close()

	client := leafclient.New(mockLeaf.URL, "")
	rt := adapter.New(client, "bot-leaf-hex")
	rt.WebhookURL = webhook.URL
	rt.Handlers = []adapter.MessageHandler{
		adapter.ArchiveSyncHandler("bot-leaf-hex"),
		adapter.AIAgentHandler("bot-leaf-hex", func(_ context.Context, prompt string) (string, error) {
			return "echo:" + prompt, nil
		}),
	}

	ctx := context.Background()
	if err := rt.HandleMessage(ctx, leafclient.MessageView{
		ServerID:   "srv1",
		ChannelID:  "ch1",
		SenderLeaf: "bot-leaf-hex",
		Text:       "!sync",
	}); err != nil {
		t.Fatalf("self echo should not fail: %v", err)
	}
	if syncTarget != "" || webhookGot {
		t.Fatal("self echo must be ignored")
	}

	if err := rt.HandleMessage(ctx, leafclient.MessageView{
		ServerID:   "srv1",
		ChannelID:  "ch1",
		SenderLeaf: "bob-leaf",
		Text:       "!sync",
	}); err != nil {
		t.Fatalf("archive sync handler: %v", err)
	}
	if syncTarget != "bob-leaf" || !webhookGot {
		t.Fatalf("expected syncTarget=bob-leaf and webhook=true, got %q %v", syncTarget, webhookGot)
	}

	if err := rt.HandleMessage(ctx, leafclient.MessageView{
		ServerID:   "srv1",
		ChannelID:  "ch1",
		SenderLeaf: "alice-leaf",
		Text:       "@ai hello",
	}); err != nil {
		t.Fatalf("ai agent handler: %v", err)
	}
	if sentText != "echo:hello" || sentTargetLeaf != "" {
		t.Fatalf("expected echo:hello with empty target, got %q %q", sentText, sentTargetLeaf)
	}

	if err := rt.HandleMessage(ctx, leafclient.MessageView{
		ServerID:   "srv1",
		ChannelID:  "ch1",
		SenderLeaf: "alice-leaf",
		TargetLeaf: "bot-leaf-hex",
		Text:       "secret prompt",
	}); err != nil {
		t.Fatalf("ai agent whisper handler: %v", err)
	}
	if sentText != "echo:secret prompt" || sentTargetLeaf != "alice-leaf" {
		t.Fatalf("expected echo:secret prompt targeting alice-leaf, got %q %q", sentText, sentTargetLeaf)
	}

	bridgeTS := httptest.NewServer(rt.BridgeHandler())
	defer bridgeTS.Close()
	body, _ := json.Marshal(map[string]any{"serverId": "s", "channelId": "c", "text": "from-bridge"})
	resp, err := http.Post(bridgeTS.URL+"/v1/send", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("bridge send: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || sentText != "from-bridge" {
		t.Fatalf("unexpected bridge send result: %d %q", resp.StatusCode, sentText)
	}
}