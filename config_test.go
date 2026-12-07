package callmeback

import (
	"log/slog"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

var required = map[string]string{
	"CALLMEBACK_DATABASE_URL":             "postgres://u:p@localhost/db",
	"CALLMEBACK_SUPABASE_URL":             "https://x.supabase.co",
	"CALLMEBACK_SUPABASE_PUBLISHABLE_KEY": "pk",
	"CALLMEBACK_PUBLIC_URL":               "http://localhost:5173",
	"CALLMEBACK_SESSION_KEY":              "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
}

func TestLoadConfigAppliesDefaults(t *testing.T) {
	cfg, err := LoadConfig(env(required))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("defaults = %q %v", cfg.HTTPAddr, cfg.LogLevel)
	}
}

func TestLoadConfigRefusesToStartWithoutRequiredValues(t *testing.T) {
	for key := range required {
		t.Run(key, func(t *testing.T) {
			m := map[string]string{}
			for k, v := range required {
				if k != key {
					m[k] = v
				}
			}
			if _, err := LoadConfig(env(m)); err == nil {
				t.Fatalf("missing %s: want error", key)
			}
		})
	}
}

func TestLoadConfigRejectsUnknownLogLevel(t *testing.T) {
	m := map[string]string{"CALLMEBACK_LOG_LEVEL": "LOUD"}
	for k, v := range required {
		m[k] = v
	}
	if _, err := LoadConfig(env(m)); err == nil {
		t.Fatal("want error")
	}
}

func TestLoadConfigRefusesAPublicURLWithAPath(t *testing.T) {
	m := map[string]string{}
	for k, v := range required {
		m[k] = v
	}
	m["CALLMEBACK_PUBLIC_URL"] = "https://example.com/app"
	if _, err := LoadConfig(env(m)); err == nil {
		t.Fatal("want error")
	}
}

func withRequired(extra map[string]string) map[string]string {
	m := map[string]string{}
	for k, v := range required {
		m[k] = v
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestSelfHostedServerStartsWithoutSupabase(t *testing.T) {
	m := withRequired(map[string]string{"CALLMEBACK_MODE": "selfhosted"})
	delete(m, "CALLMEBACK_SUPABASE_URL")
	delete(m, "CALLMEBACK_SUPABASE_PUBLISHABLE_KEY")
	cfg, err := LoadConfig(env(m))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.SelfHosted {
		t.Fatal("SelfHosted = false")
	}
}

func TestUnsetLimitsKeepTheFreePlan(t *testing.T) {
	cfg, err := LoadConfig(env(required))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SelfHosted || cfg.Limits != DefaultLimits() {
		t.Fatalf("SelfHosted %v, limits %+v", cfg.SelfHosted, cfg.Limits)
	}
}

func TestLimitsComeFromTheEnvironment(t *testing.T) {
	cfg, err := LoadConfig(env(withRequired(map[string]string{
		"CALLMEBACK_ENDPOINTS_PER_USER":         "5",
		"CALLMEBACK_CALLBACKS_PER_USER":         "6",
		"CALLMEBACK_REQUESTS_PER_ENDPOINT":      "500",
		"CALLMEBACK_REQUEST_RETENTION":          "168h",
		"CALLMEBACK_DELIVERY_ATTEMPTS":          "5",
		"CALLMEBACK_DELIVERY_RETENTION":         "72h",
		"CALLMEBACK_DELETED_CALLBACK_RETENTION": "1h",
		"CALLMEBACK_REQUESTS_PER_MINUTE":        "600",
	})))
	if err != nil {
		t.Fatal(err)
	}
	want := Limits{5, 6, 500, 168 * time.Hour, 5, 72 * time.Hour, time.Hour, 600}
	if cfg.Limits != want {
		t.Fatalf("limits = %+v, want %+v", cfg.Limits, want)
	}
}

func TestLoadConfigRefusesNonsenseLimits(t *testing.T) {
	for key, v := range map[string]string{
		"CALLMEBACK_MODE":               "free",
		"CALLMEBACK_ENDPOINTS_PER_USER": "0",
		"CALLMEBACK_CALLBACKS_PER_USER": "many",
		"CALLMEBACK_REQUEST_RETENTION":  "2",
		"CALLMEBACK_DELIVERY_RETENTION": "-1h",
		// more would outlast the worker's lease and send twice
		"CALLMEBACK_DELIVERY_ATTEMPTS": "6",
	} {
		t.Run(key, func(t *testing.T) {
			if _, err := LoadConfig(env(withRequired(map[string]string{key: v}))); err == nil {
				t.Fatalf("%s=%s: want error", key, v)
			}
		})
	}
}

// On the shared cloud, private targets would let any user reach the
// server's own network.
func TestPrivateTargetsAreForSelfHostedServersOnly(t *testing.T) {
	if _, err := LoadConfig(env(withRequired(map[string]string{"CALLMEBACK_ALLOW_PRIVATE_TARGETS": "true"}))); err == nil {
		t.Fatal("cloud with private targets: want error")
	}
	cfg, err := LoadConfig(env(withRequired(map[string]string{"CALLMEBACK_MODE": "selfhosted", "CALLMEBACK_ALLOW_PRIVATE_TARGETS": "true"})))
	if err != nil || !cfg.AllowPrivateTargets {
		t.Fatalf("self-hosted: %v, allow = %v", err, cfg.AllowPrivateTargets)
	}
}
