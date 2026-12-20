// Package httpapi owns the HTTP mux, middleware and handlers.
package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/notes"
	"github.com/JValtteri/note-light/server/internal/ratelimiter"
)

// Options configure the HTTP API.
type Options struct {
	Auth             *auth.Service
	Notes            *notes.Service
	Setup            *auth.SetupToken // nil when an admin already exists
	Origin           *url.URL
	SourceDir        string
	SessionMaxAge    time.Duration
	SecureCookies    bool
	RequestSizeLimit int64
	Limiter          *ratelimiter.IPLimiter // general limit; nil disables
	AuthLimiter      *ratelimiter.IPLimiter // setup/auth limit; nil disables
	PublicLimiter    *ratelimiter.IPLimiter // public share lookup limit; nil disables
	TrustProxy       bool
}

// Handler is the constructed HTTP handler.
type Handler struct {
	auth             *auth.Service
	notes            *notes.Service
	setup            *auth.SetupToken
	origin           *url.URL
	sourceDir        string
	sessionMaxAge    time.Duration
	secureCookies    bool
	requestSizeLimit int64
	limiter          *ratelimiter.IPLimiter
	authLimiter      *ratelimiter.IPLimiter
	publicLimiter    *ratelimiter.IPLimiter
	trustProxy       bool
}

// New builds the API + static handler.
func New(opts Options) (http.Handler, error) {
	if opts.Auth == nil {
		return nil, errors.New("httpapi: auth service is required")
	}
	if opts.Notes == nil {
		return nil, errors.New("httpapi: notes service is required")
	}
	if opts.Origin == nil {
		return nil, errors.New("httpapi: origin URL is required")
	}
	if opts.SessionMaxAge <= 0 {
		return nil, errors.New("httpapi: session max age must be positive")
	}
	if opts.RequestSizeLimit <= 0 {
		return nil, errors.New("httpapi: request size limit must be positive")
	}

	h := &Handler{
		auth:             opts.Auth,
		notes:            opts.Notes,
		setup:            opts.Setup,
		origin:           opts.Origin,
		sourceDir:        opts.SourceDir,
		sessionMaxAge:    opts.SessionMaxAge,
		secureCookies:    opts.SecureCookies,
		requestSizeLimit: opts.RequestSizeLimit,
		limiter:          opts.Limiter,
		authLimiter:      opts.AuthLimiter,
		publicLimiter:    opts.PublicLimiter,
		trustProxy:       opts.TrustProxy,
	}

	var handler http.Handler = h.routes()
	handler = h.security(handler)
	handler = h.rateLimit(handler)
	return handler, nil
}

func (h *Handler) routes() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("POST /api/setup/{token}", h.handleSetup)
	api.HandleFunc("POST /api/auth/login", h.handleLogin)
	api.HandleFunc("POST /api/auth/logout", h.handleLogout)
	api.HandleFunc("GET /api/auth/session", h.handleSession)
	api.HandleFunc("POST /api/auth/password", h.handleChangePassword)
	api.HandleFunc("POST /api/auth/account/delete", h.handleDeleteAccount)
	api.HandleFunc("POST /api/auth/register/{invite}", h.handleRegister)
	api.HandleFunc("POST /api/auth/reset/{token}", h.handleRedeemPasswordReset)
	api.HandleFunc("POST /api/admin/invites", h.handleMintInvite)
	api.HandleFunc("GET /api/admin/invites", h.handleListInvites)
	api.HandleFunc("DELETE /api/admin/invites/{id}", h.handleRevokeInvite)
	api.HandleFunc("GET /api/admin/shares", h.handleListShares)
	api.HandleFunc("DELETE /api/admin/shares/{note_id}", h.handleRevokeShare)
	api.HandleFunc("GET /api/admin/users", h.handleListUsers)
	api.HandleFunc("PUT /api/admin/users/{id}/role", h.handleChangeUserRole)
	api.HandleFunc("POST /api/admin/users/{id}/reset", h.handleMintUserReset)
	api.HandleFunc("DELETE /api/admin/users/{id}", h.handleDeleteUser)

	api.HandleFunc("GET /api/notes", h.handleListNotes)
	api.HandleFunc("POST /api/notes", h.handleCreateNote)
	api.HandleFunc("GET /api/notes/{id}", h.handleGetNote)
	api.HandleFunc("PUT /api/notes/{id}", h.handleUpdateNote)
	api.HandleFunc("DELETE /api/notes/{id}", h.handleDeleteNote)

	api.HandleFunc("GET /api/public/notes/{token}", h.handlePublicNote)

	api.HandleFunc("/", h.handleAPINotFound)

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/api", api)

	mux.Handle("/css/", fileHandler(h.sourceDir, "/css"))
	mux.Handle("/js/", fileHandler(h.sourceDir, "/js"))
	mux.Handle("/img/", fileHandler(h.sourceDir, "/img"))
	mux.Handle("/assets/", fileHandler(h.sourceDir, "/assets"))

	for _, prefix := range []string{"/s/", "/invite/", "/reset/", "/setup/"} {
		mux.HandleFunc(prefix, h.handleSPA)
	}

	mux.Handle("/", fileHandler(h.sourceDir, ""))
	return mux
}

func (h *Handler) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Static files are not rate-limited; only the API is.
		if !isAPIPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		limiter := h.limiter
		switch {
		case isAuthPath(r.URL.Path):
			limiter = h.authLimiter
		case isPublicPath(r.URL.Path):
			limiter = h.publicLimiter
		}
		if limiter != nil {
			ip := ratelimiter.ClientIP(r, h.trustProxy)
			if !limiter.GetBucket(ip).Allow() {
				writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again later.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func isAuthPath(path string) bool {
	return strings.HasPrefix(path, "/api/setup/") || strings.HasPrefix(path, "/api/auth/")
}

func isPublicPath(path string) bool {
	return strings.HasPrefix(path, "/api/public/")
}
