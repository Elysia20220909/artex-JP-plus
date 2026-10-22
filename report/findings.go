package report

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/locale"
)

// 脆弱性ページの「エクスポート」用レンダリング。複数件の findings テーブル行を要約 Markdown、
// 個別 Markdown、または CSV にレンダリングする。JSON は server 層が DTO で直接直列化するため
// ここでは扱わない。

// sortFindingsForExport は深刻度の降順、その次に時刻の逆順で並べる。要約レポートのグループ化と同じである。
func sortFindingsForExport(fs []*db.DBFinding) {
	sort.SliceStable(fs, func(i, j int) bool {
		ri, rj := sevRank[fs[i].Severity], sevRank[fs[j].Severity]
		if ri != rj {
			return ri < rj // sevRank は値が小さいほど深刻である
		}
		return fs[i].CreatedAt.After(fs[j].CreatedAt)
	})
}

// findingTitle は脆弱性の人が読める題名を選ぶ。名前 → 種類 → 「未分類」。
func findingTitle(f *db.DBFinding) string {
	return nz(f.Name, nz(f.VulnClass, locale.T("미분류", "未分類")))
}

// FindingsMarkdown は複数件の findings を一つの要約レポートにまとめる（要約 + 深刻度別の
// グループ化。各件は種類／状態／所属タスク／証跡／詳細レポートを含む）。
func FindingsMarkdown(fs []*db.DBFinding, generatedAt time.Time) string {
	items := append([]*db.DBFinding(nil), fs...)
	sortFindingsForExport(items)

	var b strings.Builder
	b.WriteString(locale.T("# 취약점 요약 보고서\n\n", "# 脆弱性の要約レポート\n\n"))
	fmt.Fprintf(&b, locale.T("- **생성 시각**: %s\n", "- **作成日時**: %s\n"), generatedAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, locale.T("- **취약점 총계**: %d건\n\n", "- **脆弱性の合計**: %d件\n\n"), len(items))

	// 要約: 深刻度別の集計。
	counts := map[string]int{}
	for _, f := range items {
		counts[f.Severity]++
	}
	b.WriteString(locale.T("## 요약\n\n", "## 要約\n\n"))
	b.WriteString(locale.T("| 심각도 | 개수 |\n| --- | --- |\n", "| 深刻度 | 件数 |\n| --- | --- |\n"))
	for _, s := range []struct{ key, label string }{
		{"critical", locale.T("심각", "緊急")}, {"high", locale.T("높음", "高")}, {"medium", locale.T("중간", "中")}, {"low", locale.T("낮음", "低")},
	} {
		fmt.Fprintf(&b, "| %s | %d |\n", s.label, counts[s.key])
	}
	b.WriteString("\n")

	if len(items) == 0 {
		b.WriteString(locale.T("_일치하는 취약점이 없습니다._\n", "_一致する脆弱性はありません。_\n"))
		return b.String()
	}

	b.WriteString(locale.T("## 취약점 상세\n\n", "## 脆弱性の詳細\n\n"))
	for i, f := range items {
		fmt.Fprintf(&b, "### %d. [%s] %s\n\n", i+1, strings.ToUpper(nz(f.Severity, "info")), findingTitle(f))
		if f.VulnClass != "" {
			fmt.Fprintf(&b, locale.T("- **유형**: %s\n", "- **種類**: %s\n"), f.VulnClass)
		}
		fmt.Fprintf(&b, locale.T("- **상태**: %s\n", "- **状態**: %s\n"), nz(f.Status, "pending"))
		if desc := strings.TrimSpace(f.TaskDescription); desc != "" {
			fmt.Fprintf(&b, locale.T("- **소속 작업**: %s\n", "- **所属タスク**: %s\n"), desc)
		}
		fmt.Fprintf(&b, locale.T("- **발견 시각**: %s\n\n", "- **発見日時**: %s\n\n"), f.CreatedAt.Format("2006-01-02 15:04:05"))
		if s := strings.TrimSpace(f.Summary); s != "" {
			fmt.Fprintf(&b, "%s\n\n", s)
		}
		if e := strings.TrimSpace(f.Evidence); e != "" {
			fmt.Fprintf(&b, locale.T("**증거:**\n\n```\n%s\n```\n\n", "**証跡:**\n\n```\n%s\n```\n\n"), e)
		}
		if rep := strings.TrimSpace(f.Report); rep != "" {
			b.WriteString(locale.T("**상세 보고서:**\n\n", "**詳細レポート:**\n\n"))
			b.WriteString(rep)
			b.WriteString("\n\n")
		}
		b.WriteString(findingTrafficMarkdown(f, false))
		b.WriteString("---\n\n")
	}
	return b.String()
}

