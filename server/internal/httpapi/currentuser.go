package httpapi

import (
	"errors"
	"net/http"

	"github.com/JValtteri/note-light/server/internal/auth"
)

// requireAdmin resolves the session cookie into the current user and requires
// the admin role. It writes the response and returns false on failure: 401 for
// a missing or invalid session, 403 for a signed-in non-admin.
//
// It is the only admin authorization seam in this package. Note handlers must
// keep their own owner scoping; admin status never widens note access.
func (h *Handler) requireAdmin(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
		return auth.User{}, false
	}

	session, err := h.auth.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, auth.ErrSessionInvalid) {
			h.clearSessionCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
			return auth.User{}, false
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the session.")
		return auth.User{}, false
	}

	if session.User.Role != auth.RoleAdmin {
		writeError(w, http.StatusForbidden, "forbidden", "Admin access is required.")
		return auth.User{}, false
	}
	return session.User, true
}

// requireUser resolves the session cookie to the current User. It writes a 401
// response and returns false when there is no valid session. Note handlers use
// it for owner-scoped access; admin status never widens note access.
func (h *Handler) requireUser(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
		return auth.User{}, false
	}

	session, err := h.auth.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, auth.ErrSessionInvalid) {
			h.clearSessionCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Not signed in.")
			return auth.User{}, false
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the session.")
		return auth.User{}, false
	}
	return session.User, true
}
