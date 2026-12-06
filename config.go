package callmeback

import (
	"errors"
	"fmt"
	"log/slog"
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
	// access rule: keep it out of the repo. Optional.
	SupabaseSecretKey string
}

// LoadConfig builds the configuration from getenv (os.Getenv in main, a map
// in tests). Loading .env into the environment is main's job.
func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:               ":8080",
		LogLevel:               slog.LevelInfo,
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
	return cfg, nil
}
