package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/store"
)

func cookieHeaders(cookie *http.Cookie) map[string]string {
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value
	return headers
}

func mintInvite(t *testing.T, env *testEnv, cookie *http.Cookie) mintInviteResponse {
	t.Helper()
	rec := env.request(http.MethodPost, "/api/admin/invites", "", cookieHeaders(cookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint invite: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var body mintInviteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode mint response: %v", err)
	}
	return body
}

func decodeInvites(t *testing.T, env *testEnv, cookie *http.Cookie) []inviteResponse {
	t.Helper()
	rec := env.request(http.MethodGet, "/api/admin/invites", "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("list invites: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body []inviteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode invite list: %v", err)
	}
	return body
}

func TestInviteMintRegisterResumeFlow(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)

	minted := mintInvite(t, env, adminCookie)
	if len(minted.Token) != 43 {
		t.Fatalf("expected a 43 character invite token, got %d", len(minted.Token))
	}
	if minted.ExpiresAt <= time.Now().UnixMilli() {
		t.Fatalf("expected a future expiry, got %d", minted.ExpiresAt)
	}

	list := decodeInvites(t, env, adminCookie)
	if len(list) != 1 {
		t.Fatalf("expected 1 pending invite, got %d", len(list))
	}
	if list[0].ID == "" || list[0].CreatedBy != "Admin" {
		t.Fatalf("unexpected invite metadata: %+v", list[0])
	}
	if list[0].CreatedAt == 0 || list[0].ExpiresAt != minted.ExpiresAt {
		t.Fatalf("unexpected invite times: %+v", list[0])
	}

	register := env.request(http.MethodPost, "/api/auth/register/"+minted.Token,
		`{"username":"Member","password":"secret"}`, sameOriginJSON())
	if register.Code != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d: %s", register.Code, register.Body.String())
	}
	created := decodeSession(t, register)
	if created.User.Username != "Member" || created.User.Role != auth.RoleUser {
		t.Fatalf("unexpected registered user: %+v", created.User)
	}
	memberCookie := sessionCookie(t, register)

	resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + memberCookie.Value,
	})
	if resume.Code != http.StatusOK {
		t.Fatalf("resume: expected 200, got %d: %s", resume.Code, resume.Body.String())
	}
	if resumed := decodeSession(t, resume); resumed.User.ID != created.User.ID {
		t.Fatalf("expected user %q, got %q", created.User.ID, resumed.User.ID)
	}

	reuse := env.request(http.MethodPost, "/api/auth/register/"+minted.Token,
		`{"username":"Second","password":"secret"}`, sameOriginJSON())
	if reuse.Code != http.StatusGone {
		t.Fatalf("expected 410 on reuse, got %d: %s", reuse.Code, reuse.Body.String())
	}
	assertErrorCode(t, reuse, "invite_used")

	if list := decodeInvites(t, env, adminCookie); len(list) != 0 {
		t.Fatalf("expected no pending invites, got %d", len(list))
	}
}

func TestInviteAdminOnly(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)

	// Create a regular member session for the forbidden checks.
	memberInvite := mintInvite(t, env, adminCookie)
	register := env.request(http.MethodPost, "/api/auth/register/"+memberInvite.Token,
		`{"username":"Member","password":"secret"}`, sameOriginJSON())
	if register.Code != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d: %s", register.Code, register.Body.String())
	}
	memberCookie := sessionCookie(t, register)

	// A pending invite that must remain pending after forbidden revoke attempts.
	pending := mintInvite(t, env, adminCookie)
	list := decodeInvites(t, env, adminCookie)
	if len(list) != 1 {
		t.Fatalf("expected 1 pending invite, got %d", len(list))
	}
	pendingID := list[0].ID
	_ = pending

	for _, tc := range []struct {
		name   string
		method string
		path   string
	}{
		{name: "mint", method: http.MethodPost, path: "/api/admin/invites"},
		{name: "list", method: http.MethodGet, path: "/api/admin/invites"},
		{name: "revoke", method: http.MethodDelete, path: "/api/admin/invites/" + pendingID},
	} {
		t.Run(tc.name+" unauthenticated", func(t *testing.T) {
			headers := map[string]string{"Origin": testOrigin}
			rec := env.request(tc.method, tc.path, "", headers)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
			}
			assertErrorCode(t, rec, "unauthenticated")
		})

		t.Run(tc.name+" non-admin", func(t *testing.T) {
			headers := cookieHeaders(memberCookie)
			delete(headers, "Content-Type")
			rec := env.request(tc.method, tc.path, "", headers)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
			}
			assertErrorCode(t, rec, "forbidden")
		})
	}

	// Forbidden requests must not have consumed the pending invite.
	after := decodeInvites(t, env, adminCookie)
	if len(after) != 1 || after[0].ID != pendingID {
		t.Fatalf("expected the invite to remain pending, got %+v", after)
	}
}

