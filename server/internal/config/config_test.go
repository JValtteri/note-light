package config

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
)

func silenceLog(t *testing.T) {
	t.Helper()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
}

func TestTLSConfig(t *testing.T) {
	silenceLog(t)
	LoadConfig("test_tls_config.json")
	if CONFIG.ORIGIN_URL != "http://localhost:8080" {
		t.Errorf("Expected: %v, Got: %v\n", "http://localhost:8080", CONFIG.ORIGIN_URL)
	}
	if CONFIG.SERVER_PORT != "8080" {
		t.Errorf("Expected: %v, Got: %v\n", "8080", CONFIG.SERVER_PORT)
	}
	if CONFIG.ENABLE_TLS != true {
		t.Errorf("Expected: %v, Got: %v\n", true, CONFIG.ENABLE_TLS)
	}
	if CONFIG.CERT_FILE != "cert.pem" {
		t.Errorf("Expected: %v, Got: %v\n", "cert.pem", CONFIG.CERT_FILE)
	}
	if CONFIG.PRIVATE_KEY_FILE != "privkey.pem" {
		t.Errorf("Expected: %v, Got: %v\n", "privkey.pem", CONFIG.PRIVATE_KEY_FILE)
	}
}

func TestLoadConfig(t *testing.T) {
	silenceLog(t)
	LoadConfig("../../config.json.example")
	if CONFIG.ORIGIN_URL != "http://localhost:8080" {
		t.Errorf("Expected: %v, Got: %v\n", "http://localhost:8080", CONFIG.ORIGIN_URL)
	}
	if CONFIG.SERVER_PORT != "8080" {
		t.Errorf("Expected: %v, Got: %v\n", "8080", CONFIG.SERVER_PORT)
	}
	if CONFIG.ENABLE_TLS != false {
		t.Errorf("Expected: %v, Got: %v\n", false, CONFIG.ENABLE_TLS)
	}
	if CONFIG.MIN_USERNAME_LENGTH != 3 || CONFIG.MAX_USERNAME_LENGTH != 32 {
		t.Errorf("Expected username limits 3/32, Got: %d/%d", CONFIG.MIN_USERNAME_LENGTH, CONFIG.MAX_USERNAME_LENGTH)
	}
	if CONFIG.MIN_PASSWORD_LENGTH != 4 || CONFIG.MAX_PASSWORD_LENGTH != 120 {
		t.Errorf("Expected password limits 4/120, Got: %d/%d", CONFIG.MIN_PASSWORD_LENGTH, CONFIG.MAX_PASSWORD_LENGTH)
	}
}

func TestValidateDefaults(t *testing.T) {
	if err := Validate(defaultConfig); err != nil {
		t.Fatalf("default config must be valid: %v", err)
	}
}

func TestValidateOriginURL(t *testing.T) {
	for _, origin := range []string{
		"",
		"localhost",
		"localhost:8080",
		"ftp://localhost",
		"http://",
		"://bad",
	} {
		cfg := defaultConfig
		cfg.ORIGIN_URL = origin
		if err := Validate(cfg); err == nil {
			t.Fatalf("expected invalid ORIGIN_URL %q", origin)
		}
	}

	for _, origin := range []string{
		"http://localhost:8080",
		"https://notes.example.com",
		"https://notes.example.com/",
	} {
		cfg := defaultConfig
		cfg.ORIGIN_URL = origin
		if err := Validate(cfg); err != nil {
			t.Fatalf("expected valid ORIGIN_URL %q: %v", origin, err)
		}
	}
}

func TestValidateDBDirectory(t *testing.T) {
	cfg := defaultConfig
	cfg.DB_FILE_NAME = filepath.Join(t.TempDir(), "db", "note-light.db")
	if err := Validate(cfg); err != nil {
		t.Fatalf("temp database path should be valid: %v", err)
	}

	// A file cannot be used as a database directory.
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	cfg.DB_FILE_NAME = filepath.Join(file, "note-light.db")
	if err := Validate(cfg); err == nil {
		t.Fatal("expected database path under a regular file to be rejected")
	}

	cfg.DB_FILE_NAME = ""
	if err := Validate(cfg); err == nil {
		t.Fatal("expected empty DB_FILE_NAME to be rejected")
	}
}

func TestValidateCredentialLimits(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "zero min username", mutate: func(c *Config) { c.MIN_USERNAME_LENGTH = 0 }},
		{name: "max below min username", mutate: func(c *Config) { c.MAX_USERNAME_LENGTH = 2 }},
		{name: "absurd max username", mutate: func(c *Config) { c.MAX_USERNAME_LENGTH = 1001 }},
		{name: "zero min password", mutate: func(c *Config) { c.MIN_PASSWORD_LENGTH = 0 }},
		{name: "max below min password", mutate: func(c *Config) { c.MAX_PASSWORD_LENGTH = 3 }},
		{name: "zero session age", mutate: func(c *Config) { c.MAX_SESSION_AGE = 0 }},
		{name: "zero invite ttl", mutate: func(c *Config) { c.INVITE_TTL_HOURS = 0 }},
		{name: "zero reset ttl", mutate: func(c *Config) { c.RESET_TTL_MINUTES = 0 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := defaultConfig
			tc.mutate(&cfg)
			if err := Validate(cfg); err == nil {
				t.Fatal("expected config to be rejected")
			}
		})
	}
}

func TestValidateArgonFloor(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "low memory", mutate: func(c *Config) { c.HASH_MEMORY = MinHashMemory - 1 }},
		{name: "low iterations", mutate: func(c *Config) { c.HASH_ITERATIONS = MinHashIterations - 1 }},
		{name: "zero parallelism", mutate: func(c *Config) { c.HASH_PARALLELISM = 0 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := defaultConfig
			tc.mutate(&cfg)
			if err := Validate(cfg); err == nil {
				t.Fatal("expected config to be rejected")
			}
		})
	}
}

func TestValidateRateLimitSanity(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "zero rate", mutate: func(c *Config) { c.RATE_LIMIT_PER_MINUTE = 0 }},
		{name: "negative rate", mutate: func(c *Config) { c.RATE_LIMIT_PER_MINUTE = -1 }},
		{name: "negative burst", mutate: func(c *Config) { c.RATE_LIMIT_BURST = -1 }},
		{name: "zero reset", mutate: func(c *Config) { c.RATE_LIMIT_RESET_MINUTES = 0 }},
		{name: "zero request limit", mutate: func(c *Config) { c.REQUEST_SIZE_LIMIT = 0 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := defaultConfig
			tc.mutate(&cfg)
			if err := Validate(cfg); err == nil {
				t.Fatal("expected config to be rejected")
			}
		})
	}
}
