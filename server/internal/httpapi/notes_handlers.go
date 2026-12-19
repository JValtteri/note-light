package httpapi

import (
	"errors"
	"net/http"

	"github.com/JValtteri/note-light/server/internal/notes"
)

type noteResponse struct {
	ID         string  `json:"id"`
	Text       string  `json:"text"`
	CreatedAt  int64   `json:"created_at"`
	ModifiedAt int64   `json:"modified_at"`
	Revision   int64   `json:"revision"`
	Shared     bool    `json:"shared"`
	ShareToken *string `json:"share_token"`
}

type createNoteRequest struct {
	Text      string `json:"text"`
	CreatedAt int64  `json:"created_at"`
	// Share mints a share token when true; omitted leaves the note unshared.
	Share *bool `json:"share"`
}

type updateNoteRequest struct {
	Text         string `json:"text"`
	BaseRevision int64  `json:"base_revision"`
	// Share is tri-state: omitted leaves sharing untouched, true shares,
	// false revokes.
	Share *bool `json:"share"`
}

func (h *Handler) handleListNotes(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}

	found, err := h.notes.List(r.Context(), user.ID)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	response := make([]noteResponse, 0, len(found))
	for _, note := range found {
		response = append(response, toNoteResponse(note))
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) handleGetNote(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}

	note, err := h.notes.Get(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		writeNoteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toNoteResponse(note))
}

func (h *Handler) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}

	var request createNoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	// Any client-supplied id is ignored; the body type has no id field.
	note, err := h.notes.Create(
		r.Context(), user.ID, request.Text, request.CreatedAt, request.Share)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toNoteResponse(note))
}

func (h *Handler) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}

	var request updateNoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.BaseRevision <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_revision", "base_revision is required.")
		return
	}

	note, err := h.notes.Update(
		r.Context(), user.ID, r.PathValue("id"), request.Text, request.BaseRevision, request.Share)
	if err != nil {
		writeNoteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toNoteResponse(note))
}

func (h *Handler) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUser(w, r)
	if !ok {
		return
	}

	if err := h.notes.Delete(r.Context(), user.ID, r.PathValue("id")); err != nil {
		writeNoteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeNoteError(w http.ResponseWriter, err error) {
	var conflict *notes.RevisionConflictError
	switch {
	case errors.As(err, &conflict):
		// The design returns the current server note, not the error envelope.
		writeJSON(w, http.StatusConflict, toNoteResponse(conflict.Current))
	case errors.Is(err, notes.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Note not found.")
	case errors.Is(err, notes.ErrInvalidTimestamp):
		writeError(w, http.StatusBadRequest, "invalid_timestamp",
			"created_at must be a unix millisecond timestamp.")
	case errors.Is(err, notes.ErrTextTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "Note text is too large.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not complete the request.")
	}
}

func toNoteResponse(note notes.Note) noteResponse {
	return noteResponse{
		ID:         note.ID,
		Text:       note.Text,
		CreatedAt:  note.CreatedAt,
		ModifiedAt: note.ModifiedAt,
		Revision:   note.Revision,
		Shared:     note.Shared,
		ShareToken: note.ShareToken,
	}
}
