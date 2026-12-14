package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
)

func setupTestAdmin(t *testing.T, env *testEnv) *http.Cookie {
	t.Helper()
	rec := env.request(http.MethodPost, "/api/setup/"+env.setup.Token(),
		`{"username":"Admin","password":"secret"}`, sameOriginJSON())
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	return sessionCookie(t, rec)
}

func TestLoginRotatesAndLogoutDeletesSession(t *testing.T) {
	env := newTestEnv(t, nil)
	setupCookie := setupTestAdmin(t, env)

	loginHeaders := sameOriginJSON()
	loginHeaders["Cookie"] = sessionCookieName + "=" + setupCookie.Value
	login := env.request(http.MethodPost, "/api/auth/login",
		`{"username":"ADMIN","password":"secret"}`, loginHeaders)
	if login.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", login.Code, login.Body.String())
	}
	body := decodeSession(t, login)
	if body.User.Username != "Admin" || body.User.Role != auth.RoleAdmin {
		t.Fatalf("unexpected user: %+v", body.User)
	}
	if body.ExpiresAt <= time.Now().UnixMilli() {
		t.Fatalf("expected future expiry, got %d", body.ExpiresAt)
	}

	cookie := sessionCookie(t, login)
	if !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected session cookie: %+v", cookie)
	}
	if cookie.Value == setupCookie.Value {
		t.Fatal("login must rotate the session token")
	}

	// The session behind the previous cookie was deleted by rotation.
	old := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + setupCookie.Value,
	})
	if old.Code != http.StatusUnauthorized {
		t.Fatalf("expected old session to be invalid, got %d: %s", old.Code, old.Body.String())
	}

	resumed := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if resumed.Code != http.StatusOK {
		t.Fatalf("expected new session to resume, got %d: %s", resumed.Code, resumed.Body.String())
	}
	if resumedBody := decodeSession(t, resumed); resumedBody.User.ID != body.User.ID {
		t.Fatalf("expected user %q, got %q", body.User.ID, resumedBody.User.ID)
	}

	logout := env.request(http.MethodPost, "/api/auth/logout", "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
		"Origin": testOrigin,
	})
	if logout.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on logout, got %d: %s", logout.Code, logout.Body.String())
	}
	if cleared := sessionCookie(t, logout); cleared.MaxAge != -1 || cleared.Value != "" {
		t.Fatalf("expected a cleared session cookie, got %+v", cleared)
	}

	after := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("expected logged out session to be invalid, got %d: %s", after.Code, after.Body.String())
	}

	// Logout is idempotent when the session is already gone.
	again := env.request(http.MethodPost, "/api/auth/logout", "", map[string]string{
		"Origin": testOrigin,
	})
	if again.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on repeated logout, got %d: %s", again.Code, again.Body.String())
	}
}

func TestLoginFailuresAreGeneric(t *testing.T) {
	env := newTestEnv(t, nil)
	setupTestAdmin(t, env)

	requests := map[string]string{
		"wrong password": `{"username":"Admin","password":"nope"}`,
		"unknown user":   `{"username":"nobody","password":"secret"}`,
	}
	messages := map[string]string{}
	for name, payload := range requests {
		rec := env.request(http.MethodPost, "/api/auth/login", payload, sameOriginJSON())
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: expected 401, got %d: %s", name, rec.Code, rec.Body.String())
		}
		assertErrorCode(t, rec, "invalid_credentials")

		var body apiError
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: decode error body: %v", name, err)
		}
		messages[name] = body.Message

		for _, cookie := range rec.Result().Cookies() {
			if cookie.Name == sessionCookieName && cookie.MaxAge != -1 {
				t.Fatalf("%s: failed login must not set a session cookie", name)
			}
		}
	}
	if messages["wrong password"] != messages["unknown user"] {
		t.Fatalf("expected one generic message, got %q and %q",
			messages["wrong password"], messages["unknown user"])
	}
	if want := "Invalid username or password."; messages["wrong password"] != want {
		t.Fatalf("expected %q, got %q", want, messages["wrong password"])
	}
}

func TestLogoutRequiresSameOrigin(t *testing.T) {
	env := newTestEnv(t, nil)
	rec := env.request(http.MethodPost, "/api/auth/logout", "", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without an origin, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "forbidden")
}

func TestLoginValidationAndContentType(t *testing.T) {
	env := newTestEnv(t, nil)

	rec := env.request(http.MethodPost, "/api/auth/login", "",
		map[string]string{"Origin": testOrigin, "Content-Type": "application/json"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty body, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invalid_request")

	rec = env.request(http.MethodPost, "/api/auth/login",
		`{"username":"Admin","password":"secret"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "text/plain"})
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for non-JSON, got %d: %s", rec.Code, rec.Body.String())
	}
}
