package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/JValtteri/note-light/server/internal/store"
)

const defaultInviteTTL = 7 * 24 * time.Hour

var (
	// ErrInviteInvalid means the invite token is unknown or has been revoked.
	ErrInviteInvalid = errors.New("invite invalid")
	// ErrInviteExpired means the invite exists but has expired.
	ErrInviteExpired = errors.New("invite expired")
	// ErrInviteUsed means the invite has already been redeemed.
	ErrInviteUsed = errors.New("invite used")
	// ErrInviteNotFound means the invite to revoke does not exist.
	ErrInviteNotFound = errors.New("invite not found")
)

// Invite is the admin-visible metadata of an invite. It never carries the token
// or its hash.
type Invite struct {
	ID                string
	CreatedBy         string
	CreatedByUsername string
	CreatedAt         int64
	ExpiresAt         int64
}

// CreatedInvite is a freshly minted invite and its raw token. The raw token is
// returned exactly once, so the caller must show it immediately.
type CreatedInvite struct {
	Invite Invite
	Token  string
}

// mintInviteTokenHash hashes a raw invite token for storage. Invite tokens are
// stored hashed because they grant account creation.
func mintInviteTokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// MintInvite creates a single-use invite that expires after the configured TTL.
// The raw token is returned once; the database only holds its SHA-256 hash.
func (s *Service) MintInvite(ctx context.Context, creatorID string) (CreatedInvite, error) {
	token, err := GenerateToken()
	if err != nil {
		return CreatedInvite{}, err
	}
	id, err := GenerateUserID()
	if err != nil {
		return CreatedInvite{}, err
	}

	now := s.now()
	row := store.Invite{
		ID:        id,
		TokenHash: mintInviteTokenHash(token),
		CreatedBy: creatorID,
		CreatedAt: now.UnixMilli(),
		ExpiresAt: now.Add(s.inviteTTL).UnixMilli(),
	}
	if err := s.store.CreateInvite(ctx, row); err != nil {
		return CreatedInvite{}, err
	}

	return CreatedInvite{
		Token: token,
		Invite: Invite{
			ID:        row.ID,
			CreatedBy: row.CreatedBy,
			CreatedAt: row.CreatedAt,
			ExpiresAt: row.ExpiresAt,
		},
	}, nil
}

// ListPendingInvites returns unused, unexpired invites with their creator's
// username. Tokens are never included.
func (s *Service) ListPendingInvites(ctx context.Context) ([]Invite, error) {
	rows, err := s.store.ListPendingInvites(ctx, s.now().UnixMilli())
	if err != nil {
		return nil, err
	}
	invites := make([]Invite, 0, len(rows))
	for _, row := range rows {
		invites = append(invites, Invite{
			ID:                row.ID,
			CreatedBy:         row.CreatedBy,
			CreatedByUsername: row.CreatedByUsername,
			CreatedAt:         row.CreatedAt,
			ExpiresAt:         row.ExpiresAt,
		})
	}
	return invites, nil
}

// RevokeInvite deletes an invite, killing its link immediately.
func (s *Service) RevokeInvite(ctx context.Context, id string) error {
	if err := s.store.DeleteInvite(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrInviteNotFound
		}
		return err
	}
	return nil
}

// Register redeems an invite and creates a regular user plus a session. The
// invite check, user insert and used_at update share one BEGIN IMMEDIATE
// transaction, so a username collision aborts without consuming the invite.
func (s *Service) Register(ctx context.Context, inviteToken, username, password string) (CreatedSession, error) {
	normalized, folded, err := ValidateUsername(username, s.minUsernameLength, s.maxUsernameLength)
	if err != nil {
		return CreatedSession{}, err
	}
	if err := ValidatePassword(password, s.minPasswordLength, s.maxPasswordLength); err != nil {
		return CreatedSession{}, err
	}
	encoded, err := HashPassword(password, s.hash)
	if err != nil {
		return CreatedSession{}, err
	}
	id, err := GenerateUserID()
	if err != nil {
		return CreatedSession{}, err
	}

	now := s.now()
	row := store.User{
		ID:             id,
		Username:       normalized,
		UsernameFolded: folded,
		PasswordHash:   encoded,
		Role:           RoleUser,
		CreatedAt:      now.UnixMilli(),
	}
	if err := s.store.RedeemInvite(ctx, mintInviteTokenHash(inviteToken), row, now.UnixMilli()); err != nil {
		return CreatedSession{}, mapInviteError(err)
	}

	created, err := s.CreateSession(ctx, row.ID)
	if err != nil {
		return CreatedSession{}, err
	}
	created.Session.User = toPublicUser(row)
	return created, nil
}

func mapInviteError(err error) error {
	switch {
	case errors.Is(err, store.ErrInviteUsed):
		return ErrInviteUsed
	case errors.Is(err, store.ErrInviteExpired):
		return ErrInviteExpired
	case errors.Is(err, store.ErrInviteInvalid):
		return ErrInviteInvalid
	case errors.Is(err, store.ErrUsernameTaken):
		return ErrUsernameTaken
	default:
		return err
	}
}
