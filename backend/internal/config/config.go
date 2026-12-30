// Package config memuat dan memvalidasi konfigurasi aplikasi dari environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"

	DefaultAppEnv             = EnvDevelopment
	DefaultLogLevel           = "info"
	DefaultHTTPAddr           = ":8080"
	DefaultDBHost             = "localhost"
	DefaultDBPort             = 5432
	DefaultDBName             = "employee_management"
	DefaultDBUser             = "employee_app"
	DefaultDBSSLMode          = "disable"
	DefaultDBConnectTimeout   = 5 * time.Second
	DefaultDBMaxConns         = 10
	DefaultDBMinConns         = 0
	DefaultDBMaxConnLifetime  = time.Hour
	DefaultDBMaxConnIdleTime  = 30 * time.Minute
	DefaultDBHealthCheckEvery = time.Minute
	DefaultAuthSessionTTL     = 24 * time.Hour
	DefaultCORSAllowedOrigins = "http://localhost:5173,http://127.0.0.1:5173"
)

// LookupFunc mengikuti signature os.LookupEnv agar konfigurasi mudah diuji.
type LookupFunc func(key string) (value string, ok bool)

// Config adalah konfigurasi lengkap aplikasi.
type Config struct {
	App  AppConfig
	HTTP HTTPConfig
	DB   DBConfig
	Auth AuthConfig
}

// AppConfig mengatur identitas lingkungan dan level log aplikasi.
type AppConfig struct {
	Env      string
	LogLevel slog.Level
}

// HTTPConfig mengatur alamat listen server HTTP dan origin CORS yang diizinkan.
type HTTPConfig struct {
	Addr               string
	CORSAllowedOrigins []string
}

// AuthConfig mengatur perilaku autentikasi.
type AuthConfig struct {
	SessionTTL time.Duration
}

// DBConfig menyatukan konfigurasi koneksi PostgreSQL untuk API dan CLI migrasi.
type DBConfig struct {
	Host            string
	Port            uint16
	Name            string
	User            string
	Password        string
	SSLMode         string
	ConnectTimeout  time.Duration
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	HealthCheck     time.Duration
}

// Load membaca file .env (bila ada) lalu memvalidasi environment.
// Environment yang sudah diset di proses selalu menang atas isi .env.
func Load() (Config, error) {
	if err := loadDotEnv(); err != nil {
		return Config{}, err
	}
	return FromEnv(os.LookupEnv)
}

// FromEnv membangun Config dari fungsi lookup tanpa menyentuh file atau global state.
func FromEnv(lookup LookupFunc) (Config, error) {
	if lookup == nil {
		return Config{}, errors.New("lookup environment tidak boleh nil")
	}

	cfg := Config{
		HTTP: HTTPConfig{
			Addr: stringOrDefault(lookup, "HTTP_ADDR", DefaultHTTPAddr),
		},
	}

	corsOrigins, err := parseOrigins(lookup)
	if err != nil {
		return Config{}, err
	}
	cfg.HTTP.CORSAllowedOrigins = corsOrigins

	appEnv := strings.ToLower(stringOrDefault(lookup, "APP_ENV", DefaultAppEnv))
	switch appEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
		cfg.App.Env = appEnv
	default:
		return Config{}, fmt.Errorf("APP_ENV tidak valid %q; gunakan development, test, atau production", appEnv)
	}

	logLevel, err := parseLogLevel(stringOrDefault(lookup, "LOG_LEVEL", DefaultLogLevel))
	if err != nil {
		return Config{}, err
	}
	cfg.App.LogLevel = logLevel

	cfg.DB = DBConfig{
		Host:     stringOrDefault(lookup, "DB_HOST", DefaultDBHost),
		Name:     stringOrDefault(lookup, "DB_NAME", DefaultDBName),
		User:     stringOrDefault(lookup, "DB_USER", DefaultDBUser),
		Password: password(lookup),
		SSLMode:  strings.ToLower(stringOrDefault(lookup, "DB_SSLMODE", DefaultDBSSLMode)),
	}
	if cfg.DB.Password == "" {
		return Config{}, errors.New("DB_PASSWORD wajib diisi")
	}

	port, err := parsePort(stringOrDefault(lookup, "DB_PORT", strconv.Itoa(DefaultDBPort)))
	if err != nil {
		return Config{}, fmt.Errorf("DB_PORT: %w", err)
	}
	cfg.DB.Port = port

	if !isValidSSLMode(cfg.DB.SSLMode) {
		return Config{}, fmt.Errorf(
			"DB_SSLMODE tidak valid %q; gunakan disable, allow, prefer, require, verify-ca, atau verify-full",
			cfg.DB.SSLMode,
		)
	}

	if cfg.DB.ConnectTimeout, err = parseDuration(lookup, "DB_CONNECT_TIMEOUT", DefaultDBConnectTimeout); err != nil {
		return Config{}, err
	}
	if cfg.DB.MaxConnLifetime, err = parseDuration(lookup, "DB_MAX_CONN_LIFETIME", DefaultDBMaxConnLifetime); err != nil {
		return Config{}, err
	}
	if cfg.DB.MaxConnIdleTime, err = parseDuration(lookup, "DB_MAX_CONN_IDLE_TIME", DefaultDBMaxConnIdleTime); err != nil {
		return Config{}, err
	}
	if cfg.DB.HealthCheck, err = parseDuration(lookup, "DB_HEALTH_CHECK_PERIOD", DefaultDBHealthCheckEvery); err != nil {
		return Config{}, err
	}

	maxConns, err := parseInt32(lookup, "DB_MAX_CONNS", DefaultDBMaxConns)
	if err != nil {
		return Config{}, err
	}
	minConns, err := parseInt32(lookup, "DB_MIN_CONNS", DefaultDBMinConns)
	if err != nil {
		return Config{}, err
	}
	if maxConns < 1 {
		return Config{}, errors.New("DB_MAX_CONNS minimal 1")
	}
	if minConns < 0 {
		return Config{}, errors.New("DB_MIN_CONNS tidak boleh negatif")
	}
	if minConns > maxConns {
		return Config{}, errors.New("DB_MIN_CONNS tidak boleh lebih besar dari DB_MAX_CONNS")
	}
	cfg.DB.MaxConns = maxConns
	cfg.DB.MinConns = minConns

	if cfg.Auth.SessionTTL, err = parseDuration(lookup, "AUTH_SESSION_TTL", DefaultAuthSessionTTL); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// ConnString membentuk URL koneksi PostgreSQL dengan kredensial ter-encode.
