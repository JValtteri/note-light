package auth

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"

	"github.com/JValtteri/note-light/server/internal/store"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

func TestDeleteLastAdminLogsWarning(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()
	logs := captureLogs(t)

	admin, err := service.CreateAdmin(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	if err := service.DeleteUser(ctx, "actor", admin.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	admins, err := st.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if admins != 0 {
		t.Fatalf("expected 0 admins, got %d", admins)
	}

	out := logs.String()
	if !strings.Contains(out, "last admin deleted") {
		t.Fatalf("expected last-admin delete warning, got logs: %q", out)
	}
	if !strings.Contains(out, "admin") {
		t.Fatalf("expected username in warning, got logs: %q", out)
	}
	if strings.Contains(out, "/setup/") {
		t.Fatalf("must not print setup link mid-run, got logs: %q", out)
	}
}

func TestDeleteNonLastAdminDoesNotLogLastAdminWarning(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()
	logs := captureLogs(t)

	admin1, err := service.CreateAdmin(ctx, "admin1", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	// Create second admin directly.
	if err := st.CreateUser(ctx, store.User{ID: "admin2", Username: "admin2", UsernameFolded: "admin2", PasswordHash: "hash", Role: RoleAdmin, CreatedAt: 1}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if err := service.DeleteUser(ctx, admin1.ID, "admin2"); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	admins, err := st.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if admins != 1 {
		t.Fatalf("expected 1 admin remaining, got %d", admins)
	}
	if strings.Contains(logs.String(), "last admin deleted") {
		t.Fatalf("did not expect last-admin warning, got logs: %q", logs.String())
	}
}

func TestDemoteLastAdminLogsWarning(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()
	logs := captureLogs(t)

	admin, err := service.CreateAdmin(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	user, err := service.ChangeUserRole(ctx, admin.ID, RoleUser)
	if err != nil {
		t.Fatalf("ChangeUserRole: %v", err)
	}
	if user.Role != RoleUser {
		t.Fatalf("expected role user, got %q", user.Role)
	}

	admins, err := st.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if admins != 0 {
		t.Fatalf("expected 0 admins, got %d", admins)
	}

	out := logs.String()
	if !strings.Contains(out, "last admin demoted") {
		t.Fatalf("expected last-admin demotion warning, got logs: %q", out)
	}
	if !strings.Contains(out, "admin") {
		t.Fatalf("expected username in warning, got logs: %q", out)
	}
	if strings.Contains(out, "/setup/") {
		t.Fatalf("must not print setup link mid-run, got logs: %q", out)
	}
}

func TestDemoteNonLastAdminDoesNotLogWarning(t *testing.T) {
	service, st, _ := newTestService(t)
	ctx := context.Background()

	admin, err := service.CreateAdmin(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	if err := st.CreateUser(ctx, store.User{ID: "admin2", Username: "admin2", UsernameFolded: "admin2", PasswordHash: "hash", Role: RoleAdmin, CreatedAt: 1}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	logs := captureLogs(t)

	if _, err := service.ChangeUserRole(ctx, "admin2", RoleUser); err != nil {
		t.Fatalf("ChangeUserRole: %v", err)
	}
	admins, err := st.CountAdmins(ctx)
	if err != nil {
		t.Fatalf("CountAdmins: %v", err)
	}
	if admins != 1 {
		t.Fatalf("expected 1 admin remaining, got %d", admins)
	}
	if strings.Contains(logs.String(), "last admin demoted") {
		t.Fatalf("did not expect last-admin warning, got logs: %q", logs.String())
	}
	_ = admin
}
