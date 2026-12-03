package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/Autumn-27/artex/traffic"
)

// RFC 0004 の決定事項 2 を、サーバーのプロセスの中で動く道具にも当てはめる（#175 の案 G）。
// ランナーを使う構成では、タスクに属さないチャットのエージェントに、チャットだと分かる
// プロキシのアドレスを渡し、記録プロキシがそれを断る。

// chatProxyManager は、記録プロキシだけを持つ Manager。withRunner のときは、ランナーを使う構成。
// start のときは、記録プロキシを実際に動かす。
func chatProxyManager(t *testing.T, withRunner, start bool) *Manager {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	tr, err := traffic.Open(t.TempDir(), addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tr.Close() })
	tr.SetConnectGate(func(int64, string) error { return nil }) // 許可ルールは、何でも許す
	if withRunner {
		SandboxNet = testSandbox(t)
		t.Cleanup(func() { SandboxNet = nil })
		tr.SetSandboxNet(SandboxNet)
	}
	if start {
		go tr.Start()
		for i := 0; ; i++ {
			c, err := net.Dial("tcp", addr)
			if err == nil {
				c.Close()
				break
			}
			if i > 100 {
				t.Fatal("proxy did not start")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	return &Manager{traffic: tr, trafficOn: true}
}

// ランナーを使う構成では、チャットのアドレスは、認証情報のないアドレスでも、タスクの
// アドレスでもない。ランナーを使わない構成では、これまでどおり認証情報のないアドレス。
func TestChatProxyAddrNamesTheChatOnlyWithARunner(t *testing.T) {
	m := chatProxyManager(t, false, false)
	if got := m.ChatProxyAddr(); got != m.ProxyAddr() {
		t.Errorf("without a runner: chat proxy %q, want the plain address %q (unchanged)", got, m.ProxyAddr())
	}

	m = chatProxyManager(t, true, false)
	chat, err := url.Parse(m.ChatProxyAddr())
	if err != nil || chat.User == nil {
		t.Fatalf("with a runner: the chat's proxy address must carry a credential that names a chat: %q", m.ChatProxyAddr())
	}
	plain, _ := url.Parse(m.ProxyAddr())
	if chat.Host != plain.Host {
		t.Errorf("with a runner: the chat's proxy %q must still be the recording proxy %q", chat.Host, plain.Host)
	}
	task, _ := url.Parse(m.TaskProxyAddr("7"))
	if chat.User.Username() == task.User.Username() || strings.HasPrefix(chat.User.Username(), "task-") {
		t.Errorf("with a runner: the chat's credential %q must not read as a task's", chat.User.Username())
	}
}

// ランナーを使う構成なのに記録プロキシがない（起動時に断るので、ふつうは起きない）ときも、
// チャットに「直接つなぐ」アドレス（空）や、全体の出口プロキシを渡さない。
func TestChatProxyAddrFailsClosedWithoutARecordingProxy(t *testing.T) {
	SandboxNet = testSandbox(t)
	t.Cleanup(func() { SandboxNet = nil })
	for _, m := range []*Manager{{}, {globalProxy: "http://127.0.0.1:9"}} {
		got := m.ChatProxyAddr()
		u, err := url.Parse(got)
		if got == "" || got == m.globalProxy || (err == nil && u.Host != "") {
			t.Errorf("with a runner and no recording proxy, the chat got a usable way out: %q", got)
		}
	}
}

// チャットの HTTP のカスタムツールも、サーバーのプロセスから、セッションのプロキシを通る
// （sessionRecordingProxy）。チャットのアドレスを使うので、WebFetch と同じく断られ、対象には
// つながない。ランナーを使わない構成では、これまでどおり届く。
func TestChatHTTPToolIsRefusedOnlyWithARunner(t *testing.T) {
	t.Setenv(httpToolAllowLocalEnv, "1") // 対象の代わりがループバックにあるため
	for _, withRunner := range []bool{true, false} {
		var hits atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.Write([]byte("reached the target"))
		}))
		t.Cleanup(target.Close)
		m := chatProxyManager(t, withRunner, true)
		// チャットの Bash と道具が受け取る環境（agent の shellEnv と同じ変数）。
		session := &actool.ToolContext{Env: proxyEnvForTest(m.ChatProxyAddr(), m.ProxyCACert())}
		execRaw, _ := json.Marshal(map[string]any{"url": target.URL + "/x"})

		res, err := (&Server{}).runHTTPTool(context.Background(), execRaw, map[string]any{}, session)
		if err != nil {
			t.Fatalf("runner=%v: runHTTPTool: %v", withRunner, err)
		}
		out, _ := json.Marshal(res)

		if withRunner {
			if hits.Load() != 0 || strings.Contains(string(out), "reached the target") {
				t.Errorf("with a runner: a chat's HTTP tool reached the target (hits=%d): %s", hits.Load(), out)
			}
			if !strings.Contains(string(out), "403") || !strings.Contains(string(out), "不属于任务的会话") {
				t.Errorf("with a runner: the agent must read why it was refused: %s", out)
			}
		} else if hits.Load() != 1 || !strings.Contains(string(out), "reached the target") {
			t.Errorf("without a runner (unchanged): hits=%d, output: %s", hits.Load(), out)
		}
	}
}

// チャットのエージェントには、ChatProxyAddr を渡す。認証情報のない ProxyAddr を SetProxy に
// 渡すと、ランナーを使う構成で、判定を受けないエージェントができる。タスクのエージェントは
// TaskProxyAddr を使う。
func TestNoAgentGetsThePlainProxyAddr(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "SetProxy(s.m.ProxyAddr()") {
			t.Errorf("%s hands an agent the plain proxy address; use ChatProxyAddr (chat) or TaskProxyAddr (task)", f)
		}
	}
}
