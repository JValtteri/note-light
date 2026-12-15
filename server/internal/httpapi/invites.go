package httpapi

import (
	"errors"
	"net/http"

	"github.com/JValtteri/note-light/server/internal/auth"
)

// mintInviteResponse is the one-time mint result. The raw token is returned
// here and nowhere else.
type mintInviteResponse struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

// inviteResponse is the admin list shape. `created_by` is the creator's
// displayable Username, never a token or hash.
type inviteResponse struct {
	ID        string `json:"id"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	CreatedBy string `json:"created_by"`
}

func (h *Handler) handleMintInvite(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}

	created, err := h.auth.MintInvite(r.Context(), admin.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the invite.")
		return
	}

	writeJSON(w, http.StatusCreated, mintInviteResponse{
		Token:     created.Token,
		ExpiresAt: created.Invite.ExpiresAt,
	})
}

func (h *Handler) handleListInvites(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}

	invites, err := h.auth.ListPendingInvites(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load invites.")
		return
	}

	body := make([]inviteResponse, 0, len(invites))
	for _, invite := range invites {
		body = append(body, inviteResponse{
			ID:        invite.ID,
			CreatedAt: invite.CreatedAt,
			ExpiresAt: invite.ExpiresAt,
			CreatedBy: invite.CreatedByUsername,
		})
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *Handler) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}

	err := h.auth.RevokeInvite(r.Context(), r.PathValue("id"))
	if errors.Is(err, auth.ErrInviteNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Invite not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not revoke the invite.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var request credentialsRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	created, err := h.auth.Register(r.Context(), r.PathValue("invite"), request.Username, request.Password)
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
