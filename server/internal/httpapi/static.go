package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"
)

func fileHandler(sourceDir, prefix string) http.Handler {
	dir := filepath.Join(sourceDir, strings.TrimSuffix(prefix, "/"))
	fileServer := http.FileServer(http.Dir(dir))
	return http.StripPrefix(prefix, fileServer)
}

// handleSPA serves index.html so the client can switch on the pathname for the
// view prefixes. The token-gated prefixes (/s/, /invite/, /reset/, /setup/)
// get the public surface's protective headers on top of no-store.
func (h *Handler) handleSPA(w http.ResponseWriter, r *http.Request) {
	writePublicHeaders(w)
	http.ServeFile(w, r, filepath.Join(h.sourceDir, "index.html"))
}
