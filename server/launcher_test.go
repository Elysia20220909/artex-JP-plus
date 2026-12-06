package server

import (
	"context"
	"errors"
	"fmt"
	"os"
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

func TestResolveTaskRunnerRoutesPerTaskAndRecoversAfterLauncherRestart(t *testing.T) {
	generation := 1
	var mu sync.Mutex
	stub := &stubLauncherClient{
		startFn: func(taskID string) (launcher.Endpoint, error) {
			mu.Lock()
			gen := generation
			mu.Unlock()
			return launcher.Endpoint{
				TaskID:      taskID,
				ContainerID: fmt.Sprintf("cid-%s-g%d", taskID, gen),
				Addr:        fmt.Sprintf("172.31.255.%d:8790", gen*10+int(taskID[0]-'0')),
				Token:       fmt.Sprintf("tok-%s-g%d", taskID, gen),
			}, nil
		},
	}
	s := &Server{taskLauncher: newTaskLauncherState(stub)}

	t1 := s.resolveTaskRunner(context.Background(), "1")
	t2 := s.resolveTaskRunner(context.Background(), "2")
	if !t1.Override || !t2.Override {
		t.Fatalf("expected Override=true for per-task launcher endpoints: %+v %+v", t1, t2)
	}
	if t1.Addr == t2.Addr || t1.Token == t2.Token {
		t.Fatalf("tasks 1 and 2 must not share addr/token: %+v vs %+v", t1, t2)
	}

	// Simulate launcher restart (CleanupOrphans removes old containers; next
	// StartTaskRunner returns fresh IP + token). Server must not serve stale cache.
	mu.Lock()
	generation = 2
	mu.Unlock()
	t1AfterRestart := s.resolveTaskRunner(context.Background(), "1")
	if t1AfterRestart.Addr == t1.Addr || t1AfterRestart.Token == t1.Token {
		t.Fatalf("expected fresh endpoint after launcher restart, got stale %+v", t1AfterRestart)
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

func TestStopTaskRunnerAndStopAllSerializeWithInFlightResolve(t *testing.T) {
	inStart := make(chan struct{})
	release := make(chan struct{})
	stub := &stubLauncherClient{
		startFn: func(taskID string) (launcher.Endpoint, error) {
			if taskID == "1" {
				close(inStart)
				<-release
			}
			return launcher.Endpoint{
				TaskID:      taskID,
				ContainerID: "cid-" + taskID,
				Addr:        "172.31.255.1" + taskID + ":8790",
				Token:       "tok-" + taskID,
			}, nil
		},
		listed: []launcher.EndpointSummary{
			{TaskID: "3", ContainerID: "cid-3", Addr: "172.31.255.13:8790"},
		},
	}
	s := &Server{taskLauncher: newTaskLauncherState(stub)}
	_ = s.resolveTaskRunner(context.Background(), "2")

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = s.resolveTaskRunner(context.Background(), "1")
	}()
	<-inStart
	go func() {
		defer wg.Done()
		s.stopAllTaskRunners()
	}()
	close(release)
	wg.Wait()

	seen := map[string]bool{}
	for _, id := range stub.stopped {
		seen[id] = true
	}
	for _, want := range []string{"1", "2", "3"} {
		if !seen[want] {
			t.Fatalf("expected task %s to be stopped (including in-flight resolve), got %v", want, stub.stopped)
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

	// Non-task stdio MCP uses shared runner token from ARTEX_RUNNER_TOKEN_FILE when runner.Installed,
	// while fail-closed task MCP never receives the shared token.
	tokFile := t.TempDir() + "/runner.token"
	if err := os.WriteFile(tokFile, []byte("shared-mcp-tok\n"), 0o600); err != nil {
		t.Fatalf("write runner token file: %v", err)
	}
	t.Setenv(runner.TokenVar, "")
	t.Setenv(runner.TokenFileVar, tokFile)
	runner.Installed = true
	defer func() { runner.Installed = false }()
	sharedMCPEnv := mcpProcessEnvForCtx(context.Background(), &db.MCPServer{Name: "custom-stdio"})
	if sharedMCPEnv[runner.TokenVar] != "shared-mcp-tok" {
		t.Fatalf("expected shared runner token for non-task MCP, got %q", sharedMCPEnv[runner.TokenVar])
	}
	failTaskMCPEnv := mcpProcessEnvForCtx(failCtx, &db.MCPServer{Name: "custom-stdio"})
	if failTaskMCPEnv[runner.TokenVar] != "" || failTaskMCPEnv[runner.AddrVar] != "" {
		t.Fatalf("fail-closed task MCP must not inherit shared runner token/addr: addr=%q tok=%q", failTaskMCPEnv[runner.AddrVar], failTaskMCPEnv[runner.TokenVar])
	}
}
