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
// four view prefixes.
func (h *Handler) handleSPA(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, filepath.Join(h.sourceDir, "index.html"))
}