func TestRevokeInviteKillsLink(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	minted := mintInvite(t, env, adminCookie)
	list := decodeInvites(t, env, adminCookie)
	if len(list) != 1 {
		t.Fatalf("expected 1 pending invite, got %d", len(list))
	}

	revoke := env.request(http.MethodDelete, "/api/admin/invites/"+list[0].ID, "", cookieHeaders(adminCookie))
	if revoke.Code != http.StatusNoContent {
		t.Fatalf("revoke: expected 204, got %d: %s", revoke.Code, revoke.Body.String())
	}
	if list := decodeInvites(t, env, adminCookie); len(list) != 0 {
		t.Fatalf("expected no pending invites, got %d", len(list))
	}

	register := env.request(http.MethodPost, "/api/auth/register/"+minted.Token,
		`{"username":"Member","password":"secret"}`, sameOriginJSON())
	if register.Code != http.StatusGone {
		t.Fatalf("expected 410 after revoke, got %d: %s", register.Code, register.Body.String())
	}
	assertErrorCode(t, register, "invite_invalid")

	again := env.request(http.MethodDelete, "/api/admin/invites/"+list[0].ID, "", cookieHeaders(adminCookie))
	if again.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on second revoke, got %d: %s", again.Code, again.Body.String())
	}
	assertErrorCode(t, again, "not_found")
}

func TestRegisterRejectsExpiredInviteToken(t *testing.T) {
	env := newTestEnv(t, nil)
	setupTestAdmin(t, env)
	ctx := context.Background()

	admin, err := env.store.GetUserByFoldedUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}
	raw := "expired-invite-token"
	sum := sha256.Sum256([]byte(raw))
	now := time.Now().UnixMilli()
	if err := env.store.CreateInvite(ctx, store.Invite{
		ID:        "expired",
		TokenHash: sum[:],
		CreatedBy: admin.ID,
		CreatedAt: now - 8*24*60*60*1000,
		ExpiresAt: now - 1000,
	}); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	rec := env.request(http.MethodPost, "/api/auth/register/"+raw,
		`{"username":"Late","password":"secret"}`, sameOriginJSON())
	if rec.Code != http.StatusGone {
		t.Fatalf("expected 410, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invite_expired")
}

func TestRegisterUsernameCollisionKeepsInviteUsable(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	minted := mintInvite(t, env, adminCookie)

	first := env.request(http.MethodPost, "/api/auth/register/"+minted.Token,
		`{"username":"Alice","password":"secret"}`, sameOriginJSON())
	if first.Code != http.StatusCreated {
		t.Fatalf("first register: expected 201, got %d: %s", first.Code, first.Body.String())
	}

	second := mintInvite(t, env, adminCookie)
	collision := env.request(http.MethodPost, "/api/auth/register/"+second.Token,
		`{"username":"alice","password":"secret"}`, sameOriginJSON())
	if collision.Code != http.StatusConflict {
		t.Fatalf("expected 409 on collision, got %d: %s", collision.Code, collision.Body.String())
	}
	assertErrorCode(t, collision, "username_taken")

	retry := env.request(http.MethodPost, "/api/auth/register/"+second.Token,
		`{"username":"Bob","password":"secret"}`, sameOriginJSON())
	if retry.Code != http.StatusCreated {
		t.Fatalf("expected the invite to remain usable, got %d: %s", retry.Code, retry.Body.String())
	}
}

func TestRegisterValidationKeepsInviteUsable(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	minted := mintInvite(t, env, adminCookie)

	for _, tc := range []struct {
		name string
		body string
		code string
	}{
		{name: "short username", body: `{"username":"ab","password":"secret"}`, code: "invalid_username"},
		{name: "short password", body: `{"username":"Member","password":"abc"}`, code: "invalid_password"},
		{name: "missing body", body: "", code: "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.request(http.MethodPost, "/api/auth/register/"+minted.Token, tc.body, sameOriginJSON())
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			assertErrorCode(t, rec, tc.code)
		})
	}

	success := env.request(http.MethodPost, "/api/auth/register/"+minted.Token,
		`{"username":"Member","password":"secret"}`, sameOriginJSON())
	if success.Code != http.StatusCreated {
		t.Fatalf("expected the invite to remain usable, got %d: %s", success.Code, success.Body.String())
	}
}

func TestInviteListShapeNeverIncludesToken(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	minted := mintInvite(t, env, adminCookie)

	rec := env.request(http.MethodGet, "/api/admin/invites", "", map[string]string{
		"Cookie": sessionCookieName + "=" + adminCookie.Value,
	})
	if strings.Contains(rec.Body.String(), minted.Token) {
		t.Fatal("the admin invite list must never include the raw token")
	}
	if strings.Contains(rec.Body.String(), "token_hash") {
		t.Fatal("the admin invite list must never include the token hash")
	}
}
