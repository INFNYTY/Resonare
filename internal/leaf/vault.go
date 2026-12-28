package leaf

import (
	"bytes"
	"sync"

	"github.com/INFNYTY/resonare/pkg/crypto"
)

type Vault struct {
	mu  sync.RWMutex
	key []byte
}

func NewVault(key []byte) (*Vault, error) {
	if len(key) != crypto.AEADKeySize {
		return nil, crypto.ErrInvalidKeySize
	}
	return &Vault{key: append([]byte(nil), key...)}, nil
}

func NewLockedVault() *Vault {
	return &Vault{}
}

func (v *Vault) UnlockWithKey(key []byte) error {
	if len(key) != crypto.AEADKeySize {
		return crypto.ErrInvalidKeySize
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.key) > 0 {
		crypto.Zeroize(v.key)
	}
	v.key = append([]byte(nil), key...)
	return nil
}

func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.key) > 0 {
		crypto.Zeroize(v.key)
		v.key = nil
	}
}

func (v *Vault) IsUnlocked() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return len(v.key) == crypto.AEADKeySize
}

func (v *Vault) MakeChecker() ([]byte, error) {
	return v.Seal([]byte(VaultCheckerPlaintext), []byte(VaultCheckerAAD))
}

func (v *Vault) VerifyChecker(sealed []byte) error {
	plain, err := v.Open(sealed, []byte(VaultCheckerAAD))
	if err != nil {
		return ErrWrongPassphrase
	}
	if !bytes.Equal(plain, []byte(VaultCheckerPlaintext)) {
		return ErrWrongPassphrase
	}
	return nil
}

func (v *Vault) Seal(plaintext, aad []byte) ([]byte, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if len(v.key) != crypto.AEADKeySize {
		return nil, ErrVaultLocked
	}
	return crypto.SealXChaCha(v.key, plaintext, aad)
}

func (v *Vault) Open(sealed, aad []byte) ([]byte, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if len(v.key) != crypto.AEADKeySize {
		return nil, ErrVaultLocked
	}
	return crypto.OpenXChaCha(v.key, sealed, aad)
}
