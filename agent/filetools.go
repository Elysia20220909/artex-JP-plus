package agent

import (
	actool "github.com/Autumn-27/norma/tool"

	"github.com/Autumn-27/artex/filetools"
	"github.com/Autumn-27/artex/guard"
)

// defaultTools は、norma の DefaultTools と同じ道具を同じ順に並べる。ファイルの道具（Read・
// Write・Edit・MultiEdit・LS）だけは、guard の判定と同じ根の中でだけ開く写し（filetools）に
// 置き換える。norma の版は名前で開き直すので、判定のあとにリンクへ差し替えられると、範囲の外に
// 届く（#201）。Glob と Grep は、まだ norma のまま（第 2 段）。
func defaultTools() []actool.CoreTool {
	scope := filetools.Scope(guard.FileScope)
	return []actool.CoreTool{
		filetools.NewRead(scope), filetools.NewWrite(scope), filetools.NewEdit(scope),
		filetools.NewMultiEdit(scope), filetools.NewLS(scope),
		actool.NewGlob(), actool.NewGrep(), actool.NewBash(), actool.NewSleep(),
	}
}
