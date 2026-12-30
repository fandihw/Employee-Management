package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	migrationsTable = "schema_migrations"

	// Kunci advisory lock sesi agar dua proses migrasi tidak berjalan bersamaan.
	// Nilai hex 0x454D504C4F594D47 = "EMPLOYMG" dan masih di bawah batas int64.
	advisoryLockKey int64 = 0x454D504C4F594D47
)

const createMigrationsTableSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version BIGINT PRIMARY KEY,
    name TEXT NOT NULL,
    checksum CHAR(64) NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`

// MigrationState adalah status satu versi migrasi terhadap database.
type MigrationState string

const (
	StateApplied MigrationState = "applied"
	StatePending MigrationState = "pending"
	StateMissing MigrationState = "missing"
)

// AppliedMigration adalah baris yang tercatat di tabel schema_migrations.
type AppliedMigration struct {
	Version   int64
	Name      string
	Checksum  string
	AppliedAt time.Time
}

// Result mencatat satu migrasi yang baru saja diterapkan atau di-rollback.
type Result struct {
	Version   int64
	Name      string
	Direction Direction
	Duration  time.Duration
}

// StatusRow menggabungkan file migrasi lokal dengan catatan di database.
type StatusRow struct {
	Version    int64
	Name       string
	State      MigrationState
	ChecksumOK bool
	AppliedAt  time.Time
}

// Runner menjalankan migrasi pada satu koneksi PostgreSQL.
type Runner struct {
	conn    *pgx.Conn
	set     *Set
	lockKey int64
}

// NewRunner memuat file migrasi dari fsys dan menyiapkan runner untuk conn.
func NewRunner(conn *pgx.Conn, fsys fs.FS) (*Runner, error) {
	if conn == nil {
		return nil, errors.New("koneksi database tidak boleh nil")
	}
	set, err := Load(fsys)
	if err != nil {
		return nil, err
	}
	return &Runner{conn: conn, set: set, lockKey: advisoryLockKey}, nil
}

// Up menerapkan seluruh migrasi yang belum tercatat di database. Setiap
// migrasi berjalan dalam transaksi sendiri bersama pencatatan versinya.
func (r *Runner) Up(ctx context.Context) ([]Result, error) {
	var results []Result

	err := r.withLock(ctx, func() error {
		if err := r.ensureMigrationsTable(ctx); err != nil {
			return err
		}

		applied, err := r.loadApplied(ctx)
		if err != nil {
			return err
		}
		if err := r.validateApplied(applied); err != nil {
			return err
		}

		appliedVersions := make(map[int64]struct{}, len(applied))
		for _, item := range applied {
			appliedVersions[item.Version] = struct{}{}
		}

		for _, migration := range r.set.items {
			if _, exists := appliedVersions[migration.Version]; exists {
				continue
			}

			start := time.Now()
			if err := r.apply(ctx, migration); err != nil {
				return fmt.Errorf("menerapkan migrasi %06d_%s: %w", migration.Version, migration.Name, err)
			}
			results = append(results, Result{
				Version:   migration.Version,
				Name:      migration.Name,
				Direction: DirectionUp,
				Duration:  time.Since(start),
			})
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

// Down me-rollback sejumlah migrasi terakhir yang sudah diterapkan, dimulai
// dari versi terbesar. Bila jumlah langkah melebihi jumlah migrasi yang
// diterapkan, seluruh migrasi yang diterapkan akan di-rollback.
func (r *Runner) Down(ctx context.Context, steps int) ([]Result, error) {
	if steps < 1 {
		return nil, errors.New("jumlah langkah rollback minimal 1")
	}

	var results []Result

	err := r.withLock(ctx, func() error {
		if err := r.ensureMigrationsTable(ctx); err != nil {
			return err
		}

		applied, err := r.loadApplied(ctx)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			return nil
		}

		// Validasi seluruh target lebih dulu agar tidak ada rollback sebagian
		// hanya karena file migrasi target ternyata hilang atau berubah.
		targets := make([]Migration, 0, min(steps, len(applied)))
		for i := len(applied) - 1; i >= 0 && len(targets) < steps; i-- {
			item := applied[i]
			migration, exists := r.set.get(item.Version)
			if !exists {
				return fmt.Errorf(
					"migrasi %06d_%s sudah tercatat di database tetapi file migrasinya tidak ditemukan",
					item.Version, item.Name,
				)
			}
			if migration.Name != item.Name {
				return fmt.Errorf(
					"migrasi versi %06d di database bernama %q, tetapi file lokal bernama %q",
					item.Version, item.Name, migration.Name,
				)
			}
			if migration.Up.Checksum != item.Checksum {
				return fmt.Errorf(
					"checksum migrasi %06d_%s tidak cocok dengan database; file migrasi yang sudah diterapkan tidak boleh diubah",
					item.Version, item.Name,
				)
			}
			targets = append(targets, migration)
		}

		for _, migration := range targets {
			start := time.Now()
			if err := r.rollback(ctx, migration); err != nil {
				return fmt.Errorf("me-rollback migrasi %06d_%s: %w", migration.Version, migration.Name, err)
			}
			results = append(results, Result{
				Version:   migration.Version,
				Name:      migration.Name,
				Direction: DirectionDown,
				Duration:  time.Since(start),
			})
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

// Status membandingkan migrasi lokal dengan catatan di database.
func (r *Runner) Status(ctx context.Context) ([]StatusRow, error) {
	var rows []StatusRow

	err := r.withLock(ctx, func() error {
		if err := r.ensureMigrationsTable(ctx); err != nil {
			return err
		}

		applied, err := r.loadApplied(ctx)
		if err != nil {
			return err
		}

		appliedByVersion := make(map[int64]AppliedMigration, len(applied))
		for _, item := range applied {
			appliedByVersion[item.Version] = item
		}

		seen := make(map[int64]struct{}, len(applied))
		for _, migration := range r.set.items {
			seen[migration.Version] = struct{}{}
			row := StatusRow{
				Version: migration.Version,
				Name:    migration.Name,
				State:   StatePending,
			}
			if item, exists := appliedByVersion[migration.Version]; exists {
				row.State = StateApplied
				row.AppliedAt = item.AppliedAt
				row.ChecksumOK = item.Name == migration.Name && item.Checksum == migration.Up.Checksum
			}
			rows = append(rows, row)
		}

		for _, item := range applied {
			if _, exists := seen[item.Version]; exists {
				continue
			}
			rows = append(rows, StatusRow{
				Version:   item.Version,
				Name:      item.Name,
				State:     StateMissing,
				AppliedAt: item.AppliedAt,
			})
		}

		sort.Slice(rows, func(i, j int) bool { return rows[i].Version < rows[j].Version })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Runner) apply(ctx context.Context, migration Migration) error {
	return pgx.BeginFunc(ctx, r.conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, migration.Up.SQL); err != nil {
			return fmt.Errorf("menjalankan SQL up: %w", err)
		}
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO `+migrationsTable+` (version, name, checksum) VALUES ($1, $2, $3)`,
			migration.Version, migration.Name, migration.Up.Checksum,
		); err != nil {
			return fmt.Errorf("mencatat schema_migrations: %w", err)
		}
		return nil
	})
}

