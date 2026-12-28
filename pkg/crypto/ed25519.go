package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
)

func GenerateSigningKeypair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

func BuildSigningBody(kind string, payload []byte) []byte {
	body := make([]byte, len(SigningDomainMagic)+4+len(kind)+4+len(payload))
	offset := copy(body, SigningDomainMagic)
	binary.BigEndian.PutUint32(body[offset:], uint32(len(kind)))
	offset += 4
	offset += copy(body[offset:], kind)
	binary.BigEndian.PutUint32(body[offset:], uint32(len(payload)))
	offset += 4
	copy(body[offset:], payload)
	return body
}

func SignObject(priv ed25519.PrivateKey, kind string, payload []byte) []byte {
	return ed25519.Sign(priv, BuildSigningBody(kind, payload))
}

func VerifyObject(pub ed25519.PublicKey, kind string, payload, sig []byte) bool {
	if len(pub) != Ed25519PublicKeySize || len(sig) != Ed25519SignatureSize {
		return false
	}
	return ed25519.Verify(pub, BuildSigningBody(kind, payload), sig)
}
