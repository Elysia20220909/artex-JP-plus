// Package secretbox encrypts small secrets before they are stored (RFC 0006).
//
// 骨組みだけ。テストが先にあり、中身は次のコミットで入る。
package secretbox

import (
	"errors"
	"strings"
)

const (
	Prefix       = "enc:v1:"
	MinMasterLen = 32
)

var (
	ErrNoKey     = errors.New("secretbox: no usable master key")
	ErrPurpose   = errors.New("secretbox: purpose is required")
	ErrNotSealed = errors.New("secretbox: value is not sealed")
	ErrOpen      = errors.New("secretbox: sealed value does not open with this key and context")
)

var errNotImplemented = errors.New("secretbox: not implemented")

type Box struct{}

func New(master []byte, purpose string) (*Box, error) { return &Box{}, nil }

func IsSealed(stored string) bool { return strings.HasPrefix(stored, Prefix) }

func (b *Box) Seal(plaintext, context []byte) (string, error) { return "", errNotImplemented }

func (b *Box) sealWithNonce(nonce, plaintext, context []byte) string { return "" }

func (b *Box) Open(stored string, context []byte) ([]byte, error) { return nil, errNotImplemented }
