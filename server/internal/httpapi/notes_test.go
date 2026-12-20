package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/store"
)

func decodeNote(t *testing.T, rec *httptest.ResponseRecorder) noteResponse {
	t.Helper()
	var note noteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &note); err != nil {
		t.Fatalf("decode note: %v", err)
	}
	return note
}

func TestNotesCreateListGetAndIgnoreClientID(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	createdAt := int64(1765791234567)
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"id":"client-id","text":"hello","created_at":%d,"share":true}`, createdAt),
		headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	created := decodeNote(t, rec)
	userID := sessionUserID(t, env, cookie)
	if want := fmt.Sprintf("C%d-%s", createdAt, userID); created.ID != want {
		t.Fatalf("expected server ID %q, got %q", want, created.ID)
	}
	if created.Text != "hello" || created.CreatedAt != createdAt || created.Revision != 1 {
		t.Fatalf("unexpected note: %+v", created)
	}
	if !created.Shared || created.ShareToken == nil {
		t.Fatalf("share:true must share the note: %+v", created)
	}

	list := env.request(http.MethodGet, "/api/notes", "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if list.Code != http.StatusOK {
		t.Fatalf("expected 200 list, got %d: %s", list.Code, list.Body.String())
	}
	var listed []noteResponse
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID || listed[0].Text != "hello" {
		t.Fatalf("unexpected list: %+v", listed)
	}

	get := env.request(http.MethodGet, "/api/notes/"+created.ID, "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if get.Code != http.StatusOK {
		t.Fatalf("expected 200 get, got %d: %s", get.Code, get.Body.String())
	}
	if got := decodeNote(t, get); got.ID != created.ID {
		t.Fatalf("expected note %q, got %q", created.ID, got.ID)
	}
}

func TestNotesUpdateCASConflictAndNotFound(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	cookieHeader := map[string]string{"Cookie": sessionCookieName + "=" + cookie.Value}
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	created := createNoteForTest(t, env, headers, "first")

	update := env.request(http.MethodPut, "/api/notes/"+created.ID,
		`{"text":"second","base_revision":1}`, headers)
	if update.Code != http.StatusOK {
		t.Fatalf("expected 200 update, got %d: %s", update.Code, update.Body.String())
	}
	updated := decodeNote(t, update)
	if updated.Text != "second" || updated.Revision != 2 {
		t.Fatalf("unexpected update: %+v", updated)
	}

	conflict := env.request(http.MethodPut, "/api/notes/"+created.ID,
		`{"text":"stale","base_revision":1}`, headers)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", conflict.Code, conflict.Body.String())
	}
	current := decodeNote(t, conflict)
	if current.ID != created.ID || current.Text != "second" || current.Revision != 2 {
		t.Fatalf("409 must return the current server note, got %+v", current)
	}

	missing := env.request(http.MethodPut, "/api/notes/Cmissing-user",
		`{"text":"not recreated","base_revision":1}`, headers)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", missing.Code, missing.Body.String())
	}
	assertErrorCode(t, missing, "not_found")

	get := env.request(http.MethodGet, "/api/notes/Cmissing-user", "", cookieHeader)
	if get.Code != http.StatusNotFound {
		t.Fatalf("a 404 update must not recreate the note; get returned %d", get.Code)
	}
}

func TestNotesAreOwnerScoped(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	adminHeaders := sameOriginJSON()
	adminHeaders["Cookie"] = sessionCookieName + "=" + adminCookie.Value

	created := createNoteForTest(t, env, adminHeaders, "admin secret")

	user := store.User{
		ID:             "other-user",
		Username:       "Other",
		UsernameFolded: "other",
		PasswordHash:   "hash",
		Role:           auth.RoleUser,
		CreatedAt:      1,
	}
	if err := env.store.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	createdSession, err := env.auth.CreateSession(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	otherCookie := sessionCookieName + "=" + createdSession.Token
	otherHeaders := sameOriginJSON()
	otherHeaders["Cookie"] = otherCookie

	for name, request := range map[string]struct {
		method string
		path   string
		body   string
	}{
		"get":    {http.MethodGet, "/api/notes/" + created.ID, ""},
		"update": {http.MethodPut, "/api/notes/" + created.ID, `{"text":"hacked","base_revision":1}`},
		"delete": {http.MethodDelete, "/api/notes/" + created.ID, ""},
	} {
		rec := env.request(request.method, request.path, request.body, otherHeaders)
		if name == "delete" {
			// Delete is idempotent and owner-scoped: it succeeds but removes nothing.
			if rec.Code != http.StatusNoContent {
				t.Fatalf("%s: expected 204, got %d: %s", name, rec.Code, rec.Body.String())
			}
			continue
		}
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: expected 404 for another owner, got %d: %s", name, rec.Code, rec.Body.String())
		}
	}

	list := env.request(http.MethodGet, "/api/notes", "", map[string]string{"Cookie": otherCookie})
	if list.Code != http.StatusOK || list.Body.String() != "[]\n" {
		t.Fatalf("expected an empty list for the other user, got %d: %s", list.Code, list.Body.String())
	}

	ownerGet := env.request(http.MethodGet, "/api/notes/"+created.ID, "",
		map[string]string{"Cookie": sessionCookieName + "=" + adminCookie.Value})
	if ownerGet.Code != http.StatusOK {
		t.Fatalf("owner's note must survive: %d: %s", ownerGet.Code, ownerGet.Body.String())
	}
}

func TestNoteDeleteIsIdempotent(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	created := createNoteForTest(t, env, headers, "delete me")
	for i := 0; i < 2; i++ {
		rec := env.request(http.MethodDelete, "/api/notes/"+created.ID, "", headers)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("delete %d: expected 204, got %d: %s", i, rec.Code, rec.Body.String())
		}
	}
}

func TestNotesValidation(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	rec := env.request(http.MethodPost, "/api/notes",
		`{"text":"hello","created_at":0}`, headers)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for created_at 0, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invalid_timestamp")

	rec = env.request(http.MethodPost, "/api/notes",
		`{"text":"hello","created_at":1765791234567}`, headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	created := decodeNote(t, rec)

	rec = env.request(http.MethodPut, "/api/notes/"+created.ID,
		`{"text":"missing revision"}`, headers)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing base_revision, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "invalid_revision")
}

func TestNotesRequireSession(t *testing.T) {
	env := newTestEnv(t, nil)

	for _, request := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/notes", ""},
		{http.MethodPost, "/api/notes", `{"text":"x","created_at":1765791234567}`},
		{http.MethodGet, "/api/notes/C1-u", ""},
		{http.MethodPut, "/api/notes/C1-u", `{"text":"x","base_revision":1}`},
		{http.MethodDelete, "/api/notes/C1-u", ""},
	} {
		rec := env.request(request.method, request.path, request.body, sameOriginJSON())
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: expected 401, got %d: %s",
				request.method, request.path, rec.Code, rec.Body.String())
		}
		assertErrorCode(t, rec, "unauthenticated")
	}
}

func createNoteForTest(t *testing.T, env *testEnv, headers map[string]string, text string) noteResponse {
	t.Helper()
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":%q,"created_at":1765791234567}`, text), headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create note: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	return decodeNote(t, rec)
}

