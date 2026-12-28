package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

type channelItem struct {
	ServerID  string `json:"serverId"`
	ChannelID string `json:"channelId"`
	Slug      string `json:"slug"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	LeafPub   string `json:"leafPub"`
}

type leafItem struct {
	LeafPub     string `json:"leafPub"`
	DisplayName string `json:"displayName"`
}

type msgItem struct {
	ServerID   string `json:"serverId"`
	ChannelID  string `json:"channelId"`
	ChannelSeq uint64 `json:"channelSeq"`
	SenderLeaf string `json:"senderLeaf"`
	TargetLeaf string `json:"targetLeaf"`
	Text       string `json:"text"`
	Retracted  bool   `json:"retracted"`
}

type tuiClient struct {
	baseURL string
	token   string
	hc      *http.Client
}

func (c *tuiClient) doJSON(ctx context.Context, method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("http %d: %s", resp.StatusCode, string(raw))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func shortHex(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

func main() {
	leafURL := flag.String("leaf-url", "http://127.0.0.1:8080", "Resonare Leaf API URL")
	token := flag.String("token", os.Getenv("RESONARE_LEAF_TOKEN"), "Optional Leaf bearer token")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := &tuiClient{
		baseURL: strings.TrimRight(*leafURL, "/"),
		token:   *token,
		hc:      &http.Client{Timeout: 15 * time.Second},
	}

	var leaves []leafItem
	var channels []channelItem
	if err := client.doJSON(ctx, http.MethodGet, "/api/leaves", nil, &leaves); err != nil {
		fmt.Fprintf(os.Stderr, "failed to load leaves: %v\n", err)
		os.Exit(1)
	}
	if err := client.doJSON(ctx, http.MethodGet, "/api/channels", nil, &channels); err != nil {
		fmt.Fprintf(os.Stderr, "failed to load channels: %v\n", err)
		os.Exit(1)
	}

	var activeMu sync.RWMutex
	var activeLeaf string
	if len(leaves) > 0 {
		activeLeaf = leaves[0].LeafPub
	}
	var activeCh channelItem
	if len(channels) > 0 {
		activeCh = channels[0]
		if activeCh.LeafPub != "" {
			activeLeaf = activeCh.LeafPub
		}
	}

	go func() {
		u, err := url.Parse(client.baseURL)
		if err != nil {
			return
		}
		if u.Scheme == "https" {
			u.Scheme = "wss"
		} else {
			u.Scheme = "ws"
		}
		u.Path = "/api/ws"
		if client.token != "" {
			q := u.Query()
			q.Set("token", client.token)
			u.RawQuery = q.Encode()
		}
		ws, _, err := websocket.Dial(ctx, u.String(), nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.CloseNow() }()
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var ev struct {
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			}
			if json.Unmarshal(data, &ev) != nil || ev.Type != "channel.delta" {
				continue
			}
			var m msgItem
			if json.Unmarshal(ev.Data, &m) != nil {
				continue
			}
			activeMu.RLock()
			curChID := activeCh.ChannelID
			activeMu.RUnlock()
			if m.ChannelID == curChID {
				tag := ""
				if m.TargetLeaf != "" {
					tag = " [whisper]"
				}
				fmt.Printf("\n#%d %s%s: %s\n> ", m.ChannelSeq, shortHex(m.SenderLeaf), tag, m.Text)
			}
		}
	}()

	fmt.Printf("Resonare TUI connected to %s\n", client.baseURL)
	fmt.Println("Commands: /channels, /use <idx>, /leaves, /leaf <idx>, /sync, /whisper <leafPub> <text>, /quit")
	if activeCh.ChannelID != "" {
		fmt.Printf("Active channel: #%s (%s)\n", activeCh.Slug, shortHex(activeCh.ChannelID))
	}

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			return
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		switch {
		case line == "/quit":
			return
		case line == "/channels":
			_ = client.doJSON(ctx, http.MethodGet, "/api/channels", nil, &channels)
			for i, ch := range channels {
				fmt.Printf("[%d] #%s (%s) %s\n", i, ch.Slug, ch.Kind, ch.Title)
			}
		case strings.HasPrefix(line, "/use "):
			idx, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "/use ")))
			if err == nil && idx >= 0 && idx < len(channels) {
				activeMu.Lock()
				activeCh = channels[idx]
				if activeCh.LeafPub != "" {
					activeLeaf = activeCh.LeafPub
				}
				slug := activeCh.Slug
				activeMu.Unlock()
				fmt.Printf("Switched to #%s\n", slug)
			}
		case line == "/leaves":
			_ = client.doJSON(ctx, http.MethodGet, "/api/leaves", nil, &leaves)
			for i, l := range leaves {
				fmt.Printf("[%d] %s (%s)\n", i, l.DisplayName, shortHex(l.LeafPub))
			}
		case strings.HasPrefix(line, "/leaf "):
			idx, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "/leaf ")))
			if err == nil && idx >= 0 && idx < len(leaves) {
				activeLeaf = leaves[idx].LeafPub
				fmt.Printf("Speaking as %s\n", leaves[idx].DisplayName)
			}
		case line == "/sync":
			if activeCh.ChannelID != "" {
				var res map[string]any
				err := client.doJSON(ctx, http.MethodPost, "/api/channels/sync", map[string]string{
					"serverId":  activeCh.ServerID,
					"channelId": activeCh.ChannelID,
				}, &res)
				if err != nil {
					fmt.Printf("sync error: %v\n", err)
				} else {
					fmt.Printf("synced: %v\n", res)
				}
			}
		case strings.HasPrefix(line, "/whisper "):
			parts := strings.SplitN(strings.TrimPrefix(line, "/whisper "), " ", 2)
			if len(parts) == 2 && activeCh.ChannelID != "" {
				err := client.doJSON(ctx, http.MethodPost, "/api/channels/messages", map[string]string{
					"serverId":   activeCh.ServerID,
					"channelId":  activeCh.ChannelID,
					"senderLeaf": activeLeaf,
					"targetLeaf": parts[0],
					"text":       parts[1],
				}, nil)
				if err != nil {
					fmt.Printf("whisper error: %v\n", err)
				}
			}
		default:
			if activeCh.ChannelID == "" || activeLeaf == "" {
				fmt.Println("no active channel or leaf")
				continue
			}
			err := client.doJSON(ctx, http.MethodPost, "/api/channels/messages", map[string]string{
				"serverId":   activeCh.ServerID,
				"channelId":  activeCh.ChannelID,
				"senderLeaf": activeLeaf,
				"text":       line,
			}, nil)
			if err != nil {
				fmt.Printf("send error: %v\n", err)
			}
		}
	}
}