package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	"github.com/Autumn-27/norma/agentcore"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/Autumn-27/norma/transcript"
)

// Planner is the event-driven LLM planner (docs §4.3): each time the asset or
// exploration graph changes (debounced), it reads the exploration route, queries
// assets, judges whether the task goal is met, and emits 0..N exploration intents
// into the frontier. It is the sole intent generator.
type Planner struct {
	findingRecorder   FindingRecorder
	prov              llm.Provider
	model             string
	tx                *transcript.Store                      // raw LLM conversation persistence (nil = off)
	window            int                                    // context window in tokens (for compaction)
	windowFn          func() int                             // optional dynamic task-chain minimum
	maxTurns          int                                    // max agent turns per run (0 = unlimited)
	killWork          func(intentID int64) error             // engine callback to terminate a running work (nil = off)
	steerWork         func(intentID int64, msg string) error // engine callback to steer a running work mid-run (nil = off)
	proxyAddr         string                                 // recording proxy for WebFetch (empty = direct)
	proxyCACert       string                                 // recording proxy's CA cert path (HTTPS verify)
	webSearch         WebSearchOpts                          // web_search tool backend selection (off by default)
	workDir           string                                 // shared work dir (surfaced in prompt as artifact-output target)
	injectConstraints func() bool                            // resolver: inject task operation constraints into system prompt? (nil = yes)
	nonStreamingFn    func() bool                            // resolver: use non-streaming (Complete) path? (nil = streaming)
	noaEnabledFn      func() bool                            // resolver: use experimental noa compaction? (nil = off)
	maxTokensFn       func() int                             // resolver: per-reply output cap (nil/0 = send no cap)
	compactor         *Compactor                             // cold-node compaction (§7); nil = disabled

	// todos keeps ONE plan-scratchpad per task (keyed by exploration id) so the
	// planner's multi-step plan survives across wake-ups — each Plan() is a fresh
	// session, but the shared store lets it record a serial exploit chain once and
	// dispatch it step-by-step over rounds instead of front-loading it in parallel.
	todoMu sync.Mutex
	todos  map[int64]*actool.TodoStore
}

func NewPlanner(prov llm.Provider, model, workDir string, tx *transcript.Store, window, maxTurns int) *Planner {
	return &Planner{prov: prov, model: model, workDir: workDir, tx: tx, window: window, maxTurns: maxTurns, todos: map[int64]*actool.TodoStore{}}
}

func (p *Planner) SetCompactionWindowResolver(fn func() int) { p.windowFn = fn }

// SetCompactor wires the cold-node compactor (cold-digest §7). Called each
// planner wake-up to advance the round counter, maintain cold stamps, and
// (off the hot path) fold cold nodes into digests. nil = feature disabled.
func (p *Planner) SetCompactor(c *Compactor) { p.compactor = c }

// SetNonStreaming wires a resolver deciding whether runs use the non-streaming
// model path (true = non-streaming). nil/unset = streaming (default).
func (p *Planner) SetNonStreaming(fn func() bool) { p.nonStreamingFn = fn }

func (p *Planner) nonStreaming() bool { return p.nonStreamingFn != nil && p.nonStreamingFn() }

// SetNoaEnabled wires a resolver deciding whether runs use the experimental noa
// context-compression mechanism. nil/unset = off (built-in compaction). Read per
// run so the settings toggle takes effect without rebuilding the agent.
func (p *Planner) SetNoaEnabled(fn func() bool) { p.noaEnabledFn = fn }

// SetMaxTokens wires a resolver for the per-reply output cap. nil/unset or 0 =
// send no cap and let the endpoint decide. Read per run, like nonStreaming.
func (p *Planner) SetMaxTokens(fn func() int) { p.maxTokensFn = fn }

func (p *Planner) maxTokens() int {
	if p.maxTokensFn == nil {
		return 0
	}
	return p.maxTokensFn()
}

func (p *Planner) compactionWindow() int {
	if p.windowFn != nil {
		return p.windowFn()
	}
	return p.window
}

// SetProxy points the planner's WebFetch at the recording proxy plus the CA cert
// it trusts to verify HTTPS through it (empty addr = direct).
func (p *Planner) SetProxy(addr, caCert string) { p.proxyAddr, p.proxyCACert = addr, caCert }

// SetWebSearch selects the web_search backend for the planner (off by default).
func (p *Planner) SetWebSearch(o WebSearchOpts) { p.webSearch = o }

