package httpapi

import (
	"net/http"
)

// mintResetResponse is the one-time mint result. The raw token is returned
// here and nowhere else: the database only holds its SHA-256 hash.
type mintResetResponse struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

// resetRequest is the public redemption body: {"new_password": "..."}.
type resetRequest struct {
	NewPassword string `json:"new_password"`
}

// handleMintUserReset lets an admin mint a one-hour single-use password reset
// link for a user. The raw token is shown once and never listed.
func (h *Handler) handleMintUserReset(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}

	userID := r.PathValue("id")
	if _, err := h.auth.GetUserByID(r.Context(), userID); err != nil {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}

	created, err := h.auth.MintPasswordReset(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the password reset.")
		return
	}

	writeJSON(w, http.StatusCreated, mintResetResponse{
		Token:     created.Token,
		ExpiresAt: created.ExpiresAt,
	})
}

// handleRedeemPasswordReset validates the new password behind a public reset
// token. Success is 204 with no session cookie: the reset never signs the user
// in. A failed validation leaves the token usable.
func (h *Handler) handleRedeemPasswordReset(w http.ResponseWriter, r *http.Request) {
	var request resetRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	if err := h.auth.RedeemPasswordReset(r.Context(), r.PathValue("token"), request.NewPassword); err != nil {
		writeAuthError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
