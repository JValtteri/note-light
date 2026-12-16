package store

import (
	"context"
	"database/sql"
	"errors"
)

var (
	// ErrInviteInvalid is returned when an invite token is unknown or revoked.
	ErrInviteInvalid = errors.New("invite invalid")
	// ErrInviteExpired is returned when an invite exists but has expired.
	ErrInviteExpired = errors.New("invite expired")
	// ErrInviteUsed is returned when an invite has already been redeemed.
	ErrInviteUsed = errors.New("invite used")
)

// Invite is an invite row as stored in SQLite. TokenHash is never populated by
// list queries, so the admin list cannot leak the stored secret.
type Invite struct {
	ID                string
	TokenHash         []byte
	CreatedBy         string
	CreatedByUsername string
	CreatedAt         int64
	ExpiresAt         int64
	UsedAt            *int64
}

// CreateInvite inserts an invite row.
func (s *Store) CreateInvite(ctx context.Context, invite Invite) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO invites (id, token_hash, created_by, created_at, expires_at, used_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		invite.ID, invite.TokenHash, invite.CreatedBy, invite.CreatedAt, invite.ExpiresAt, invite.UsedAt)
	return err
}

// ListPendingInvites returns unused invites that have not expired at now,
// newest first, with the creator's username. It never selects token_hash.
func (s *Store) ListPendingInvites(ctx context.Context, now int64) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT i.id, i.created_by, u.username, i.created_at, i.expires_at
FROM invites i
JOIN users u ON u.id = i.created_by
WHERE i.used_at IS NULL AND i.expires_at > ?
ORDER BY i.created_at DESC, i.id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	invites := []Invite{}
	for rows.Next() {
		var invite Invite
		if err := rows.Scan(
			&invite.ID, &invite.CreatedBy, &invite.CreatedByUsername,
			&invite.CreatedAt, &invite.ExpiresAt,
		); err != nil {
			return nil, err
		}
		invites = append(invites, invite)
	}
	return invites, rows.Err()
}

// DeleteInvite removes an invite by ID. A missing row returns ErrNotFound.
func (s *Store) DeleteInvite(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM invites WHERE id = ?", id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// RedeemInvite checks, consumes and redeems an invite in one BEGIN IMMEDIATE
// transaction: the invite must be unused and unexpired at now, then the user is
// inserted and used_at is set. Any failure rolls back, so a username collision
// leaves the invite unused.
func (s *Store) RedeemInvite(ctx context.Context, tokenHash []byte, user User, now int64) error {
	return s.withImmediate(ctx, func(conn *sql.Conn) error {
		var (
			id        string
			expiresAt int64
			usedAt    sql.NullInt64
		)
		err := conn.QueryRowContext(ctx, `
SELECT id, expires_at, used_at FROM invites WHERE token_hash = ?`, tokenHash).
			Scan(&id, &expiresAt, &usedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInviteInvalid
		}
		if err != nil {
			return err
		}
		if usedAt.Valid {
			return ErrInviteUsed
		}
		if expiresAt <= now {
			return ErrInviteExpired
		}

		if _, err := conn.ExecContext(ctx, insertUserSQL,
			user.ID, user.Username, user.UsernameFolded, user.PasswordHash, user.Role, user.CreatedAt, user.LastLoginAt); err != nil {
			return classifyUserInsert(err)
		}

		res, err := conn.ExecContext(ctx, `
UPDATE invites SET used_at = ? WHERE id = ? AND used_at IS NULL`, now, id)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return ErrInviteUsed
		}
		return nil
	})
}