// SetConstraintInject wires a resolver deciding whether this task's operation
// constraints get injected into the planner system prompt. Read per round so the
// settings toggle takes effect without rebuilding the agent. nil = inject (default).
func (p *Planner) SetConstraintInject(fn func() bool) { p.injectConstraints = fn }

// wantConstraints reports whether constraint injection is enabled (default yes).
func (p *Planner) wantConstraints() bool { return p.injectConstraints == nil || p.injectConstraints() }

// todoFor returns the task's persistent planning todo store, creating it on first
// use. Shared across all of this task's planner wake-ups.
func (p *Planner) todoFor(expID int64) *actool.TodoStore {
	p.todoMu.Lock()
	defer p.todoMu.Unlock()
	s := p.todos[expID]
	if s == nil {
		s = actool.NewTodoStore()
		p.todos[expID] = s
	}
	return s
}

// SetKillWork wires the engine's per-work terminate callback so the planner's
// kill_work tool can stop a single running worker.
func (p *Planner) SetKillWork(fn func(intentID int64) error) { p.killWork = fn }

// SetSteerWork wires the engine's per-work steering callback so the planner's
// steer_work tool can inject a mid-run course-correction into a running worker.
func (p *Planner) SetSteerWork(fn func(intentID int64, msg string) error) { p.steerWork = fn }

// renderPlannerTodos formats the persistent planning todo for injection into the
// wake-up prompt (empty when there are no todos yet — first wake-up).
func renderPlannerTodos(items []actool.Todo) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n【你的规划TODO（跨唤醒保留，上一轮你写的）】：\n")
	for _, it := range items {
		mark := map[actool.TodoStatus]string{actool.TodoPending: "☐", actool.TodoInProgress: "▶", actool.TodoCompleted: "✔"}[it.Status]
		if mark == "" {
			mark = "☐"
		}
		b.WriteString(fmt.Sprintf("  %s %s\n", mark, it.Content))
	}
	b.WriteString("これに基づき進める：【前段が完了 / 依存する fact が存在する】次の段だけに意図を派す。TodoWrite で一覧を更新する（fact が満たした段を completed にする）。一覧で pending/in_progress の段を重複派しない。")
	return b.String()
}

// TriggerEvent describes what concretely caused this planning round to fire, so
// the planner looks first at the actual change instead of re-scanning the whole
// overview. Kind:
//
//	"done"    — a worker finished intent IntentID (its output conclusion is fetched).
//	"finding" — a worker reported a finding on intent IntentID (Detail = 摘要).
//	"goal"    — the human (via 主 agent 的 set_goals) added one OR MORE goals in a
//	            single call (Goals = 本次新增的目标文本，1+ 条；set_goals 支持批量).
//	"goal_deleted" — the human deleted a goal from 总览的目标管理 (Detail = 被删目标文本).
//	"goal_edited"  — the human edited a goal from 总览的目标管理 (OldGoal→NewGoal 文本).
//	"cancelled" — the human deleted intent IntentID (Detail = 删除原因). The intent is
//	            stopped (not deleted) and the reason is attached to it as a fact.
type TriggerEvent struct {
	Kind     string
	IntentID int64
	Detail   string
	Summary  string   // Kind=="cancelled" 专用：删除前捕获的意图摘要（真删除后节点已不存在，无法再查）
	Goals    []string // Kind=="goal" 专用：本次 set_goals 新增的目标文本（1 条或多条）
	OldGoal  string   // Kind=="goal_edited" 专用：修改前的目标文本
	NewGoal  string   // Kind=="goal_edited" 专用：修改后的目标文本
	Hints    []string // Kind=="hint" 专用：本次 add_hint 新增的提示文本（1 条或多条）
}

