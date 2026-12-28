package protocol

import (
	"bytes"
	"errors"
	"testing"

	"github.com/INFNYTY/resonare/pkg/crypto"
)

func TestSignedAndCosignedObjectForwardCompat(t *testing.T) {
	userPub, userPriv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		t.Fatalf("user keygen: %v", err)
	}
	srvPub, srvPriv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		t.Fatalf("server keygen: %v", err)
	}

	msgPayload := ChannelMessagePayload{
		MessageID: [16]byte{1, 2, 3},
		ChannelID: [16]byte{4, 5, 6},
		Text:      "hello world",
		SentAtMs:  1700000000000,
	}
	signed, err := SealSigned(SignKindChannelMessage, userPriv, msgPayload)
	if err != nil {
		t.Fatalf("seal signed: %v", err)
	}
	decoded, err := DecodeSigned[ChannelMessagePayload](signed, SignKindChannelMessage)
	if err != nil {
		t.Fatalf("decode signed: %v", err)
	}
	if decoded.Text != msgPayload.Text || decoded.MessageID != msgPayload.MessageID {
		t.Fatalf("decoded payload mismatch: %+v", decoded)
	}
	if _, err := DecodeSigned[ChannelMessagePayload](signed, SignKindProfile); !errors.Is(err, ErrKindMismatch) {
		t.Fatalf("expected ErrKindMismatch, got %v", err)
	}

	futureObj, err := SealSigned("future.kind.v9", userPriv, map[string]any{"x": 42, "y": "ok"})
	if err != nil {
		t.Fatalf("seal future kind: %v", err)
	}
	if err := VerifySigned(futureObj); err != nil {
		t.Fatalf("expected unknown future kind to verify verbatim: %v", err)
	}

	cosigned, err := CosignObject(signed, SignKindLeafIdentity, srvPriv)
	if err != nil {
		t.Fatalf("cosign: %v", err)
	}
	if err := VerifyCosigned(cosigned, SignKindLeafIdentity, srvPub); err != nil {
		t.Fatalf("verify cosigned: %v", err)
	}
	if err := VerifyCosigned(cosigned, SignKindLeafIdentity, userPub); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected wrong server pub to fail, got %v", err)
	}
	tampered := *cosigned
	tampered.ServerSignature = append([]byte(nil), cosigned.ServerSignature...)
	tampered.ServerSignature[0] ^= 0xff
	if err := VerifyCosigned(&tampered, SignKindLeafIdentity, srvPub); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected tampered server signature to fail, got %v", err)
	}
}

func TestWireFrameRoundTrip(t *testing.T) {
	_, priv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	rawParams, err := MarshalCBOR(ChannelResolveParams{Address: "#ai.agents@home.example"})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	reqFrame := WireFrame{
		Kind: FrameKindRequest,
		Request: &RPCRequest{
			ReqID:  42,
			Method: MethodChannelResolve,
			Params: rawParams,
		},
	}
	wireBytes, err := MarshalCBOR(reqFrame)
	if err != nil {
		t.Fatalf("marshal req frame: %v", err)
	}
	var gotReq WireFrame
	if err := UnmarshalCBOR(wireBytes, &gotReq); err != nil {
		t.Fatalf("unmarshal req frame: %v", err)
	}
	if gotReq.Kind != FrameKindRequest || gotReq.Request == nil || gotReq.Request.ReqID != 42 {
		t.Fatalf("unexpected req frame: %+v", gotReq)
	}

	obj, err := SealSigned(SignKindChannelMessage, priv, ChannelMessagePayload{Text: "hi"})
	if err != nil {
		t.Fatalf("seal msg: %v", err)
	}
	deltaBytes, err := MarshalCBOR(WireFrame{
		Kind: FrameKindDelta,
		Delta: &DeltaFrame{
			ChannelID:    [16]byte{9},
			ChannelSeq:   12,
			ServerTimeMs: 1700000001000,
			Object:       obj,
		},
	})
	if err != nil {
		t.Fatalf("marshal delta frame: %v", err)
	}
	var gotDelta WireFrame
	if err := UnmarshalCBOR(deltaBytes, &gotDelta); err != nil {
		t.Fatalf("unmarshal delta frame: %v", err)
	}
	if gotDelta.Delta == nil || gotDelta.Delta.ChannelSeq != 12 {
		t.Fatalf("unexpected delta frame: %+v", gotDelta)
	}
	if err := VerifySigned(gotDelta.Delta.Object); err != nil {
		t.Fatalf("verify relayed object: %v", err)
	}
}

