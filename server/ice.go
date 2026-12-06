package server

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/ice"
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/runner"
)

// ARTEX ICE (RFC 0009) HTTP enforcement gate and management endpoints.
// All endpoints sit behind requireAuth and are unreachable from agent tools or MCP.

var errICELockdownActive = locale.T("ABSOLUTE ICE 発動中：システムは緊急封鎖されています。管理者が復旧を承認するまで操作できません")

func isICELockdownExemptPath(p string) bool {
	switch p {
	case "/api/health",
		"/api/auth/status",
		"/api/auth/login",
		"/api/auth/logout",
		"/api/ice/status",
		"/api/ice/decoys",
		"/api/ice/evidence",
		"/api/ice/recover":
		return true
	default:
		return false
	}
}

// iceGate enforces LEVEL 5 ABSOLUTE ICE: while emergency lockdown is active,
// every API request except health, auth sign-in/out, ICE status, and explicit
// human recovery fails closed with 503 Service Unavailable.
func (s *Server) iceGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.ice != nil && s.ice.IsLockedDown() && !isICELockdownExemptPath(r.URL.Path) {
			w.Header().Set("X-Artex-ICE-Level", "ABSOLUTE_ICE")
			writeErr(w, http.StatusServiceUnavailable, errICELockdownActive)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// haltAllTasksForLockdown pauses all active tasks, cancels in-flight chats,
// sends SIGKILL + lockdown to the remote runner, and preserves a post-quantum
// forensic evidence snapshot when LEVEL 5 ABSOLUTE ICE triggers.
func (s *Server) haltAllTasksForLockdown(reason string) {
	log.Printf(locale.T("[ice] LEVEL 5 ABSOLUTE ICE 発動: 全タスクを強制停止しシステムを封鎖しました（理由: %s）"), reason)
	if s.m != nil && s.engine != nil {
		for _, t := range s.m.List() {
			s.engine.Pause(t.ID, agent.AbortPausedOnReload)
		}
	}
	s.chatMu.Lock()
	for id, cancel := range s.chatCancel {
		if cancel != nil {
			cancel(agent.AbortPausedOnReload)
		}
		delete(s.chatCancel, id)
	}
	s.chatMu.Unlock()

	if addr := strings.TrimSpace(os.Getenv(runner.AddrVar)); addr != "" {
		killed, err := runner.LockdownAll(addr)
		if err != nil {
			log.Printf("[ice] runner LockdownAll failed (%s): %v", addr, err)
		} else {
			log.Printf("[ice] runner LockdownAll engaged (%s): killed %d active process group(s)", addr, killed)
		}
	}

	if rec, err := s.preserveICEEvidence(ice.LevelAbsolute, "ABSOLUTE_ICE", "system", "", reason); err != nil {
		log.Printf("[ice] ABSOLUTE ICE evidence preservation failed: %v", err)
	} else if rec != nil {
		log.Printf("[ice] ABSOLUTE ICE evidence preserved: %s (encrypted=%t, sha256=%s)", rec.Filename, rec.Encrypted, rec.SHA256)
	}
}

type iceStatusResponse struct {
	ice.Snapshot
	TrustedProxiesConfigured bool                `json:"trusted_proxies_configured"`
	TrustedProxyCount        int                 `json:"trusted_proxy_count"`
	RunnerConfigured         bool                `json:"runner_configured"`
	PQEvidenceConfigured     bool                `json:"pq_evidence_configured"`
	PQEvidenceSuite          string              `json:"pq_evidence_suite,omitempty"`
	EvidenceCount            int                 `json:"evidence_count"`
	RecentEvidence           []ICEEvidenceRecord `json:"recent_evidence"`
}

func (s *Server) iceStatusPayload() iceStatusResponse {
	pqReady, pqSuite := icePQEvidenceStatus()
	evidence := s.listICEEvidence()
	recentEv := evidence
	if len(recentEv) > 20 {
		recentEv = recentEv[:20]
	}
	return iceStatusResponse{
		Snapshot:                 s.ice.Snapshot(),
		TrustedProxiesConfigured: len(TrustedProxies) > 0,
		TrustedProxyCount:        len(TrustedProxies),
		RunnerConfigured:         strings.TrimSpace(os.Getenv(runner.AddrVar)) != "",
		PQEvidenceConfigured:     pqReady,
		PQEvidenceSuite:          pqSuite,
		EvidenceCount:            len(evidence),
		RecentEvidence:           recentEv,
	}
}

// GET /api/ice/status
func (s *Server) iceStatus(w http.ResponseWriter, r *http.Request) {
	if s.ice == nil {
		writeErr(w, 503, locale.T("ICE エンジンが初期化されていません"))
		return
	}
	writeJSON(w, 200, s.iceStatusPayload())
}

type iceRevokeSessionRequest struct {
	JTI     string `json:"jti"`
	Current bool   `json:"current"`
	Shadow  bool   `json:"shadow"`
	Reason  string `json:"reason"`
}

// POST /api/ice/sessions/revoke — LEVEL 3 RED ICE (Credential Kill + Session Ejection).
// When shadow is true, the revoked session is also banished into the Liminal Mirror Hall.
func (s *Server) iceRevokeSession(w http.ResponseWriter, r *http.Request) {
	if s.ice == nil {
		writeErr(w, 503, locale.T("ICE エンジンが初期化されていません"))
		return
	}
	var req iceRevokeSessionRequest
	if err := decode(r, &req); err != nil {
		writeDecodeErr(w, err)
		return
	}
	jti := strings.TrimSpace(req.JTI)
	var exp time.Time
	if jti == "" && req.Current {
		jti = sessionJTIFromContext(r.Context())
		exp = sessionExpFromContext(r.Context())
	}
	if jti == "" {
		writeErr(w, 400, locale.T("失効させるセッションの jti を指定してください（または current: true）"))
		return
	}
	if req.Shadow {
		if lim := s.ice.Liminal(); lim != nil {
			lim.TrapShadowSession(jti, exp)
		}
	}
	ejected, err := s.ice.RevokeSession(jti, req.Reason, "admin", exp)
	if err != nil {
		log.Printf("[ice] RED ICE revocation persistence warning for %s: %v", jti, err)
	}
	writeJSON(w, 200, map[string]any{
		"ok":              true,
		"level":           "RED_ICE",
		"jti":             jti,
		"shadow":          req.Shadow,
		"ejected_streams": ejected,
	})
}

type iceLockdownRequest struct {
	Confirm string `json:"confirm"`
	Reason  string `json:"reason"`
}

// POST /api/ice/lockdown — LEVEL 5 ABSOLUTE ICE (Persistent System Emergency Lockdown).
func (s *Server) iceLockdown(w http.ResponseWriter, r *http.Request) {
	if s.ice == nil {
		writeErr(w, 503, locale.T("ICE エンジンが初期化されていません"))
		return
	}
	var req iceLockdownRequest
	if err := decode(r, &req); err != nil {
		writeDecodeErr(w, err)
		return
	}
	if strings.TrimSpace(req.Confirm) != "LOCKDOWN" {
		writeErr(w, 400, locale.T("緊急封鎖を発動するには confirm に \"LOCKDOWN\" を指定してください"))
		return
	}
	if err := s.ice.Lockdown(req.Reason, "admin"); err != nil {
		log.Printf("[ice] ABSOLUTE ICE persistence warning: %v", err)
	}
	writeJSON(w, 200, s.iceStatusPayload())
}

type iceRecoverRequest struct {
	Confirm string `json:"confirm"`
	Reason  string `json:"reason"`
}

// POST /api/ice/recover — Explicit Human Authority recovery from LEVEL 5 ABSOLUTE ICE.
func (s *Server) iceRecover(w http.ResponseWriter, r *http.Request) {
	if s.ice == nil {
		writeErr(w, 503, locale.T("ICE エンジンが初期化されていません"))
		return
	}
	var req iceRecoverRequest
	if err := decode(r, &req); err != nil {
		writeDecodeErr(w, err)
		return
	}
	if strings.TrimSpace(req.Confirm) != "RECOVER" {
		writeErr(w, 400, locale.T("緊急封鎖を解除するには confirm に \"RECOVER\" を指定してください"))
		return
	}
	if err := s.ice.Recover("admin", req.Reason); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if addr := strings.TrimSpace(os.Getenv(runner.AddrVar)); addr != "" {
		if err := runner.Unlock(addr); err != nil {
			log.Printf("[ice] runner Unlock warning (%s): %v", addr, err)
		}
	}
	log.Print(locale.T("[ice] 管理者の承認により ABSOLUTE ICE 緊急封鎖を解除しました"))
	writeJSON(w, 200, s.iceStatusPayload())
}
