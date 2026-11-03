package selfupdate

// セルフアップデート経路のユーザー向け進捗・エラー文言が韓国語になることを固定する
// 回帰テスト（F20）。update.go の updateHub が Stage の進捗コールバックメッセージを SSE
// progress.message に、Stage/FetchLatest/Rollback の戻りエラーを progress.error・
// writeErr 本文・boot_notice にそのままフロントエンド（update-card）へ出すので、この文言が
// 中国語に戻るとユーザー画面が韓国語と中国語で混ざる。ログ（log.Printf）とコメントは Z2 なので
// 範囲外であり、ここでは「ハングルがあり、中国語の漢字がない」だけを断定する。

import (
	"context"
	"github.com/Autumn-27/artex/locale/localetest"
	"io"
	"net/http"
	"strings"
	"testing"
)

func hasHangul(s string) bool {
	for _, r := range s {
		if r >= 0xAC00 && r <= 0xD7A3 {
			return true
		}
	}
	return false
}

func hasHanzi(s string) bool { return localetest.ChineseLeak(s) }

// assertKoreanError はエラーが存在し、ハングルを含み、中国語の漢字がないことを断定する。
// %w で包んだ下位 stdlib エラーの英語は許す（漢字だけを禁じる）。
func assertKoreanError(t *testing.T, label string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: エラーを期待しましたが nil でした", label)
	}
	localetest.Assert(t, label, err.Error())
}

// rtFunc で http.Client に偽の応答を注入する。GitHub には実際には接続しない。
type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func stubClient(status int, body string) *http.Client {
	return &http.Client{Transport: rtFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
		}, nil
	})}
}

// TestCheckURLErrorsLocalized: 既存の TestCheckURLRejectsNonGitHub は拒否の有無だけを見て
// 文言の言語は見ない。ここでは二つの拒否経路のエラーが韓国語かを確認する。
func TestCheckURLErrorsLocalized(t *testing.T) {
	nonHTTPS := checkURL(mustParse(t, "http://api.github.com/x"))
	assertKoreanError(t, "non-https", nonHTTPS)
	if !strings.Contains(nonHTTPS.Error(), "HTTPS") {
		t.Errorf("non-https のエラーに HTTPS の表記がありません: %q", nonHTTPS.Error())
	}

	nonGitHub := checkURL(mustParse(t, "https://evil.example.com/x"))
	assertKoreanError(t, "non-github-host", nonGitHub)
	if !strings.Contains(nonGitHub.Error(), "GitHub") {
		t.Errorf("non-github のエラーに GitHub の表記がありません: %q", nonGitHub.Error())
	}
}

// TestFetchLatestErrorsLocalized: バージョン確認経路のエラー（リクエスト制限・未発行・その他の
// 状態・解釈失敗・tag 欠落）が韓国語かを確認する。偽の transport でネットワークは使わない。
func TestFetchLatestErrorsLocalized(t *testing.T) {
	ctx := context.Background()

	_, errRate := FetchLatest(ctx, stubClient(http.StatusForbidden, ""))
	assertKoreanError(t, "rate-limited", errRate)
	if !strings.Contains(errRate.Error(), "60") {
		t.Errorf("レート制限のエラーに 60 の表記がありません: %q", errRate.Error())
	}

	_, errNF := FetchLatest(ctx, stubClient(http.StatusNotFound, ""))
	assertKoreanError(t, "not-found", errNF)
	if Classify(errNF) != KindNoRelease {
		t.Errorf("404 は正式リリースなしであり、種別が %q です", Classify(errNF))
	}
	if strings.Contains(errNF.Error(), "プロキシ") {
		t.Errorf("正式リリースなしの文面にプロキシ案内があります: %q", errNF.Error())
	}
	if !strings.Contains(errNF.Error(), Repo) || !strings.Contains(errNF.Error(), "正式なリリース") {
		t.Errorf("正式リリースなしの文面が期待と違います: %q", errNF.Error())
	}

	_, errStatus := FetchLatest(ctx, stubClient(http.StatusInternalServerError, ""))
	assertKoreanError(t, "bad-status", errStatus)
	if !strings.Contains(errStatus.Error(), "GitHub") {
		t.Errorf("ステータスエラーに GitHub の表記がありません: %q", errStatus.Error())
	}

	_, errJSON := FetchLatest(ctx, stubClient(http.StatusOK, "{not json"))
	assertKoreanError(t, "bad-json", errJSON)

	_, errTag := FetchLatest(ctx, stubClient(http.StatusOK, "{}"))
	assertKoreanError(t, "missing-tag", errTag)
	if !strings.Contains(errTag.Error(), "tag") {
		t.Errorf("tag 欠落のエラーに tag の表記がありません: %q", errTag.Error())
	}
}

// TestStageMissingAssetLocalized: リリースに現在のプラットフォーム向けパッケージがなければ Stage は
// ダウンロードの前に韓国語のエラーで止まる（FindAsset 失敗 → ネットワークアクセスなし）。実行環境に
// よっては checkWritable が先に止めることもあるが、そのエラーも韓国語なので言語だけを断定する。
func TestStageMissingAssetLocalized(t *testing.T) {
	rel := &Release{TagName: "v9.9.9"} // Assets は空
	err := Stage(context.Background(), &http.Client{}, rel, "0.0.1", nil)
	assertKoreanError(t, "stage-missing-asset", err)
}
