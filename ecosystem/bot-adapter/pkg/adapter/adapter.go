package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/INFNYTY/resonare-bot-adapter/pkg/leafclient"
)

type MessageHandler func(ctx context.Context, c *leafclient.Client, msg leafclient.MessageView) error

type Runtime struct {
	Client       *leafclient.Client
	BotLeafPub   string
	WebhookURL   string
	Handlers     []MessageHandler
	httpClient   *http.Client
}

func New(client *leafclient.Client, botLeafPub string) *Runtime {
	return &Runtime{
		Client:     client,
		BotLeafPub: botLeafPub,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (r *Runtime) HandleMessage(ctx context.Context, msg leafclient.MessageView) error {
	if msg.Retracted || (r.BotLeafPub != "" && msg.SenderLeaf == r.BotLeafPub) {
		return nil
	}
	if r.WebhookURL != "" {
		raw, err := json.Marshal(msg)
		if err == nil {
			req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, r.WebhookURL, bytes.NewReader(raw))
			if reqErr == nil {
				req.Header.Set("Content-Type", "application/json")
				if resp, doErr := r.httpClient.Do(req); doErr == nil {
					_ = resp.Body.Close()
				}
			}
		}
	}
	for _, h := range r.Handlers {
		if err := h(ctx, r.Client, msg); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runtime) Run(ctx context.Context) error {
	return r.Client.Subscribe(ctx, func(ev leafclient.Event) {
		if ev.Type != leafclient.EventChannelDelta {
			return
		}
		var msg leafclient.MessageView
		if err := json.Unmarshal(ev.Data, &msg); err != nil {
			return
		}
		_ = r.HandleMessage(ctx, msg)
	})
}

func (r *Runtime) BridgeHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "adapter": "resonare-bot-adapter"})
	})
	mux.HandleFunc("POST /v1/send", func(w http.ResponseWriter, req *http.Request) {
		var body leafclient.SendMessageRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.SenderLeaf == "" {
			body.SenderLeaf = r.BotLeafPub
		}
		out, err := r.Client.SendMessage(req.Context(), body)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /v1/card", func(w http.ResponseWriter, req *http.Request) {
		var body leafclient.SendCardRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.SenderLeaf == "" {
			body.SenderLeaf = r.BotLeafPub
		}
		out, err := r.Client.SendCard(req.Context(), body)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /v1/sync-offer", func(w http.ResponseWriter, req *http.Request) {
		var body leafclient.SyncOfferRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.ProviderLeaf == "" {
			body.ProviderLeaf = r.BotLeafPub
		}
		out, err := r.Client.IssueSyncOffer(req.Context(), body)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}

func ArchiveSyncHandler(providerLeaf string, triggers ...string) MessageHandler {
	if len(triggers) == 0 {
		triggers = []string{"!sync", "@archive sync"}
	}
	return func(ctx context.Context, c *leafclient.Client, msg leafclient.MessageView) error {
		trimmed := strings.ToLower(strings.TrimSpace(msg.Text))
		matched := false
		for _, trig := range triggers {
			if trimmed == strings.ToLower(trig) || strings.HasPrefix(trimmed, strings.ToLower(trig)+" ") {
				matched = true
				break
			}
		}
		if !matched {
			return nil
		}
		_, err := c.IssueSyncOffer(ctx, leafclient.SyncOfferRequest{
			ServerID:     msg.ServerID,
			ChannelID:    msg.ChannelID,
			ProviderLeaf: providerLeaf,
			TargetLeaf:   msg.SenderLeaf,
			TTLMinutes:   15,
		})
		return err
	}
}

func AIAgentHandler(botLeaf string, replyFn func(ctx context.Context, prompt string) (string, error)) MessageHandler {
	return func(ctx context.Context, c *leafclient.Client, msg leafclient.MessageView) error {
		trimmed := strings.TrimSpace(msg.Text)
		if !strings.HasPrefix(trimmed, "@ai ") && msg.TargetLeaf == "" {
			return nil
		}
		prompt := strings.TrimSpace(strings.TrimPrefix(trimmed, "@ai "))
		if prompt == "" {
			return nil
		}
		reply, err := replyFn(ctx, prompt)
		if err != nil {
			return err
		}
		replyTarget := ""
		if msg.TargetLeaf != "" {
			replyTarget = msg.SenderLeaf
		}
		_, err = c.SendMessage(ctx, leafclient.SendMessageRequest{
			ServerID:   msg.ServerID,
			ChannelID:  msg.ChannelID,
			SenderLeaf: botLeaf,
			TargetLeaf: replyTarget,
			Text:       reply,
			ReplyTo:    msg.MessageID,
		})
		return err
	}
}