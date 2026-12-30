// Package testdb menyediakan schema PostgreSQL sementara untuk test integrasi.
// Package ini hanya dipakai oleh file _test.go dan tidak diimpor aplikasi.
package testdb

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/migrate"
	"employee-management/backend/migrations"
)

// Schema adalah schema sementara yang sudah dimigrasi dan siap dipakai test.
type Schema struct {
	Name string
	Pool *pgxpool.Pool
}

// Setup terhubung ke TEST_DATABASE_URL, membuat schema unik, menerapkan seluruh
// migrasi ke schema tersebut, lalu mengembalikan pool dengan search_path ke
// schema itu. Test di-skip bila TEST_DATABASE_URL tidak diset. Schema dihapus
// otomatis setelah test selesai.
func Setup(t *testing.T, prefix string) *Schema {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL belum diset; test integrasi dilewati")
	}

	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(func() {
		_ = admin.Close(context.Background())
	})

	schema := fmt.Sprintf("test_%s_%d", prefix, time.Now().UnixNano())
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("drop test schema %s: %v", schema, err)
		}
	})

	// Terapkan migrasi memakai koneksi dengan search_path ke schema test.
	connCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	connCfg.RuntimeParams["search_path"] = schema

	migrationConn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		t.Fatalf("connect migration conn: %v", err)
	}
	runner, err := migrate.NewRunner(migrationConn, migrations.FS)
	if err != nil {
		_ = migrationConn.Close(ctx)
		t.Fatalf("new migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		_ = migrationConn.Close(ctx)
		t.Fatalf("apply migrations to test schema: %v", err)
	}
	if err := migrationConn.Close(ctx); err != nil {
		t.Fatalf("close migration conn: %v", err)
	}

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse pool dsn: %v", err)
	}
	poolCfg.ConnConfig.RuntimeParams["search_path"] = schema
	poolCfg.MaxConns = 4

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatalf("create test pool: %v", err)
	}
	// Cleanup didaftarkan setelah cleanup drop schema, sehingga pool ditutup lebih dulu.
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping test pool: %v", err)
	}

	return &Schema{Name: schema, Pool: pool}
}
