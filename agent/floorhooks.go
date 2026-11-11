package agent

import (
	"github.com/Autumn-27/artex/guard"
	"github.com/Autumn-27/norma/hook"
)

// floorHooks は、planner・main agent のセッションに付ける、固定の床（Tor の拒否）
// だけのフックを返す。これらの役割は worker・chat と違って guard を通していなかったが、
// 同じ Bash・WebFetch を持つので、床だけはここでも外れないようにする。
// g が nil でも床は必ず掛かる（その場合、拒否の記録先が無いだけである）。
func floorHooks(g *guard.Guard) *hook.Registry {
	if g == nil {
		g = guard.New()
	}
	return g.FloorHooks()
}
