package callmeback

import (
	"log/slog"
	"testing"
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
