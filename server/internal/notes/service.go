// Package notes owns the note domain: online ID generation, the revision
// compare-and-swap and owner-scoped note operations. Handlers stay thin and
// call this package; store owns the SQL.
package notes

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/JValtteri/note-light/server/internal/auth"
	"github.com/JValtteri/note-light/server/internal/store"
)

const (
	// futureCreatedAtSkew is the clock skew tolerated for a promoted note's
	// original creation time.
	futureCreatedAtSkew = 24 * time.Hour
	maxIDAttempts       = 1000
)

var (
	// ErrNotFound is returned for a missing or non-owned note.
	ErrNotFound = errors.New("note not found")
	// ErrInvalidTimestamp is returned when created_at is not a sane unix ms
	// timestamp.
	ErrInvalidTimestamp = errors.New("invalid note created_at")
	// ErrTextTooLarge is returned when the note text exceeds the request-size
	// limit.
	ErrTextTooLarge = errors.New("note text too large")
)

// RevisionConflictError reports a stale base_revision together with the current
// server note, which the API returns in the 409 response.
type RevisionConflictError struct {
	Current Note
}

func (e *RevisionConflictError) Error() string {
	return fmt.Sprintf("note %s is at revision %d", e.Current.ID, e.Current.Revision)
}

// Note is the online note shape shared by the service and the HTTP layer.
type Note struct {
	ID         string
	Text       string
	CreatedAt  int64
	ModifiedAt int64
	Revision   int64
	Shared     bool
	ShareToken *string
}

// Config configures the note service.
type Config struct {
	// MaxTextBytes is the note text limit, aligned with REQUEST_SIZE_LIMIT.
	MaxTextBytes int64
	// Now can be replaced in tests. Nil means time.Now.
	Now func() time.Time
}

// Service owns owner-scoped note operations.
type Service struct {
	store        *store.Store
	maxTextBytes int64
	now          func() time.Time
}

// NewService creates a note service backed by st.
func NewService(st *store.Store, cfg Config) *Service {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		store:        st,
		maxTextBytes: cfg.MaxTextBytes,
		now:          now,
	}
}

// List returns every note owned by userID, most recently modified first.
func (s *Service) List(ctx context.Context, userID string) ([]Note, error) {
	rows, err := s.store.ListNotes(ctx, userID)
	if err != nil {
		return nil, err
	}
	notes := make([]Note, 0, len(rows))
	for _, row := range rows {
		notes = append(notes, toNote(row))
	}
	return notes, nil
}

// Get returns one note owned by userID.
func (s *Service) Get(ctx context.Context, userID, id string) (Note, error) {
	row, err := s.store.GetNote(ctx, userID, id)
	if errors.Is(err, store.ErrNotFound) {
		return Note{}, ErrNotFound
	}
	if err != nil {
		return Note{}, err
	}
	return toNote(row), nil
}

// Create inserts a note. The server ignores client IDs and assigns
// C<created_at_ms>-<userID>, bumping the embedded millisecond by one on a
// collision for that user. created_at stays the note's original creation time.
// When share is true the note gets a fresh 256-bit share token; the token is
// returned on the note so the owner can share the link.
func (s *Service) Create(
	ctx context.Context,
	userID, text string,
	createdAt int64,
	share *bool,
) (Note, error) {
	if err := s.validate(text, createdAt); err != nil {
		return Note{}, err
	}

	now := s.now().UnixMilli()
	for attempt := 0; attempt < maxIDAttempts; attempt++ {
		id := fmt.Sprintf("C%d-%s", createdAt+int64(attempt), userID)
		row := store.Note{
			ID:         id,
			UserID:     userID,
			Text:       text,
			CreatedAt:  createdAt,
			ModifiedAt: now,
			Revision:   1,
		}
		err := s.store.CreateNote(ctx, row)
		if errors.Is(err, store.ErrNoteIDTaken) {
			continue
		}
		if err != nil {
			return Note{}, err
		}
		note := toNote(row)
		if share != nil && *share {
			token, err := auth.GenerateToken()
			if err != nil {
				return Note{}, err
			}
			if err := s.store.SetShareToken(ctx, row.ID, token, now); err != nil {
				return Note{}, err
			}
			note.Shared = true
			note.ShareToken = &token
		}
		return note, nil
	}
	return Note{}, errors.New("could not assign a unique note id")
}

