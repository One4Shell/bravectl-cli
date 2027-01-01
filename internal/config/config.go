package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds the resolved runtime settings. Resolution order is
// flag > environment variable > default; cmd/ applies flag values after
// calling Defaults().
type Config struct {
	APIURL     string
	Timeout    time.Duration
	MaxChars   int
	MacrosPath string
}

// Env returns env[name] if set and non-empty, otherwise def.
func Env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// Defaults returns the baseline configuration read from environment variables
// prefixed with the CLI name (BRAVECTL_API_URL) plus sane defaults. The CDP
// endpoint needs no credentials: it is served by Brave on localhost only.
func Defaults(envPrefix string) Config {
	maxChars, _ := strconv.Atoi(Env(envPrefix+"_MAX_CHARS", "0"))
	if maxChars < 0 {
		maxChars = 0
	}
	return Config{
		APIURL:     Env(envPrefix+"_API_URL", "http://127.0.0.1:9222"),
		Timeout:    30 * time.Second,
		MaxChars:   maxChars,
		MacrosPath: Env(envPrefix+"_MACROS", ""),
	}
}
