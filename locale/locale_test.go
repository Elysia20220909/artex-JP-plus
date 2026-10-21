package locale

import "testing"

func TestTFallsBackToKorean(t *testing.T) {
	restore := SetForTest(KO)
	defer restore()
	if got := T("한국어", "日本語"); got != "한국어" {
		t.Fatalf("ko locale: got %q", got)
	}
}

func TestTSwitchesToJapanese(t *testing.T) {
	restore := SetForTest(JA)
	defer restore()
	if got := T("한국어", "日本語"); got != "日本語" {
		t.Fatalf("ja locale: got %q", got)
	}
}

func TestResolveUnknownFallsBackToKorean(t *testing.T) {
	if resolve("fr") != KO {
		t.Fatalf("unknown locale should fall back to ko")
	}
	if resolve("") != KO {
		t.Fatalf("empty locale should fall back to ko")
	}
	if resolve("ja") != JA {
		t.Fatalf("ja should resolve to JA")
	}
}
