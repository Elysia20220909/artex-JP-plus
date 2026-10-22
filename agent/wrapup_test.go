package agent

import (
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/locale/localetest"
	"strings"
	"testing"
)

// A2: wrap-up / settlement プロンプトの韓国語化。
//
// これらの定数は、run または task がステップ／時間の予算に達して終了するとき、settlement 段階で
// 注入され、ユーザーにそのまま見える最終要約を直接指示する。したがって (1) 韓国語で
// 書かれていること、(2) 中国語（CJK 漢字）の残りがないこと、(3) ツール名と
// 「1文の純粋なテキスト」のような指示の意味が保たれていることが必要である。
//
// DB のシードは wrapup_prompt / task_timeout_wrapup_prompt を空文字のままにし（db/db.go の
// builtin エージェント INSERT はこの列を埋めない）、空ならこの定数に落ちる。
// つまりこれらの定数が wrap-up 文言の唯一の源泉である。
func TestWrapupPromptsLocalizedToKorean(t *testing.T) {
	all := map[string]string{
		"settleWrapUpPrompt":        settleWrapUpPrompt,
		"plannerWrapUpDefault":      plannerWrapUpDefault,
		"mainAgentWrapUpDefault":    mainAgentWrapUpDefault,
		"genericWrapUpDefault":      genericWrapUpDefault,
		"workerTaskTimeoutDefault":  workerTaskTimeoutDefault,
		"plannerTaskTimeoutDefault": plannerTaskTimeoutDefault,
	}

	// ツール名は ASCII なので翻訳対象ではない。ko ではハングルがあり漢字がなく、
	// ja ではハングルがなく簡体字（中国語）が混ざらないようにする。
	for name, p := range all {
		localetest.Assert(t, name, p)
	}

	// ツール名は識別子なので翻訳せず、そのまま保つ。
	// worker 系（per-run・task-timeout）は record_fact で結論を、report_finding で
	// 脆弱性を書き、最後に 1 文の純粋なテキストで要約するよう指示し続ける。
	mustContain := func(name, p string, subs ...string) {
		for _, s := range subs {
			if !strings.Contains(p, s) {
				t.Errorf("%s: 지시 의미 %q 가 보존되어야 하는데 없다", name, s)
			}
		}
	}
	mustContain("settleWrapUpPrompt", settleWrapUpPrompt,
		"insert_assets", "record_fact", "report_finding", locale.T("한 문장", "1文"), locale.T("순수 텍스트", "純粋なテキスト"))
	mustContain("workerTaskTimeoutDefault", workerTaskTimeoutDefault,
		"insert_assets", "record_fact", "report_finding", locale.T("한 문장", "1文"), locale.T("순수 텍스트", "純粋なテキスト"))
	mustContain("genericWrapUpDefault", genericWrapUpDefault, locale.T("한 문장", "1文"), locale.T("순수 텍스트", "純粋なテキスト"))
	mustContain("mainAgentWrapUpDefault", mainAgentWrapUpDefault, locale.T("한 문장", "1文"), locale.T("순수 텍스트", "純粋なテキスト"))
	// planner は要約文を出さず（判定だけして終了し）、意図・目標・やることのツールを維持する。
	mustContain("plannerWrapUpDefault", plannerWrapUpDefault, "add_intent", "prove_goal", "TodoWrite")
	mustContain("plannerTaskTimeoutDefault", plannerTaskTimeoutDefault, "prove_goal")
}

// per-run と task-timeout は意味が異ならなければならない（特に planner）。per-run は「今回のラウンドだけが
// 終わる」であり、task-timeout は「タスク全体が終わる」。定数の対応が入れ替わってはならない。
func TestWrapupDefaultsRouting(t *testing.T) {
	if WrapupDefault("worker") != settleWrapUpPrompt {
		t.Error("worker per-run 기본값이 settleWrapUpPrompt 가 아니다")
	}
	if WrapupDefault("planner") != plannerWrapUpDefault {
		t.Error("planner per-run 기본값이 plannerWrapUpDefault 가 아니다")
	}
	if WrapupDefault("mainagent") != mainAgentWrapUpDefault {
		t.Error("mainagent per-run 기본값이 mainAgentWrapUpDefault 가 아니다")
	}
	// 未登録のキー（カスタムエージェント）は generic に落ちる。
	if WrapupDefault("unknown-agent") != genericWrapUpDefault {
		t.Error("미등록 키가 genericWrapUpDefault 로 떨어지지 않는다")
	}
	// task-timeout は worker/planner にだけあり、それ以外は空文字（呼び出し側が per-run に戻る）。
	if TaskTimeoutWrapupDefault("worker") != workerTaskTimeoutDefault {
		t.Error("worker task-timeout 기본값이 workerTaskTimeoutDefault 가 아니다")
	}
	if TaskTimeoutWrapupDefault("planner") != plannerTaskTimeoutDefault {
		t.Error("planner task-timeout 기본값이 plannerTaskTimeoutDefault 가 아니다")
	}
	if TaskTimeoutWrapupDefault("mainagent") != "" {
		t.Error("mainagent 은 task-timeout 문구가 없어야 한다(빈 문자열)")
	}
	// per-run と task-timeout の文言が同じなら、意味の区別が消えたことになる。
	if workerTaskTimeoutDefault == settleWrapUpPrompt {
		t.Error("worker 의 per-run 과 task-timeout 문구가 동일하다")
	}
	if plannerTaskTimeoutDefault == plannerWrapUpDefault {
		t.Error("planner 의 per-run 과 task-timeout 문구가 동일하다")
	}
}
