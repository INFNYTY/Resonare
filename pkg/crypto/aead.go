package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
)

func ChannelSeqAAD(channelID [ChannelIDSize]byte, seq uint64) []byte {
	aad := make([]byte, ChannelIDSize+8)
	copy(aad[:ChannelIDSize], channelID[:])
	binary.BigEndian.PutUint64(aad[ChannelIDSize:], seq)
	return aad
}

func newAESGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != AEADKeySize {
		return nil, ErrInvalidKeySize
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func newXChaCha(key []byte) (cipher.AEAD, error) {
	if len(key) != AEADKeySize {
		return nil, ErrInvalidKeySize
	}
	return chacha20poly1305.NewX(key)
}

func sealWithAEAD(aead cipher.AEAD, nonceSize int, plaintext, aad []byte) ([]byte, error) {
	out := make([]byte, 1+nonceSize, 1+nonceSize+len(plaintext)+aead.Overhead())
	out[0] = SealVersion1
	if _, err := io.ReadFull(rand.Reader, out[1:1+nonceSize]); err != nil {
		return nil, err
	}
	return aead.Seal(out, out[1:1+nonceSize], plaintext, aad), nil
}

func openWithAEAD(aead cipher.AEAD, nonceSize int, sealed, aad []byte) ([]byte, error) {
	if len(sealed) < 1+nonceSize+aead.Overhead() {
		return nil, ErrInvalidCiphertext
	}
	if sealed[0] != SealVersion1 {
		return nil, ErrUnsupportedSealVersion
	}
	nonce := sealed[1 : 1+nonceSize]
	ciphertext := sealed[1+nonceSize:]
	plaintext, err := aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	return plaintext, nil
}

func SealAESGCM(key, plaintext, aad []byte) ([]byte, error) {
	aead, err := newAESGCM(key)
	if err != nil {
		return nil, err
	}
	return sealWithAEAD(aead, AESGCMNonceSize, plaintext, aad)
}

func OpenAESGCM(key, sealed, aad []byte) ([]byte, error) {
	aead, err := newAESGCM(key)
	if err != nil {
		return nil, err
	}
	return openWithAEAD(aead, AESGCMNonceSize, sealed, aad)
}

func SealXChaCha(key, plaintext, aad []byte) ([]byte, error) {
	aead, err := newXChaCha(key)
	if err != nil {
		return nil, err
	}
	return sealWithAEAD(aead, XChaChaNonceSize, plaintext, aad)
}

func OpenXChaCha(key, sealed, aad []byte) ([]byte, error) {
	aead, err := newXChaCha(key)
	if err != nil {
		return nil, err
	}
	return openWithAEAD(aead, XChaChaNonceSize, sealed, aad)
}
