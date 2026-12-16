package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/JValtteri/note-light/server/internal/store"
)

func TestChangePasswordRotatesSessionAndInvalidatesOthers(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)

	// second session for same user
	login := env.request(http.MethodPost, "/api/auth/login", `{"username":"Admin","password":"secret"}`, sameOriginJSON())
	if login.Code != http.StatusOK {
		t.Fatalf("login: %d %s", login.Code, login.Body.String())
	}
	other := sessionCookie(t, login)

	rec := env.request(http.MethodPost, "/api/auth/password",
		`{"current_password":"secret","new_password":"newsecret"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "application/json", "Cookie": sessionCookieName + "=" + cookie.Value})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	newCookie := sessionCookie(t, rec)
	if newCookie.Value == "" || newCookie.Value == cookie.Value {
		t.Fatalf("expected rotated cookie")
	}

	// old current and other sessions are invalid
	for name, c := range map[string]*http.Cookie{"old": cookie, "other": other} {
		resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{"Cookie": sessionCookieName + "=" + c.Value})
		if resume.Code != http.StatusUnauthorized {
			t.Fatalf("%s session should be invalid, got %d", name, resume.Code)
		}
	}
	// new session works
	resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{"Cookie": sessionCookieName + "=" + newCookie.Value})
	if resume.Code != http.StatusOK {
		t.Fatalf("new session should work, got %d: %s", resume.Code, resume.Body.String())
	}

	// old password rejected, new works
	bad := env.request(http.MethodPost, "/api/auth/login", `{"username":"Admin","password":"secret"}`, sameOriginJSON())
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("old password should fail, got %d", bad.Code)
	}
	good := env.request(http.MethodPost, "/api/auth/login", `{"username":"Admin","password":"newsecret"}`, sameOriginJSON())
	if good.Code != http.StatusOK {
		t.Fatalf("new password should work, got %d: %s", good.Code, good.Body.String())
	}
}

func TestChangePasswordWrongCurrentPassword(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)

	rec := env.request(http.MethodPost, "/api/auth/password",
		`{"current_password":"wrong","new_password":"newsecret"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "application/json", "Cookie": sessionCookieName + "=" + cookie.Value})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invalid_credentials")

	// session still valid
	resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{"Cookie": sessionCookieName + "=" + cookie.Value})
	if resume.Code != http.StatusOK {
		t.Fatalf("session should remain valid, got %d", resume.Code)
	}
}

func TestChangePasswordValidationFailure(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)

	rec := env.request(http.MethodPost, "/api/auth/password",
		`{"current_password":"secret","new_password":"abc"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "application/json", "Cookie": sessionCookieName + "=" + cookie.Value})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invalid_password")

	// old password still works
	login := env.request(http.MethodPost, "/api/auth/login", `{"username":"Admin","password":"secret"}`, sameOriginJSON())
	if login.Code != http.StatusOK {
		t.Fatalf("old password should still work, got %d", login.Code)
	}
}

func TestDeleteOwnAccountRequiresPasswordAndCascades(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)

	// create a note so we can assert cascade
	noteRec := env.request(http.MethodPost, "/api/notes", `{"text":"hello","created_at":1000}`, cookieHeaders(cookie))
	if noteRec.Code != http.StatusCreated {
		t.Fatalf("create note: %d %s", noteRec.Code, noteRec.Body.String())
	}

	// wrong password
	bad := env.request(http.MethodPost, "/api/auth/account/delete",
		`{"password":"wrong"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "application/json", "Cookie": sessionCookieName + "=" + cookie.Value})
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", bad.Code, bad.Body.String())
	}
	assertErrorCode(t, bad, "invalid_credentials")
	// still signed in
	resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{"Cookie": sessionCookieName + "=" + cookie.Value})
	if resume.Code != http.StatusOK {
		t.Fatalf("session should remain valid, got %d", resume.Code)
	}

	// delete
	rec := env.request(http.MethodPost, "/api/auth/account/delete",
		`{"password":"secret"}`,
		map[string]string{"Origin": testOrigin, "Content-Type": "application/json", "Cookie": sessionCookieName + "=" + cookie.Value})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	cleared := sessionCookie(t, rec)
	if cleared.MaxAge != -1 {
		t.Fatalf("expected cleared cookie, got %+v", cleared)
	}

	// session invalid
	after := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{"Cookie": sessionCookieName + "=" + cookie.Value})
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("expected session invalid, got %d", after.Code)
	}

	// user gone
	users, err := env.store.ListUsers(context.Background(), 9999999999999)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 0 {
		t.Fatalf("expected no users, got %d", len(users))
	}
	_ = store.ErrNotFound
}
