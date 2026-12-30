// Package database membuat koneksi PostgreSQL untuk API dan CLI.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/config"
)

// OpenPool membuat connection pool dan memastikan database dapat dijangkau.
// Bila ping gagal, pool langsung ditutup agar tidak ada resource yang bocor.
func OpenPool(ctx context.Context, cfg config.DBConfig) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.ConnString())
	if err != nil {
		return nil, fmt.Errorf("parse konfigurasi database: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolCfg.HealthCheckPeriod = cfg.HealthCheck
	poolCfg.ConnConfig.ConnectTimeout = cfg.ConnectTimeout

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("membuat connection pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database tidak dapat dijangkau: %w", err)
	}

	return pool, nil
}

// Connect membuka satu koneksi untuk kebutuhan CLI (misalnya runner migrasi).
// Pemanggil bertanggung jawab memanggil Close.
func Connect(ctx context.Context, cfg config.DBConfig) (*pgx.Conn, error) {
	connCfg, err := pgx.ParseConfig(cfg.ConnString())
	if err != nil {
		return nil, fmt.Errorf("parse konfigurasi database: %w", err)
	}
	connCfg.ConnectTimeout = cfg.ConnectTimeout

	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		return nil, fmt.Errorf("database tidak dapat dijangkau: %w", err)
	}
	return conn, nil
}
