package auth

import (
	"strings"
	"testing"
)

func fastHashParams() HashParams {
	return HashParams{Memory: 8 * 1024, Iterations: 1, Parallelism: 1}
}

func TestHashPasswordEncodesArgon2id(t *testing.T) {
	encoded, err := HashPassword("correct horse", fastHashParams())
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=8192,t=1,p=1$") {
		t.Fatalf("unexpected encoded hash: %q", encoded)
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		t.Fatalf("expected 6 PHC segments, got %d in %q", len(parts), encoded)
	}
	if parts[4] == "" || parts[5] == "" {
		t.Fatalf("expected salt and hash, got %q", encoded)
	}
}

func TestHashPasswordUsesRandomSalt(t *testing.T) {
	first, err := HashPassword("same password", fastHashParams())
	if err != nil {
		t.Fatalf("first hash: %v", err)
	}
	second, err := HashPassword("same password", fastHashParams())
	if err != nil {
		t.Fatalf("second hash: %v", err)
	}
	if first == second {
		t.Fatal("expected different salts to produce different hashes")
	}
}

func TestVerifyPassword(t *testing.T) {
	encoded, err := HashPassword("s3cret", fastHashParams())
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	ok, err := VerifyPassword("s3cret", encoded)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatal("expected correct password to verify")
	}

	ok, err = VerifyPassword("wrong", encoded)
	if err != nil {
		t.Fatalf("VerifyPassword wrong: %v", err)
	}
	if ok {
		t.Fatal("expected wrong password to fail")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, encoded := range []string{
		"",
		"not-a-hash",
		"$argon2i$v=19$m=8192,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=x,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=8192,t=1,p=1$!!!$aGFzaA",
	} {
		ok, err := VerifyPassword("password", encoded)
		if err == nil {
			t.Fatalf("expected error for %q", encoded)
		}
		if ok {
			t.Fatalf("malformed hash %q verified", encoded)
		}
	}
}

func TestVerifyPasswordUsesEncodedParameters(t *testing.T) {
	encoded, err := HashPassword("password", HashParams{Memory: 16 * 1024, Iterations: 1, Parallelism: 2})
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.Contains(encoded, "m=16384,t=1,p=2") {
		t.Fatalf("expected encoded parameters in %q", encoded)
	}
	ok, err := VerifyPassword("password", encoded)
	if err != nil || !ok {
		t.Fatalf("expected verify with encoded params, ok=%v err=%v", ok, err)
	}
}
