// Package passwordhash hashes and verifies the admin password.
//
// This first version only wraps what server/auth.go does today (bcrypt at the
// default cost), so that the tests for the Argon2id upgrade can be written and
// seen to fail before the implementation replaces it.
package passwordhash

import (
	"context"
	"errors"

	"golang.org/x/crypto/bcrypt"
)

const (
	// MaxPasswordBytes bounds the input of Hash and Verify.
	MaxPasswordBytes = 1024

	maxMemoryKiB  = 64 * 1024
	maxTime       = 8
	maxThreads    = 4
	bcryptMaxCost = 14
	maxConcurrent = 4
)

var (
	// ErrUnusableHash reports a stored value that is malformed or out of bounds.
	ErrUnusableHash = errors.New("passwordhash: stored hash is unusable")
	// ErrBusy reports that the caller gave up waiting for a hashing slot.
	ErrBusy = errors.New("passwordhash: cancelled while waiting")
)

type params struct {
	memoryKiB uint32
	time      uint32
	threads   uint8
	keyLen    uint32
}

var current = params{memoryKiB: 19 * 1024, time: 2, threads: 1, keyLen: 32}

var slots = make(chan struct{}, maxConcurrent)

// Hash returns the stored form of password.
func Hash(_ context.Context, password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// Verify reports whether password matches stored, and whether stored should be
// replaced by a fresh Hash.
func Verify(_ context.Context, stored, password string) (ok, needsRehash bool, err error) {
	return bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) == nil, false, nil
}

func argon2idPHC(_, _ []byte, _ params) string { return "" }
