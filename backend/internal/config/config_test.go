package config

import (
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"
)

func envFrom(values map[string]string) LookupFunc {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func validEnv() map[string]string {
	return map[string]string{
		"DB_PASSWORD": "rahasia lokal",
	}
}

func TestFromEnvDefaults(t *testing.T) {
	cfg, err := FromEnv(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}

	if cfg.App.Env != EnvDevelopment {
		t.Errorf("App.Env = %q, want %q", cfg.App.Env, EnvDevelopment)
	}
	if cfg.App.LogLevel != slog.LevelInfo {
		t.Errorf("App.LogLevel = %v, want info", cfg.App.LogLevel)
	}
	if cfg.HTTP.Addr != DefaultHTTPAddr {
		t.Errorf("HTTP.Addr = %q, want %q", cfg.HTTP.Addr, DefaultHTTPAddr)
	}

	db := cfg.DB
	if db.Host != DefaultDBHost || db.Port != DefaultDBPort || db.Name != DefaultDBName || db.User != DefaultDBUser {
		t.Errorf("DB default tidak sesuai: %+v", db)
	}
	if db.SSLMode != DefaultDBSSLMode {
		t.Errorf("DB.SSLMode = %q, want %q", db.SSLMode, DefaultDBSSLMode)
	}
	if db.ConnectTimeout != DefaultDBConnectTimeout {
		t.Errorf("DB.ConnectTimeout = %v, want %v", db.ConnectTimeout, DefaultDBConnectTimeout)
	}
	if db.MaxConns != DefaultDBMaxConns || db.MinConns != DefaultDBMinConns {
		t.Errorf("DB pool default tidak sesuai: max=%d min=%d", db.MaxConns, db.MinConns)
	}
	if db.MaxConnLifetime != DefaultDBMaxConnLifetime || db.MaxConnIdleTime != DefaultDBMaxConnIdleTime || db.HealthCheck != DefaultDBHealthCheckEvery {
		t.Errorf("DB durasi pool default tidak sesuai: %+v", db)
	}
	if cfg.Auth.SessionTTL != DefaultAuthSessionTTL {
		t.Errorf("Auth.SessionTTL = %v, want %v", cfg.Auth.SessionTTL, DefaultAuthSessionTTL)
	}
}

func TestFromEnvOverrides(t *testing.T) {
	env := validEnv()
	env["APP_ENV"] = "production"
	env["LOG_LEVEL"] = "DEBUG"
	env["HTTP_ADDR"] = "127.0.0.1:9090"
	env["DB_HOST"] = "db.internal"
	env["DB_PORT"] = "6543"
	env["DB_NAME"] = "app"
	env["DB_USER"] = "app_user"
	env["DB_PASSWORD"] = "p@ss:w/rd?#"
	env["DB_SSLMODE"] = "REQUIRE"
	env["DB_CONNECT_TIMEOUT"] = "3s"
	env["DB_MAX_CONNS"] = "20"
	env["DB_MIN_CONNS"] = "2"
	env["DB_MAX_CONN_LIFETIME"] = "2h"
	env["DB_MAX_CONN_IDLE_TIME"] = "15m"
	env["DB_HEALTH_CHECK_PERIOD"] = "30s"
	env["AUTH_SESSION_TTL"] = "12h"

	cfg, err := FromEnv(envFrom(env))
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}

	if cfg.App.Env != EnvProduction || cfg.App.LogLevel != slog.LevelDebug {
		t.Errorf("App = %+v", cfg.App)
	}
	if cfg.HTTP.Addr != "127.0.0.1:9090" {
		t.Errorf("HTTP.Addr = %q", cfg.HTTP.Addr)
	}

	db := cfg.DB
	if db.Host != "db.internal" || db.Port != 6543 || db.Name != "app" || db.User != "app_user" {
		t.Errorf("DB koneksi = %+v", db)
	}
	if db.Password != "p@ss:w/rd?#" {
		t.Errorf("DB.Password berubah, didapat %q", db.Password)
	}
	if db.SSLMode != "require" {
		t.Errorf("DB.SSLMode = %q, want require", db.SSLMode)
	}
	if db.ConnectTimeout != 3*time.Second || db.MaxConns != 20 || db.MinConns != 2 {
		t.Errorf("DB angka = %+v", db)
	}
	if db.MaxConnLifetime != 2*time.Hour || db.MaxConnIdleTime != 15*time.Minute || db.HealthCheck != 30*time.Second {
		t.Errorf("DB durasi = %+v", db)
	}
	if cfg.Auth.SessionTTL != 12*time.Hour {
		t.Errorf("Auth.SessionTTL = %v, want 12h", cfg.Auth.SessionTTL)
	}
}

