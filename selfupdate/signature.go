package selfupdate

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/Autumn-27/artex/locale"
)

// sigAsset は、SHA256SUMS に対する Ed25519 の署名（base64）である。
// scripts/sign-release.sh が、管理者の手元の秘密鍵で作ってリリースに置く。
const sigAsset = "SHA256SUMS.sig"

// releaseKeys は、配布物の署名を検証する公開鍵（base64 の Ed25519 公開鍵）である。
// どれか 1 本で検証できれば受け入れる。2 本目は、1 本目を失ったときの予備である。
//
// SHA256SUMS は zip と同じリリースに置かれるので、チェックサムの照合だけでは、
// リリースを書き換えられる者（リポジトリの書き込み権限、乗っ取られたアカウント）が
// 両方を差し替えるのを防げない。秘密鍵は GitHub に置かないので、署名はその外にある。
//
// 設定で変えられないようにしてある。更新元（Repo）と同じ理由である。
var releaseKeys = []string{
	"8n2r3qcklqC3JXAPITW4M8WYSEfaLMMdUbfl1b/DlX8=",
	"YqocfGSc1DbeapVcaco6GRjb6/uI4W3krCP52OKSArc=",
}

// verifySums は、sums が releaseKeys のどれかで署名されているかを確かめる。
func verifySums(sums []byte, sigB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New(locale.T("署名の形式が正しくありません"))
	}
	for _, k := range releaseKeys {
		pub, err := base64.StdEncoding.DecodeString(k)
		if err == nil && len(pub) == ed25519.PublicKeySize && ed25519.Verify(pub, sums, sig) {
			return nil
		}
	}
	return errors.New(locale.T("署名が一致しません(配布元が改ざんされた可能性があります)"))
}
