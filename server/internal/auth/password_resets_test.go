package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/store"
)

// registerResetUser creates a regular user through the public invite flow and
// returns the raw session token from the registration login. Invites need an
// existing creator, so an admin is created first.
func registerResetUser(t *testing.T, service *Service) (User, string) {
	t.Helper()
	ctx := context.Background()

	admin, err := service.CreateAdmin(ctx, "creator", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	invite, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}
	created, err := service.Register(ctx, invite.Token, "resetuser", "oldpassword")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	return created.Session.User, created.Token
}

func TestMintPasswordResetExpiresAfterOneHour(t *testing.T) {
	service, _, clock := newTestService(t)
	ctx := context.Background()

	user, _ := registerResetUser(t, service)
	created, err := service.MintPasswordReset(ctx, user.ID)
	if err != nil {
		t.Fatalf("MintPasswordReset: %v", err)
	}
	if len(created.Token) != 43 {
		t.Fatalf("expected a 43 character token, got %d", len(created.Token))
	}
	if want := clock.Now().Add(time.Hour).UnixMilli(); created.ExpiresAt != want {
		t.Fatalf("expected expiry %d, got %d", want, created.ExpiresAt)
	}
}

func TestRedeemPasswordResetUpdatesPasswordKillsSessionsAndIsSingleUse(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	user, sessionToken := registerResetUser(t, service)

	count, err := st.CountSessions(ctx)
	if err != nil {
		t.Fatalf("CountSessions: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one session before the reset, got %d", count)
	}

	created, err := service.MintPasswordReset(ctx, user.ID)
	if err != nil {
		t.Fatalf("MintPasswordReset: %v", err)
	}

	if err := service.RedeemPasswordReset(ctx, created.Token, "newpassword"); err != nil {
		t.Fatalf("RedeemPasswordReset: %v", err)
	}

	// The reset must not have signed the user in: its session is gone.
	count, err = st.CountSessions(ctx)
	if err != nil {
		t.Fatalf("CountSessions: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected all sessions deleted, got %d", count)
	}
	if _, err := service.LookupSession(ctx, sessionToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("expected the old session to be invalid, got %v", err)
	}

	// The new password works, the old one does not.
	if _, err := service.Login(ctx, "resetuser", "oldpassword", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected the old password to fail, got %v", err)
	}
	if _, err := service.Login(ctx, "resetuser", "newpassword", ""); err != nil {
		t.Fatalf("expected the new password to work, got %v", err)
	}

	// Single use: the same token cannot redeem twice.
	if err := service.RedeemPasswordReset(ctx, created.Token, "anotherpassword"); !errors.Is(err, ErrResetUsed) {
		t.Fatalf("expected ErrResetUsed on reuse, got %v", err)
	}
}

func TestRedeemPasswordResetRejectsUnknownAndExpiredTokens(t *testing.T) {
	service, _, clock := newTestService(t)
	ctx := context.Background()

	user, _ := registerResetUser(t, service)

	if err := service.RedeemPasswordReset(ctx, "unknown-token", "newpassword"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("expected ErrResetInvalid, got %v", err)
	}

	created, err := service.MintPasswordReset(ctx, user.ID)
	if err != nil {
		t.Fatalf("MintPasswordReset: %v", err)
	}

	clock.Advance(2 * time.Hour)
	if err := service.RedeemPasswordReset(ctx, created.Token, "newpassword"); !errors.Is(err, ErrResetExpired) {
		t.Fatalf("expected ErrResetExpired, got %v", err)
	}
}

func TestRedeemPasswordResetInvalidPasswordLeavesTokenUsable(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	user, _ := registerResetUser(t, service)

	created, err := service.MintPasswordReset(ctx, user.ID)
	if err != nil {
		t.Fatalf("MintPasswordReset: %v", err)
	}

	// A password that fails validation must not consume the token.
	redeemErr := service.RedeemPasswordReset(ctx, created.Token, "x")
	if redeemErr == nil {
		t.Fatal("expected a validation error for a too-short password")
	}
	var validation *ValidationError
	if !errors.As(redeemErr, &validation) || validation.Field != "password" {
		t.Fatalf("expected a password ValidationError, got %v", redeemErr)
	}

	count, err := st.CountSessions(ctx)
	if err != nil {
		t.Fatalf("CountSessions: %v", err)
	}
	if count != 1 {
		t.Fatalf("a failed validation must not touch sessions, got %d", count)
	}

	// The token is still usable with a valid password.
	if err := service.RedeemPasswordReset(ctx, created.Token, "validpassword"); err != nil {
		t.Fatalf("expected the token to stay usable, got %v", err)
	}
}

func TestMintAdminRecoveryResetTargetsOldestAdmin(t *testing.T) {
	service, st, clock := newTestService(t)
	ctx := context.Background()

	// No admin exists yet: the recovery rule must fall back to normal startup.
	created, err := service.MintAdminRecoveryReset(ctx)
	if err != nil {
		t.Fatalf("MintAdminRecoveryReset: %v", err)
	}
	if created != nil {
		t.Fatal("expected no reset when no admin exists")
	}

	if _, err := service.CreateAdmin(ctx, "first-admin", "password"); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	// CreateAdmin refuses a second admin, so insert the later one directly
	// with a newer CreatedAt to make the oldest-admin ordering deterministic.
	second := store.User{
		ID:             "second-admin",
		Username:       "SecondAdmin",
		UsernameFolded: "secondadmin",
		PasswordHash:   "hash",
		Role:           RoleAdmin,
		CreatedAt:      clock.Now().Add(time.Hour).UnixMilli(),
	}
	if err := st.CreateUser(ctx, second); err != nil {
		t.Fatalf("store.CreateUser: %v", err)
	}

	created, err = service.MintAdminRecoveryReset(ctx)
	if err != nil {
		t.Fatalf("MintAdminRecoveryReset: %v", err)
	}
	if created == nil {
		t.Fatal("expected a reset for the oldest admin")
	}

	// The reset belongs to the oldest admin: redeeming it lets that admin sign
	// in with the new password only.
	if err := service.RedeemPasswordReset(ctx, created.Token, "recovered"); err != nil {
		t.Fatalf("RedeemPasswordReset: %v", err)
	}
	if _, err := service.Login(ctx, "first-admin", "recovered", ""); err != nil {
		t.Fatalf("expected the oldest admin to sign in with the new password, got %v", err)
	}
	if _, err := service.Login(ctx, "first-admin", "password", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected the old admin password to fail, got %v", err)
	}
}
