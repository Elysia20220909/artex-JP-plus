package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Autumn-27/artex/guard"
)

// planner・main agent のセッションにも Tor の拒否が掛かる。guard を渡していなくても
// 床は外れず、渡していれば拒否がその監査ログに残る。
func TestFloorHooksBlockTorForPlannerAndMainAgent(t *testing.T) {
	raw, _ := json.Marshal(map[string]string{"command": "torsocks curl https://acme.com/"})

	for name, g := range map[string]*guard.Guard{"no guard": nil, "with guard": guard.New()} {
		blocked, _, _ := floorHooks(g).PreToolUse(context.Background(), "Bash", raw)
		if !blocked {
			t.Errorf("%s: a Tor command must be blocked", name)
		}
		if g != nil && len(g.Audit()) != 1 {
			t.Errorf("%s: the refusal must reach the guard's audit log, got %d rows", name, len(g.Audit()))
		}
	}

	p, m := &Planner{}, &MainAgent{}
	g := guard.New()
	p.SetGuard(g)
	m.SetGuard(g)
	if p.guard != g || m.guard != g {
		t.Error("SetGuard must store the guard on the planner and the main agent")
	}
}
