//go:build linux

package runner

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunnerICEKillTaskAndLockdown(t *testing.T) {
	dataDir := t.TempDir()
	task1 := filepath.Join(dataDir, "tasks", "1")
	task2 := filepath.Join(dataDir, "tasks", "2")
	for _, d := range []string{task1, task2, filepath.Join(dataDir, "sessions")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() { _ = Serve(ln, dataDir) }()
	addr := ln.Addr().String()

	// Start a long-running process in task1 and a separate one in task2.
	done1 := make(chan int, 1)
	done2 := make(chan int, 1)
	runSleep := func(dir string, done chan int) {
		r, w, err := os.Pipe()
		if err != nil {
			done <- -1
			return
		}
		defer r.Close()
		defer w.Close()
		var out, errBuf bytes.Buffer
		code := relay(addr, []string{"bash", "-c", "echo ready; sleep 60"}, dir, nil, r, &out, &errBuf)
		done <- code
	}

	go runSleep(task1, done1)
	go runSleep(task2, done2)

	// Wait briefly until both processes are registered in the runner.
	deadline := time.Now().Add(3 * time.Second)
	var killed int
	for time.Now().Before(deadline) {
		n, err := KillTaskProcesses(addr, task1)
		if err != nil {
			t.Fatalf("KillTaskProcesses: %v", err)
		}
		if n > 0 {
			killed = n
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if killed != 1 {
		t.Fatalf("expected 1 killed PGID in task1, got %d", killed)
	}

	// task1 must exit rapidly with SIGKILL (137), while task2 remains alive.
	select {
	case code := <-done1:
		if code != 137 {
			t.Fatalf("task1 exit code = %d, want 137 (128+SIGKILL)", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("task1 did not terminate after KillTaskProcesses")
	}
	select {
	case code := <-done2:
		t.Fatalf("unrelated task2 exited prematurely with code %d", code)
	case <-time.After(150 * time.Millisecond):
		// expected: task2 still running
	}

	// Now engage ABSOLUTE ICE LockdownAll: task2 must be killed immediately.
	n, err := LockdownAll(addr)
	if err != nil {
		t.Fatalf("LockdownAll: %v", err)
	}
	if n != 1 {
		t.Fatalf("LockdownAll killed %d, want 1", n)
	}
	select {
	case code := <-done2:
		if code != 137 {
			t.Fatalf("task2 exit code after LockdownAll = %d, want 137", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("task2 did not terminate after LockdownAll")
	}

	// New spawns must be refused while locked down.
	r, w, _ := os.Pipe()
	w.Close()
	var out, errBuf bytes.Buffer
	code := relay(addr, []string{"bash", "-c", "echo should-not-run"}, task1, nil, r, &out, &errBuf)
	r.Close()
	if code != exitNoRunner || out.Len() != 0 || !strings.Contains(errBuf.String(), "ABSOLUTE ICE") {
		t.Fatalf("expected lockdown refusal, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Unlock lifts lockdown and allows normal commands again.
	if err := Unlock(addr); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	r2, w2, _ := os.Pipe()
	w2.Close()
	out.Reset()
	errBuf.Reset()
	code = relay(addr, []string{"bash", "-c", "echo recovered-ok"}, task1, nil, r2, &out, &errBuf)
	r2.Close()
	if code != 0 || strings.TrimSpace(out.String()) != "recovered-ok" {
		t.Fatalf("post-unlock command failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}

func TestRunnerICELockdownPersistsAcrossRestart(t *testing.T) {
	dataDir := t.TempDir()
	task1 := filepath.Join(dataDir, "tasks", "1")
	for _, d := range []string{task1, filepath.Join(dataDir, "sessions")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	markerPath := filepath.Join(t.TempDir(), "runner-ice-lockdown.json")
	t.Setenv(LockdownFileVar, markerPath)

	// Instance 1: activate lockdown, verify marker is written, then shut down.
	ln1, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen 1: %v", err)
	}
	go func() { _ = Serve(ln1, dataDir) }()
	if _, err := LockdownAll(ln1.Addr().String()); err != nil {
		t.Fatalf("LockdownAll: %v", err)
	}
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("expected persistent marker at %s: %v", markerPath, err)
	}
	ln1.Close()

	// Instance 2 (simulates runner container/process restart): must start locked down immediately!
	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen 2: %v", err)
	}
	defer ln2.Close()
	go func() { _ = Serve(ln2, dataDir) }()
	addr2 := ln2.Addr().String()

	locked, err := QueryLockdown(addr2)
	if err != nil || !locked {
		t.Fatalf("restarted runner QueryLockdown = (%v, %v), want (true, nil)", locked, err)
	}
	r, w, _ := os.Pipe()
	w.Close()
	var out, errBuf bytes.Buffer
	code := relay(addr2, []string{"bash", "-c", "echo should-not-run"}, task1, nil, r, &out, &errBuf)
	r.Close()
	if code != exitNoRunner || out.Len() != 0 {
		t.Fatalf("restarted locked runner allowed command: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Unlock clears marker and restores execution.
	if err := Unlock(addr2); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("expected marker removed after Unlock, stat err=%v", err)
	}
	locked, err = QueryLockdown(addr2)
	if err != nil || locked {
		t.Fatalf("post-unlock QueryLockdown = (%v, %v), want (false, nil)", locked, err)
	}
}

func TestRunnerICELockdownReadOnlyMirrorZeroWindow(t *testing.T) {
	dataDir := t.TempDir()
	task1 := filepath.Join(dataDir, "tasks", "1")
	for _, d := range []string{task1, filepath.Join(dataDir, "sessions")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	mirrorDir := t.TempDir()
	mirrorPath := filepath.Join(mirrorDir, "ice-lockdown.json")

	// Start runner pointing at server-managed mirror path (initially unlocked).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() { _ = ServeWithLockdownFile(ln, dataDir, mirrorPath) }()
	addr := ln.Addr().String()

	// Server writes the mirror file directly (simulating shared :ro mount):
	// runner MUST refuse commands immediately with zero RPC/resync delay.
	if err := os.WriteFile(mirrorPath, []byte(`{"active":true}`), 0o600); err != nil {
		t.Fatalf("write mirror: %v", err)
	}
	locked, err := QueryLockdown(addr)
	if err != nil || !locked {
		t.Fatalf("QueryLockdown with mirror present = (%v, %v), want (true, nil)", locked, err)
	}
	r, w, _ := os.Pipe()
	w.Close()
	var out, errBuf bytes.Buffer
	code := relay(addr, []string{"bash", "-c", "echo blocked"}, task1, nil, r, &out, &errBuf)
	r.Close()
	if code != exitNoRunner || out.Len() != 0 {
		t.Fatalf("expected immediate mirror lockdown refusal, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Server removes mirror and calls Unlock -> commands resume immediately.
	if err := os.Remove(mirrorPath); err != nil {
		t.Fatalf("remove mirror: %v", err)
	}
	if err := Unlock(addr); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	r2, w2, _ := os.Pipe()
	w2.Close()
	out.Reset()
	errBuf.Reset()
	code = relay(addr, []string{"bash", "-c", "echo unblocked"}, task1, nil, r2, &out, &errBuf)
	r2.Close()
	if code != 0 || strings.TrimSpace(out.String()) != "unblocked" {
		t.Fatalf("post-mirror-unlock failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
