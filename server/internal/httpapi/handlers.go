package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
)

const sessionCookieName = "sessionKey"

type userResponse struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"created_at"`
}

type sessionResponse struct {
	User      userResponse `json:"user"`
	ExpiresAt int64        `json:"expires_at"`
}

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type deleteAccountRequest struct {
	Password string `json:"password"`
}

func (h *Handler) handleSetup(w http.ResponseWriter, r *http.Request) {
	if h.setup == nil {
		writeError(w, http.StatusGone, "setup_unavailable", "Setup has already been completed.")
		return
	}

	var request credentialsRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	created, err := h.auth.Setup(r.Context(), h.setup, r.PathValue("token"), request.Username, request.Password)
	if err != nil {
		writeAuthError(w, err)
		return
	}

	h.setSessionCookie(w, created.Token, created.Session.ExpiresAt)
	writeJSON(w, http.StatusCreated, sessionResponse{
		User:      toUserResponse(created.Session.User),
		ExpiresAt: created.Session.ExpiresAt,
	})
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var request credentialsRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	currentToken := ""
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		currentToken = cookie.Value
	}

	created, err := h.auth.Login(r.Context(), request.Username, request.Password, currentToken)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "Invalid username or password.")
			return
		}
		writeAuthError(w, err)
		return
	}

	h.setSessionCookie(w, created.Token, created.Session.ExpiresAt)
	writeJSON(w, http.StatusOK, sessionResponse{
		User:      toUserResponse(created.Session.User),
		ExpiresAt: created.Session.ExpiresAt,
	})
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := ""
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		token = cookie.Value
	}

	h.clearSessionCookie(w)
	if err := h.auth.Logout(r.Context(), token); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not sign out.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
		return
	}
	session, err := h.auth.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, auth.ErrSessionInvalid) {
			h.clearSessionCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the session.")
		return
	}

	var request changePasswordRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	created, err := h.auth.ChangePassword(r.Context(), session.User.ID, cookie.Value, request.CurrentPassword, request.NewPassword)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "Invalid current password.")
			return
		default:
			writeAuthError(w, err)
			return
		}
	}

	h.setSessionCookie(w, created.Token, created.Session.ExpiresAt)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
		return
	}
	session, err := h.auth.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, auth.ErrSessionInvalid) {
			h.clearSessionCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the session.")
		return
	}

	var request deleteAccountRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	if err := h.auth.DeleteOwnAccount(r.Context(), session.User.ID, request.Password); err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "Invalid current password.")
			return
		default:
			writeAuthError(w, err)
			return
		}
	}

	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleSession(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
		return
	}

	session, err := h.auth.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, auth.ErrSessionInvalid) {
			h.clearSessionCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the session.")
		return
	}

	writeJSON(w, http.StatusOK, sessionResponse{
		User:      toUserResponse(session.User),
		ExpiresAt: session.ExpiresAt,
	})
}

func (h *Handler) handleAPINotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "Not found.")
}

func writeAuthError(w http.ResponseWriter, err error) {
	var validation *auth.ValidationError
	switch {
	case errors.As(err, &validation):
		writeError(w, http.StatusBadRequest, "invalid_"+validation.Field, validation.Message)
	case errors.Is(err, auth.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username_taken", "That username is already taken.")
	case errors.Is(err, auth.ErrAdminExists):
		writeError(w, http.StatusGone, "setup_unavailable", "Setup has already been completed.")
	case errors.Is(err, auth.ErrSetupTokenInvalid):
		writeError(w, http.StatusGone, "token_expired", "The setup link is invalid or has already been used.")
	case errors.Is(err, auth.ErrInviteUsed):
		writeError(w, http.StatusGone, "invite_used", "This invite has already been used.")
	case errors.Is(err, auth.ErrInviteExpired):
		writeError(w, http.StatusGone, "invite_expired", "This invite has expired.")
	case errors.Is(err, auth.ErrInviteInvalid):
		writeError(w, http.StatusGone, "invite_invalid", "The invite link is invalid or has been revoked.")
	case errors.Is(err, auth.ErrResetUsed):
		writeError(w, http.StatusGone, "reset_used", "This password reset link has already been used.")
	case errors.Is(err, auth.ErrResetExpired):
		writeError(w, http.StatusGone, "reset_expired", "This password reset link has expired.")
	case errors.Is(err, auth.ErrResetInvalid):
		writeError(w, http.StatusGone, "reset_invalid", "This password reset link is invalid.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not complete the request.")
	}
}

func toUserResponse(user auth.User) userResponse {
	return userResponse{
		ID:        user.ID,
		Username:  user.Username,
		Role:      user.Role,
		CreatedAt: user.CreatedAt,
	}
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string, expiresAt int64) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(h.sessionMaxAge.Seconds()),
		Expires:  time.UnixMilli(expiresAt),
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}
