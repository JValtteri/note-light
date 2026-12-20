// Package store owns the SQLite database: opening it, applying migrations and
// running queries. It does not import any domain package.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

var (
	// ErrNotFound is returned when a requested row does not exist.
	ErrNotFound = errors.New("not found")
	// ErrUsernameTaken is returned when the folded username already exists.
	ErrUsernameTaken = errors.New("username taken")
	// ErrAdminExists is returned when an admin already exists.
	ErrAdminExists = errors.New("admin already exists")
	// ErrNoteIDTaken is returned when a note ID already exists.
	ErrNoteIDTaken = errors.New("note id taken")
	// ErrRevisionConflict is returned when a note update's base revision is stale.
	ErrRevisionConflict = errors.New("note revision conflict")
)

// User is a user row as stored in SQLite.
type User struct {
	ID             string
	Username       string
	UsernameFolded string
	PasswordHash   string
	Role           string
	CreatedAt      int64
	LastLoginAt    *int64
}

// Session is a session row as stored in SQLite.
type Session struct {
	TokenHash []byte
	UserID    string
	CreatedAt int64
	ExpiresAt int64
}

// SessionUser joins a session with its user.
type SessionUser struct {
	Session Session
	User    User
}

// Note is a note row as stored in SQLite. Sharing lives in its own table and is
// joined by callers that need it.
type Note struct {
	ID         string
	UserID     string
	Text       string
	CreatedAt  int64
	ModifiedAt int64
	Revision   int64
	// ShareToken is the raw share token when the note is shared, nil otherwise.
	ShareToken *string
}

// Store is a handle to the SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at path, enables WAL mode,
// foreign keys and a busy timeout on every connection, and applies migrations.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database file name is empty")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	dsn := fmt.Sprintf(
		"file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		path,
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)

	store := &Store{db: db}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if err := store.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// SchemaVersion returns the value of PRAGMA user_version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	return version, nil
}

var migrations = []string{
	// v1: full schema from the accounts design. Later slices must not need
	// migration churn, so every designed table is created now.
	`
CREATE TABLE users (
  id              TEXT PRIMARY KEY,
  username        TEXT NOT NULL,
  username_folded TEXT NOT NULL UNIQUE,
  password_hash   TEXT NOT NULL,
  role            TEXT NOT NULL CHECK (role IN ('admin', 'user')),
  created_at      INTEGER NOT NULL
);

CREATE TABLE sessions (
  token_hash BLOB PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_user ON sessions(user_id);

CREATE TABLE notes (
  id          TEXT PRIMARY KEY,
  user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  text        TEXT NOT NULL,
  created_at  INTEGER NOT NULL,
  modified_at INTEGER NOT NULL,
  revision    INTEGER NOT NULL
);
CREATE INDEX notes_user ON notes(user_id, modified_at DESC);

CREATE TABLE shares (
  note_id    TEXT PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
  token      TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);

CREATE TABLE invites (
  id         TEXT PRIMARY KEY,
  token_hash BLOB NOT NULL UNIQUE,
  created_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  used_at    INTEGER
);

CREATE TABLE password_resets (
  token_hash BLOB PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  used_at    INTEGER
);
`,
	// v2: last login time for the admin user directory. Nullable because
	// existing users have never logged in since this field was added.
	`ALTER TABLE users ADD COLUMN last_login_at INTEGER;`,
}