// SingleFindingMarkdown は個別の脆弱性を独立した Markdown 一件にレンダリングする（「脆弱性一件につきファイル一つ」の束で使う）。
func SingleFindingMarkdown(f *db.DBFinding, generatedAt time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# [%s] %s\n\n", strings.ToUpper(nz(f.Severity, "info")), findingTitle(f))
	if f.VulnClass != "" {
		fmt.Fprintf(&b, locale.T("- **유형**: %s\n", "- **種類**: %s\n"), f.VulnClass)
	}
	fmt.Fprintf(&b, locale.T("- **심각도**: %s\n", "- **深刻度**: %s\n"), nz(f.Severity, "info"))
	fmt.Fprintf(&b, locale.T("- **상태**: %s\n", "- **状態**: %s\n"), nz(f.Status, "pending"))
	if desc := strings.TrimSpace(f.TaskDescription); desc != "" {
		fmt.Fprintf(&b, locale.T("- **소속 작업**: %s\n", "- **所属タスク**: %s\n"), desc)
	}
	fmt.Fprintf(&b, locale.T("- **발견 시각**: %s\n", "- **発見日時**: %s\n"), f.CreatedAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, locale.T("- **생성 시각**: %s\n\n", "- **作成日時**: %s\n\n"), generatedAt.Format("2006-01-02 15:04:05"))
	if s := strings.TrimSpace(f.Summary); s != "" {
		fmt.Fprintf(&b, locale.T("## 개요\n\n%s\n\n", "## 概要\n\n%s\n\n"), s)
	}
	if e := strings.TrimSpace(f.Evidence); e != "" {
		fmt.Fprintf(&b, locale.T("## 증거\n\n```\n%s\n```\n\n", "## 証跡\n\n```\n%s\n```\n\n"), e)
	}
	if rep := strings.TrimSpace(f.Report); rep != "" {
		b.WriteString(locale.T("## 상세 보고서\n\n", "## 詳細レポート\n\n"))
		b.WriteString(rep)
		b.WriteString("\n")
	}
	b.WriteString(findingTrafficMarkdown(f, true))
	return b.String()
}

var unsafeFilenameChars = regexp.MustCompile(`[^\p{Han}\p{L}\p{N}._-]+`)

// FindingFilename は「脆弱性一件につきファイル一つ」のために安全な .md ファイル名を生成する。
// 例: `critical_SQLインジェクション_#123.md`。パス区切りと制御文字を除き、zip 内の異常なパスを防ぐ。
func FindingFilename(f *db.DBFinding) string {
	sev := nz(f.Severity, "info")
	title := findingTitle(f)
	name := fmt.Sprintf("%s_%s_#%d", sev, title, f.ID)
	name = unsafeFilenameChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, "._")
	if name == "" {
		name = fmt.Sprintf("finding_%d", f.ID)
	}
	// 防御的な処理: パスをもう一度剥がして zip slip を遮断する。
	name = path.Base(name)
	if len(name) > 120 {
		name = name[:120]
	}
	return name + ".md"
}

// FindingsCSV は複数件の findings を CSV にレンダリングする（UTF-8 BOM 付き。Excel がハングルを
// 正しく認識するように）。長い report/evidence の全文は入れず、要約向きのフィールドだけを入れる。
// 全文が必要なら Markdown/JSON で書き出す。
func FindingsCSV(fs []*db.DBFinding) []byte {
	items := append([]*db.DBFinding(nil), fs...)
	sortFindingsForExport(items)

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"ID", locale.T("이름", "名前"), locale.T("유형", "種類"), locale.T("심각도", "深刻度"), locale.T("상태", "状態"), locale.T("소속 작업", "所属タスク"), locale.T("발견 시각", "発見日時"), locale.T("개요", "概要"), locale.T("트래픽 증거 개수", "トラフィック証跡の件数"), locale.T("트래픽 증거 ID", "トラフィック証跡 ID")})
	for _, f := range items {
		_ = w.Write([]string{
			fmt.Sprintf("%d", f.ID),
			findingTitle(f),
			f.VulnClass,
			nz(f.Severity, "info"),
			nz(f.Status, "pending"),
			f.TaskDescription,
			f.CreatedAt.Format("2006-01-02 15:04:05"),
			strings.TrimSpace(f.Summary),
			fmt.Sprint(len(f.TrafficBindings)), findingTrafficIDs(f),
		})
	}
	w.Flush()
	return buf.Bytes()
}

func findingTrafficIDs(f *db.DBFinding) string {
	ids := make([]string, 0, len(f.TrafficBindings))
	for _, b := range f.TrafficBindings {
		ids = append(ids, fmt.Sprint(b.ID))
	}
	return strings.Join(ids, ",")
}

func findingTrafficMarkdown(f *db.DBFinding, attachments bool) string {
	stale := f.Report != "" && f.EvidenceVersion != f.ReportEvidenceVersion
	if len(f.TrafficBindings) == 0 && !stale {
		return ""
	}
	var out strings.Builder
	out.WriteString(locale.T("\n## 관련 트래픽 증거\n\n", "\n## 関連するトラフィック証跡\n\n"))
	fmt.Fprintf(&out, locale.T("증거 버전: %d, 바인딩 개수: %d.\n\n", "証跡のバージョン: %d、バインディング数: %d。\n\n"), f.EvidenceVersion, len(f.TrafficBindings))
	if stale {
		out.WriteString(locale.T("증거가 변경되어 상세 보고서를 갱신해야 합니다.\n\n", "証跡が変更されたため、詳細レポートを更新する必要があります。\n\n"))
	}
	for i, b := range f.TrafficBindings {
		fmt.Fprintf(&out, locale.T("%d. **증거 #%d · %s**: `%s %s`, 상태 코드 %d\n", "%d. **証跡 #%d · %s**: `%s %s`、ステータスコード %d\n"), i+1, b.ID, b.Role, b.Snapshot.Method, strings.ReplaceAll(b.Snapshot.URL, "`", "%60"), b.Snapshot.Status)
		if b.Note != "" {
			fmt.Fprintf(&out, "   %s\n", strings.ReplaceAll(b.Note, "\n", "\n   "))
		}
		if attachments {
			fmt.Fprintf(&out, locale.T("   [요청 메시지](evidence/%d/%d/request.http) · [응답 메시지](evidence/%d/%d/response.http)\n", "   [リクエストメッセージ](evidence/%d/%d/request.http) · [レスポンスメッセージ](evidence/%d/%d/response.http)\n"), f.ID, b.ID, f.ID, b.ID)
		}
	}
	out.WriteString("\n")
	return out.String()
}
