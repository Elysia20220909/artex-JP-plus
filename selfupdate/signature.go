package selfupdate

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"strings"

	"github.com/cloudflare/circl/sign/mldsa/mldsa87"

	"github.com/Autumn-27/artex/locale"
)

// sigAsset は、SHA256SUMS に対する Ed25519 の署名（base64）である。
// scripts/sign-release.sh が、管理者の手元の秘密鍵で作ってリリースに置く。
const sigAsset = "SHA256SUMS.sig"

// pqSigAsset は、SHA256SUMS に対する NIST FIPS 204 ML-DSA-87 の署名（base64）である（RFC 0008）。
// releasePQKeys が 1 本以上設定されている場合、Ed25519 と ML-DSA-87 の両方が検証に合格しなければ
// アップデートを受け入れない（ハイブリッド二重検証・fail-closed）。
const pqSigAsset = "SHA256SUMS.mldsa87.sig"

// pqSigContext は FIPS 204 のドメイン分離コンテキスト文字列である。
var pqSigContext = []byte("artex-release-v1")

// PEM block types for offline ML-DSA-87 release signing keys (artex pq sign-keygen).
const (
	pemTypeMLDSA87Public  = "ARTEX ML-DSA-87 PUBLIC KEY"
	pemTypeMLDSA87Private = "ARTEX ML-DSA-87 PRIVATE KEY"
)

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

// releasePQKeys は、配布物の耐量子署名を検証する公開鍵（base64 の ML-DSA-87 公開鍵）である（RFC 0008）。
// 管理者がオフライン環境で `artex pq sign-keygen` を実行して生成した公開鍵（base64）をここに
// ピン留めした時点から、SHA256SUMS.mldsa87.sig の検証が必須（Ed25519 との AND 条件）になる。
// 秘密鍵は GitHub にもバイナリにも一切置かない。
var releasePQKeys = []string{}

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

// verifySumsPQ は、sums が releasePQKeys のいずれかの ML-DSA-87 鍵で署名されているかを確かめる（RFC 0008）。
func verifySumsPQ(sums []byte, sigB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != mldsa87.SignatureSize {
		return errors.New(locale.T("耐量子署名（ML-DSA-87）の形式が正しくありません"))
	}
	for _, k := range releasePQKeys {
		rawPub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(k))
		if err != nil || len(rawPub) != mldsa87.PublicKeySize {
			continue
		}
		var pub mldsa87.PublicKey
		if err := pub.UnmarshalBinary(rawPub); err != nil {
			continue
		}
		if mldsa87.Verify(&pub, sums, pqSigContext, sig) {
			return nil
		}
	}
	return errors.New(locale.T("耐量子署名（ML-DSA-87）が一致しません(配布元が改ざんされた可能性があります)"))
}

// GenerateReleasePQKey creates a fresh offline FIPS 204 ML-DSA-87 keypair for
// hybrid release signing, returning PEM-encoded public/private keys and the
// base64 public key string suitable for pinning in releasePQKeys.
func GenerateReleasePQKey() (pubPEM, privPEM []byte, pubBase64 string, err error) {
	pub, priv, err := mldsa87.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, "", err
	}
	pubRaw, err := pub.MarshalBinary()
	if err != nil {
		return nil, nil, "", err
	}
	privRaw, err := priv.MarshalBinary()
	if err != nil {
		return nil, nil, "", err
	}
	pubPEM = pem.EncodeToMemory(&pem.Block{Type: pemTypeMLDSA87Public, Bytes: pubRaw})
	privPEM = pem.EncodeToMemory(&pem.Block{Type: pemTypeMLDSA87Private, Bytes: privRaw})
	return pubPEM, privPEM, base64.StdEncoding.EncodeToString(pubRaw), nil
}

// SignReleaseSumsPQ signs sums with a PEM-encoded ML-DSA-87 private key under
// the artex release domain context, returning the standard base64 signature.
func SignReleaseSumsPQ(privPEM, sums []byte) (string, error) {
	blk, _ := pem.Decode(privPEM)
	if blk == nil || blk.Type != pemTypeMLDSA87Private || len(blk.Bytes) != mldsa87.PrivateKeySize {
		return "", errors.New(locale.T("ML-DSA-87 秘密鍵の形式が正しくありません"))
	}
	var priv mldsa87.PrivateKey
	if err := priv.UnmarshalBinary(blk.Bytes); err != nil {
		return "", err
	}
	sig := make([]byte, mldsa87.SignatureSize)
	if err := mldsa87.SignTo(&priv, sums, pqSigContext, true, sig); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// VerifyReleaseSumsPQWithPEM verifies a base64 ML-DSA-87 signature against a
// PEM-encoded ML-DSA-87 public key (used by offline signing scripts and CLI).
func VerifyReleaseSumsPQWithPEM(pubPEM, sums []byte, sigB64 string) error {
	blk, _ := pem.Decode(pubPEM)
	if blk == nil || blk.Type != pemTypeMLDSA87Public || len(blk.Bytes) != mldsa87.PublicKeySize {
		return errors.New(locale.T("ML-DSA-87 公開鍵の形式が正しくありません"))
	}
	var pub mldsa87.PublicKey
	if err := pub.UnmarshalBinary(blk.Bytes); err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != mldsa87.SignatureSize {
		return errors.New(locale.T("耐量子署名（ML-DSA-87）の形式が正しくありません"))
	}
	if !mldsa87.Verify(&pub, sums, pqSigContext, sig) {
		return errors.New(locale.T("耐量子署名（ML-DSA-87）が一致しません(配布元が改ざんされた可能性があります)"))
	}
	return nil
}
