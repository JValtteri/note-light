// Package auth owns users, usernames, passwords, sessions and the first-admin
// setup token.
package auth

import (
	"fmt"
	"regexp"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// allowedUsername matches Unicode letters, ASCII digits and . _ - @.
var allowedUsername = regexp.MustCompile(`^[\p{L}0-9._@-]+$`)

// ValidationError describes a rejected credential. Field is "username" or
// "password" so HTTP handlers can choose a stable error code.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// NormalizeUsername applies Unicode NFC normalization. Usernames are stored as
// typed, only normalized.
func NormalizeUsername(username string) string {
	return norm.NFC.String(username)
}

// FoldUsername normalizes then case-folds a username. Uniqueness and lookup
// compare under this folded form.
func FoldUsername(username string) string {
	return cases.Fold().String(NormalizeUsername(username))
}

// ValidateUsername checks a username against the configured limits. It returns
// the NFC-normalized username and its folded form.
func ValidateUsername(username string, minLength, maxLength int) (string, string, error) {
	normalized := NormalizeUsername(username)
	length := utf8.RuneCountInString(normalized)
	if length < minLength || length > maxLength {
		return "", "", &ValidationError{
			Field:   "username",
			Message: fmt.Sprintf("Username must be between %d and %d characters.", minLength, maxLength),
		}
	}
	if !allowedUsername.MatchString(normalized) {
		return "", "", &ValidationError{
			Field:   "username",
			Message: "Username may contain letters, digits, and . _ - @ only.",
		}
	}
	return normalized, FoldUsername(normalized), nil
}

// ValidatePassword checks a password against the configured limits.
func ValidatePassword(password string, minLength, maxLength int) error {
	length := utf8.RuneCountInString(password)
	if length < minLength || length > maxLength {
		return &ValidationError{
			Field:   "password",
			Message: fmt.Sprintf("Password must be between %d and %d characters.", minLength, maxLength),
		}
	}
	return nil
}
