package server

import (
	"context"
	"crypto/ed25519"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/INFNYTY/resonare/internal/server/store/sqlite"
	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
	"github.com/coder/websocket"
)

type testRPCClient struct {
	ws    *websocket.Conn
	seq   atomic.Uint64
	ctx   context.Context
	cancel context.CancelFunc
}

func dialTestClient(t *testing.T, httpURL string) *testRPCClient {
	t.Helper()
	wsURL := strings.Replace(httpURL, "http://", "ws://", 1) + PathWS
	ctx, cancel := context.WithCancel(context.Background())
	ws, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		cancel()
		t.Fatalf("dial ws: %v", err)
	}
	return &testRPCClient{ws: ws, ctx: ctx, cancel: cancel}
}

func (c *testRPCClient) close() {
	c.cancel()
	_ = c.ws.CloseNow()
}

func (c *testRPCClient) call(t *testing.T, method string, params any) protocol.RPCResponse {
	t.Helper()
	var rawParams []byte
	var err error
	if params != nil {
		rawParams, err = protocol.MarshalCBOR(params)
		if err != nil {
			t.Fatalf("marshal params: %v", err)
		}
	}
	reqID := c.seq.Add(1)
	raw, err := protocol.MarshalCBOR(protocol.WireFrame{
		Kind:    protocol.FrameKindRequest,
		Request: &protocol.RPCRequest{ReqID: reqID, Method: method, Params: rawParams},
	})
	if err != nil {
		t.Fatalf("marshal req: %v", err)
	}
	if err := c.ws.Write(c.ctx, websocket.MessageBinary, raw); err != nil {
		t.Fatalf("write req: %v", err)
	}
	for {
		_, data, err := c.ws.Read(c.ctx)
		if err != nil {
			t.Fatalf("read resp: %v", err)
		}
		var frame protocol.WireFrame
		if err := protocol.UnmarshalCBOR(data, &frame); err != nil {
			t.Fatalf("unmarshal resp: %v", err)
		}
		if frame.Kind == protocol.FrameKindResponse && frame.Response != nil && frame.Response.ReqID == reqID {
			return *frame.Response
		}
	}
}

func authAndRedeem(t *testing.T, c *testRPCClient, rootPriv ed25519.PrivateKey, inviteCode string) {
	t.Helper()
	helloResp := c.call(t, protocol.MethodHello, protocol.HelloParams{ProtocolVersion: protocol.ProtocolVersion})
	if !helloResp.OK {
		t.Fatalf("hello failed: %+v", helloResp.Error)
	}
	var hello protocol.HelloResult
	if err := protocol.UnmarshalCBOR(helloResp.Result, &hello); err != nil {
		t.Fatalf("decode hello: %v", err)
	}
	chal, err := protocol.DecodeSigned[protocol.AuthChallengePayload](hello.Challenge, protocol.SignKindAuthChallenge)
	if err != nil {
		t.Fatalf("verify challenge: %v", err)
	}
	rootPub := rootPriv.Public().(ed25519.PublicKey)
	authObj, err := protocol.SealSigned(protocol.SignKindAuthResponse, rootPriv, protocol.AuthResponsePayload{
		Nonce:      chal.Nonce,
		RootPub:    rootPub,
		ServerPub:  hello.ServerPub,
		AnsweredMs: time.Now().UnixMilli(),
	})
	if err != nil {
		t.Fatalf("seal auth: %v", err)
	}
	authResp := c.call(t, protocol.MethodAuth, protocol.AuthParams{Response: authObj})
	if !authResp.OK {
		t.Fatalf("auth failed: %+v", authResp.Error)
	}
	if inviteCode != "" {
		invPayload, _, err := protocol.DecodeAndVerifyInviteCode(inviteCode)
		if err != nil {
			t.Fatalf("decode invite: %v", err)
		}
		red := c.call(t, protocol.MethodInviteRedeem, protocol.InviteRedeemParams{Token: invPayload.Token})
		if !red.OK {
			t.Fatalf("redeem failed: %+v", red.Error)
		}
	}
}

