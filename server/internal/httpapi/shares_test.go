package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JValtteri/note-light/server/internal/ratelimiter"
)

// base64urlAlphabet is the expected alphabet of raw share tokens: base64url
// without padding.
const base64urlAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func assertRawShareToken(t *testing.T, token *string) string {
	t.Helper()
	if token == nil {
		t.Fatal("expected a share token, got nil")
	}
	if len(*token) != 43 {
		t.Fatalf("expected a 43 character base64url token, got %d characters: %q", len(*token), *token)
	}
	for _, c := range *token {
		if idx := indexOfByte(base64urlAlphabet, byte(c)); idx < 0 {
			t.Fatalf("token character %q is not base64url: %q", c, *token)
		}
	}
	return *token
}

func indexOfByte(haystack string, needle byte) int {
	for i := 0; i < len(haystack); i++ {
		if haystack[i] == needle {
			return i
		}
	}
	return -1
}

func TestShareTokenReturnedToOwnerOnCreateListAndGet(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	createdAt := int64(1765791234567)
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":"shared secret","created_at":%d,"share":true}`, createdAt),
		headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	created := decodeNote(t, rec)
	if !created.Shared {
		t.Fatal("created note must be shared")
	}
	token := assertRawShareToken(t, created.ShareToken)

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
	if len(listed) != 1 || !listed[0].Shared || listed[0].ShareToken == nil || *listed[0].ShareToken != token {
		t.Fatalf("owner list must expose shared + share_token: %+v", listed)
	}

	get := env.request(http.MethodGet, "/api/notes/"+created.ID, "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if get.Code != http.StatusOK {
		t.Fatalf("expected 200 get, got %d: %s", get.Code, get.Body.String())
	}
	fetched := decodeNote(t, get)
	if !fetched.Shared || fetched.ShareToken == nil || *fetched.ShareToken != token {
		t.Fatalf("owner get must expose shared + share_token: %+v", fetched)
	}

	// A plain create without the share flag stays unshared.
	plain := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":"plain","created_at":%d}`, createdAt+1000), headers)
	if plain.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", plain.Code, plain.Body.String())
	}
	plainNote := decodeNote(t, plain)
	if plainNote.Shared || plainNote.ShareToken != nil {
		t.Fatalf("plain create must not share: %+v", plainNote)
	}
}

func TestPublicNoteEndpointReturnsTextAndModifiedOnly(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	createdAt := int64(1765791234567)
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":"public words","created_at":%d,"share":true}`, createdAt),
		headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	created := decodeNote(t, rec)
	token := assertRawShareToken(t, created.ShareToken)

	public := env.request(http.MethodGet, "/api/public/notes/"+token, "", nil)
	if public.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", public.Code, public.Body.String())
	}
	assertPublicHeaders(t, public)

	var body map[string]any
	if err := json.Unmarshal(public.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode public body %q: %v", public.Body.String(), err)
	}
	if len(body) != 2 {
		t.Fatalf("public body must carry only text and modified_at, got keys: %v", body)
	}
	if body["text"] != "public words" {
		t.Fatalf("unexpected public text: %v", body["text"])
	}
	modified, ok := body["modified_at"].(float64)
	if !ok || int64(modified) != created.ModifiedAt {
		t.Fatalf("unexpected public modified_at: %v", body["modified_at"])
	}
	for _, leak := range []string{"id", "user", "owner", "created_at", "revision", "title"} {
		if _, exists := body[leak]; exists {
			t.Fatalf("public response must not leak %q: %v", leak, body)
		}
	}

	// An invalid token is a 404 with the same protective headers.
	invalid := env.request(http.MethodGet, "/api/public/notes/not-a-token", "", nil)
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for an invalid token, got %d: %s", invalid.Code, invalid.Body.String())
	}
	assertPublicHeaders(t, invalid)
	assertErrorCode(t, invalid, "not_found")
}

func TestPublicNoteCookieIndependence(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	createdAt := int64(1765791234567)
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":"public words","created_at":%d,"share":true}`, createdAt),
		headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	token := assertRawShareToken(t, decodeNote(t, rec).ShareToken)

	anonymous := env.request(http.MethodGet, "/api/public/notes/"+token, "", nil)
	if anonymous.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", anonymous.Code, anonymous.Body.String())
	}

	// A signed-in session must not change the public response in any way.
	withSession := env.request(http.MethodGet, "/api/public/notes/"+token, "", map[string]string{
		"Cookie": sessionCookieName + "=" + cookie.Value,
	})
	if withSession.Code != anonymous.Code {
		t.Fatalf("public endpoint must ignore cookies: got %d vs %d", withSession.Code, anonymous.Code)
	}
	if withSession.Body.String() != anonymous.Body.String() {
		t.Fatalf("public endpoint must ignore cookies: %q vs %q",
			withSession.Body.String(), anonymous.Body.String())
	}

	// A garbage cookie is ignored too.
	garbage := env.request(http.MethodGet, "/api/public/notes/"+token, "", map[string]string{
		"Cookie": sessionCookieName + "=garbage",
	})
	if garbage.Code != http.StatusOK || garbage.Body.String() != anonymous.Body.String() {
		t.Fatalf("public endpoint must ignore garbage cookies: %d %q", garbage.Code, garbage.Body.String())
	}
}

