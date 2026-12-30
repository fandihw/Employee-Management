package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestFromEnvCORSDefaults(t *testing.T) {
	cfg, err := FromEnv(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	want := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !reflect.DeepEqual(cfg.HTTP.CORSAllowedOrigins, want) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.HTTP.CORSAllowedOrigins, want)
	}
}

func TestFromEnvCORSCustomList(t *testing.T) {
	env := validEnv()
	env["CORS_ALLOWED_ORIGINS"] = " https://app.example.com/ , http://localhost:5173,https://app.example.com"
	cfg, err := FromEnv(envFrom(env))
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	want := []string{"https://app.example.com", "http://localhost:5173"}
	if !reflect.DeepEqual(cfg.HTTP.CORSAllowedOrigins, want) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.HTTP.CORSAllowedOrigins, want)
	}
}

func TestFromEnvCORSInvalid(t *testing.T) {
	cases := []string{"*", "localhost:5173", "http://localhost:5173/path", "ftp://example.com", ","}
	for _, value := range cases {
		env := validEnv()
		env["CORS_ALLOWED_ORIGINS"] = value
		_, err := FromEnv(envFrom(env))
		if err == nil {
			t.Errorf("CORS_ALLOWED_ORIGINS=%q seharusnya ditolak", value)
			continue
		}
		if !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
			t.Errorf("pesan error %q tidak menyebut CORS_ALLOWED_ORIGINS", err.Error())
		}
	}
}
