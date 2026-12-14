package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateUsername(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantOK     bool
		wantNormal string
		wantFold   string
	}{
		{name: "simple", input: "alice", wantOK: true, wantNormal: "alice", wantFold: "alice"},
		{name: "unicode letters", input: "Åsa", wantOK: true, wantNormal: "Åsa", wantFold: "åsa"},
		{name: "decomposed NFC", input: "A\u030a sa", wantOK: false},
		{name: "decomposed normalizes", input: "A\u0308rger", wantOK: true, wantNormal: "Ärger", wantFold: "ärger"},
		{name: "allowed punctuation", input: "user.name_1-2@example", wantOK: true, wantNormal: "user.name_1-2@example", wantFold: "user.name_1-2@example"},
		{name: "too short", input: "ab", wantOK: false},
		{name: "minimum", input: "abc", wantOK: true, wantNormal: "abc", wantFold: "abc"},
		{name: "maximum", input: strings.Repeat("a", 32), wantOK: true, wantNormal: strings.Repeat("a", 32), wantFold: strings.Repeat("a", 32)},
		{name: "too long", input: strings.Repeat("a", 33), wantOK: false},
		{name: "space rejected", input: "has space", wantOK: false},
		{name: "slash rejected", input: "has/slash", wantOK: false},
		{name: "emoji rejected", input: "emoji😀", wantOK: false},
		{name: "control rejected", input: "bad\x00name", wantOK: false},
		{name: "unicode digit rejected", input: "user١٢٣", wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			normal, folded, err := ValidateUsername(tc.input, 3, 32)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if normal != tc.wantNormal {
					t.Fatalf("normalized: expected %q, got %q", tc.wantNormal, normal)
				}
				if folded != tc.wantFold {
					t.Fatalf("folded: expected %q, got %q", tc.wantFold, folded)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected validation error for %q", tc.input)
			}
			var validation *ValidationError
			if !errors.As(err, &validation) || validation.Field != "username" {
				t.Fatalf("expected username ValidationError, got %v", err)
			}
		})
	}
}

func TestFoldUsernameCaseInsensitive(t *testing.T) {
	if FoldUsername("Åsa") != FoldUsername("åsa") {
		t.Fatal("expected Åsa and åsa to fold together")
	}
	if FoldUsername("ALICE") != FoldUsername("alice") {
		t.Fatal("expected ALICE and alice to fold together")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("abcd", 4, 120); err != nil {
		t.Fatalf("minimum password rejected: %v", err)
	}
	if err := ValidatePassword(strings.Repeat("ä", 120), 4, 120); err != nil {
		t.Fatalf("maximum password rejected: %v", err)
	}
	for _, password := range []string{"", "abc", strings.Repeat("a", 121)} {
		err := ValidatePassword(password, 4, 120)
		if err == nil {
			t.Fatalf("expected rejection for length %d", len(password))
		}
		var validation *ValidationError
		if !errors.As(err, &validation) || validation.Field != "password" {
			t.Fatalf("expected password ValidationError, got %v", err)
		}
	}
}
