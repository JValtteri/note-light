package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/ratelimiter"
	"github.com/JValtteri/note-light/server/internal/store"
)

func mintUserReset(t *testing.T, env *testEnv, cookie *http.Cookie, userID string) mintResetResponse {
	t.Helper()
	rec := env.request(http.MethodPost, "/api/admin/users/"+userID+"/reset", "", cookieHeaders(cookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint reset: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var body mintResetResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode mint response: %v", err)
	}
	return body
}

// registerMemberViaInvite creates a regular user through the public flow and
// returns their session cookie and user ID.
func registerMemberViaInvite(t *testing.T, env *testEnv, adminCookie *http.Cookie) (*http.Cookie, string) {
	t.Helper()
	minted := mintInvite(t, env, adminCookie)
	rec := env.request(http.MethodPost, "/api/auth/register/"+minted.Token,
		`{"username":"Member","password":"secret"}`, sameOriginJSON())
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	created := decodeSession(t, rec)
	return sessionCookie(t, rec), created.User.ID
}

func TestAdminMintResetRedeemFlow(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	memberCookie, memberID := registerMemberViaInvite(t, env, adminCookie)

	minted := mintUserReset(t, env, adminCookie, memberID)
	if len(minted.Token) != 43 {
		t.Fatalf("expected a 43 character reset token, got %d", len(minted.Token))
	}
	if want := time.Now().UnixMilli(); minted.ExpiresAt <= want || minted.ExpiresAt > want+time.Hour.Milliseconds()+1000 {
		t.Fatalf("expected an expiry about one hour out, got %d", minted.ExpiresAt)
	}

	// The member's existing session still works before redemption.
	resume := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + memberCookie.Value,
	})
	if resume.Code != http.StatusOK {
		t.Fatalf("session before reset: expected 200, got %d: %s", resume.Code, resume.Body.String())
	}

	// Redeeming succeeds with 204 and must not set a session cookie: the user
	// is not signed in by the reset.
	redemption := env.request(http.MethodPost, "/api/auth/reset/"+minted.Token,
		`{"new_password":"newsecret"}`, sameOriginJSON())
	if redemption.Code != http.StatusNoContent {
		t.Fatalf("redeem: expected 204, got %d: %s", redemption.Code, redemption.Body.String())
	}
	if cookies := redemption.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("reset must not sign the user in, got cookies: %v", cookies)
	}

	// The member's old session is dead.
	dead := env.request(http.MethodGet, "/api/auth/session", "", map[string]string{
		"Cookie": sessionCookieName + "=" + memberCookie.Value,
	})
	if dead.Code != http.StatusUnauthorized {
		t.Fatalf("session after reset: expected 401, got %d: %s", dead.Code, dead.Body.String())
	}

	// The new password works, the old one does not.
	login := env.request(http.MethodPost, "/api/auth/login",
		`{"username":"Member","password":"newsecret"}`, sameOriginJSON())
	if login.Code != http.StatusOK {
		t.Fatalf("login with new password: expected 200, got %d: %s", login.Code, login.Body.String())
	}
	stale := env.request(http.MethodPost, "/api/auth/login",
		`{"username":"Member","password":"secret"}`, sameOriginJSON())
	if stale.Code != http.StatusUnauthorized {
		t.Fatalf("login with old password: expected 401, got %d: %s", stale.Code, stale.Body.String())
	}

	// Single use: the token cannot redeem twice.
	reuse := env.request(http.MethodPost, "/api/auth/reset/"+minted.Token,
		`{"new_password":"another"}`, sameOriginJSON())
	if reuse.Code != http.StatusGone {
		t.Fatalf("reuse: expected 410, got %d: %s", reuse.Code, reuse.Body.String())
	}
	assertErrorCode(t, reuse, "reset_used")
}

func TestResetRedeemInvalidPasswordKeepsTokenUsable(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	_, memberID := registerMemberViaInvite(t, env, adminCookie)

	minted := mintUserReset(t, env, adminCookie, memberID)

	// A password that fails validation is rejected without consuming the token.
	invalid := env.request(http.MethodPost, "/api/auth/reset/"+minted.Token,
		`{"new_password":"x"}`, sameOriginJSON())
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid password: expected 400, got %d: %s", invalid.Code, invalid.Body.String())
	}
	assertErrorCode(t, invalid, "invalid_password")

	// The token is still usable with a valid password.
	valid := env.request(http.MethodPost, "/api/auth/reset/"+minted.Token,
		`{"new_password":"validpassword"}`, sameOriginJSON())
	if valid.Code != http.StatusNoContent {
		t.Fatalf("valid password after failure: expected 204, got %d: %s", valid.Code, valid.Body.String())
	}
}

