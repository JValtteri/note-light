package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/JValtteri/note-light/server/internal/store"
)

func TestChangePasswordRotatesCurrentAndInvalidatesOthers(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()
	user, err := service.CreateAdmin(ctx, "Admin", "secret")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	current, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession current: %v", err)
	}
	other, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession other: %v", err)
	}

	created, err := service.ChangePassword(ctx, user.ID, current.Token, "secret", "newsecret")
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if created.Token == "" || created.Token == current.Token {
		t.Fatalf("expected rotated token, got %q", created.Token)
	}
	if created.Session.User.ID != user.ID || created.Session.User.Username != "Admin" {
		t.Fatalf("unexpected user: %+v", created.Session.User)
	}

	if _, err := service.LookupSession(ctx, current.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("old current session should be invalid, got %v", err)
	}
	if _, err := service.LookupSession(ctx, other.Token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("other session should be invalid, got %v", err)
	}
	if _, err := service.LookupSession(ctx, created.Token); err != nil {
		t.Fatalf("new session should be valid: %v", err)
	}

	count, err := st.CountSessions(ctx)
	if err != nil {
		t.Fatalf("CountSessions: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected only rotated session, got %d", count)
	}

	// old password no longer works; new one does
	if _, err := service.Login(ctx, "Admin", "secret", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password should fail, got %v", err)
	}
	if _, err := service.Login(ctx, "Admin", "newsecret", ""); err != nil {
		t.Fatalf("new password should work: %v", err)
	}
}

func TestChangePasswordRejectsWrongCurrentPassword(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()
	user, err := service.CreateAdmin(ctx, "Admin", "secret")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	current, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if _, err := service.ChangePassword(ctx, user.ID, current.Token, "wrong", "newsecret"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	// session remains usable and password unchanged
	if _, err := service.LookupSession(ctx, current.Token); err != nil {
		t.Fatalf("session should remain valid: %v", err)
	}
	row, err := st.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	ok, err := VerifyPassword("secret", row.PasswordHash)
	if err != nil || !ok {
		t.Fatalf("password should be unchanged, ok=%v err=%v", ok, err)
	}
}

func TestChangePasswordValidatesNewPassword(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	user, err := service.CreateAdmin(ctx, "Admin", "secret")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	current, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	_, err = service.ChangePassword(ctx, user.ID, current.Token, "secret", "abc")
	var v *ValidationError
	if !errors.As(err, &v) || v.Field != "password" {
		t.Fatalf("expected password validation error, got %v", err)
	}
}

func TestDeleteOwnAccountRequiresCurrentPasswordAndCascades(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()
	user, err := service.CreateAdmin(ctx, "Admin", "secret")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	other, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	_ = other
	if err := st.CreateNote(ctx, store.Note{ID: "C1-u", UserID: user.ID, Text: "hi", CreatedAt: 1, ModifiedAt: 1, Revision: 1}); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	if err := service.DeleteOwnAccount(ctx, user.ID, "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
	if _, err := st.GetUserByID(ctx, user.ID); err != nil {
		t.Fatalf("user should remain after wrong password: %v", err)
	}

	if err := service.DeleteOwnAccount(ctx, user.ID, "secret"); err != nil {
		t.Fatalf("DeleteOwnAccount: %v", err)
	}
	if _, err := st.GetUserByID(ctx, user.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected user deleted, got %v", err)
	}
	notes, err := st.ListNotes(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(notes) != 0 {
		t.Fatalf("expected cascaded notes deleted, got %d", len(notes))
	}
	count, err := st.CountSessions(ctx)
	if err != nil {
		t.Fatalf("CountSessions: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected sessions deleted, got %d", count)
	}
}
