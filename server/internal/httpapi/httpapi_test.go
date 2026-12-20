package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/notes"
	"github.com/JValtteri/note-light/server/internal/ratelimiter"
	"github.com/JValtteri/note-light/server/internal/store"
)

const testOrigin = "http://localhost:8080"

type testEnv struct {
	handler   http.Handler
	store     *store.Store
	auth      *auth.Service
	notes     *notes.Service
	setup     *auth.SetupToken
	sourceDir string
}

func newTestEnv(t *testing.T, mutate func(*Options)) *testEnv {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "note-light.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	sourceDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(sourceDir, "index.html"), []byte("INDEX"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(sourceDir, "assets"), 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "assets", "app.js"), []byte("asset"), 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}

	service := auth.NewService(st, auth.Config{
		MinUsernameLength: 3,
		MaxUsernameLength: 32,
		MinPasswordLength: 4,
		MaxPasswordLength: 120,
		Hash:              auth.HashParams{Memory: 8 * 1024, Iterations: 1, Parallelism: 1},
		SessionMaxAge:     30 * 24 * time.Hour,
	})
	setup, err := auth.NewSetupToken()
	if err != nil {
		t.Fatalf("NewSetupToken: %v", err)
	}
	origin, err := url.Parse(testOrigin)
	if err != nil {
		t.Fatalf("parse origin: %v", err)
	}

	opts := Options{
		Auth:             service,
		Setup:            setup,
		Origin:           origin,
		SourceDir:        sourceDir,
		SessionMaxAge:    30 * 24 * time.Hour,
		RequestSizeLimit: 30720,
	}
	if mutate != nil {
		mutate(&opts)
	}
	if opts.Notes == nil {
		opts.Notes = notes.NewService(st, notes.Config{MaxTextBytes: opts.RequestSizeLimit})
	}
	handler, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return &testEnv{
		handler:   handler,
		store:     st,
		auth:      service,
		notes:     opts.Notes,
		setup:     setup,
		sourceDir: sourceDir,
	}
}

func (e *testEnv) request(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func sameOriginJSON() map[string]string {
	return map[string]string{
		"Origin":       testOrigin,
		"Content-Type": "application/json",
	}
}

func decodeSession(t *testing.T, rec *httptest.ResponseRecorder) sessionResponse {
	t.Helper()
	var body sessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session response %q: %v", rec.Body.String(), err)
	}
	return body
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatalf("session cookie missing; Set-Cookie: %v", rec.Header().Values("Set-Cookie"))
	return nil
}

func TestSetupAndSessionResume(t *testing.T) {
	env := newTestEnv(t, nil)

	rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"Admin","password":"secret"}`, sameOriginJSON())
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeSession(t, rec)
	if body.User.Username != "Admin" || body.User.Role != auth.RoleAdmin || body.User.ID == "" {
		t.Fatalf("unexpected user: %+v", body.User)
	}
	if body.ExpiresAt <= time.Now().UnixMilli() {
		t.Fatalf("expected future expiry, got %d", body.ExpiresAt)
	}

	cookie := sessionCookie(t, rec)
	if !cookie.HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected SameSite=Lax, got %v", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Fatalf("expected Path=/, got %q", cookie.Path)
	}
	if cookie.Secure {
		t.Fatal("cookie must not be Secure for an http origin")
	}
	if cookie.MaxAge != int((30 * 24 * time.Hour).Seconds()) {
		t.Fatalf("expected Max-Age %d, got %d", int((30 * 24 * time.Hour).Seconds()), cookie.MaxAge)
	}
	if len(cookie.Value) != 43 {
		t.Fatalf("expected 43 character token, got %d", len(cookie.Value))
	}

	resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if resume.Code != http.StatusOK {
		t.Fatalf("expected 200 on resume, got %d: %s", resume.Code, resume.Body.String())
	}
	resumed := decodeSession(t, resume)
	if resumed.User.ID != body.User.ID {
		t.Fatalf("expected user %q, got %q", body.User.ID, resumed.User.ID)
	}
	if resumed.ExpiresAt != body.ExpiresAt {
		t.Fatalf("expected expiry %d, got %d", body.ExpiresAt, resumed.ExpiresAt)
	}

	reuse := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"Other","password":"secret"}`, sameOriginJSON())
	if reuse.Code != http.StatusGone {
		t.Fatalf("expected 410 on reused setup token, got %d: %s", reuse.Code, reuse.Body.String())
	}
	assertErrorCode(t, reuse, "token_expired")
}

func TestSessionResumeInvalidCookieIsQuiet401(t *testing.T) {
	env := newTestEnv(t, nil)

	rec := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=old-cookie-value",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "unauthenticated")
	cookie := sessionCookie(t, rec)
	if cookie.MaxAge != -1 || cookie.Value != "" {
		t.Fatalf("expected an expired cookie, got %+v", cookie)
	}
}

func TestSetupUsernameCollisionDoesNotConsumeToken(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()

	existing := store.User{
		ID:             "existing",
		Username:       "Alice",
		UsernameFolded: "alice",
		PasswordHash:   "hash",
		Role:           auth.RoleUser,
		CreatedAt:      1,
	}
	if err := env.store.CreateUser(ctx, existing); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	collision := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"alice","password":"secret"}`, sameOriginJSON())
	if collision.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", collision.Code, collision.Body.String())
	}
	assertErrorCode(t, collision, "username_taken")
	if env.setup.Consumed() {
		t.Fatal("collision must not consume the setup token")
	}

	success := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"admin","password":"secret"}`, sameOriginJSON())
	if success.Code != http.StatusCreated {
		t.Fatalf("expected 201 after retry, got %d: %s", success.Code, success.Body.String())
	}
}

