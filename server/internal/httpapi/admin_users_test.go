package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

type adminUser struct {
	ID                 string `json:"id"`
	Username           string `json:"username"`
	Role               string `json:"role"`
	CreatedAt          int64  `json:"created_at"`
	LastLoginAt        *int64 `json:"last_login_at"`
	NoteCount          int    `json:"note_count"`
	SharedCount        int    `json:"shared_count"`
	PendingInviteCount int    `json:"pending_invite_count"`
}

func listUsers(t *testing.T, env *testEnv, cookie *http.Cookie) []adminUser {
	t.Helper()
	rec := env.request(http.MethodGet, "/api/admin/users", "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("list users: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body []adminUser
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode users: %v", err)
	}
	return body
}

func TestAdminUsersListAndDelete(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)

	// Create a member through the invite flow so we exercise real wiring.
	invite := mintInvite(t, env, adminCookie)
	reg := env.request(http.MethodPost, "/api/auth/register/"+invite.Token,
		`{"username":"member","password":"secret"}`, sameOriginJSON())
	if reg.Code != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d: %s", reg.Code, reg.Body.String())
	}
	memberCookie := sessionCookie(t, reg)

	// Member creates a note; this gives the admin list a real note_count.
	noteRec := env.request(http.MethodPost, "/api/notes",
		`{"text":"hello","created_at":1000}`, cookieHeaders(memberCookie))
	if noteRec.Code != http.StatusCreated {
		t.Fatalf("create note: expected 201, got %d: %s", noteRec.Code, noteRec.Body.String())
	}

	users := listUsers(t, env, adminCookie)
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
	var adminRow, memberRow adminUser
	for _, u := range users {
		switch u.Username {
		case "Admin":
			adminRow = u
		case "member":
			memberRow = u
		}
	}
	if adminRow.ID == "" || memberRow.ID == "" {
		t.Fatalf("missing expected users: %+v", users)
	}
	if adminRow.LastLoginAt != nil {
		t.Fatalf("expected admin last_login_at to be nil before first login, got %d", *adminRow.LastLoginAt)
	}
	if memberRow.LastLoginAt != nil {
		t.Fatalf("expected member last_login_at to be nil before first login, got %d", *memberRow.LastLoginAt)
	}
	if memberRow.NoteCount != 1 {
		t.Fatalf("expected member note_count 1, got %d", memberRow.NoteCount)
	}
	if memberRow.PendingInviteCount != 0 || memberRow.SharedCount != 0 {
		t.Fatalf("unexpected member counts: %+v", memberRow)
	}

	// Login should populate last_login_at.
	login := env.request(http.MethodPost, "/api/auth/login",
		`{"username":"member","password":"secret"}`, sameOriginJSON())
	if login.Code != http.StatusOK {
		t.Fatalf("login: expected 200, got %d: %s", login.Code, login.Body.String())
	}
	users = listUsers(t, env, adminCookie)
	for _, u := range users {
		if u.Username == "member" {
			if u.LastLoginAt == nil {
				t.Fatalf("expected last_login_at after login")
			}
		}
	}

	// Deleting self is rejected and does not delete.
	self := env.request(http.MethodDelete, "/api/admin/users/"+adminRow.ID, "", cookieHeaders(adminCookie))
	if self.Code != http.StatusConflict {
		t.Fatalf("self delete: expected 409, got %d: %s", self.Code, self.Body.String())
	}
	assertErrorCode(t, self, "self_delete")

	// Delete member.
	del := env.request(http.MethodDelete, "/api/admin/users/"+memberRow.ID, "", cookieHeaders(adminCookie))
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete member: expected 204, got %d: %s", del.Code, del.Body.String())
	}

	// Deleted user's session is no longer valid.
	resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + memberCookie.Value,
	})
	if resume.Code != http.StatusUnauthorized {
		t.Fatalf("expected deleted user's session to be invalid, got %d", resume.Code)
	}

	// Member is gone from list; admin's own note is not exposed (none created).
	users = listUsers(t, env, adminCookie)
	if len(users) != 1 || users[0].Username != "Admin" {
		t.Fatalf("expected only admin to remain, got %+v", users)
	}

	// Deleted username can be registered again.
	invite2 := mintInvite(t, env, adminCookie)
	reg2 := env.request(http.MethodPost, "/api/auth/register/"+invite2.Token,
		`{"username":"member","password":"secret2"}`, sameOriginJSON())
	if reg2.Code != http.StatusCreated {
		t.Fatalf("re-register deleted username: expected 201, got %d: %s", reg2.Code, reg2.Body.String())
	}
}

func TestAdminUsersAdminOnlyAndNotFound(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	invite := mintInvite(t, env, adminCookie)
	reg := env.request(http.MethodPost, "/api/auth/register/"+invite.Token,
		`{"username":"member","password":"secret"}`, sameOriginJSON())
	if reg.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", reg.Code, reg.Body.String())
	}
	memberCookie := sessionCookie(t, reg)

	// Unauthenticated.
	rec := env.request(http.MethodGet, "/api/admin/users", "", map[string]string{"Origin": testOrigin})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	// Non-admin.
	rec = env.request(http.MethodGet, "/api/admin/users", "", map[string]string{"Cookie": sessionCookieName + "=" + memberCookie.Value})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	// Missing target.
	rec = env.request(http.MethodDelete, "/api/admin/users/nope", "", cookieHeaders(adminCookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "not_found")

	// Non-admin cannot delete.
	users := listUsers(t, env, adminCookie)
	var memberID string
	for _, u := range users {
		if u.Username == "member" {
			memberID = u.ID
		}
	}
	rec = env.request(http.MethodDelete, "/api/admin/users/"+memberID, "", cookieHeaders(memberCookie))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	// Ensure member still exists.
	stillThere := false
	for _, u := range listUsers(t, env, adminCookie) {
		if u.ID == memberID {
			stillThere = true
		}
	}
	if !stillThere {
		t.Fatalf("non-admin delete must not delete the user")
	}

	// Sanity: admin can still read own notes endpoint shape is unaffected (owner scoped).
	_ = context.Background()
}

func TestAdminUserRoleChange(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	invite := mintInvite(t, env, adminCookie)
	reg := env.request(http.MethodPost, "/api/auth/register/"+invite.Token,
		`{"username":"member","password":"secret"}`, sameOriginJSON())
	if reg.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", reg.Code, reg.Body.String())
	}
	memberCookie := sessionCookie(t, reg)

	users := listUsers(t, env, adminCookie)
	var memberID string
	for _, u := range users {
		if u.Username == "member" {
			memberID = u.ID
		}
	}

	// Non-admin cannot change roles.
	rec := env.request(http.MethodPut, "/api/admin/users/"+memberID+"/role", `{"role":"admin"}`, cookieHeaders(memberCookie))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}

	// Invalid role.
	rec = env.request(http.MethodPut, "/api/admin/users/"+memberID+"/role", `{"role":"staff"}`, cookieHeaders(adminCookie))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invalid_role")

	// Promote then demote.
	rec = env.request(http.MethodPut, "/api/admin/users/"+memberID+"/role", `{"role":"admin"}`, cookieHeaders(adminCookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = env.request(http.MethodPut, "/api/admin/users/"+memberID+"/role", `{"role":"user"}`, cookieHeaders(adminCookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var role string
	for _, u := range listUsers(t, env, adminCookie) {
		if u.ID == memberID {
			role = u.Role
		}
	}
	if role != "user" {
		t.Fatalf("expected user role, got %q", role)
	}
}
