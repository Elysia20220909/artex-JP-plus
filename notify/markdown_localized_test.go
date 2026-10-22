package notify

import (
	"strings"
	"testing"

	"github.com/Autumn-27/artex/locale"
)

// hanFreeItems は CJK 漢字のない項目（ASCII の件名・種類・要約）だけを作る。
// ラベルが中国語に戻ると描画結果全体に漢字が出るので、データが
// 漢字 0 のときだけ「出力全体が漢字 0」という断定がラベルの回帰を正確に捉えられる。
func hanFreeItems(n int) []Item {
	items := make([]Item, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, Item{
			FindingID: int64(i + 1),
			Name:      "login-flaw",
			VulnClass: "SQLi",
			Severity:  "high",
			Summary:   "SQL injection via q param",
			Assets:    []string{"a.example.com"},
		})
	}
	return items
}

// TestMarkdownTitleLocalized は markdown 系チャネル（dingtalk・wecom）と件名を
// 共有する feishu・html・telegram・webhook が一緒に使う markdownTitle が韓国語かを
// 検査する。一つでも中国語に戻ると、この五チャネルの件名がすべて混在する。
func TestMarkdownTitleLocalized(t *testing.T) {
	// 複数件（汇总）: 「脆弱性のまとめ · 全N件」
	got := markdownTitle(Message{Batch: true, Items: hanFreeItems(3)})
	assertKorean(t, "markdownTitle(batch)", got)
	if !strings.Contains(got, locale.T("취약점 요약", "脆弱性のまとめ")) || !strings.Contains(got, locale.T("총 3건", "全3件")) {
		t.Errorf("다건 제목이 '취약점 요약 · 총 3건' 형태여야 합니다, 받은 값 %q", got)
	}
	// 項目なし: 「脆弱性の通知」
	empty := markdownTitle(Message{})
	assertKorean(t, "markdownTitle(empty)", empty)
	if empty != locale.T("취약점 알림", "脆弱性の通知") {
		t.Errorf("빈 메시지 제목은 '취약점 알림' 이어야 합니다, 받은 값 %q", empty)
	}
}

// TestMarkdownBatchIntroLocalized はダイジェスト前文（時間窓・件数・超過の案内）が
// 韓国語かを検査する。項目データは漢字 0 なので、出力に漢字が見えれば前文の
// 文言が中国語に回帰したことになる。
func TestMarkdownBatchIntroLocalized(t *testing.T) {
	items := hanFreeItems(3)

	// 時間窓あり: 「直近N分間の新規脆弱性 N件」
	win := markdownBatchIntro(Message{Batch: true, WindowMinutes: 30}, items, 3)
	if hasHan(win) {
		t.Errorf("시간창 머리말에 중국어 한자가 남았습니다: %q", win)
	}
	if !strings.Contains(win, locale.T("최근 30분간", "直近30分間")) || !strings.Contains(win, locale.T("신규 취약점 3건", "新規脆弱性 3件")) {
		t.Errorf("시간창 머리말이 '최근 30분간 신규 취약점 3건' 형태여야 합니다, 받은 값 %q", win)
	}

	// 時間窓なし: 「新規脆弱性 N件」（分間の表記なし）
	noWin := markdownBatchIntro(Message{Batch: true}, items, 3)
	if hasHan(noWin) {
		t.Errorf("머리말에 중국어 한자가 남았습니다: %q", noWin)
	}
	if !strings.Contains(noWin, locale.T("신규 취약점 3건", "新規脆弱性 3件")) || strings.Contains(noWin, locale.T("분간", "分間")) {
		t.Errorf("시간창 없는 머리말은 '신규 취약점 3건'(분간 표기 없음)이어야 합니다, 받은 값 %q", noWin)
	}

	// 一部だけ入ったとき: 「（このメッセージには先頭の N 件のみ … 残りの N 件は次のメッセージで …）」
	trunc := markdownBatchIntro(Message{Batch: true, WindowMinutes: 30}, items, 5)
	if hasHan(trunc) {
		t.Errorf("초과 안내에 중국어 한자가 남았습니다: %q", trunc)
	}
	for _, want := range []string{locale.T("앞 3건만", "先頭の3件のみ"), locale.T("나머지 2건", "残りの2件"), locale.T("다음 메시지에서", "次のメッセージで")} {
		if !strings.Contains(trunc, want) {
			t.Errorf("초과 안내에 %q 가 있어야 합니다, 받은 값 %q", want, trunc)
		}
	}
}

// TestWriteItemLabelsLocalized は単件詳細の描画（markdown の 3 チャネル共有経路）の
// フィールドラベル（状態変更・種類・資産・概要）と詳細リンクが韓国語かを検査する。
func TestWriteItemLabelsLocalized(t *testing.T) {
	it := Item{
		Name:       "login-flaw",
		VulnClass:  "SQLi",
		Severity:   "high",
		Summary:    "SQL injection via q param",
		Assets:     []string{"a.example.com"},
		DetailURL:  "https://platform.example/finding/1",
		FromStatus: "pending",
		ToStatus:   "fixed",
	}
	var b strings.Builder
	writeItem(&b, it, "", true)
	got := b.String()

	assertKorean(t, "writeItem(single)", got)
	for _, want := range []string{
		locale.T("**상태 변경**: 처리 대기 → 수정됨", "**状態変更**: 対応待ち → 修正済み"),
		locale.T("**유형**: SQLi", "**種類**: SQLi"),
		locale.T("**자산**: a.example.com", "**資産**: a.example.com"),
		locale.T("**개요**: SQL injection via q param", "**概要**: SQL injection via q param"),
		locale.T("[상세 보기](https://platform.example/finding/1)", "[詳細を見る](https://platform.example/finding/1)"),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("단건 렌더에 %q 가 있어야 합니다:\n%s", want, got)
		}
	}
}

// TestMarkdownBodyFooterLocalized は複数件本文の末尾にあるプラットフォーム入口リンクが
// 韓国語かを検査する（HomeURL があるときだけ付く）。
func TestMarkdownBodyFooterLocalized(t *testing.T) {
	m := Message{Batch: true, HomeURL: "https://platform.example", Items: hanFreeItems(2)}
	body, kept := markdownBody(m, 0)
	if kept != 2 {
		t.Fatalf("한도 없음(0)이면 2건 모두 담겨야 합니다, 받은 값 %d", kept)
	}
	if !strings.Contains(body, locale.T("[플랫폼에서 전체 보기](https://platform.example)", "[プラットフォームで全体を見る](https://platform.example)")) {
		t.Errorf("본문 끝에 '플랫폼에서 전체 보기' 링크가 있어야 합니다:\n%s", body)
	}
}
