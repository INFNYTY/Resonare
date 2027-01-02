package leaf

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/coder/websocket"
)

type ServerConn struct {
	serverID      string
	wsURL         string
	expectedPub   ed25519.PublicKey
	rootPriv      ed25519.PrivateKey
	isBot         bool
	rpcTimeout    time.Duration
	writeTimeout  time.Duration
	reconnectBase time.Duration
	reconnectMax  time.Duration
	tlsConfig     *tls.Config
	onDelta       func(protocol.DeltaFrame)
	onEvent       func(protocol.ServerEvent)
	onState       func(connected bool, serverPub []byte)
	onRegLeaves   func([][]byte)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	nextID atomic.Uint64

	mu        sync.Mutex
	ws        *websocket.Conn
	writeCh   chan []byte
	pending   map[uint64]chan protocol.RPCResponse
	connected  bool
	policy     *protocol.ServerPolicyPayload
	serverPub  []byte
	hostServer string
}

type connOptions struct {
	serverID      string
	wsURL         string
	expectedPub   ed25519.PublicKey
	rootPriv      ed25519.PrivateKey
	isBot         bool
	rpcTimeout    time.Duration
	writeTimeout  time.Duration
	reconnectBase time.Duration
	reconnectMax  time.Duration
	tlsConfig     *tls.Config
	onDelta       func(protocol.DeltaFrame)
	onEvent       func(protocol.ServerEvent)
	onState       func(connected bool, serverPub []byte)
	onRegLeaves   func([][]byte)
}

func newServerConn(parent context.Context, opts connOptions) *ServerConn {
	ctx, cancel := context.WithCancel(parent)
	return &ServerConn{
		serverID:      opts.serverID,
		wsURL:         opts.wsURL,
		expectedPub:   append(ed25519.PublicKey(nil), opts.expectedPub...),
		rootPriv:      opts.rootPriv,
		isBot:         opts.isBot,
		rpcTimeout:    opts.rpcTimeout,
		writeTimeout:  opts.writeTimeout,
		reconnectBase: opts.reconnectBase,
		reconnectMax:  opts.reconnectMax,
		tlsConfig:     opts.tlsConfig,
		onDelta:       opts.onDelta,
		onEvent:       opts.onEvent,
		onState:       opts.onState,
		onRegLeaves:   opts.onRegLeaves,
		ctx:           ctx,
		cancel:        cancel,
		pending:       make(map[uint64]chan protocol.RPCResponse),
	}
}

