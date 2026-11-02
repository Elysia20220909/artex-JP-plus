package agent

import (
	"context"

	"github.com/Autumn-27/artex/db"
)

// FindingRecorder is injected by the host; agents never synthesize or copy
// evidence bodies themselves. Its implementation owns the atomic write.
type FindingRecorder interface {
	Record(context.Context, db.RecordFindingInput, []db.TrafficRef) (*db.RecordedFinding, error)
}

// Tool-use guidance is appended without replacing the user's editable prompt.
// It does not require capture or claim that unavailable traffic tools exist.
const findingTrafficGuidance = "確認した HTTP 証跡があるときは、先に traffic_search / traffic_get で実記録を照合し、report_finding の traffic_refs に再現順でバインドする。ドメインと時刻は候補絞りだけに使い、タスク帰属を表さない。TCP など非 HTTP・未収集・正確一致がないときは traffic_refs を省略するか [] とし、evidence に他の検証可能な証跡を残す。ID を推測せず、パケット補充だけの再探査もしない。"

func (t *ToolSet) SetFindingRecorder(r FindingRecorder)   { t.findingRecorder = r }
func (w *Worker) SetFindingRecorder(r FindingRecorder)    { w.findingRecorder = r }
func (p *Planner) SetFindingRecorder(r FindingRecorder)   { p.findingRecorder = r }
func (m *MainAgent) SetFindingRecorder(r FindingRecorder) { m.findingRecorder = r }
