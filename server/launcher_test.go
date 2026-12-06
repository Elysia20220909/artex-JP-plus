package server

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/launcher"
	"github.com/Autumn-27/artex/runner"
)

type stubLauncherClient struct {
	mu       sync.Mutex
	startFn  func(taskID string) (launcher.Endpoint, error)
	stopped  []string
	listed   []launcher.EndpointSummary
	startCnt int
}

func (c *stubLauncherClient) StartTaskRunner(_ context.Context, taskID string) (launcher.Endpoint, error) {
	c.mu.Lock()
	c.startCnt++
	fn := c.startFn
	c.mu.Unlock()
	if fn != nil {
		return fn(taskID)
	}
	return launcher.Endpoint{
		TaskID:      taskID,
		ContainerID: "cid-" + taskID,
		Addr:        "172.31.255.1" + taskID + ":8790",
		Token:       "tok-" + taskID,
	}, nil
}

func (c *stubLauncherClient) StopTaskRunner(_ context.Context, taskID string) error {
	c.mu.Lock()
	c.stopped = append(c.stopped, taskID)
	c.mu.Unlock()
	return nil
}

func (c *stubLauncherClient) ListTaskRunners(_ context.Context) ([]launcher.EndpointSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]launcher.EndpointSummary, len(c.listed))
	copy(out, c.listed)
	return out, nil
}

func TestResolveTaskRunnerRoutesAndCachesPerTask(t *testing.T) {
	stub := &stubLauncherClient{}
	s := &Server{taskLauncher: newTaskLauncherState(stub)}

	t1 := s.resolveTaskRunner(context.Background(), "1")
	t2 := s.resolveTaskRunner(context.Background(), "2")
	t1Again := s.resolveTaskRunner(context.Background(), "1")

	if !t1.Override || !t2.Override {
		t.Fatalf("expected Override=true for per-task launcher endpoints: %+v %+v", t1, t2)
	}
	if t1.Addr == t2.Addr || t1.Token == t2.Token {
		t.Fatalf("tasks 1 and 2 must not share addr/token: %+v vs %+v", t1, t2)
	}
	if t1 != t1Again {
		t.Fatalf("expected cached endpoint for task 1: %+v vs %+v", t1, t1Again)
	}
	if stub.startCnt != 2 {
		t.Fatalf("expected 2 StartTaskRunner calls (cached hit on 3rd), got %d", stub.startCnt)
	}
}

func TestResolveTaskRunnerFailsClosedWhenLauncherUnavailableOrAtCapacity(t *testing.T) {
	stub := &stubLauncherClient{
		startFn: func(string) (launcher.Endpoint, error) {
			return launcher.Endpoint{}, errors.New("connection refused / HTTP 429 limit reached")
		},
	}
	s := &Server{taskLauncher: newTaskLauncherState(stub)}

	got := s.resolveTaskRunner(context.Background(), "9")
	if !got.Override {
		t.Fatal("fail-closed must set Override=true so shared ARTEX_RUNNER_ADDR is blanked")
	}
	if got.Addr != "" || got.Token != "" {
		t.Fatalf("fail-closed must return empty addr/token, got %+v", got)
	}
}

func TestStopTaskRunnerAndStopAllTaskRunners(t *testing.T) {
	stub := &stubLauncherClient{
		listed: []launcher.EndpointSummary{
			{TaskID: "1", ContainerID: "cid-1", Addr: "172.31.255.11:8790"},
			{TaskID: "3", ContainerID: "cid-3", Addr: "172.31.255.13:8790"},
		},
	}
	s := &Server{taskLauncher: newTaskLauncherState(stub)}
	_ = s.resolveTaskRunner(context.Background(), "1")
	_ = s.resolveTaskRunner(context.Background(), "2")

	s.stopTaskRunner("2")
	s.stopAllTaskRunners()

	// Expect task 2 stopped first, then cached task 1 and uncached listed task 3.
	seen := map[string]bool{}
	for _, id := range stub.stopped {
		seen[id] = true
	}
	for _, want := range []string{"1", "2", "3"} {
		if !seen[want] {
			t.Fatalf("expected task %s to be stopped, got %v", want, stub.stopped)
		}
	}
}

func TestMCPProcessEnvForCtxRoutesTaskRunnerAndRespectsDedicatedBrowserRunner(t *testing.T) {
	t.Setenv(runner.AddrVar, "runner:8790")
	t.Setenv(runner.BrowserAddrVar, "")

	ctx := agent.WithRunnerTarget(context.Background(), agent.RunnerTarget{
		Override: true,
		Addr:     "172.31.255.42:8790",
		Token:    "tok-42",
	})

	// Without dedicated browser-runner, task browser MCP routes to the task container.
	browserRow := &db.MCPServer{Name: browserMCPName}
	env := mcpProcessEnvForCtx(ctx, browserRow)
	if env[runner.AddrVar] != "172.31.255.42:8790" || env[runner.TokenVar] != "tok-42" {
		t.Fatalf("expected task runner env for browser MCP, got addr=%q tok=%q", env[runner.AddrVar], env[runner.TokenVar])
	}

	// Fail-closed task target blanks ARTEX_RUNNER_ADDR for task MCP too.
	failCtx := agent.WithRunnerTarget(context.Background(), agent.RunnerTarget{Override: true})
	failEnv := mcpProcessEnvForCtx(failCtx, &db.MCPServer{Name: "custom-stdio"})
	if v, ok := failEnv[runner.AddrVar]; !ok || v != "" {
		t.Fatalf("expected blank %s on fail-closed task MCP, got (%q, %v)", runner.AddrVar, v, ok)
	}

	// Explicit dedicated browser-runner (#248 Option B) keeps precedence for browser MCP.
	t.Setenv(runner.BrowserAddrVar, "browser-runner:8791")
	dedEnv := mcpProcessEnvForCtx(ctx, browserRow)
	if dedEnv[runner.AddrVar] != "browser-runner:8791" {
		t.Fatalf("expected dedicated browser-runner addr to win for browser MCP, got %q", dedEnv[runner.AddrVar])
	}
}
