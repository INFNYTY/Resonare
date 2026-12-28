package leafclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func New(baseURL, token string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, out any) error {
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
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("leaf api %s %s failed: %d %s", method, path, resp.StatusCode, string(raw))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (c *Client) Health(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.doJSON(ctx, http.MethodGet, PathHealth, nil, &out)
	return out, err
}

func (c *Client) ListLeaves(ctx context.Context) ([]LeafView, error) {
	var out []LeafView
	err := c.doJSON(ctx, http.MethodGet, PathLeaves, nil, &out)
	return out, err
}

func (c *Client) ListChannels(ctx context.Context, serverID string) ([]ChannelView, error) {
	path := PathChannels
	if serverID != "" {
		path += "?serverId=" + url.QueryEscape(serverID)
	}
	var out []ChannelView
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) SendMessage(ctx context.Context, req SendMessageRequest) (MessageView, error) {
	var out MessageView
	err := c.doJSON(ctx, http.MethodPost, PathChannelMessages, req, &out)
	return out, err
}

func (c *Client) SendCard(ctx context.Context, req SendCardRequest) (MessageView, error) {
	var out MessageView
	err := c.doJSON(ctx, http.MethodPost, PathChannelCards, req, &out)
	return out, err
}

func (c *Client) IssueSyncOffer(ctx context.Context, req SyncOfferRequest) (SyncOfferResult, error) {
	var out SyncOfferResult
	err := c.doJSON(ctx, http.MethodPost, PathSyncOffer, req, &out)
	return out, err
}

func (c *Client) AcceptSyncOffer(ctx context.Context, req SyncAcceptRequest) (SyncAcceptResult, error) {
	var out SyncAcceptResult
	err := c.doJSON(ctx, http.MethodPost, PathSyncAccept, req, &out)
	return out, err
}

func (c *Client) wsURL() (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", err
	}
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path = PathWS
	if c.token != "" {
		q := u.Query()
		q.Set("token", c.token)
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func (c *Client) Subscribe(ctx context.Context, handler func(Event)) error {
	target, err := c.wsURL()
	if err != nil {
		return err
	}
	backoff := 300 * time.Millisecond
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ws, _, err := websocket.Dial(ctx, target, nil)
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
			if backoff < 10*time.Second {
				backoff *= 2
			}
			continue
		}
		ws.SetReadLimit(MaxWSReadBytes)
		backoff = 300 * time.Millisecond
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				_ = ws.CloseNow()
				break
			}
			var ev Event
			if json.Unmarshal(data, &ev) == nil {
				handler(ev)
			}
		}
	}
}