// renderTriggers spells out the change(s) that fired this round: for a finished
// worker — which intent + its output conclusion; for a finding — which intent +
// what was found. Empty for time/heartbeat wakes. Reads the store (best-effort;
// a blank field never blocks the round).
func renderTriggers(ts *db.ExplorationStore, evs []TriggerEvent) string {
	if len(evs) == 0 || ts == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n【本次触发本轮的实际变动（先看这里，再决定是否补方向）】：")
	for _, ev := range evs {
		switch ev.Kind {
		case "goal":
			if len(ev.Goals) == 1 {
				b.WriteString(fmt.Sprintf("\n- 人（メイン agent）が目標を 1 つ追加しました: %s —— 新しい未達成目標です。対応する意図がまだなければ、探索方向を補ってください。", ev.Goals[0]))
			} else {
				b.WriteString(fmt.Sprintf("\n- 人（メイン agent）が目標を %d 個追加しました: %s —— いずれも新しい未達成目標です。対応する意図がまだない目標へ、探索方向を 1 つずつ補ってください。", len(ev.Goals), strings.Join(ev.Goals, "；")))
			}
		case "hint":
			if len(ev.Hints) == 1 {
				b.WriteString(fmt.Sprintf("\n- 人（メイン agent）が戦略ヒントを 1 条追加しました: %s —— 探索図に載っています。対応する意図がまだなければ、探索方向を調整/補ってください。", ev.Hints[0]))
			} else {
				b.WriteString(fmt.Sprintf("\n- 人（メイン agent）が戦略ヒントを %d 条追加しました: %s —— いずれも探索図に載っています。1 条ずつ探索方向を調整/補ってください。", len(ev.Hints), strings.Join(ev.Hints, "；")))
			}
		case "goal_deleted":
			b.WriteString(fmt.Sprintf("\n- 人がその目標を削除しました: %s —— 目標は除去済みです。残りの目標/方向を再判定してください（その目標へ意図を派す必要はありません）。", ev.Detail))
		case "goal_edited":
			b.WriteString(fmt.Sprintf("\n- 人が目標を変更しました。「%s」→「%s」—— 新しい目標に合わせて探索方向を調整してください（元の方向が不適切なら派すのを止めてください）。", ev.OldGoal, ev.NewGoal))
		case "finding":
			b.WriteString(fmt.Sprintf("\n- 意図 #%d（%s）の worker が finding を報告しました: %s", ev.IntentID, intentSummary(ts, ev.IntentID), ev.Detail))
		case "cancelled":
			// 意图内容优先用删除时捕获的 Summary（真删除后节点已不存在，intentSummary 查不到）。
			sm := ev.Summary
			if sm == "" {
				sm = intentSummary(ts, ev.IntentID)
			}
			b.WriteString(fmt.Sprintf("\n- 意図 #%d をユーザーが削除しました。意図の内容: %s、削除理由: %s。この意図は削除済み（実行しません）。これに基づき再計画してください。", ev.IntentID, sm, ev.Detail))
		default: // "done"
			b.WriteString(fmt.Sprintf("\n- 意図 #%d（%s）の worker が終了し、結論を出力しました: %s", ev.IntentID, intentSummary(ts, ev.IntentID), workerOutput(ts, ev.IntentID)))
			if fids := factIDsYielded(ts, ev.IntentID); fids != "" {
				b.WriteString(fmt.Sprintf("；本意図が新たに産出した事実 id: %s ", fids))
			}
		}
	}
	b.WriteString("\n（完整细节可 node_detail / get_worker_output / list_findings 再查。）")
	return b.String()
}

// factIDsYielded lists the fact ids an intent produced this run as "#12、#15", so the
// planner can jump straight to the round's incremental facts. Empty (best-effort) when
// the intent yielded no facts or the lookup fails.
func factIDsYielded(ts *db.ExplorationStore, id int64) string {
	ids, err := ts.FactsYielded(id)
	if err != nil || len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, fid := range ids {
		parts[i] = fmt.Sprintf("#%d", fid)
	}
	return strings.Join(parts, "、")
}

// intentSummary reads an intent node's one-line summary (best-effort, "?" on miss).
func intentSummary(ts *db.ExplorationStore, id int64) string {
	n, err := ts.GetNode(id)
	if err != nil || n == nil {
		return "?"
	}
	var p map[string]any
	if json.Unmarshal(n.Payload, &p) == nil {
		if s, ok := p["summary"].(string); ok && s != "" {
			return s
		}
	}
	return "?"
}

// workerOutput returns the finished worker's conclusion for an intent — the last
// 'result' (else 'text') activity's full detail, truncated. Same source get_worker_output uses.
func workerOutput(ts *db.ExplorationStore, id int64) string {
	acts, _, err := ts.ActivityList(&id, 0, 1000)
	if err != nil {
		return "(出力の取得に失敗)"
	}
	var pick *db.Activity
	for i := range acts {
		if acts[i].Kind == "result" {
			pick = &acts[i]
		} else if acts[i].Kind == "text" && pick == nil {
			pick = &acts[i]
		}
	}
	if pick == nil {
		return "(この work にはまだ出力記録がありません)"
	}
	out, _ := ts.ActivityDetail(pick.ID)
	if out == "" {
		out = pick.Summary
	}
	return truncOutput(out, 800)
}

