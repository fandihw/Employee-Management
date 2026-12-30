package migrate

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
)

// integrationConnection terhubung ke database khusus test, membuat schema
// sementara, lalu mengembalikan koneksi dengan search_path ke schema tersebut.
// Schema dihapus otomatis saat test selesai.
func integrationConnection(t *testing.T) *pgx.Conn {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL belum diset; test integrasi migrasi dilewati")
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}

	schema := fmt.Sprintf("test_migrate_%d", time.Now().UnixNano())
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		_ = conn.Close(ctx)
		t.Fatalf("create test schema: %v", err)
	}
	if _, err := conn.Exec(ctx, "SET search_path TO "+quotedSchema); err != nil {
		_, _ = conn.Exec(ctx, "DROP SCHEMA "+quotedSchema+" CASCADE")
		_ = conn.Close(ctx)
		t.Fatalf("set search_path: %v", err)
	}

	t.Cleanup(func() {
		if _, err := conn.Exec(ctx, "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
		_ = conn.Close(ctx)
	})

	return conn
}

func integrationFiles() fstest.MapFS {
	return fstest.MapFS{
		"000001_create_widgets.up.sql": &fstest.MapFile{Data: []byte(
			"CREATE TABLE widgets (id INT PRIMARY KEY);\n" +
				"CREATE INDEX widgets_id_idx ON widgets (id);\n",
		)},
		"000001_create_widgets.down.sql": &fstest.MapFile{Data: []byte(
			"DROP TABLE widgets;\n",
		)},
		"000002_add_widget_name.up.sql": &fstest.MapFile{Data: []byte(
			"ALTER TABLE widgets ADD COLUMN name TEXT NOT NULL DEFAULT '';\n",
		)},
		"000002_add_widget_name.down.sql": &fstest.MapFile{Data: []byte(
			"ALTER TABLE widgets DROP COLUMN name;\n",
		)},
	}
}

func TestRunnerIntegrationLifecycle(t *testing.T) {
	conn := integrationConnection(t)
	ctx := context.Background()
	files := integrationFiles()

	runner, err := NewRunner(conn, files)
	if err != nil {
		t.Fatalf("NewRunner() error = %v", err)
	}

	rows, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status() awal error = %v", err)
	}
	if len(rows) != 2 || rows[0].State != StatePending || rows[1].State != StatePending {
		t.Fatalf("Status() awal = %+v, want dua pending", rows)
	}

	// up pertama: dua migrasi diterapkan berurutan.
	results, err := runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up() error = %v", err)
	}
	if len(results) != 2 || results[0].Version != 1 || results[1].Version != 2 {
		t.Fatalf("hasil Up() = %+v, want versi 1 lalu 2", results)
	}
	assertColumnExists(t, conn, "widgets", "name", true)

	// up kedua: idempoten, tidak ada yang diterapkan ulang.
	results, err = runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up() kedua error = %v", err)
	}
	if len(results) != 0 {
		t.Errorf("Up() kedua menerapkan %d migrasi, want 0", len(results))
	}

	rows, err = runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status() setelah up error = %v", err)
	}
	for _, row := range rows {
		if row.State != StateApplied || !row.ChecksumOK || row.AppliedAt.IsZero() {
			t.Errorf("Status() setelah up tidak sesuai: %+v", row)
		}
	}

	// down 1: hanya migrasi terakhir yang dibatalkan.
	results, err = runner.Down(ctx, 1)
	if err != nil {
		t.Fatalf("Down(1) error = %v", err)
	}
	if len(results) != 1 || results[0].Version != 2 || results[0].Direction != DirectionDown {
		t.Fatalf("hasil Down(1) = %+v, want versi 2", results)
	}
	assertColumnExists(t, conn, "widgets", "name", false)
	assertTableExists(t, conn, "widgets", true)

	// down dengan langkah melebihi jumlah migrasi: rollback sisanya.
	results, err = runner.Down(ctx, 5)
	if err != nil {
		t.Fatalf("Down(5) error = %v", err)
	}
	if len(results) != 1 || results[0].Version != 1 {
		t.Fatalf("hasil Down(5) = %+v, want versi 1", results)
	}
	assertTableExists(t, conn, "widgets", false)

	// down saat kosong: no-op.
	results, err = runner.Down(ctx, 1)
	if err != nil {
		t.Fatalf("Down() saat kosong error = %v", err)
	}
	if len(results) != 0 {
		t.Errorf("Down() saat kosong = %+v, want kosong", results)
	}

	// Setelah semua di-rollback, up harus bisa menerapkan ulang.
	results, err = runner.Up(ctx)
	if err != nil {
		t.Fatalf("Up() setelah rollback error = %v", err)
	}
	if len(results) != 2 {
		t.Errorf("Up() setelah rollback menerapkan %d migrasi, want 2", len(results))
	}

	// Mengubah isi migrasi yang sudah diterapkan harus terdeteksi.
	changed := integrationFiles()
	changed["000001_create_widgets.up.sql"] = &fstest.MapFile{Data: []byte(
		"CREATE TABLE widgets (id INT PRIMARY KEY, versi_berubah INT);\n",
	)}
	changedRunner, err := NewRunner(conn, changed)
	if err != nil {
		t.Fatalf("NewRunner(changed) error = %v", err)
	}
	if _, err := changedRunner.Up(ctx); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("Up() dengan file berubah error = %v, want error checksum", err)
	}
	rows, err = changedRunner.Status(ctx)
	if err != nil {
		t.Fatalf("Status() dengan file berubah error = %v", err)
	}
	if rows[0].ChecksumOK {
		t.Errorf("Status() versi 1 ChecksumOK = true, want false")
	}
}

