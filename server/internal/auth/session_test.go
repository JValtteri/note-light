package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/store"
)

func TestLoginRotatesSession(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	user, err := service.CreateAdmin(ctx, "Admin", "secret")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	previous, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	// Login is case-insensitive on the username.
	created, err := service.Login(ctx, "aDmIn", "secret", previous.Token)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if created.Token == previous.Token {
		t.Fatal("login must rotate the session token")
	}
	if len(created.Token) != 43 {
		t.Fatalf("expected 43 character token, got %d", len(created.Token))
	}
	if created.Session.User.ID != user.ID || created.Session.User.Username != "Admin" {
		t.Fatalf("unexpected session user: %+v", created.Session.User)
	}

	if _, err := service.LookupSession(ctx, previous.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("old token must stop working, got %v", err)
	}
	resumed, err := service.LookupSession(ctx, created.Token)
	if err != nil {
		t.Fatalf("LookupSession new token: %v", err)
	}
	if resumed.User.ID != user.ID {
		t.Fatalf("expected user %q, got %q", user.ID, resumed.User.ID)
	}

	count, err := st.CountSessions(ctx)
	if err != nil {
		t.Fatalf("CountSessions: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly the rotated session, got %d", count)
	}
}

func TestLoginRejectsBadCredentialsGenerically(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()

	if _, err := service.CreateAdmin(ctx, "admin", "secret"); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	for _, tc := range []struct {
		name     string
		username string
		password string
	}{
		{name: "wrong password", username: "admin", password: "wrong"},
		{name: "unknown user", username: "nobody", password: "secret"},
		{name: "empty", username: "", password: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := service.Login(ctx, tc.username, tc.password, ""); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("expected ErrInvalidCredentials, got %v", err)
			}
		})
	}
}

func TestLoginPrunesExpiredSessions(t *testing.T) {
	service, st, clock := newTestService(t)
	ctx := context.Background()

	user, err := service.CreateAdmin(ctx, "admin", "secret")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	expired := store.Session{
		TokenHash: SessionTokenHash("expired-token"),
		UserID:    user.ID,
		CreatedAt: 1,
		ExpiresAt: clock.now.Add(-time.Hour).UnixMilli(),
	}
	if err := st.CreateSession(ctx, expired); err != nil {
		t.Fatalf("CreateSession expired: %v", err)
	}
	stale, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession stale: %v", err)
	}

	if _, err := service.Login(ctx, "admin", "secret", stale.Token); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if count, _ := st.CountSessions(ctx); count != 1 {
		t.Fatalf("expected expired and rotated sessions pruned, got %d", count)
	}
}

func TestLogoutDeletesSessionAndIsIdempotent(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	user, err := service.CreateAdmin(ctx, "admin", "secret")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	created, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if err := service.Logout(ctx, created.Token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := service.LookupSession(ctx, created.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("expected logged out token to be invalid, got %v", err)
	}
	if count, _ := st.CountSessions(ctx); count != 0 {
		t.Fatalf("expected no sessions, got %d", count)
	}

	// Repeated and empty logout calls are no-ops.
	if err := service.Logout(ctx, created.Token); err != nil {
		t.Fatalf("second Logout: %v", err)
	}
	if err := service.Logout(ctx, ""); err != nil {
		t.Fatalf("empty Logout: %v", err)
	}
}
