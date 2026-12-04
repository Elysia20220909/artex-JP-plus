// Package secretbox encrypts small secrets before they are stored (RFC 0006).
//
// One master key yields one independent subkey per purpose (HKDF-SHA256), so a
// value sealed for one purpose cannot be opened as another, and no caller
// encrypts with the master key itself. Values are sealed with AES-256-GCM under
// a fresh random nonce. The caller's context is authenticated but not stored:
// a value sealed for one row does not open when it is copied into another.
//
// Stored form, text and self-describing so a column can hold either a legacy
// plaintext value or a sealed one during a migration:
//
//	"enc:v1:" + base64url-nopad( nonce[12] || ciphertext || tag[16] )
//
// Errors never carry the plaintext, the stored value, or key material.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

const (
	// Prefix marks a sealed value. It names the stored format: a change to the key
	// derivation, the cipher, or the layout takes a new prefix, and Open keeps
	// reading the old one.
	Prefix = "enc:v1:"
	// MinMasterLen is the shortest master key New accepts.
	MinMasterLen = 32
	// subkeyInfo is the HKDF info prefix. The purpose is appended to it.
	subkeyInfo = "artex/secretbox/v1/"
)

var (
	// ErrNoKey reports a missing or too-short master key, or a nil Box.
	ErrNoKey = errors.New("secretbox: no usable master key")
	// ErrPurpose reports an empty purpose.
	ErrPurpose = errors.New("secretbox: purpose is required")
	// ErrNotSealed reports a value that does not carry the sealed prefix.
	ErrNotSealed = errors.New("secretbox: value is not sealed")
	// ErrOpen reports a sealed value that does not open: another key, another
	// purpose, another context, or a damaged value. The cases are deliberately
	// not told apart.
	ErrOpen = errors.New("secretbox: sealed value does not open with this key and context")
)

// Box seals and opens values for one purpose.
type Box struct{ aead cipher.AEAD }

// New derives the subkey for purpose from master. Different purposes get
// unrelated keys; the master key is never used to encrypt.
func New(master []byte, purpose string) (*Box, error) {
	if len(master) < MinMasterLen {
		return nil, ErrNoKey
	}
	if purpose == "" {
		return nil, ErrPurpose
	}
	key, err := hkdf.Key(sha256.New, master, nil, subkeyInfo+purpose, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// IsSealed reports whether stored carries the sealed prefix. It does not say
// whether the value opens.
func IsSealed(stored string) bool { return strings.HasPrefix(stored, Prefix) }

// Seal encrypts plaintext. context binds the result to where it is stored (for
// example a table, a column and a row id); Open needs the same bytes.
func (b *Box) Seal(plaintext, context []byte) (string, error) {
	if b == nil {
		return "", ErrNoKey
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return b.sealWithNonce(nonce, plaintext, context), nil
}

// sealWithNonce is Seal with the nonce supplied, for the known-answer test.
func (b *Box) sealWithNonce(nonce, plaintext, context []byte) string {
	out := b.aead.Seal(append([]byte(nil), nonce...), nonce, plaintext, context)
	return Prefix + base64.RawURLEncoding.EncodeToString(out)
}

// Open decrypts a value made by Seal with the same purpose and context.
func (b *Box) Open(stored string, context []byte) ([]byte, error) {
	if b == nil {
		return nil, ErrNoKey
	}
	if !IsSealed(stored) {
		return nil, ErrNotSealed
	}
	// One stored text per value: base64 decoding skips CR and LF, so refuse them
	// here, and decode strictly so that spare bits cannot differ either.
	if strings.ContainsAny(stored, "\r\n") {
		return nil, ErrOpen
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(stored[len(Prefix):])
	if err != nil || len(raw) < b.aead.NonceSize()+b.aead.Overhead() {
		return nil, ErrOpen
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], context)
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
