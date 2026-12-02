package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	actool "github.com/Autumn-27/norma/tool"
)

// webFetchTool は、エージェントに渡す WebFetch を作る。proxy は記録プロキシのアドレス
// （タスクの認証情報を含む）で、空なら直接つなぐ。
//
// norma の WebFetch は、プロキシを通した取得が特定のエラーで失敗すると、プロキシを通さずに
// 取り直す。判定はエラーの文字列で、URL に "eof" などを含むだけでも条件を満たす。取り直しは
// 記録プロキシの判定（許可ルール、所有の確認、サーバー自身の側のアドレス）を通らず、記録にも
// 残らない（#177）。norma は書き換えないので、プロキシを使う WebFetch から出る、プロキシを
// 通さない要求を、ここで断る。
func webFetchTool(proxy, caCert string) actool.CoreTool {
	t := actool.NewWebFetch(actool.WebFetchConfig{Proxy: proxy, CACert: caCert})
	if proxy == "" {
		return t
	}
	return proxiedOnly{t}
}

// proxiedOnly は、WebFetch の呼び出しに「プロキシを通さない要求は断る」という印を付ける。
type proxiedOnly struct{ actool.CoreTool }

type proxiedOnlyKey struct{}

func (p proxiedOnly) Call(ctx context.Context, input json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	return p.CoreTool.Call(context.WithValue(ctx, proxiedOnlyKey{}, true), input, tc)
}

// errDirectFetch は、エージェントが読む道具の結果に出る。norma のほかのエラーと同じく英語にする。
var errDirectFetch = errors.New("the recording proxy refused or dropped this request, and WebFetch does not retry without the proxy")

// norma の取り直しは、既定のクライアント（http.DefaultTransport）を使う。プロキシを通す側は
// 自前の Transport を使うので、印の付いた要求が http.DefaultTransport に来たら、それは
// プロキシを通さない取り直しである。印のない要求（LLM の呼び出し、通知など）は、これまでどおり通す。
//
// 型は *http.Transport のままにする（複製して使うコードがあるため）。init で 1 度だけ入れるのは、
// 動いている途中でフィールドを書き換えないため。norma が取り直しに別の Transport を使うように
// なったら、この見張りは効かなくなる。webfetch_test.go のテストが、そのときに落ちる。
func init() {
	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		http.DefaultTransport = refusingDirect{http.DefaultTransport}
		return
	}
	next := tr.Proxy
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		if req.Context().Value(proxiedOnlyKey{}) != nil {
			return nil, errDirectFetch
		}
		if next == nil {
			return nil, nil
		}
		return next(req)
	}
}

// refusingDirect は、http.DefaultTransport が *http.Transport でない場合の同じ見張り。
type refusingDirect struct{ next http.RoundTripper }

func (r refusingDirect) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Context().Value(proxiedOnlyKey{}) != nil {
		return nil, errDirectFetch
	}
	return r.next.RoundTrip(req)
}
