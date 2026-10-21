// Package localetest holds shared assertions for tests that verify user-facing
// text is properly localized in whichever locale the test binary runs under.
//
// Under ko the rule is "Hangul present, no Han ideographs" (a Han character
// means upstream Chinese leaked through). Under ja Han is legitimate kanji, so
// the rule is "no Hangul, Japanese script present, and no simplified-Chinese-only
// character".
package localetest

import (
	"fmt"
	"testing"
	"unicode"

	"github.com/Autumn-27/artex/locale"
)

// simplifiedOnly lists simplified characters that are not used in Japanese text
// (their Japanese forms differ), so one of them means Chinese leaked through.
// Characters shared by both scripts (数, 当, 参, 将 ...) are deliberately absent.
const simplifiedOnly = "个这为见无务请选开关应该错误资户组档项联发过页现时让还话说书买实对经变从结论样头问题总车导计认记证评议转软运达进远邮钱长门间闻阅难领风飞饭马验态压视频单删编输释储终线络级钥签获启载显设备"

// ChineseLeak reports whether s carries text that must not appear in the current
// locale's output: any Han ideograph under ko, or a simplified-Chinese-only
// character under ja (kanji are legitimate there).
func ChineseLeak(s string) bool {
	_, ok := FirstLeak(s)
	return ok
}

// FirstLeak is ChineseLeak that also returns the offending rune.
func FirstLeak(s string) (rune, bool) {
	ja := locale.Current() == locale.JA
	for _, r := range s {
		if !unicode.Is(unicode.Han, r) {
			continue
		}
		if !ja {
			return r, true
		}
		for _, c := range simplifiedOnly {
			if r == c {
				return r, true
			}
		}
	}
	return 0, false
}

// Leak reports why s is not properly localized for the current locale, or "" if it is.
func Leak(s string) string {
	var hangul, han, kana, simp bool
	for _, r := range s {
		switch {
		case r >= 0xAC00 && r <= 0xD7A3, r >= 0x3130 && r <= 0x318F:
			hangul = true
		case unicode.Is(unicode.Han, r):
			han = true
			for _, c := range simplifiedOnly {
				if r == c {
					simp = true
				}
			}
		case unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r):
			kana = true
		}
	}
	if locale.Current() == locale.JA {
		switch {
		case hangul:
			return "ハングルが残っています"
		case simp:
			return "簡体字(中国語)が残っています"
		case !kana && !han:
			return "日本語の文字がありません"
		}
		return ""
	}
	switch {
	case han:
		return "중국어 한자가 남아 있습니다"
	case !hangul:
		return "한글이 없습니다"
	}
	return ""
}

// Assert fails the test if s is not properly localized for the current locale.
func Assert(t testing.TB, label, s string) {
	t.Helper()
	if why := Leak(s); why != "" {
		t.Errorf("%s: %s: %q", label, why, s)
	}
}

// Fatal is Assert that stops the test.
func Fatal(t testing.TB, label, s string) {
	t.Helper()
	if why := Leak(s); why != "" {
		t.Fatalf("%s: %s: %q", label, why, s)
	}
}

// ErrorOf formats Leak's verdict as an error (nil when fine), for helpers that
// return errors instead of failing the test directly.
func ErrorOf(label, s string) error {
	if why := Leak(s); why != "" {
		return fmt.Errorf("%s: %s: %q", label, why, s)
	}
	return nil
}

// KOOnly skips the test unless the binary runs under the Korean locale. Use it
// for tests that pin exact Korean copy; the ja equivalent must be a separate test.
func KOOnly(t testing.TB) {
	t.Helper()
	if locale.Current() != locale.KO {
		t.Skip("exact Korean copy assertion; covered for ja by the locale-aware variant")
	}
}
