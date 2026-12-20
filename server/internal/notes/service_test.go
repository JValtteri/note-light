package notes_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/notes"
	"github.com/JValtteri/note-light/server/internal/store"
)

const (
	createdAt = int64(1765791234567)
	nowMillis = int64(1765791239999)
)

func testService(t *testing.T, maxTextBytes int64) (*notes.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "note-light.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	ctx := context.Background()
	for _, id := range []string{"user-a", "user-b"} {
		user := store.User{
			ID:             id,
			Username:       id,
			UsernameFolded: id,
			PasswordHash:   "hash",
			Role:           "user",
			CreatedAt:      1,
		}
		if err := st.CreateUser(ctx, user); err != nil {
			t.Fatalf("CreateUser %s: %v", id, err)
		}
	}

	service := notes.NewService(st, notes.Config{
		MaxTextBytes: maxTextBytes,
		Now:          func() time.Time { return time.UnixMilli(nowMillis) },
	})
	return service, st
}

func TestCreateAssignsIDFromCreatedAtAndBumpsCollisions(t *testing.T) {
	service, _ := testService(t, 1024)
	ctx := context.Background()

	first, err := service.Create(ctx, "user-a", "first", createdAt, nil)
	if err != nil {
		t.Fatalf("Create first: %v", err)
	}
	if first.ID != "C1765791234567-user-a" {
		t.Fatalf("expected ID C1765791234567-user-a, got %q", first.ID)
	}
	if first.Revision != 1 || first.ModifiedAt != nowMillis || first.CreatedAt != createdAt {
		t.Fatalf("unexpected created note: %+v", first)
	}

	second, err := service.Create(ctx, "user-a", "second", createdAt, nil)
	if err != nil {
		t.Fatalf("Create second: %v", err)
	}
	if second.ID != "C1765791234568-user-a" {
		t.Fatalf("expected collision bump to C1765791234568-user-a, got %q", second.ID)
	}
	if second.CreatedAt != createdAt {
		t.Fatalf("collision bump must not change created_at, got %d", second.CreatedAt)
	}

	// Another user's ID does not collide because the ID embeds the user.
	other, err := service.Create(ctx, "user-b", "other", createdAt, nil)
	if err != nil {
		t.Fatalf("Create other user: %v", err)
	}
	if other.ID != "C1765791234567-user-b" {
		t.Fatalf("expected first ID for another user, got %q", other.ID)
	}
}

func TestOwnerScopedCRUDAndRevisionCAS(t *testing.T) {
	service, _ := testService(t, 1024)
	ctx := context.Background()

	created, err := service.Create(ctx, "user-a", "hello", createdAt, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := service.Get(ctx, "user-b", created.ID); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("expected another user's Get to be not found, got %v", err)
	}
	if _, err := service.Update(ctx, "user-b", created.ID, "hacked", 1, nil); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("expected another user's Update to be not found, got %v", err)
	}
	if err := service.Delete(ctx, "user-b", created.ID); err != nil {
		t.Fatalf("Delete by another owner should be a no-op: %v", err)
	}
	if got, err := service.Get(ctx, "user-a", created.ID); err != nil || got.Text != "hello" {
		t.Fatalf("owner's note must survive another owner's delete: %+v, %v", got, err)
	}
	if listed, err := service.List(ctx, "user-b"); err != nil || len(listed) != 0 {
		t.Fatalf("expected no notes for other user, got %v, %v", listed, err)
	}

	updated, err := service.Update(ctx, "user-a", created.ID, "hello again", 1, nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Text != "hello again" || updated.Revision != 2 || updated.ModifiedAt != nowMillis {
		t.Fatalf("unexpected update result: %+v", updated)
	}

	_, err = service.Update(ctx, "user-a", created.ID, "stale", 1, nil)
	var conflict *notes.RevisionConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected a revision conflict, got %v", err)
	}
	if conflict.Current.Revision != 2 || conflict.Current.Text != "hello again" {
		t.Fatalf("409 must carry the current server note, got %+v", conflict.Current)
	}

	if _, err := service.Update(ctx, "user-a", "Cmissing-user-a", "text", 1, nil); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("expected update of a missing note to be not found, got %v", err)
	}
}

