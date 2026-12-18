package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/JValtteri/note-light/server/internal/store"
)

const (
	// RoleAdmin can manage accounts, invites, resets and shares.
	RoleAdmin = "admin"
	// RoleUser owns notes and shares.
	RoleUser = "user"
)

// User is the public shape of an account, without the password hash.
type User struct {
	ID        string
	Username  string
	Role      string
	CreatedAt int64
}

// Session is a signed-in user plus the session expiry.
type Session struct {
	User      User
	ExpiresAt int64
}

// CreatedSession is a newly created session and its raw cookie token.
type CreatedSession struct {
	Session Session
	Token   string
}

// Config configures the auth service.
type Config struct {
	MinUsernameLength int
	MaxUsernameLength int
	MinPasswordLength int
	MaxPasswordLength int
	Hash              HashParams
	SessionMaxAge     time.Duration
	// InviteTTL is how long a minted invite stays redeemable. Zero means seven
	// days.
	InviteTTL time.Duration
	// ResetTTL is how long a minted password reset stays redeemable. Zero
	// means one hour.
	ResetTTL time.Duration
	// Now can be replaced in tests. Nil means time.Now.
	Now func() time.Time
}

// Service owns user, password and session operations.
type Service struct {
	store             *store.Store
	minUsernameLength int
	maxUsernameLength int
	minPasswordLength int
	maxPasswordLength int
	hash              HashParams
	sessionMaxAge     time.Duration
	inviteTTL         time.Duration
	resetTTL          time.Duration
	now               func() time.Time
}

// NewService creates an auth service backed by st.
func NewService(st *store.Store, cfg Config) *Service {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	maxAge := cfg.SessionMaxAge
	if maxAge <= 0 {
		maxAge = 30 * 24 * time.Hour
	}
	inviteTTL := cfg.InviteTTL
	if inviteTTL <= 0 {
		inviteTTL = defaultInviteTTL
	}
	resetTTL := cfg.ResetTTL
	if resetTTL <= 0 {
		resetTTL = defaultResetTTL
	}
	return &Service{
		store:             st,
		minUsernameLength: cfg.MinUsernameLength,
		maxUsernameLength: cfg.MaxUsernameLength,
		minPasswordLength: cfg.MinPasswordLength,
		maxPasswordLength: cfg.MaxPasswordLength,
		hash:              cfg.Hash,
		sessionMaxAge:     maxAge,
		inviteTTL:         inviteTTL,
		resetTTL:          resetTTL,
		now:               now,
	}
}

// SetupTokenForStartup returns a fresh setup token when no admin exists, and
// nil when an admin already exists. It is the single startup rule from the
// design, kept here so it is testable without launching a server.
func SetupTokenForStartup(ctx context.Context, st *store.Store) (*SetupToken, error) {
	admins, err := st.CountAdmins(ctx)
	if err != nil {
		return nil, err
	}
	if admins > 0 {
		return nil, nil
	}
	return NewSetupToken()
}

// GenerateUserID returns the 128-bit random base64url user ID from the design
// (22 characters).
func GenerateUserID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate user id: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// CreateAdmin creates the first admin. It returns ErrAdminExists when an admin
// already exists and ErrUsernameTaken on a folded-username collision.
func (s *Service) CreateAdmin(ctx context.Context, username, password string) (User, error) {
	normalized, folded, err := ValidateUsername(username, s.minUsernameLength, s.maxUsernameLength)
	if err != nil {
		return User{}, err
	}
	if err := ValidatePassword(password, s.minPasswordLength, s.maxPasswordLength); err != nil {
		return User{}, err
	}
	encoded, err := HashPassword(password, s.hash)
	if err != nil {
		return User{}, err
	}
	id, err := GenerateUserID()
	if err != nil {
		return User{}, err
	}

	row := store.User{
		ID:             id,
		Username:       normalized,
		UsernameFolded: folded,
		PasswordHash:   encoded,
		Role:           RoleAdmin,
		CreatedAt:      s.now().UnixMilli(),
	}
	if err := s.store.CreateAdminIfNone(ctx, row); err != nil {
		return User{}, mapStoreError(err)
	}
	return toPublicUser(row), nil
}

// Setup validates the setup token and credentials, creates the admin and a
// session. A rejected username collision does not consume the token.
func (s *Service) Setup(ctx context.Context, setup *SetupToken, token, username, password string) (CreatedSession, error) {
	if !setup.Valid(token) {
		return CreatedSession{}, ErrSetupTokenInvalid
	}

	user, err := s.CreateAdmin(ctx, username, password)
	if err != nil {
		return CreatedSession{}, err
	}
	if !setup.Consume(token) {
		// Another request won the race after the admin was created. The admin
		// exists now, so this setup link is no longer usable.
		return CreatedSession{}, ErrSetupTokenInvalid
	}

	created, err := s.CreateSession(ctx, user.ID)
	if err != nil {
		return CreatedSession{}, err
	}
	created.Session.User = user
	return created, nil
}

// CreateSession creates a hashed session row and returns the raw cookie token.
func (s *Service) CreateSession(ctx context.Context, userID string) (CreatedSession, error) {
	raw, err := GenerateToken()
	if err != nil {
		return CreatedSession{}, err
	}
	now := s.now()
	expiresAt := now.Add(s.sessionMaxAge)

	session := store.Session{
		TokenHash: SessionTokenHash(raw),
		UserID:    userID,
		CreatedAt: now.UnixMilli(),
		ExpiresAt: expiresAt.UnixMilli(),
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return CreatedSession{}, err
	}
	return CreatedSession{
		Token: raw,
		Session: Session{
			ExpiresAt: session.ExpiresAt,
		},
	}, nil
}