func (r *Runner) rollback(ctx context.Context, migration Migration) error {
	return pgx.BeginFunc(ctx, r.conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, migration.Down.SQL); err != nil {
			return fmt.Errorf("menjalankan SQL down: %w", err)
		}
		tag, err := tx.Exec(ctx, `DELETE FROM `+migrationsTable+` WHERE version = $1`, migration.Version)
		if err != nil {
			return fmt.Errorf("menghapus catatan schema_migrations: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("catatan schema_migrations untuk versi %06d tidak ditemukan", migration.Version)
		}
		return nil
	})
}

func (r *Runner) ensureMigrationsTable(ctx context.Context) error {
	if _, err := r.conn.Exec(ctx, createMigrationsTableSQL); err != nil {
		return fmt.Errorf("menyiapkan tabel %s: %w", migrationsTable, err)
	}
	return nil
}

func (r *Runner) loadApplied(ctx context.Context) ([]AppliedMigration, error) {
	rows, err := r.conn.Query(
		ctx,
		`SELECT version, name, checksum, applied_at FROM `+migrationsTable+` ORDER BY version`,
	)
	if err != nil {
		return nil, fmt.Errorf("membaca %s: %w", migrationsTable, err)
	}
	defer rows.Close()

	var applied []AppliedMigration
	for rows.Next() {
		var item AppliedMigration
		if err := rows.Scan(&item.Version, &item.Name, &item.Checksum, &item.AppliedAt); err != nil {
			return nil, fmt.Errorf("membaca baris %s: %w", migrationsTable, err)
		}
		applied = append(applied, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca %s: %w", migrationsTable, err)
	}
	return applied, nil
}

// validateApplied memastikan setiap migrasi yang sudah tercatat masih memiliki
// file lokal dengan nama dan isi yang sama.
func (r *Runner) validateApplied(applied []AppliedMigration) error {
	for _, item := range applied {
		migration, exists := r.set.get(item.Version)
		if !exists {
			return fmt.Errorf(
				"migrasi %06d_%s sudah tercatat di database tetapi file migrasinya tidak ditemukan",
				item.Version, item.Name,
			)
		}
		if migration.Name != item.Name {
			return fmt.Errorf(
				"migrasi versi %06d di database bernama %q, tetapi file lokal bernama %q",
				item.Version, item.Name, migration.Name,
			)
		}
		if migration.Up.Checksum != item.Checksum {
			return fmt.Errorf(
				"checksum migrasi %06d_%s tidak cocok dengan database; file migrasi yang sudah diterapkan tidak boleh diubah, buat migrasi baru untuk perbaikan",
				item.Version, item.Name,
			)
		}
	}
	return nil
}

// withLock menjalankan fn sambil memegang advisory lock pada koneksi.
func (r *Runner) withLock(ctx context.Context, fn func() error) (err error) {
	if _, err := r.conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, r.lockKey); err != nil {
		return fmt.Errorf("mengambil kunci migrasi: %w", err)
	}

	defer func() {
		// Lepas kunci tetap dicoba walau context pemanggil sudah dibatalkan.
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, unlockErr := r.conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, r.lockKey); unlockErr != nil && err == nil {
			err = fmt.Errorf("melepas kunci migrasi: %w", unlockErr)
		}
	}()

	return fn()
}
