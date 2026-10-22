package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/locale"
)

// asciiStatusChangeItem は漢字のない（ASCII）状態変更項目を作る。
// ラベルが中国語に戻ると描画結果に漢字が出るので、データが漢字 0 のときだけ
// 「出力全体が漢字 0」という断定がラベルの回帰を正確に捉えられる。
func asciiStatusChangeItem() Item {
	return Item{
		FindingID:  7,
		Name:       "login-flaw",
		VulnClass:  "SQLi",
		Severity:   "high",
		Summary:    "SQL injection via q param",
		Assets:     []string{"a.example.com"},
		DetailURL:  "https://platform.example/finding/7",
		FromStatus: "pending",
		ToStatus:   "fixed",
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("카드 직렬화 실패: %v", err)
	}
	return string(b)
}

// TestFeishuItemLinesLocalized は 飞书 カード単件本文のフィールドラベル（状態変更・種類・
// 資産・概要）が韓国語で、markdown.go（F4②）と字面まで同じかを検査する。feishu.go は
// このラベルの自分用コピー（markdown の 3 チャネル共有関数ではない）を使うので、共有関数の回帰とは
// 別にこのピンがないと、飞书 の本文だけが中国語に戻る回帰を捉えられない。
func TestFeishuItemLinesLocalized(t *testing.T) {
	got := feishuItemLines(asciiStatusChangeItem())
	assertKorean(t, "feishuItemLines", got)
	for _, want := range []string{
		locale.T("**상태 변경**: 처리 대기 → 수정됨", "**状態変更**: 対応待ち → 修正済み"),
		locale.T("**유형**: SQLi", "**種類**: SQLi"),
		locale.T("**자산**: a.example.com", "**資産**: a.example.com"),
		locale.T("**개요**: SQL injection via q param", "**概要**: SQL injection via q param"),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("飞书 단건 본문에 %q 가 있어야 합니다:\n%s", want, got)
		}
	}
}

// TestFeishuCardButtonsLocalized は 飞书 カードのボタンラベル（詳細を見る・プラットフォームで全体を見る）が
// 韓国語か、カード全体に中国語の漢字がないか（ASCII データ基準）を検査する。
func TestFeishuCardButtonsLocalized(t *testing.T) {
	// 単件: 「詳細を見る」ボタン（DetailURL があるとき）
	single, _ := feishuCard(Message{Items: []Item{asciiStatusChangeItem()}})
	singleJSON := mustJSON(t, single)
	if hasHan(singleJSON) {
		t.Errorf("단건 飞书 카드에 중국어 한자가 남았습니다:\n%s", singleJSON)
	}
	if !strings.Contains(singleJSON, locale.T("상세 보기", "詳細を見る")) {
		t.Errorf("단건 飞书 카드에 '상세 보기' 버튼이 있어야 합니다:\n%s", singleJSON)
	}

	// 複数件: 「プラットフォームで全体を見る」ボタン（HomeURL があるとき）
	batch, _ := feishuCard(Message{Batch: true, HomeURL: "https://platform.example", Items: hanFreeItems(2)})
	batchJSON := mustJSON(t, batch)
	if hasHan(batchJSON) {
		t.Errorf("다건 飞书 카드에 중국어 한자가 남았습니다:\n%s", batchJSON)
	}
	if !strings.Contains(batchJSON, locale.T("플랫폼에서 전체 보기", "プラットフォームで全体を見る")) {
		t.Errorf("다건 飞书 카드에 '플랫폼에서 전체 보기' 버튼이 있어야 합니다:\n%s", batchJSON)
	}
}

// TestDingTalkActionCardButtonLocalized は 钉钉 ActionCard の「詳細を見る」ボタン（singleTitle）が
// 韓国語かを、実際の Send 経路（偽の受信端）で検査する。
func TestDingTalkActionCardButtonLocalized(t *testing.T) {
	var singleTitle string
	srv := capturePost(t, `{"errcode":0,"errmsg":"ok"}`, func(_ *testing.T, body map[string]any, _ *http.Request) {
		card, _ := body["actionCard"].(map[string]any)
		singleTitle, _ = card["singleTitle"].(string)
	})
	m := Message{Items: []Item{asciiStatusChangeItem()}}
	if _, err := (dingTalkChannel{}).Send(context.Background(), map[string]any{"webhook": srv.URL}, m); err != nil {
		t.Fatalf("투递 실패: %v", err)
	}
	if singleTitle != locale.T("상세 보기", "詳細を見る") {
		t.Errorf("钉钉 ActionCard singleTitle 은 '상세 보기' 여야 합니다, 받은 값 %q", singleTitle)
	}
}

