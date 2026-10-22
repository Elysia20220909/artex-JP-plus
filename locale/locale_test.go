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

// 기본 로케일은 ja. "ko" 만 명시적으로 한국어로 해석되고, 빈 값·알 수 없는 값은
// 모두 기본값(ja)으로 떨어진다.
func TestResolveDefaultsToJapanese(t *testing.T) {
	if resolve("") != JA {
		t.Fatalf("empty locale should default to ja")
	}
	if resolve("fr") != JA {
		t.Fatalf("unknown locale should fall back to ja")
	}
	if resolve("ja") != JA {
		t.Fatalf("ja should resolve to JA")
	}
	if resolve("ko") != KO {
		t.Fatalf("ko should resolve to KO")
	}
}
