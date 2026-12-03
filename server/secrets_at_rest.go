package server

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/locale"
)

// 保存時の秘密の暗号化（RFC 0006）の、起動時の処理。

// EncryptStoredSecrets seals the secrets older versions stored as plaintext. The
// binary calls it once after New. It is not part of New: a test server built on a
// temporary key must not seal the rows of the database it happens to share.
// A failure is logged and the server keeps running; plaintext rows still read,
// and the next start tries again.
func (s *Server) EncryptStoredSecrets(ctx context.Context) {
	if s.m == nil || s.m.pg == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := s.m.pg.EncryptLegacyProfileKeys(ctx)
	logProfileKeyMigration(res, err, false)
}

// logProfileKeyMigration reports the run. It names profiles and counts, never a key.
// 骨組みだけ（レビューの指摘のテストが先にある）。中身は次のコミットで入る。
func logUnreadableActiveProfile(p *db.LLMProfile) {}

func sealedLookingKeyError(key string) string { return "" }

func storedKeyBlocksUpdate(p, stored *db.LLMProfile) bool {
	_, blocked := savedKeyFor(p.Format, p.BaseURL, stored.Format, stored.BaseURL, stored.APIKey)
	return blocked
}

func logProfileKeyMigration(res db.ProfileKeyMigration, err error, keyCreated bool) {
	if res.Encrypted > 0 {
		log.Printf(locale.T("[secrets] 平文で保存されていた LLM の API キー %d 件を暗号化しました（RFC 0006）"), res.Encrypted)
	}
	if len(res.Unreadable) > 0 {
		names := make([]string, 0, len(res.Unreadable))
		for _, n := range res.Unreadable {
			names = append(names, strconv.Quote(n))
		}
		log.Printf(locale.T("[secrets] LLM 設定 %s の API キーを復号できません。jwt.key が変わったか、失われた可能性があります。システム → LLM 設定で API キーを入力し直してください（RFC 0006）"), strings.Join(names, ", "))
	}
	if err != nil {
		log.Printf(locale.T("[secrets] LLM の API キーの暗号化を完了できませんでした。平文の行は読めるままで、次の起動でやり直します: %v"), err)
	}
}
