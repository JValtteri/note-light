package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/store"
)

func newAdmin(t *testing.T, service *Service) User {
	t.Helper()
	admin, err := service.CreateAdmin(context.Background(), "Admin", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	return admin
}

func TestMintInviteReturnsRawTokenOnce(t *testing.T) {
	service, _, clock := newTestService(t)
	ctx := context.Background()
	admin := newAdmin(t, service)

	created, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}
	if len(created.Token) != 43 {
		t.Fatalf("expected a 43 character token, got %d", len(created.Token))
	}
	if created.Invite.ID == "" {
		t.Fatal("expected an invite ID for the admin list")
	}
	if created.Invite.CreatedAt != clock.now.UnixMilli() {
		t.Fatalf("unexpected creation time %d", created.Invite.CreatedAt)
	}
	if want := clock.now.Add(7 * 24 * time.Hour).UnixMilli(); created.Invite.ExpiresAt != want {
		t.Fatalf("expected expiry %d, got %d", want, created.Invite.ExpiresAt)
	}

	pending, err := service.ListPendingInvites(ctx)
	if err != nil {
		t.Fatalf("ListPendingInvites: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending invite, got %d", len(pending))
	}
	if pending[0].ID != created.Invite.ID {
		t.Fatalf("expected invite %q, got %q", created.Invite.ID, pending[0].ID)
	}
	if pending[0].CreatedByUsername != admin.Username {
		t.Fatalf("expected creator %q, got %q", admin.Username, pending[0].CreatedByUsername)
	}
}

func TestRegisterRedeemsInviteAndSignsIn(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	admin := newAdmin(t, service)

	created, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}

	registered, err := service.Register(ctx, created.Token, "NewUser", "secret")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if registered.Session.User.Role != RoleUser {
		t.Fatalf("expected role %q, got %q", RoleUser, registered.Session.User.Role)
	}
	if registered.Session.User.Username != "NewUser" {
		t.Fatalf("unexpected username %q", registered.Session.User.Username)
	}
	if registered.Token == "" || registered.Session.ExpiresAt == 0 {
		t.Fatal("expected a session token and expiry")
	}

	session, err := service.LookupSession(ctx, registered.Token)
	if err != nil {
		t.Fatalf("LookupSession: %v", err)
	}
	if session.User.ID != registered.Session.User.ID {
		t.Fatalf("expected user %q, got %q", registered.Session.User.ID, session.User.ID)
	}

	if _, err := service.Register(ctx, created.Token, "Second", "secret"); !errors.Is(err, ErrInviteUsed) {
		t.Fatalf("expected ErrInviteUsed on reuse, got %v", err)
	}

	pending, err := service.ListPendingInvites(ctx)
	if err != nil {
		t.Fatalf("ListPendingInvites: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected no pending invites after redemption, got %d", len(pending))
	}
}

func TestRegisterExpiredInvite(t *testing.T) {
	service, st, clock := newTestService(t)
	ctx := context.Background()
	admin := newAdmin(t, service)

	created, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}
	clock.Advance(7 * 24 * time.Hour)

	if _, err := service.Register(ctx, created.Token, "Late", "secret"); !errors.Is(err, ErrInviteExpired) {
		t.Fatalf("expected ErrInviteExpired, got %v", err)
	}
	if _, err := st.GetUserByFoldedUsername(ctx, "late"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired invite must not create the user, got %v", err)
	}
}

func TestRegisterRevokedInvite(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	admin := newAdmin(t, service)

	created, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}
	if err := service.RevokeInvite(ctx, created.Invite.ID); err != nil {
		t.Fatalf("RevokeInvite: %v", err)
	}
	if _, err := service.Register(ctx, created.Token, "Revoked", "secret"); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("expected ErrInviteInvalid, got %v", err)
	}
	if err := service.RevokeInvite(ctx, created.Invite.ID); !errors.Is(err, ErrInviteNotFound) {
		t.Fatalf("expected ErrInviteNotFound on second revoke, got %v", err)
	}
}

func TestRegisterUsernameCollisionLeavesInviteUnused(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()
	admin := newAdmin(t, service)
	if err := st.CreateUser(ctx, store.User{
		ID:             "existing",
		Username:       "Alice",
		UsernameFolded: "alice",
		PasswordHash:   "hash",
		Role:           RoleUser,
		CreatedAt:      1,
	}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	created, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}
	if _, err := service.Register(ctx, created.Token, "alice", "secret"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}

	if _, err := service.Register(ctx, created.Token, "Bob", "secret"); err != nil {
		t.Fatalf("expected the invite to remain usable after a collision, got %v", err)
	}
}

func TestRegisterValidationDoesNotConsumeInvite(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	admin := newAdmin(t, service)

	created, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}

	var validation *ValidationError
	if _, err := service.Register(ctx, created.Token, "ab", "secret"); !errors.As(err, &validation) {
		t.Fatalf("expected a username validation error, got %v", err)
	}
	if _, err := service.Register(ctx, created.Token, "ValidName", "abc"); !errors.As(err, &validation) {
		t.Fatalf("expected a password validation error, got %v", err)
	}

	if _, err := service.Register(ctx, created.Token, "ValidName", "secret"); err != nil {
		t.Fatalf("validation failures must not consume the invite, got %v", err)
	}
}

func TestListPendingInvitesExcludesRevoked(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	admin := newAdmin(t, service)

	keep, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}
	revoked, err := service.MintInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("MintInvite: %v", err)
	}
	if err := service.RevokeInvite(ctx, revoked.Invite.ID); err != nil {
		t.Fatalf("RevokeInvite: %v", err)
	}

	pending, err := service.ListPendingInvites(ctx)
	if err != nil {
		t.Fatalf("ListPendingInvites: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != keep.Invite.ID {
		t.Fatalf("expected only invite %q, got %+v", keep.Invite.ID, pending)
	}
}
