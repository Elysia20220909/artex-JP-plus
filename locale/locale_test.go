package locale

import "testing"

func TestTReturnsKoreanWhenKO(t *testing.T) {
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

func TestResolveDefaultsToJapanese(t *testing.T) {
	if resolve("") != JA {
		t.Fatalf("empty locale should fall back to ja")
	}
	if resolve("fr") != JA {
		t.Fatalf("unknown locale should fall back to ja")
	}
	if resolve("zh") != JA {
		t.Fatalf("unsupported locale should fall back to ja")
	}
	if resolve("ja") != JA {
		t.Fatalf("ja should resolve to JA")
	}
	if resolve("ko") != KO {
		t.Fatalf("explicit ko should resolve to KO")
	}
}
