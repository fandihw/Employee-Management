package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/config"
	"employee-management/backend/internal/database"
	"employee-management/backend/internal/seed"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed gagal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("memuat konfigurasi: %w", err)
	}
	if cfg.App.Env == config.EnvProduction {
		return errors.New("seed akun demo tidak boleh dijalankan saat APP_ENV=production")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.OpenPool(ctx, cfg.DB)
	if err != nil {
		return fmt.Errorf("menghubungkan database: %w", err)
	}
	defer pool.Close()

	report, err := seed.Run(ctx, pool, auth.NewHasher())
	if err != nil {
		return err
	}

	fmt.Println("Seed akun demo selesai:")
	for _, account := range report.Accounts {
		fmt.Printf("  [%s] %-8s %s\n", account.Status, account.Role, account.Email)
	}
	fmt.Printf("  Tim %q: %s\n", report.TeamName, report.TeamStatus)
	fmt.Printf("  Jadwal kerja default (Senin-Jumat, 08:00-17:00, toleransi 15 menit, Asia/Jakarta): %s\n", report.ScheduleStatus)
	fmt.Println("Kredensial demo hanya untuk development; lihat README.md.")
	return nil
}