func TestChannelAddressParseAndFormat(t *testing.T) {
	valid := []struct {
		input  string
		want   ChannelAddress
		format string
	}{
		{
			input:  "#ai.agents",
			want:   ChannelAddress{Slug: "ai.agents"},
			format: "#ai.agents",
		},
		{
			input:  "#AI.Agents@Home.Example",
			want:   ChannelAddress{Slug: "ai.agents", HostServer: "home.example"},
			format: "#ai.agents@home.example",
		},
		{
			input:  "rson://ch/ops.core@home.example?k=secret123",
			want:   ChannelAddress{Slug: "ops.core", HostServer: "home.example", Token: "secret123", Private: true},
			format: "rson://ch/ops.core@home.example?k=secret123",
		},
	}
	for _, tc := range valid {
		got, err := ParseChannelAddress(tc.input)
		if err != nil {
			t.Fatalf("parse %q failed: %v", tc.input, err)
		}
		if got != tc.want {
			t.Fatalf("parse %q got %+v, want %+v", tc.input, got, tc.want)
		}
		if got.String() != tc.format {
			t.Fatalf("format %q got %q, want %q", tc.input, got.String(), tc.format)
		}
	}

	invalid := []string{
		"",
		"ai.agents",
		"#",
		"#..bad",
		"#bad.",
		"#bad@host with space",
		"rson://ch/ops.core@home.example",
		"rson://ch/ops.core?k=abc",
		"http://ch/ops.core@home.example?k=abc",
	}
	for _, raw := range invalid {
		if _, err := ParseChannelAddress(raw); !errors.Is(err, ErrInvalidChannelAddress) {
			t.Fatalf("expected ErrInvalidChannelAddress for %q, got %v", raw, err)
		}
	}
}

func TestInviteCodeEncodeDecodeAndTamper(t *testing.T) {
	srvPub, srvPriv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	token, err := crypto.RandomBytes(InviteTokenLength)
	if err != nil {
		t.Fatalf("random token: %v", err)
	}
	code, err := EncodeInviteCode(srvPriv, InvitePayload{
		ServerPub:   srvPub,
		AddressHint: "wss://home.example/ws",
		Token:       token,
		ExpiresAtMs: 1800000000000,
	})
	if err != nil {
		t.Fatalf("encode invite: %v", err)
	}
	payload, signed, err := DecodeAndVerifyInviteCode("  " + code + "\n")
	if err != nil {
		t.Fatalf("decode invite: %v", err)
	}
	if !bytes.Equal(payload.Token, token) || !bytes.Equal(signed.Signer, srvPub) {
		t.Fatalf("unexpected decoded invite payload: %+v", payload)
	}
	if _, _, err := DecodeAndVerifyInviteCode("RSON-INVITE-1:abc"); !errors.Is(err, ErrInvalidInviteCode) {
		t.Fatalf("expected ErrInvalidInviteCode for wrong prefix, got %v", err)
	}
	tampered := code[:len(code)-2] + "AA"
	if _, _, err := DecodeAndVerifyInviteCode(tampered); err == nil {
		t.Fatal("expected tampered invite code to fail verification")
	}

	_, otherPriv, err := crypto.GenerateSigningKeypair()
	if err != nil {
		t.Fatalf("other keygen: %v", err)
	}
	mismatched, err := EncodeInviteCode(otherPriv, InvitePayload{
		ServerPub:   srvPub,
		Token:       token,
		ExpiresAtMs: 1800000000000,
	})
	if err != nil {
		t.Fatalf("encode mismatched invite: %v", err)
	}
	if _, _, err := DecodeAndVerifyInviteCode(mismatched); !errors.Is(err, ErrInvalidInviteCode) {
		t.Fatalf("expected signer/serverPub mismatch to fail, got %v", err)
	}
}
