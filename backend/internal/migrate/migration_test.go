package migrate

import (
	"strings"
	"testing"
	"testing/fstest"
)

func fileMap(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func TestLoadSortsMigrationsAndNormalizesLineEndings(t *testing.T) {
	fsys := fileMap(map[string]string{
		"000002_add_users.down.sql": "DROP TABLE users;\n",
		"000002_add_users.up.sql":   "CREATE TABLE users (id INT);\r\n",
		"000001_init.up.sql":        "CREATE TABLE init (id INT);\n",
		"000001_init.down.sql":      "DROP TABLE init;\n",
		"README.md":                 "bukan migrasi",
	})

	set, err := Load(fsys)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if set.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", set.Len())
	}

	items := set.Items()
	if items[0].Version != 1 || items[0].Name != "init" {
		t.Errorf("items[0] = %+v", items[0])
	}
	if items[1].Version != 2 || items[1].Name != "add_users" {
		t.Errorf("items[1] = %+v", items[1])
	}
	if got := items[1].Up.SQL; got != "CREATE TABLE users (id INT);\n" {
		t.Errorf("SQL belum dinormalisasi ke LF: %q", got)
	}
	if len(items[0].Up.Checksum) != 64 || len(items[0].Down.Checksum) != 64 {
		t.Errorf("checksum harus 64 karakter hex: up=%q down=%q", items[0].Up.Checksum, items[0].Down.Checksum)
	}
}

func TestLoadChecksumIndependentOfLineEndings(t *testing.T) {
	lf, err := Load(fileMap(map[string]string{
		"000001_init.up.sql":   "SELECT 1;\nSELECT 2;\n",
		"000001_init.down.sql": "SELECT 1;\n",
	}))
	if err != nil {
		t.Fatalf("Load(LF) error = %v", err)
	}
	crlf, err := Load(fileMap(map[string]string{
		"000001_init.up.sql":   "SELECT 1;\r\nSELECT 2;\r\n",
		"000001_init.down.sql": "SELECT 1;\r\n",
	}))
	if err != nil {
		t.Fatalf("Load(CRLF) error = %v", err)
	}

	if lf.Items()[0].Up.Checksum != crlf.Items()[0].Up.Checksum {
		t.Errorf("checksum berbeda antara LF dan CRLF: %q vs %q", lf.Items()[0].Up.Checksum, crlf.Items()[0].Up.Checksum)
	}
}

func TestLoadChecksumChangesWithContent(t *testing.T) {
	first, err := Load(fileMap(map[string]string{
		"000001_init.up.sql":   "SELECT 1;\n",
		"000001_init.down.sql": "SELECT 1;\n",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	second, err := Load(fileMap(map[string]string{
		"000001_init.up.sql":   "SELECT 2;\n",
		"000001_init.down.sql": "SELECT 1;\n",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if first.Items()[0].Up.Checksum == second.Items()[0].Up.Checksum {
		t.Error("checksum seharusnya berubah saat isi SQL berubah")
	}
}

func TestLoadRejectsInvalidMigrations(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{
			name: "bad file name",
			files: map[string]string{
				"001_init.up.sql":       "SELECT 1;",
				"001_init.down.sql":     "SELECT 1;",
				"000002_other.up.sql":   "SELECT 1;",
				"000002_other.down.sql": "SELECT 1;",
			},
			wantErr: "nama file migrasi tidak valid",
		},
		{
			name: "missing down",
			files: map[string]string{
				"000001_init.up.sql": "SELECT 1;",
			},
			wantErr: "tidak memiliki file .down.sql",
		},
		{
			name: "missing up",
			files: map[string]string{
				"000001_init.down.sql": "SELECT 1;",
			},
			wantErr: "tidak memiliki file .up.sql",
		},
		{
			name: "empty file",
			files: map[string]string{
				"000001_init.up.sql":   "  \n\t",
				"000001_init.down.sql": "SELECT 1;",
			},
			wantErr: "kosong",
		},
		{
			name: "same version different names",
			files: map[string]string{
				"000001_init.up.sql":    "SELECT 1;",
				"000001_init.down.sql":  "SELECT 1;",
				"000001_other.up.sql":   "SELECT 1;",
				"000001_other.down.sql": "SELECT 1;",
			},
			wantErr: "dua nama berbeda",
		},
		{
			name: "unrecognized sql suffix",
			files: map[string]string{
				"000001_init.up.sql":    "SELECT 1;",
				"000001_init.down.sql":  "SELECT 1;",
				"000001_init.notes.sql": "SELECT 1;",
			},
			wantErr: "nama file migrasi tidak valid",
		},
		{
			name: "zero version",
			files: map[string]string{
				"000000_init.up.sql":   "SELECT 1;",
				"000000_init.down.sql": "SELECT 1;",
			},
			wantErr: "lebih besar dari 0",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(fileMap(tc.files))
			if err == nil {
				t.Fatalf("Load() error = nil, want mengandung %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want mengandung %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestLoadEmptyFS(t *testing.T) {
	set, err := Load(fstest.MapFS{})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if set.Len() != 0 {
		t.Errorf("Len() = %d, want 0", set.Len())
	}
	if _, ok := set.get(1); ok {
		t.Error("get(1) seharusnya tidak ditemukan")
	}
}
