package callmeback

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

// sealVersion starts every sealed value: the key and format it was sealed
// with, so a rotated key can tell its values from the old key's.
const sealVersion = 1

// ErrUnsealable is a sealed value that doesn't open: the key changed or the
// stored bytes were tampered with.
var ErrUnsealable = errors.New("sealed value unreadable")

// Sealer encrypts secrets stored in the database (AES-256-GCM) as
// version || nonce || ciphertext. Each value is bound to a context, such as
// its row's ID: a sealed value copied to another row doesn't open.
type Sealer struct {
	aead cipher.AEAD
}

// NewSealer returns a Sealer for key, 32 bytes.
func NewSealer(key []byte) (*Sealer, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("key is %d bytes, want 32", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

// DeriveKey derives a 32-byte key for one purpose from key (HKDF-SHA256),
// so each kind of data has its own key.
func DeriveKey(key []byte, purpose string) ([]byte, error) {
	return hkdf.Key(sha256.New, key, nil, purpose, 32)
}

// Seal encrypts plain, bound to context.
func (s *Sealer) Seal(plain []byte, context string) []byte {
	n := 1 + s.aead.NonceSize()
	out := make([]byte, n, n+len(plain)+s.aead.Overhead())
	out[0] = sealVersion
	rand.Read(out[1:]) // never fails (crypto/rand)
	return s.aead.Seal(out, out[1:], plain, []byte(context))
}

// Open decrypts what Seal returned for the same context, else ErrUnsealable.
func (s *Sealer) Open(sealed []byte, context string) ([]byte, error) {
	n := 1 + s.aead.NonceSize()
	if len(sealed) < n || sealed[0] != sealVersion {
		return nil, ErrUnsealable
	}
	plain, err := s.aead.Open(nil, sealed[1:n], sealed[n:], []byte(context))
	if err != nil {
		return nil, ErrUnsealable
	}
	return plain, nil
}