func (s *Store) migrate(ctx context.Context) error {
	version, err := s.SchemaVersion(ctx)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	for version < len(migrations) {
		next := version + 1
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", next, err)
		}
		if _, err := tx.ExecContext(ctx, migrations[version]); err != nil {
			tx.Rollback()
			return fmt.Errorf("apply migration %d: %w", next, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", next)); err != nil {
			tx.Rollback()
			return fmt.Errorf("set schema version %d: %w", next, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", next, err)
		}
		version = next
	}
	return nil
}

// withImmediate runs fn inside a BEGIN IMMEDIATE transaction on one connection.
func (s *Store) withImmediate(ctx context.Context, fn func(*sql.Conn) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	if err := fn(conn); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

const insertUserSQL = `
INSERT INTO users (id, username, username_folded, password_hash, role, created_at, last_login_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`

func classifyUserInsert(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "UNIQUE constraint failed: users.username_folded") {
		return ErrUsernameTaken
	}
	return err
}

// CreateUser inserts a user. A duplicate folded username returns ErrUsernameTaken.
func (s *Store) CreateUser(ctx context.Context, u User) error {
	_, err := s.db.ExecContext(ctx, insertUserSQL,
		u.ID, u.Username, u.UsernameFolded, u.PasswordHash, u.Role, u.CreatedAt, u.LastLoginAt)
	return classifyUserInsert(err)
}

// CreateAdminIfNone inserts an admin only when no admin exists. The check and
// insert share one BEGIN IMMEDIATE transaction.
func (s *Store) CreateAdminIfNone(ctx context.Context, u User) error {
	return s.withImmediate(ctx, func(conn *sql.Conn) error {
		var admins int
		if err := conn.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM users WHERE role = 'admin'").Scan(&admins); err != nil {
			return err
		}
		if admins > 0 {
			return ErrAdminExists
		}
		_, err := conn.ExecContext(ctx, insertUserSQL,
			u.ID, u.Username, u.UsernameFolded, u.PasswordHash, u.Role, u.CreatedAt, u.LastLoginAt)
		return classifyUserInsert(err)
	})
}

// CountAdmins returns the number of admins.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM users WHERE role = 'admin'").Scan(&count)
	return count, err
}

const userColumns = "id, username, username_folded, password_hash, role, created_at, last_login_at"

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var lastLogin sql.NullInt64
	err := row.Scan(&u.ID, &u.Username, &u.UsernameFolded, &u.PasswordHash, &u.Role, &u.CreatedAt, &lastLogin)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err == nil && lastLogin.Valid {
		v := lastLogin.Int64
		u.LastLoginAt = &v
	}
	return u, err
}

// GetUserByID returns a user by ID.
func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE id = ?", id))
}

// GetUserByFoldedUsername returns a user by their case-folded username.
func (s *Store) GetUserByFoldedUsername(ctx context.Context, folded string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE username_folded = ?", folded))
}

// SetLastLogin records the most recent successful login time for a user.
func (s *Store) SetLastLogin(ctx context.Context, userID string, at int64) error {
	res, err := s.db.ExecContext(ctx,
		"UPDATE users SET last_login_at = ? WHERE id = ?", at, userID)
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

// CreateSession inserts a hashed session token.
func (s *Store) CreateSession(ctx context.Context, session Session) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sessions (token_hash, user_id, created_at, expires_at)
VALUES (?, ?, ?, ?)`,
		session.TokenHash, session.UserID, session.CreatedAt, session.ExpiresAt)
	return err
}

// GetSessionUser returns a session and its user by token hash.
func (s *Store) GetSessionUser(ctx context.Context, tokenHash []byte) (SessionUser, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT s.token_hash, s.user_id, s.created_at, s.expires_at,
       u.id, u.username, u.username_folded, u.password_hash, u.role, u.created_at, u.last_login_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = ?`, tokenHash)

	var su SessionUser
	var lastLogin sql.NullInt64
	err := row.Scan(
		&su.Session.TokenHash, &su.Session.UserID, &su.Session.CreatedAt, &su.Session.ExpiresAt,
		&su.User.ID, &su.User.Username, &su.User.UsernameFolded, &su.User.PasswordHash,
		&su.User.Role, &su.User.CreatedAt, &lastLogin,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionUser{}, ErrNotFound
	}
	if err == nil && lastLogin.Valid {
		v := lastLogin.Int64
		su.User.LastLoginAt = &v
	}
	return su, err
}

// DeleteSession removes a session by token hash.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

