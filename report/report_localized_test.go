package report

import (
	"encoding/json"
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/locale/localetest"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// containsHan は文字列に CJK 漢字（中国語）が混ざっていれば true を返す。
// ハングル（unicode.Hangul）・英字・数字・記号は漢字ではないので引っかからない。
func containsHan(s string) (rune, bool) { return localetest.FirstLeak(s) }

func sampleFindingNode(t *testing.T) *db.Node {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"vulnclass": "SQL Injection",
		"name":      "로그인 폼 SQL 주입",
		"severity":  "high",
		"summary":   "로그인 파라미터에서 오류 기반 SQL 주입이 확인되었습니다.",
		"evidence":  map[string]string{"poc": "' OR '1'='1"},
	})
	if err != nil {
		t.Fatalf("payload 직렬화 실패: %v", err)
	}
	return &db.Node{ID: 1, Kind: "finding", Payload: payload}
}

func sampleDBFinding() *db.DBFinding {
	return &db.DBFinding{
		ID:              123,
		VulnClass:       "SQL Injection",
		Name:            "로그인 폼 SQL 주입",
		Severity:        "high",
		Summary:         "로그인 파라미터에서 오류 기반 SQL 주입이 확인되었습니다.",
		Evidence:        "' OR '1'='1",
		Status:          "confirmed",
		Report:          "상세 분석 본문.",
		CreatedAt:       time.Date(2026, 10, 4, 2, 30, 0, 0, time.UTC),
		EvidenceVersion: 2,
		TaskDescription: "데모 대상 침투 테스트",
		TrafficBindings: []db.FindingTrafficBinding{
			{
				ID:   9,
				Role: "request",
				Note: "주입 페이로드 전송 지점",
				Snapshot: db.TrafficEvidenceSnapshot{
					Method: "POST",
					URL:    "https://sandbox.local/login",
					Status: 200,
				},
			},
		},
	}
}

// TestReportMarkdownLocalized は探索グラフのレポート（report.Markdown）の骨格が韓国語で、
// 中国語の漢字がまったくないことを検証する。
func TestReportMarkdownLocalized(t *testing.T) {
	out := Markdown(Input{
		Title:       "데모 작업",
		Goal:        "샌드박스 전수 점검",
		GeneratedAt: time.Date(2026, 10, 4, 2, 30, 0, 0, time.UTC),
		AssetCounts: map[string]int{"host": 2, "url": 5},
		Findings:    []*db.Node{sampleFindingNode(t)},
	})
	if r, ok := containsHan(out); ok {
		t.Fatalf("보고서 골격에 중국어 한자 %q 가 남아 있다:\n%s", string(r), out)
	}
	for _, want := range []string{
		locale.T("# 침투 테스트 보고서: ", "# ペネトレーションテスト報告書: ") + "데모 작업",
		locale.T("- **작업 목표**: ", "- **タスクの目標**: ") + "샌드박스 전수 점검",
		locale.T("- **생성 시각**:", "- **作成日時**:"),
		locale.T("## 요약", "## 要約"),
		locale.T("- 확인된 취약점: **1**건", "- 確認された脆弱性: **1**件"),
		locale.T("## 취약점", "## 脆弱性"),
		locale.T("**PoC / 증거:**", "**PoC / 証跡:**"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("보고서 골격에 %q 가 없다", want)
		}
	}
}

// TestReportMarkdownEmptyLocalized は脆弱性がないときの案内文言が韓国語であることを検証する。
func TestReportMarkdownEmptyLocalized(t *testing.T) {
	out := Markdown(Input{Title: "빈 작업", GeneratedAt: time.Now()})
	if r, ok := containsHan(out); ok {
		t.Fatalf("빈 보고서에 중국어 한자 %q 가 남아 있다:\n%s", string(r), out)
	}
	if !strings.Contains(out, locale.T("_이번에 확인된 취약점이 없습니다._", "_今回確認された脆弱性はありません。_")) {
		t.Errorf("빈 보고서 안내 문구가 한국어가 아니다:\n%s", out)
	}
}

