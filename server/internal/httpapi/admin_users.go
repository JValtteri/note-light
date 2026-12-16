package httpapi

import (
	"errors"
	"net/http"

	"github.com/JValtteri/note-light/server/internal/auth"
)

type adminUserResponse struct {
	ID                 string `json:"id"`
	Username           string `json:"username"`
	Role               string `json:"role"`
	CreatedAt          int64  `json:"created_at"`
	LastLoginAt        *int64 `json:"last_login_at"`
	NoteCount          int    `json:"note_count"`
	SharedCount        int    `json:"shared_count"`
	PendingInviteCount int    `json:"pending_invite_count"`
}

type changeRoleRequest struct {
	Role string `json:"role"`
}

func toAdminUserResponse(user auth.AdminUser) adminUserResponse {
	return adminUserResponse{
		ID:                 user.ID,
		Username:           user.Username,
		Role:               user.Role,
		CreatedAt:          user.CreatedAt,
		LastLoginAt:        user.LastLoginAt,
		NoteCount:          user.NoteCount,
		SharedCount:        user.SharedCount,
		PendingInviteCount: user.PendingInviteCount,
	}
}

func (h *Handler) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}

	users, err := h.auth.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load users.")
		return
	}

	body := make([]adminUserResponse, 0, len(users))
	for _, user := range users {
		body = append(body, toAdminUserResponse(user))
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *Handler) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	admin, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}

	err := h.auth.DeleteUser(r.Context(), admin.ID, r.PathValue("id"))
	switch {
	case errors.Is(err, auth.ErrSelfDelete):
		writeError(w, http.StatusConflict, "self_delete", "You cannot delete your own account from the admin panel.")
		return
	case errors.Is(err, auth.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the user.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleChangeUserRole(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}

	var request changeRoleRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	user, err := h.auth.ChangeUserRole(r.Context(), r.PathValue("id"), request.Role)
	switch {
	case errors.Is(err, auth.ErrInvalidRole):
		writeError(w, http.StatusBadRequest, "invalid_role", "Role must be admin or user.")
		return
	case errors.Is(err, auth.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not change the role.")
		return
	}

	writeJSON(w, http.StatusOK, toAdminUserResponse(user))
}
