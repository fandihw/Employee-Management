// Package server merakit router Gin, middleware, dan konfigurasi HTTP server.
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/config"
	"employee-management/backend/internal/correction"
	"employee-management/backend/internal/dashboard"
	"employee-management/backend/internal/employee"
	"employee-management/backend/internal/health"
	"employee-management/backend/internal/response"
	"employee-management/backend/internal/schedule"
	"employee-management/backend/internal/swagger"
	"employee-management/backend/internal/team"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
)

// RouterConfig adalah dependensi yang dibutuhkan untuk merakit router.
type RouterConfig struct {
	Env     string
	Service string
	Version string
	Logger  *slog.Logger
	DB      health.Pinger
	// CORSAllowedOrigins adalah daftar origin frontend yang boleh memanggil API.
	CORSAllowedOrigins []string
	// Auth wajib diisi oleh cmd/api. Nil hanya dipakai test yang tidak menguji route auth.
	Auth *auth.Handler
	// Attendance, Correction, Employees, Teams, dan Schedules membutuhkan Auth;
	// semuanya diisi oleh cmd/api.
	Attendance *attendance.Handler
	Correction *correction.Handler
	Employees  *employee.Handler
	Teams      *team.Handler
	Schedules  *schedule.Handler
	Dashboard  *dashboard.Handler
}

// NewRouter merakit seluruh middleware dan route HTTP.
func NewRouter(cfg RouterConfig) *gin.Engine {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	if cfg.Env == config.EnvDevelopment {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	// Aplikasi belum berada di belakang reverse proxy tepercaya. Dengan nil,
	// Gin memakai alamat remote langsung dan tidak mempercayai X-Forwarded-*.
	_ = router.SetTrustedProxies(nil)
	router.HandleMethodNotAllowed = true

	router.Use(cors(cfg.CORSAllowedOrigins), requestLogger(logger), recovery(logger))

	healthHandler := health.NewHandler(cfg.DB, cfg.Service, cfg.Version, logger)
	router.GET("/healthz", healthHandler.Check)

	// Swagger UI/OpenAPI hanya tersedia untuk lingkungan development/test.
	if cfg.Env != config.EnvProduction {
		swagger.RegisterRoutes(router)
	}

	if cfg.Auth != nil {
		api := router.Group("/api/v1")
		cfg.Auth.RegisterRoutes(api)
		if cfg.Attendance != nil {
			cfg.Attendance.RegisterRoutes(api, cfg.Auth)
		}
		if cfg.Correction != nil {
			cfg.Correction.RegisterRoutes(api, cfg.Auth)
		}
		if cfg.Employees != nil {
			cfg.Employees.RegisterRoutes(api, cfg.Auth)
		}
		if cfg.Teams != nil {
			cfg.Teams.RegisterRoutes(api, cfg.Auth)
		}
		if cfg.Schedules != nil {
			cfg.Schedules.RegisterRoutes(api, cfg.Auth)
		}
		if cfg.Dashboard != nil {
			cfg.Dashboard.RegisterRoutes(api, cfg.Auth)
		}
	}

	router.NoRoute(func(c *gin.Context) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Endpoint tidak ditemukan.", nil)
	})
	router.NoMethod(func(c *gin.Context) {
		response.Error(c, http.StatusMethodNotAllowed, response.CodeMethodNotAllowed, "Metode tidak diizinkan untuk endpoint ini.", nil)
	})

	return router
}

// NewHTTPServer membungkus handler dengan timeout standar dan alamat listen.
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}
