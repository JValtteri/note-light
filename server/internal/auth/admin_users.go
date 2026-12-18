package auth

import (
	"context"
	"errors"

	"github.com/JValtteri/note-light/server/internal/store"
)

var (
	// ErrUserNotFound means the target user does not exist.
	ErrUserNotFound = errors.New("user not found")
	// ErrSelfDelete means an admin attempted to delete their own account through
	// the admin directory. Self-service deletion is a separate flow.
	ErrSelfDelete = errors.New("self delete forbidden")
	// ErrInvalidRole means the requested role is not supported.
	ErrInvalidRole = errors.New("invalid role")
)

// AdminUser is the admin directory view of a user. It never carries note text.
type AdminUser struct {
	ID                 string
	Username           string
	Role               string
	CreatedAt          int64
	LastLoginAt        *int64
	NoteCount          int
	SharedCount        int
	PendingInviteCount int
}

// GetUserByID returns the public user for an ID.
func (s *Service) GetUserByID(ctx context.Context, id string) (User, error) {
	user, err := s.store.GetUserByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, err
	}
	return toPublicUser(user), nil
}

// ListUsers returns every user with admin-directory counts.
func (s *Service) ListUsers(ctx context.Context) ([]AdminUser, error) {
	rows, err := s.store.ListUsers(ctx, s.now().UnixMilli())
	if err != nil {
		return nil, err
	}
	users := make([]AdminUser, 0, len(rows))
	for _, row := range rows {
		users = append(users, AdminUser{
			ID:                 row.ID,
			Username:           row.Username,
			Role:               row.Role,
			CreatedAt:          row.CreatedAt,
			LastLoginAt:        row.LastLoginAt,
			NoteCount:          row.NoteCount,
			SharedCount:        row.SharedCount,
			PendingInviteCount: row.PendingInviteCount,
		})
	}
	return users, nil
}

// DeleteUser hard-deletes a user and cascades their data. Admins may not
// delete their own account through this endpoint.
func (s *Service) DeleteUser(ctx context.Context, actorID, targetID string) error {
	if actorID == targetID {
		return ErrSelfDelete
	}
	if err := s.store.DeleteUser(ctx, targetID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrUserNotFound
		}
		return err
	}
	return nil
}

// ChangeUserRole sets a user's role to admin or user.
func (s *Service) ChangeUserRole(ctx context.Context, targetID, role string) (AdminUser, error) {
	if role != RoleAdmin && role != RoleUser {
		return AdminUser{}, ErrInvalidRole
	}
	if err := s.store.SetUserRole(ctx, targetID, role); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return AdminUser{}, ErrUserNotFound
		}
		return AdminUser{}, err
	}
	users, err := s.ListUsers(ctx)
	if err != nil {
		return AdminUser{}, err
	}
	for _, user := range users {
		if user.ID == targetID {
			return user, nil
		}
	}
	return AdminUser{}, ErrUserNotFound
}
