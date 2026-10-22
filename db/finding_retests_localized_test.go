package db

import (
	"github.com/Autumn-27/artex/locale/localetest"
	"testing"
)

// assertRetestReasonKorean は再検証理由の定数がハングルを含み、中国語の漢字がないことを
// 断定する（F9）。FinishFindingRetest・RecoverFindingRetests の SQL リテラル位置に定数として
// 連結するので、定数をピン留めすればパネルに見えるユーザー文言も一緒に守られる。
func assertRetestReasonKorean(t *testing.T, name, s string) {
	t.Helper()
	if s == "" {
		t.Fatalf("%s: 빈 문자열", name)
	}
	localetest.Fatal(t, name, s)
}

// TestFindingRetestReasonsLocalized は finding_retests.error 列に保存され、再検証パネル
// （finding-retest-panel）の item.error として見える終結理由の二つの定数が韓国語であることを断定する。
// server/conversations.go の兄弟理由（convRetest*）と同じ列・パネルなので、どちらか片方だけが
// 韓国語だと同じパネルで言語が混ざる。
func TestFindingRetestReasonsLocalized(t *testing.T) {
	assertRetestReasonKorean(t, "retestNoConclusionReason", retestNoConclusionReason)
	assertRetestReasonKorean(t, "retestServiceRestartReason", retestServiceRestartReason)
}
