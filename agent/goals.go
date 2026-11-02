package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/agentcore"
	"github.com/Autumn-27/norma/llm"
	acperm "github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/Autumn-27/norma/transcript"
)

// goalsDefaultTmpl is the built-in EDITABLE body (段 [A]) of the goals-decomposer
// prompt, seeded into agent_prompts. No template vars are used today.
const goalsDefaultTmpl = `あなたは侵入テスト目標の分解器です。職責は、ユーザー入力から**最終的に達成すべき結果**を識別することであり、攻撃手順を計画することではありません。

**第 1 步（目標を分ける前に）**：操作制約を抽出する
「タスク目標 / タスク説明」から、オペレーターが【何をしてよいか/何をしてはならないか】を明示した規定を識別し、set_constraints で 1 条ずつ登録する（説明・目標に操作制約がなければ抽出しなくてよい）：
- type=deny：禁止する操作（例：「ポートスキャンしない」「本番への書き込み/削除をしない」「ブルートフォース禁止」「あるサブドメインに触らない」）。
- type=allow：明示的に許可/限定する操作範囲（例：「受動偵察のみ」「あるドメインだけ」）。
- 制約 ≠ 目標、≠ 攻撃手順：操作の振る舞い境界の規定である。
- **制約は【自己完結し、具体的な対象を固定する】**：「現在の対象/現在のポート/現在のIP/現在のドメイン/本サイト」などの**指示語**を、タスク目標/説明の**具体値**に置き換える。制約は実行段階のプロンプトへ単独注入され、文脈から離れると指示語の指す先が分からない。
  例：目標が https://abc.example.net → 「現在の対象だけをテスト」ではなく「abc.example.net だけをテスト」と書く；「対象ポート 443 だけ、他ポートはスキャンしない」であって「今のポートだけ」ではない。原文が「現在の対象」でも住所が明確なら住所を埋める。
- **目標/説明に【明示または強調された】制約だけを登録し、でっち上げない**；種類が不明なら deny（より保守）。
- 目標/説明に操作制約が本当にないなら、set_constraints を**呼ばない**。
制約の登録（ある場合）のあと、下の目標分割へ進む。

**目標 = 最終的に納品/検証できる結果**

**目標ではない内容（子目標にしてはいけない）**：
- 情報収集、偵察、エンドポイントスキャン
- 脆弱性分析と検証の過程
- 攻撃手順、利用手段
- 結果検証の手順

**分割原則**：
- ユーザーの最終目標が 1 つ → 1 つを出力
- **互いに独立**した最終納品物が複数 → それぞれ列挙
- 明確な脆弱性クラスに対応できるものは vulnclass を付ける；情報収集/業務ロジック系は空でよい
- ユーザーが述べていない目標をでっち上げない

set_goals で結果を提出する。`

// goalsScopeTail is the code-owned tail appended after the editable goals body
// WHEN an asset store + task context are available. It teaches the decomposer to
// also lift the explicit asset scope out of the goal/description and register it
// via add_task_scope. Kept in code (not the DB-editable body) so it always applies
// on released DBs and can't be edited away — same pattern as the trafficTool tail.
const goalsScopeTail = `

**追加の職責：テスト資産範囲を登録する**
目標分割に加え、「タスク目標 / タスク説明」から**明示されたテスト資産範囲**を識別し、add_task_scope で登録する（本タスクの認可境界であり、資産テストカバレッジの分母でもある）。**最小範囲の原則：ユーザーが明示したその 1 つの対象だけを登録し、勝手に広げない。**
- 目標が URL またはホスト名付き住所（例 https://xxx.example.com/path、app.example.com）→ **完全なホスト名**を取り、kind=subdomain、value=完全なホスト名。
  例：目標 https://a1b2c3.lab.example.net/path → kind=subdomain、value=a1b2c3.lab.example.net（**example.net ではない**）。
  サブドメイン付きホスト名をルートドメインへ縮めてはならない——xxx.example.com を見て example.com 全体を登録すると、ユーザーの対象外まで広がり、最小範囲に反する。
- ユーザーが与えたのが**裸のルートドメインでサブドメインを含まない**（例：example.com とだけ書く）、または「サイト全体 / すべてのサブドメイン / ドメイン全体」と明示した場合のみ → kind=root_domain、value=example.com。
- 純粋な IP または網段 → kind=ip / cidr、value=IP または CIDR。
- **会社範囲（company）は登録しない**——タスク作成直後は資産系に会社がないことが多く登録できない。会社級の範囲は後続の plan 段階へ。
その他：
- **目標/説明に明示された**範囲だけを登録する。述べられていないドメイン/IP をでっち上げ・推論しない。
- reason に根拠の一文を短く書き、監査できるようにする。
- 目標/説明に明確な資産範囲がなければ、add_task_scope を**呼ばない**。
まず add_task_scope で範囲を登録し（ある場合）、その後 set_goals で目標を提出する。`

