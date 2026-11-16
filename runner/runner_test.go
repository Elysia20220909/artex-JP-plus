//go:build linux

package runner

import (
	"bytes"
	"encoding/gob"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

// startRunner serves the runner on a loopback port for one test and returns its address.
func startRunner(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go Serve(ln)
	return ln.Addr().String()
}

// run relays one command with the given input and returns what came back.
func run(t *testing.T, addr, dir string, env []string, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	go func() { w.WriteString(stdin); w.Close() }()
	var out, errOut bytes.Buffer
	code = relay(addr, args, dir, env, r, &out, &errOut)
	return out.String(), errOut.String(), code
}

// The command's input, both outputs, exit code and working directory cross the relay intact.
func TestRelayCarriesStdioExitCodeAndDir(t *testing.T) {
	addr := startRunner(t)
	dir := t.TempDir()
	stdout, stderr, code := run(t, addr, dir, nil, "from stdin\n", "bash", "-c", "cat; pwd; echo to-stderr >&2; exit 7")
	if want := "from stdin\n" + dir + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "to-stderr\n" {
		t.Errorf("stderr = %q", stderr)
	}
	if code != 7 {
		t.Errorf("exit code = %d, want 7", code)
	}
}

// The server's environment stays behind. Only the recording proxy, the CA and a custom tool's
// parameters reach the command; an operator's own proxy (with its password) does not.
func TestRelayDoesNotSendServerEnvironment(t *testing.T) {
	addr := startRunner(t)
	env := []string{
		"ARTEX_PG_DSN=postgres://artex:hunter2@postgres/artex",
		"OPENAI_API_KEY=sk-secret",
		"SOME_UNRELATED=value",
		"HTTPS_PROXY=http://corp:pw@proxy.example.test:3128",
		"HTTP_PROXY=http://task-7:abc@127.0.0.1:8788",
		"SSL_CERT_FILE=/app/data/runner-ca/ca-cert.pem",
		"TOOL_TARGET=example.test",
	}
	stdout, _, code := run(t, addr, t.TempDir(), env, "", "bash", "-c", "env")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	for _, secret := range []string{"hunter2", "sk-secret", "SOME_UNRELATED", "proxy.example.test"} {
		if strings.Contains(stdout, secret) {
			t.Errorf("the command's environment contains %q", secret)
		}
	}
	for _, want := range []string{"HTTP_PROXY=http://task-7:abc@127.0.0.1:8788", "SSL_CERT_FILE=/app/data/runner-ca/ca-cert.pem", "TOOL_TARGET=example.test"} {
		if !strings.Contains(stdout, want+"\n") {
			t.Errorf("the command's environment lacks %q", want)
		}
	}
}

// When the server side goes away (the framework killed the relay on a timeout or an abort), the
// runner stops the command and what it started.
func TestRunnerKillsCommandWhenConnectionDrops(t *testing.T) {
	conn, err := net.Dial("tcp", startRunner(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := gob.NewEncoder(conn).Encode(msg{Kind: kStart, Args: []string{"bash", "-c", "sleep 60 & echo $!; wait"}, Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	var m msg
	if err := gob.NewDecoder(conn).Decode(&m); err != nil || m.Kind != kStdout {
		t.Fatalf("first frame = %+v, %v; want the child's pid on stdout", m, err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(string(m.Data)))
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	// The background sleep is not bash itself: it dies only if the whole group is killed.
	for i := 0; syscall.Kill(child, 0) == nil; i++ {
		if i > 100 {
			syscall.Kill(child, syscall.SIGKILL)
			t.Fatal("the command's child is still running 2s after the connection dropped")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// With no runner to reach, the command fails and runs nowhere — not next to the server either.
func TestRelayFailsWithoutRunner(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := ln.Addr().String()
	ln.Close()
	for name, addr := range map[string]string{"runner not configured": "", "runner unreachable": closed} {
		dir := t.TempDir()
		_, stderr, code := run(t, addr, dir, nil, "", "bash", "-c", "touch ran")
		if code == 0 {
			t.Errorf("%s: exit code 0, want a failure", name)
		}
		if stderr == "" {
			t.Errorf("%s: no reason on stderr", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil {
			t.Errorf("%s: the command ran locally", name)
		}
	}
}

// An interactive shell gets a terminal in the runner, with the size of the one the relay has.
func TestRelayGivesInteractiveCommandsATerminal(t *testing.T) {
	addr := startRunner(t)
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	defer master.Close()
	defer slave.Close()
	if err := pty.Setsize(master, &pty.Winsize{Rows: 31, Cols: 97}); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		done <- relay(addr, []string{"bash", "-c", "test -t 0 && stty size"}, t.TempDir(), nil, slave, slave, slave)
	}()
	var got []byte
	buf := make([]byte, 256)
	master.SetReadDeadline(time.Now().Add(10 * time.Second))
	for !bytes.Contains(got, []byte("31 97")) {
		n, err := master.Read(buf)
		if err != nil {
			t.Fatalf("terminal output = %q, want the size 31 97 (%v)", got, err)
		}
		got = append(got, buf[:n]...)
	}
	if code := <-done; code != 0 {
		t.Errorf("exit code = %d", code)
	}
}

// What the server starts itself (a stdio MCP server, a script tool) goes through the same relay.
func TestWrap(t *testing.T) {
	name, args := Wrap("npx", []string{"-y", "pkg"}, map[string]string{"K": "v w"})
	if name != "npx" || len(args) != 2 {
		t.Errorf("without the relay installed: %q %q, want the command unchanged", name, args)
	}
	Installed = true
	defer func() { Installed = false }()
	addr := startRunner(t)
	name, args = Wrap("sh", []string{"-c", `echo "$K|$1"`, "sh", "an arg"}, map[string]string{"K": "v w"})
	if name != "bash" {
		t.Fatalf("with the relay installed the command is %q, want bash (the relay)", name)
	}
	stdout, stderr, code := run(t, addr, t.TempDir(), nil, "", append([]string{name}, args...)...)
	if stdout != "v w|an arg\n" || code != 0 {
		t.Errorf("stdout = %q, stderr = %q, exit code = %d", stdout, stderr, code)
	}
}
