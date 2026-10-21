package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Autumn-27/artex/investigation"
	"github.com/Autumn-27/artex/locale"
	actool "github.com/Autumn-27/norma/tool"
)

type investigatorPlanInput struct {
	Action       string   `json:"action"`
	Reason       string   `json:"reason"`
	Hypothesis   string   `json:"hypothesis"`
	Objective    string   `json:"objective"`
	EvidenceRefs []string `json:"evidence_refs"`
	NeededLogs   []string `json:"needed_logs"`
	NextSteps    []string `json:"next_steps"`
}

func certDecode(in json.RawMessage, out any) error {
	if len(in) > 16000 {
		return investigation.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(in))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return investigation.ErrInvalid
	}
	return nil
}
func certArray(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "string"}}
}
func certObject(props map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}
func (r *investigatorRun) validateRefs(refs []string, require bool) error {
	if (require && len(refs) == 0) || len(refs) > 10 {
		return errors.New(locale.T("1~10개의 실제 근거 ref가 필요합니다", "実際の根拠 ref が1~10件必要です"))
	}
	for _, ref := range refs {
		if !r.seen[ref] {
			return errors.New(locale.T("이번 실행에서 읽지 않은 근거 ref입니다", "今回の実行で読み取っていない根拠 ref です"))
		}
	}
	return nil
}

