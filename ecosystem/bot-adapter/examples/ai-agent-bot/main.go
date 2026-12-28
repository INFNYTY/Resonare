package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/INFNYTY/resonare-bot-adapter/pkg/adapter"
	"github.com/INFNYTY/resonare-bot-adapter/pkg/leafclient"
)

func callOpenAICompatible(ctx context.Context, baseURL, apiKey, model, prompt string) (string, error) {
	if apiKey == "" {
		return fmt.Sprintf("[AI Agent offline demo] received: %s", prompt), nil
	}
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if model == "" {
		model = "gpt-4o-mini"
	}
	payload, _ := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("empty completion")
	}
	return out.Choices[0].Message.Content, nil
}

func main() {
	leafURL := flag.String("leaf-url", "http://127.0.0.1:8080", "Resonare Leaf API URL")
	leafToken := flag.String("leaf-token", os.Getenv("RESONARE_LEAF_TOKEN"), "Optional Leaf bearer token")
	botLeaf := flag.String("bot-leaf", os.Getenv("RESONARE_BOT_LEAF"), "Bot leaf public key hex")
	model := flag.String("model", os.Getenv("OPENAI_MODEL"), "OpenAI-compatible model name")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := leafclient.New(*leafURL, *leafToken)
	rt := adapter.New(client, *botLeaf)
	rt.Handlers = append(rt.Handlers, adapter.AIAgentHandler(*botLeaf, func(callCtx context.Context, prompt string) (string, error) {
		return callOpenAICompatible(callCtx, os.Getenv("OPENAI_BASE_URL"), os.Getenv("OPENAI_API_KEY"), *model, prompt)
	}))

	log.Printf("ai-agent-bot attached to %s", *leafURL)
	_ = rt.Run(ctx)
}