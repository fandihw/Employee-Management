package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateMigrationCreatesNextVersionedPair(t *testing.T) {
	dir := t.TempDir()

	existingUp := filepath.Join(dir, "000001_create_core_schema.up.sql")
	existingDown := filepath.Join(dir, "000001_create_core_schema.down.sql")
	if err := os.WriteFile(existingUp, []byte("-- existing up\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existingDown, []byte("-- existing down\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "000005_add_reports.up.sql"), []byte("-- up\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "000005_add_reports.down.sql"), []byte("-- down\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// File non-migrasi tidak boleh memengaruhi penomoran.
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("dokumentasi"), 0o644); err != nil {
		t.Fatal(err)
	}

	created, err := CreateMigration(dir, "Add Team Notes")
	if err != nil {
		t.Fatalf("CreateMigration() error = %v", err)
	}
	if created.Version != 6 || created.Name != "add_team_notes" {
		t.Errorf("created = %+v, want version 6 name add_team_notes", created)
	}
	if filepath.Base(created.UpPath) != "000006_add_team_notes.up.sql" {
		t.Errorf("UpPath = %q", created.UpPath)
	}
	if filepath.Base(created.DownPath) != "000006_add_team_notes.down.sql" {
		t.Errorf("DownPath = %q", created.DownPath)
	}

	upContent, err := os.ReadFile(created.UpPath)
	if err != nil {
		t.Fatalf("baca up: %v", err)
	}
	if !strings.Contains(string(upContent), "000006_add_team_notes (up)") {
		t.Errorf("template up tidak memuat nama migrasi: %q", upContent)
	}
	downContent, err := os.ReadFile(created.DownPath)
	if err != nil {
		t.Fatalf("baca down: %v", err)
	}
	if !strings.Contains(string(downContent), "000006_add_team_notes (down)") {
		t.Errorf("template down tidak memuat nama migrasi: %q", downContent)
	}

	// File lama tidak boleh berubah.
	after, err := os.ReadFile(existingUp)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != "-- existing up\n" {
		t.Errorf("file lama berubah menjadi %q", after)
	}

	// Pasangan baru harus bisa dimuat oleh loader.
	set, err := Load(os.DirFS(dir))
	if err != nil {
		t.Fatalf("Load() setelah create error = %v", err)
	}
	if _, ok := set.get(6); !ok {
		t.Error("migrasi versi 6 tidak ditemukan oleh Load()")
	}
}

func TestCreateMigrationFirstVersionAndNormalization(t *testing.T) {
	dir := t.TempDir()

	created, err := CreateMigration(dir, "  Add--Team Notes! ")
	if err != nil {
		t.Fatalf("CreateMigration() error = %v", err)
	}
	if created.Version != 1 || created.Name != "add_team_notes" {
		t.Errorf("created = %+v, want version 1 name add_team_notes", created)
	}
}

func TestCreateMigrationRejectsInvalidName(t *testing.T) {
	for _, raw := range []string{"", "   ", "123abc", "!!!", "---"} {
		t.Run(raw, func(t *testing.T) {
			dir := t.TempDir()
			_, err := CreateMigration(dir, raw)
			if err == nil {
				t.Fatal("CreateMigration() error = nil, want error")
			}
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if len(entries) != 0 {
				t.Errorf("tidak boleh ada file yang dibuat, ditemukan %d", len(entries))
			}
		})
	}
}

func TestCreateMigrationMissingDirectory(t *testing.T) {
	_, err := CreateMigration(filepath.Join(t.TempDir(), "tidak-ada"), "add_notes")
	if err == nil {
		t.Fatal("CreateMigration() error = nil, want error")
	}
}