func (r *investigatorRun) planTool() actool.CoreTool {
	return writeTool("plan_investigation", locale.T("조사 가설과 다음 작업 하나를 결정하거나 증거 부족·조사 완료로 중단합니다. 근거가 바뀌면 재계획하고 기존 작업은 반복하지 마세요.", "調査の仮説と次の作業を1つ決めるか、証拠不足・調査完了として中断します。根拠が変わったら再計画し、既存の作業は繰り返さないでください。"), certObject(map[string]any{
		"action": map[string]any{"type": "string", "enum": []string{"investigate", "complete", "insufficient_data"}}, "reason": str(locale.T("현재 증거로 이 결정을 내린 이유", "現在の証拠でこの決定をした理由")), "hypothesis": str(locale.T("아직 확인되지 않은 조건부 가설", "まだ確認されていない条件付きの仮説")), "objective": str(locale.T("작업자가 로그로 확인할 구체적인 행동", "作業担当がログで確認する具体的な行動")), "evidence_refs": certArray(locale.T("이미 확인한 원본 근거 ref; 첫 계획에는 비워두세요", "すでに確認した元の根拠 ref; 最初の計画では空にしてください")), "needed_logs": certArray(locale.T("부족한 로그와 필요한 필드", "不足しているログと必要なフィールド")), "next_steps": certArray(locale.T("남은 조사 및 탐지 개선 제안", "残りの調査と検知改善の提案")),
	}, "action", "reason"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		if err := ctx.Err(); err != nil {
			return actool.Errorf(locale.T("조사가 종료되었습니다", "調査は終了しました")), nil
		}
		var a investigatorPlanInput
		if err := certDecode(in, &a); err != nil {
			return actool.Errorf(locale.T("계획 입력 형식이 올바르지 않습니다", "計画の入力形式が正しくありません")), nil
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.decision != nil {
			return actool.Errorf(locale.T("이번 회차의 계획은 이미 제출되었습니다. 새 계획은 다음 회차에서 제출하세요", "今回のラウンドの計画は、すでに提出されています。新しい計画は次のラウンドで提出してください")), nil
		}
		if a.Action != "investigate" && a.Action != "complete" && a.Action != "insufficient_data" {
			return actool.Errorf(locale.T("지원하지 않는 계획 상태입니다", "対応していない計画の状態です")), nil
		}
		if strings.TrimSpace(a.Reason) == "" || len(a.Reason) > 1600 || len(a.Hypothesis) > 1200 || len(a.Objective) > 1200 || certStrings(a.NeededLogs, 8, 500) != nil || certStrings(a.NextSteps, 8, 500) != nil {
			return actool.Errorf(locale.T("계획 내용이 비어 있거나 한도를 초과했습니다", "計画の内容が空か、上限を超えています")), nil
		}
		if err := r.validateRefs(a.EvidenceRefs, false); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if a.Action == "investigate" {
			if strings.TrimSpace(a.Hypothesis) == "" || strings.TrimSpace(a.Objective) == "" {
				return actool.Errorf(locale.T("가설과 구체적 조사 작업이 필요합니다", "仮説と具体的な調査作業が必要です")), nil
			}
			for _, intent := range r.report.Intents {
				if strings.EqualFold(strings.TrimSpace(intent.Objective), strings.TrimSpace(a.Objective)) {
					return actool.Errorf(locale.T("이미 실행한 작업입니다. 새 증거를 따라가거나 필요한 로그를 남기고 중단하세요", "すでに実行した作業です。新しい証拠をたどるか、必要なログを残して中断してください")), nil
				}
			}
		}
		if a.Action == "complete" && (len(r.report.Intents) == 0 || len(r.report.Observations) == 0) {
			return actool.Errorf(locale.T("로그를 조사하기 전에는 완료할 수 없습니다. 조사하거나 자료 부족으로 중단하세요", "ログを調査する前には完了できません。調査するか、資料不足として中断してください")), nil
		}
		r.decision = &a
		d := InvestigatorDecision{Round: r.round, Action: a.Action, Reason: a.Reason, EvidenceRefs: a.EvidenceRefs}
		r.report.Decisions = append(r.report.Decisions, d)
		r.report.Gaps = certUniqueStrings(append(r.report.Gaps, a.NeededLogs...))
		r.report.NextSteps = certUniqueStrings(append(r.report.NextSteps, a.NextSteps...))
		r.emitLocked(InvestigatorProgress{Kind: "decision", Summary: a.Reason, Decision: &d, EvidenceRefs: a.EvidenceRefs})
		return jsonResult(map[string]any{"saved": true, "action": a.Action, "instruction": locale.T("이번 회차의 계획이 저장되었습니다. 간단히 종료하세요. 호스트가 작업자를 실행합니다.", "今回のラウンドの計画が保存されました。簡潔に終了してください。ホストが作業担当を実行します。")})
	})
}

// ValidateInvestigationSearch is shared with callers for defense in depth. No
// wildcard target, widened time window, or escape from the original path is
// possible through the typed query tool.
func ValidateInvestigationSearch(base investigation.Scope, q InvestigationSearch) error {
	if err := investigation.ValidateScope(q.Scope, time.Now()); err != nil {
		return err
	}
	if !strings.EqualFold(q.Scope.Target, base.Target) || q.Scope.Start.Before(base.Start) || q.Scope.End.After(base.End) || !q.Scope.Start.Before(q.Scope.End) {
		return errors.New(locale.T("조회는 최초 대상과 시간 범위를 벗어날 수 없습니다", "検索は、最初の対象と時間範囲を超えられません"))
	}
	if base.PathPrefix != "" && (q.Scope.PathPrefix == "" || !investigation.MatchPath(q.Scope.PathPrefix, base.PathPrefix)) {
		return errors.New(locale.T("조회 경로는 최초 경로 범위 안에 있어야 합니다", "検索のパスは、最初のパス範囲内にしてください"))
	}
	if q.Offset < 0 || q.Offset > investigation.MaxEvents || q.Remote && q.Offset != 0 {
		return investigation.ErrInvalid
	}
	for _, s := range []string{q.SourceIP, q.User, q.Session, q.EventKind, q.PathContains} {
		if len(s) > 256 || !utf8.ValidString(s) || strings.ContainsAny(s, "\r\n\x00") {
			return investigation.ErrInvalid
		}
	}
	return nil
}

func (r *investigatorRun) searchTool() actool.CoreTool {
	scopeSchema := certObject(map[string]any{"target": str(locale.T("최초 대상 유지", "最初の対象を維持")), "path_prefix": str(locale.T("최초 범위 안의 경로 접두어", "最初の範囲内のパスの接頭辞")), "start": str(locale.T("RFC3339; 최초 시작 이후", "RFC3339; 最初の開始以降")), "end": str(locale.T("RFC3339; 최초 종료 이전", "RFC3339; 最初の終了以前"))})
	return readTool("search_evidence", locale.T("구조화된 조건으로 로그를 조회합니다. 기본은 수집된 파일/로그에서 검색합니다. remote=true일 때만 연결된 Splunk에 읽기 전용 추가 조회합니다. 결과는 20개씩, 원문은 read_evidence로 확인하세요. 같은 조건 반복 대신 offset으로 다음 페이지를 요청하세요.", "構造化された条件でログを検索します。既定では、収集されたファイル/ログから検索します。remote=true のときだけ、接続された Splunk に読み取り専用の追加検索を行います。結果は20件ずつで、原文は read_evidence で確認してください。同じ条件の繰り返しではなく、offset で次のページを要求してください。"), certObject(map[string]any{
		"scope": scopeSchema, "source_ip": str(locale.T("정확히 일치하는 출발 IP", "完全に一致する送信元 IP")), "user": str(locale.T("정확히 일치하는 계정", "完全に一致するアカウント")), "session": str(locale.T("정확히 일치하는 세션", "完全に一致するセッション")), "event_kind": str(locale.T("정확히 일치하는 이벤트 종류", "完全に一致するイベントの種類")), "path_contains": str(locale.T("경로에 포함될 리터럴 문자열", "パスに含まれるリテラル文字列")), "remote": map[string]any{"type": "boolean"}, "offset": map[string]any{"type": "integer", "minimum": 0},
	}), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var q InvestigationSearch
		if err := certDecode(in, &q); err != nil {
			return actool.Errorf(locale.T("조회 입력 형식이 올바르지 않습니다", "検索の入力形式が正しくありません")), nil
		}
		base := r.report.Scope
		if q.Scope.Target == "" {
			q.Scope.Target = base.Target
		}
		if q.Scope.Start.IsZero() {
			q.Scope.Start = base.Start
		}
		if q.Scope.End.IsZero() {
			q.Scope.End = base.End
		}
		if q.Scope.PathPrefix == "" {
			q.Scope.PathPrefix = base.PathPrefix
		}
		if err := ValidateInvestigationSearch(base, q); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if err := ctx.Err(); err != nil {
			return actool.Errorf(locale.T("조사가 종료되었습니다", "調査は終了しました")), nil
		}
		r.mu.Lock()
		if r.emptyCompleteScope && len(r.events) == 0 {
			r.mu.Unlock()
			return actool.Errorf(locale.T("전체 조사 범위에서 수집된 이벤트가 없습니다. 필터를 바꿔 반복하지 말고 record_observation으로 자료 부족과 매핑·수집 상태 확인을 기록하세요", "調査範囲全体で収集されたイベントがありません。フィルターを変えて繰り返さず、record_observation で資料不足と、対応付け・収集状態の確認を記録してください")), nil
		}
		// Event kinds are normalized values, not guessed product/sourcetype
		// names. Do not disguise a misspelled kind as a meaningful zero result.
		if !q.Remote && q.EventKind != "" && len(r.events) > 0 {
			kinds := map[string]int{}
			for _, e := range r.events {
				if e.EventKind != "" {
					kinds[e.EventKind]++
				}
			}
			if len(kinds) > 0 && kinds[q.EventKind] == 0 {
				available, _ := json.Marshal(certCounts(kinds))
				r.mu.Unlock()
				return actool.Errorf(fmt.Sprintf(locale.T("저장된 로그에 이 event_kind 값이 없습니다. 실제 종류는 %s입니다. 유형 필터를 제거하거나 실제 값을 사용하세요", "保存されたログに、この event_kind の値がありません。実際の種類は %s です。種類のフィルターを外すか、実際の値を使ってください"), string(available))), nil
			}
		}
		page := q
		page.Offset = 0
		pageKey, _ := json.Marshal(page)
		if total, ok := r.queryTotals[string(pageKey)]; ok && q.Offset >= total {
			r.mu.Unlock()
			return actool.Errorf(locale.T("이 조회에는 다음 페이지가 없습니다. 확보한 근거를 기록하거나 필요한 로그를 남기세요", "この検索には次のページがありません。確保した根拠を記録するか、必要なログを残してください")), nil
		}
		key, _ := json.Marshal(q)
		if r.queryKeys[string(key)] {
			r.mu.Unlock()
			return actool.Errorf(locale.T("동일한 조회는 이미 수행했습니다. 기존 근거나 다음 페이지를 확인하세요", "同じ検索はすでに実行しました。既存の根拠か次のページを確認してください")), nil
		}
		if q.Remote && (r.opts.Search == nil || r.remoteQueries >= 3) {
			r.mu.Unlock()
			return actool.Errorf(locale.T("Splunk 추가 조회를 사용할 수 없거나 3회 한도를 소진했습니다. 필요한 로그를 기록하세요", "Splunk の追加検索を使えないか、3回の上限を使い切りました。必要なログを記録してください")), nil
		}
		if err := r.provider.query(); err != nil {
			r.mu.Unlock()
			return actool.Errorf(err.Error()), nil
		}
		r.queryKeys[string(key)] = true
		r.report.Searches = append(r.report.Searches, q)
		if q.Remote {
			r.remoteQueries++
		}
		r.mu.Unlock()
		var selected []investigation.Event
		if q.Remote {
			c, err := r.opts.Search(ctx, q)
			if err != nil {
				return actool.Errorf(locale.T("Splunk 조회에 실패했습니다. 연결 상태·로그 필드·허용 범위를 확인하세요", "Splunk の検索に失敗しました。接続状態・ログのフィールド・許可範囲を確認してください")), nil
			}
			body, err := json.Marshal(c)
			r.mu.Lock()
			defer r.mu.Unlock()
			if err != nil || len(c.Events) > investigation.MaxEvents || len(body)+r.evidenceBytes > 24<<20 {
				return actool.Errorf(locale.T("추가 증거 저장 한도를 초과했습니다. 더 좁은 범위가 필요합니다", "追加の証跡の保存上限を超えました。より狭い範囲が必要です")), nil
			}
			if err := ValidateInvestigationSearch(q.Scope, InvestigationSearch{Scope: c.Scope}); err != nil {
				return actool.Errorf(locale.T("조회 응답이 요청 범위를 벗어났습니다", "検索の応答が、リクエストの範囲を外れています")), nil
			}
			for _, e := range c.Events {
				if e.Ref == "" || !r.inScope(e, q.Scope) {
					continue
				}
				if old, ok := r.events[e.Ref]; ok && (old.Raw != e.Raw || old.FileName != e.FileName || old.Line != e.Line) {
					return actool.Errorf(locale.T("추가 증거의 근거 식별자가 기존 증거와 충돌합니다", "追加の証跡の根拠の識別子が、既存の証跡と衝突しています")), nil
				}
			}
			r.report.Collections = append(r.report.Collections, c)
			r.evidenceBytes += len(body)
			r.report.Gaps = certUniqueStrings(append(r.report.Gaps, c.Warnings...))
			if !c.Complete {
				r.report.Gaps = certUniqueStrings(append(r.report.Gaps, locale.T("추가 Splunk 조회 결과에 수집 범위 또는 절단 경고가 있습니다.", "追加の Splunk 検索結果に、収集範囲または切り詰めの警告があります。")))
			}
			for _, e := range c.Events {
				if e.Ref != "" && r.inScope(e, q.Scope) {
					r.events[e.Ref] = e
					if certMatch(e, q) {
						selected = append(selected, e)
					}
				}
			}
			if c.Complete && len(r.events) == 0 && q.Scope.Target == base.Target && q.Scope.Start.Equal(base.Start) && q.Scope.End.Equal(base.End) && q.Scope.PathPrefix == base.PathPrefix && q.SourceIP == "" && q.User == "" && q.Session == "" && q.EventKind == "" && q.PathContains == "" {
				r.emptyCompleteScope = true
			}
			return r.searchResultLocked(q, selected)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, e := range r.events {
			if r.inScope(e, q.Scope) && certMatch(e, q) {
				selected = append(selected, e)
			}
		}
		return r.searchResultLocked(q, selected)
	})
}

func certMatch(e investigation.Event, q InvestigationSearch) bool {
	return (q.SourceIP == "" || e.SourceIP == q.SourceIP) && (q.User == "" || e.User == q.User) && (q.Session == "" || e.Session == q.Session) && (q.EventKind == "" || e.EventKind == q.EventKind) && (q.PathContains == "" || strings.Contains(e.Path, q.PathContains))
}
func (r *investigatorRun) searchResultLocked(q InvestigationSearch, selected []investigation.Event) (actool.Result, error) {
	sort.Slice(selected, func(i, j int) bool {
		if selected[i].Timestamp.Equal(selected[j].Timestamp) {
			return selected[i].Ref < selected[j].Ref
		}
		return selected[i].Timestamp.Before(selected[j].Timestamp)
	})
	total := len(selected)
	page := q
	page.Offset = 0
	key, _ := json.Marshal(page)
	if r.queryTotals == nil {
		r.queryTotals = map[string]int{}
	}
	r.queryTotals[string(key)] = total
	start := min(q.Offset, total)
	end := min(start+20, total)
	rows := make([]investigation.Event, 0, end-start)
	refs := make([]string, 0, end-start)
	for _, e := range selected[start:end] {
		r.seen[e.Ref] = true
		refs = append(refs, e.Ref)
		e.Raw = ""
		e.Path = certClip(e.Path, 400)
		e.User = certClip(e.User, 160)
		e.Session = certClip(e.Session, 160)
		e.Action = certClip(e.Action, 160)
		rows = append(rows, e)
	}
	r.emitLocked(InvestigatorProgress{Kind: "query", Summary: fmt.Sprintf(locale.T("조회 결과 %d개 중 %d개를 확인했습니다.", "検索結果%d件のうち%d件を確認しました。"), total, len(rows)), EvidenceRefs: refs})
	return jsonResult(map[string]any{"events": rows, "total_matches": total, "next_offset": end, "has_more": end < total, "scope": q.Scope, "all_scope_empty": r.emptyCompleteScope, "instruction": locale.T("결과를 확보했으면 원문을 확인하고 record_observation으로 먼저 저장하세요. 0건이며 has_more=false이면 offset을 바꿔 반복하지 마세요.", "結果を確保できたら、原文を確認して record_observation で先に保存してください。0件で has_more=false なら、offset を変えて繰り返さないでください。"), "warning": locale.T("조회한 증거의 일부분입니다. 관측 없음은 침해 없음이 아닙니다. raw는 read_evidence로 확인하세요.", "検索した証跡の一部分です。観測なしは、侵害なしではありません。raw は read_evidence で確認してください。")})
}

func (r *investigatorRun) readTool() actool.CoreTool {
	return readTool("read_evidence", locale.T("원본 근거 최대 5개를 확인합니다. ref는 search_evidence에서 제공된 실제 식별자여야 합니다. 원문이 길면 4096바이트까지만 표시하며 전체 원문은 로컬 증거에 보존됩니다.", "元の根拠を最大5件確認します。ref は search_evidence で提供された実際の識別子にしてください。原文が長い場合は4096バイトまでのみ表示し、全体の原文はローカルの証跡に保存されます。"), certObject(map[string]any{"refs": certArray(locale.T("확인할 근거 ref 목록", "確認する根拠 ref の一覧"))}, "refs"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		if ctx.Err() != nil {
			return actool.Errorf(locale.T("조사가 종료되었습니다", "調査は終了しました")), nil
		}
		var a struct {
			Refs []string `json:"refs"`
		}
		if certDecode(in, &a) != nil || len(a.Refs) == 0 || len(a.Refs) > 5 {
			return actool.Errorf(locale.T("1~5개의 ref가 필요합니다", "ref が1~5件必要です")), nil
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if err := r.validateRefs(a.Refs, true); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		rows := make([]map[string]any, 0, len(a.Refs))
		for _, ref := range a.Refs {
			e := r.events[ref]
			r.rawSeen[ref] = true
			rows = append(rows, map[string]any{"ref": ref, "file_name": e.FileName, "line": e.Line, "known_artex": e.KnownARTEX, "source_ambiguous": e.SourceAmbiguous, "raw_excerpt": certClip(e.Raw, 4096), "raw_truncated": len(e.Raw) > 4096, "timestamp": e.Timestamp})
		}
		return jsonResult(rows)
	})
}

func (r *investigatorRun) observationTool() actool.CoreTool {
	return writeTool("record_observation", locale.T("AI 관측·추론·자료 부족을 기록합니다. observed는 제공된 raw_previews 또는 read_evidence 원문에 직접 기록된 행동에만 사용하세요. inferred는 정상 대안과 검증 방법이 필요합니다. 존재하지 않거나 이번 실행에서 읽지 않은 근거를 인용할 수 없습니다.", "AI の観測・推論・資料不足を記録します。observed は、提供された raw_previews または read_evidence の原文に直接記録された行動にのみ使ってください。inferred には、正常な代替説明と検証方法が必要です。存在しない、または今回の実行で読み取っていない根拠は引用できません。"), certObject(map[string]any{"kind": map[string]any{"type": "string", "enum": []string{"observed", "inferred", "insufficient_data"}}, "summary": str(locale.T("근거가 직접 말하는 내용과 해석 범위", "根拠が直接示す内容と解釈の範囲")), "evidence_refs": certArray(locale.T("실제로 확인한 이벤트 ref", "実際に確認したイベント ref")), "alternatives": certArray(locale.T("정상 행위·다른 해석 및 반증 가능성", "正常な行為・別の解釈および反証の可能性")), "next_steps": certArray(locale.T("부족한 로그 및 다음 조사·탐지 개선", "不足しているログと、次の調査・検知改善"))}, "kind", "summary"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		if ctx.Err() != nil {
			return actool.Errorf(locale.T("조사가 종료되었습니다", "調査は終了しました")), nil
		}
		var a struct {
			Kind         string   `json:"kind"`
			Summary      string   `json:"summary"`
			EvidenceRefs []string `json:"evidence_refs"`
			Alternatives []string `json:"alternatives"`
			NextSteps    []string `json:"next_steps"`
		}
		if certDecode(in, &a) != nil {
			return actool.Errorf(locale.T("관측 입력 형식이 올바르지 않습니다", "観測の入力形式が正しくありません")), nil
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.report.Observations) >= 24 {
			return actool.Errorf(locale.T("관측 기록 한도에 도달했습니다", "観測記録の上限に達しました")), nil
		}
		if a.Kind != "observed" && a.Kind != "inferred" && a.Kind != "insufficient_data" {
			return actool.Errorf(locale.T("지원하지 않는 관측 유형입니다", "対応していない観測の種類です")), nil
		}
		if strings.TrimSpace(a.Summary) == "" || len(a.Summary) > 1600 || certStrings(a.Alternatives, 6, 500) != nil || certStrings(a.NextSteps, 6, 500) != nil {
			return actool.Errorf(locale.T("관측 내용이 비어 있거나 한도를 초과했습니다", "観測の内容が空か、上限を超えています")), nil
		}
		if err := r.validateRefs(a.EvidenceRefs, a.Kind != "insufficient_data"); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if a.Kind == "inferred" && len(a.Alternatives) == 0 {
			return actool.Errorf(locale.T("추론에는 정상 대안이나 다른 해석을 남겨야 합니다", "推論には、正常な代替説明か別の解釈を残してください")), nil
		}
		if a.Kind == "insufficient_data" && len(a.NextSteps) == 0 {
			return actool.Errorf(locale.T("자료 부족에는 필요한 로그 또는 다음 조사 항목을 남겨야 합니다", "資料不足には、必要なログまたは次の調査項目を残してください")), nil
		}
		known := false
		for _, ref := range a.EvidenceRefs {
			if a.Kind == "observed" && !r.rawSeen[ref] {
				return actool.Errorf(locale.T("관측 근거 원문을 read_evidence로 먼저 확인하세요", "観測の根拠の原文を、先に read_evidence で確認してください")), nil
			}
			known = known || r.events[ref].KnownARTEX
		}
		if known {
			a.Alternatives = append(a.Alternatives, locale.T("인용한 근거에 ARTEX 재현 트래픽이 포함됩니다. 이 요청 자체를 외부 침해로 분류할 수 없습니다.", "引用した根拠に ARTEX の再現トラフィックが含まれています。このリクエスト自体を、外部からの侵害とは分類できません。"))
		}
		o := InvestigatorObservation{ID: fmt.Sprintf("observation-%d", len(r.report.Observations)+1), IntentID: r.intentID, Kind: a.Kind, Summary: a.Summary, EvidenceRefs: a.EvidenceRefs, Alternatives: a.Alternatives, NextSteps: a.NextSteps, KnownARTEX: known}
		r.report.Observations = append(r.report.Observations, o)
		r.report.NextSteps = certUniqueStrings(append(r.report.NextSteps, a.NextSteps...))
		if a.Kind == "insufficient_data" {
			r.report.Gaps = certUniqueStrings(append(r.report.Gaps, a.Summary))
		}
		r.emitLocked(InvestigatorProgress{Kind: "observation", Summary: o.Summary, Observation: &o, EvidenceRefs: o.EvidenceRefs})
		return jsonResult(map[string]any{"saved": true, "observation": o, "assessment": "AI interpretation; references validated, semantic claim not independently verified"})
	})
}
