package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// F3b(update.go): セルフアップデートエンドポイントのユーザー向け文言が韓国語であることを守る回帰テスト。
// フロントエンド（system/settings の update-card）が progress.message・reason・writeErr の本文をそのまま
// 描画するので、この文言が中国語に戻るとアップデート画面に中国語のトーストと進行メッセージが再び出る。
// assertKoreanError・decodeErrorField ヘルパーは、先行する F3b テストファイル（同じ package server）から再利用する。

func TestUpdateMessageConstantsLocalized(t *testing.T) {
	assertKoreanError(t, "updateMsgPreparing", updateMsgPreparing)
	assertKoreanError(t, "updateMsgFailed", updateMsgFailed)
	assertKoreanError(t, "updateMsgStaged", updateMsgStaged)
	assertKoreanError(t, "updateErrInProgress", updateErrInProgress)
	assertKoreanError(t, "updateErrRollbackInProgress", updateErrRollbackInProgress)

	// 書式文字列の定数は、プレースホルダーを埋めてから検査する（%q/%s が置換され、漢字は 0）。
	notRelease := fmt.Sprintf(updateErrNotReleaseFmt, "v0.0.0-dev")
	assertKoreanError(t, "updateErrNotReleaseFmt", notRelease)
	if !strings.Contains(notRelease, "v0.0.0-dev") {
		t.Fatalf("updateErrNotReleaseFmt: 버전 플레이스홀더가 치환되지 않았습니다: %q", notRelease)
	}
	latest := fmt.Sprintf(updateErrAlreadyLatestFmt, "v1.2.3")
	assertKoreanError(t, "updateErrAlreadyLatestFmt", latest)
	if !strings.Contains(latest, "v1.2.3") {
		t.Fatalf("updateErrAlreadyLatestFmt: 버전 플레이스홀더가 치환되지 않았습니다: %q", latest)
	}
}

// begin/finish が SSE で出す進行メッセージが韓国語の定数に設定されるかを、実際のコード経路で確認する。
// グローバルな updHub の汚染を避けるため、ローカルインスタンスを使う（DB・ネットワークは不要）。
func TestUpdateProgressMessagesLocalized(t *testing.T) {
	h := &updateHub{subs: map[chan updateProgress]struct{}{}}

	if !h.begin("v1.2.3") {
		t.Fatal("begin 은 최초 호출에서 true 여야 합니다")
	}
	cur, running := h.snapshot()
	if !running {
		t.Fatal("begin 후 running 이어야 합니다")
	}
	if cur.Message != updateMsgPreparing {
		t.Fatalf("준비 중 메시지 불일치: %q", cur.Message)
	}
	if h.begin("v1.2.4") {
		t.Fatal("진행 중이면 begin 은 false 여야 합니다")
	}

	h.finish(errors.New("다운로드 실패"))
	cur, running = h.snapshot()
	if running {
		t.Fatal("finish 후 running 이 해제돼야 합니다")
	}
	if cur.Message != updateMsgFailed {
		t.Fatalf("실패 메시지 불일치: %q", cur.Message)
	}

	h.finish(nil)
	cur, _ = h.snapshot()
	if cur.Message != updateMsgStaged {
		t.Fatalf("준비 완료 메시지 불일치: %q", cur.Message)
	}
}

// updateRollback の「進行中のためロールバック不可」409 応答が韓国語かを、DB なしの実際の HTTP で確認する。
func TestUpdateRollbackInProgressLocalized(t *testing.T) {
	updHub.mu.Lock()
	prev := updHub.running
	updHub.running = true
	updHub.mu.Unlock()
	defer func() {
		updHub.mu.Lock()
		updHub.running = prev
		updHub.mu.Unlock()
	}()

	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/update/rollback", nil)
	rec := httptest.NewRecorder()
	s.updateRollback(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("상태 코드 409 기대, 실제 %d (본문 %s)", rec.Code, rec.Body.Bytes())
	}
	msg := decodeErrorField(t, rec.Body.Bytes())
	assertKoreanError(t, "updateRollback 진행 중 409", msg)
	if msg != updateErrRollbackInProgress {
		t.Fatalf("롤백 거부 문구 불일치: %q", msg)
	}
}
