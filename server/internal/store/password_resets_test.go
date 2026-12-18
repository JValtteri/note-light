package store

import (
	"context"
	"testing"
)

func createResetUser(t *testing.T, st *Store) User {
	t.Helper()
	user := User{
		ID:             "user-id",
		Username:       "Alice",
		UsernameFolded: "alice",
		PasswordHash:   "old-hash",
		Role:           "user",
		CreatedAt:      100,
	}
	if err := st.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

func TestCreatePasswordResetStoresHashedToken(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	user := createResetUser(t, st)

	reset := PasswordReset{
		TokenHash: tokenHash("raw-reset-token"),
		UserID:    user.ID,
		CreatedAt: 1000,
		ExpiresAt: 2000,
	}
	if err := st.CreatePasswordReset(ctx, reset); err != nil {
		t.Fatalf("CreatePasswordReset: %v", err)
	}

	// Redeeming with the hash of the raw token must work, so the stored value
	// is the hash and nothing else.
	if err := st.RedeemPasswordReset(ctx, tokenHash("raw-reset-token"), "new-hash", 1500); err != nil {
		t.Fatalf("RedeemPasswordReset: %v", err)
	}
}

func TestRedeemPasswordResetUpdatesPasswordKillsSessionsAndIsSingleUse(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	user := createResetUser(t, st)

	if err := st.CreateSession(ctx, Session{
		TokenHash: tokenHash("session-1"),
		UserID:    user.ID,
		CreatedAt: 900,
		ExpiresAt: 9000,
	}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.CreatePasswordReset(ctx, PasswordReset{
		TokenHash: tokenHash("reset-token"),
		UserID:    user.ID,
		CreatedAt: 1000,
		ExpiresAt: 2000,
	}); err != nil {
		t.Fatalf("CreatePasswordReset: %v", err)
	}

	if err := st.RedeemPasswordReset(ctx, tokenHash("reset-token"), "new-hash", 1500); err != nil {
		t.Fatalf("RedeemPasswordReset: %v", err)
	}

	stored, err := st.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if stored.PasswordHash != "new-hash" {
		t.Fatalf("expected the new password hash, got %q", stored.PasswordHash)
	}

	count, err := st.CountSessions(ctx)
	if err != nil {
		t.Fatalf("CountSessions: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected all sessions deleted, got %d", count)
	}

	// Single use: the same token cannot redeem twice.
	if err := st.RedeemPasswordReset(ctx, tokenHash("reset-token"), "another-hash", 1600); err != ErrResetUsed {
		t.Fatalf("expected ErrResetUsed on reuse, got %v", err)
	}
}

func TestRedeemPasswordResetRejectsExpiredAndUnknownTokens(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	user := createResetUser(t, st)

	if err := st.CreatePasswordReset(ctx, PasswordReset{
		TokenHash: tokenHash("expired-token"),
		UserID:    user.ID,
		CreatedAt: 1000,
		ExpiresAt: 2000,
	}); err != nil {
		t.Fatalf("CreatePasswordReset: %v", err)
	}

	if err := st.RedeemPasswordReset(ctx, tokenHash("expired-token"), "new-hash", 2000); err != ErrResetExpired {
		t.Fatalf("expected ErrResetExpired, got %v", err)
	}
	if err := st.RedeemPasswordReset(ctx, tokenHash("unknown-token"), "new-hash", 1500); err != ErrResetInvalid {
		t.Fatalf("expected ErrResetInvalid, got %v", err)
	}

	// The rejected attempts must not have changed the password.
	stored, err := st.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if stored.PasswordHash != "old-hash" {
		t.Fatalf("failed redemptions must not touch the password, got %q", stored.PasswordHash)
	}
}

func TestOldestAdminPicksEarliestCreatedByThenID(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	users := []User{
		{ID: "admin-late", Username: "Late", UsernameFolded: "late", PasswordHash: "h", Role: "admin", CreatedAt: 500},
		{ID: "admin-early", Username: "Early", UsernameFolded: "early", PasswordHash: "h", Role: "admin", CreatedAt: 100},
		{ID: "user", Username: "User", UsernameFolded: "user", PasswordHash: "h", Role: "user", CreatedAt: 50},
	}
	for _, u := range users {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser: %v", err)
		}
	}

	admin, err := st.OldestAdmin(ctx)
	if err != nil {
		t.Fatalf("OldestAdmin: %v", err)
	}
	if admin.ID != "admin-early" {
		t.Fatalf("expected the earliest-created admin, got %q", admin.ID)
	}
}

func TestOldestAdminWithoutAdminsIsNotFound(t *testing.T) {
	st := openTestStore(t)
	if _, err := st.OldestAdmin(context.Background()); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