func TestFromEnvErrors(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(map[string]string)
		wantErr string
	}{
		{
			name:    "missing password",
			mutate:  func(env map[string]string) { delete(env, "DB_PASSWORD") },
			wantErr: "DB_PASSWORD wajib diisi",
		},
		{
			name:    "empty password",
			mutate:  func(env map[string]string) { env["DB_PASSWORD"] = "" },
			wantErr: "DB_PASSWORD wajib diisi",
		},
		{
			name:    "invalid app env",
			mutate:  func(env map[string]string) { env["APP_ENV"] = "staging" },
			wantErr: "APP_ENV tidak valid",
		},
		{
			name:    "invalid log level",
			mutate:  func(env map[string]string) { env["LOG_LEVEL"] = "verbose" },
			wantErr: "LOG_LEVEL tidak valid",
		},
		{
			name:    "port not a number",
			mutate:  func(env map[string]string) { env["DB_PORT"] = "abc" },
			wantErr: "DB_PORT",
		},
		{
			name:    "port out of range",
			mutate:  func(env map[string]string) { env["DB_PORT"] = "70000" },
			wantErr: "DB_PORT",
		},
		{
			name:    "invalid ssl mode",
			mutate:  func(env map[string]string) { env["DB_SSLMODE"] = "sometimes" },
			wantErr: "DB_SSLMODE tidak valid",
		},
		{
			name:    "invalid duration",
			mutate:  func(env map[string]string) { env["DB_CONNECT_TIMEOUT"] = "lima detik" },
			wantErr: "DB_CONNECT_TIMEOUT",
		},
		{
			name:    "zero duration",
			mutate:  func(env map[string]string) { env["DB_HEALTH_CHECK_PERIOD"] = "0s" },
			wantErr: "DB_HEALTH_CHECK_PERIOD harus lebih besar dari 0",
		},
		{
			name:    "invalid auth session ttl",
			mutate:  func(env map[string]string) { env["AUTH_SESSION_TTL"] = "sehari" },
			wantErr: "AUTH_SESSION_TTL",
		},
		{
			name:    "zero auth session ttl",
			mutate:  func(env map[string]string) { env["AUTH_SESSION_TTL"] = "0s" },
			wantErr: "AUTH_SESSION_TTL harus lebih besar dari 0",
		},
		{
			name:    "max conns zero",
			mutate:  func(env map[string]string) { env["DB_MAX_CONNS"] = "0" },
			wantErr: "DB_MAX_CONNS minimal 1",
		},
		{
			name:    "min conns negative",
			mutate:  func(env map[string]string) { env["DB_MIN_CONNS"] = "-1" },
			wantErr: "DB_MIN_CONNS tidak boleh negatif",
		},
		{
			name: "min conns greater than max",
			mutate: func(env map[string]string) {
				env["DB_MIN_CONNS"] = "11"
				env["DB_MAX_CONNS"] = "10"
			},
			wantErr: "DB_MIN_CONNS tidak boleh lebih besar dari DB_MAX_CONNS",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := validEnv()
			tc.mutate(env)
			_, err := FromEnv(envFrom(env))
			if err == nil {
				t.Fatal("FromEnv() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want mengandung %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestFromEnvNilLookup(t *testing.T) {
	if _, err := FromEnv(nil); err == nil {
		t.Fatal("FromEnv(nil) error = nil, want error")
	}
}

func TestDBConfigConnString(t *testing.T) {
	cfg := DBConfig{
		Host:     "localhost",
		Port:     5433,
		Name:     "employee_management",
		User:     "employee_app",
		Password: "p@ss:w/rd?#",
		SSLMode:  "disable",
	}

	raw := cfg.ConnString()
	if strings.Contains(raw, "p@ss:w/rd?#") {
		t.Fatalf("ConnString memuat password mentah: %q", raw)
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	password, ok := parsed.User.Password()
	if !ok || password != cfg.Password {
		t.Errorf("password hasil parse = %q (ok=%v), want %q", password, ok, cfg.Password)
	}
	if parsed.Host != "localhost:5433" {
		t.Errorf("host = %q, want localhost:5433", parsed.Host)
	}
	if parsed.Path != "/employee_management" {
		t.Errorf("path = %q, want /employee_management", parsed.Path)
	}
	if parsed.Query().Get("sslmode") != "disable" {
		t.Errorf("sslmode = %q, want disable", parsed.Query().Get("sslmode"))
	}
}

func TestDBConfigConnStringIPv6(t *testing.T) {
	cfg := DBConfig{Host: "::1", Port: 5432, Name: "db", User: "u", Password: "p", SSLMode: "disable"}
	if got := cfg.ConnString(); !strings.HasPrefix(got, "postgres://u:p@[::1]:5432/db?") {
		t.Errorf("ConnString IPv6 = %q", got)
	}
}
