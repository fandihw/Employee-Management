package migrate

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"employee-management/backend/internal/config"
	"employee-management/backend/internal/database"
	"employee-management/backend/migrations"
)

const usageText = `Pemakaian:
  migrate <perintah> [argumen]

Perintah:
  up                 Terapkan semua migrasi yang belum diterapkan
  down [n]           Rollback n migrasi terakhir (default 1)
  status             Tampilkan status migrasi lokal dan database
  create <nama>      Buat pasangan file migrasi .up.sql dan .down.sql
  help               Tampilkan bantuan ini

Contoh:
  go run ./cmd/migrate up
  go run ./cmd/migrate status
  go run ./cmd/migrate down 1
  go run ./cmd/migrate create add_employee_notes
`

// RunCLI menjalankan perintah migrasi dan mengembalikan exit code proses.
// Fungsi ini tidak memanggil os.Exit agar mudah diuji dan dipanggil dari main.
func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}

	command := args[0]
	switch command {
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	case "create":
		return runCreate(args[1:], stdout, stderr)
	case "up", "status":
		if len(args) != 1 {
			fmt.Fprintf(stderr, "perintah %q tidak menerima argumen tambahan\n\n", command)
			printUsage(stderr)
			return 2
		}
	case "down":
		if len(args) > 2 {
			fmt.Fprintf(stderr, "perintah %q menerima paling banyak satu argumen jumlah rollback\n\n", command)
			printUsage(stderr)
			return 2
		}
	default:
		fmt.Fprintf(stderr, "perintah tidak dikenal: %q\n\n", command)
		printUsage(stderr)
		return 2
	}

	steps := 1
	if command == "down" && len(args) == 2 {
		parsed, err := strconv.Atoi(args[1])
		if err != nil || parsed < 1 {
			fmt.Fprintf(stderr, "jumlah rollback harus berupa bilangan bulat minimal 1, didapat %q\n", args[1])
			return 2
		}
		steps = parsed
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(stderr, "konfigurasi tidak valid: %v\n", err)
		return 1
	}

	conn, err := database.Connect(ctx, cfg.DB)
	if err != nil {
		fmt.Fprintf(stderr, "gagal terhubung ke database: %v\n", err)
		return 1
	}
	defer func() {
		_ = conn.Close(context.Background())
	}()

	runner, err := NewRunner(conn, migrations.FS)
	if err != nil {
		fmt.Fprintf(stderr, "gagal memuat migrasi: %v\n", err)
		return 1
	}

	switch command {
	case "up":
		return runUp(ctx, runner, stdout, stderr)
	case "down":
		return runDown(ctx, runner, steps, stdout, stderr)
	case "status":
		return runStatus(ctx, runner, stdout, stderr)
	default:
		return 2
	}
}

func runCreate(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "pemakaian: migrate create <nama>")
		return 2
	}

	dir := os.Getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}

	created, err := CreateMigration(dir, args[0])
	if err != nil {
		fmt.Fprintf(stderr, "gagal membuat migrasi: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "Migrasi %06d_%s dibuat:\n  %s\n  %s\n", created.Version, created.Name, created.UpPath, created.DownPath)
	fmt.Fprintln(stdout, "Edit kedua file, lalu jalankan: go run ./cmd/migrate up")
	return 0
}

func runUp(ctx context.Context, runner *Runner, stdout, stderr io.Writer) int {
	results, err := runner.Up(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "migrasi gagal: %v\n", err)
		return 1
	}
	if len(results) == 0 {
		fmt.Fprintln(stdout, "Tidak ada migrasi baru; skema database sudah terbaru.")
		return 0
	}

	fmt.Fprintln(stdout, "Migrasi berhasil diterapkan:")
	for _, result := range results {
		fmt.Fprintf(stdout, "  %06d_%s (%s)\n", result.Version, result.Name, formatDuration(result.Duration))
	}
	return 0
}

func runDown(ctx context.Context, runner *Runner, steps int, stdout, stderr io.Writer) int {
	results, err := runner.Down(ctx, steps)
	if err != nil {
		fmt.Fprintf(stderr, "rollback gagal: %v\n", err)
		return 1
	}
	if len(results) == 0 {
		fmt.Fprintln(stdout, "Tidak ada migrasi yang bisa di-rollback.")
		return 0
	}

	fmt.Fprintln(stdout, "Rollback berhasil:")
	for _, result := range results {
		fmt.Fprintf(stdout, "  %06d_%s (%s)\n", result.Version, result.Name, formatDuration(result.Duration))
	}
	return 0
}

func runStatus(ctx context.Context, runner *Runner, stdout, stderr io.Writer) int {
	rows, err := runner.Status(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "gagal membaca status migrasi: %v\n", err)
		return 1
	}
	if len(rows) == 0 {
		fmt.Fprintln(stdout, "Belum ada migrasi.")
		return 0
	}

	writer := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "VERSI\tNAMA\tSTATUS\tCHECKSUM\tDITERAPKAN (UTC)")
	for _, row := range rows {
		checksumState := "-"
		if row.State == StateApplied {
			checksumState = "cocok"
			if !row.ChecksumOK {
				checksumState = "BERBEDA"
			}
		}
		appliedAt := "-"
		if !row.AppliedAt.IsZero() {
			appliedAt = row.AppliedAt.UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(writer, "%06d\t%s\t%s\t%s\t%s\n", row.Version, row.Name, row.State, checksumState, appliedAt)
	}
	if err := writer.Flush(); err != nil {
		fmt.Fprintf(stderr, "gagal menulis status migrasi: %v\n", err)
		return 1
	}
	return 0
}

func formatDuration(duration time.Duration) string {
	return fmt.Sprintf("%.3fs", duration.Seconds())
}

func printUsage(writer io.Writer) {
	_, _ = io.WriteString(writer, usageText)
}
