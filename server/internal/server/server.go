package server

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
	c "github.com/JValtteri/note-light/server/internal/config"
	"github.com/JValtteri/note-light/server/internal/httpapi"
	"github.com/JValtteri/note-light/server/internal/notes"
	"github.com/JValtteri/note-light/server/internal/ratelimiter"
	"github.com/JValtteri/note-light/server/internal/store"
)

func Server() {
	recoverAdmin := flag.Bool("recover-admin", false,
		"mint a one-hour password-reset link for the oldest admin at startup")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer stop()

	c.LoadConfig(c.CONFIG_FILE)

	origin, err := c.OriginURL(c.CONFIG.ORIGIN_URL)
	if err != nil {
		log.Fatalf("Invalid ORIGIN_URL: %v", err)
	}

	st, err := store.Open(c.CONFIG.DB_FILE_NAME)
	if err != nil {
		log.Fatalf("Database error: %v", err)
	}
	defer st.Close()

	authService := auth.NewService(st, auth.Config{
		MinUsernameLength: c.CONFIG.MIN_USERNAME_LENGTH,
		MaxUsernameLength: c.CONFIG.MAX_USERNAME_LENGTH,
		MinPasswordLength: c.CONFIG.MIN_PASSWORD_LENGTH,
		MaxPasswordLength: c.CONFIG.MAX_PASSWORD_LENGTH,
		Hash: auth.HashParams{
			Memory:      c.CONFIG.HASH_MEMORY,
			Iterations:  c.CONFIG.HASH_ITERATIONS,
			Parallelism: c.CONFIG.HASH_PARALLELISM,
		},
		SessionMaxAge: time.Duration(c.CONFIG.MAX_SESSION_AGE) * time.Second,
		InviteTTL:     time.Duration(c.CONFIG.INVITE_TTL_HOURS) * time.Hour,
		ResetTTL:      time.Duration(c.CONFIG.RESET_TTL_MINUTES) * time.Minute,
	})

	if _, err := authService.PruneExpiredSessions(ctx); err != nil {
		log.Printf("Could not prune expired sessions: %v", err)
	}

	if *recoverAdmin {
		link, err := adminRecoveryLink(ctx, authService, c.CONFIG.ORIGIN_URL)
		if err != nil {
			log.Fatalf("Could not mint an admin recovery link: %v", err)
		}
		if link != "" {
			// Only the URL is logged, never the token or any password.
			log.Printf("Recover: %s", link)
		}
	}

	setupToken, err := auth.SetupTokenForStartup(ctx, st)
	if err != nil {
		log.Fatalf("Could not check for an admin: %v", err)
	}
	if setupToken != nil {
		log.Printf("Setup: %s", setupToken.URL(c.CONFIG.ORIGIN_URL))
	}

	// Secure cookies when the server terminates TLS itself, or when the public
	// origin is HTTPS (TLS terminated by a reverse proxy in front of Note Light).
	secureCookies := c.CONFIG.ENABLE_TLS || origin.Scheme == "https"

	notesService := notes.NewService(st, notes.Config{
		MaxTextBytes: c.CONFIG.REQUEST_SIZE_LIMIT,
	})

	handler, err := httpapi.New(httpapi.Options{
		Auth:             authService,
		Notes:            notesService,
		Setup:            setupToken,
		Origin:           origin,
		SourceDir:        c.CONFIG.SOURCE_DIR,
		SessionMaxAge:    time.Duration(c.CONFIG.MAX_SESSION_AGE) * time.Second,
		SecureCookies:    secureCookies,
		RequestSizeLimit: c.CONFIG.REQUEST_SIZE_LIMIT,
		Limiter:          newIPLimiter(c.CONFIG.RATE_LIMIT_PER_MINUTE, c.CONFIG),
		AuthLimiter:      newIPLimiter(c.CONFIG.RATE_LIMIT_PER_MINUTE/2, c.CONFIG),
		PublicLimiter:    newIPLimiter(c.CONFIG.RATE_LIMIT_PER_MINUTE, c.CONFIG),
		TrustProxy:       c.CONFIG.TRUST_PROXY,
	})
	if err != nil {
		log.Fatalf("HTTP setup error: %v", err)
	}

	go start(newServer(handler, c.CONFIG.SERVER_PORT))

	<-ctx.Done() // Wait for Ctrl+C or other stop signal
}

func newIPLimiter(tokensPerMinute float64, cfg c.Config) *ratelimiter.IPLimiter {
	return ratelimiter.NewIPLimiterRule(ratelimiter.RateLimiterConfig{
		MaxTokens:       tokensPerMinute + cfg.RATE_LIMIT_BURST,
		TokensPerMinute: tokensPerMinute,
		ResetMinutes:    cfg.RATE_LIMIT_RESET_MINUTES,
		AlertLimit:      cfg.RATE_LIMIT_ALERT,
	})
}

// adminRecoveryLink implements the -recover-admin startup rule: it mints a
// one-hour password reset for the oldest admin and returns its URL, or "" when
// no admin exists so the caller falls back to normal startup. Only the URL is
// ever returned or logged, never the raw token on its own.
func adminRecoveryLink(ctx context.Context, authService *auth.Service, originURL string) (string, error) {
	created, err := authService.MintAdminRecoveryReset(ctx)
	if err != nil {
		return "", err
	}
	if created == nil {
		return "", nil
	}
	return strings.TrimRight(originURL, "/") + "/reset/" + created.Token, nil
}

func start(srv *http.Server) {
	log.Println("Server UP")
	if c.CONFIG.ENABLE_TLS {
		err := startTLS(srv)
		log.Fatal(err)
	} else {
		err := startNonTLS(srv)
		log.Fatal(err)
	}
}

func startTLS(srv *http.Server) error {
	err := srv.ListenAndServeTLS(
		c.CONFIG.CERT_FILE,
		c.CONFIG.PRIVATE_KEY_FILE,
	)
	return err
}

func startNonTLS(srv *http.Server) error {
	err := srv.ListenAndServe()
	return err
}

func newServer(handler http.Handler, port string) *http.Server {
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%v", port),
		Handler:      handler,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 3 * time.Second,
		IdleTimeout:  5 * time.Second,
		ErrorLog:     nil, // nil = uses standard log package
	}
	return srv
}
