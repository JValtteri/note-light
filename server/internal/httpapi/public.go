package httpapi

import (
	"net/http"
)

// publicNoteResponse is the only body the public endpoint ever returns: the
// shared note's text and modification time, nothing else. No ID, owner,
// creation date or revision leak through here.
type publicNoteResponse struct {
	Text       string `json:"text"`
	ModifiedAt int64  `json:"modified_at"`
}

// handlePublicNote serves the read-only shared note behind a share token. It
// never looks at the session cookie: the token alone is the credential. The
// route is rate-limited per IP by the PublicLimiter.
func (h *Handler) handlePublicNote(w http.ResponseWriter, r *http.Request) {
	writePublicHeaders(w)

	public, err := h.notes.PublicNote(r.Context(), r.PathValue("token"))
	if err != nil {
		// Unknown, revoked or deleted tokens all get the same opaque 404.
		writeError(w, http.StatusNotFound, "not_found", "Note not found.")
		return
	}
	writeJSON(w, http.StatusOK, publicNoteResponse{
		Text:       public.Text,
		ModifiedAt: public.ModifiedAt,
	})
}

// writePublicHeaders marks every response of the public surface as
// unindexable, referrer-free and uncacheable.
func writePublicHeaders(w http.ResponseWriter) {
	header := w.Header()
	header.Set("X-Robots-Tag", "noindex, nofollow")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", "no-store")
}