func (c *ServerConn) ConnectOnce(ctx context.Context, inviteToken []byte) (protocol.ServerPolicyPayload, error) {
	var dialOpts *websocket.DialOptions
	if c.tlsConfig != nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.TLSClientConfig = c.tlsConfig
		dialOpts = &websocket.DialOptions{HTTPClient: &http.Client{Transport: tr}}
	}
	ws, _, err := websocket.Dial(ctx, c.wsURL, dialOpts)
	if err != nil {
		return protocol.ServerPolicyPayload{}, err
	}
	ws.SetReadLimit(protocol.MaxWireFrameBytes)

	writeCh := make(chan []byte, 256)
	sessionCtx, sessionCancel := context.WithCancel(c.ctx)

	c.mu.Lock()
	c.ws = ws
	c.writeCh = writeCh
	c.pending = make(map[uint64]chan protocol.RPCResponse)
	c.connected = false
	c.mu.Unlock()

	readerDone := make(chan struct{})
	writerDone := make(chan struct{})
	pingDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		c.writerLoop(sessionCtx, ws, writeCh, sessionCancel)
	}()
	go func() {
		defer close(readerDone)
		c.readerLoop(sessionCtx, ws, sessionCancel)
	}()
	go func() {
		defer close(pingDone)
		c.pingLoop(sessionCtx, ws, sessionCancel)
	}()

	fail := func(err error) (protocol.ServerPolicyPayload, error) {
		sessionCancel()
		_ = ws.CloseNow()
		<-pingDone
		<-readerDone
		<-writerDone
		c.clearPending()
		return protocol.ServerPolicyPayload{}, err
	}

	var hello protocol.HelloResult
	if err := c.callRaw(ctx, protocol.MethodHello, protocol.HelloParams{ProtocolVersion: protocol.ProtocolVersion}, &hello); err != nil {
		return fail(err)
	}
	if len(c.expectedPub) > 0 && !bytes.Equal(hello.ServerPub, c.expectedPub) {
		return fail(ErrServerPinMismatch)
	}
	if hello.Challenge == nil || !bytes.Equal(hello.Challenge.Signer, hello.ServerPub) {
		return fail(ErrServerPinMismatch)
	}
	chal, err := protocol.DecodeSigned[protocol.AuthChallengePayload](hello.Challenge, protocol.SignKindAuthChallenge)
	if err != nil {
		return fail(err)
	}
	if hello.Policy == nil || !bytes.Equal(hello.Policy.Signer, hello.ServerPub) {
		return fail(ErrServerPinMismatch)
	}
	pol, err := protocol.DecodeSigned[protocol.ServerPolicyPayload](hello.Policy, protocol.SignKindServerPolicy)
	if err != nil {
		return fail(err)
	}

	rootPub := c.rootPriv.Public().(ed25519.PublicKey)
	authObj, err := protocol.SealSigned(protocol.SignKindAuthResponse, c.rootPriv, protocol.AuthResponsePayload{
		Nonce:      chal.Nonce,
		RootPub:    rootPub,
		ServerPub:  hello.ServerPub,
		IsBot:      c.isBot,
		AnsweredMs: time.Now().UnixMilli(),
	})
	if err != nil {
		return fail(err)
	}
	var authRes protocol.AuthResult
	if err := c.callRaw(ctx, protocol.MethodAuth, protocol.AuthParams{Response: authObj}, &authRes); err != nil {
		return fail(err)
	}
	if !authRes.Registered && len(inviteToken) > 0 {
		if err := c.callRaw(ctx, protocol.MethodInviteRedeem, protocol.InviteRedeemParams{Token: inviteToken}, &authRes); err != nil {
			return fail(err)
		}
	}
	if !authRes.Registered {
		return fail(ErrUnauthorized)
	}
	if len(authRes.RegisteredLeaves) > 0 && c.onRegLeaves != nil {
		c.onRegLeaves(authRes.RegisteredLeaves)
	}

	c.mu.Lock()
	c.connected = true
	c.policy = &pol
	c.serverPub = append([]byte(nil), hello.ServerPub...)
	c.hostServer = hello.HostServer
	c.mu.Unlock()

	if c.onState != nil {
		c.onState(true, hello.ServerPub)
	}

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		<-readerDone
		sessionCancel()
		_ = ws.CloseNow()
		<-pingDone
		<-writerDone
		c.clearPending()
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		if c.onState != nil {
			c.onState(false, hello.ServerPub)
		}
		if c.ctx.Err() == nil {
			c.reconnectLoop()
		}
	}()

	return pol, nil
}

func (c *ServerConn) connectWithRetry() {
	dialCtx, cancel := context.WithTimeout(c.ctx, c.rpcTimeout)
	_, err := c.ConnectOnce(dialCtx, nil)
	cancel()
	if err == nil {
		return
	}
	if errors.Is(err, ErrServerPinMismatch) || errors.Is(err, ErrUnauthorized) || strings.Contains(err.Error(), "(revoked)") {
		return
	}
	c.reconnectLoop()
}

func (c *ServerConn) pingLoop(ctx context.Context, ws *websocket.Conn, cancel context.CancelFunc) {
	ticker := time.NewTicker(WSPingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pCtx, pCancel := context.WithTimeout(ctx, WSPongTimeout)
			err := ws.Ping(pCtx)
			pCancel()
			if err != nil {
				cancel()
				return
			}
		}
	}
}

func (c *ServerConn) reconnectLoop() {
	delay := c.reconnectBase
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(delay):
		}
		dialCtx, cancel := context.WithTimeout(c.ctx, c.rpcTimeout)
		_, err := c.ConnectOnce(dialCtx, nil)
		cancel()
		if err == nil {
			return
		}
		if errors.Is(err, ErrServerPinMismatch) || errors.Is(err, ErrUnauthorized) || strings.Contains(err.Error(), "(revoked)") {
			return
		}
		delay *= 2
		if delay > c.reconnectMax {
			delay = c.reconnectMax
		}
	}
}

