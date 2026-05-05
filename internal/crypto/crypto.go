// Package crypto provides AES-256-CBC encryption/decryption helpers.
// The key schedule is expanded once at startup and reused for all packets.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

// Session holds the AES-256-CBC cipher block derived from a 32-byte key.
// A single IV (initVec) is fixed per session, matching the original design.
type Session struct {
	block   cipher.Block
	initVec [aes.BlockSize]byte
}

// New creates a new Session from a 32-byte key and 16-byte IV.
// Both must not be nil. Returns an error if the key or IV length is invalid.
func New(key [32]byte, iv [aes.BlockSize]byte) (*Session, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return &Session{block: block, initVec: iv}, nil
}

// Encrypt encrypts buf in-place using AES-256-CBC.
// len(buf) must be a multiple of aes.BlockSize (16).
func (s *Session) Encrypt(buf []byte) error {
	if len(buf)%aes.BlockSize != 0 {
		return errors.New("crypto: buf length must be a multiple of 16")
	}
	iv := make([]byte, aes.BlockSize)
	copy(iv, s.initVec[:])
	mode := cipher.NewCBCEncrypter(s.block, iv)
	mode.CryptBlocks(buf, buf)
	return nil
}

// Decrypt decrypts buf in-place using AES-256-CBC.
// len(buf) must be a multiple of aes.BlockSize (16).
func (s *Session) Decrypt(buf []byte) error {
	if len(buf)%aes.BlockSize != 0 {
		return errors.New("crypto: buf length must be a multiple of 16")
	}
	iv := make([]byte, aes.BlockSize)
	copy(iv, s.initVec[:])
	mode := cipher.NewCBCDecrypter(s.block, iv)
	mode.CryptBlocks(buf, buf)
	return nil
}

// Ceil16 returns the smallest multiple of 16 that is >= n (for CBC padding).
func Ceil16(n int) int {
	if n == 0 {
		return 16
	}
	return (n + 15) &^ 15
}
