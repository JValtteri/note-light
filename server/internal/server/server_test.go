package server

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/store"
)

func newRecoveryTestService(t *testing.T) (*auth.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "note-light.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	service := auth.NewService(st, auth.Config{
		MinUsernameLength: 3,
		MaxUsernameLength: 32,
		MinPasswordLength: 4,
		MaxPasswordLength: 120,
		Hash:              auth.HashParams{Memory: 8 * 1024, Iterations: 1, Parallelism: 1},
		SessionMaxAge:     30 * 24 * time.Hour,
	})
	return service, st
}

func TestAdminRecoveryLinkWithoutAdminIsEmpty(t *testing.T) {
	service, _ := newRecoveryTestService(t)

	link, err := adminRecoveryLink(context.Background(), service, "http://localhost:8080")
	if err != nil {
		t.Fatalf("adminRecoveryLink: %v", err)
	}
	if link != "" {
		t.Fatalf("expected no link when no admin exists, got %q", link)
	}
}

func TestAdminRecoveryLinkTargetsOldestAdmin(t *testing.T) {
	service, st := newRecoveryTestService(t)
	ctx := context.Background()

	// The oldest admin is the earliest-created one. CreateAdmin refuses a
	// second admin, so insert the newer one directly with a later CreatedAt.
	if _, err := service.CreateAdmin(ctx, "first-admin", "password"); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	newer := store.User{
		ID:             "newer-admin",
		Username:       "NewerAdmin",
		UsernameFolded: "neweradmin",
		PasswordHash:   "hash",
		Role:           auth.RoleAdmin,
		CreatedAt:      time.Now().Add(time.Hour).UnixMilli(),
	}
	if err := st.CreateUser(ctx, newer); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	link, err := adminRecoveryLink(ctx, service, "http://localhost:8080/")
	if err != nil {
		t.Fatalf("adminRecoveryLink: %v", err)
	}
	if !strings.HasPrefix(link, "http://localhost:8080/reset/") {
		t.Fatalf("expected a reset link, got %q", link)
	}

	// The link works: redeeming it lets the oldest admin sign in with the new
	// password only.
	token := strings.TrimPrefix(link, "http://localhost:8080/reset/")
	if err := service.RedeemPasswordReset(ctx, token, "recovered"); err != nil {
		t.Fatalf("RedeemPasswordReset: %v", err)
	}
	if _, err := service.Login(ctx, "first-admin", "recovered", ""); err != nil {
		t.Fatalf("expected the oldest admin to sign in with the new password, got %v", err)
	}
	if _, err := service.Login(ctx, "first-admin", "password", ""); err == nil {
		t.Fatal("expected the old admin password to fail after recovery")
	}
}
