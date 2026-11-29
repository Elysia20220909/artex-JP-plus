package traffic

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/runner"
	"github.com/Autumn-27/artex/torpolicy"
)

// The connect gate (RFC 0002, stage 2). A task's agent gets a proxy URL that names its task
// (TaskProxyAddr); the proxy asks the gate about every host such a request wants to reach and
// refuses before any connection is made. Requests without a credential — the chat agent, the
// browser MCP server, a person using the proxy by hand — are not judged by the task gate.
// From the command runner's network (RFC 0004) a request without a credential is refused: there,
// everything must be judged.
// Tor hidden services (.onion) are refused for every request, with or without a credential.
//
// This stops tools that follow the proxy environment. A tool that ignores it, or raw sockets,
// is not stopped here; the runner's network, which has no other way out, stops those.

const taskProxyUserPrefix = "task-"

// SetConnectGate installs the judge for task traffic. Call it before Start. gate returns nil to
// allow the host, or the reason to refuse it.
func (t *Traffic) SetConnectGate(gate func(taskID int64, host string) error) { t.connectGate = gate }

// taskProxySecret is what proves a request speaks for taskID: only this process can compute it,
// so an agent cannot claim another task's allow rules.
func (t *Traffic) taskProxySecret(taskID int64) string {
	mac := hmac.New(sha256.New, t.proxyKey)
	fmt.Fprintf(mac, "artex-proxy-task-v1\x00%d", taskID)
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// TaskProxyAddr is ProxyAddr carrying the task's credential, for the agents of that task.
func (t *Traffic) TaskProxyAddr(taskID int64) string {
	u, err := url.Parse(t.ProxyAddr())
	if err != nil {
		return t.ProxyAddr()
	}
	u.User = url.UserPassword(taskProxyUserPrefix+strconv.FormatInt(taskID, 10), t.taskProxySecret(taskID))
	return u.String()
}

// taskOf returns the task a proxy credential speaks for. ok is false for a credential this
// process did not issue.
func (t *Traffic) taskOf(user, secret string) (taskID int64, ok bool) {
	taskID, err := strconv.ParseInt(strings.TrimPrefix(user, taskProxyUserPrefix), 10, 64)
	return taskID, err == nil && taskID > 0 && strings.HasPrefix(user, taskProxyUserPrefix) &&
		hmac.Equal([]byte(secret), []byte(t.taskProxySecret(taskID)))
}

// authorize is the proxy's entry check (go-mitmproxy calls it for every request, CONNECT
// included, before it dials or tunnels). It refuses with 403 (407 when the runner sent no credential) and
// returns false.
func (t *Traffic) authorize(res http.ResponseWriter, req *http.Request) (bool, error) {
	// BasicAuth only reads Authorization, so hand it the proxy header's value.
	user, secret, tagged := (&http.Request{Header: http.Header{"Authorization": {req.Header.Get("Proxy-Authorization")}}}).BasicAuth()
	req.Header.Del("Proxy-Authorization") // the credential is for this proxy only: never forward or record it
	refuseWith := func(status int, reason string) (bool, error) {
		log.Printf("[traffic] 平台管控：拒绝 %q 经代理访问 %s：%s", user, req.Host, reason)
		// Written first so the agent reads a platform refusal, not the library's bare 407.
		http.Error(res, "【ARTEX 平台管控·非目标防御】此连接被平台拦截。原因："+reason+"。此操作被禁止。", status)
		return false, errors.New(reason)
	}
	refuse := func(reason string) (bool, error) { return refuseWith(http.StatusForbidden, reason) }
	host := req.URL.Hostname() // plain HTTP carries an absolute URL; CONNECT carries host:port
	if host == "" {
		host = hostOnly(req.Host)
	}
	// Tor hidden services are refused for everyone, task or not (package torpolicy's fixed floor).
	if torpolicy.HostIsOnion(host) {
		return refuse("Tor 隐藏服务(.onion)不允许访问")
	}
	if !tagged {
		if t.sandbox != nil && runner.InSandbox(req.RemoteAddr, t.sandbox) {
			// RFC 0004, 3d: ask for the credential instead of a bare refusal. Chromium (the browser
			// MCP) sends its proxy credential only when challenged. Invalid credentials and gate
			// refusals below stay 403, so a client does not retry them.
			res.Header().Set("Proxy-Authenticate", `Basic realm="artex"`)
			return refuseWith(http.StatusProxyAuthRequired, "来自命令运行器的连接必须携带任务的代理凭据（不属于任务的会话不能访问外部）")
		}
		return true, nil
	}
	taskID, ok := t.taskOf(user, secret)
	if !ok {
		return refuse("代理凭据无效")
	}
	if t.connectGate == nil && t.taskGate == nil {
		return refuse("平台未配置连接校验，无法判定")
	}
	if err := t.checkTask(taskID, host, "http"); err != nil {
		return refuse(err.Error())
	}
	if err := t.bindHTTP(taskID, req.RemoteAddr); err != nil {
		return refuse(err.Error())
	}
	return true, nil
}

// SetSandboxNet names the network the command runner is on (RFC 0004). Call it before Start.
func (t *Traffic) SetSandboxNet(n *net.IPNet) { t.sandbox = n }