func TestServerRestartPreservesChannelsAndSeq(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "srv.db")
	_, srvPriv, _ := crypto.GenerateSigningKeypair()
	masterKey, _ := crypto.RandomBytes(crypto.AEADKeySize)
	now := time.Unix(1700000000, 0)
	clock := func() time.Time { return now }

	openSrv := func() (*Server, *httptest.Server, func()) {
		st, err := sqlite.Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		srv, err := New(Config{
			HostServer:      "home.local",
			ServerPrivKey:   srvPriv,
			MasterKey:       masterKey,
			Store:           st,
			Clock:           clock,
			BufferRetention: time.Hour,
			SweepInterval:   time.Hour,
		})
		if err != nil {
			t.Fatalf("new server: %v", err)
		}
		if err := srv.Start(ctx); err != nil {
			t.Fatalf("start server: %v", err)
		}
		hs := httptest.NewServer(srv.Handler())
		cleanup := func() {
			hs.Close()
			srv.Close()
			_ = st.Close()
		}
		return srv, hs, cleanup
	}

	srv1, hs1, close1 := openSrv()
	inviteCode, _, err := srv1.CreateInvite(ctx, 1, time.Hour, "")
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	rootPub, rootPriv, _ := crypto.GenerateSigningKeypair()
	leafPub, leafPriv, _ := crypto.GenerateSigningKeypair()
	agr, _ := crypto.GenerateAgreementKeypair()

	c1 := dialTestClient(t, hs1.URL)
	authAndRedeem(t, c1, rootPriv, inviteCode)

	leafID, _ := protocol.SealSigned(protocol.SignKindLeafIdentity, leafPriv, protocol.LeafIdentityPayload{
		FormatVersion: protocol.ProtocolVersion,
		RootPub:       rootPub,
		LeafPub:       leafPub,
		AgreementPub:  agr.PublicKey().Bytes(),
		ServerPub:     srv1.ServerPub(),
		CreatedAtMs:   now.UnixMilli(),
	})
	if r := c1.call(t, protocol.MethodLeafRegister, protocol.LeafRegisterParams{Identity: leafID}); !r.OK {
		t.Fatalf("leaf register failed: %+v", r.Error)
	}
	chResp := c1.call(t, protocol.MethodChannelCreate, protocol.ChannelCreateParams{
		Slug:        "dev.core",
		Kind:        protocol.ChannelKindPublic,
		Title:       "Dev Core",
		CreatorLeaf: leafPub,
	})
	if !chResp.OK {
		t.Fatalf("channel create failed: %+v", chResp.Error)
	}
	var chInfo protocol.ChannelInfo
	_ = protocol.UnmarshalCBOR(chResp.Result, &chInfo)

	msg1, _ := protocol.SealSigned(protocol.SignKindChannelMessage, leafPriv, protocol.ChannelMessagePayload{
		MessageID: [16]byte{1},
		ChannelID: chInfo.ChannelID,
		Text:      "before-restart",
		SentAtMs:  now.UnixMilli(),
	})
	send1 := c1.call(t, protocol.MethodMessageSend, protocol.MessageSendParams{ChannelID: chInfo.ChannelID, Object: msg1})
	if !send1.OK {
		t.Fatalf("send1 failed: %+v", send1.Error)
	}
	c1.close()
	close1()

	srv2, hs2, close2 := openSrv()
	defer close2()
	c2 := dialTestClient(t, hs2.URL)
	defer c2.close()
	authAndRedeem(t, c2, rootPriv, "")

	msg2, _ := protocol.SealSigned(protocol.SignKindChannelMessage, leafPriv, protocol.ChannelMessagePayload{
		MessageID: [16]byte{2},
		ChannelID: chInfo.ChannelID,
		Text:      "after-restart",
		SentAtMs:  now.UnixMilli(),
	})
	send2 := c2.call(t, protocol.MethodMessageSend, protocol.MessageSendParams{ChannelID: chInfo.ChannelID, Object: msg2})
	if !send2.OK {
		t.Fatalf("send2 failed: %+v", send2.Error)
	}
	var sendRes struct {
		ChannelSeq uint64 `cbor:"channel_seq"`
	}
	_ = protocol.UnmarshalCBOR(send2.Result, &sendRes)
	if sendRes.ChannelSeq != 2 {
		t.Fatalf("expected seq 2 after restart, got %d", sendRes.ChannelSeq)
	}

	syncResp := c2.call(t, protocol.MethodChannelSync, struct {
		ChannelID [16]byte `cbor:"ch"`
		LeafPub   []byte   `cbor:"leaf"`
		SinceSeq  uint64   `cbor:"since"`
	}{ChannelID: chInfo.ChannelID, LeafPub: leafPub, SinceSeq: 0})
	if !syncResp.OK {
		t.Fatalf("sync failed: %+v", syncResp.Error)
	}
	var snap protocol.SyncSnapshotResult
	_ = protocol.UnmarshalCBOR(syncResp.Result, &snap)
	if snap.AtSeq != 2 || len(snap.Deltas) != 2 {
		t.Fatalf("unexpected snapshot: atSeq=%d deltas=%d", snap.AtSeq, len(snap.Deltas))
	}

	now = now.Add(2 * time.Hour)
	purged, _, err := srv2.SweepOnce(ctx)
	if err != nil || purged != 2 {
		t.Fatalf("expected 2 expired deltas purged, got %d (%v)", purged, err)
	}
}
