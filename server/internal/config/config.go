package config

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/JValtteri/note-light/server/internal/utils"
)

const CONFIG_FILE string = "config.json"

// Minimum Argon2id parameters accepted at startup. These are the OWASP
// recommendations from the design.
const (
	MinHashMemory      uint32 = 19 * 1024
	MinHashIterations  uint32 = 2
	MinHashParallelism uint8  = 1
)

type Config struct {
	ORIGIN_URL               string
	SERVER_PORT              string
	ENABLE_TLS               bool
	CERT_FILE                string
	PRIVATE_KEY_FILE         string
	SOURCE_DIR               string
	DB_FILE_NAME             string
	MIN_USERNAME_LENGTH      int
	MAX_USERNAME_LENGTH      int
	MIN_PASSWORD_LENGTH      int
	MAX_PASSWORD_LENGTH      int
	MAX_SESSION_AGE          utils.Epoch
	HASH_MEMORY              uint32 // HASH settings should not be changed from defaults
	HASH_ITERATIONS          uint32 // Defaults are OWASP recommendations
	HASH_PARALLELISM         uint8
	INVITE_TTL_HOURS         int
	RESET_TTL_MINUTES        int
	MAX_THREADS              int     // Maximum amount of Go threads allowed
	RATE_LIMIT_PER_MINUTE    float64 // Maximum allowed requests/minute per client
	RATE_LIMIT_BURST         float64 // Maximum allowed burst (on top of base limit)
	RATE_LIMIT_RESET_MINUTES float32 // Interval to clear reset limiters (to purge old clients and reset counters)
	RATE_LIMIT_ALERT         uint64  // Exceeding this number of blocked requests triggers an alert in log with offending IP address and blocked request count at last limit reset
	REQUEST_SIZE_LIMIT       int64   // Maximum allowed request size in bytes. This is to protect from excessively large requests
	TRUST_PROXY              bool    // Trust X-Forwarded-For for rate limiting
}

var defaultConfig = Config{
	ORIGIN_URL:               "http://localhost:8080",
	SERVER_PORT:              "8080",
	ENABLE_TLS:               false,
	CERT_FILE:                "cert.pem",
	PRIVATE_KEY_FILE:         "privkey.pem",
	SOURCE_DIR:               "../client/dist",
	DB_FILE_NAME:             "./db/note-light.db",
	MIN_USERNAME_LENGTH:      3,
	MAX_USERNAME_LENGTH:      32,
	MIN_PASSWORD_LENGTH:      4,
	MAX_PASSWORD_LENGTH:      120,
	MAX_SESSION_AGE:          60 * 60 * 24 * 30, // max age in seconds
	HASH_MEMORY:              19 * 1024,         // HASH settings should not be changed from defaults
	HASH_ITERATIONS:          2,                 // Defaults are OWASP recommendations
	HASH_PARALLELISM:         1,
	INVITE_TTL_HOURS:         168,
	RESET_TTL_MINUTES:        60,
	MAX_THREADS:              0, // 0 is automatic, set this manually if you encounter performance issues with container
	RATE_LIMIT_PER_MINUTE:    60,
	RATE_LIMIT_BURST:         5,
	RATE_LIMIT_RESET_MINUTES: 60,
	RATE_LIMIT_ALERT:         300,
	REQUEST_SIZE_LIMIT:       30720,
	TRUST_PROXY:              false,
}

var CONFIG = defaultConfig

func LoadConfig(configName string) {
	CONFIG = defaultConfig // Every load starts from defaults, so repeated loads do not leak values
	raw_config := readConfig(configName)
	unmarshal(raw_config, &CONFIG)
	if err := Validate(CONFIG); err != nil {
		log.Fatalf("Invalid config: %v", err)
	}
	log.Printf("Server url/port: %s:%s\n", CONFIG.ORIGIN_URL, CONFIG.SERVER_PORT)
	if CONFIG.ENABLE_TLS {
		log.Println("TLS is Enabled")
	} else {
		log.Println("HTTP-Only mode")
	}
	var osThreads = runtime.GOMAXPROCS(CONFIG.MAX_THREADS)
	log.Printf("Detected %v available OS Threads\n", osThreads)
	osThreads = runtime.GOMAXPROCS(CONFIG.MAX_THREADS)
	log.Printf("Using %v threads\n", osThreads)
}

// OriginURL parses ORIGIN_URL and requires an absolute http(s) URL.
func OriginURL(raw string) (*url.URL, error) {
	origin, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("ORIGIN_URL is not a valid URL: %w", err)
	}
	if origin.Scheme != "http" && origin.Scheme != "https" {
		return nil, fmt.Errorf("ORIGIN_URL must start with http:// or https://")
	}
	if origin.Host == "" {
		return nil, fmt.Errorf("ORIGIN_URL must include a host")
	}
	return origin, nil
}

