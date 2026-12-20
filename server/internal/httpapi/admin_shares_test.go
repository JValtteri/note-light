package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/store"
)

func TestAdminSharesListAndRevoke(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	adminHeaders := cookieHeaders(adminCookie)

	// Create another user with a shared note.
	member := store.User{ID: "member1", Username: "Member", UsernameFolded: "member", PasswordHash: "hash", Role: auth.RoleUser, CreatedAt: 1}
	if err := env.store.CreateUser(context.Background(), member); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	sess, err := env.auth.CreateSession(context.Background(), member.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	memberHeaders := sameOriginJSON()
	memberHeaders["Cookie"] = sessionCookieName + "=" + sess.Token

	created := createNoteForTestWithBody(t, env, memberHeaders, `{"text":"hello","created_at":1765791234567,"share":true}`)
	if !created.Shared || created.ShareToken == nil {
		t.Fatalf("expected shared note: %+v", created)
	}

	// Admin can list shares (metadata only).
	rec := env.request(http.MethodGet, "/api/admin/shares", "", adminHeaders)
	if rec.Code != http.StatusOK {
		t.Fatalf("list shares: %d %s", rec.Code, rec.Body.String())
	}
	var shares []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &shares); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(shares) != 1 {
		t.Fatalf("expected 1 share, got %v", shares)
	}
	if shares[0]["note_id"] != created.ID || shares[0]["username"] != "Member" {
		t.Fatalf("unexpected share metadata: %v", shares[0])
	}
	if _, hasToken := shares[0]["share_token"]; hasToken {
		t.Fatalf("admin share list must not expose token: %v", shares[0])
	}
	if _, hasText := shares[0]["text"]; hasText {
		t.Fatalf("admin share list must not expose text: %v", shares[0])
	}

	// Revoke share: kills link, leaves note online.
	rec = env.request(http.MethodDelete, "/api/admin/shares/"+created.ID, "", adminHeaders)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.request(http.MethodGet, "/api/admin/shares", "", adminHeaders)
	if rec.Code != http.StatusOK || rec.Body.String() != "[]\n" {
		t.Fatalf("expected empty shares after revoke: %d %s", rec.Code, rec.Body.String())
	}

	// Note still exists and is unshared.
	get := env.request(http.MethodGet, "/api/notes/"+created.ID, "", map[string]string{"Cookie": sessionCookieName + "=" + sess.Token})
	if get.Code != http.StatusOK {
		t.Fatalf("note should remain online: %d %s", get.Code, get.Body.String())
	}
	note := decodeNote(t, get)
	if note.Shared || note.ShareToken != nil {
		t.Fatalf("note should be unshared after revoke: %+v", note)
	}

	// Old token is dead.
	public := env.request(http.MethodGet, "/api/public/notes/"+*created.ShareToken, "", nil)
	if public.Code != http.StatusNotFound {
		t.Fatalf("revoked token should 404, got %d", public.Code)
	}
}

func TestAdminSharesAdminOnly(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	invite := mintInvite(t, env, adminCookie)
	reg := env.request(http.MethodPost, "/api/auth/register/"+invite.Token, `{"username":"member","password":"secret"}`, sameOriginJSON())
	if reg.Code != http.StatusCreated {
		t.Fatalf("register: %d", reg.Code)
	}
	memberCookie := sessionCookie(t, reg)

	rec := env.request(http.MethodGet, "/api/admin/shares", "", cookieHeaders(memberCookie))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
	rec = env.request(http.MethodDelete, "/api/admin/shares/x", "", cookieHeaders(memberCookie))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