// DeleteExpiredSessions removes sessions whose expiry is at or before now.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteUserSessions removes every session belonging to a user.
func (s *Store) DeleteUserSessions(ctx context.Context, userID string) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// AdminUser is a row for the admin user directory. It never carries note text.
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

// ListUsers returns every user with admin-directory counts. PendingInviteCount
// counts only invites that are unused and not expired at now.
func (s *Store) ListUsers(ctx context.Context, now int64) ([]AdminUser, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	u.id,
	u.username,
	u.role,
	u.created_at,
	u.last_login_at,
	(SELECT COUNT(*) FROM notes n WHERE n.user_id = u.id) AS note_count,
	(SELECT COUNT(*) FROM shares s JOIN notes n ON n.id = s.note_id WHERE n.user_id = u.id) AS shared_count,
	(SELECT COUNT(*) FROM invites i
		WHERE i.created_by = u.id AND i.used_at IS NULL AND i.expires_at > ?) AS pending_invite_count
FROM users u
ORDER BY u.created_at ASC, u.id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []AdminUser{}
	for rows.Next() {
		var u AdminUser
		var lastLogin sql.NullInt64
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt, &lastLogin, &u.NoteCount, &u.SharedCount, &u.PendingInviteCount); err != nil {
			return nil, err
		}
		if lastLogin.Valid {
			v := lastLogin.Int64
			u.LastLoginAt = &v
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// DeleteUser deletes a user row. Cascades remove notes, shares (via notes),
// sessions, password resets and invites created by that user. Missing row
// returns ErrNotFound.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id)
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

// SetUserRole updates a user's role. Missing row returns ErrNotFound.
func (s *Store) SetUserRole(ctx context.Context, id, role string) error {
	res, err := s.db.ExecContext(ctx, "UPDATE users SET role = ? WHERE id = ?", role, id)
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

// CountSessions returns the number of sessions. It exists for tests and for
// future admin diagnostics.
func (s *Store) CountSessions(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions").Scan(&count)
	return count, err
}

// UpdateUserPassword sets a new password hash for a user. Missing row returns
// ErrNotFound.
func (s *Store) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	res, err := s.db.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, userID)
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

const noteColumns = "n.id, n.user_id, n.text, n.created_at, n.modified_at, n.revision, sh.token"

// noteFrom joins notes with their share row so a single scan carries the
// sharing state. The LEFT JOIN keeps unshared notes intact.
const noteFrom = "FROM notes n LEFT JOIN shares sh ON sh.note_id = n.id"

func scanNote(row interface{ Scan(...any) error }) (Note, error) {
	var n Note
	var token sql.NullString
	err := row.Scan(&n.ID, &n.UserID, &n.Text, &n.CreatedAt, &n.ModifiedAt, &n.Revision, &token)
	if errors.Is(err, sql.ErrNoRows) {
		return Note{}, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	if token.Valid {
		value := token.String
		n.ShareToken = &value
	}
	return n, nil
}

// CreateNote inserts a note. A duplicate ID returns ErrNoteIDTaken.
func (s *Store) CreateNote(ctx context.Context, n Note) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO notes (id, user_id, text, created_at, modified_at, revision)
VALUES (?, ?, ?, ?, ?, ?)`,
		n.ID, n.UserID, n.Text, n.CreatedAt, n.ModifiedAt, n.Revision)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: notes.id") {
		return ErrNoteIDTaken
	}
	return err
}

// GetNote returns one note owned by userID.
func (s *Store) GetNote(ctx context.Context, userID, id string) (Note, error) {
	return scanNote(s.db.QueryRowContext(ctx,
		"SELECT "+noteColumns+" "+noteFrom+" WHERE n.id = ? AND n.user_id = ?", id, userID))
}

// ListNotes returns a user's notes, most recently modified first.
func (s *Store) ListNotes(ctx context.Context, userID string) ([]Note, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+noteColumns+" "+noteFrom+" WHERE n.user_id = ? ORDER BY n.modified_at DESC, n.id DESC",
		userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := []Note{}
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// UpdateNote applies a compare-and-swap update on revision inside one
// BEGIN IMMEDIATE transaction. On a stale revision it returns the current row
// together with ErrRevisionConflict so callers can return it to the client.
func (s *Store) UpdateNote(
	ctx context.Context,
	userID, id string,
	baseRevision, modifiedAt int64,
	text string,
) (Note, error) {
	var updated Note
	err := s.withImmediate(ctx, func(conn *sql.Conn) error {
		current, err := scanNote(conn.QueryRowContext(ctx,
			"SELECT "+noteColumns+" "+noteFrom+" WHERE n.id = ? AND n.user_id = ?", id, userID))
		if err != nil {
			return err
		}
		if current.Revision != baseRevision {
			updated = current
			return ErrRevisionConflict
		}

		if _, err := conn.ExecContext(ctx, `
UPDATE notes SET text = ?, modified_at = ?, revision = revision + 1
WHERE id = ? AND user_id = ?`,
			text, modifiedAt, id, userID); err != nil {
			return err
		}

		current.Text = text
		current.ModifiedAt = modifiedAt
		current.Revision++
		updated = current
		return nil
	})
	return updated, err
}

// DeleteNote removes one note owned by userID. It is idempotent: deleting a
// missing note succeeds. The shares row dies with the note via the foreign-key
// cascade, which kills the public link.
func (s *Store) DeleteNote(ctx context.Context, userID, id string) error {
	_, err := s.db.ExecContext(ctx,
		"DELETE FROM notes WHERE id = ? AND user_id = ?", id, userID)
	return err
}

// SetShareToken stores the share token for a note. An existing share row is
// never overwritten: saving a shared note again keeps its token, and
// re-enabling sharing after a revoke inserts a fresh one.
func (s *Store) SetShareToken(ctx context.Context, noteID, token string, createdAt int64) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO shares (note_id, token, created_at)
VALUES (?, ?, ?)
ON CONFLICT(note_id) DO NOTHING`, noteID, token, createdAt)
	return err
}

// DeleteShare removes the share row of a note, killing its public link. It is
// idempotent: deleting a missing share succeeds.
func (s *Store) DeleteShare(ctx context.Context, noteID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM shares WHERE note_id = ?", noteID)
	return err
}

// ShareTokenForNote returns the raw share token of a note. The second result
// is false when the note is not shared.
func (s *Store) ShareTokenForNote(ctx context.Context, noteID string) (string, bool, error) {
	var token string
	err := s.db.QueryRowContext(ctx,
		"SELECT token FROM shares WHERE note_id = ?", noteID).Scan(&token)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return token, true, nil
}

// PublicNoteByToken resolves a share token to the shared note's text and
// modification time. Unknown, revoked or deleted tokens return ErrNotFound.
func (s *Store) PublicNoteByToken(ctx context.Context, token string) (text string, modifiedAt int64, err error) {
	err = s.db.QueryRowContext(ctx, `
SELECT n.text, n.modified_at
FROM shares sh JOIN notes n ON n.id = sh.note_id
WHERE sh.token = ?`, token).Scan(&text, &modifiedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	return text, modifiedAt, err
}

// AdminShare is the admin-visible metadata for a shared note. It never carries
// the share token or the note text.
type AdminShare struct {
	NoteID    string
	Username  string
	CreatedAt int64
}

// ListShares returns shared-note metadata for the admin Shares tab, ordered by
// most recent share first. It never includes tokens or note text.
func (s *Store) ListShares(ctx context.Context) ([]AdminShare, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT sh.note_id, u.username, sh.created_at
FROM shares sh
JOIN notes n ON n.id = sh.note_id
JOIN users u ON u.id = n.user_id
ORDER BY sh.created_at DESC, sh.note_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	shares := []AdminShare{}
	for rows.Next() {
		var sh AdminShare
		if err := rows.Scan(&sh.NoteID, &sh.Username, &sh.CreatedAt); err != nil {
			return nil, err
		}
		shares = append(shares, sh)
	}
	return shares, rows.Err()
}
