package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBootstrapTokenOptIn(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/auth/init", nil)
	t.Setenv("ARTEX_BOOTSTRAP_TOKEN", "")
	if !bootstrapTokenAllowed(r) {
		t.Fatal("unset token must preserve the interactive/Docker setup flow")
	}
	t.Setenv("ARTEX_BOOTSTRAP_TOKEN", "private-bootstrap-token")
	for _, value := range []string{"", "wrong", "private-bootstrap-token-extra"} {
		r.Header.Set("X-Artex-Bootstrap-Token", value)
		if bootstrapTokenAllowed(r) {
			t.Fatal("missing or incorrect bootstrap token accepted")
		}
	}
	r.Header.Set("X-Artex-Bootstrap-Token", "private-bootstrap-token")
	if !bootstrapTokenAllowed(r) {
		t.Fatal("correct bootstrap token rejected")
	}
}

func TestAuthInitRejectsMissingBootstrapTokenBeforeDatabaseAccess(t *testing.T) {
	t.Setenv("ARTEX_BOOTSTRAP_TOKEN", "private-bootstrap-token")
	w := httptest.NewRecorder()
	// No Manager/DB: rejection must happen before any database operations.
	(&Server{}).authInit(w, httptest.NewRequest(http.MethodPost, "/api/auth/init", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}
