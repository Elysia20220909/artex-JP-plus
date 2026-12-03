package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// 本文の上限（Issue #185）。実装の定数を写さず、ここに値で固定する。定数を変えるときは、
// この値と PR の根拠も一緒に見直す。
const (
	wantAuthBodyLimit = 4 << 10 // 認証の入口（login / init / change-password）
	wantJSONBodyLimit = 8 << 20 // decode を使う、それ以外の入口
)

// refusingConnector は、つなごうとすると必ず失敗するデータベースである。ネットワークには触れない。
// 「データベースより前に断る」規則を、PostgreSQL なしで確かめるために使う。
type refusingConnector struct{}

func (refusingConnector) Connect(context.Context) (driver.Conn, error) {
	return nil, errors.New("no database in this test")
}
func (refusingConnector) Driver() driver.Driver { return nil }

func newServerWithoutDatabase(t *testing.T) *Server {
	t.Helper()
	store := sql.OpenDB(refusingConnector{})
	t.Cleanup(func() { store.Close() })
	return &Server{m: &Manager{pg: &db.DB{DB: store}}}
}

// paddedJSON は、ちょうど size バイトの、正しい JSON の本文を作る。詰め物は field の値に入れる。
func paddedJSON(t *testing.T, field string, size int) string {
	t.Helper()
	const frame = `{"":""}`
	padding := size - len(frame) - len(field)
	if padding < 0 {
		t.Fatalf("size %d is too small for field %q", size, field)
	}
	body := `{"` + field + `":"` + strings.Repeat("a", padding) + `"}`
	if len(body) != size {
		t.Fatalf("body is %d bytes, want %d", len(body), size)
	}
	return body
}

func errorMessage(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response is not JSON: %v", err)
	}
	return payload.Error
}

func assertTooLarge(t *testing.T, label string, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("%s: status = %d, want 413", label, w.Code)
	}
	assertJapaneseError(t, label, errorMessage(t, w))
}

// 規則: ログインは、上限を超える本文を 413 で断る。データベースには触れない。
func TestLoginRejectsOversizedBody(t *testing.T) {
	s := newServerWithoutDatabase(t)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(paddedJSON(t, "password", wantAuthBodyLimit+1)))
	w := httptest.NewRecorder()
	s.authLogin(w, r)
	assertTooLarge(t, "login", w)
}

// 規則: 上限ちょうどの本文は、大きさを理由に断らない（上限を小さくしすぎたら落ちる）。
func TestLoginAcceptsBodyAtLimit(t *testing.T) {
	s := newServerWithoutDatabase(t)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(paddedJSON(t, "password", wantAuthBodyLimit)))
	w := httptest.NewRecorder()
	s.authLogin(w, r)
	// 本文は読めて、そのあとのデータベースで止まる。
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 from the missing database", w.Code)
	}
}

// countingBody は、読まれたバイト数を数える本文である。
type countingBody struct {
	io.Reader
	read int
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}

// 規則: 締め出された接続元のログインは、本文を読まずに 429 で断る。この確認は試行を数えない。
func TestLockedOutLoginDoesNotReadBody(t *testing.T) {
	s := newServerWithoutDatabase(t)
	body := &countingBody{Reader: strings.NewReader(paddedJSON(t, "password", wantAuthBodyLimit))}
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	key := loginClientKey(r)
	now := time.Now()
	for range loginFreeAttempts {
		if _, ok := s.loginLimiter.acquire(key, now); !ok {
			t.Fatal("setup: attempt was refused")
		}
	}
	before := *s.loginLimiter.entries[key]

	w := httptest.NewRecorder()
	s.authLogin(w, r)

	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("status = %d, Retry-After = %q, want 429 with Retry-After", w.Code, w.Header().Get("Retry-After"))
	}
	if body.read != 0 {
		t.Fatalf("read %d bytes of a locked-out client's body, want 0", body.read)
	}
	if after := *s.loginLimiter.entries[key]; after != before {
		t.Fatalf("limiter entry changed: before %+v, after %+v", before, after)
	}
	assertJapaneseError(t, "locked login", errorMessage(t, w))
}

