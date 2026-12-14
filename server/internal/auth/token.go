package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
)

const tokenByteLength = 32 // 256 bits

// GenerateToken returns a 256-bit random token, base64url without padding
// (43 characters).
func GenerateToken() (string, error) {
	buf := make([]byte, tokenByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// SessionTokenHash returns the SHA-256 hash stored for a raw session token.
func SessionTokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// SetupToken is the in-memory, single-use token printed on startup when no
// admin exists. It never touches the database and dies with the process.
type SetupToken struct {
	mutex    sync.Mutex
	raw      string
	hash     [sha256.Size]byte
	consumed bool
}

// NewSetupToken generates a new setup token.
func NewSetupToken() (*SetupToken, error) {
	raw, err := GenerateToken()
	if err != nil {
		return nil, err
	}
	return &SetupToken{raw: raw, hash: sha256.Sum256([]byte(raw))}, nil
}

// Token returns the raw token. It is only used to print the setup URL.
func (t *SetupToken) Token() string { return t.raw }

// URL returns the setup link for this token under base.
func (t *SetupToken) URL(base string) string {
	return strings.TrimRight(base, "/") + "/setup/" + t.raw
}

// Valid reports whether token matches this setup token and it is unused.
func (t *SetupToken) Valid(token string) bool {
	if t == nil || token == "" {
		return false
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.consumed {
		return false
	}
	candidate := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(candidate[:], t.hash[:]) == 1
}

// Consume marks the token used if it matches. It returns true only for a
// matching, previously unused token.
func (t *SetupToken) Consume(token string) bool {
	if t == nil || token == "" {
		return false
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.consumed {
		return false
	}
	candidate := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(candidate[:], t.hash[:]) != 1 {
		return false
	}
	t.consumed = true
	return true
}

// Consumed reports whether the setup token has been used.
func (t *SetupToken) Consumed() bool {
	if t == nil {
		return true
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return t.consumed
}

// ErrSetupTokenInvalid means the setup link is unknown, already used or the
// process restarted since it was printed.
var ErrSetupTokenInvalid = errors.New("setup token invalid")

// ErrAdminExists means an admin already exists, so setup cannot create one.
var ErrAdminExists = errors.New("admin already exists")

// ErrSessionInvalid means the session cookie is missing, expired or unknown.
var ErrSessionInvalid = errors.New("session invalid")

// ErrUsernameTaken means the folded username is already in use.
var ErrUsernameTaken = errors.New("username taken")

// ErrInvalidCredentials means the username/password pair did not match. It is
// deliberately generic so callers cannot tell which part was wrong.
var ErrInvalidCredentials = errors.New("invalid credentials")