func (c *ServerConn) writerLoop(ctx context.Context, ws *websocket.Conn, writeCh <-chan []byte, cancel context.CancelFunc) {
	for {
		select {
		case <-ctx.Done():
			return
		case raw := <-writeCh:
			wCtx, wCancel := context.WithTimeout(ctx, c.writeTimeout)
			err := ws.Write(wCtx, websocket.MessageBinary, raw)
			wCancel()
			if err != nil {
				cancel()
				return
			}
		}
	}
}

func (c *ServerConn) readerLoop(ctx context.Context, ws *websocket.Conn, cancel context.CancelFunc) {
	for {
		msgType, data, err := ws.Read(ctx)
		if err != nil {
			cancel()
			return
		}
		if msgType != websocket.MessageBinary {
			continue
		}
		var frame protocol.WireFrame
		if err := protocol.UnmarshalCBOR(data, &frame); err != nil {
			continue
		}
		switch frame.Kind {
		case protocol.FrameKindResponse:
			if frame.Response == nil {
				continue
			}
			c.mu.Lock()
			ch, ok := c.pending[frame.Response.ReqID]
			if ok {
				delete(c.pending, frame.Response.ReqID)
			}
			c.mu.Unlock()
			if ok {
				ch <- *frame.Response
			}
		case protocol.FrameKindDelta:
			if frame.Delta != nil && c.onDelta != nil {
				c.onDelta(*frame.Delta)
			}
		case protocol.FrameKindEvent:
			if frame.Event != nil && c.onEvent != nil {
				c.onEvent(*frame.Event)
			}
		}
	}
}

func (c *ServerConn) clearPending() {
	c.mu.Lock()
	pending := c.pending
	c.pending = make(map[uint64]chan protocol.RPCResponse)
	c.mu.Unlock()
	for _, ch := range pending {
		close(ch)
	}
}

func (c *ServerConn) Call(ctx context.Context, method string, params any, out any) error {
	c.mu.Lock()
	connected := c.connected
	c.mu.Unlock()
	if !connected {
		return ErrNotConnected
	}
	return c.callRaw(ctx, method, params, out)
}

func (c *ServerConn) callRaw(ctx context.Context, method string, params any, out any) error {
	var rawParams []byte
	var err error
	if params != nil {
		rawParams, err = protocol.MarshalCBOR(params)
		if err != nil {
			return err
		}
	}
	reqID := c.nextID.Add(1)
	raw, err := protocol.MarshalCBOR(protocol.WireFrame{
		Kind: protocol.FrameKindRequest,
		Request: &protocol.RPCRequest{
			ReqID:  reqID,
			Method: method,
			Params: rawParams,
		},
	})
	if err != nil {
		return err
	}

	respCh := make(chan protocol.RPCResponse, 1)
	c.mu.Lock()
	writeCh := c.writeCh
	if writeCh == nil {
		c.mu.Unlock()
		return ErrNotConnected
	}
	c.pending[reqID] = respCh
	c.mu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, c.rpcTimeout)
	defer cancel()

	select {
	case writeCh <- raw:
	case <-callCtx.Done():
		c.removePending(reqID)
		return callCtx.Err()
	case <-c.ctx.Done():
		c.removePending(reqID)
		return ErrNotConnected
	}

	select {
	case resp, ok := <-respCh:
		if !ok {
			return ErrNotConnected
		}
		if !resp.OK {
			if resp.Error != nil {
				return fmt.Errorf("rpc %s (%s): %s", method, resp.Error.Code, resp.Error.Message)
			}
			return errors.New("rpc failed")
		}
		if out != nil && len(resp.Result) > 0 {
			return protocol.UnmarshalCBOR(resp.Result, out)
		}
		return nil
	case <-callCtx.Done():
		c.removePending(reqID)
		return callCtx.Err()
	}
}

func (c *ServerConn) removePending(reqID uint64) {
	c.mu.Lock()
	delete(c.pending, reqID)
	c.mu.Unlock()
}

func (c *ServerConn) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

func (c *ServerConn) Policy() (protocol.ServerPolicyPayload, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.policy == nil {
		return protocol.ServerPolicyPayload{}, false
	}
	return *c.policy, true
}

func (c *ServerConn) HostServer() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hostServer
}

func (c *ServerConn) Close() {
	c.cancel()
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()
	if ws != nil {
		_ = ws.CloseNow()
	}
	c.wg.Wait()
}
