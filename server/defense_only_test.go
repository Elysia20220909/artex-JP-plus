package server

import (
	"context"
	"net/http/httptest"
	"testing"
)

func setDefenseOnly(t *testing.T, on bool) {
	t.Helper()
	prev := DefenseOnly
	DefenseOnly = on
	t.Cleanup(func() { DefenseOnly = prev })
}

func statusOf(s *Server, method, path string) int {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w.Code
}

// RFC 0003 ルール 1：許可リストにない API は、認証より前に 404。防御の API は認証（401）まで届く。
func TestDefenseOnlyGate(t *testing.T) {
	s := &Server{jwtKey: []byte("defense-only-test-key")}
	offensive := []struct{ method, path string }{
		{"GET", "/api/tasks"},
		{"POST", "/api/tasks"},
		{"POST", "/api/tasks/t1/control"},
		{"GET", "/api/exploration/findings"},
		{"POST", "/api/exploration/findings/f1/retests"},
		{"POST", "/api/exploration/findings/f1/investigations"},
		{"POST", "/api/assets"},
		{"POST", "/api/chat"},
		{"POST", "/api/conversations/c1/messages"},
		{"POST", "/api/agents"},
		{"POST", "/api/tools/custom"},
		{"POST", "/api/mcp"},
		{"POST", "/api/skills"},
		{"POST", "/api/workspace/write"},
		{"GET", "/api/intercept/pending"},
		{"POST", "/api/closed-loop/live-cycles"},
		{"GET", "/api/closed-loop/range/status"},
		{"GET", "/api/purple/overview"},
		{"GET", "/api/defensive-bypass"},        // 前方一致は区切りまで見る
		{"GET", "/api/not-registered-anywhere"}, // 未知の経路は既定で断る
	}
	defensive := []struct{ method, path string }{
		{"GET", "/api/aegis/overview"},
		{"GET", "/api/defensive/cases"},
		{"POST", "/api/defensive/cases/c1/runs"},
		{"GET", "/api/purple/sources"},
		{"POST", "/api/closed-loop/evaluate"},
		{"GET", "/api/closed-loop/iterations"},
		{"GET", "/api/llm/profiles"},
		{"GET", "/api/settings"},
		{"GET", "/api/notify/channels"},
		{"GET", "/api/logs"},
	}

	setDefenseOnly(t, true)
	for _, r := range offensive {
		if got := statusOf(s, r.method, r.path); got != 404 {
			t.Errorf("defense-only %s %s = %d, want 404", r.method, r.path, got)
		}
	}
	for _, r := range defensive {
		if got := statusOf(s, r.method, r.path); got != 401 {
			t.Errorf("defense-only %s %s = %d, want 401 (reaches auth)", r.method, r.path, got)
		}
	}
	if got := statusOf(s, "GET", "/api/health"); got != 200 {
		t.Errorf("defense-only health = %d, want 200", got)
	}

	// 許可された経路を足場にしない。HTTP では ServeMux が先に 307 で正規化するので、判定を直接確かめる。
	if defenseOnlyAllowed("/api/defensive/../tasks") {
		t.Error("defenseOnlyAllowed accepted a path that cleans to /api/tasks")
	}

	// offensive タグのビルド（DefenseOnly=false）は従来どおり。
	DefenseOnly = false
	for _, r := range [][2]string{{"GET", "/api/tasks"}, {"POST", "/api/closed-loop/live-cycles"}} {
		if got := statusOf(s, r[0], r[1]); got != 401 {
			t.Errorf("full build %s %s = %d, want 401", r[0], r[1], got)
		}
	}
}

// RFC 0003 ルール 2：Engine.Run は何もしない。ゼロ値の Engine は、起動へ進めば nil 参照で落ちる。
func TestDefenseOnlyEngineDoesNotRun(t *testing.T) {
	setDefenseOnly(t, true)
	e := &Engine{}
	e.Run(context.Background(), &Task{ID: "t1"})
	if _, started := e.started.Load("t1"); started {
		t.Fatal("engine started a task in a defense-only build")
	}
}
