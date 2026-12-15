package store

import (
	"context"
	"crypto/sha256"
	"testing"
)

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func createInviteAdmin(t *testing.T, st *Store) User {
	t.Helper()
	admin := User{
		ID:             "admin-id",
		Username:       "Admin",
		UsernameFolded: "admin",
		PasswordHash:   "hash",
		Role:           "admin",
		CreatedAt:      1,
	}
	if err := st.CreateUser(context.Background(), admin); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	return admin
}

func TestInviteCreateListAndRevoke(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	admin := createInviteAdmin(t, st)

	invite := Invite{
		ID:        "invite-1",
		TokenHash: tokenHash("raw-token"),
		CreatedBy: admin.ID,
		CreatedAt: 1000,
		ExpiresAt: 2000,
	}
	if err := st.CreateInvite(ctx, invite); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	pending, err := st.ListPendingInvites(ctx, 1500)
	if err != nil {
		t.Fatalf("ListPendingInvites: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending invite, got %d", len(pending))
	}
	got := pending[0]
	if got.ID != invite.ID || got.CreatedAt != invite.CreatedAt || got.ExpiresAt != invite.ExpiresAt {
		t.Fatalf("unexpected invite metadata: %+v", got)
	}
	if got.CreatedByUsername != admin.Username {
		t.Fatalf("expected creator username %q, got %q", admin.Username, got.CreatedByUsername)
	}
	if len(got.TokenHash) != 0 {
		t.Fatal("list must not expose the token hash")
	}

	// Expired invites are not pending.
	if pending, err := st.ListPendingInvites(ctx, 2000); err != nil || len(pending) != 0 {
		t.Fatalf("expected no pending invites at expiry, got %d (%v)", len(pending), err)
	}

	if err := st.DeleteInvite(ctx, invite.ID); err != nil {
		t.Fatalf("DeleteInvite: %v", err)
	}
	if err := st.DeleteInvite(ctx, invite.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
}

func TestRedeemInviteCreatesUserAndConsumesInvite(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	admin := createInviteAdmin(t, st)

	invite := Invite{
		ID:        "invite-1",
		TokenHash: tokenHash("raw-token"),
		CreatedBy: admin.ID,
		CreatedAt: 1000,
		ExpiresAt: 2000,
	}
	if err := st.CreateInvite(ctx, invite); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	user := User{
		ID:             "user-id",
		Username:       "Alice",
		UsernameFolded: "alice",
		PasswordHash:   "hash",
		Role:           "user",
		CreatedAt:      1500,
	}
	if err := st.RedeemInvite(ctx, invite.TokenHash, user, 1500); err != nil {
		t.Fatalf("RedeemInvite: %v", err)
	}

	stored, err := st.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if stored.Username != "Alice" || stored.Role != "user" {
		t.Fatalf("unexpected stored user: %+v", stored)
	}

	if err := st.RedeemInvite(ctx, invite.TokenHash, User{
		ID:             "second",
		Username:       "Bob",
		UsernameFolded: "bob",
		PasswordHash:   "hash",
		Role:           "user",
		CreatedAt:      1600,
	}, 1600); err != ErrInviteUsed {
		t.Fatalf("expected ErrInviteUsed on reuse, got %v", err)
	}
}

func TestRedeemInviteRejectsExpiredUnknownAndConsumesNothing(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	admin := createInviteAdmin(t, st)

	expired := Invite{
		ID:        "expired",
		TokenHash: tokenHash("expired-token"),
		CreatedBy: admin.ID,
		CreatedAt: 1000,
		ExpiresAt: 2000,
	}
	if err := st.CreateInvite(ctx, expired); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	candidate := User{
		ID:             "user-id",
		Username:       "Alice",
		UsernameFolded: "alice",
		PasswordHash:   "hash",
		Role:           "user",
		CreatedAt:      2000,
	}
	if err := st.RedeemInvite(ctx, expired.TokenHash, candidate, 2000); err != ErrInviteExpired {
		t.Fatalf("expected ErrInviteExpired, got %v", err)
	}
	if _, err := st.GetUserByID(ctx, candidate.ID); err != ErrNotFound {
		t.Fatalf("expired redemption must not create the user, got %v", err)
	}

	if err := st.RedeemInvite(ctx, tokenHash("unknown"), candidate, 1500); err != ErrInviteInvalid {
		t.Fatalf("expected ErrInviteInvalid, got %v", err)
	}

	revocable := Invite{
		ID:        "revoked",
		TokenHash: tokenHash("revoked-token"),
		CreatedBy: admin.ID,
		CreatedAt: 1000,
		ExpiresAt: 9000,
	}
	if err := st.CreateInvite(ctx, revocable); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	if err := st.DeleteInvite(ctx, revocable.ID); err != nil {
		t.Fatalf("DeleteInvite: %v", err)
	}
	if err := st.RedeemInvite(ctx, revocable.TokenHash, candidate, 1500); err != ErrInviteInvalid {
		t.Fatalf("expected revoked invite to be invalid, got %v", err)
	}
}

func TestRedeemInviteUsernameCollisionLeavesInviteUnused(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	admin := createInviteAdmin(t, st)

	existing := User{
		ID:             "existing",
		Username:       "Alice",
		UsernameFolded: "alice",
		PasswordHash:   "hash",
		Role:           "user",
		CreatedAt:      1,
	}
	if err := st.CreateUser(ctx, existing); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	invite := Invite{
		ID:        "invite-1",
		TokenHash: tokenHash("raw-token"),
		CreatedBy: admin.ID,
		CreatedAt: 1000,
		ExpiresAt: 9000,
	}
	if err := st.CreateInvite(ctx, invite); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	collision := User{
		ID:             "collision",
		Username:       "alice",
		UsernameFolded: "alice",
		PasswordHash:   "hash",
		Role:           "user",
		CreatedAt:      1500,
	}
	if err := st.RedeemInvite(ctx, invite.TokenHash, collision, 1500); err != ErrUsernameTaken {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}

	// The failed transaction must not consume the invite.
	if err := st.RedeemInvite(ctx, invite.TokenHash, User{
		ID:             "new-user",
		Username:       "Bob",
		UsernameFolded: "bob",
		PasswordHash:   "hash",
		Role:           "user",
		CreatedAt:      1600,
	}, 1600); err != nil {
		t.Fatalf("expected invite to remain usable after collision, got %v", err)
	}
}
