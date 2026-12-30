package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/config"
	"employee-management/backend/internal/correction"
	"employee-management/backend/internal/dashboard"
	"employee-management/backend/internal/database"
	"employee-management/backend/internal/employee"
	"employee-management/backend/internal/schedule"
	"employee-management/backend/internal/server"
	"employee-management/backend/internal/team"
)

const (
	serviceName     = "employee-management-api"
	shutdownTimeout = 10 * time.Second
)

// version dapat diisi saat build:
// go build -ldflags "-X main.version=1.0.0" -o bin/api ./cmd/api
var version = "dev"

func main() {
	if err := run(); err != nil {
		slog.Error("server berhenti dengan error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("memuat konfigurasi: %w", err)
	}

	logger := newLogger(cfg.App)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.OpenPool(ctx, cfg.DB)
	if err != nil {
		return fmt.Errorf("menghubungkan database: %w", err)
	}
	defer pool.Close()

	logger.Info(
		"database terhubung",
		"host", cfg.DB.Host,
		"port", cfg.DB.Port,
		"database", cfg.DB.Name,
	)

	authRepo := auth.NewRepository(pool)
	authService, err := auth.NewService(authRepo, auth.NewHasher(), cfg.Auth.SessionTTL)
	if err != nil {
		return fmt.Errorf("menyiapkan layanan autentikasi: %w", err)
	}
	authHandler := auth.NewHandler(authService, logger)

	attendanceService, err := attendance.NewService(attendance.NewRepository(pool))
	if err != nil {
		return fmt.Errorf("menyiapkan layanan absensi: %w", err)
	}
	attendanceHandler := attendance.NewHandler(attendanceService, logger)

	correctionService, err := correction.NewService(correction.NewRepository(pool))
	if err != nil {
		return fmt.Errorf("menyiapkan layanan koreksi absensi: %w", err)
	}
	correctionHandler := correction.NewHandler(correctionService, logger)

	employeeService, err := employee.NewService(employee.NewRepository(pool), auth.NewHasher())
	if err != nil {
		return fmt.Errorf("menyiapkan layanan manajemen karyawan: %w", err)
	}
	employeeHandler := employee.NewHandler(employeeService, logger)

	teamService, err := team.NewService(team.NewRepository(pool))
	if err != nil {
		return fmt.Errorf("menyiapkan layanan tim: %w", err)
	}
	teamHandler := team.NewHandler(teamService, logger)

	scheduleService, err := schedule.NewService(schedule.NewRepository(pool))
	if err != nil {
		return fmt.Errorf("menyiapkan layanan jadwal kerja: %w", err)
	}
	scheduleHandler := schedule.NewHandler(scheduleService, logger)

	dashboardService, err := dashboard.NewService(dashboard.NewRepository(pool))
	if err != nil {
		return fmt.Errorf("menyiapkan layanan dashboard: %w", err)
	}
	dashboardHandler := dashboard.NewHandler(dashboardService, logger)

	router := server.NewRouter(server.RouterConfig{
		Env:                cfg.App.Env,
		Service:            serviceName,
		Version:            version,
		Logger:             logger,
		DB:                 pool,
		CORSAllowedOrigins: cfg.HTTP.CORSAllowedOrigins,
		Auth:               authHandler,
		Attendance:         attendanceHandler,
		Correction:         correctionHandler,
		Employees:          employeeHandler,
		Teams:              teamHandler,
		Schedules:          scheduleHandler,
		Dashboard:          dashboardHandler,
	})
	httpServer := server.NewHTTPServer(cfg.HTTP.Addr, router)

	serverErr := make(chan error, 1)
	go func() {
		logger.Info(
			"http server mendengarkan",
			"addr", cfg.HTTP.Addr,
			"env", cfg.App.Env,
			"version", version,
		)
		serverErr <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("sinyal berhenti diterima; mematikan server dengan rapi")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		_ = httpServer.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	if err := <-serverErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}

	logger.Info("http server berhenti")
	return nil
}

func newLogger(app config.AppConfig) *slog.Logger {
	options := &slog.HandlerOptions{Level: app.LogLevel}

	var handler slog.Handler
	if app.Env == config.EnvDevelopment {
		handler = slog.NewTextHandler(os.Stdout, options)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, options)
	}
	return slog.New(handler)
}