// TestFindingsMarkdownLocalized は脆弱性の要約／詳細 Markdown エクスポートの骨格と深刻度ラベルが
// 韓国語で、中国語の漢字がないことを検証する。
func TestFindingsMarkdownLocalized(t *testing.T) {
	f := sampleDBFinding()
	out := FindingsMarkdown([]*db.DBFinding{f}, time.Date(2026, 10, 4, 2, 30, 0, 0, time.UTC))
	if r, ok := containsHan(out); ok {
		t.Fatalf("취약점 요약 보고서에 중국어 한자 %q 가 남아 있다:\n%s", string(r), out)
	}
	for _, want := range []string{
		locale.T("# 취약점 요약 보고서", "# 脆弱性の要約レポート"),
		locale.T("- **생성 시각**:", "- **作成日時**:"),
		locale.T("- **취약점 총계**: 1건", "- **脆弱性の合計**: 1件"),
		locale.T("## 요약", "## 要約"),
		locale.T("| 심각도 | 개수 |", "| 深刻度 | 件数 |"),
		locale.T("| 심각 |", "| 緊急 |"), locale.T("| 높음 |", "| 高 |"), locale.T("| 중간 |", "| 中 |"), locale.T("| 낮음 |", "| 低 |"), // 深刻度ラベル（UI status.severity と同じ）
		locale.T("## 취약점 상세", "## 脆弱性の詳細"),
		locale.T("- **유형**: ", "- **種類**: ") + "SQL Injection",
		locale.T("- **상태**: ", "- **状態**: ") + "confirmed",
		locale.T("- **소속 작업**: ", "- **所属タスク**: ") + "데모 대상 침투 테스트",
		locale.T("- **발견 시각**:", "- **発見日時**:"),
		locale.T("**증거:**", "**証跡:**"),
		locale.T("**상세 보고서:**", "**詳細レポート:**"),
		locale.T("## 관련 트래픽 증거", "## 関連するトラフィック証跡"),
		locale.T("증거 버전: 2, 바인딩 개수: 1.", "証跡のバージョン: 2、バインディング数: 1。"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("요약 보고서에 %q 가 없다", want)
		}
	}

	single := SingleFindingMarkdown(f, time.Date(2026, 10, 4, 2, 30, 0, 0, time.UTC))
	if r, ok := containsHan(single); ok {
		t.Fatalf("단건 보고서에 중국어 한자 %q 가 남아 있다:\n%s", string(r), single)
	}
	for _, want := range []string{
		locale.T("- **심각도**: ", "- **深刻度**: ") + "high",
		locale.T("## 개요", "## 概要"),
		locale.T("## 증거", "## 証跡"),
		locale.T("## 상세 보고서", "## 詳細レポート"),
		locale.T("[요청 메시지](evidence/123/9/request.http)", "[リクエストメッセージ](evidence/123/9/request.http)"),
		locale.T("[응답 메시지](evidence/123/9/response.http)", "[レスポンスメッセージ](evidence/123/9/response.http)"),
	} {
		if !strings.Contains(single, want) {
			t.Errorf("단건 보고서에 %q 가 없다", want)
		}
	}
}

// TestFindingsCSVLocalized は CSV エクスポートのヘッダーが韓国語で、中国語の漢字がないことを検証する。
// （BOM の後ろのヘッダー行だけが韓国語であればよい。データの値は原文のまま残す。）
func TestFindingsCSVLocalized(t *testing.T) {
	raw := FindingsCSV([]*db.DBFinding{sampleDBFinding()})
	out := strings.TrimPrefix(string(raw), "\xEF\xBB\xBF")
	header := strings.SplitN(out, "\n", 2)[0]
	if r, ok := containsHan(header); ok {
		t.Fatalf("CSV 헤더에 중국어 한자 %q 가 남아 있다: %s", string(r), header)
	}
	for _, col := range []string{"ID",
		locale.T("이름", "名前"), locale.T("유형", "種類"), locale.T("심각도", "深刻度"), locale.T("상태", "状態"),
		locale.T("소속 작업", "所属タスク"), locale.T("발견 시각", "発見日時"), locale.T("개요", "概要"),
		locale.T("트래픽 증거 개수", "トラフィック証跡の件数"), locale.T("트래픽 증거 ID", "トラフィック証跡 ID")} {
		if !strings.Contains(header, col) {
			t.Errorf("CSV 헤더에 %q 열이 없다: %s", col, header)
		}
	}
}
