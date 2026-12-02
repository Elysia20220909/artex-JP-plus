package agent

import (
	actool "github.com/Autumn-27/norma/tool"
)

// webFetchTool は、エージェントに渡す WebFetch を作る。proxy は記録プロキシのアドレス
// （タスクの認証情報を含む）で、空なら直接つなぐ。
func webFetchTool(proxy, caCert string) actool.CoreTool {
	return actool.NewWebFetch(actool.WebFetchConfig{Proxy: proxy, CACert: caCert})
}