func TestCreateValidatesTimestampAndTextSize(t *testing.T) {
	service, _ := testService(t, 4)
	ctx := context.Background()

	for name, timestamp := range map[string]int64{
		"zero":       0,
		"negative":   -1,
		"far future": nowMillis + int64(48*time.Hour/time.Millisecond),
	} {
		if _, err := service.Create(ctx, "user-a", "ok", timestamp, nil); !errors.Is(err, notes.ErrInvalidTimestamp) {
			t.Fatalf("%s: expected ErrInvalidTimestamp, got %v", name, err)
		}
	}

	if _, err := service.Create(ctx, "user-a", "toolong", createdAt, nil); !errors.Is(err, notes.ErrTextTooLarge) {
		t.Fatalf("expected ErrTextTooLarge, got %v", err)
	}
}

func TestDeleteIsIdempotent(t *testing.T) {
	service, _ := testService(t, 1024)
	ctx := context.Background()

	created, err := service.Create(ctx, "user-a", "hello", createdAt, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := service.Delete(ctx, "user-a", created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := service.Delete(ctx, "user-a", created.ID); err != nil {
		t.Fatalf("repeated Delete should be idempotent: %v", err)
	}
	if _, err := service.Get(ctx, "user-a", created.ID); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("expected deleted note to be gone, got %v", err)
	}
}

func TestShareTriStateLifecycle(t *testing.T) {
	service, _ := testService(t, 4096)
	ctx := context.Background()

	created, err := service.Create(ctx, "user-a", "hello", createdAt, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Shared || created.ShareToken != nil {
		t.Fatalf("new note should not be shared: %+v", created)
	}

	// share omitted -> unchanged
	updated, err := service.Update(ctx, "user-a", created.ID, "hello", 1, nil)
	if err != nil {
		t.Fatalf("Update omitted share: %v", err)
	}
	if updated.Shared || updated.ShareToken != nil || updated.Revision != 2 {
		t.Fatalf("omitted share should be unchanged: %+v", updated)
	}

	// share true mints token
	shared, err := service.Update(ctx, "user-a", created.ID, "hello", 2, boolPtr(true))
	if err != nil {
		t.Fatalf("Update share true: %v", err)
	}
	if !shared.Shared || shared.ShareToken == nil || *shared.ShareToken == "" {
		t.Fatalf("expected token: %+v", shared)
	}
	firstToken := *shared.ShareToken

	// share true when already shared keeps token
	kept, err := service.Update(ctx, "user-a", created.ID, "hello again", 3, boolPtr(true))
	if err != nil {
		t.Fatalf("Update share true again: %v", err)
	}
	if kept.ShareToken == nil || *kept.ShareToken != firstToken {
		t.Fatalf("expected same token, got %+v (first %s)", kept, firstToken)
	}

	// share false revokes
	revoked, err := service.Update(ctx, "user-a", created.ID, "hello again", 4, boolPtr(false))
	if err != nil {
		t.Fatalf("Update share false: %v", err)
	}
	if revoked.Shared || revoked.ShareToken != nil {
		t.Fatalf("expected unshared: %+v", revoked)
	}
	if _, err := service.PublicNote(ctx, firstToken); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("revoked token should be dead, got %v", err)
	}

	// re-share mints a new token; old stays dead
	reshared, err := service.Update(ctx, "user-a", created.ID, "hello again", 5, boolPtr(true))
	if err != nil {
		t.Fatalf("Update reshare: %v", err)
	}
	if reshared.ShareToken == nil || *reshared.ShareToken == firstToken {
		t.Fatalf("expected new token, got %+v (old %s)", reshared, firstToken)
	}
	if _, err := service.PublicNote(ctx, firstToken); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("old token should stay dead, got %v", err)
	}
	pub, err := service.PublicNote(ctx, *reshared.ShareToken)
	if err != nil || pub.Text != "hello again" {
		t.Fatalf("new token should resolve: %+v %v", pub, err)
	}
}
