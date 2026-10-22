package server

import "testing"

// triggers.go のトリガー設定検証エラー文言を韓国語のまま維持する回帰防御テスト。
// 韓国語判定は F3a が作った assertKoreanError（ハングルを含み、中国語の漢字は 0）を再利用する。

// TestTriggerErrorConstantsLocalized は、エラー定数 3 種がすべて韓国語であることを断言する。
func TestTriggerErrorConstantsLocalized(t *testing.T) {
	cases := []struct {
		name string
		msg  string
	}{
		{"no_condition", errTriggerNoCondition},
		{"tool_set_empty", errTriggerToolSetEmpty},
		{"custom_only", errTriggerCustomOnly},
	}
	for _, c := range cases {
		assertKoreanError(t, c.name, c.msg)
	}
}

// TestValidateTriggerLocalized は validateTrigger 純関数を実際に呼び出し、条件の欠落・ツール
// 未選択の経路が韓国語の定数を返し、有効な入力は空文字列を返すことを確認する。この戻り値は
// pgCreateTrigger・pgUpdateTrigger が writeErr(400, msg) でユーザーにそのまま出す。
func TestValidateTriggerLocalized(t *testing.T) {
	if msg := validateTrigger(&triggerReq{}); msg != errTriggerNoCondition {
		t.Fatalf("조건 누락 문구 = %q, 기대 = %q", msg, errTriggerNoCondition)
	}
	if msg := validateTrigger(&triggerReq{OnToolCall: true}); msg != errTriggerToolSetEmpty {
		t.Fatalf("도구 미선택 문구 = %q, 기대 = %q", msg, errTriggerToolSetEmpty)
	}
	if msg := validateTrigger(&triggerReq{OnFinding: true}); msg != "" {
		t.Fatalf("유효 입력 문구 = %q, 기대 = 빈 문자열", msg)
	}
	if msg := validateTrigger(&triggerReq{OnToolCall: true, ToolNames: []string{"nmap"}}); msg != "" {
		t.Fatalf("유효 도구 호출 문구 = %q, 기대 = 빈 문자열", msg)
	}
}
