package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/locale"
)

// このファイルは F4 ④⑤（telegram・webhook・共通 HTTP 転送層）の韓国語化を回帰から
// 守る。telegram.go のメッセージラベル・バッチ件名、webhook.go の設定検証エラー、
// http.go の転送エラー、そして五チャネルが共有する validateHTTPURL が中国語に
// 戻れば捉える。ヘルパー hasHan・hasHangul・assertKorean は
// notify_localized_test.go にある（同じパッケージ）。
//
// データ（件名・種類・資産・概要）はすべて ASCII にする。そうすれば「出力全体が漢字 0」
// という断定が、コンテンツではなく骨格ラベルの回帰だけを正確に捉えられる。深刻度・状態の
// ラベルは F4 ①ですでに韓国語なので、出力にハングルとして現れ（漢字ではない）、断定を通過する。

// TestTelegramItemLabelsLocalized は単件 Telegram メッセージのすべてのラベル分岐をオンにしたあと、
// 骨格が韓国語で中国語の漢字がないことを確認する。
func TestTelegramItemLabelsLocalized(t *testing.T) {
	m := Message{
		HomeURL: "https://example.com/panel",
		Items: []Item{{
			Name:       "sqli-login", // Title() = Name
			VulnClass:  "injection",  // Title() と異なるときだけ種類の行が描画される
			Severity:   "high",       // SeverityLabel の結果はハングル（漢字ではない）
			Summary:    "login form is injectable",
			Assets:     []string{"host-a.example.com"},
			DetailURL:  "https://example.com/f/1",
			FromStatus: "pending", // IsStatusChange()=true → 状態変更の行
			ToStatus:   "fixed",
		}},
	}
	out, kept := telegramHTML(m)
	if kept != 1 {
		t.Fatalf("단건 메시지는 1 을 보고해야 합니다, 받은 값 %d", kept)
	}
	if hasHan(out) {
		t.Errorf("Telegram 본문에 중국어 한자가 남아 있습니다:\n%s", out)
	}
	for _, want := range []string{locale.T("상태 변경", "状態変更"), locale.T("유형", "種類"), locale.T("자산", "資産"), locale.T("개요", "概要"), locale.T("상세 보기", "詳細を見る")} {
		if !strings.Contains(out, want) {
			t.Errorf("Telegram 본문에 %q 라벨이 없습니다:\n%s", want, out)
		}
	}
}

// TestTelegramBatchTitleLocalized はバッチ（digest）件名のあふれ・時間窓の分岐が
// 韓国語で描画されることを確認する。markdownTitle と字面まで揃えなければチャネル間で混在が
// 生じる。
func TestTelegramBatchTitleLocalized(t *testing.T) {
	items := []Item{{Name: "a", Severity: "high"}, {Name: "b", Severity: "low"}}

	// あふれあり + 時間窓: 要約・総件数・先頭 N 件・残り・次のメッセージ・直近 N 分間。
	over := telegramBatchTitle(Message{WindowMinutes: 30}, items, 5)
	assertKorean(t, "telegramBatchTitle(넘침)", over)
	for _, want := range []string{locale.T("취약점 요약 · 총 5건", "脆弱性のまとめ · 全5件"), locale.T("앞 2건만 표시", "先頭の2件のみ表示"), locale.T("나머지 3건", "残りの3件"), locale.T("다음 메시지", "次のメッセージ"), locale.T("최근 30분간", "直近30分間")} {
		if !strings.Contains(over, want) {
			t.Errorf("넘침 제목에 %q 가 없습니다: %q", want, over)
		}
	}

	// あふれなし + 時間窓なし: 次のメッセージ案内があってはならない。
	full := telegramBatchTitle(Message{}, items, 2)
	assertKorean(t, "telegramBatchTitle(전량)", full)
	if !strings.Contains(full, locale.T("취약점 요약 · 총 2건", "脆弱性のまとめ · 全2件")) {
		t.Errorf("전량 제목에 '취약점 요약 · 총 2건' 이 있어야 합니다: %q", full)
	}
	if strings.Contains(full, locale.T("다음 메시지", "次のメッセージ")) {
		t.Errorf("넘치지 않았는데 '다음 메시지' 안내가 들어갔습니다: %q", full)
	}
}

// TestTelegramValidateLocalized は必須フィールド欠落のエラーが韓国語で、どのフィールドが
// 空かを伝えることを確認する。技術用語 Bot Token・Chat ID はそのまま保つ。
func TestTelegramValidateLocalized(t *testing.T) {
	if err := (telegramChannel{}).Validate(map[string]any{}); err == nil {
		t.Fatal("bot_token 누락은 검증 실패여야 합니다")
	} else {
		assertKorean(t, "telegram Validate(bot_token)", err.Error())
		if !strings.Contains(err.Error(), "Bot Token") {
			t.Errorf("Bot Token 누락을 알려줘야 합니다: %q", err.Error())
		}
	}
	if err := (telegramChannel{}).Validate(map[string]any{"bot_token": "t"}); err == nil {
		t.Fatal("chat_id 누락은 검증 실패여야 합니다")
	} else {
		assertKorean(t, "telegram Validate(chat_id)", err.Error())
		if !strings.Contains(err.Error(), "Chat ID") {
			t.Errorf("Chat ID 누락을 알려줘야 합니다: %q", err.Error())
		}
	}
}

