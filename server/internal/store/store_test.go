package store

import (
	"context"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "note-light.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestOpenAppliesSchemaAndIsIdempotent(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	version, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if version != 2 {
		t.Fatalf("expected schema version 2, got %d", version)
	}

	// Re-opening the same file must not re-run migrations or fail.
	path := filepath.Join(t.TempDir(), "reopen.db")
	st1, err := Open(path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	st1.Close()
	st2, err := Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer st2.Close()
	version, err = st2.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion after reopen: %v", err)
	}
	if version != 2 {
		t.Fatalf("expected schema version 2 after reopen, got %d", version)
	}
}

func TestCreateAdminIfNone(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	admin := User{
		ID:             "admin-id",
		Username:       "Admin",
		UsernameFolded: "admin",
		PasswordHash:   "hash",
		Role:           "admin",
		CreatedAt:      1,
	}
	if err := st.CreateAdminIfNone(ctx, admin); err != nil {
		t.Fatalf("CreateAdminIfNone first: %v", err)
	}
	second := admin
	second.ID = "second-admin"
	second.Username = "Other"
	second.UsernameFolded = "other"
	if err := st.CreateAdminIfNone(ctx, second); err != ErrAdminExists {
		t.Fatalf("expected ErrAdminExists, got %v", err)
	}
	admins, err := st.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if admins != 1 {
		t.Fatalf("expected 1 admin, got %d", admins)
	}
}

func TestCreateUserUniqueFoldedUsername(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	first := User{ID: "1", Username: "Åsa", UsernameFolded: "åsa", PasswordHash: "h", Role: "user", CreatedAt: 1}
	if err := st.CreateUser(ctx, first); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	duplicate := User{ID: "2", Username: "åsa", UsernameFolded: "åsa", PasswordHash: "h", Role: "user", CreatedAt: 2}
	if err := st.CreateUser(ctx, duplicate); err != ErrUsernameTaken {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}

	got, err := st.GetUserByFoldedUsername(ctx, "åsa")
	if err != nil {
		t.Fatalf("GetUserByFoldedUsername: %v", err)
	}
	if got.ID != "1" {
		t.Fatalf("expected first user, got %q", got.ID)
	}

	if _, err := st.GetUserByID(ctx, "missing"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	user := User{ID: "u1", Username: "user", UsernameFolded: "user", PasswordHash: "h", Role: "user", CreatedAt: 1}
	if err := st.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	session := Session{
		TokenHash: []byte{1, 2, 3},
		UserID:    user.ID,
		CreatedAt: 1000,
		ExpiresAt: 2000,
	}
	if err := st.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	su, err := st.GetSessionUser(ctx, session.TokenHash)
	if err != nil {
		t.Fatalf("GetSessionUser: %v", err)
	}
	if su.User.ID != user.ID {
		t.Fatalf("expected user %q, got %q", user.ID, su.User.ID)
	}

	deleted, err := st.DeleteExpiredSessions(ctx, 2000)
	if err != nil {
		t.Fatalf("DeleteExpiredSessions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 deleted session, got %d", deleted)
	}
	if count, _ := st.CountSessions(ctx); count != 0 {
		t.Fatalf("expected no sessions, got %d", count)
	}
}