// Validate checks startup configuration. It returns the first problem found.
func Validate(cfg Config) error {
	if _, err := OriginURL(cfg.ORIGIN_URL); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.SERVER_PORT) == "" {
		return fmt.Errorf("SERVER_PORT must not be empty")
	}
	if err := validateDBFile(cfg.DB_FILE_NAME); err != nil {
		return err
	}
	if cfg.MIN_USERNAME_LENGTH < 1 || cfg.MAX_USERNAME_LENGTH < cfg.MIN_USERNAME_LENGTH {
		return fmt.Errorf("username limits are invalid: min %d, max %d",
			cfg.MIN_USERNAME_LENGTH, cfg.MAX_USERNAME_LENGTH)
	}
	if cfg.MAX_USERNAME_LENGTH > 1000 {
		return fmt.Errorf("MAX_USERNAME_LENGTH is unreasonably large: %d", cfg.MAX_USERNAME_LENGTH)
	}
	if cfg.MIN_PASSWORD_LENGTH < 1 || cfg.MAX_PASSWORD_LENGTH < cfg.MIN_PASSWORD_LENGTH {
		return fmt.Errorf("password limits are invalid: min %d, max %d",
			cfg.MIN_PASSWORD_LENGTH, cfg.MAX_PASSWORD_LENGTH)
	}
	if cfg.MAX_PASSWORD_LENGTH > 10000 {
		return fmt.Errorf("MAX_PASSWORD_LENGTH is unreasonably large: %d", cfg.MAX_PASSWORD_LENGTH)
	}
	if cfg.MAX_SESSION_AGE == 0 {
		return fmt.Errorf("MAX_SESSION_AGE must be greater than zero")
	}
	if cfg.HASH_MEMORY < MinHashMemory {
		return fmt.Errorf("HASH_MEMORY must be at least %d KiB", MinHashMemory)
	}
	if cfg.HASH_ITERATIONS < MinHashIterations {
		return fmt.Errorf("HASH_ITERATIONS must be at least %d", MinHashIterations)
	}
	if cfg.HASH_PARALLELISM < MinHashParallelism {
		return fmt.Errorf("HASH_PARALLELISM must be at least %d", MinHashParallelism)
	}
	if cfg.INVITE_TTL_HOURS <= 0 {
		return fmt.Errorf("INVITE_TTL_HOURS must be greater than zero")
	}
	if cfg.RESET_TTL_MINUTES <= 0 {
		return fmt.Errorf("RESET_TTL_MINUTES must be greater than zero")
	}
	if cfg.RATE_LIMIT_PER_MINUTE <= 0 {
		return fmt.Errorf("RATE_LIMIT_PER_MINUTE must be greater than zero")
	}
	if cfg.RATE_LIMIT_BURST < 0 {
		return fmt.Errorf("RATE_LIMIT_BURST must not be negative")
	}
	if cfg.RATE_LIMIT_RESET_MINUTES <= 0 {
		return fmt.Errorf("RATE_LIMIT_RESET_MINUTES must be greater than zero")
	}
	if cfg.REQUEST_SIZE_LIMIT <= 0 {
		return fmt.Errorf("REQUEST_SIZE_LIMIT must be greater than zero")
	}
	return nil
}

// validateDBFile verifies that the database directory is (or can be made)
// writable, without creating the directory as a side effect.
func validateDBFile(dbFile string) error {
	if strings.TrimSpace(dbFile) == "" {
		return fmt.Errorf("DB_FILE_NAME must not be empty")
	}
	dir := filepath.Dir(dbFile)
	if dir == "" {
		dir = "."
	}

	// Find the nearest existing ancestor directory.
	probe := dir
	for {
		info, err := os.Stat(probe)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("database directory %q is not a directory", probe)
			}
			break
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("cannot inspect database directory %q: %w", probe, err)
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return fmt.Errorf("cannot find a writable parent for database directory %q", dir)
		}
		probe = parent
	}

	file, err := os.CreateTemp(probe, ".note-light-write-test-*")
	if err != nil {
		return fmt.Errorf("database directory %q is not writable: %w", dir, err)
	}
	name := file.Name()
	file.Close()
	os.Remove(name)
	return nil
}

func readConfig(fileName string) []byte {
	raw_config := utils.ReadFile(fileName)
	return raw_config
}

func unmarshal(data []byte, config any) {
	err := utils.LoadJSON(data, config)
	if err != nil {
		log.Fatalf("JSON unmarshal error: %v", err)
	}
}