// 規則: 締め出されていない接続元の、形式の正しくない本文は、これまでどおり 400 で、試行を数えない。
func TestMalformedLoginBodyIsNotCounted(t *testing.T) {
	s := newServerWithoutDatabase(t)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("{"))
	w := httptest.NewRecorder()
	s.authLogin(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if n := len(s.loginLimiter.entries); n != 0 {
		t.Fatalf("limiter tracks %d clients after a malformed body, want 0", n)
	}
}

// 規則: decode を使う認証後の入口は、既定の上限を超える本文を 413 で断る。
func TestAuthenticatedJSONBodyIsCapped(t *testing.T) {
	s := &Server{}
	r := httptest.NewRequest(http.MethodPost, "/api/workspace/write", strings.NewReader(paddedJSON(t, "content", wantJSONBodyLimit+1)))
	w := httptest.NewRecorder()
	s.wsWrite(w, r)
	assertTooLarge(t, "workspace write", w)
}

// 規則: 既定の上限は、既存の利用を断らない。ワークスペースの編集は 2 MiB までのファイルを
// 書き戻すので、その大きさの本文と、上限ちょうどの本文が、大きさを理由に断られないことを見る
// （上限を小さくしすぎたら落ちる）。
func TestAuthenticatedJSONBodyKeepsExistingUse(t *testing.T) {
	for name, size := range map[string]int{
		"editable file with escaping": 2 * maxWorkspaceRead,
		"at limit":                    wantJSONBodyLimit,
	} {
		s := &Server{}
		r := httptest.NewRequest(http.MethodPost, "/api/workspace/write", strings.NewReader(paddedJSON(t, "content", size)))
		w := httptest.NewRecorder()
		s.wsWrite(w, r)
		// path が空なので、本文を読めたあとに 400（パスが正しくない）で止まる。
		if w.Code != http.StatusBadRequest || errorMessage(t, w) != errWsIllegalPath {
			t.Errorf("%s (%d bytes): status = %d, error = %q", name, size, w.Code, errorMessage(t, w))
		}
	}
}

// 規則: 本文が省略できる入口は、既定の上限を付けても、空の本文を受け付ける。
func TestDecodeKeepsEmptyBodyAsEOF(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	var v struct{}
	if err := decode(r, &v); err != io.EOF {
		t.Fatalf("decode of an empty body = %v, want io.EOF", err)
	}
}

// 規則: 初期設定とパスワード変更も、上限を超える本文を 413 で断る。どちらも本文より前に
// データベースを読むので、本物の settings 表で確かめる（ARTEX_AUTH_TEST_PG_DSN が要る）。
func TestAuthEntrypointsRejectOversizedBody(t *testing.T) {
	s, handler, _ := newAuthTestServer(t)
	s.setupToken = testSetupToken
	post := func(path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	oversized := func(field string) string { return paddedJSON(t, field, wantAuthBodyLimit+1) }

	assertTooLarge(t, "init", post("/api/auth/init", "", oversized("password")))

	password := rand.Text()
	initBody, err := json.Marshal(map[string]string{"password": password, "setup_token": testSetupToken})
	if err != nil {
		t.Fatal(err)
	}
	initialized := post("/api/auth/init", "", string(initBody))
	var session struct{ Token string }
	if err := json.Unmarshal(initialized.Body.Bytes(), &session); err != nil || initialized.Code != http.StatusOK {
		t.Fatalf("init: status = %d, err = %v", initialized.Code, err)
	}

	assertTooLarge(t, "change password", post("/api/auth/change-password", session.Token, oversized("new_password")))
	assertTooLarge(t, "login", post("/api/auth/login", "", oversized("password")))
}
