package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Autumn-27/norma/harness"

	"github.com/Autumn-27/artex/locale"
)

// runTrace retains the latest tool call so an interrupted run can identify the
// operation that was still in flight.
type runTrace struct {
	startedAt time.Time
	id        string
	name      string
	input     string
	at        time.Time
	pending   bool
}

func (t *runTrace) start(id, name, input string) {
	t.id, t.name, t.input, t.at, t.pending = id, name, input, time.Now(), true
}

func (t *runTrace) done(id string) {
	if id == t.id {
		t.pending = false
	}
}

var reasonHint = map[harness.TerminalReason]string{
	harness.ReasonCompleted:         locale.T("模型正常结束了本轮，但没有留下文字总结；事实和资产以本轮工具调用记录为准", "モデルはこのターンを正常に終了しましたが、文章の要約を残していません。事実と資産は、このターンのツール呼び出しの記録を正とします"),
	harness.ReasonMaxTurns:          locale.T("达到步数上限(MaxTurns)：SDK 已执行收尾并写回事实和资产，意图会标记为 exhausted，供规划者换方向继续，而不是作为失败处理", "ステップ数の上限(MaxTurns)に達しました：SDK が締めくくりを実行して事実と資産を書き戻し、意図は exhausted としてマークされます。プランナーが方針を変えて続けられるようにするためで、失敗としては扱いません"),
	harness.ReasonTimeout:           locale.T("达到单次运行的墙钟预算(MaxDuration)：到点会打断在跑的工具并就地进收尾，把已识别的事实和资产写回，意图会标记为 exhausted", "1回の実行のウォールクロック予算(MaxDuration)に達しました：時刻になると、実行中のツールを中断してその場で締めくくりに入り、識別済みの事実と資産を書き戻します。意図は exhausted としてマークされます"),
	harness.ReasonModelError:        locale.T("模型或 API 调用失败（网络、鉴权、限流、供应商 5xx 等），重试用尽后意图标记为 blocked——传输层故障导致这条意图基本没真正探成；查其执行过程（get_worker_trace）后再决定重派或换法", "モデルまたは API の呼び出しに失敗しました（ネットワーク、認証、レート制限、プロバイダーの 5xx など）。リトライを使い切ったあと、意図は blocked としてマークされます——通信層の障害により、この意図はほとんど実際には探索されていません。実行過程（get_worker_trace）を確認してから、再割り当てするか方法を変えるかを決めてください"),
	harness.ReasonBlockingLimit:     locale.T("上下文长度达到硬上限，请求在发出前被拦截；应收窄意图粒度或压缩工具返回", "コンテキスト長がハードリミットに達し、リクエストは送信前にブロックされました。意図の粒度を絞るか、ツールの返り値を圧縮してください"),
	harness.ReasonPromptTooLong:     locale.T("提示词过长且上下文压缩重试已经用尽，无法继续执行", "プロンプトが長すぎ、コンテキスト圧縮のリトライも使い切ったため、実行を続けられません"),
	harness.ReasonImageError:        locale.T("当前模型不支持本轮多模态内容；请切换支持视觉的模型或避免工具返回图片", "現在のモデルは、このターンのマルチモーダルな内容に対応していません。画像に対応したモデルに切り替えるか、ツールが画像を返さないようにしてください"),
	harness.ReasonStopHookPrevented: locale.T("Stop 钩子阻止本轮结束，随后未能继续；请检查任务 Guard 规则是否过严", "Stop フックがこのターンの終了を阻止し、その後、続行できませんでした。タスクの Guard ルールが厳しすぎないか確認してください"),
	harness.ReasonHookStopped:       locale.T("工具或钩子主动停止继续执行，例如越界目标或禁用命令；请检查最后一条 tool_result 的拦截说明", "ツールまたはフックが、範囲外の対象や禁止コマンドなどを理由に、実行の継続を自ら停止しました。最後の tool_result にあるブロックの説明を確認してください"),
	harness.ReasonAbortedStreaming:  locale.T("运行在模型输出流式生成阶段被取消", "実行は、モデルの出力をストリーミング生成している段階でキャンセルされました"),
	harness.ReasonAbortedTools:      locale.T("运行在工具执行阶段被取消", "実行は、ツールの実行段階でキャンセルされました"),
}

