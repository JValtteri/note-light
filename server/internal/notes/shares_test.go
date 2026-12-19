package notes_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/JValtteri/note-light/server/internal/notes"
)

func boolPtr(b bool) *bool { return &b }

func assertBase64URLToken(t *testing.T, token *string) string {
	t.Helper()
	if token == nil {
		t.Fatal("expected a share token, got nil")
	}
	if len(*token) != 43 {
		t.Fatalf("expected a 43 character base64url token, got %d characters: %q", len(*token), *token)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	for _, c := range *token {
		if !strings.ContainsRune(alphabet, c) {
			t.Fatalf("token character %q is not base64url: %q", c, *token)
		}
	}
	return *token
}

func TestShareTokenShapeAndUniqueness(t *testing.T) {
	service, _ := testService(t, 1024)
	ctx := context.Background()

	shared, err := service.Create(ctx, "user-a", "shared words", createdAt, boolPtr(true))
	if err != nil {
		t.Fatalf("Create shared: %v", err)
	}
	if !shared.Shared {
		t.Fatal("created note must be shared")
	}
	first := assertBase64URLToken(t, shared.ShareToken)

	other, err := service.Create(ctx, "user-a", "other words", createdAt+1000, boolPtr(true))
	if err != nil {
		t.Fatalf("Create second shared: %v", err)
	}
	second := assertBase64URLToken(t, other.ShareToken)
	if first == second {
		t.Fatalf("two shared notes must not share a token: %q", first)
	}

	// Every token is freshly random, even for the same user at the same time.
	third, err := service.Create(ctx, "user-b", "other user", createdAt, boolPtr(true))
	if err != nil {
		t.Fatalf("Create third shared: %v", err)
	}
	if got := assertBase64URLToken(t, third.ShareToken); got == first || got == second {
		t.Fatal("share tokens must be unique across notes")
	}

	// A plain create stays unshared.
	plain, err := service.Create(ctx, "user-a", "plain words", createdAt, nil)
	if err != nil {
		t.Fatalf("Create plain: %v", err)
	}
	if plain.Shared || plain.ShareToken != nil {
		t.Fatalf("plain create must not share: %+v", plain)
	}
	falsy, err := service.Create(ctx, "user-a", "explicitly unshared", createdAt, boolPtr(false))
	if err != nil {
		t.Fatalf("Create falsy: %v", err)
	}
	if falsy.Shared || falsy.ShareToken != nil {
		t.Fatalf("share:false must not share: %+v", falsy)
	}
}

func TestShareTriStateOnUpdate(t *testing.T) {
	service, _ := testService(t, 1024)
	ctx := context.Background()

	created, err := service.Create(ctx, "user-a", "first", createdAt, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Omitted share leaves the note unshared.
	untouched, err := service.Update(ctx, "user-a", created.ID, "second", 1, nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if untouched.Shared || untouched.ShareToken != nil {
		t.Fatalf("omitted share must not share: %+v", untouched)
	}

	// share:true mints a token.
	shared, err := service.Update(ctx, "user-a", created.ID, "third", 2, boolPtr(true))
	if err != nil {
		t.Fatalf("Update share:true: %v", err)
	}
	first := assertBase64URLToken(t, shared.ShareToken)
	if !shared.Shared {
		t.Fatal("note must be shared after share:true")
	}

	// Saving a shared note again without the flag keeps the token stable.
	stable, err := service.Update(ctx, "user-a", created.ID, "fourth", 3, nil)
	if err != nil {
		t.Fatalf("Update keep: %v", err)
	}
	if stable.ShareToken == nil || *stable.ShareToken != first {
		t.Fatalf("token must stay stable across saves: %+v", stable)
	}

	// Re-sending share:true keeps the same token.
	again, err := service.Update(ctx, "user-a", created.ID, "fifth", 4, boolPtr(true))
	if err != nil {
		t.Fatalf("Update share:true again: %v", err)
	}
	if again.ShareToken == nil || *again.ShareToken != first {
		t.Fatalf("share:true on a shared note must keep its token: %+v", again)
	}

	// share:false revokes the token.
	revoked, err := service.Update(ctx, "user-a", created.ID, "sixth", 5, boolPtr(false))
	if err != nil {
		t.Fatalf("Update share:false: %v", err)
	}
	if revoked.Shared || revoked.ShareToken != nil {
		t.Fatalf("share:false must revoke: %+v", revoked)
	}
	if _, err := service.PublicNote(ctx, first); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("revoked token must stop resolving, got %v", err)
	}

	// Re-enabling mints a NEW token; the old URL stays dead.
	reenabled, err := service.Update(ctx, "user-a", created.ID, "seventh", 6, boolPtr(true))
	if err != nil {
		t.Fatalf("Update re-enable: %v", err)
	}
	fresh := assertBase64URLToken(t, reenabled.ShareToken)
	if fresh == first {
		t.Fatal("re-enabling sharing must mint a new token")
	}
	if _, err := service.PublicNote(ctx, fresh); err != nil {
		t.Fatalf("new token must resolve: %v", err)
	}
}

func TestPublicNoteLookupAndCascade(t *testing.T) {
	service, _ := testService(t, 1024)
	ctx := context.Background()

	created, err := service.Create(ctx, "user-a", "public words", createdAt, boolPtr(true))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	token := assertBase64URLToken(t, created.ShareToken)

	public, err := service.PublicNote(ctx, token)
	if err != nil {
		t.Fatalf("PublicNote: %v", err)
	}
	if public.Text != "public words" || public.ModifiedAt != nowMillis {
		t.Fatalf("unexpected public note: %+v", public)
	}

	if _, err := service.PublicNote(ctx, "not-a-token"); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("expected not found for an unknown token, got %v", err)
	}
	if _, err := service.PublicNote(ctx, ""); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("expected not found for an empty token, got %v", err)
	}

	// Deleting the note kills the link via the foreign-key cascade.
	if err := service.Delete(ctx, "user-a", created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := service.PublicNote(ctx, token); !errors.Is(err, notes.ErrNotFound) {
		t.Fatalf("deleted note must kill its link, got %v", err)
	}
}
