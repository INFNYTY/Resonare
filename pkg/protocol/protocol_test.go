package protocol

import "testing"

func TestProtocolVersion(t *testing.T) {
	if ProtocolVersion != 2 {
		t.Fatalf("expected protocol version 2, got %d", ProtocolVersion)
	}
}
