package webfetch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/Autumn-27/artex/egresstest"
)

func TestMain(m *testing.M) { os.Exit(egresstest.Run(m)) }

const page = `<!doctype html><html><head><title>Shop</title><meta name="generator" content="Acme 1.2">
<script src="/static/app.js"></script><script>fetch("/api/v1/orders?id=1")</script></head>
<body><!-- TODO: remove /debug before launch --><h1>Orders</h1><p>Hello <b>world</b> &amp; <a href="/next">next</a>.</p>
<ul><li>one</li><li>two</li></ul><pre><code>x = 1</code></pre>
<form action="/login" method="post"><input type="hidden" name="csrf" value="t0k"><input name="user"><input type="password" name="pw"></form>
<table><tr><th>a</th><th>b</th></tr><tr><td>1</td><td>2</td></tr></table></body></html>`

func fixture(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "acme-httpd")
		w.Header().Set("X-Powered-By", "Acme/1.2")
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(page))
		case "/api":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"ok":true,"items":[1,2,3]}`))
		case "/long":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte(strings.Repeat("日本語のテキスト。", 9000)))
		case "/missing":
			http.Error(w, "nope", http.StatusNotFound)
		case "/moved":
			http.Redirect(w, r, "/api", http.StatusFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, tool actool.CoreTool, input string) string {
	t.Helper()
	res, err := tool.Call(context.Background(), json.RawMessage(input), nil)
	out, _ := json.Marshal(res)
	if err != nil {
		return "error: " + err.Error()
	}
	return string(out)
}

// エージェントが読むもの（道具の名前、説明、引数）は、norma の WebFetch と同じ。
func TestToolLooksTheSameAsNormas(t *testing.T) {
	ours, theirs := New(Config{}), actool.NewWebFetch(actool.WebFetchConfig{})
	if ours.Name() != theirs.Name() {
		t.Errorf("name: %q, norma has %q", ours.Name(), theirs.Name())
	}
	if ours.Description() != theirs.Description() {
		t.Errorf("description differs from norma's:\n%s\n---\n%s", ours.Description(), theirs.Description())
	}
	if ours.Prompt() != theirs.Prompt() {
		t.Errorf("prompt differs from norma's")
	}
	if !reflect.DeepEqual(ours.InputSchema(), theirs.InputSchema()) {
		t.Errorf("input schema differs from norma's")
	}
}

// 道具の結果も、norma の WebFetch と 1 バイトも変わらない。プロキシのない構成で突き合わせる
// （norma の取り直しは、プロキシがあるときだけ働く）。
func TestOutputIsByteIdenticalToNormas(t *testing.T) {
	srv := fixture(t)
	ours, theirs := New(Config{}), actool.NewWebFetch(actool.WebFetchConfig{})
	for name, input := range map[string]string{
		"html":           `{"url":"` + srv.URL + `/page"}`,
		"html extract":   `{"url":"` + srv.URL + `/page","extract":true}`,
		"json":           `{"url":"` + srv.URL + `/api"}`,
		"long, cut":      `{"url":"` + srv.URL + `/long"}`,
		"404":            `{"url":"` + srv.URL + `/missing"}`,
		"redirect":       `{"url":"` + srv.URL + `/moved"}`,
		"static asset":   `{"url":"` + srv.URL + `/static/app.js"}`,
		"not http":       `{"url":"ftp://127.0.0.1/x"}`,
		"refused port":   `{"url":"http://127.0.0.1:1/"}`,
		"malformed JSON": `{"url":`,
	} {
		if got, want := call(t, ours, input), call(t, theirs, input); got != want {
			t.Errorf("%s: output differs from norma's\n ours: %.300s\nnorma: %.300s", name, got, want)
		}
	}
}