// Login verifies a username/password pair and creates a fresh session. It
// always rotates: any session behind currentToken is deleted first, expired
// sessions are pruned, then a new 256-bit token is issued. Unknown usernames
// and wrong passwords both return ErrInvalidCredentials.
func (s *Service) Login(ctx context.Context, username, password, currentToken string) (CreatedSession, error) {
	user, err := s.store.GetUserByFoldedUsername(ctx, FoldUsername(username))
	if errors.Is(err, store.ErrNotFound) {
		return CreatedSession{}, ErrInvalidCredentials
	}
	if err != nil {
		return CreatedSession{}, err
	}

	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		// A malformed stored hash is a server problem, not a bad password.
		return CreatedSession{}, err
	}
	if !ok {
		return CreatedSession{}, ErrInvalidCredentials
	}

	if currentToken != "" {
		if err := s.store.DeleteSession(ctx, SessionTokenHash(currentToken)); err != nil {
			return CreatedSession{}, err
		}
	}
	if _, err := s.PruneExpiredSessions(ctx); err != nil {
		return CreatedSession{}, err
	}

	now := s.now()
	if err := s.store.SetLastLogin(ctx, user.ID, now.UnixMilli()); err != nil {
		return CreatedSession{}, err
	}

	created, err := s.CreateSession(ctx, user.ID)
	if err != nil {
		return CreatedSession{}, err
	}
	v := now.UnixMilli()
	user.LastLoginAt = &v
	created.Session.User = toPublicUser(user)
	return created, nil
}

// Logout deletes the session behind token. It is idempotent: an empty or
// already-deleted token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, SessionTokenHash(token))
}

// LookupSession resolves a raw session token. Expired sessions are deleted and
// reported as ErrSessionInvalid.
func (s *Service) LookupSession(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrSessionInvalid
	}
	tokenHash := SessionTokenHash(token)
	row, err := s.store.GetSessionUser(ctx, tokenHash)
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrSessionInvalid
	}
	if err != nil {
		return Session{}, err
	}

	if row.Session.ExpiresAt <= s.now().UnixMilli() {
		_ = s.store.DeleteSession(ctx, tokenHash)
		return Session{}, ErrSessionInvalid
	}

	return Session{
		User:      toPublicUser(row.User),
		ExpiresAt: row.Session.ExpiresAt,
	}, nil
}

// PruneExpiredSessions removes expired sessions. It is called at startup.
func (s *Service) PruneExpiredSessions(ctx context.Context) (int64, error) {
	return s.store.DeleteExpiredSessions(ctx, s.now().UnixMilli())
}

// ValidateUsername exposes username validation with this service's limits.
func (s *Service) ValidateUsername(username string) (string, string, error) {
	return ValidateUsername(username, s.minUsernameLength, s.maxUsernameLength)
}

// ValidatePassword exposes password validation with this service's limits.
func (s *Service) ValidatePassword(password string) error {
	return ValidatePassword(password, s.minPasswordLength, s.maxPasswordLength)
}

func toPublicUser(u store.User) User {
	return User{
		ID:        u.ID,
		Username:  u.Username,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}

func mapStoreError(err error) error {
	switch {
	case errors.Is(err, store.ErrUsernameTaken):
		return ErrUsernameTaken
	case errors.Is(err, store.ErrAdminExists):
		return ErrAdminExists
	case errors.Is(err, store.ErrNotFound):
		return ErrUserNotFound
	default:
		return err
	}
}

// ChangePassword validates the current password, sets a new password hash,
// invalidates all other sessions for the user, and creates a fresh current
// session. The raw current session token is required so it can be rotated.
func (s *Service) ChangePassword(ctx context.Context, userID, currentToken, currentPassword, newPassword string) (CreatedSession, error) {
	if err := s.ValidatePassword(newPassword); err != nil {
		return CreatedSession{}, err
	}
	user, err := s.store.GetUserByID(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return CreatedSession{}, ErrUserNotFound
	}
	if err != nil {
		return CreatedSession{}, err
	}
	ok, err := VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil {
		return CreatedSession{}, err
	}
	if !ok {
		return CreatedSession{}, ErrInvalidCredentials
	}

	encoded, err := HashPassword(newPassword, s.hash)
	if err != nil {
		return CreatedSession{}, err
	}
	if err := s.store.UpdateUserPassword(ctx, userID, encoded); err != nil {
		return CreatedSession{}, mapStoreError(err)
	}
	if _, err := s.store.DeleteUserSessions(ctx, userID); err != nil {
		return CreatedSession{}, err
	}

	created, err := s.CreateSession(ctx, userID)
	if err != nil {
		return CreatedSession{}, err
	}
	created.Session.User = toPublicUser(user)
	return created, nil
}

// DeleteOwnAccount verifies the current password and hard-deletes the user.
// Cascades remove notes, shares, sessions, invites and resets.
func (s *Service) DeleteOwnAccount(ctx context.Context, userID, password string) error {
	user, err := s.store.GetUserByID(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidCredentials
	}
	if err := s.store.DeleteUser(ctx, userID); err != nil {
		return mapStoreError(err)
	}
	return nil
}
