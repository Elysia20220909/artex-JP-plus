package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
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

// refusingProxy は、CONNECT を 403 で断るプロキシ。記録プロキシが、許可の外の対象を断るときと同じ。
func refusingProxy(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "refused", http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// 断られた HTTPS の対象にも、つなぎ直さない。norma は、エラーの文字列に "eof" などを含むと
// 取り直す。エラーは URL を含むので、URL に "eof" を入れるだけで条件を満たしていた（#177）。
func TestWebFetchDoesNotBypassTheProxyWhenTheURLLooksLikeAProxyError(t *testing.T) {
	proxy := refusingProxy(t)
	var conns atomic.Int32
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	target.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	target.StartTLS()
	t.Cleanup(target.Close)

	out := fetch(t, proxy.URL, target.URL+"/eof")

	if n := conns.Load(); n != 0 {
		t.Fatalf("the refused target got %d connection(s) without the proxy; output: %s", n, out)
	}
}

// プロキシが働いているときは、これまでどおりプロキシを通して届く（見張りが、通す側を止めない）。
func TestWebFetchStillWorksThroughAWorkingProxy(t *testing.T) {
	target, hits := countingTarget(t)
	var viaProxy atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		viaProxy.Add(1)
		out, err := http.NewRequest(r.Method, r.URL.String(), nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		resp, err := http.DefaultTransport.RoundTrip(out)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}))
	t.Cleanup(proxy.Close)

	// 127.0.0.1 あての要求は、Go がプロキシを使わない。名前で呼んで、プロキシを通す。
	out := fetch(t, proxy.URL, strings.Replace(target.URL, "127.0.0.1", "localhost.", 1)+"/page")

	if viaProxy.Load() != 1 || hits.Load() != 1 || !strings.Contains(out, "reached the target directly") {
		t.Fatalf("viaProxy=%d hits=%d, output: %s", viaProxy.Load(), hits.Load(), out)
	}
}

// サーバーが、対象への接続をすでに持っていても、プロキシを通さない取り直しには使わせない。
// HTTP/2 の接続が残っていると、Go は Transport.Proxy を呼ばずにその接続を使う。印の見張りは
// Proxy にあるので、既定の Transport では HTTP/2 を使わないようにしている（webfetch.go）。
func TestWebFetchDoesNotBypassTheProxyOverAPooledConnection(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Write([]byte("reached the target directly"))
	}))
	target.EnableHTTP2 = true
	target.StartTLS()
	t.Cleanup(target.Close)

	// 既定の Transport が、対象の証明書を信頼するようにする（接続を残すため）。HTTP/2 を使う設定
	// （NextProtos）が入っていれば、それは残す。
	tr := http.DefaultTransport.(*http.Transport)
	tr.CloseIdleConnections()
	if _, err := http.Get("http://127.0.0.1:1/"); err == nil { // Transport の初期化を済ませる
		t.Fatal("port 1 answered")
	}
	old := tr.TLSClientConfig
	cfg := old.Clone()
	if cfg == nil {
		cfg = &tls.Config{}
	}
	pool := x509.NewCertPool()
	pool.AddCert(target.Certificate())
	cfg.RootCAs = pool
	tr.TLSClientConfig = cfg
	t.Cleanup(func() { tr.TLSClientConfig = old; tr.CloseIdleConnections() })

	// 印のない要求（プロキシのない WebSearch、HTTP の MCP など）が、接続を残す。
	resp, err := http.Get(target.URL + "/prime")
	if err != nil {
		t.Fatalf("prime: %v", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if hits.Load() != 1 {
		t.Fatalf("prime did not reach the target: hits=%d", hits.Load())
	}

	out := fetch(t, refusingProxy(t).URL, target.URL+"/eof")

	if n := hits.Load() - 1; n != 0 {
		t.Fatalf("the refused target was reached %d more time(s) over the pooled %s connection; output: %s", n, resp.Proto, out)
	}
}
