package server

import (
	"fmt"
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/locale/localetest"
	"strings"
	"testing"
)

// TestSkillZipErrorsLocalized guards the F3b skill_zip.go bundle: every user-facing
// skill-upload error response (fsUploadSkill surfaces these via
// writeErr(400, err.Error()), see server_mgmt.go) must be Korean, and no zip-method
// display name may stay Chinese. Reverting any of these literals to Chinese fails here.
func TestSkillZipErrorsLocalized(t *testing.T) {
	// Message constants rendered with sample arguments.
	assertKoreanError(t, "errSkillZipParse",
		fmt.Errorf(errSkillZipParse, fmt.Errorf("boom")).Error())
	assertKoreanError(t, "errSkillZipEncrypted",
		fmt.Sprintf(errSkillZipEncrypted, "demo/SKILL.md"))
	assertKoreanError(t, "errSkillZipUnsupported",
		fmt.Sprintf(errSkillZipUnsupported, "LZMA", 14, "demo/SKILL.md"))

	// A non-zip upload must reach the user as a Korean hint, not a raw stdlib error.
	if _, err := newSkillZipReader([]byte("this is not a zip archive")); err == nil {
		t.Fatal("비-zip 입력은 오류를 반환해야 합니다")
	} else {
		assertKoreanError(t, "newSkillZipReader", err.Error())
		if want := locale.T("압축 파일", "圧縮ファイル"); !strings.Contains(err.Error(), want) {
			t.Fatalf("parse error = %q, want %q 안내", err.Error(), want)
		}
	}

	// No zip-method display name may carry a Chinese Han ideograph; the two
	// translated ones (AES, unknown fallback) must be Korean.
	for m, name := range zipMethodNames {
		if r, ok := localetest.FirstLeak(name); ok {
			t.Fatalf("zipMethodNames[%d] = %q 에 중국어 한자가 남아 있습니다(%q)", m, name, r)
		}
	}
	assertKoreanError(t, "zipMethodName(AES)", zipMethodName(zipMethodAES))
	assertKoreanError(t, "zipMethodName(unknown)", zipMethodName(0xffff))
}