// TestWebhookValidateLocalized は汎用 Webhook 設定の検証エラー三種が韓国語で、
// 各エラーが問題の原因を伝えることを確認する。
func TestWebhookValidateLocalized(t *testing.T) {
	if err := (webhookChannel{}).Validate(map[string]any{}); err == nil {
		t.Fatal("url 누락은 검증 실패여야 합니다")
	} else {
		assertKorean(t, "webhook Validate(url)", err.Error())
		if !strings.Contains(err.Error(), locale.T("대상 URL", "対象 URL")) {
			t.Errorf("대상 URL 누락을 알려줘야 합니다: %q", err.Error())
		}
	}
	// 非対応のメソッド: 韓国語 + 許可リストの露出。
	if err := (webhookChannel{}).Validate(map[string]any{"url": "https://example.com/hook", "method": "DELETE"}); err == nil {
		t.Fatal("DELETE 는 검증 실패여야 합니다")
	} else {
		assertKorean(t, "webhook Validate(method)", err.Error())
		if !strings.Contains(err.Error(), "GET/POST/PUT/PATCH") {
			t.Errorf("허용 메서드 목록을 알려줘야 합니다: %q", err.Error())
		}
	}
	// テンプレート文法エラー: 韓国語（包んだ原因は Go テンプレートエラーなので漢字がない）。
	if err := (webhookChannel{}).Validate(map[string]any{"url": "https://example.com/hook", "body_template": "{{"}); err == nil {
		t.Fatal("깨진 템플릿은 검증 실패여야 합니다")
	} else {
		assertKorean(t, "webhook Validate(template)", err.Error())
		if !strings.Contains(err.Error(), locale.T("템플릿", "テンプレート")) {
			t.Errorf("템플릿 오류임을 알려줘야 합니다: %q", err.Error())
		}
	}
}

// TestValidateHTTPURLLocalized は五チャネル（telegram・webhook・dingtalk・feishu・wecom）が
// 共有する URL 検証ヘルパーのエラーが韓国語かを確認する。このヘルパーが中国語のままだと
// 韓国語の接頭辞（「API のアドレスが正しくありません: ...」）と混ざり、韓国語と中国語が半々になる。
func TestValidateHTTPURLLocalized(t *testing.T) {
	// 非対応のスキーム。
	if err := validateHTTPURL("ftp://example.com/x"); err == nil {
		t.Fatal("ftp 스킴은 거부되어야 합니다")
	} else {
		assertKorean(t, "validateHTTPURL(scheme)", err.Error())
		if !strings.Contains(err.Error(), "http") {
			t.Errorf("지원 스킴(http/https)을 알려줘야 합니다: %q", err.Error())
		}
	}
	// ホスト名がない。
	if err := validateHTTPURL("http://"); err == nil {
		t.Fatal("호스트 없는 주소는 거부되어야 합니다")
	} else {
		assertKorean(t, "validateHTTPURL(host)", err.Error())
	}
}

// TestHTTPLocalTargetBlockedLocalized はローカル／リンクローカルアドレスの遮断エラーが韓国語で、
// 回避方法（環境変数）を伝えることを確認する。
func TestHTTPLocalTargetBlockedLocalized(t *testing.T) {
	t.Setenv(AllowLocalTargetsEnv, "") // 明示的にオフにして遮断経路を通す
	err := blockInternalDial("tcp", "127.0.0.1:25", nil)
	if err == nil {
		t.Fatal("로컬 주소는 기본적으로 차단되어야 합니다")
	}
	assertKorean(t, "blockInternalDial", err.Error())
	if !strings.Contains(err.Error(), AllowLocalTargetsEnv) {
		t.Errorf("차단 오류는 우회 방법(%s)을 알려줘야 합니다: %q", AllowLocalTargetsEnv, err.Error())
	}
}

// TestHTTPRedactHelpersLocalized はアドレス伏字化（redact）のプレースホルダと転送エラーの
// 「不明なエラー」分岐が韓国語かを確認する。
func TestHTTPRedactHelpersLocalized(t *testing.T) {
	if got := redactRequestTarget(""); !strings.Contains(got, locale.T("해석할 수 없", "解釈できません")) {
		t.Errorf("해석 불가 주소는 한국어 자리표시자여야 합니다, 받은 값 %q", got)
	}
	// *url.Error の Err が nil の分岐。
	got := redactTransportError(&url.Error{Op: "Get", URL: "http://api.example", Err: nil})
	if hasHan(got) {
		t.Errorf("전송 오류 탈감 결과에 한자가 남았습니다: %q", got)
	}
	if !strings.Contains(got, locale.T("알 수 없는 오류", "不明なエラー")) {
		t.Errorf("Err 가 nil 이면 '알 수 없는 오류' 여야 합니다, 받은 값 %q", got)
	}
}

// TestHTTPStatusErrorsLocalized は実際の doJSON 往復で、ステータスコード分類（拒否／サーバー
// エラー／制限）のユーザー向けエラーが韓国語かを確認する。127.0.0.1 の httptest への
// 転送は既定で遮断されるので、このテストだけ明示的に許可する。
func TestHTTPStatusErrorsLocalized(t *testing.T) {
	t.Setenv(AllowLocalTargetsEnv, "1")
	cases := []struct {
		code int
		want string
	}{
		{http.StatusForbidden, locale.T("요청을 거부했습니다", "リクエストを拒否しました")},
		{http.StatusInternalServerError, locale.T("오류가 발생했습니다", "エラーが発生しました")},
		{http.StatusTooManyRequests, locale.T("요청을 제한하거나", "リクエストを制限したか")},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.code)
			_, _ = w.Write([]byte("body"))
		}))
		_, err := doJSON(context.Background(), http.MethodPost, srv.URL, nil, map[string]any{"a": 1})
		srv.Close()
		if err == nil {
			t.Fatalf("HTTP %d 는 오류여야 합니다", tc.code)
		}
		assertKorean(t, "doJSON(HTTP status)", err.Error())
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("HTTP %d 오류에 %q 가 있어야 합니다, 받은 값 %q", tc.code, tc.want, err.Error())
		}
	}
}