// terminalText renders a terminal event with no final text into a compact summary
// and a Markdown detail block.
func terminalText(ctx context.Context, term *harness.Terminal, tr *runTrace) (string, string) {
	reason := term.Reason
	aborted := reason == harness.ReasonAbortedStreaming || reason == harness.ReasonAbortedTools
	// Prompt may return ctx.Err directly without a terminal event. Preserve the
	// cancellation cause instead of falling back to an empty/unknown terminal reason.
	if reason == "" && ctx.Err() != nil {
		aborted = true
	}

	var sum string
	if aborted {
		_, short, _, ok := AbortReason(ctx)
		if !ok {
			short = locale.T("未能取得取消原因", "キャンセルの原因を取得できませんでした")
		}
		stage := locale.T("执行过程中", "実行の途中")
		switch reason {
		case harness.ReasonAbortedStreaming:
			stage = locale.T("模型输出阶段", "モデルの出力中")
		case harness.ReasonAbortedTools:
			stage = locale.T("工具执行阶段", "ツールの実行中")
		}
		sum = locale.T("（运行被中断：", "（実行が中断されました：") + short + locale.T("；停在", "；中断した段階：") + stage + progressSuffix(term, tr) + locale.T("，未完成）", "、未完了）")
	} else if reason == harness.ReasonMaxTurns || reason == harness.ReasonTimeout {
		sum = locale.T("（达到运行预算上限(", "（実行の予算上限(") + string(reason) + locale.T(")，已收尾写回事实", ")に達したため、締めくくりとして事実を書き戻しました") + progressSuffix(term, tr) + locale.T("；本次无文字总结）", "；今回は文章の要約がありません）")
	} else {
		hint := terminalReasonHint(reason)
		sum = locale.T("（无文字总结，终态 ", "（文章の要約なし、終了状態 ") + terminalReasonLabel(reason) + "：" + firstLine(hint, 80) + "）"
	}

	var b strings.Builder
	b.WriteString(sum)
	b.WriteString("\n\n")
	displayReason := terminalReasonLabel(reason)
	fmt.Fprintf(&b, locale.T("- **终态**: `%s` - %s\n", "- **終了状態**: `%s` - %s\n"), displayReason, terminalReasonHint(reason))
	if aborted {
		code, _, why, ok := AbortReason(ctx)
		if ok {
			fmt.Fprintf(&b, locale.T("- **中断原因** (`%s`): %s\n", "- **中断の原因** (`%s`): %s\n"), code, why)
		} else {
			b.WriteString(locale.T("- **中断原因**: 无法取得；取消方可能没有通过 context.WithCancelCause 附加具名原因\n", "- **中断の原因**: 取得できません。キャンセルした側が context.WithCancelCause で名前付きの原因を付けていない可能性があります\n"))
		}
	}
	if term.Err != nil {
		fmt.Fprintf(&b, locale.T("- **底层错误**: `%v`\n", "- **下位のエラー**: `%v`\n"), term.Err)
	}
	if aborted && strings.TrimSpace(term.Text) != "" {
		b.WriteString(locale.T("- **取消前已生成的部分输出**:\n\n", "- **キャンセル前に生成済みの部分的な出力**:\n\n"))
		b.WriteString(term.Text)
		b.WriteString("\n\n")
	}
	if term.Turns > 0 {
		fmt.Fprintf(&b, locale.T("- **已执行**: %d 轮模型回合\n", "- **実行済み**: モデルのターン %d 回\n"), term.Turns)
	}
	if !tr.startedAt.IsZero() {
		fmt.Fprintf(&b, locale.T("- **本次运行耗时**: %s\n", "- **今回の実行時間**: %s\n"), roundDur(time.Since(tr.startedAt)))
	}
	if u := term.Usage; u.InputTokens+u.OutputTokens+u.CacheReadTokens+u.CacheWriteTokens > 0 {
		fmt.Fprintf(&b, locale.T("- **累计 token**: 输入 %d / 输出 %d / 缓存读 %d / 缓存写 %d\n", "- **累計トークン**: 入力 %d / 出力 %d / キャッシュ読み取り %d / キャッシュ書き込み %d\n"),
			u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens)
	}
	if tr.name == "" {
		b.WriteString(locale.T("- **工具调用**: 本次运行还没有发出工具调用就结束了\n", "- **ツール呼び出し**: 今回の実行は、ツールを呼び出す前に終了しました\n"))
	} else if tr.pending {
		fmt.Fprintf(&b, locale.T("- **中断时正在执行的工具**: `%s`（已运行 %s，**未返回结果**）\n\n  ```json\n  %s\n  ```\n", "- **中断時に実行中だったツール**: `%s`（%s 実行、**結果は未返却**）\n\n  ```json\n  %s\n  ```\n"),
			tr.name, roundDur(time.Since(tr.at)), firstLine(tr.input, 300))
	} else {
		fmt.Fprintf(&b, locale.T("- **中断前最后一个工具**: `%s`（已正常返回）\n", "- **中断前の最後のツール**: `%s`（正常に返却済み）\n"), tr.name)
	}
	return sum, b.String()
}

func terminalReasonLabel(reason harness.TerminalReason) string {
	if reason == "" {
		return "context_canceled"
	}
	return string(reason)
}

func terminalReasonHint(reason harness.TerminalReason) string {
	if hint := reasonHint[reason]; hint != "" {
		return hint
	}
	if reason == "" {
		return locale.T("运行的 context 已取消，但底层没有产生 Terminal 事件", "実行の context はキャンセルされましたが、下位で Terminal イベントが発生しませんでした")
	}
	return locale.T("未知终态；harness 可能新增了 TerminalReason，请补充 reasonHint", "不明な終了状態です。harness が新しい TerminalReason を追加した可能性があります。reasonHint に追記してください")
}

func progressSuffix(term *harness.Terminal, tr *runTrace) string {
	var parts []string
	if term.Turns > 0 {
		parts = append(parts, fmt.Sprintf(locale.T("%d 轮", "%d ターン"), term.Turns))
	}
	if !tr.startedAt.IsZero() {
		parts = append(parts, roundDur(time.Since(tr.startedAt)))
	}
	if len(parts) == 0 {
		return ""
	}
	return locale.T("，已运行 ", "、これまでの実行：") + strings.Join(parts, " / ")
}

func roundDur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return d.Round(100 * time.Millisecond).String()
	case d < time.Hour:
		return d.Round(time.Second).String()
	default:
		return d.Round(time.Minute).String()
	}
}
