package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// 出口プロキシに Tor は設定できない。拒否は何も保存する前に返るので、DB 無しの
// Manager で確かめられる（保存に進んでいれば nil の pg で落ちる）。
func TestSetGlobalProxyRejectsTor(t *testing.T) {
	m := &Manager{}
	for _, raw := range []string{
		"socks5://127.0.0.1:9050",
		"socks5://user:pw@10.0.0.5:9150",
		"http://proxy.abcdefghijklmnop.onion:3128",
	} {
		if err := m.SetGlobalProxy(raw); !errors.Is(err, ErrTorProxy) {
			t.Errorf("SetGlobalProxy(%q) err = %v, want ErrTorProxy", raw, err)
		}
		if got := m.GlobalProxy(); got != "" {
			t.Errorf("refused proxy must not be applied, GlobalProxy() = %q", got)
		}
	}
}

func TestSetWebSearchRejectsTorProxyBeforeSaving(t *testing.T) {
	m := &Manager{}
	tor := "socks5://127.0.0.1:9050"
	if err := m.SetWebSearch(true, "ddgs", nil, nil, &tor); !errors.Is(err, ErrTorProxy) {
		t.Fatalf("SetWebSearch with a Tor proxy err = %v, want ErrTorProxy", err)
	}
	if m.webSearchOn || m.webSearchProxy != "" {
		t.Errorf("a refused request must change nothing: on=%v proxy=%q", m.webSearchOn, m.webSearchProxy)
	}
}

// 利用者定義の HTTP ツールは guard のフックでは捕まえられないので、送信の直前で断る。
// 断れば通信は起きない（Tor プロキシも .onion も、このテスト環境には存在しない）。
func TestRunHTTPToolRejectsTor(t *testing.T) {
	s := &Server{m: &Manager{}}
	for name, exec := range map[string]string{
		"onion destination": `{"method":"GET","url":"http://{host}/"}`,
		"tor proxy":         `{"method":"GET","url":"https://acme.com/","proxy":"socks5://127.0.0.1:9050"}`,
	} {
		res, err := s.runHTTPTool(context.Background(), json.RawMessage(exec), map[string]any{"host": "abcdefghijklmnop.onion"}, nil)
		if err != nil {
			t.Fatalf("%s: unexpected error %v", name, err)
		}
		b, _ := json.Marshal(res)
		if !strings.Contains(string(b), "Tor") {
			t.Errorf("%s: want the Tor refusal, got %s", name, b)
		}
	}
}
