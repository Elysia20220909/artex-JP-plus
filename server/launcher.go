package server

import (
	"context"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/launcher"
)

// taskLauncherClient abstracts launcher.Client for deterministic unit testing.
type taskLauncherClient interface {
	StartTaskRunner(ctx context.Context, taskID string) (launcher.Endpoint, error)
	StopTaskRunner(ctx context.Context, taskID string) error
	ListTaskRunners(ctx context.Context) ([]launcher.EndpointSummary, error)
}

type taskLauncherState struct {
	client    taskLauncherClient
	mu        sync.Mutex
	endpoints map[string]launcher.Endpoint
}

func newTaskLauncherState(cl taskLauncherClient) *taskLauncherState {
	if cl == nil {
		return nil
	}
	return &taskLauncherState{
		client:    cl,
		endpoints: make(map[string]launcher.Endpoint),
	}
}

// initTaskLauncher configures the opt-in per-task runner container client when
// ARTEX_LAUNCHER_ADDR is set (#245). If ARTEX_LAUNCHER_ADDR is set but client
// setup fails (e.g. unreadable token file), it installs a failing client so
// task execution fails closed (exit 126) instead of falling back to shared runner.
func (s *Server) initTaskLauncher() {
	if DefenseOnly || strings.TrimSpace(os.Getenv(launcher.AddrVar)) == "" {
		return
	}
	cl, err := launcher.NewClientFromEnv()
	if err != nil {
		log.Printf("[launcher] init failed (failing closed for task commands): %v", err)
		s.taskLauncher = newTaskLauncherState(failingLauncherClient{err: err})
		return
	}
	if cl != nil {
		s.taskLauncher = newTaskLauncherState(cl)
		log.Printf("[launcher] per-task runner containers enabled (%s)", strings.TrimSpace(os.Getenv(launcher.AddrVar)))
	}
}

type failingLauncherClient struct{ err error }

func (f failingLauncherClient) StartTaskRunner(context.Context, string) (launcher.Endpoint, error) {
	return launcher.Endpoint{}, f.err
}
func (f failingLauncherClient) StopTaskRunner(context.Context, string) error { return f.err }
func (f failingLauncherClient) ListTaskRunners(context.Context) ([]launcher.EndpointSummary, error) {
	return nil, f.err
}

// resolveTaskRunner resolves the dedicated runner endpoint for taskID when
// per-task containers are enabled (#245).
//
// Fail-closed guarantee: when taskLauncher is configured and starting/reaching
// the launcher fails (launcher stopped, network failure, or MaxContainers limit),
// this returns RunnerTarget{Override: true, Addr: "", Token: ""} so the relay
// exits with code 126 instead of falling back to a shared runner or host exec.
func (s *Server) resolveTaskRunner(ctx context.Context, taskID string) agent.RunnerTarget {
	if s == nil || s.taskLauncher == nil {
		return agent.RunnerTarget{}
	}
	tl := s.taskLauncher
	tl.mu.Lock()
	if ep, ok := tl.endpoints[taskID]; ok && ep.Addr != "" && ep.Token != "" {
		tl.mu.Unlock()
		return agent.RunnerTarget{Override: true, Addr: ep.Addr, Token: ep.Token}
	}
	tl.mu.Unlock()

	startCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ep, err := tl.client.StartTaskRunner(startCtx, taskID)
	if err != nil || ep.Addr == "" || ep.Token == "" {
		log.Printf("[launcher] task #%s runner unavailable (fail-closed exit 126): %v", taskID, err)
		return agent.RunnerTarget{Override: true}
	}

	tl.mu.Lock()
	tl.endpoints[taskID] = ep
	tl.mu.Unlock()
	return agent.RunnerTarget{Override: true, Addr: ep.Addr, Token: ep.Token}
}

// stopTaskRunner stops and removes the dedicated container for taskID (if any)
// and evicts its cached endpoint.
func (s *Server) stopTaskRunner(taskID string) {
	if s == nil || s.taskLauncher == nil || taskID == "" {
		return
	}
	tl := s.taskLauncher
	tl.mu.Lock()
	delete(tl.endpoints, taskID)
	tl.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := tl.client.StopTaskRunner(ctx, taskID); err != nil {
		log.Printf("[launcher] stop task #%s runner warning: %v", taskID, err)
	}
}

// stopAllTaskRunners stops every per-task runner container on LEVEL 5 ABSOLUTE
// ICE lockdown.
func (s *Server) stopAllTaskRunners() {
	if s == nil || s.taskLauncher == nil {
		return
	}
	tl := s.taskLauncher
	tl.mu.Lock()
	cached := make([]string, 0, len(tl.endpoints))
	for id := range tl.endpoints {
		cached = append(cached, id)
	}
	tl.endpoints = make(map[string]launcher.Endpoint)
	tl.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	seen := make(map[string]bool, len(cached))
	for _, id := range cached {
		seen[id] = true
		if err := tl.client.StopTaskRunner(ctx, id); err != nil {
			log.Printf("[launcher] ABSOLUTE ICE stop task #%s warning: %v", id, err)
		}
	}
	if list, err := tl.client.ListTaskRunners(ctx); err == nil {
		for _, item := range list {
			if item.TaskID == "" || seen[item.TaskID] {
				continue
			}
			if err := tl.client.StopTaskRunner(ctx, item.TaskID); err != nil {
				log.Printf("[launcher] ABSOLUTE ICE stop listed task #%s warning: %v", item.TaskID, err)
			}
		}
	}
}
