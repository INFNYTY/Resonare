package crypto

import "testing"

func TestEd25519SignVerify(t *testing.T) {
	pub, priv, err := GenerateEd25519Keypair()
	if err != nil {
		t.Fatalf("generate keypair: %v", err)
	}
	msg := []byte("RSR2:phase0")
	sig := Sign(priv, msg)
	if !Verify(pub, msg, sig) {
		t.Fatal("expected signature to verify")
	}
	if Verify(pub, []byte("RSR2:tampered"), sig) {
		t.Fatal("expected tampered message to fail verification")
	}
}