func TestRunnerIntegrationFailedMigrationIsAtomic(t *testing.T) {
	conn := integrationConnection(t)
	ctx := context.Background()

	files := integrationFiles()
	files["000003_broken.up.sql"] = &fstest.MapFile{Data: []byte(
		"CREATE TABLE tabel_sementara (id INT);\n" +
			"SELECT * FROM tabel_yang_tidak_ada;\n",
	)}
	files["000003_broken.down.sql"] = &fstest.MapFile{Data: []byte(
		"DROP TABLE tabel_sementara;\n",
	)}

	runner, err := NewRunner(conn, files)
	if err != nil {
		t.Fatalf("NewRunner() error = %v", err)
	}

	if _, err := runner.Up(ctx); err == nil {
		t.Fatal("Up() error = nil, want error pada migrasi 000003")
	}

	// Dua migrasi sebelumnya tetap diterapkan, tetapi SQL migrasi 000003 yang
	// gagal harus di-rollback seluruhnya dan tidak tercatat di schema_migrations.
	assertTableExists(t, conn, "tabel_sementara", false)
	assertTableExists(t, conn, "widgets", true)

	rows, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("Status() mengembalikan %d baris, want 3", len(rows))
	}
	if rows[2].Version != 3 || rows[2].State != StatePending {
		t.Errorf("status versi 3 = %+v, want pending", rows[2])
	}
}

func assertColumnExists(t *testing.T, conn *pgx.Conn, table, column string, want bool) {
	t.Helper()
	var exists bool
	err := conn.QueryRow(
		context.Background(),
		`SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2
		)`,
		table, column,
	).Scan(&exists)
	if err != nil {
		t.Fatalf("cek kolom %s.%s: %v", table, column, err)
	}
	if exists != want {
		t.Errorf("kolom %s.%s exists = %v, want %v", table, column, exists, want)
	}
}

func assertTableExists(t *testing.T, conn *pgx.Conn, table string, want bool) {
	t.Helper()
	var exists bool
	err := conn.QueryRow(
		context.Background(),
		`SELECT to_regclass($1) IS NOT NULL`,
		table,
	).Scan(&exists)
	if err != nil {
		t.Fatalf("cek tabel %s: %v", table, err)
	}
	if exists != want {
		t.Errorf("tabel %s exists = %v, want %v", table, exists, want)
	}
}
