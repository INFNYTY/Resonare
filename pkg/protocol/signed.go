package protocol

import (
	"crypto/ed25519"

	"github.com/INFNYTY/resonare/pkg/crypto"
)

type SignedObject struct {
	Kind      string `cbor:"k"`
	Signer    []byte `cbor:"s"`
	Payload   []byte `cbor:"p"`
	Signature []byte `cbor:"sig"`
}

func SealSigned(kind string, priv ed25519.PrivateKey, payload any) (*SignedObject, error) {
	raw, err := MarshalCBOR(payload)
	if err != nil {
		return nil, err
	}
	pub := priv.Public().(ed25519.PublicKey)
	return &SignedObject{
		Kind:      kind,
		Signer:    append([]byte(nil), pub...),
		Payload:   raw,
		Signature: crypto.SignObject(priv, kind, raw),
	}, nil
}

func VerifySigned(obj *SignedObject) error {
	if obj == nil || obj.Kind == "" {
		return ErrInvalidSignature
	}
	if !crypto.VerifyObject(ed25519.PublicKey(obj.Signer), obj.Kind, obj.Payload, obj.Signature) {
		return ErrInvalidSignature
	}
	return nil
}

func DecodeSigned[T any](obj *SignedObject, expectedKind string) (T, error) {
	var out T
	if err := VerifySigned(obj); err != nil {
		return out, err
	}
	if obj.Kind != expectedKind {
		return out, ErrKindMismatch
	}
	if err := UnmarshalCBOR(obj.Payload, &out); err != nil {
		return out, err
	}
	return out, nil
}

type CosignedObject struct {
	Inner           *SignedObject `cbor:"inner"`
	InnerRaw        []byte        `cbor:"iraw,omitempty"`
	ServerSigner    []byte        `cbor:"ss"`
	ServerSignature []byte        `cbor:"ssig"`
}

func CosignObject(inner *SignedObject, attestationKind string, serverPriv ed25519.PrivateKey) (*CosignedObject, error) {
	if err := VerifySigned(inner); err != nil {
		return nil, err
	}
	innerBytes, err := MarshalCBOR(inner)
	if err != nil {
		return nil, err
	}
	serverPub := serverPriv.Public().(ed25519.PublicKey)
	return &CosignedObject{
		Inner:           inner,
		InnerRaw:        innerBytes,
		ServerSigner:    append([]byte(nil), serverPub...),
		ServerSignature: crypto.SignObject(serverPriv, attestationKind, innerBytes),
	}, nil
}

func VerifyCosigned(obj *CosignedObject, attestationKind string, expectedServerPub ed25519.PublicKey) error {
	if obj == nil || obj.Inner == nil {
		return ErrInvalidSignature
	}
	if len(obj.ServerSigner) != ed25519.PublicKeySize {
		return ErrInvalidSignature
	}
	if err := VerifySigned(obj.Inner); err != nil {
		return err
	}
	if len(expectedServerPub) > 0 && !ed25519.PublicKey(obj.ServerSigner).Equal(expectedServerPub) {
		return ErrInvalidSignature
	}
	innerBytes := obj.InnerRaw
	if len(innerBytes) == 0 {
		var err error
		innerBytes, err = MarshalCBOR(obj.Inner)
		if err != nil {
			return err
		}
	} else {
		var decoded SignedObject
		if err := UnmarshalCBOR(innerBytes, &decoded); err != nil {
			return ErrInvalidSignature
		}
		if decoded.Kind != obj.Inner.Kind ||
			string(decoded.Signer) != string(obj.Inner.Signer) ||
			string(decoded.Payload) != string(obj.Inner.Payload) ||
			string(decoded.Signature) != string(obj.Inner.Signature) {
			return ErrInvalidSignature
		}
	}
	if !crypto.VerifyObject(ed25519.PublicKey(obj.ServerSigner), attestationKind, innerBytes, obj.ServerSignature) {
		return ErrInvalidSignature
	}
	return nil
}
