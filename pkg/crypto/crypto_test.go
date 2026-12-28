package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestObjectSigningDomainSeparation(t *testing.T) {
	pub, priv, err := GenerateSigningKeypair()
	if err != nil {
		t.Fatalf("generate signing keypair: %v", err)
	}
	payload := []byte("hello-resonare")
	sig := SignObject(priv, "channel_message", payload)
	if !VerifyObject(pub, "channel_message", payload, sig) {
		t.Fatal("expected valid signature to verify")
	}
	if VerifyObject(pub, "profile", payload, sig) {
		t.Fatal("expected different kind to fail verification")
	}
	if VerifyObject(pub, "channel_message", []byte("hello-resonare!"), sig) {
		t.Fatal("expected tampered payload to fail verification")
	}
	badSig := append([]byte(nil), sig...)
	badSig[0] ^= 0xff
	if VerifyObject(pub, "channel_message", payload, badSig) {
		t.Fatal("expected tampered signature to fail verification")
	}
	if VerifyObject(pub[:10], "channel_message", payload, sig) {
		t.Fatal("expected short public key to fail verification")
	}
}

func TestBuildSigningBodyPreventsAmbiguousBoundaries(t *testing.T) {
	a := BuildSigningBody("ab", []byte("c"))
	b := BuildSigningBody("a", []byte("bc"))
	if bytes.Equal(a, b) {
		t.Fatal("expected length-prefixed signing bodies to differ")
	}
}

func TestAESGCMAndXChaChaAADBinding(t *testing.T) {
	key, err := RandomBytes(AEADKeySize)
	if err != nil {
		t.Fatalf("random key: %v", err)
	}
	var chA [ChannelIDSize]byte
	var chB [ChannelIDSize]byte
	chA[0] = 1
	chB[0] = 2
	aadA := ChannelSeqAAD(chA, 7)
	aadB := ChannelSeqAAD(chB, 7)
	aadSeq := ChannelSeqAAD(chA, 8)
	plaintext := []byte("secret-envelope")

	cases := []struct {
		name string
		seal func([]byte, []byte, []byte) ([]byte, error)
		open func([]byte, []byte, []byte) ([]byte, error)
	}{
		{name: "aes-gcm", seal: SealAESGCM, open: OpenAESGCM},
		{name: "xchacha", seal: SealXChaCha, open: OpenXChaCha},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealed, err := tc.seal(key, plaintext, aadA)
			if err != nil {
				t.Fatalf("seal: %v", err)
			}
			got, err := tc.open(key, sealed, aadA)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if !bytes.Equal(got, plaintext) {
				t.Fatalf("plaintext mismatch: got %q", got)
			}
			if _, err := tc.open(key, sealed, aadB); !errors.Is(err, ErrInvalidCiphertext) {
				t.Fatalf("expected ErrInvalidCiphertext for wrong channel AAD, got %v", err)
			}
			if _, err := tc.open(key, sealed, aadSeq); !errors.Is(err, ErrInvalidCiphertext) {
				t.Fatalf("expected ErrInvalidCiphertext for wrong seq AAD, got %v", err)
			}
			badVersion := append([]byte(nil), sealed...)
			badVersion[0] = 99
			if _, err := tc.open(key, badVersion, aadA); !errors.Is(err, ErrUnsupportedSealVersion) {
				t.Fatalf("expected ErrUnsupportedSealVersion, got %v", err)
			}
			if _, err := tc.open(key, sealed[:4], aadA); !errors.Is(err, ErrInvalidCiphertext) {
				t.Fatalf("expected ErrInvalidCiphertext for truncated data, got %v", err)
			}
			if _, err := tc.seal(key[:8], plaintext, aadA); !errors.Is(err, ErrInvalidKeySize) {
				t.Fatalf("expected ErrInvalidKeySize, got %v", err)
			}
		})
	}
}

func TestECIESWrapUnwrapAndSeedDerivation(t *testing.T) {
	seed, err := RandomBytes(X25519KeySize)
	if err != nil {
		t.Fatalf("random seed: %v", err)
	}
	recipA, err := DeriveAgreementKeyFromSeed(seed)
	if err != nil {
		t.Fatalf("derive recipA: %v", err)
	}
	recipB, err := DeriveAgreementKeyFromSeed(seed)
	if err != nil {
		t.Fatalf("derive recipB: %v", err)
	}
	if !bytes.Equal(recipA.PublicKey().Bytes(), recipB.PublicKey().Bytes()) {
		t.Fatal("expected deterministic seed derivation")
	}

	other, err := GenerateAgreementKeypair()
	if err != nil {
		t.Fatalf("generate other: %v", err)
	}
	secret, err := RandomBytes(AEADKeySize)
	if err != nil {
		t.Fatalf("random secret: %v", err)
	}
	ephPub, wrapped, err := WrapKeyECIES(recipA.PublicKey(), secret)
	if err != nil {
		t.Fatalf("wrap: %v", err)
	}
	unwrapped, err := UnwrapKeyECIES(recipB, ephPub, wrapped)
	if err != nil {
		t.Fatalf("unwrap: %v", err)
	}
	if !bytes.Equal(unwrapped, secret) {
		t.Fatal("unwrapped key mismatch")
	}
	if _, err := UnwrapKeyECIES(other, ephPub, wrapped); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext for wrong recipient, got %v", err)
	}
	if _, err := ParseAgreementPublicKey(ephPub[:12]); !errors.Is(err, ErrInvalidKeySize) {
		t.Fatalf("expected ErrInvalidKeySize, got %v", err)
	}
}

func TestDerivePassphraseKeyAndZeroize(t *testing.T) {
	salt, err := RandomBytes(Argon2SaltSize)
	if err != nil {
		t.Fatalf("random salt: %v", err)
	}
	k1 := DerivePassphraseKey([]byte("correct-horse"), salt)
	k2 := DerivePassphraseKey([]byte("correct-horse"), salt)
	k3 := DerivePassphraseKey([]byte("wrong-horse"), salt)
	if len(k1) != AEADKeySize || !bytes.Equal(k1, k2) || bytes.Equal(k1, k3) {
		t.Fatal("unexpected argon2id derivation behavior")
	}
	Zeroize(k1)
	if !bytes.Equal(k1, make([]byte, AEADKeySize)) {
		t.Fatal("expected Zeroize to clear buffer")
	}
}

func TestHashToken(t *testing.T) {
	h1 := HashToken([]byte("invite-1"))
	h2 := HashToken([]byte("invite-1"))
	h3 := HashToken([]byte("invite-2"))
	if h1 != h2 || h1 == h3 {
		t.Fatal("unexpected token hash behavior")
	}
}
