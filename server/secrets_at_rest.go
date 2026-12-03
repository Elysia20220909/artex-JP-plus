package server

import (
	"context"

	"github.com/Autumn-27/artex/db"
)

// 保存時の秘密の暗号化（RFC 0006）。骨組みだけ。テストが先にあり、中身は次のコミットで入る。

func (s *Server) EncryptStoredSecrets(ctx context.Context) {}

func logProfileKeyMigration(res db.ProfileKeyMigration, err error) {}