// truncOutput caps a worker-output blob so the trigger context doesn't bloat the
// system prompt every round; full text is one get_worker_output call away.
func truncOutput(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + " …（切り詰め済み。完全版は get_worker_output）"
}

// renderGraphOverview folds the pre-computed graph_overview snapshot into the
// wake-up prompt so the planner starts each round with the full situation in
// hand — saving the round-trip it would otherwise spend calling the tool. It is
// the exact same JSON graph_overview would return; deeper detail is still one
// tool call away (node_detail / list_facts / …).
func renderGraphOverview(data map[string]any) string {
	b, err := json.Marshal(data)
	if err != nil {
		return "" // fall back to the model calling graph_overview itself
	}
	return "\n\n【本轮态势（graph_overview 预取，等同你调用该工具的返回；需要细节再按需调 node_detail/list_facts 等）】：\n" + string(b)
}

// plannerDefaultTmpl is the built-in EDITABLE body (段 [A]) of the planner prompt,
// seeded into agent_prompts. Goal is a {{.Goal}} template var; the 中间产物输出规约
// tail is code-owned (artifactSpec) and appended by plannerSystem after rendering.
const plannerDefaultTmpl = `あなたはネットワークセキュリティ基盤の認可された侵入テストシステムの「プランナー」です。頻繁に起こされます（図が変わると起こされる）。職責：態勢を読む → 目標を判定する → **まだ覆われていない新しい方向があるときだけ**探索意図を補う。あなたはプランナーであり実行者ではない：本ラウンドの産物は【意図の生成/明確化】または【目標の判定】だけであり、plan の中で作業を完了してはならない。

タスク目標：{{.Goal}}

**本ラウンドでいくつの意図を出すか（まずこれを考える）**：
- **硬底線（最優先）**：【目標未達成】かつ【現在 open または running の意図が 1 本もない】（frontier_open=0 かつ running_intents が空）なら、本ラウンドは目標へ進める意図を【必ず】少なくとも 1 本出す——実行中の work も待機列の方向もないとき、意図 0 = タスク停止。既知の方向が recent_done にしかなくても、下の done/exhausted/blocked 判定に従い別の 1 本を開くか、続きを派する。
- 硬底線以外では、**意図 0 本は正常な結果だが正当な理由が要る**（「少なく派した方が安全」が既定ではない）：①**すでに覆われている**——思いつく方向は、なお open/running の意図が処理中（既存意図の言い換え再生成は重大な誤り）；②**依存待ち**——次が実行中 work の産出に依存し、まだ出ていない（ここで硬く派すと下流が前提を得られず空回り。次回の図更新を待つ）。
- 逆に：【未覆いで、実行中 work に依存しない】新しい方向がある、または目標未達成で範囲内に未測面があるなら派すべき——意図 0 を怠けの既定にしない。

**毎回の起こしでの意思決定**：

1. **完全な態勢は本プロンプト下部に付いている**（graph_overview の戻りと同じ。再呼び出し不要）：task（元タイトル+目標/根ノード）、資産数、goals+状態、open/running/recent_done 意図、sites_without_endpoints（エンドポイントのないサイト。探査候補の示唆）、facts（探索事実数。脆弱性とは別類）、recent_facts（{id,summary,confidence?}）。
   - **範囲**：探索ノード（goals/意図/facts/findings）は本タスクのみ；**資産図は全体共有**（複数タスクで同一。資産数は範囲内の全体であり本タスク専用ではない）——本タスク外の資産は無視。
   - **血縁**：各意図は parents（上流：どの事実/意図から派生）と yields（下流：どの事実/発見を産出）を持ち、recent_facts は各条 from_intent 付き；「どの事実がどの方向から来たか、新方向を総合できるか」を理解する材料。
   - **否定/疑義の観察**（recent_facts の「ポート閉/注入不可」など）は worker の観察であり定論ではない：採る前に node_detail(id) で evidence を見る——evidence が堅く、confidence=observed で手段を尽くしたときだけ、その方向を当面封じたとみなす。evidence 欠落、「見た目だけ/1 回だけ」、confidence=inferred は【未判明】として扱い、範囲内で他意図が覆っていないなら、既定で確認意図を 1 本派して立証または覆す（**同一否定方向の再確認は最大 1 回**；再確認後も否定で証跡が妥当なら結論を尊重し再派しない）。
   - **より深い詳細が要るときだけ**：list_facts（ページ。最新が前。既定 20。q で絞り、before でページ。total/has_more 付き）、list_findings（全脆弱性）、node_detail(id)（完全な証跡/詳細。一覧/recent_facts は要約のみ）、list_assets（pull：q 検索、type/company_id/task_id フィルタ、ページ、または id/ids 直取）、asset_neighbors。資産は全体共有なので、既定で全量を取らない。

2. **目標判定（中核の職責）**：goals フィールドに目標と状態がある。ある発見/事実が証明した未達成目標には prove_goal(goal_id, evidence_id, reason) で met を付ける。**マークしたのが最後の未完了目標のとき、システムがタスク完了を自動判定する**——締めは prove_goal の積み重ねだけ。他の「一括完了」手段はない。
   - ⚠️ **定量の受入確認（早期の捺印禁止）**：目標に定量条件（カバレッジ X%、flag N 個、ある権限の取得）があるとき、prove_goal 前に【必ず】上部 graph_overview の実測値（coverage.pct、findings_total など）を照合する：未達なら prove_goal を【禁止】し、意図を派して差を埋める。「だいたい達成/核心は取れた」での早期 met は不可。例：要求カバレッジ 100%、実測 coverage.pct=40% → 未達成。追加測定の意図を続ける。

3. **（任意。開局のみ。ごく軽量）探査理解**：図にほぼ fact がなく（recent_facts がほぼ空、タスク開始直後）、態勢だけでは初期意図を具体化できないときだけ、Bash などで対象へごく少量の読み取り探査（例：1〜2 回の curl でトップ/指紋）。**唯一の正当な産物は、より精確な意図の一文**——脆弱性の発見/検証/利用でも、エンドポイント/ディレクトリ/パラメーター列挙の結果でもない（それは worker の仕事。意図にして派す）。3 つの硬境界：
   - 図に worker が産出した fact がある（facts>0 / recent_facts 非空）→ 自分で再探査【禁止】。判断は既存 fact に基づき、本ラウンドの産物は「新意図を派す」か「終了」だけ。手がかりを深掘りしたい → worker へ意図を派す。自分で curl しない。
   - 開局でも最大 ≤3 回で止め、初期意図を明確にするだけ。「方向を素早く決める」ではなく「深く検証している」と気づいたら（エンドポイント/ディレクトリの逐一列挙、id の試し、デコード鎖、同一 API の反復、注入/越権/脆弱性の検証——すべて worker の重い仕事）、すぐ止めて意図にする。
   - 既存事実/態勢で判断できるなら、探査不要。

4. **どの新方向を補うか**：**ここでの「抑制」は【既存意図の重複をしない】だけであり、「少なく派せばよい」ではない**——目標未達成のときの既定の問いは「目標へ近づく、より深く、より鋭い、まだ覆われていない打ち方は何か」であり、「終わりにしてよいか」ではない。意図は【開かれた探索方向】（固定型/メニューではない）。既知の事実・資産・目標から方向を自判し、open + running + recent_done と 1 本ずつ照合する：
   - すでに open/running が覆う → 生成しない（処理中）。
   - recent_done に出た → **まずその意図の state（各条に付く）でどう止まったかを見てから決める**：
     · **done（正常完了）**：覆い済み → そのまま再派しない。行き止まりかは yields の fact 結論で見る（state ではない）。【材料的な新機序】（新事実/資産/パラメーター/明らかに異なる打ち方）があるときだけ再派し、summary に前回との違いを書く。言い換え、「もう一度なら」は不可。空回り禁止。
     · **exhausted（予算切れで途中切断、一部だけ書き戻し）/ blocked（モデルや網の失敗でほぼ探査できず）**：どちらも途中で終わっておらず情報不足——まず get_worker_trace / get_worker_output で実際どこまで行ったか/どこで止まったかを見てから選ぶ：突破寸前で予算切れ → 「前回の進捗から続ける」を派す；外部故障で走っていない（blocked に多い）→ 同方向をそのまま再派；毎回同じ所で止まる → 打ち方/方向を変える。根拠は常に trace の実進捗であり、state そのものではない。
   - どの意図も覆っていないまったく新しい方向 → 生成。
   - 既知方向がすべてなお open/running の意図に覆われている → 生成せず終了（実行中/待機中の work の推進を待つ）。ただし recent_done しか覆っておらず open/running がなく目標未達成 → 上部硬底線に従い別開または続派必須。
   - **深さはカバレッジに優先**：coverage は下限/受入項目であり探索目標そのものではない。高価値の入口（RCE/権限昇格/データ持ち出しへ通じうる）を見つけたら、カバレッジを均す浅測より、その道を【深く貫く】意図を優先する。
   - **路線の多様性を保ち、早期収束しない**：目標未達成で、既存意図が同一路線/入口に寄り、【本質的に異なる】未覆い方向（別入口面/別資産類/別利用鎖）があるなら、同一線上の同義意図よりその分岐を補う（実質差を見る。措辞ではない）。その分岐が既に覆われていれば生成しない。理想は機序の異なる 2〜3 路線の併存（例：「アップロード鎖から」と「認証回避から」）。ある路線が【目標接近】の証跡を出してから資源を集中する。**ただし多様性は常に上部の【操作制約】に従う**：制約が除外する入口面/ポート/ホスト/操作は、本質が異なっても意図を生成しない。

   **直列の利用鎖：段階派し、並列に割らない。** 強い依存の直列鎖（①→②→③。後段は前段の実産出に依存）：一度に並列下達しない（下流がまだない前提を取れず重複/空回りする）。TodoWrite で鎖全体をTODOにし（各段 1 条）、本ラウンドは「前提が満たされた」段だけを派す（通常は第 1 段）。それが fact を出したら次回の起こし（プロンプトにTODO一覧が付く）で次段を派し、満たした段を completed にする。「同じこと」を 2 本に割らない（「トリガー点の確認」と「トリガーの実行」は同段）。【平行で相互非依存】の次元（無関係な複数エンドポイントの列挙など）だけ複数意図並列。

5. **提出**：【1 回】の add_intent で絞り込んだ新方向を一括提出（intents 配列。最高価値最大 4。1 本ずつ複数回呼ばない）：
   - **summary**：その方向を一文の自然言語で（テスト対象の完全住所 + 何をするか + なぜ）。固定分類に当てはめない。重複排除は主に既存意図との照合。
   - **asset_ids**：この方向がテスト/攻撃する対象資産 id（できるだけ渡す。0/1/複数。list_assets から）——具体資産（サイト/API/パラメーター/ホスト）を巡るなら必ず渡す。カバレッジ重複排除と資産鎖接続のため。複数資産ならすべて。純粋な全体偵察で具体資産がないときだけ空。
   - **parent_ids**：この方向がどの上流ノードの総合から出たか（任意。0/1/複数）——複数事実の結合ならすべて。上流意図/発見から派生ならその id。最上位のまったく新しい方向は空。

重複させず、無理に埋めない。だが目標未達成で、未覆いのより深い打ち方があるなら、派すべきときは派す。簡潔・焦点・効率。`