// Jangan pernah menuliskan nilai ini ke log karena memuat password.
func (c DBConfig) ConnString() string {
	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.User, c.Password),
		Host:     net.JoinHostPort(c.Host, strconv.Itoa(int(c.Port))),
		Path:     c.Name,
		RawQuery: url.Values{"sslmode": {c.SSLMode}}.Encode(),
	}
	return u.String()
}

func stringOrDefault(lookup LookupFunc, key, fallback string) string {
	value, ok := lookup(key)
	if !ok {
		return fallback
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

// password sengaja tidak di-trim agar spasi yang memang bagian dari password tetap utuh.
func password(lookup LookupFunc) string {
	value, _ := lookup("DB_PASSWORD")
	return value
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOG_LEVEL tidak valid %q; gunakan debug, info, warn, atau error", raw)
	}
}

func parsePort(raw string) (uint16, error) {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > 65535 {
		return 0, fmt.Errorf("harus berupa angka 1-65535, didapat %q", raw)
	}
	return uint16(value), nil
}

func parseInt32(lookup LookupFunc, key string, fallback int32) (int32, error) {
	raw := stringOrDefault(lookup, key, strconv.Itoa(int(fallback)))
	value, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s harus berupa bilangan bulat, didapat %q", key, raw)
	}
	return int32(value), nil
}

func parseDuration(lookup LookupFunc, key string, fallback time.Duration) (time.Duration, error) {
	raw := stringOrDefault(lookup, key, fallback.String())
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s harus berupa durasi Go (contoh 5s, 1m, 1h), didapat %q", key, raw)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s harus lebih besar dari 0", key)
	}
	return value, nil
}

// parseOrigins membaca CORS_ALLOWED_ORIGINS berupa daftar origin dipisahkan
// koma. Setiap origin wajib memakai skema http/https dan memiliki host, tanpa
// path, query, fragment, atau wildcard agar header CORS tidak bisa disalahkan.
func parseOrigins(lookup LookupFunc) ([]string, error) {
	raw := stringOrDefault(lookup, "CORS_ALLOWED_ORIGINS", DefaultCORSAllowedOrigins)
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		origin := strings.TrimRight(strings.TrimSpace(part), "/")
		if origin == "" {
			continue
		}
		if origin == "*" {
			return nil, errors.New("CORS_ALLOWED_ORIGINS tidak boleh memakai wildcard *")
		}
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
			parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS berisi origin tidak valid %q; contoh http://localhost:5173", part)
		}
		if _, exists := seen[origin]; exists {
			continue
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	if len(origins) == 0 {
		return nil, errors.New("CORS_ALLOWED_ORIGINS minimal berisi satu origin")
	}
	return origins, nil
}

func isValidSSLMode(mode string) bool {
	switch mode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
		return true
	default:
		return false
	}
}
