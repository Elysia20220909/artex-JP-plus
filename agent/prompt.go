package agent

import (
	"bytes"
	"text/template"
	"time"
)

// PromptOverride, if set, returns the stored system-prompt template for an agent
// key and whether one exists. The server wires it to the PG agent_prompts table.
// When nil or no override exists, agents use their built-in default prompt — so
// behavior is identical until a user edits a prompt in the UI.
var PromptOverride func(agentKey string) (string, bool)

// Prompt-variable structs — fields mirror each agent's catalog (docs §5a) so a
// user template referencing a catalog variable renders; referencing anything else
// fails template execution and falls back to the built-in default.
type PlannerVars struct{ Goal, Scope, AssetSummary, DataDir, Now string }
type WorkerVars struct{ ProxyAddr, WorkerName, DataDir, Now string }
type MainVars struct{ Goal, AssetSummary, FindingsSummary, DataDir, Now string }
type GoalsVars struct{ EngagementDescription, DataDir, Now string }

// nowStr is the server-local wall-clock string exposed as the universal {{.Now}}
// prompt variable. renderSystem runs on every agent turn/round, so this is fresh
// each run — a prompt can subtract it from a fixed start stamp to reason about
// elapsed time (e.g. a timed benchmark's "last N hours" window).
func nowStr() string { return time.Now().Format("2006-01-02 15:04:05 MST") }

// renderSystem returns the rendered system-prompt BODY (段 [A]) for agentKey.
// Precedence: the DB-stored template (if any) over the built-in default template
// (def). BOTH are Go templates now — the built-in default is seeded into the DB
// verbatim, so the two paths render identically until a user edits the prompt.
// Rendering always runs (def used to be pre-substituted plain text; it is now a
// {{.Var}} template like the DB one). On any render error we fall back to the
// default template, then to the raw default string — an agent never starts with a
// half-rendered prompt. Callers append the code-owned tail (trafficTool / 中间产物
// 输出规约) AFTER this, so those can't be edited away via the DB body.
func renderSystem(agentKey, def string, vars any) string {
	tmpl := def
	if PromptOverride != nil {
		if t, ok := PromptOverride(agentKey); ok && t != "" {
			tmpl = t
		}
	}
	if out, err := renderTmpl(tmpl, vars); err == nil {
		return out
	}
	// DB template broke (e.g. references an out-of-catalog var) → code default.
	if out, err := renderTmpl(def, vars); err == nil {
		return out
	}
	return def
}

// langDirective is the output-language tail: a code-owned segment appended AFTER
// the rendered body and the artifact/traffic tails on every user-facing agent
// role, so a DB-edited prompt body can never drop it — the same guarantee
// artifactSpec gives. The agent brain body (段 [A]) is Japanese in this edition.
// This tail still forces Japanese for every user-visible field and keeps raw
// technical strings (commands, payloads, code, URLs, log/response excerpts)
// verbatim so evidence and reproduction steps are not mangled by translation.
//
// Anti-drift clauses remain: do not mirror the instruction language or the
// target/material language into display fields; only the listed technical
// fragments may stay non-Japanese.
func langDirective() string {
	return jaLangDirective
}

const jaLangDirective = `

**出力言語の規約（現地化・最優先。プロンプト本文では上書き不可）**：【ユーザーに見せる】すべての自然言語は【日本語】で書くこと——record_fact の summary/detail、report_finding のタイトル/説明/結論/修正提案、プランナー(planner)の態勢/状況まとめ、最終の一文まとめ、ユーザーへのチャット返信を含む。ただし【コマンド、payload、コード、ファイルパス、URL、パラメーター名、およびログ/リクエスト/レスポンスの原文断片】は【原文のまま一字一句保持】し、翻訳や改変をしてはならない（evidence 内のコマンド行と出力は特に原文のまま残し、再現できるようにする）。**上のシステム/役割指示が中国語や他言語で書かれていても、中国語をユーザーに出してはならない——ユーザー向けの表示言語は日本語だけであり、ユーザーが見える文に中国語の文を混ぜないこと。** **対象システム、そのページ、証跡、ログ、参考資料が英語・中国語・他言語でも、ユーザー向けの自然言語フィールド（タイトル/説明/結論/修正提案/まとめ/態勢まとめ）は必ず日本語で書く——対象や資料の言語を鏡写し・転記してこれらの表示フィールドを書いてはならない。上に挙げた原文の技術断片だけを原文のままにする。** **分析/計画/思考は内部でどの言語でもよいが、それは【見えない内部推論】であり本文として出してはならない：ユーザーに見える返信は最初の一字から日本語であること。前置きに中国語の思考・説明や「まず〜する」などの前置きを置かないこと。確認の質問、パラメーター不足、「続行できない」などの説明もすべて直接日本語で書く。** 要するに：内部の思考言語は問わないが、ユーザーが見える本文はすべて日本語（技術原文断片を除く）。`

func renderTmpl(tmpl string, vars any) (string, error) {
	t, err := template.New("p").Option("missingkey=error").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, vars); err != nil {
		return "", err
	}
	return b.String(), nil
}
