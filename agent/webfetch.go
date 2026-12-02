package agent

import (
	actool "github.com/Autumn-27/norma/tool"

	"github.com/Autumn-27/artex/webfetch"
)

// webFetchTool は、エージェントに渡す WebFetch を作る。proxy は記録プロキシのアドレス
// （タスクの認証情報を含む）で、空なら直接つなぐ。
//
// norma の WebFetch（agentcore の EnableWebFetch）は使わない。プロキシを通した取得が失敗すると、
// プロキシを通さずに取り直すためである（#177）。webfetch パッケージは、その取り直しを外した写し。
func webFetchTool(proxy, caCert string) actool.CoreTool {
	return webfetch.New(webfetch.Config{Proxy: proxy, CACert: caCert})
}
