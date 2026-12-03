package db

import (
	"context"
	"errors"

	"github.com/Autumn-27/artex/secretbox"
)

// llm_profiles.api_key at rest (RFC 0006). 骨組みだけ。テストが先にあり、中身は次のコミットで入る。

const ProfileKeyPurpose = "llm-profile-api-key"

var (
	ErrNoProfileKeyBox  = errors.New("no encryption key is set for LLM profile API keys")
	ErrProfileKeySealed = errors.New("the API key must not start with " + secretbox.Prefix)
)

func (d *DB) SetProfileKeyBox(b *secretbox.Box) { d.profileKeys = b }

func (d *DB) sealProfileKey(id int64, key string) (string, error) { return key, nil }

func (d *DB) openProfileKey(p *LLMProfile) {}

type ProfileKeyMigration struct {
	Encrypted  int
	Unreadable []string
}

func (d *DB) EncryptLegacyProfileKeys(ctx context.Context) (ProfileKeyMigration, error) {
	return d.encryptLegacyProfileKeys(ctx, nil, nil)
}

func (d *DB) encryptLegacyProfileKeys(ctx context.Context, onlyIDs []int64, afterRow func(id int64) error) (ProfileKeyMigration, error) {
	return ProfileKeyMigration{}, nil
}