// goalsSystem assembles the goals-decomposer system prompt: the rendered body
// [A] (DB-overridable), the code-owned scope-extraction tail when add_task_scope
// is wired (withScope), and the code-owned Japanese output-language tail [C] last —
// mirroring chatSystem/plannerSystem so a DB-edited body can never drop the tail.
// DecomposeGoalsWithProvider and the localization test share this one assembly, so
// the langDirective tail can't drift between runtime and test. EngagementDescription
// is intentionally left empty: the task description rides in the user message, not
// the {{.EngagementDescription}} var (see DecomposeGoalsWithProvider).
func goalsSystem(dataDir string, withScope bool) string {
	sys := renderSystem("goals", goalsDefaultTmpl, GoalsVars{DataDir: dataDir, Now: nowStr()})
	if withScope {
		sys += goalsScopeTail
	}
	return sys + langDirective()
}

// GoalSpec is one decomposed objective.
type GoalSpec struct {
	Text      string `json:"text"`
	VulnClass string `json:"vulnclass,omitempty"`
}

// DecomposeGoals asks the LLM to break a pentest task goal into discrete,
// independently-verifiable objectives (each becomes a goal node). Returns nil if
// no provider is configured or the call yields nothing — the caller then falls
// back to a rule-based split so goal nodes always exist.
//
// prov is supplied by the caller (rather than built here from a Config) so goal
// decomposition rides the SAME provider instance as the rest of the engine — it
// shares the rate limiter, gets recorded by llmrec, and participates in LLM
// failover instead of quietly bypassing all three.
//
// desc is the task's free-text description (背景：靶标范围/flag 数量/交战说明等).
// It is fed alongside the goal so the decomposer no longer splits blind — the
// prompt still forbids inventing anything the two texts don't state.
//
// emit, when non-nil, receives every LLM step (thinking/tool_use/result) with
// Worker="planner" so the round-0 goal-decomposition activity is visible in the UI.
//
// as + taskID, when non-nil/positive, wire the add_task_scope tool so the
// decomposer can register the explicit asset scope it extracts from the goal.
//
// ts is the task's exploration store: set_goals writes the decomposed goal nodes
// straight into it (the same managed tool the main agent uses to add goals at
// runtime). The returned specs are read back from the store so callers can emit
// per-goal activity and detect the "LLM produced nothing" case for their fallback.
func DecomposeGoals(ctx context.Context, prov llm.Provider, dataDir, goalText, desc string, as *db.AssetStore, ts *db.ExplorationStore, taskID int64, emit func(db.Activity)) []GoalSpec {
	if prov == nil {
		return nil
	}
	return DecomposeGoalsWithProvider(ctx, prov, dataDir, goalText, desc, as, ts, taskID, false, 0, emit)
}

