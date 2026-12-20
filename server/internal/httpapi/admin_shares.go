package httpapi

import "net/http"

type adminShareResponse struct {
	NoteID    string `json:"note_id"`
	Username  string `json:"username"`
	CreatedAt int64  `json:"created_at"`
}

func (h *Handler) handleListShares(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}

	shares, err := h.notes.ListShares(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load shares.")
		return
	}

	body := make([]adminShareResponse, 0, len(shares))
	for _, share := range shares {
		body = append(body, adminShareResponse{
			NoteID:    share.NoteID,
			Username:  share.Username,
			CreatedAt: share.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *Handler) handleRevokeShare(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}

	if err := h.notes.RevokeShare(r.Context(), r.PathValue("note_id")); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not revoke the share.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
