package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/locale"
)

// conversations.go の対話（チャット）API エラー応答を韓国語のまま保つ回帰防御テストである。
// 韓国語の判定は F3a が作った assertKoreanError（ハングルを含む・中国語の漢字 0）を再利用する。

// TestConversationErrorConstantsLocalized は、応答定数 12 種がすべて韓国語であることを断言する。
// ハンドラーは s.pg(w)（DB）を先に通るので、DB のないこのホストでは最後まで進めず、定数そのものを
// 断言する（auth.go の先例）。%d を含む書式文字列は実際の引数で埋めて、最終文言を検査する。
func TestConversationErrorConstantsLocalized(t *testing.T) {
	cases := []struct {
		name string
		msg  string
	}{
		{"request_too_large", convErrRequestTooLarge},
		{"agent_key_empty", convErrAgentKeyEmpty},
		{"agent_key_too_long", fmt.Sprintf(convErrAgentKeyTooLong, maxConversationAgentKeyRunes)},
		{"agent_not_found", convErrAgentNotFound},
		{"llm_profile", convErrLLMProfile},
		{"title_too_long", fmt.Sprintf(convErrTitleTooLong, maxConversationTitleRunes)},
		{"title_or_pinned", convErrTitleOrPinned},
		{"title_empty", convErrTitleEmpty},
		{"bad_conv_id", convErrBadConvID},
		{"ids_count", fmt.Sprintf(convErrIDsCount, maxConversationDeleteBatch)},
		{"message_empty", convErrMessageEmpty},
		{"busy", convErrBusy},
	}
	for _, c := range cases {
		assertKoreanError(t, c.name, c.msg)
	}
}

// TestDecodeConversationRequestTooLargeLocalized は、リクエスト本文の超過経路を実際の HTTP 応答
// 本文まで検査する。decodeConversationRequest は Server（DB）を通らないパッケージ関数なので
// DB なしで動け、定数が応答に実際に載るつながりまで確認する（リクエスト本文の超過 →
// 413 + 韓国語の文言）。
func TestDecodeConversationRequestTooLargeLocalized(t *testing.T) {
	// 64KB の上限を超える有効な JSON 本文。MaxBytesReader が読み取りの途中で上限超過を返す。
	body := `{"title":"` + strings.Repeat("a", maxConversationRequestBytes+1024) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/conversations", strings.NewReader(body))
	rec := httptest.NewRecorder()
	var dst struct {
		Title string `json:"title"`
	}
	if decodeConversationRequest(rec, req, &dst) {
		t.Fatal("본문이 한도를 넘었는데 decodeConversationRequest 가 true 를 돌려줬다")
	}
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("상태 코드 = %d, 기대 = %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
	var resp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("응답 JSON 파싱 실패: %v (본문=%q)", err, rec.Body.String())
	}
	if resp.Error != convErrRequestTooLarge {
		t.Fatalf("응답 error = %q, 기대 = %q", resp.Error, convErrRequestTooLarge)
	}
	assertKoreanError(t, "decode.too_large.response", resp.Error)
}

// TestConversationDefaultTitlesLocalized は、対話の既定タイトル二つの定数（F8）が韓国語であり、互いに
// 区別されることを断言する。convDefaultTitle は生成時の既定値であり自動タイトル分岐のセンチネルなので、
// 中国語の「新对话」に戻ると、利用者が対話一覧と削除ダイアログで中国語を見ることになる。
func TestConversationDefaultTitlesLocalized(t *testing.T) {
	assertKoreanError(t, "default_title", convDefaultTitle)
	assertKoreanError(t, "attachment_title", convAttachmentTitle)
	if convDefaultTitle == convAttachmentTitle {
		t.Fatal("기본 제목과 첨부 기본 제목이 같으면 안 된다")
	}
}

// TestIsDefaultConversationTitle は、自動タイトル分岐の判定をピンする。生成時の既定値
// （convDefaultTitle）と空のタイトルは自動タイトルの対象で、利用者が付けたタイトルは対象ではない。生成時の
// 既定値とセンチネルが同じ定数なので、両者がずれて自動タイトルが付かない回帰を防ぐ。
func TestIsDefaultConversationTitle(t *testing.T) {
	if !isDefaultConversationTitle("") {
		t.Fatal("빈 제목은 자동 제목 대상이어야 한다")
	}
	if !isDefaultConversationTitle(convDefaultTitle) {
		t.Fatalf("생성 기본값 %q 는 자동 제목 대상이어야 한다", convDefaultTitle)
	}
	if isDefaultConversationTitle("사용자가 지은 제목") {
		t.Fatal("사용자가 지은 제목은 자동 제목 대상이 아니어야 한다")
	}
}

// TestConversationRetestReasonsLocalized は、再検証の終了理由三つ（F9）が韓国語であることを
// 断言する。これらの値は finding_retests.error 列に保存され、再検証パネルの item.error として
// 出るので、中国語に戻ると利用者がパネルで中国語の理由を見ることになる。
func TestConversationRetestReasonsLocalized(t *testing.T) {
	assertKoreanError(t, "retest_failed_to_start", convRetestFailedToStart)
	assertKoreanError(t, "retest_status_read_failed", convRetestStatusReadFailed)
	assertKoreanError(t, "retest_stopped_or_closed", convRetestStoppedOrClosed)
}

// TestTranscriptErrorSummaryLocalized は、活動トランスクリプトのエラーラッパー（F9）をピンする。チャットのターン
// （ラベルなし）とタスクのメインエージェント（「メインエージェント」）の二つの呼び出しが同じ「(…エラー: …)」の形で
// 出て、内側の err 原文はそのまま残り、ラッパーに中国語の漢字と全角記号があってはならない。
func TestTranscriptErrorSummaryLocalized(t *testing.T) {
	cases := []struct {
		name  string
		label string
		errm  string
		want  string
	}{
		{"chat_turn", "", "connection reset", locale.T("(오류: connection reset)", "(エラー: connection reset)")},
		{"main_agent", locale.T("메인 에이전트", "メインエージェント"), "connection reset", locale.T("(메인 에이전트 오류: connection reset)", "(メインエージェント エラー: connection reset)")},
	}
	for _, c := range cases {
		got := transcriptErrorSummary(c.label, c.errm)
		if got != c.want {
			t.Fatalf("%s: transcriptErrorSummary = %q, 기대 = %q", c.name, got, c.want)
		}
		if !strings.Contains(got, c.errm) {
			t.Fatalf("%s: err 원문이 보존되지 않았습니다: %q", c.name, got)
		}
		// 全角の括弧・コロンが ASCII に置き換わったかを確認する（F1・fluent-korean 方針）。
		if strings.ContainsAny(got, "（）：") {
			t.Fatalf("%s: 전각 부호가 남아 있습니다: %q", c.name, got)
		}
		// ラッパーのラベルにハングルがあり、中国語の漢字があってはならない（err の原文は検査対象ではなく
		// ASCII に固定する）。ラベルのないチャットのターンもハングルの「오류」を含む。
		wrapper := strings.ReplaceAll(got, c.errm, "")
		assertKoreanError(t, c.name+".wrapper", wrapper)
	}
}
