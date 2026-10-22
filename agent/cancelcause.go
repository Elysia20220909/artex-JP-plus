package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/Autumn-27/artex/locale"
)

// AbortCause names why an agent run's context was cancelled. Every cancellation
// site should attach one so the activity trace can report the real initiator.
type AbortCause struct {
	Code  string
	Short string
	Text  string
}

func (c *AbortCause) Error() string { return c.Text }

func cause(code, short, text string) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: text}
}

// Causef builds a cause that includes runtime-specific detail.
func Causef(code, short, format string, args ...any) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: fmt.Sprintf(format, args...)}
}

var (
	// Task-level execution context.
	AbortPausedByUser = cause("paused_by_user", locale.T("用户暂停了任务", "ユーザーがタスクを一時停止しました"),
		locale.T("用户通过任务控制接口（POST /api/tasks/{id}/control，action=pause）暂停了任务。本次 Planner/Worker 运行被主动取消；运行中的意图会退回 frontier(open)，恢复任务后重新领取并从头执行", "ユーザーがタスク制御 API（POST /api/tasks/{id}/control、action=pause）でタスクを一時停止しました。今回の Planner/Worker の実行は意図的にキャンセルされ、実行中の意図は frontier(open) に戻ります。タスクを再開すると、再び受け取って最初から実行します"))
	AbortPausedByOrchestrator = cause("paused_by_orchestrator", locale.T("编排 Agent 暂停了任务", "オーケストレーション Agent がタスクを一時停止しました"),
		locale.T("编排 Agent 调用了 pause_task 工具暂停本任务。本次 Planner/Worker 运行被主动取消；运行中的意图会退回 frontier(open)，恢复后重新执行", "オーケストレーション Agent が pause_task ツールを呼び出して、このタスクを一時停止しました。今回の Planner/Worker の実行は意図的にキャンセルされ、実行中の意図は frontier(open) に戻ります。再開後に再実行します"))
	AbortTaskDeleted = cause("task_deleted", locale.T("任务被删除", "タスクが削除されました"),
		locale.T("任务正在删除（DELETE /api/tasks/{id}），删除屏障已取消该任务正在运行的 Planner、Worker 和主 Agent；本次运行结果不会再被使用", "タスクは削除中（DELETE /api/tasks/{id}）で、削除バリアが、そのタスクで実行中の Planner・Worker・メイン Agent をキャンセルしました。今回の実行結果は、以後使用されません"))
	AbortPausedOnReload = cause("paused_on_reload", locale.T("后端恢复了任务的暂停状态", "バックエンドがタスクの一時停止状態を復元しました"),
		locale.T("后端启动时根据数据库中持久化的状态恢复了任务暂停。本次运行被取消；正常情况下恢复阶段没有正在运行的 Agent", "バックエンドの起動時に、データベースに永続化された状態に基づいて、タスクの一時停止を復元しました。今回の実行はキャンセルされます。通常、復元の段階では実行中の Agent はありません"))
	AbortGoalMet = cause("goal_met", locale.T("规划者判定任务目标已达成", "プランナーがタスクの目標を達成したと判定しました"),
		locale.T("规划者判定任务目标已达成并将任务置为 done，随后取消仍在运行的 Worker；这些意图会标记为 stopped，而不是失败", "プランナーがタスクの目標を達成したと判定してタスクを done にし、その後、まだ実行中の Worker をキャンセルしました。これらの意図は、失敗ではなく stopped としてマークされます"))
	AbortSettleDrainTimeout = cause("settle_drain_timeout", locale.T("任务超时收尾的等待时间已用尽", "タスクのタイムアウト後の締めくくりの待ち時間を使い切りました"),
		locale.T("任务到达 timeout 后等待正在运行的 Worker 优雅收尾，但 90 秒 drain 宽限仍不足，因此执行硬取消；意图会标记为 exhausted，收尾阶段已经写入的事实和资产会保留", "タスクが timeout に達したあと、実行中の Worker が穏やかに締めくくるのを待ちましたが、90 秒の drain の猶予でも足りなかったため、強制キャンセルを実行しました。意図は exhausted としてマークされ、締めくくりの段階ですでに書き込まれた事実と資産は保持されます"))

	// Per-work context.
	AbortKilledByPlanner = cause("killed_by_planner", locale.T("规划者终止了这条意图", "プランナーがこの意図を終了しました"),
		locale.T("规划者调用 kill_work 主动终止了这条意图，通常表示方向跑偏或已无继续价值；意图会标记为 stopped，不会自动重新领取", "プランナーが kill_work を呼び出して、この意図を自ら終了しました。通常は、方向がずれた、または続ける価値がなくなったことを示します。意図は stopped としてマークされ、自動では再び受け取られません"))
	AbortWorkPausedByUser = cause("work_paused_by_user", locale.T("用户暂停了这条 Worker 意图", "ユーザーがこの Worker の意図を一時停止しました"),
		locale.T("用户暂停了正在运行的 Worker。本次调用被取消，意图转为 paused；已经登记的意图、事实、漏洞和活动记录全部保留，恢复后从头重新执行", "ユーザーが、実行中の Worker を一時停止しました。今回の呼び出しはキャンセルされ、意図は paused になります。登録済みの意図・事実・脆弱性・アクティビティの記録はすべて保持され、再開後に最初から再実行します"))
	AbortWorkCancelledByUser = cause("work_cancelled_by_user", locale.T("用户删除了这条 Worker 意图", "ユーザーがこの Worker の意図を削除しました"),
		locale.T("用户删除了正在运行的 Worker。本次调用被取消；Worker 退出写入区后，服务端按用户选择的删除模式处理该意图——假删除仅标记为已删除并保留全部产出，真删除会级联移除该意图及仅由它支撑的下游节点", "ユーザーが、実行中の Worker を削除しました。今回の呼び出しはキャンセルされます。Worker が書き込み領域から抜けたあと、サーバーは、ユーザーが選んだ削除モードに従ってその意図を処理します——論理削除は削除済みとしてマークするだけで、すべての成果物を保持し、物理削除は、その意図と、それだけに支えられている下流のノードを連鎖的に取り除きます"))
	AbortWorkFinished = cause("work_finished", locale.T("Worker 已正常结束并释放 context", "Worker は正常に終了し、context を解放しました"),
		locale.T("Worker 已正常结束，引擎在 detachWork 中释放其 context 资源。这不是运行中断；若它出现在中断消息中，说明取消与收场事件发生了竞态", "Worker は正常に終了し、エンジンが detachWork でその context のリソースを解放しました。これは実行の中断ではありません。中断のメッセージに現れた場合は、キャンセルと終了処理のイベントが競合したことを示します"))
	AbortPausedRaceGuard = cause("paused_race_guard", locale.T("任务暂停期间拒绝启动新运行", "タスクの一時停止中は、新しい実行の開始を拒否しました"),
		locale.T("任务处于暂停状态时，引擎拒绝发出新的执行 context，用于防止 claim 与暂停之间的竞态导致 Worker 继续启动；已领取的意图会退回 frontier", "タスクが一時停止の状態にあるとき、エンジンは新しい実行用の context の発行を拒否します。claim と一時停止の競合により Worker が起動し続けてしまうのを防ぐためです。受け取り済みの意図は frontier に戻ります"))

	// Main Agent and standalone conversation contexts.
	AbortChatStoppedByUser = cause("chat_stopped_by_user", locale.T("用户停止了本轮对话", "ユーザーがこの回の対話を停止しました"),
		locale.T("用户点击了停止，主动中止本轮主 Agent 或会话 Agent 运行。已经产生的活动记录会保留，可以继续发送下一条消息", "ユーザーが停止をクリックし、この回のメイン Agent またはセッション Agent の実行を自ら中止しました。すでに生成されたアクティビティの記録は保持され、次のメッセージを続けて送れます"))
	AbortChatPausedWithTask = cause("chat_paused_with_task", locale.T("任务暂停并中止了主 Agent 对话", "タスクの一時停止により、メイン Agent の対話を中止しました"),
		locale.T("用户暂停任务时，正在运行的主 Agent 对话也被同步取消。已经产生的活动记录会保留；恢复任务后不会自动重放本轮消息", "ユーザーがタスクを一時停止したとき、実行中のメイン Agent の対話も同時にキャンセルされました。すでに生成されたアクティビティの記録は保持され、タスクを再開しても、この回のメッセージは自動では再生されません"))
	AbortChatTurnFinished = cause("chat_turn_finished", locale.T("本轮对话已正常结束并释放 context", "この回の対話は正常に終了し、context を解放しました"),
		locale.T("本轮对话已正常结束，服务端正在释放该轮 context 资源。这不是运行中断；若它出现在中断消息中，说明取消与收场事件发生了竞态", "この回の対話は正常に終了し、サーバーがその回の context のリソースを解放しています。これは実行の中断ではありません。中断のメッセージに現れた場合は、キャンセルと終了処理のイベントが競合したことを示します"))

	// Process-level and per-run hard backstop.
	AbortShutdown = cause("shutdown", locale.T("后端进程正在关闭", "バックエンドのプロセスを終了しています"),
		locale.T("后端进程收到 SIGINT 或 SIGTERM，正在重启、更新或关闭。所有运行中的 Agent 会被取消；重启后残留的 running 意图会重置为 open 并重新执行", "バックエンドのプロセスが SIGINT または SIGTERM を受け取り、再起動・更新・終了しています。実行中のすべての Agent はキャンセルされます。再起動後に残った running の意図は open に戻り、再実行されます"))
	AbortRunHardTimeout = cause("run_hard_timeout", locale.T("单次运行的硬超时兜底已触发", "1回の実行のハードタイムアウトの保険が作動しました"),
		locale.T("单次运行超过软墙钟预算及额外宽限，说明模型请求或某个工具长时间没有返回，导致正常的回合边界收尾无法执行。请重点检查中断前最后一个未返回的工具调用", "1回の実行が、ソフトなウォールクロック予算と追加の猶予を超えました。モデルのリクエストまたはあるツールが長時間返らず、通常のターン境界での締めくくりを実行できなかったことを示します。中断前の最後の未返却のツール呼び出しを、重点的に確認してください"))
)