func TestResetRedeemUnknownTokenIs410(t *testing.T) {
	env := newTestEnv(t, nil)

	rec := env.request(http.MethodPost, "/api/auth/reset/unknown-token",
		`{"new_password":"newsecret"}`, sameOriginJSON())
	if rec.Code != http.StatusGone {
		t.Fatalf("expected 410, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "reset_invalid")
}

func TestResetRedeemExpiredTokenIs410(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()

	user := store.User{
		ID:             "member-1",
		Username:       "Member",
		UsernameFolded: "member",
		PasswordHash:   "hash",
		Role:           auth.RoleUser,
		CreatedAt:      time.Now().UnixMilli(),
	}
	if err := env.store.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	raw := "expired-reset-token"
	sum := sha256.Sum256([]byte(raw))
	now := time.Now().UnixMilli()
	if err := env.store.CreatePasswordReset(ctx, store.PasswordReset{
		TokenHash: sum[:],
		UserID:    user.ID,
		CreatedAt: now - 2*60*60*1000,
		ExpiresAt: now - 1000,
	}); err != nil {
		t.Fatalf("CreatePasswordReset: %v", err)
	}

	rec := env.request(http.MethodPost, "/api/auth/reset/"+raw,
		`{"new_password":"newsecret"}`, sameOriginJSON())
	if rec.Code != http.StatusGone {
		t.Fatalf("expected 410, got %d: %s", rec.Code, rec.Body.String())
	}
	assertErrorCode(t, rec, "reset_expired")
}

func TestAdminResetEndpointAuthorization(t *testing.T) {
	env := newTestEnv(t, nil)
	adminCookie := setupTestAdmin(t, env)
	memberCookie, memberID := registerMemberViaInvite(t, env, adminCookie)

	// A signed-in non-admin is forbidden.
	forbidden := env.request(http.MethodPost, "/api/admin/users/"+memberID+"/reset", "", cookieHeaders(memberCookie))
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("member mint: expected 403, got %d: %s", forbidden.Code, forbidden.Body.String())
	}

	// An unauthenticated request is 401.
	anon := env.request(http.MethodPost, "/api/admin/users/"+memberID+"/reset", "", sameOriginJSON())
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous mint: expected 401, got %d: %s", anon.Code, anon.Body.String())
	}

	// An unknown user is 404.
	unknown := env.request(http.MethodPost, "/api/admin/users/no-such-user/reset", "", cookieHeaders(adminCookie))
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown user mint: expected 404, got %d: %s", unknown.Code, unknown.Body.String())
	}
	assertErrorCode(t, unknown, "not_found")
}

func TestResetRedeemUsesAuthLimiter(t *testing.T) {
	authLimiter := ratelimiter.NewIPLimiterRule(ratelimiter.RateLimiterConfig{
		MaxTokens:       1,
		TokensPerMinute: 0,
		ResetMinutes:    60,
		AlertLimit:      100,
	})
	generalLimiter := ratelimiter.NewIPLimiterRule(ratelimiter.RateLimiterConfig{
		MaxTokens:       1000,
		TokensPerMinute: 1000,
		ResetMinutes:    60,
		AlertLimit:      100,
	})
	env := newTestEnv(t, func(opts *Options) {
		opts.Limiter = generalLimiter
		opts.AuthLimiter = authLimiter
	})

	ctx := context.Background()
	user := store.User{
		ID:             "member-1",
		Username:       "Member",
		UsernameFolded: "member",
		PasswordHash:   "hash",
		Role:           auth.RoleUser,
		CreatedAt:      time.Now().UnixMilli(),
	}
	if err := env.store.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	created, err := env.auth.MintPasswordReset(ctx, user.ID)
	if err != nil {
		t.Fatalf("MintPasswordReset: %v", err)
	}

	// The reset endpoint is rate-limited like login: the first request passes
	// the strict auth limiter, the second is rejected even though the general
	// limiter would allow it.
	first := env.request(http.MethodPost, "/api/auth/reset/"+created.Token,
		`{"new_password":"newsecret"}`, sameOriginJSON())
	if first.Code == http.StatusTooManyRequests {
		t.Fatalf("first redeem must pass the limiter, got 429: %s", first.Body.String())
	}
	second := env.request(http.MethodPost, "/api/auth/reset/"+created.Token,
		`{"new_password":"newsecret"}`, sameOriginJSON())
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on the second redeem, got %d: %s", second.Code, second.Body.String())
	}
	assertErrorCode(t, second, "rate_limited")
}
