package store

import (
	"context"
	"database/sql"
	"errors"
)

var (
	// ErrResetInvalid is returned when a password reset token is unknown.
	ErrResetInvalid = errors.New("reset invalid")
	// ErrResetExpired is returned when a password reset exists but has expired.
	ErrResetExpired = errors.New("reset expired")
	// ErrResetUsed is returned when a password reset has already been redeemed.
	ErrResetUsed = errors.New("reset used")
)

// PasswordReset is a password reset row as stored in SQLite. TokenHash holds
// only SHA-256(token), so the raw token can never leak from the database.
type PasswordReset struct {
	TokenHash []byte
	UserID    string
	CreatedAt int64
	ExpiresAt int64
	UsedAt    *int64
}

// CreatePasswordReset inserts a password reset row.
func (s *Store) CreatePasswordReset(ctx context.Context, reset PasswordReset) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO password_resets (token_hash, user_id, created_at, expires_at, used_at)
VALUES (?, ?, ?, ?, ?)`,
		reset.TokenHash, reset.UserID, reset.CreatedAt, reset.ExpiresAt, reset.UsedAt)
	return err
}

// RedeemPasswordReset updates the user's password hash, deletes all of that
// user's sessions and marks the reset used in one BEGIN IMMEDIATE transaction:
// the token must be unused and unexpired at now. Any failure rolls back, so a
// failed validation leaves the token usable and single-use holds.
func (s *Store) RedeemPasswordReset(ctx context.Context, tokenHash []byte, passwordHash string, now int64) error {
	return s.withImmediate(ctx, func(conn *sql.Conn) error {
		var (
			userID    string
			expiresAt int64
			usedAt    sql.NullInt64
		)
		err := conn.QueryRowContext(ctx, `
SELECT user_id, expires_at, used_at FROM password_resets WHERE token_hash = ?`, tokenHash).
			Scan(&userID, &expiresAt, &usedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrResetInvalid
		}
		if err != nil {
			return err
		}
		if usedAt.Valid {
			return ErrResetUsed
		}
		if expiresAt <= now {
			return ErrResetExpired
		}

		res, err := conn.ExecContext(ctx,
			"UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, userID)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return ErrResetInvalid
		}

		if _, err := conn.ExecContext(ctx,
			"DELETE FROM sessions WHERE user_id = ?", userID); err != nil {
			return err
		}

		marked, err := conn.ExecContext(ctx, `
UPDATE password_resets SET used_at = ? WHERE token_hash = ? AND used_at IS NULL`, now, tokenHash)
		if err != nil {
			return err
		}
		count, err := marked.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrResetUsed
		}
		return nil
	})
}

// OldestAdmin returns the admin user created earliest, tie-broken by user ID.
// It returns ErrNotFound when no admin exists.
func (s *Store) OldestAdmin(ctx context.Context) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE role = 'admin' ORDER BY created_at ASC, id ASC LIMIT 1"))
}