// Update applies a compare-and-swap on revision and owner. A stale revision
// returns a RevisionConflictError carrying the current server note. A missing
// note returns ErrNotFound and is never re-created. The share argument is
// tri-state: nil leaves the sharing state untouched, true shares the note
// (minting a token only when it does not have one yet), false revokes it.
func (s *Service) Update(
	ctx context.Context,
	userID, id, text string,
	baseRevision int64,
	share *bool,
) (Note, error) {
	if err := s.validate(text, s.now().UnixMilli()); err != nil {
		return Note{}, err
	}

	row, err := s.store.UpdateNote(
		ctx, userID, id, baseRevision, s.now().UnixMilli(), text)
	if errors.Is(err, store.ErrNotFound) {
		return Note{}, ErrNotFound
	}
	if errors.Is(err, store.ErrRevisionConflict) {
		return Note{}, &RevisionConflictError{Current: toNote(row)}
	}
	if err != nil {
		return Note{}, err
	}

	note := toNote(row)
	if share != nil {
		if *share {
			if note.ShareToken == nil {
				token, err := auth.GenerateToken()
				if err != nil {
					return Note{}, err
				}
				if err := s.store.SetShareToken(ctx, id, token, s.now().UnixMilli()); err != nil {
					return Note{}, err
				}
				// Read the token back so concurrent sharers converge on the
				// stored one instead of a locally minted duplicate.
				effective, ok, err := s.store.ShareTokenForNote(ctx, id)
				if err != nil {
					return Note{}, err
				}
				if ok {
					note.ShareToken = &effective
				}
			}
		} else {
			if err := s.store.DeleteShare(ctx, id); err != nil {
				return Note{}, err
			}
			note.Shared = false
			note.ShareToken = nil
		}
	}
	note.Shared = note.ShareToken != nil
	return note, nil
}

// Delete removes one note owned by userID. It is idempotent. Deleting a
// shared note kills its public link via the shares foreign-key cascade.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return s.store.DeleteNote(ctx, userID, id)
}

// PublicNote is the public, owner-free shape of a shared note.
type PublicNote struct {
	Text       string
	ModifiedAt int64
}

// PublicNote resolves a share token to the shared note's public shape. It
// never consults the session: the token alone is the credential. Unknown,
// revoked or deleted tokens return ErrNotFound.
func (s *Service) PublicNote(ctx context.Context, token string) (PublicNote, error) {
	if token == "" {
		return PublicNote{}, ErrNotFound
	}
	text, modifiedAt, err := s.store.PublicNoteByToken(ctx, token)
	if errors.Is(err, store.ErrNotFound) {
		return PublicNote{}, ErrNotFound
	}
	if err != nil {
		return PublicNote{}, err
	}
	return PublicNote{Text: text, ModifiedAt: modifiedAt}, nil
}

func (s *Service) validate(text string, createdAt int64) error {
	if s.maxTextBytes > 0 && int64(len(text)) > s.maxTextBytes {
		return ErrTextTooLarge
	}
	if createdAt <= 0 || createdAt > s.now().Add(futureCreatedAtSkew).UnixMilli() {
		return ErrInvalidTimestamp
	}
	return nil
}

func toNote(row store.Note) Note {
	return Note{
		ID:         row.ID,
		Text:       row.Text,
		CreatedAt:  row.CreatedAt,
		ModifiedAt: row.ModifiedAt,
		Revision:   row.Revision,
		Shared:     row.ShareToken != nil,
		ShareToken: row.ShareToken,
	}
}

// AdminShare is the admin-visible metadata for a shared note.
type AdminShare struct {
	NoteID    string
	Username  string
	CreatedAt int64
}

// ListShares returns shared-note metadata for the admin Shares tab. It never
// includes share tokens or note text.
func (s *Service) ListShares(ctx context.Context) ([]AdminShare, error) {
	rows, err := s.store.ListShares(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminShare, 0, len(rows))
	for _, row := range rows {
		out = append(out, AdminShare{NoteID: row.NoteID, Username: row.Username, CreatedAt: row.CreatedAt})
	}
	return out, nil
}

// RevokeShare deletes a share row, killing the public link while leaving the
// note online. It is idempotent.
func (s *Service) RevokeShare(ctx context.Context, noteID string) error {
	// Ensure the note exists? Design: revoke deletes share row; note stays online.
	// Idempotent delete of share row is enough; but a missing note means nothing to revoke.
	// Keep idempotent behavior.
	return s.store.DeleteShare(ctx, noteID)
}