// TestChinaPlatformValidateLocalized は 钉钉・飞书・企业微信 の設定検証エラーが韓国語で、
// "Webhook" 表記を保つかを検査する（通知設定の保存・テスト API がユーザーに見える）。
func TestChinaPlatformValidateLocalized(t *testing.T) {
	for _, kind := range []string{KindDingTalk, KindFeishu, KindWeCom} {
		ch, ok := Get(kind)
		if !ok {
			t.Fatalf("%s 채널이 등록되어 있지 않습니다", kind)
		}

		// 空の設定: 「Webhook のアドレスがありません」
		missing := ch.Validate(map[string]any{})
		if missing == nil {
			t.Fatalf("%s: 빈 설정은 검증에 실패해야 합니다", kind)
		}
		assertKorean(t, kind+" missing", missing.Error())
		if !strings.Contains(missing.Error(), "Webhook") || !strings.Contains(missing.Error(), locale.T("없습니다", "ありません")) {
			t.Errorf("%s: 누락 오류는 'Webhook 주소가 없습니다' 여야 합니다, 받은 값 %q", kind, missing)
		}

		// 不正なアドレス（ftp）: 「Webhook のアドレスが正しくありません: …」
		bad := ch.Validate(map[string]any{"webhook": "ftp://x"})
		if bad == nil {
			t.Fatalf("%s: ftp 주소는 검증에 실패해야 합니다", kind)
		}
		if hasHan(bad.Error()) {
			t.Errorf("%s: 잘못된 주소 오류에 중국어 한자가 남았습니다: %q", kind, bad)
		}
		if !strings.Contains(bad.Error(), locale.T("Webhook 주소가 올바르지 않습니다", "Webhook のアドレスが正しくありません")) {
			t.Errorf("%s: 잘못된 주소 오류는 'Webhook 주소가 올바르지 않습니다' 로 시작해야 합니다, 받은 값 %q", kind, bad)
		}
	}
}

// TestChinaPlatformSendErrorsLocalized は 钉钉・飞书・企业微信 の送信失敗理由が韓国語で
// 配信履歴（last_error）に残るかを検査する。プラットフォーム名は UI のチャネルラベル（DingTalk/Feishu/
// WeCom）に合わせる。サーバーの errmsg は ASCII なので、エラーに漢字が見えれば骨格の文言が
// 中国語に回帰したことになる。
func TestChinaPlatformSendErrorsLocalized(t *testing.T) {
	// 業務エラーコード（HTTP 200 + body の errcode/code != 0）の経路。
	bizCases := []struct {
		kind     string
		resp     string
		wantSubs []string
	}{
		{KindDingTalk, `{"errcode":310000,"errmsg":"keyword not matched"}`, []string{locale.T("DingTalk에서 오류가 발생했습니다", "DingTalk でエラーが発生しました"), "310000"}},
		{KindFeishu, `{"code":19021,"msg":"sign error"}`, []string{locale.T("Feishu에서 오류가 발생했습니다", "Feishu でエラーが発生しました"), "19021"}},
		{KindWeCom, `{"errcode":45009,"errmsg":"freq out of limit"}`, []string{locale.T("WeCom 요청이 제한되었습니다", "WeCom のリクエストが制限されました"), "45009"}},
		{KindWeCom, `{"errcode":93000,"errmsg":"invalid webhook"}`, []string{locale.T("WeCom에서 오류가 발생했습니다", "WeCom でエラーが発生しました"), "93000"}},
	}
	for _, tc := range bizCases {
		srv := capturePost(t, tc.resp, nil)
		ch, ok := Get(tc.kind)
		if !ok {
			t.Fatalf("%s 채널이 등록되어 있지 않습니다", tc.kind)
		}
		_, err := ch.Send(context.Background(), map[string]any{"webhook": srv.URL}, singleMsg())
		if err == nil {
			t.Fatalf("%s: %s 응답은 오류여야 합니다", tc.kind, tc.resp)
		}
		if hasHan(err.Error()) {
			t.Errorf("%s: 발송 오류에 중국어 한자가 남았습니다: %q", tc.kind, err)
		}
		for _, sub := range tc.wantSubs {
			if !strings.Contains(err.Error(), sub) {
				t.Errorf("%s: 발송 오류에 %q 가 있어야 합니다, 받은 값 %q", tc.kind, sub, err)
			}
		}
	}

	// 応答が JSON でないときの解析失敗経路: 「<プラットフォーム> のレスポンスを解釈できませんでした」。
	parseCases := []struct {
		kind     string
		platform string
	}{
		{KindDingTalk, "DingTalk"},
		{KindFeishu, "Feishu"},
		{KindWeCom, "WeCom"},
	}
	for _, pc := range parseCases {
		srv := capturePost(t, `not-json`, nil)
		ch, ok := Get(pc.kind)
		if !ok {
			t.Fatalf("%s 채널이 등록되어 있지 않습니다", pc.kind)
		}
		_, err := ch.Send(context.Background(), map[string]any{"webhook": srv.URL}, singleMsg())
		if err == nil {
			t.Fatalf("%s: JSON 이 아닌 응답은 오류여야 합니다", pc.kind)
		}
		want := pc.platform + locale.T(" 응답을 해석하지 못했습니다", " のレスポンスを解釈できませんでした")
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: 파싱 실패 오류에 %q 가 있어야 합니다, 받은 값 %q", pc.kind, want, err)
		}
	}
}