// AbortReason resolves the named cause attached to a cancelled run context.
func AbortReason(ctx context.Context) (code, short, text string, ok bool) {
	c := context.Cause(ctx)
	if c == nil {
		return "", "", "", false
	}
	var ac *AbortCause
	if errors.As(c, &ac) {
		return ac.Code, ac.Short, ac.Text, true
	}
	switch {
	case errors.Is(c, context.DeadlineExceeded):
		return "deadline_exceeded", locale.T("上游 context 到达 deadline", "上流の context が deadline に達しました"),
			locale.T("上游 context 到达 deadline，但设置方没有通过 WithTimeoutCause 附加具名原因: ", "上流の context が deadline に達しましたが、設定した側が WithTimeoutCause で名前付きの原因を付けていません: ") + c.Error(), true
	case errors.Is(c, context.Canceled):
		return "canceled_no_cause", locale.T("取消方未附加具名原因", "キャンセルした側が名前付きの原因を付けていません"),
			locale.T("上游 context 被取消，但取消方没有通过 context.WithCancelCause 附加具名原因；请在 agent/cancelcause.go 登记原因并接入该取消点", "上流の context がキャンセルされましたが、キャンセルした側が context.WithCancelCause で名前付きの原因を付けていません。agent/cancelcause.go に原因を登録し、そのキャンセル箇所に組み込んでください"), true
	default:
		return "other", firstLine(c.Error(), 80), c.Error(), true
	}
}
