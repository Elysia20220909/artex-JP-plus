package defenseeval

import (
	"errors"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/locale"
)

// ARTEX_LOCALE=ja 에서는 검증 오류 문구가 일본어로 나오되 ErrInvalid 판별은 유지된다.
func TestInvalidMessagesJapanese(t *testing.T) {
	defer locale.SetForTest(locale.JA)()
	_, err := Evaluate(`{"version":2}`, "[]", "[]")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	if !strings.Contains(err.Error(), "ルール") {
		t.Fatalf("ja message expected, got %q", err.Error())
	}
	_, err = Evaluate(actionRule, "{not json", "[]")
	// ErrInvalid 자체의 문구는 프로세스 시작 시 한 번 정해지므로(ARTEX_LOCALE),
	// 여기서는 호출마다 선택되는 상세 문구만 확인한다.
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "ログ") {
		t.Fatalf("ja parse detail expected, got %v", err)
	}
}