func TestSetupValidation(t *testing.T) {
	env := newTestEnv(t, nil)

	for _, tc := range []struct {
		name string
		body string
		code string
	}{
		{name: "short username", body: `{"username":"ab","password":"secret"}`, code: "invalid_username"},
		{name: "bad characters", body: `{"username":"bad name","password":"secret"}`, code: "invalid_username"},
		{name: "short password", body: `{"username":"admin","password":"abc"}`, code: "invalid_password"},
		{name: "missing body", body: "", code: "invalid_request"},
		{name: "malformed json", body: `{`, code: "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(), tc.body, sameOriginJSON())
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			assertErrorCode(t, rec, tc.code)
			if env.setup.Consumed() {
				t.Fatal("validation failures must not consume the setup token")
			}
		})
	}
}

func TestOriginChecks(t *testing.T) {
	t.Run("missing origin rejected", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
			`{"username":"admin","password":"secret"}`,
			map[string]string{"Content-Type": "application/json"})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
		assertErrorCode(t, rec, "forbidden")
	})

	t.Run("cross origin rejected", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
			`{"username":"admin","password":"secret"}`,
			map[string]string{"Origin": "http://evil.example", "Content-Type": "application/json"})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("matching origin accepted", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
			`{"username":"admin","password":"secret"}`, sameOriginJSON())
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("sec-fetch-site same-origin accepted", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
			`{"username":"admin","password":"secret"}`,
			map[string]string{"Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("non-mutating request needs no origin", func(t *testing.T) {
		env := newTestEnv(t, nil)
		rec := env.request(http.MethodGet, "/api/auth/session", "", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestJSONContentTypeRequired(t *testing.T) {
	env := newTestEnv(t, nil)

	rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"admin","password":"secret"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "text/plain"})
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invalid_content_type")

	rec = env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"admin","password":"secret"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "application/json; charset=utf-8"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with charset parameter, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRequestSizeLimit(t *testing.T) {
	env := newTestEnv(t, func(opts *Options) {
		opts.RequestSizeLimit = 16
	})

	rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"admin","password":"secret"}`, sameOriginJSON())
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "too_large")
	if env.setup.Consumed() {
		t.Fatal("oversized request must not consume the setup token")
	}
}

func TestSecureCookieOption(t *testing.T) {
	env := newTestEnv(t, func(opts *Options) {
		opts.SecureCookies = true
	})
	rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"admin","password":"secret"}`, sameOriginJSON())
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	cookie := sessionCookie(t, rec)
	if !cookie.Secure {
		t.Fatal("expected Secure cookie when configured")
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatalf("expected secure cookie to keep HttpOnly/SameSite=Lax/Path=/, got %+v", cookie)
	}
}

func TestSecureCookieOptionClearsSecurely(t *testing.T) {
	env := newTestEnv(t, func(opts *Options) {
		opts.SecureCookies = true
	})
	setupCookie := setupTestAdmin(t, env)

	logout := env.request(http.MethodPost, "/api/auth/logout", "", map[string]string{
		"Cookie": sessionCookieName + "=" + setupCookie.Value,
		"Origin": testOrigin,
	})
	if logout.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on logout, got %d: %s", logout.Code, logout.Body.String())
	}
	cleared := sessionCookie(t, logout)
	if !cleared.Secure || !cleared.HttpOnly || cleared.SameSite != http.SameSiteLaxMode || cleared.MaxAge != -1 {
		t.Fatalf("expected cleared secure cookie, got %+v", cleared)
	}
}

func TestUnknownAPIPathIsJSON404(t *testing.T) {
	env := newTestEnv(t, nil)

	rec := env.request(http.MethodGet, "/api/unknown", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("expected JSON, got %q", rec.Header().Get("Content-Type"))
	}
	if strings.Contains(rec.Body.String(), "INDEX") {
		t.Fatal("unknown API path must not return the SPA")
	}
	assertErrorCode(t, rec, "not_found")
}

func TestSPARoutesAndStaticAssets(t *testing.T) {
	env := newTestEnv(t, nil)

	for _, path := range []string{"/setup/token", "/invite/token", "/reset/token", "/s/token", "/"} {
		rec := env.request(http.MethodGet, path, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, rec.Code)
		}
		if rec.Body.String() != "INDEX" {
			t.Fatalf("%s: expected index content, got %q", path, rec.Body.String())
		}
	}

	rec := env.request(http.MethodGet, "/assets/app.js", "", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "asset" {
		t.Fatalf("expected static asset, got %d %q", rec.Code, rec.Body.String())
	}
}

func TestRateLimiting(t *testing.T) {
	limiter := ratelimiter.NewIPLimiterRule(ratelimiter.RateLimiterConfig{
		MaxTokens:       1,
		TokensPerMinute: 0,
		ResetMinutes:    60,
		AlertLimit:      100,
	})
	env := newTestEnv(t, func(opts *Options) {
		opts.Limiter = limiter
		opts.AuthLimiter = limiter
	})

	first := env.request(http.MethodGet, "/api/unknown", "", nil)
	if first.Code != http.StatusNotFound {
		t.Fatalf("expected first request through, got %d", first.Code)
	}
	second := env.request(http.MethodGet, "/api/unknown", "", nil)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d: %s", second.Code, second.Body.String())
	}
	assertErrorCode(t, second, "rate_limited")
}

func assertErrorCode(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	var body apiError
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	if body.Error != code {
		t.Fatalf("expected error code %q, got %q (%s)", code, body.Error, body.Message)
	}
	if body.Message == "" {
		t.Fatal("expected a human-readable message")
	}
}
