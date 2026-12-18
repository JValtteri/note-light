package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/JValtteri/note-light/server/internal/store"
)

const defaultResetTTL = time.Hour

var (
	// ErrResetInvalid means the password reset token is unknown.
	ErrResetInvalid = errors.New("reset invalid")
	// ErrResetExpired means the password reset has expired.
	ErrResetExpired = errors.New("reset expired")
	// ErrResetUsed means the password reset has already been redeemed.
	ErrResetUsed = errors.New("reset used")
)

// CreatedPasswordReset is a freshly minted password reset and its raw token.
// The raw token is returned exactly once, so the caller must show it
// immediately; the database only holds its SHA-256 hash.
type CreatedPasswordReset struct {
	Token     string
	ExpiresAt int64
}

// resetTokenHash hashes a raw password reset token for storage. Reset tokens
// are stored hashed because they grant account access.
func resetTokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// MintPasswordReset creates a single-use password reset for a user that
// expires after the configured TTL (one hour by default). The raw token is
// returned once; the database only holds its SHA-256 hash.
func (s *Service) MintPasswordReset(ctx context.Context, userID string) (CreatedPasswordReset, error) {
	token, err := GenerateToken()
	if err != nil {
		return CreatedPasswordReset{}, err
	}

	now := s.now()
	row := store.PasswordReset{
		TokenHash: resetTokenHash(token),
		UserID:    userID,
		CreatedAt: now.UnixMilli(),
		ExpiresAt: now.Add(s.resetTTL).UnixMilli(),
	}
	if err := s.store.CreatePasswordReset(ctx, row); err != nil {
		return CreatedPasswordReset{}, err
	}

	return CreatedPasswordReset{
		Token:     token,
		ExpiresAt: row.ExpiresAt,
	}, nil
}

// RedeemPasswordReset validates the new password, updates the user's password
// hash, deletes all of that user's sessions and marks the reset used in one
// transaction. It does not sign the user in. A failed validation leaves the
// token usable, so the user can retry with a valid password.
func (s *Service) RedeemPasswordReset(ctx context.Context, token, newPassword string) error {
	if err := s.ValidatePassword(newPassword); err != nil {
		return err
	}
	encoded, err := HashPassword(newPassword, s.hash)
	if err != nil {
		return err
	}

	if err := s.store.RedeemPasswordReset(ctx, resetTokenHash(token), encoded, s.now().UnixMilli()); err != nil {
		return mapResetError(err)
	}
	return nil
}

// MintAdminRecoveryReset implements the -recover-admin startup rule: when an
// admin exists, it mints a password reset for the oldest one and returns the
// raw token. When no admin exists it returns nil, so the caller falls back to
// normal startup and prints the setup link instead.
func (s *Service) MintAdminRecoveryReset(ctx context.Context) (*CreatedPasswordReset, error) {
	admin, err := s.store.OldestAdmin(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	created, err := s.MintPasswordReset(ctx, admin.ID)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func mapResetError(err error) error {
	switch {
	case errors.Is(err, store.ErrResetUsed):
		return ErrResetUsed
	case errors.Is(err, store.ErrResetExpired):
		return ErrResetExpired
	case errors.Is(err, store.ErrResetInvalid):
		return ErrResetInvalid
	default:
		return err
	}
}
