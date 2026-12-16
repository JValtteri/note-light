package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/store"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time          { return c.now }
func (c *testClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newTestService(t *testing.T) (*Service, *store.Store, *testClock) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "note-light.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	clock := &testClock{now: time.UnixMilli(1_700_000_000_000)}
	service := NewService(st, Config{
		MinUsernameLength: 3,
		MaxUsernameLength: 32,
		MinPasswordLength: 4,
		MaxPasswordLength: 120,
		Hash: HashParams{Memory: 8 * 1024, Iterations: 1, Parallelism: 1},
		SessionMaxAge:     30 * 24 * time.Hour,
		Now:               clock.Now,
	})
	return service, st, clock
}

func TestSetupTokenForStartup(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	token, err := SetupTokenForStartup(ctx, st)
	if err != nil {
		t.Fatalf("SetupTokenForStartup: %v", err)
	}
	if token == nil {
		t.Fatal("expected a token when no admin exists")
	}
	if len(token.Token()) != 43 {
		t.Fatalf("expected 43 character token, got %d", len(token.Token()))
	}

	if _, err := service.CreateAdmin(ctx, "admin", "password"); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	token, err = SetupTokenForStartup(ctx, st)
	if err != nil {
		t.Fatalf("SetupTokenForStartup with admin: %v", err)
	}
	if token != nil {
		t.Fatal("expected no token when an admin exists")
	}
}

func TestSetupSingleUse(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()

	setup, err := NewSetupToken()
	if err != nil {
		t.Fatalf("NewSetupToken: %v", err)
	}

	created, err := service.Setup(ctx, setup, setup.Token(), "admin", "password")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if created.Session.User.Role != RoleAdmin {
		t.Fatalf("expected admin role, got %q", created.Session.User.Role)
	}
	if created.Token == "" || created.Session.ExpiresAt == 0 {
		t.Fatal("expected session token and expiry")
	}
	if !setup.Consumed() {
		t.Fatal("expected setup token to be consumed")
	}

	if _, err := service.Setup(ctx, setup, setup.Token(), "second", "password"); !errors.Is(err, ErrSetupTokenInvalid) {
		t.Fatalf("expected ErrSetupTokenInvalid on reuse, got %v", err)
	}
}

func TestSetupUsernameCollisionDoesNotConsumeToken(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	existing := store.User{
		ID:             "existing",
		Username:       "Alice",
		UsernameFolded: "alice",
		PasswordHash:   "hash",
		Role:           RoleUser,
		CreatedAt:      1,
	}
	if err := st.CreateUser(ctx, existing); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	setup, err := NewSetupToken()
	if err != nil {
		t.Fatalf("NewSetupToken: %v", err)
	}

	_, err = service.Setup(ctx, setup, setup.Token(), "alice", "password")
	if !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
	if setup.Consumed() {
		t.Fatal("collision must not consume the setup token")
	}
	if !setup.Valid(setup.Token()) {
		t.Fatal("setup token must remain valid after collision")
	}

	// The same link works with a different username.
	created, err := service.Setup(ctx, setup, setup.Token(), "admin", "password")
	if err != nil {
		t.Fatalf("Setup after collision: %v", err)
	}
	if created.Session.User.Username != "admin" {
		t.Fatalf("expected admin user, got %q", created.Session.User.Username)
	}
}

func TestSetupRefusedWhenAdminExists(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()

	if _, err := service.CreateAdmin(ctx, "admin", "password"); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	setup, err := NewSetupToken()
	if err != nil {
		t.Fatalf("NewSetupToken: %v", err)
	}
	_, err = service.Setup(ctx, setup, setup.Token(), "other", "password")
	if !errors.Is(err, ErrAdminExists) {
		t.Fatalf("expected ErrAdminExists, got %v", err)
	}
	if setup.Consumed() {
		t.Fatal("token should not be consumed when setup is unavailable")
	}
}

func TestSessionTokenIsStoredHashed(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	user, err := service.CreateAdmin(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	created, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if len(created.Token) != 43 {
		t.Fatalf("expected 43 character session token, got %d", len(created.Token))
	}

	wantHash := sha256.Sum256([]byte(created.Token))
	if _, err := st.GetSessionUser(ctx, wantHash[:]); err != nil {
		t.Fatalf("expected session stored under sha256 hash: %v", err)
	}
	if _, err := st.GetSessionUser(ctx, []byte(created.Token)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("raw token must not be stored, got %v", err)
	}
}

func TestSessionLookupAndExpiry(t *testing.T) {
	service, st, clock := newTestService(t)
	ctx := context.Background()

	user, err := service.CreateAdmin(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	created, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	session, err := service.LookupSession(ctx, created.Token)
	if err != nil {
		t.Fatalf("LookupSession: %v", err)
	}
	if session.User.ID != user.ID {
		t.Fatalf("expected user %q, got %q", user.ID, session.User.ID)
	}
	if session.ExpiresAt != clock.now.Add(30*24*time.Hour).UnixMilli() {
		t.Fatalf("unexpected expiry %d", session.ExpiresAt)
	}

	clock.Advance(31 * 24 * time.Hour)
	if _, err := service.LookupSession(ctx, created.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("expected expired session to be invalid, got %v", err)
	}
	if count, _ := st.CountSessions(ctx); count != 0 {
		t.Fatalf("expected expired session to be deleted, got %d rows", count)
	}
}

func TestLookupSessionRejectsUnknownAndEmpty(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()

	if _, err := service.LookupSession(ctx, ""); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("expected ErrSessionInvalid for empty token, got %v", err)
	}
	if _, err := service.LookupSession(ctx, "unknown-token"); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("expected ErrSessionInvalid for unknown token, got %v", err)
	}
}

func TestPruneExpiredSessions(t *testing.T) {
	service, st, clock := newTestService(t)
	ctx := context.Background()

	user, err := service.CreateAdmin(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	if _, err := service.CreateSession(ctx, user.ID); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	clock.Advance(31 * 24 * time.Hour)

	removed, err := service.PruneExpiredSessions(ctx)
	if err != nil {
		t.Fatalf("PruneExpiredSessions: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 pruned session, got %d", removed)
	}
	if count, _ := st.CountSessions(ctx); count != 0 {
		t.Fatalf("expected no sessions, got %d", count)
	}
}