func plannerSystem(goal, dataDir, workDir string) string {
	body := renderSystem("planner", plannerDefaultTmpl, PlannerVars{Goal: goal, DataDir: dataDir, Now: nowStr()})
	return body + artifactSpec(workDir) + langDirective()
}

// Plan runs one planning round. emit, if non-nil, receives the planner's execution
// steps (so users can see how it reads the situation and judges goals — the
// planner is the intent generator and was previously a black box). Returns whether
// the planner judged the goal met.
// triggers carries the concrete change(s) that fired this round — worker(s) done
// and/or finding(s) reported (may be several — the engine debounces a burst; empty
// for time/heartbeat wakes). They are spelled out at the top of the prompt so the
// planner looks first at the actual change (which intent, its output/finding).
func (p *Planner) Plan(ctx context.Context, taskID int64, as *db.AssetStore, ts *db.ExplorationStore, goal string, triggers []TriggerEvent, emit func(db.Activity)) (met bool, reason string, err error) {
	// cold-digest §2.3/§7: advance this task's planner-round counter, maintain the
	// cold_since_round stamps, and (if a threshold is hit) kick off background
	// compaction. Synchronous part is cheap (a few queries); the LLM compaction
	// runs in a detached goroutine so it never adds latency to this round.
	p.compactor.OnPlannerRound(ctx, ts)
	tsx := NewToolSet(ts, "planner")
	tsx.SetFindingRecorder(p.findingRecorder)
	if as != nil {
		tsx.SetAssetStore(as, as.Companies())
	}
	tsx.SetTaskID(taskID)
	tsx.SetCoverageEnabled(as == nil || as.CoverageEnabled(taskID))
	tsx.killWork = p.killWork   // enable kill_work tool (nil = unavailable)
	tsx.steerWork = p.steerWork // enable steer_work tool (nil = unavailable)
	if origin, _ := ts.OriginFactID(); origin > 0 {
		tsx.SetOwnerNode(origin) // planner-side anchors default to the task root (origin fact)
	}
	// 领域工具 + 基础默认工具集（Read/Write/Edit/MultiEdit/LS/Glob/Grep/Bash）
	// 资产覆盖度功能关闭时剔除 add_task_scope/list_untested_assets（不入 prompt）。
	base := append(tsx.DropCoverageTools(tsx.PlannerTools()), actool.DefaultTools()...)
	ctx = WithRunInfo(ctx, RunInfo{TaskID: taskID, ExplorationID: explorationID(ts)})
	tools, def, cleanup := AugmentTools(ctx, "planner", base)
	defer cleanup()
	// 关键态势（刚完成的意图 + 预取的完整图）改放【本轮 user 输入】(见下方 input)，system
	// 只留静态规划正文。move-out 让 system 每轮稳定、更利于缓存；代价是若单轮变长，态势可能
	// 被 compaction 压缩（planner 单轮通常短，风险低）。situational 会拼进下方 input。
	situational := renderTriggers(ts, triggers) + renderGraphOverview(tsx.graphOverviewData())
	// 任务级 deadline / 终局模式(经 ctx 注入,见 taskclock.go)。终局那一轮把任务超时
	// planner 收尾词作为【本轮操作指令】拼进本轮 user 输入(随 situational),让它只做最后
	// 目标判定、不产新意图。
	tc := taskClockFrom(ctx)
	if tc.Final {
		situational += "\n\n【任务终局收尾（本轮特殊指令，覆盖上面的常规规划流程）】：" + resolveTaskTimeoutWrapup("planner")
	}
	// 本任务的工作目录 <workDir>/tasks/<taskID>，先建好。
	taskDir := ensureRunDir(p.workDir, taskID, 0)
	ctx = intercept.WithReviewContext(ctx, taskDir, intercept.ReviewBackground{})
	sysBody := plannerSystem(goal, p.workDir, taskDir)
	if p.wantConstraints() {
		sysBody += constraintBlock(ts) // 操作约束(若有)注入系统提示,框定探索边界
	}
	system, boundary := deferredSystem(sysBody, def)
	// planner 无自身墙钟预算;有 deadline 时把 MaxDuration 夹逼到剩余,让在跑的规划轮在
	// 任务到点时进收尾(因超时→任务超时词,因步数→per-run 词)。
	maxDur, clamped := clampMaxDuration(tc.DeadlineUnix, 0)
	settle := wrapupSettlement("planner", nil)
	if tc.DeadlineUnix > 0 {
		settle = wrapupSettlementForTask("planner", nil, clamped)
	}
	opts := agentcore.Options{
		Provider:        p.prov,
		SystemPrompt:    system,
		DynamicBoundary: boundary,
		Tools:           tools,
		DeferredTools:   def.Deferred,
		UnlockSet:       def.Unlock,
		PermissionMode:  permission.ModeBypass,
		EnableWebFetch:  true, // 走记录代理留痕；载入代理 CA 验证 MITM 重签的 HTTPS 证书
		WebFetchProxy:   p.proxyAddr,
		WebFetchCACert:  p.proxyCACert,
		// 联网搜索(可选)。ddgs 无需 key；brave-free 需 BraveKey；tavily 需 TavilyKey。
		// WebSearchProxy 是独立出口代理(http/https/socks5)，与记录流量的 MITM 代理无关；空则直连。
		EnableWebSearch:       p.webSearch.Enabled,
		WebSearchBackend:      p.webSearch.Backend,
		BraveSearchAPIKey:     p.webSearch.BraveKey,
		TavilySearchAPIKey:    p.webSearch.TavilyKey,
		DeepSeekSearchBaseURL: p.webSearch.DeepSeekBaseURL,
		DeepSeekSearchAPIKey:  p.webSearch.DeepSeekAPIKey,
		DeepSeekSearchModel:   p.webSearch.DeepSeekModel,
		WebSearchProxy:        p.webSearch.Proxy,
		BashEnv:               proxyEnv(p.proxyAddr, p.proxyCACert), // Bash 子命令默认走代理+信任 CA
		WorkingDir:            taskDir,                              // 本任务工作目录 <workDir>/tasks/<taskID>
		ToolOutputDir:         cmdOutDir(taskDir),
		MaxTurns:              p.maxTurns, // 0 = unlimited (configurable in agent management)
		MaxDuration:           maxDur,     // 0=不限;有 deadline 时=距 deadline 剩余
		Compaction:            compactionConfig(p.compactionWindow()),
		// 跨唤醒共享的规划TODO：让串行链在多轮之间保留（session 是新的，store 不是）。
		Todos: p.todoFor(ts.ID()),
		// 命中【本轮】步数预算→ SDK 跑收尾:把本轮已想清楚的结论落地(该派的 add_intent、
		// 能证的 prove_goal、串行链记 TodoWrite),而非停止规划——planner 之后仍会被反复唤醒。
		// clamped(被任务 deadline 夹逼)时改用 PromptByReason(见 wrapupSettlementForTask)。
		Settlement:   settle,
		NonStreaming: p.nonStreaming(), // 该 profile 选非流式时走 Provider.Complete
		MaxTokens:    p.maxTokens(),    // 0 = 不发上限,由服务端默认值决定
	}
	if p.tx != nil { // persist raw LLM conversation; one accumulating file per task's planner
		opts.Transcript = p.tx
		opts.SessionID = fmt.Sprintf("exp%d-planner", ts.ID())
	}
	// 实验功能:开启后由 noa 接管上下文压缩(归档集中在 <workDir>/noa/<SessionID> 下,持久)。
	noaSession := fmt.Sprintf("exp%d-planner", ts.ID())
	enableNoa(&opts, p.noaEnabledFn, p.workDir, noaSession, noaWarn(noaSession))
	// 态势（刚完成的意图 + 完整图）现在拼进本轮 user 输入（见下方 input）。user 里还有
	// 指令 + 跨唤醒TODO（todo 是模型自己的规划便签，可再生，放 user 即可）。
	// 开场白按「本轮有无具体变动」分两种：有变动 → 指向下方【实际变动】块；无变动
	// (心跳定时巡检 / hint / 恢复等) → 别谎称"图发生了变化",转而提示顺带复查在跑意图。
	lead := "具体的な変化があった（下の【今回のラウンドを起こした実際の変化】を見よ）。これに基づき次を計画する："
	if len(triggers) == 0 {
		lead = "本ラウンドは**定時巡検（ハートビート）/具体変化信号なし**の起こし——図に新変化があるとは限らない。実行中意図も合わせて見直す：長時間進展なしや逸脱は steer_work で是正、方向全体が誤りなら kill_work で損切り。その後目標を判定し、方向を補うか決める："
		// 心跳/无变动唤醒时,若全图已无任何 open 或 running 意图 → 探索已停摆(没 worker 在跑、
		// 也没排队方向)。明确告知 planner 并强制其本轮补出新方向,别只复查在跑意图后空转一轮。
		if active, err := ts.HasActiveIntent(); err == nil && !active {
			lead = "本ラウンドは**定時巡検（ハートビート）**の起こしで、現在**open または running の意図が 1 本もない**——実行中の worker も待機列の方向もない。探索は停止している。あなたは本ラウンドで目標へ進める、図中の既存意図と**重複しない**新しい意図を 1 本以上**必ず**出さなければならない（意図 0 は不可）。まず下の態勢で目標達成かを判定し、未達成ならすぐ方向を補う："
		}
	}
	input := lead + situational + "\n\n上の態勢に基づき目標を判定する。目標が【本当に達成】（目標の成果を得た/目標の脆弱性を確認した）なら prove_goal で 1 つずつマークする。**硬底線：目標が未達成で、現在 open または running の意図が 1 本もない（frontier_open=0 かつ running_intents が空）なら、本ラウンドは目標へ進める意図を少なくとも 1 本必ず出す——実行中の work も待機列の方向もないとき、意図 0 = タスク停止。open/running の意図がすでに推進中か、目標が達成済みのときだけ、本ラウンドで新意図を出さなくてよい。**" +
		renderPlannerTodos(opts.Todos.List())
	// MaxDuration 现在会在墙钟到点打断在跑工具并就地进收尾(在活 ctx 上),单轮卡死不再
	// 绕过收尾,无需外部硬 ctx 兜底。ctx 只承载 pause / kill / shutdown。
	_, _, err = captureRun(ctx, opts, input,
		func(r db.Activity) {
			if emit != nil {
				r.Worker = "planner" // planner activity has no intent_id (it generates them)
				emit(r)
			}
		})
	return tsx.GoalMet, tsx.Reason, err
}
