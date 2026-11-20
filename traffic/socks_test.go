package traffic

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/proxy"
)

// socksFixture is a SOCKS5 gate in front of one TCP target on 127.0.0.1. Task 7 may reach the
// names in allowed; hits counts the connections that arrived at the target.
type socksFixture struct {
	tr     *Traffic
	socks  string // the gate's address
	target string // the target's address (127.0.0.1:port)
	hits   atomic.Int32
	user   string
	secret string
}

func newSOCKSFixture(t *testing.T, allowed ...string) *socksFixture {
	t.Helper()
	f := &socksFixture{}
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { target.Close() })
	f.target = target.Addr().String()
	go func() {
		for {
			c, err := target.Accept()
			if err != nil {
				return
			}
			f.hits.Add(1)
			go func() { defer c.Close(); io.Copy(c, c) }() // echo
		}
	}()

	tr, err := Open(t.TempDir(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tr.Close() })
	tr.SetConnectGate(func(taskID int64, host string) error {
		for _, a := range allowed {
			if taskID == 7 && host == a {
				return nil
			}
		}
		return errors.New("outside the allow rules")
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go tr.ServeSOCKS(ln)
	f.tr, f.socks = tr, ln.Addr().String()
	u, _ := url.Parse(tr.TaskProxyAddr(7))
	f.user = u.User.Username()
	f.secret, _ = u.User.Password()
	return f
}

// echo connects to addr through the gate with the given credential (nil: none) and reports
// whether a byte made the round trip to the target.
func (f *socksFixture) echo(t *testing.T, auth *proxy.Auth, addr string) bool {
	t.Helper()
	d, err := proxy.SOCKS5("tcp", f.socks, auth, &net.Dialer{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	c, err := d.Dial("tcp", addr)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("x")); err != nil {
		return false
	}
	_, err = io.ReadFull(c, make([]byte, 1))
	return err == nil
}

// RFC 0004, test 6: the SOCKS5 gate connects a task to what its allow rules allow, and to
// nothing else. Without a valid task credential it connects to nothing.
func TestSOCKSConnectsOnlyWhatTheTaskGateAllows(t *testing.T) {
	f := newSOCKSFixture(t, "127.0.0.1")
	_, port, _ := net.SplitHostPort(f.target)
	good := &proxy.Auth{User: f.user, Password: f.secret}
	for _, c := range []struct {
		name    string
		auth    *proxy.Auth
		addr    string
		reaches bool
	}{
		{"allowed address", good, f.target, true},
		{"name outside the gate (same target)", good, "localhost:" + port, false},
		{"no credential", nil, f.target, false},
		{"wrong secret", &proxy.Auth{User: f.user, Password: f.secret + "0"}, f.target, false},
		{"another task's name with this task's secret", &proxy.Auth{User: "task-8", Password: f.secret}, f.target, false},
		{"not a task name", &proxy.Auth{User: "7", Password: f.secret}, f.target, false},
	} {
		before := f.hits.Load()
		if got := f.echo(t, c.auth, c.addr); got != c.reaches {
			t.Errorf("%s: connected = %v, want %v", c.name, got, c.reaches)
		}
		if reached := f.hits.Load() > before; reached != c.reaches {
			t.Errorf("%s: target reached = %v, want %v", c.name, reached, c.reaches)
		}
	}
}

// Tor hidden services stay refused for everyone, whatever the task's rules say.
func TestSOCKSRefusesOnion(t *testing.T) {
	const onion = "exampleexampleexampleexampleexampleexampleexampleexample.onion"
	f := newSOCKSFixture(t, onion)
	if f.echo(t, &proxy.Auth{User: f.user, Password: f.secret}, onion+":80") {
		t.Error("connected to a .onion name")
	}
	// Refused as a hidden service, before anything tries to resolve the name.
	if _, err := f.tr.socksTarget(7, onion); err == nil || !strings.Contains(err.Error(), "Tor") {
		t.Errorf("reason = %v, want the .onion refusal", err)
	}
}

// Only CONNECT is served. BIND and UDP ASSOCIATE would open ways that nothing judges.
func TestSOCKSServesOnlyConnect(t *testing.T) {
	f := newSOCKSFixture(t, "127.0.0.1")
	_, port, _ := net.SplitHostPort(f.target)
	p, _ := strconv.Atoi(port)
	for _, cmd := range []byte{2, 3} { // BIND, UDP ASSOCIATE
		c, err := net.Dial("tcp", f.socks)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		msg := []byte{5, 1, 2, 1, byte(len(f.user))}
		msg = append(append(msg, f.user...), byte(len(f.secret)))
		msg = append(append(msg, f.secret...), 5, cmd, 0, 1, 127, 0, 0, 1, byte(p>>8), byte(p))
		c.Write(msg)
		reply := make([]byte, 2+2+2) // method choice, auth result, start of the request's reply
		if _, err := io.ReadFull(c, reply); err != nil {
			t.Fatalf("command %d: %v", cmd, err)
		}
		if reply[3] != 0 || reply[5] != socksBadCommand {
			t.Errorf("command %d: auth result %d, reply code %d; want 0 and %d", cmd, reply[3], reply[5], socksBadCommand)
		}
		c.Close()
	}
	if f.hits.Load() != 0 {
		t.Error("the target was reached by a command other than CONNECT")
	}
}

// With a runner, the gate's own side of the network is not a target: an allow rule (or a name
// that resolves there) must not turn the gate into a way to the server's loopback services or
// back into the runner's network.
func TestSOCKSRefusesTheServersOwnAddressesWithARunner(t *testing.T) {
	f := newSOCKSFixture(t, "127.0.0.1", "localhost")
	_, sandbox, _ := net.ParseCIDR("172.31.255.0/24")
	f.tr.SetSandboxNet(sandbox)
	_, port, _ := net.SplitHostPort(f.target)
	good := &proxy.Auth{User: f.user, Password: f.secret}
	for _, addr := range []string{f.target, "localhost:" + port} {
		if f.echo(t, good, addr) {
			t.Errorf("connected to %s (the server itself) although the task's rules allow the name", addr)
		}
	}
	if f.hits.Load() != 0 {
		t.Error("the target on the server's loopback was reached")
	}
}

// The gate dials targets itself. While a global egress proxy is set it would go around that
// proxy, so it connects to nothing.
func TestSOCKSRefusesWhileAnEgressProxyIsSet(t *testing.T) {
	f := newSOCKSFixture(t, "127.0.0.1")
	if err := f.tr.SetUpstreamProxy("http://127.0.0.1:1"); err != nil {
		t.Fatal(err)
	}
	if f.echo(t, &proxy.Auth{User: f.user, Password: f.secret}, f.target) {
		t.Error("connected directly although an egress proxy is set")
	}
}

// The image offers the gate to commands as "proxychains": a wrapper that takes the task's
// credential from HTTP_PROXY. This runs the real proxychains4, where it is installed (CI).
func TestProxychainsWrapperUsesTheTasksCredential(t *testing.T) {
	if _, err := os.Stat("/usr/bin/proxychains4"); err != nil {
		t.Skip("proxychains4 is not installed here")
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "through the gate") }))
	defer web.Close()
	// run fetches the page through f's gate, with httpProxy as the command's HTTP_PROXY.
	run := func(f *socksFixture, httpProxy string) (string, error) {
		_, socksPort, _ := net.SplitHostPort(f.socks)
		// --noproxy: curl must connect by itself, so that proxychains carries the connection.
		cmd := exec.Command("sh", "../scripts/proxychains-task.sh", "curl", "--silent", "--max-time", "10", "--noproxy", "*", web.URL)
		cmd.Env = append(os.Environ(), "ARTEX_SOCKS_PORT="+socksPort, "HTTP_PROXY="+httpProxy)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	allowing := newSOCKSFixture(t, "127.0.0.1")
	if out, err := run(allowing, allowing.tr.TaskProxyAddr(7)); err != nil || !strings.Contains(out, "through the gate") {
		t.Errorf("allowed target: %q, %v", out, err)
	}
	refusing := newSOCKSFixture(t) // the same target, and a task whose rules allow nothing
	if out, err := run(refusing, refusing.tr.TaskProxyAddr(7)); err == nil {
		t.Errorf("target outside the gate: the command succeeded: %q", out)
	}
	if out, err := run(allowing, "http://127.0.0.1:8788"); err == nil || strings.Contains(out, "through the gate") {
		t.Errorf("no task credential: %q, %v; want a refusal", out, err)
	}
}
