package crypto

import (
	"crypto/ed25519"
	"errors"
)

const (
	Ed25519PublicKeySize  = ed25519.PublicKeySize
	Ed25519PrivateKeySize = ed25519.PrivateKeySize
	Ed25519SignatureSize  = ed25519.SignatureSize
	X25519KeySize         = 32
	AEADKeySize           = 32
	AESGCMNonceSize       = 12
	XChaChaNonceSize      = 24
	SealVersion1          = byte(1)
	ChannelIDSize         = 16

	SigningDomainMagic   = "RSR2"
	HKDFSaltV2           = "resonare/v2"
	HKDFInfoKeyAgreement = "leaf-key-agreement"
	HKDFInfoECIESKey     = "ecies-wrap-key"
	HKDFInfoECIESNonce   = "ecies-wrap-nonce"

	Argon2Time      uint32 = 3
	Argon2MemoryKiB uint32 = 64 * 1024
	Argon2Threads   uint8  = 1
	Argon2SaltSize         = 16
)

var (
	ErrInvalidKeySize         = errors.New("crypto: invalid key size")
	ErrInvalidCiphertext      = errors.New("crypto: invalid ciphertext")
	ErrUnsupportedSealVersion = errors.New("crypto: unsupported seal version")
	ErrInvalidSignature       = errors.New("crypto: invalid signature")
)
