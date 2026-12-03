package server

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/secretbox"
	"github.com/Autumn-27/artex/securitysource"
)

// RFC 0006. The fixtures are built at run time and are not credentials.

func fixtureMasterKey(c string) []byte { return []byte(strings.Repeat(c, secretbox.MinMasterLen)) }

func fixtureSecretValue(tag string) string { return strings.Repeat("f", 20) + "-" + tag + "-wxyz" }

// legacySourceCipher writes security-source credentials the way versions before
// RFC 0006 did: AES-256-GCM under SHA-256(label || master key), nonce first, no prefix.
func legacySourceCipher(t *testing.T, master []byte, c securitysource.Credentials) []byte {
	t.Helper()
	key := sha256.Sum256(append([]byte("artex-security-sources/v1\x00"), master...))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return aead.Seal(nonce, nonce, raw, []byte("security-source-credentials/v1"))
}

func TestLLMProfileDTOReportsUnreadableKey(t *testing.T) {
	out, err := json.Marshal(llmProfileDTO(&db.LLMProfile{ID: 3, Name: "p", Format: "openai", Model: "m", APIKeyHint: "…wxyz", APIKeyUnreadable: true}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"key_unreadable":true`) {
		t.Fatalf("the profile does not report its unreadable key: %s", out)
	}
	out, err = json.Marshal(llmProfileDTO(&db.LLMProfile{ID: 3, Name: "p", Format: "openai", Model: "m", APIKey: fixtureSecretValue("dto")}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "key_unreadable") || strings.Contains(string(out), fixtureSecretValue("dto")) {
		t.Fatalf("a readable profile reports key_unreadable, or the response carries the key: %s", out)
	}
}

func TestTaskLLMResolutionAsksToReenterUnreadableKey(t *testing.T) {
	got := (&Server{}).resolutionFromProfile(&db.LLMProfile{ID: 3, Name: "p", Format: "openai", Model: "m", APIKeyUnreadable: true}, "task")
	if got.Available || got.Reason != reasonLLMProfileKeyUnreadable {
		t.Fatalf("available = %v, reason = %q; want false and %q", got.Available, got.Reason, reasonLLMProfileKeyUnreadable)
	}
	if none := (&Server{}).resolutionFromProfile(&db.LLMProfile{ID: 3, Name: "p", Format: "openai", Model: "m"}, "task"); none.Reason != reasonLLMProfileNoAPIKey {
		t.Fatalf("a profile without a key: reason = %q, want %q", none.Reason, reasonLLMProfileNoAPIKey)
	}
}

// New values carry the versioned prefix and are sealed under the purpose's own
// subkey: the key older versions derived from the master key does not open them.
func TestSecuritySourceCredentialsUseOwnSubkey(t *testing.T) {
	master := fixtureMasterKey("m")
	s := &Server{jwtKey: master}
	auth := securitysource.Credentials{Username: "reader", Password: fixtureSecretValue("source")}
	stored, err := s.encryptSourceCredentials(auth)
	if err != nil {
		t.Fatal(err)
	}
	if !secretbox.IsSealed(string(stored)) {
		t.Fatalf("new credentials are not stored in the %q format", secretbox.Prefix)
	}
	if bytes.Contains(stored, []byte(auth.Password)) {
		t.Fatal("the stored value contains the password")
	}
	out, err := s.securitySourceCredentials(&db.SecuritySource{SecretCipher: stored})
	if err != nil || out != auth {
		t.Fatalf("round trip failed: %v", err)
	}

	legacyKey := sha256.Sum256(append([]byte("artex-security-sources/v1\x00"), master...))
	box, err := secretbox.New(legacyKey[:], securitySourcePurpose)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := box.Open(string(stored), securitySourceContext); !errors.Is(err, secretbox.ErrOpen) {
		t.Fatalf("a key derived the old way is involved in the new format: err = %v", err)
	}
	other, err := secretbox.New(master, db.ProfileKeyPurpose)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Open(string(stored), securitySourceContext); !errors.Is(err, secretbox.ErrOpen) {
		t.Fatalf("the LLM profile subkey opened security-source credentials: err = %v", err)
	}
}

// Rows written before RFC 0006 keep working without a migration.
func TestSecuritySourceLegacyCiphertextStillOpens(t *testing.T) {
	master := fixtureMasterKey("m")
	s := &Server{jwtKey: master}
	auth := securitysource.Credentials{Token: fixtureSecretValue("legacy")}
	legacy := legacySourceCipher(t, master, auth)
	out, err := s.securitySourceCredentials(&db.SecuritySource{SecretCipher: legacy})
	if err != nil || out != auth {
		t.Fatalf("legacy ciphertext did not open: %v", err)
	}
	legacy[len(legacy)-1] ^= 1
	if _, err := s.securitySourceCredentials(&db.SecuritySource{SecretCipher: legacy}); err == nil {
		t.Fatal("tampered legacy ciphertext was accepted")
	}
}

// Another master key (jwt.key replaced): a clear error that asks for the
// credentials again, no panic, and neither the secret nor the stored value in it.
func TestSecuritySourceCredentialsWithOtherMasterKey(t *testing.T) {
	auth := securitysource.Credentials{Token: fixtureSecretValue("rekey")}
	stored, err := (&Server{jwtKey: fixtureMasterKey("m")}).encryptSourceCredentials(auth)
	if err != nil {
		t.Fatal(err)
	}
	if !secretbox.IsSealed(string(stored)) {
		t.Fatalf("new credentials are not stored in the %q format", secretbox.Prefix)
	}
	for name, reader := range map[string]*Server{"other master key": {jwtKey: fixtureMasterKey("n")}, "no master key": {}} {
		out, err := reader.securitySourceCredentials(&db.SecuritySource{SecretCipher: stored})
		if err == nil || out != (securitysource.Credentials{}) {
			t.Fatalf("%s: the credentials were returned", name)
		}
		if strings.Contains(err.Error(), auth.Token) || strings.Contains(err.Error(), string(stored)) {
			t.Fatalf("%s: the error carries the secret or the stored value: %q", name, err.Error())
		}
	}
}

// The startup report names profiles and counts. A key never reaches the log,
// also not through an error that the database layer returned.
func TestSecretsMigrationLogNamesProfilesNotKeys(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)

	logProfileKeyMigration(db.ProfileKeyMigration{Encrypted: 2, Unreadable: []string{"t-profile-lost"}}, errors.New("simulated failure"))
	out := buf.String()
	for _, want := range []string{"2", "t-profile-lost", "simulated failure", "jwt.key"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the report lacks %q: %s", want, out)
		}
	}
	buf.Reset()
	logProfileKeyMigration(db.ProfileKeyMigration{}, nil)
	if buf.Len() != 0 {
		t.Fatalf("nothing to report, yet the log says: %s", buf.String())
	}
}

// ---- PostgreSQL-backed (skipped without a database; CI runs it) ----

// A server seals the keys it stores. A server on another master key (jwt.key was
// replaced) reports "enter the key again" and never hands the stored value to a
// provider; no response, log line or config carries the key.
func TestServerSealsProfileKeysAndAsksAgainAfterKeyChange(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer m.Close()

	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(prev)

	td := t.TempDir()
	s := New(context.Background(), m, td, td, td)
	key := fixtureSecretValue("server")
	id, err := m.pg.SaveProfile(&db.LLMProfile{Name: "t-secrets-server", Format: "openai", Model: "m", APIKey: key})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.pg.Exec(`DELETE FROM llm_profiles WHERE id=$1`, id) }()

	var row string
	if err := m.pg.QueryRow(`SELECT row_to_json(p)::text FROM llm_profiles p WHERE id=$1`, id).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row, key) {
		t.Fatal("the row contains the plaintext API key although the server is running")
	}
	if cfg, ok := s.loadProfileConfig(id); !ok || cfg.APIKey != key {
		t.Fatal("the server does not read back the key it stored")
	}

	list := func(srv *Server) string {
		w := httptest.NewRecorder()
		srv.pgListProfiles(w, httptest.NewRequest("GET", "/api/llm/profiles", nil))
		if w.Code != 200 {
			t.Fatalf("list profiles: %d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	entry := func(body string) map[string]any {
		var out struct {
			Profiles []map[string]any `json:"profiles"`
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatal(err)
		}
		for _, p := range out.Profiles {
			if p["name"] == "t-secrets-server" {
				return p
			}
		}
		t.Fatal("the profile is missing from the list")
		return nil
	}
	body := list(s)
	if p := entry(body); p["key_unreadable"] != nil || p["api_key_hint"] != "…"+key[len(key)-4:] {
		t.Fatalf("readable profile: key_unreadable = %v, hint = %v", p["key_unreadable"], p["api_key_hint"])
	}

	// jwt.key was replaced: another directory, so New generates another master key.
	td2 := t.TempDir()
	s2 := New(context.Background(), m, td2, td2, td2)
	body2 := list(s2)
	if p := entry(body2); p["key_unreadable"] != true {
		t.Fatalf("after a master key change the profile does not ask for the key again: %v", p)
	}
	cfg, ok := s2.loadProfileConfig(id)
	if ok || cfg.APIKey != "" {
		t.Fatal("a profile whose key does not open is treated as usable")
	}
	stored := ""
	if err := m.pg.QueryRow(`SELECT api_key FROM llm_profiles WHERE id=$1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"first list": body, "second list": body2, "log": logs.String()} {
		if strings.Contains(text, key) {
			t.Fatalf("the %s carries the plaintext API key", name)
		}
		if strings.Contains(text, stored) {
			t.Fatalf("the %s carries the stored ciphertext", name)
		}
	}
}