func TestPublicNoteDiesWithTheNote(t *testing.T) {
	env := newTestEnv(t, nil)
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	createdAt := int64(1765791234567)
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":"delete me","created_at":%d,"share":true}`, createdAt),
		headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	created := decodeNote(t, rec)
	token := assertRawShareToken(t, created.ShareToken)

	del := env.request(http.MethodDelete, "/api/notes/"+created.ID, "", headers)
	if del.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", del.Code, del.Body.String())
	}

	after := env.request(http.MethodGet, "/api/public/notes/"+token, "", nil)
	if after.Code != http.StatusNotFound {
		t.Fatalf("deleting a shared note must kill its link, got %d: %s", after.Code, after.Body.String())
	}
	assertPublicHeaders(t, after)
}

func TestPublicNoteRateLimitedPerIP(t *testing.T) {
	limiter := ratelimiter.NewIPLimiterRule(ratelimiter.RateLimiterConfig{
		MaxTokens:       1,
		TokensPerMinute: 0,
		ResetMinutes:    60,
		AlertLimit:      100,
	})
	env := newTestEnv(t, func(opts *Options) {
		opts.PublicLimiter = limiter
	})
	cookie := setupTestAdmin(t, env)
	headers := sameOriginJSON()
	headers["Cookie"] = sessionCookieName + "=" + cookie.Value

	createdAt := int64(1765791234567)
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":"limited","created_at":%d,"share":true}`, createdAt),
		headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	token := assertRawShareToken(t, decodeNote(t, rec).ShareToken)

	first := env.request(http.MethodGet, "/api/public/notes/"+token, "", nil)
	if first.Code != http.StatusOK {
		t.Fatalf("expected first request through, got %d: %s", first.Code, first.Body.String())
	}
	second := env.request(http.MethodGet, "/api/public/notes/"+token, "", nil)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on the second request, got %d: %s", second.Code, second.Body.String())
	}
	assertErrorCode(t, second, "rate_limited")
}

func TestShareTokenIsOwnerOnly(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	adminHeaders := sameOriginJSON()
	adminHeaders["Cookie"] = sessionCookieName + "=" + adminCookie.Value

	createdAt := int64(1765791234567)
	rec := env.request(http.MethodPost, "/api/notes",
		fmt.Sprintf(`{"text":"admin secret","created_at":%d,"share":true}`, createdAt),
		adminHeaders)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	created := decodeNote(t, rec)
	token := assertRawShareToken(t, created.ShareToken)

	// A plain member registers through the invite flow.
	invite := mintInvite(t, env, adminCookie)
	reg := env.request(http.MethodPost, "/api/auth/register/"+invite.Token,
		`{"username":"member","password":"secret"}`, sameOriginJSON())
	if reg.Code != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d: %s", reg.Code, reg.Body.String())
	}
	memberHeaders := cookieHeaders(sessionCookie(t, reg))

	// The member's list must never carry the admin's note or its token.
	list := env.request(http.MethodGet, "/api/notes", "", memberHeaders)
	if list.Code != http.StatusOK {
		t.Fatalf("member list: expected 200, got %d: %s", list.Code, list.Body.String())
	}
	if strings.Contains(list.Body.String(), token) || strings.Contains(list.Body.String(), created.ID) {
		t.Fatalf("member must not see the admin's shared note: %s", list.Body.String())
	}

	// Fetching the admin's note by id is a 404, never a token leak.
	get := env.request(http.MethodGet, "/api/notes/"+created.ID, "", memberHeaders)
	if get.Code != http.StatusNotFound {
		t.Fatalf("member get: expected 404, got %d: %s", get.Code, get.Body.String())
	}
	if strings.Contains(get.Body.String(), token) {
		t.Fatalf("member must not see the share token: %s", get.Body.String())
	}
}

func assertPublicHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	header := rec.Header()
	if got := header.Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("expected X-Robots-Tag noindex, nofollow, got %q", got)
	}
	if got := header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("expected Referrer-Policy no-referrer, got %q", got)
	}
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", got)
	}
}
