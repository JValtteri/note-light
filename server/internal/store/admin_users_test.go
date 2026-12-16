package store

import (
	"context"
	"testing"
)

func TestListUsersIncludesCountsAndLastLogin(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	admin := User{ID: "admin-id", Username: "Admin", UsernameFolded: "admin", PasswordHash: "h", Role: "admin", CreatedAt: 10}
	if err := st.CreateUser(ctx, admin); err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	member := User{ID: "member-id", Username: "Member", UsernameFolded: "member", PasswordHash: "h", Role: "user", CreatedAt: 20}
	if err := st.CreateUser(ctx, member); err != nil {
		t.Fatalf("CreateUser member: %v", err)
	}
	if err := st.SetLastLogin(ctx, admin.ID, 99); err != nil {
		t.Fatalf("SetLastLogin: %v", err)
	}
	if err := st.CreateNote(ctx, Note{ID: "C1-admin-id", UserID: admin.ID, Text: "hello", CreatedAt: 1, ModifiedAt: 2, Revision: 1}); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if err := st.CreateNote(ctx, Note{ID: "C2-admin-id", UserID: admin.ID, Text: "two", CreatedAt: 2, ModifiedAt: 3, Revision: 1}); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if err := st.CreateInvite(ctx, Invite{ID: "i1", TokenHash: tokenHash("a"), CreatedBy: admin.ID, CreatedAt: 1, ExpiresAt: 500}); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	if err := st.CreateInvite(ctx, Invite{ID: "i2", TokenHash: tokenHash("b"), CreatedBy: admin.ID, CreatedAt: 2, ExpiresAt: 50}); err != nil {
		t.Fatalf("CreateInvite expired: %v", err)
	}
	if err := st.CreateInvite(ctx, Invite{ID: "i3", TokenHash: tokenHash("c"), CreatedBy: admin.ID, CreatedAt: 3, ExpiresAt: 500, UsedAt: ptrInt64(10)}); err != nil {
		t.Fatalf("CreateInvite used: %v", err)
	}

	users, err := st.ListUsers(ctx, 100)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
	if users[0].Username != "Admin" || users[0].NoteCount != 2 || users[0].PendingInviteCount != 1 {
		t.Fatalf("unexpected admin row: %+v", users[0])
	}
	if users[0].LastLoginAt == nil || *users[0].LastLoginAt != 99 {
		t.Fatalf("expected admin last login 99, got %+v", users[0].LastLoginAt)
	}
	if users[1].Username != "Member" || users[1].NoteCount != 0 || users[1].PendingInviteCount != 0 {
		t.Fatalf("unexpected member row: %+v", users[1])
	}
	if users[1].LastLoginAt != nil {
		t.Fatalf("expected no last login for member, got %d", *users[1].LastLoginAt)
	}
}

func TestDeleteUserCascadesAndReturnsNotFound(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	admin := User{ID: "admin-id", Username: "Admin", UsernameFolded: "admin", PasswordHash: "h", Role: "admin", CreatedAt: 10}
	member := User{ID: "member-id", Username: "Member", UsernameFolded: "member", PasswordHash: "h", Role: "user", CreatedAt: 20}
	if err := st.CreateUser(ctx, admin); err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	if err := st.CreateUser(ctx, member); err != nil {
		t.Fatalf("CreateUser member: %v", err)
	}
	if err := st.CreateNote(ctx, Note{ID: "C1-member-id", UserID: member.ID, Text: "hello", CreatedAt: 1, ModifiedAt: 2, Revision: 1}); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if err := st.CreateSession(ctx, Session{TokenHash: []byte{9}, UserID: member.ID, CreatedAt: 1, ExpiresAt: 9999}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := st.CreateInvite(ctx, Invite{ID: "i1", TokenHash: tokenHash("a"), CreatedBy: member.ID, CreatedAt: 1, ExpiresAt: 500}); err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}

	if err := st.DeleteUser(ctx, member.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := st.GetUserByID(ctx, member.ID); err != ErrNotFound {
		t.Fatalf("expected deleted user not found, got %v", err)
	}
	if notes, err := st.ListNotes(ctx, member.ID); err != nil || len(notes) != 0 {
		t.Fatalf("expected no notes, got %v len=%d", err, len(notes))
	}
	if count, err := st.CountSessions(ctx); err != nil || count != 0 {
		t.Fatalf("expected no sessions, got %d err=%v", count, err)
	}
	pending, err := st.ListPendingInvites(ctx, 100)
	if err != nil {
		t.Fatalf("ListPendingInvites: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected member-created invite to be deleted, got %d", len(pending))
	}

	if err := st.DeleteUser(ctx, "missing"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func ptrInt64(v int64) *int64 { return &v }
