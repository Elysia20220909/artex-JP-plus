package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/locale"
)

// findings_groups.go の利用者に見える文言を韓国語のまま保つ回帰防御テストである。
// 韓国語の判定は F3a が作った assertKoreanError（ハングルを含む・中国語の漢字 0）を再利用する。

// TestDeepenFindingBodyTooLargeLocalized は、本文超過（413）の応答が韓国語であることを実際の HTTP で
// 確認する。この経路は MaxBytesReader のデコード段階で返り、s.m.pg（DB）に届く前に終わるので
// 空の Server でも最後まで動く。
func TestDeepenFindingBodyTooLargeLocalized(t *testing.T) {
	s := &Server{}
	body := `{"description":"` + strings.Repeat("a", 33<<10) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/exploration/findings/1/deepen", strings.NewReader(body))
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()
	s.deepenFinding(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("상태 코드 = %d, 기대 = %d (본문 %q)", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
	}
	var resp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("응답 JSON 파싱 실패: %v (본문 %q)", err, rec.Body.String())
	}
	var want = locale.T("요청 본문이 너무 큽니다", "リクエスト本文が大きすぎます")
	if resp.Error != want {
		t.Fatalf("응답 문구 = %q, 기대 = %q", resp.Error, want)
	}
	assertKoreanError(t, "body_too_large", resp.Error)
}

// TestFindingFollowUpAuditSummaryLocalized は、後続意図の活動要約定数が韓国語であることを断言する。
// この要約を保存する AddFindingFollowUpIntent は DB トランザクションが必要で、DB のないこのホストでは
// 最後まで進めないので定数そのものを断言する。この文言は、エージェントが読む意図 payload（利用者が
// 入力した description）とは分かれ、活動タイムラインの表示専用の要約である。
func TestFindingFollowUpAuditSummaryLocalized(t *testing.T) {
	assertKoreanError(t, "follow_up_summary", auditFindingFollowUpSummary)
}
