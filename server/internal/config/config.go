package config

import (
	"log"
	"runtime"

	"github.com/JValtteri/note-light/server/internal/utils"
)

const CONFIG_FILE string = "config.json"

type Config struct {
	ORIGIN_URL               string
	SERVER_PORT              string
	ENABLE_TLS               bool
	CERT_FILE                string
	PRIVATE_KEY_FILE         string
	SOURCE_DIR               string
	DB_FILE_NAME             string
	MIN_USERNAME_LENGTH      int
	MIN_PASSWORD_LENGTH      int
	MAX_SESSION_AGE          utils.Epoch
	HASH_MEMORY              uint32 // HASH settings should not be changed from defaults
	HASH_ITERATIONS          uint32 // Defaults are OWASP recommendations
	HASH_PARALLELISM         uint8
	MAX_THREADS              int     // Maximum amount of Go threads allowed
	RATE_LIMIT_PER_MINUTE    float64 // Maximum allowed requests/minute per client
	RATE_LIMIT_BURST         float64 // Maximum allowed burst (on top of base limit)
	RATE_LIMIT_RESET_MINUTES float32 // Interval to clear reset limiters (to purge old clients and reset counters)
	RATE_LIMIT_ALERT         uint64  // Exceeding this number of blocked requests triggers an alert in log with offending IP address and blocked request count at last limit reset
	REQUEST_SIZE_LIMIT       int64   // Maximum allowed request size in bytes. This is to protect from excessively large requests
}

var defaultConfig = Config{
	ORIGIN_URL:               "localhost",
	SERVER_PORT:              "8080",
	ENABLE_TLS:               false,
	CERT_FILE:                "cert.pem",
	PRIVATE_KEY_FILE:         "privkey.pem",
	SOURCE_DIR:               "../client/dist",
	DB_FILE_NAME:             "./db/note-light.db",
	MIN_USERNAME_LENGTH:      4,
	MIN_PASSWORD_LENGTH:      8,
	MAX_SESSION_AGE:          60 * 60 * 24 * 30, // max age in seconds
	HASH_MEMORY:              19 * 1024,         // HASH settings should not be changed from defaults
	HASH_ITERATIONS:          2,                 // Defaults are OWASP recommendations
	HASH_PARALLELISM:         1,
	MAX_THREADS:              0, // 0 is automatic, set this manually if you encounter performance issues with container
	RATE_LIMIT_PER_MINUTE:    60,
	RATE_LIMIT_BURST:         5,
	RATE_LIMIT_RESET_MINUTES: 60,
	RATE_LIMIT_ALERT:         300,
	REQUEST_SIZE_LIMIT:       30720,
}

var CONFIG = defaultConfig

func LoadConfig(configName string) {
	CONFIG = defaultConfig // Every load starts from defaults, so repeated loads do not leak values
	raw_config := readConfig(configName)
	unmarshal(raw_config, &CONFIG)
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
