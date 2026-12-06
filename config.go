package callmeback

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
)

// Config is the application configuration, read from CALLMEBACK_*
// environment variables: locally from .env, in production from the
// environment. Only the backend talks to Supabase; the frontend never sees
// any of it.
type Config struct {
	// HTTPAddr is the address the server listens on (CALLMEBACK_HTTP_ADDR),
	// ":8080" by default. The Vite dev server proxies /api to it.
	HTTPAddr string

	// LogLevel is the lowest level logged (CALLMEBACK_LOG_LEVEL), INFO by
	// default.
	LogLevel slog.Level

	// PublicURL is the origin the browser reaches, e.g.
	// https://callmeback.home.arpa (CALLMEBACK_PUBLIC_URL); in development
	// Vite's, http://localhost:5173, which proxies /api and /c. Endpoint URLs
	// are PublicURL + "/c/{id}", and the OAuth providers send the browser
	// back to PublicURL + "/api/auth/callback", which must be in Supabase's
	// allowed redirect URLs. Required, without a trailing slash.
	PublicURL string

	// SessionKey encrypts Supabase's tokens stored with the sessions
	// (CALLMEBACK_SESSION_KEY): 32 random bytes in base64, from
	// "openssl rand -base64 32". Changing it signs everyone out. Required.
	SessionKey []byte

	// DatabaseURL is the Supabase Postgres connection string
	// (CALLMEBACK_DATABASE_URL). Required. It holds the password: keep it
	// out of the repo.
	DatabaseURL string

	// SupabaseURL is the Supabase project's URL (CALLMEBACK_SUPABASE_URL),
	// e.g. https://<project-ref>.supabase.co. Required.
	SupabaseURL string

	// SupabasePublishableKey is the project's publishable key
	// (CALLMEBACK_SUPABASE_PUBLISHABLE_KEY), sent as the apikey header.
	// Required.
	SupabasePublishableKey string

	// SupabaseSecretKey is the project's secret key
	// (CALLMEBACK_SUPABASE_SECRET_KEY), for the admin API. It bypasses every
	// access rule: keep it out of the repo. Optional, unused for now.
	SupabaseSecretKey string
}

// LoadConfig builds the configuration from getenv (os.Getenv in main, a map
// in tests). Loading .env into the environment is main's job.
func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:               ":8080",
		LogLevel:               slog.LevelInfo,
		PublicURL:              strings.TrimRight(getenv("CALLMEBACK_PUBLIC_URL"), "/"),
		DatabaseURL:            getenv("CALLMEBACK_DATABASE_URL"),
		SupabaseURL:            getenv("CALLMEBACK_SUPABASE_URL"),
		SupabasePublishableKey: getenv("CALLMEBACK_SUPABASE_PUBLISHABLE_KEY"),
		SupabaseSecretKey:      getenv("CALLMEBACK_SUPABASE_SECRET_KEY"),
	}

	if v := getenv("CALLMEBACK_HTTP_ADDR"); v != "" {
		cfg.HTTPAddr = v
	}
	if v := getenv("CALLMEBACK_LOG_LEVEL"); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return Config{}, fmt.Errorf("invalid CALLMEBACK_LOG_LEVEL: %w", err)
		}
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("CALLMEBACK_DATABASE_URL is required")
	}
	if cfg.SupabaseURL == "" || cfg.SupabasePublishableKey == "" {
		return Config{}, errors.New("CALLMEBACK_SUPABASE_URL and CALLMEBACK_SUPABASE_PUBLISHABLE_KEY are required")
	}
	if u, err := url.Parse(cfg.PublicURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		return Config{}, errors.New("CALLMEBACK_PUBLIC_URL is required: an origin such as https://callmeback.example.com")
	}
	key, err := base64.StdEncoding.DecodeString(getenv("CALLMEBACK_SESSION_KEY"))
	if err != nil || len(key) != 32 {
		return Config{}, errors.New("CALLMEBACK_SESSION_KEY is required: 32 random bytes in base64 (openssl rand -base64 32)")
	}
	cfg.SessionKey = key
	return cfg, nil
}
