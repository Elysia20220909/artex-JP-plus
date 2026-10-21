package localetest

import (
	"testing"

	"github.com/Autumn-27/artex/locale"
)

func TestLeakKorean(t *testing.T) {
	defer locale.SetForTest(locale.KO)()
	for s, want := range map[string]string{
		"요청 본문이 너무 큽니다": "",
		"请求体过大":         "중국어 한자가 남아 있습니다",
		"too large":     "한글이 없습니다",
	} {
		if got := Leak(s); got != want {
			t.Errorf("ko Leak(%q) = %q, want %q", s, got, want)
		}
	}
}

func TestLeakJapanese(t *testing.T) {
	defer locale.SetForTest(locale.JA)()
	for s, want := range map[string]string{
		"リクエスト本文が大きすぎます": "",
		"再検証":           "",
		"요청 본문이 너무 큽니다": "ハングルが残っています",
		"请求体过大":         "簡体字(中国語)が残っています",
		"too large":     "日本語の文字がありません",
		"タスク数は1〜100にしてください": "",
	} {
		if got := Leak(s); got != want {
			t.Errorf("ja Leak(%q) = %q, want %q", s, got, want)
		}
	}
}

func TestChineseLeak(t *testing.T) {
	func() {
		defer locale.SetForTest(locale.KO)()
		if !ChineseLeak("漢字") || ChineseLeak("한글 only") {
			t.Error("ko: any Han must be a leak, Hangul must not")
		}
	}()
	defer locale.SetForTest(locale.JA)()
	if ChineseLeak("再検証") || !ChineseLeak("请求体过大") {
		t.Error("ja: kanji ok, simplified-only must be a leak")
	}
}
