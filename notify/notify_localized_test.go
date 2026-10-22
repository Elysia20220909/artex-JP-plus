package notify

import (
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/locale/localetest"
	"strings"
	"testing"
)

// hasHan は文字列に CJK 統合漢字が一つでもあれば true を返す。
// 翻訳したラベルが中国語に戻ると（回帰）、この判定が捉える。
func hasHan(s string) bool { return localetest.ChineseLeak(s) }

// hasHangul は文字列にハングル音節が一つでもあれば true を返す。
func hasHangul(s string) bool {
	for _, r := range s {
		if r >= 0xAC00 && r <= 0xD7A3 {
			return true
		}
	}
	return false
}

// assertKorean はラベルがハングルを含み、中国語の漢字がないことを断定する。
func assertKorean(t *testing.T, where, got string) {
	t.Helper()
	localetest.Assert(t, where, got)
}

// TestSeverityLabelLocalized はすべての深刻度 enum が韓国語ラベルになるかを検査する。
// ラベルはすべての通知チャネル（telegram・email・html・markdown・webhook・feishu・dingtalk・wecom）が
// 共有するので、一つでも中国語に戻ると全チャネルのメッセージが混在する。
func TestSeverityLabelLocalized(t *testing.T) {
	// 中国語ラベル（严重/高危/中危/低危）→ 韓国語の四段階。ja は緊急/高/中/低。UI status.severity と揃える。
	want := map[string]string{
		"critical": locale.T("심각", "緊急"),
		"high":     locale.T("높음", "高"),
		"medium":   locale.T("중간", "中"),
		"low":      locale.T("낮음", "低"),
	}
	for sev, label := range want {
		got := SeverityLabel(sev)
		assertKorean(t, "SeverityLabel("+sev+")", got)
		if !strings.Contains(got, label) {
			t.Errorf("SeverityLabel(%q)=%q, %q 를 포함해야 합니다", sev, got, label)
		}
	}
	// 未知の深刻度は原文をそのまま返す（ない値を作り出さない）。
	if got := SeverityLabel("made_up"); got != "made_up" {
		t.Errorf("알 수 없는 심각도는 원문 유지여야 합니다, 받은 값 %q", got)
	}
}

// TestStatusLabelLocalized は対応状態 9 種がすべて韓国語になるかを検査する。
// UI status.finding 名前空間（B4a）と同じ表記でなければ、状態変更の通知と画面が食い違う。
func TestStatusLabelLocalized(t *testing.T) {
	want := map[string]string{
		"pending":        locale.T("처리 대기", "対応待ち"),
		"in_progress":    locale.T("처리 중", "対応中"),
		"confirmed":      locale.T("확인됨", "確認済み"),
		"resolved":       locale.T("처리됨", "対応済み"),
		"fixed":          locale.T("수정됨", "修正済み"),
		"false_positive": locale.T("오탐", "誤検知"),
		"ignored":        locale.T("무시", "無視"),
		"duplicate":      locale.T("중복", "重複"),
		"risk_accepted":  locale.T("위험 수용", "リスク受容"),
	}
	for status, label := range want {
		got := StatusLabel(status)
		assertKorean(t, "StatusLabel("+status+")", got)
		if got != label {
			t.Errorf("StatusLabel(%q)=%q, %q 를 기대했습니다", status, got, label)
		}
	}
	// 未知の状態は原文のまま返す（ないラベルを作り出さない）。
	if got := StatusLabel("weird_status"); got != "weird_status" {
		t.Errorf("알 수 없는 상태는 원문 유지여야 합니다, 받은 값 %q", got)
	}
}

// TestItemTitlePlaceholderLocalized は名前・種類がともに空の項目の代替題名が
// 韓国語のプレースホルダ（名前のない脆弱性）かを検査する。空の題名は決して出さない。
func TestItemTitlePlaceholderLocalized(t *testing.T) {
	got := Item{}.Title()
	assertKorean(t, "Item{}.Title()", got)
	// 名前があればその名前を、種類だけあれば種類を優先する（代替ロジックが回帰していないことの確認）。
	if n := (Item{Name: "로그인 SQLi"}).Title(); n != "로그인 SQLi" {
		t.Errorf("이름 우선 로직이 깨졌습니다, 받은 값 %q", n)
	}
	if v := (Item{VulnClass: "XSS"}).Title(); v != "XSS" {
		t.Errorf("유형 대체 로직이 깨졌습니다, 받은 값 %q", v)
	}
}

// TestAssetLineLocalized は資産列挙の区切り・総数表記が韓国語/ASCII かを検査する。
// 中国語の句読点（、）·等·个 が戻ると、通知本文に混在が生じる。
func TestAssetLineLocalized(t *testing.T) {
	// 上限以下: すべて列挙し、区切りは ASCII のカンマ。
	if got := assetLine([]string{"a.example.com", "b.example.com"}, 3); got != "a.example.com, b.example.com" {
		t.Errorf("구분자가 ASCII 쉼표여야 합니다, 받은 값 %q", got)
	}
	// 上限超過: 先頭 limit 件 + 韓国語の「ほか N件」（N は全体の件数）。
	got := assetLine([]string{"a", "b", "c", "d", "e"}, 2)
	if hasHan(got) {
		t.Errorf("자산 나열에 중국어 한자가 남았습니다: %q", got)
	}
	if !strings.Contains(got, locale.T("등 5개", "ほか 5件")) {
		t.Errorf("전체 개수 5 를 '등 5개'로 표기해야 합니다, 받은 값 %q", got)
	}
}
