package callmeback

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Config is the application configuration, read from CALLMEBACK_*
// environment variables: locally from .env, in production from the
// environment. Only the backend talks to Supabase; the frontend never sees
// any of it.
type Config struct {
	// SelfHosted runs callmeback without sign-in (CALLMEBACK_MODE=selfhosted):
	// every request acts as LocalUser, and Supabase is not used. Anyone who
	// reaches the server controls it. CALLMEBACK_MODE=cloud, the default,
	// signs people in with Supabase.
	SelfHosted bool

	// AllowPrivateTargets lets callbacks send to private addresses:
	// localhost, 10.x, 192.168.x, Tailscale and the like
	// (CALLMEBACK_ALLOW_PRIVATE_TARGETS=true). Self-hosted only: on a shared
	// server it would let anyone reach the server's own network. False by
	// default.
	AllowPrivateTargets bool

	// Limits are the plan's numbers, DefaultLimits unless set.
	Limits Limits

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

	// SessionKey encrypts Supabase's tokens stored with the sessions and
	// the callbacks' fixed headers (CALLMEBACK_SESSION_KEY): 32 random bytes
	// in base64, from "openssl rand -base64 32". Changing it signs everyone
	// out and makes existing callbacks undeliverable. Required.
	SessionKey []byte

	// DatabaseURL is the Postgres connection string
	// (CALLMEBACK_DATABASE_URL). Required. It holds the password: keep it
	// out of the repo.
	DatabaseURL string

	// SupabaseURL is the Supabase project's URL (CALLMEBACK_SUPABASE_URL),
	// e.g. https://<project-ref>.supabase.co. Required in cloud mode.
	SupabaseURL string

	// SupabasePublishableKey is the project's publishable key
	// (CALLMEBACK_SUPABASE_PUBLISHABLE_KEY), sent as the apikey header.
	// Required in cloud mode.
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
		Limits:                 DefaultLimits(),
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

	switch mode := getenv("CALLMEBACK_MODE"); mode {
	case "", "cloud":
	case "selfhosted":
		cfg.SelfHosted = true
	default:
		return Config{}, fmt.Errorf("invalid CALLMEBACK_MODE %q: cloud or selfhosted", mode)
	}
	if v := getenv("CALLMEBACK_ALLOW_PRIVATE_TARGETS"); v != "" {
		allow, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid CALLMEBACK_ALLOW_PRIVATE_TARGETS %q: true or false", v)
		}
		if allow && !cfg.SelfHosted {
			return Config{}, errors.New("CALLMEBACK_ALLOW_PRIVATE_TARGETS=true needs CALLMEBACK_MODE=selfhosted")
		}
		cfg.AllowPrivateTargets = allow
	}
	if err := cfg.Limits.load(getenv); err != nil {
		return Config{}, err
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("CALLMEBACK_DATABASE_URL is required")
	}
	if !cfg.SelfHosted && (cfg.SupabaseURL == "" || cfg.SupabasePublishableKey == "") {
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

// LocalUser is the one user of a self-hosted server, which has no sign-in.
var LocalUser = User{ID: "00000000-0000-0000-0000-000000000001"}

// Limits are the numbers a plan sets. The cloud's free plan is
// DefaultLimits; a self-hosted server picks its own.
type Limits struct {
	// EndpointsPerUser (CALLMEBACK_ENDPOINTS_PER_USER).
	EndpointsPerUser int
	// ForwardsPerUser: live callbacks per user (CALLMEBACK_CALLBACKS_PER_USER).
	ForwardsPerUser int
	// CallbacksPerEndpoint: requests an endpoint keeps, the newest
	// (CALLMEBACK_REQUESTS_PER_ENDPOINT).
	CallbacksPerEndpoint int
	// MessageRetention: how long an endpoint keeps a request
	// (CALLMEBACK_REQUEST_RETENTION).
	MessageRetention time.Duration
	// DeliveryAttempts: sends of a callback's request before it fails
	// (CALLMEBACK_DELIVERY_ATTEMPTS), at most MaxDeliveryAttemptsLimit; the
	// last ones are kept.
	DeliveryAttempts int
	// DeliveryRetention: how long a callback's request and its attempts
	// are kept (CALLMEBACK_DELIVERY_RETENTION).
	DeliveryRetention time.Duration
	// DeletedForwardRetention: how long a deleted callback is kept while
	// its outbox drains (CALLMEBACK_DELETED_CALLBACK_RETENTION).
	DeletedForwardRetention time.Duration
	// CapturesPerMinute: requests one endpoint or callback URL accepts a
	// minute, whoever sends (CALLMEBACK_REQUESTS_PER_MINUTE).
	CapturesPerMinute int
}

// DefaultLimits are the cloud's free plan.
func DefaultLimits() Limits {
	return Limits{
		EndpointsPerUser:        MaxEndpointsPerUser,
		ForwardsPerUser:         MaxForwardsPerUser,
		CallbacksPerEndpoint:    MaxCallbacksPerEndpoint,
		MessageRetention:        MessageRetention,
		DeliveryAttempts:        MaxDeliveryAttempts,
		DeliveryRetention:       DeliveryRetention,
		DeletedForwardRetention: DeletedForwardRetention,
		CapturesPerMinute:       CapturesPerMinute,
	}
}

// load replaces the limits set in the environment. Each must be positive:
// counts a whole number, durations Go's ("90m", "24h").
func (l *Limits) load(getenv func(string) string) error {
	counts := map[string]*int{
		"CALLMEBACK_ENDPOINTS_PER_USER":    &l.EndpointsPerUser,
		"CALLMEBACK_CALLBACKS_PER_USER":    &l.ForwardsPerUser,
		"CALLMEBACK_REQUESTS_PER_ENDPOINT": &l.CallbacksPerEndpoint,
		"CALLMEBACK_DELIVERY_ATTEMPTS":     &l.DeliveryAttempts,
		"CALLMEBACK_REQUESTS_PER_MINUTE":   &l.CapturesPerMinute,
	}
	for key, n := range counts {
		v := getenv(key)
		if v == "" {
			continue
		}
		i, err := strconv.Atoi(v)
		if err != nil || i < 1 {
			return fmt.Errorf("invalid %s %q: a whole number of at least 1", key, v)
		}
		*n = i
	}
	if l.DeliveryAttempts > MaxDeliveryAttemptsLimit {
		return fmt.Errorf("invalid CALLMEBACK_DELIVERY_ATTEMPTS %d: at most %d", l.DeliveryAttempts, MaxDeliveryAttemptsLimit)
	}
	durations := map[string]*time.Duration{
		"CALLMEBACK_REQUEST_RETENTION":          &l.MessageRetention,
		"CALLMEBACK_DELIVERY_RETENTION":         &l.DeliveryRetention,
		"CALLMEBACK_DELETED_CALLBACK_RETENTION": &l.DeletedForwardRetention,
	}
	for key, d := range durations {
		v := getenv(key)
		if v == "" {
			continue
		}
		t, err := time.ParseDuration(v)
		if err != nil || t <= 0 {
			return fmt.Errorf("invalid %s %q: a duration such as 2h or 90m", key, v)
		}
		*d = t
	}
	return nil
}
