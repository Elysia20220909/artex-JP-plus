package notify

import (
	"strings"
	"testing"

	"github.com/Autumn-27/artex/locale"
)

// このファイルは F4 ③（メール本文・HTML テンプレート）の韓国語化を回帰から守る。
// html.go のラベルと email.go の検証エラーが中国語に戻れば捉える。
// ヘルパー hasHan・hasHangul・assertKorean は notify_localized_test.go にある（同じパッケージ）。
//
// データ（件名・種類・資産・概要）はすべて ASCII にする。そうすれば「出力全体が漢字 0」
// という断定が、コンテンツではなく骨格ラベルの回帰だけを正確に捉えられる。深刻度・状態の
// ラベルは F4 ①ですでに韓国語なので、出力にハングルとして現れ（漢字ではない）、断定を通過する。

// TestHTMLItemLabelsLocalized は単件メール本文のすべてのラベル分岐をオンにしたあと、
// 骨格が韓国語で中国語の漢字がないことを確認する。
func TestHTMLItemLabelsLocalized(t *testing.T) {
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
	out := htmlBody(m, 0)
	if hasHan(out) {
		t.Errorf("이메일 본문에 중국어 한자가 남아 있습니다:\n%s", out)
	}
	for _, want := range []string{
		locale.T("상태 변경", "状態変更"), locale.T("유형", "種類"), locale.T("자산", "資産"), locale.T("개요", "概要"), locale.T("상세 보기", "詳細を見る"), locale.T("플랫폼에서 전체 보기", "プラットフォームで全体を見る"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("이메일 본문에 %q 라벨이 없습니다:\n%s", want, out)
		}
	}
}

// TestHTMLBatchIntroLocalized は複数件（digest）前文の二つの分岐（時間窓の有無）が
// 韓国語で描画されることを確認する。
func TestHTMLBatchIntroLocalized(t *testing.T) {
	items := []Item{{Name: "a", Severity: "high"}, {Name: "b", Severity: "low"}}

	withWindow := htmlBatchIntro(Message{Batch: true, WindowMinutes: 30, Items: items})
	assertKorean(t, "htmlBatchIntro(시간창)", withWindow)
	for _, want := range []string{locale.T("최근 30분간", "直近30分間"), locale.T("신규 취약점", "新規脆弱性"), locale.T("2건", "2件")} {
		if !strings.Contains(withWindow, want) {
			t.Errorf("시간창 머리말에 %q 가 없습니다: %q", want, withWindow)
		}
	}

	noWindow := htmlBatchIntro(Message{Batch: true, WindowMinutes: 0, Items: items})
	assertKorean(t, "htmlBatchIntro(시간창 없음)", noWindow)
	if !strings.Contains(noWindow, locale.T("신규 취약점 2건", "新規脆弱性 2件")) {
		t.Errorf("시간창 없는 머리말이 %q 를 포함해야 합니다: %q", locale.T("신규 취약점 2건", "新規脆弱性 2件"), noWindow)
	}
	if strings.Contains(noWindow, locale.T("분간", "分間")) {
		t.Errorf("시간창이 없는데 '분간' 이 들어갔습니다: %q", noWindow)
	}
}

// TestEmailValidateLocalized は SMTP 設定の検証エラー四種が韓国語で、
// 各エラーがどのフィールドの問題かを伝えることを確認する。このメッセージは通知チャネルを
// 設定するユーザーにそのまま表示される。
func TestEmailValidateLocalized(t *testing.T) {
	cases := []struct {
		name   string
		cfg    map[string]any
		substr string
	}{
		{"서버 주소 누락", map[string]any{"port": float64(25), "from": "a@b.c", "to": []any{"d@e.f"}}, "SMTP"},
		{"포트 범위 벗어남", map[string]any{"host": "h"}, locale.T("포트", "ポート")},
		{"발신자 누락", map[string]any{"host": "h", "port": float64(25), "to": []any{"d@e.f"}}, locale.T("발신자", "差出人")},
		{"수신자 누락", map[string]any{"host": "h", "port": float64(25), "from": "a@b.c"}, locale.T("수신자", "宛先")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := (emailChannel{}).Validate(tc.cfg)
			if err == nil {
				t.Fatalf("검증이 실패해야 합니다: %v", tc.cfg)
			}
			assertKorean(t, "Validate("+tc.name+")", err.Error())
			if !strings.Contains(err.Error(), tc.substr) {
				t.Errorf("오류 메시지에 %q 가 있어야 합니다, 받은 값 %q", tc.substr, err.Error())
			}
		})
	}
}
