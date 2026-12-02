package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// droppingProxy は、来た接続を応答せずに切るプロキシ。記録プロキシの側で通信が切れたときと
// 同じく、クライアントには EOF が返る。
func droppingProxy(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		conn.Close()
	}))
	t.Cleanup(srv.Close)
	return srv
}

// countingTarget は、届いた要求の数を数える対象。
func countingTarget(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Write([]byte("reached the target directly"))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func fetch(t *testing.T, proxy, url string) string {
	t.Helper()
	in, _ := json.Marshal(map[string]string{"url": url})
	res, err := webFetchTool(proxy, "").Call(context.Background(), in, nil)
	if err != nil {
		t.Fatalf("WebFetch: %v", err)
	}
	out, _ := json.Marshal(res)
	return string(out)
}

// 記録プロキシを通した取得が失敗しても、プロキシを通さずに対象へつなぎ直さない（#177）。
// つなぎ直すと、許可ルールと所有の確認を通らず、記録にも残らない。
func TestWebFetchDoesNotBypassTheProxyWhenItFails(t *testing.T) {
	proxy := droppingProxy(t)
	target, hits := countingTarget(t)

	out := fetch(t, proxy.URL, target.URL+"/page")

	if n := hits.Load(); n != 0 {
		t.Fatalf("the target was reached %d time(s) without the proxy; output: %s", n, out)
	}
	if strings.Contains(out, "reached the target directly") {
		t.Fatalf("the output carries the target's body: %s", out)
	}
}

// プロキシを設定していないとき（記録を切った構成など）は、これまでどおり直接つながる。
func TestWebFetchWithoutAProxyStillReachesTheTarget(t *testing.T) {
	target, hits := countingTarget(t)

	out := fetch(t, "", target.URL+"/page")

	if hits.Load() != 1 || !strings.Contains(out, "reached the target directly") {
		t.Fatalf("hits=%d, output: %s", hits.Load(), out)
	}
}