func sessionUserID(t *testing.T, env *testEnv, cookie *http.Cookie) string {
	t.Helper()
	session, err := env.auth.LookupSession(context.Background(), cookie.Value)
	if err != nil {
		t.Fatalf("LookupSession: %v", err)
	}
	return session.User.ID
}

func TestNoteShareTriStateLifecycle(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	created := createNoteForTestWithBody(t, env, headers, `{"text":"hello","created_at":1765791234567,"share":true}`)
	if !created.Shared || created.ShareToken == nil {
		t.Fatalf("expected shared create: %+v", created)
	}
	oldToken := *created.ShareToken

	// Omitted share leaves token unchanged.
	rec := env.request(http.MethodPut, "/api/notes/"+created.ID,
		`{"text":"hello2","base_revision":1}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	updated := decodeNote(t, rec)
	if !updated.Shared || updated.ShareToken == nil || *updated.ShareToken != oldToken || updated.Revision != 2 {
		t.Fatalf("omitted share should keep token: %+v", updated)
	}

	// Unshare (false) kills URL.
	rec = env.request(http.MethodPut, "/api/notes/"+created.ID,
		`{"text":"hello3","base_revision":2,"share":false}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("unshare: %d %s", rec.Code, rec.Body.String())
	}
	unshared := decodeNote(t, rec)
	if unshared.Shared || unshared.ShareToken != nil {
		t.Fatalf("expected unshared: %+v", unshared)
	}
	pub := env.request(http.MethodGet, "/api/public/notes/"+oldToken, "", nil)
	if pub.Code != http.StatusNotFound {
		t.Fatalf("old token should be dead, got %d", pub.Code)
	}

	// Re-share mints a new token; old stays dead.
	rec = env.request(http.MethodPut, "/api/notes/"+created.ID,
		`{"text":"hello4","base_revision":3,"share":true}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("reshare: %d %s", rec.Code, rec.Body.String())
	}
	reshared := decodeNote(t, rec)
	if !reshared.Shared || reshared.ShareToken == nil || *reshared.ShareToken == oldToken {
		t.Fatalf("expected new token: %+v old=%s", reshared, oldToken)
	}
	pub = env.request(http.MethodGet, "/api/public/notes/"+oldToken, "", nil)
	if pub.Code != http.StatusNotFound {
		t.Fatalf("old token should stay dead after reshare, got %d", pub.Code)
	}
	pub = env.request(http.MethodGet, "/api/public/notes/"+*reshared.ShareToken, "", nil)
	if pub.Code != http.StatusOK {
		t.Fatalf("new token should work, got %d: %s", pub.Code, pub.Body.String())
	}
}

func createNoteForTestWithBody(t *testing.T, env *testEnv, headers map[string]string, body string) noteResponse {
	t.Helper()
	rec := env.request(http.MethodPost, "/api/notes", body, headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create note: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	return decodeNote(t, rec)
}
