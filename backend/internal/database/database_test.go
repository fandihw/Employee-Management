package database

import (
	"context"
	"strings"
	"testing"
	"time"

	"employee-management/backend/internal/config"
)

func TestOpenPoolInvalidSSLModeFailsFast(t *testing.T) {
	cfg := config.DBConfig{
		Host:            "127.0.0.1",
		Port:            1,
		Name:            "tidak_ada",
		User:            "tidak_ada",
		Password:        "tidak_ada",
		SSLMode:         "mode-tidak-valid",
		ConnectTimeout:  50 * time.Millisecond,
		MaxConns:        1,
		MinConns:        0,
		MaxConnLifetime: time.Minute,
		MaxConnIdleTime: time.Minute,
		HealthCheck:     time.Minute,
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	pool, err := OpenPool(ctx, cfg)
	if err == nil {
		pool.Close()
		t.Fatal("OpenPool() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "parse konfigurasi database") {
		t.Errorf("error = %q, want mengandung konteks parse konfigurasi", err.Error())
	}
}

func TestOpenPoolUnreachableDatabaseFailsFast(t *testing.T) {
	cfg := config.DBConfig{
		Host:            "127.0.0.1",
		Port:            1, // port yang tidak listening
		Name:            "tidak_ada",
		User:            "tidak_ada",
		Password:        "tidak_ada",
		SSLMode:         "disable",
		ConnectTimeout:  100 * time.Millisecond,
		MaxConns:        1,
		MinConns:        0,
		MaxConnLifetime: time.Minute,
		MaxConnIdleTime: time.Minute,
		HealthCheck:     time.Minute,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()
	pool, err := OpenPool(ctx, cfg)
	if err == nil {
		pool.Close()
		t.Fatal("OpenPool() error = nil, want error")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("OpenPool() terlalu lama gagal: %v", elapsed)
	}
	if !strings.Contains(err.Error(), "database tidak dapat dijangkau") {
		t.Errorf("error = %q, want mengandung konteks database tidak dapat dijangkau", err.Error())
	}
}
