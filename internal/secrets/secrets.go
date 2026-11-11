// Package secrets provides AES-GCM encryption for credentials at rest.
// The key prefers the SENTIA_SECRET environment variable; otherwise it is generated and persisted to the data directory (local-demo use only).
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Vault struct {
	gcm cipher.AEAD
}

func New(dataDir string) (*Vault, error) {
	key := []byte(os.Getenv("SENTIA_SECRET"))
	if len(key) == 0 {
		keyPath := filepath.Join(dataDir, ".secret_key")
		if b, err := os.ReadFile(keyPath); err == nil {
			key, _ = base64.StdEncoding.DecodeString(string(b))
		} else {
			key = make([]byte, 32)
			if _, err := rand.Read(key); err != nil {
				return nil, err
			}
			_ = os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(key)), 0o600)
		}
	}
	for _, size := range []int{16, 24, 32} {
		if len(key) == size {
			block, err := aes.NewCipher(key)
			if err != nil {
				return nil, err
			}
			gcm, err := cipher.NewGCM(block)
			if err != nil {
				return nil, err
			}
			return &Vault{gcm: gcm}, nil
		}
	}
	return nil, fmt.Errorf("SENTIA_SECRET must be 16/24/32 bytes, got %d", len(key))
}

func (v *Vault) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, v.gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := v.gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (v *Vault) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	ns := v.gcm.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext too short")
	}
	plain, err := v.gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