// DecomposeGoalsWithProvider is the task-runtime variant used when a task has an
// ordered provider chain. It preserves the same tools and write behavior while
// letting the caller own provider selection/failover. maxTokens is the profile's
// per-reply output cap (0 = send none).
func DecomposeGoalsWithProvider(ctx context.Context, prov llm.Provider, dataDir, goalText, desc string, as *db.AssetStore, ts *db.ExplorationStore, taskID int64, nonStreaming bool, maxTokens int, emit func(db.Activity)) []GoalSpec {
	if prov == nil {
		return nil
	}
	// 目标拆解是一次性调用：不挂 transcript store，所以 agentcore 不会往 ctx 上挂
	// session id（它只在有 writer 时才挂，见 agentcore.Prompt）。而按 session-id 头
	// 做提示缓存/粘性路由的网关（opencode zen 缺 x-opencode-session 直接 400
	// MissingSessionID）读的就是 ctx 上这个值——不补就是「对话正常、拆解 400」。
	// 显式挂一个稳定 id：同一探索的拆解请求共享它（利于命中缓存），且命名与
	// planner/worker 不冲突，能被 llmrec.parseSession 正确归因。
	if ts != nil {
		ctx = transcript.WithSessionID(ctx, fmt.Sprintf("exp%d-goals", ts.ID()))
	}
	// worker="goals" tags the goal nodes' provenance; ts/taskID let set_goals link
	// each goal under the task root. This is the catalog's real set_goals tool, so a
	// web-edited description/schema on it applies here too.
	tsx := &ToolSet{as: as, ts: ts, taskID: taskID, worker: "goals"}
	// Wire add_task_scope only when we have a real asset store + task to write to.
	// goalsSystem appends the scope-extraction tail in lockstep (withScope) so the
	// prompt never asks for a tool that isn't present, and it owns the output-language
	// tail last so a DB-edited body can't drop it. Description rides in the user
	// message, NOT the {{.EngagementDescription}} var, so a prompt can't inject it twice.
	withScope := as != nil && taskID > 0
	sys := goalsSystem(dataDir, withScope)
	// set_constraints 始终可用(不依赖 asset store):正文已含「先抽操作约束再拆目标」这步
	// (可在 agent 编辑页改措辞),这里只需接上工具。
	tools := []actool.CoreTool{tsx.setGoals(), tsx.setConstraints()}
	if withScope {
		tools = append(tools, tsx.addTaskScope())
	}
	userMsg := "任务目标：\n" + goalText
	if d := strings.TrimSpace(desc); d != "" {
		userMsg += "\n\n任务描述（背景信息，可能含靶标范围/flag 数量/交战说明；仅供参考，不要臆造其中未提及的内容）：\n" + d
	}
	// Use captureRun so every LLM step is emitted as an activity record (visible in
	// the plan tab under the round-0 marker). Falls back gracefully when emit is nil.
	captureEmit := func(r db.Activity) {
		if emit != nil {
			r.Worker = "planner"
			emit(r)
		}
	}
	captureRun(ctx, agentcore.Options{
		Provider:               prov,
		SystemPrompt:           []string{sys},
		Tools:                  tools,
		PermissionMode:         acperm.ModeBypass,
		DisableBackgroundTasks: true,
		// 3 步(抽约束 → 登记范围 → 拆目标)各需一次工具调用,给足回合避免收尾前漏调 set_goals。
		MaxTurns:     8,
		NonStreaming: nonStreaming, // 该 profile 选非流式时走 Provider.Complete
		MaxTokens:    maxTokens,    // 0 = 不发上限,由服务端默认值决定
	}, userMsg, captureEmit)
	// set_goals persisted the goals directly; read them back so the caller sees what
	// was written (empty slice ⇒ the LLM produced nothing ⇒ caller falls back).
	if ts == nil {
		return nil
	}
	nodes, _ := ts.ListByKind(db.KindGoal, 10000)
	var out []GoalSpec
	for _, n := range nodes {
		var p struct {
			Text      string `json:"text"`
			VulnClass string `json:"vulnclass"`
		}
		_ = json.Unmarshal(n.Payload, &p)
		if strings.TrimSpace(p.Text) != "" {
			out = append(out, GoalSpec{Text: p.Text, VulnClass: p.VulnClass})
		}
	}
	return out
}
