package crypto

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"

	"golang.org/x/crypto/chacha20poly1305"
)

func GenerateAgreementKeypair() (*ecdh.PrivateKey, error) {
	return ecdh.X25519().GenerateKey(rand.Reader)
}

func ParseAgreementPublicKey(raw []byte) (*ecdh.PublicKey, error) {
	if len(raw) != X25519KeySize {
		return nil, ErrInvalidKeySize
	}
	return ecdh.X25519().NewPublicKey(raw)
}

func ParseAgreementPrivateKey(raw []byte) (*ecdh.PrivateKey, error) {
	if len(raw) != X25519KeySize {
		return nil, ErrInvalidKeySize
	}
	return ecdh.X25519().NewPrivateKey(raw)
}

func DeriveAgreementKeyFromSeed(seed []byte) (*ecdh.PrivateKey, error) {
	if len(seed) != X25519KeySize {
		return nil, ErrInvalidKeySize
	}
	derived, err := hkdf.Key(sha256.New, seed, []byte(HKDFSaltV2), HKDFInfoKeyAgreement, X25519KeySize)
	if err != nil {
		return nil, err
	}
	defer Zeroize(derived)
	return ecdh.X25519().NewPrivateKey(derived)
}

func deriveECIESPair(shared, ephPub, recipPub []byte) ([]byte, []byte, error) {
	contextBytes := make([]byte, 0, len(HKDFInfoECIESKey)+len(ephPub)+len(recipPub))
	contextBytes = append(contextBytes, HKDFInfoECIESKey...)
	contextBytes = append(contextBytes, ephPub...)
	contextBytes = append(contextBytes, recipPub...)
	key, err := hkdf.Key(sha256.New, shared, []byte(HKDFSaltV2), string(contextBytes), AEADKeySize)
	if err != nil {
		return nil, nil, err
	}

	nonceCtx := make([]byte, 0, len(HKDFInfoECIESNonce)+len(ephPub)+len(recipPub))
	nonceCtx = append(nonceCtx, HKDFInfoECIESNonce...)
	nonceCtx = append(nonceCtx, ephPub...)
	nonceCtx = append(nonceCtx, recipPub...)
	nonce, err := hkdf.Key(sha256.New, shared, []byte(HKDFSaltV2), string(nonceCtx), XChaChaNonceSize)
	if err != nil {
		Zeroize(key)
		return nil, nil, err
	}
	return key, nonce, nil
}

func WrapKeyECIES(recipientPub *ecdh.PublicKey, secretKey []byte) ([]byte, []byte, error) {
	ephPriv, err := GenerateAgreementKeypair()
	if err != nil {
		return nil, nil, err
	}
	ephPubBytes := ephPriv.PublicKey().Bytes()
	recipPubBytes := recipientPub.Bytes()
	shared, err := ephPriv.ECDH(recipientPub)
	if err != nil {
		return nil, nil, err
	}
	defer Zeroize(shared)

	wrapKey, nonce, err := deriveECIESPair(shared, ephPubBytes, recipPubBytes)
	if err != nil {
		return nil, nil, err
	}
	defer Zeroize(wrapKey)
	defer Zeroize(nonce)

	aead, err := chacha20poly1305.NewX(wrapKey)
	if err != nil {
		return nil, nil, err
	}
	wrapped := aead.Seal(nil, nonce, secretKey, ephPubBytes)
	return ephPubBytes, wrapped, nil
}

func UnwrapKeyECIES(recipientPriv *ecdh.PrivateKey, ephemeralPub, wrapped []byte) ([]byte, error) {
	ephPub, err := ParseAgreementPublicKey(ephemeralPub)
	if err != nil {
		return nil, err
	}
	shared, err := recipientPriv.ECDH(ephPub)
	if err != nil {
		return nil, err
	}
	defer Zeroize(shared)

	recipPubBytes := recipientPriv.PublicKey().Bytes()
	wrapKey, nonce, err := deriveECIESPair(shared, ephemeralPub, recipPubBytes)
	if err != nil {
		return nil, err
	}
	defer Zeroize(wrapKey)
	defer Zeroize(nonce)

	aead, err := chacha20poly1305.NewX(wrapKey)
	if err != nil {
		return nil, err
	}
	plaintext, err := aead.Open(nil, nonce, wrapped, ephemeralPub)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	return plaintext, nil
}
