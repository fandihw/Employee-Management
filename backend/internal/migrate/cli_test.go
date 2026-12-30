package migrate

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCLIHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := RunCLI(context.Background(), []string{"help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Pemakaian:") || !strings.Contains(stdout.String(), "up") {
		t.Errorf("stdout tidak memuat bantuan: %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want kosong", stderr.String())
	}
}

func TestRunCLIUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no args", args: nil},
		{name: "unknown command", args: []string{"turun"}},
		{name: "up extra arg", args: []string{"up", "1"}},
		{name: "status extra arg", args: []string{"status", "extra"}},
		{name: "down invalid steps", args: []string{"down", "abc"}},
		{name: "down zero steps", args: []string{"down", "0"}},
		{name: "down too many args", args: []string{"down", "1", "2"}},
		{name: "create without name", args: []string{"create"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := RunCLI(context.Background(), tc.args, &stdout, &stderr)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if stderr.Len() == 0 {
				t.Error("stderr kosong, want pesan kesalahan")
			}
		})
	}
}

func TestRunCLICreateUsesMigrationsDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MIGRATIONS_DIR", dir)

	var stdout, stderr bytes.Buffer
	code := RunCLI(context.Background(), []string{"create", "add audit logs"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr.String())
	}

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("jumlah file = %d, want 2", len(files))
	}
	for _, name := range []string{"000001_add_audit_logs.up.sql", "000001_add_audit_logs.down.sql"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("file %s tidak ditemukan: %v", name, err)
		}
	}
}
