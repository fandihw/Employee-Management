// Package health menyediakan handler pemeriksaan kesehatan layanan.
package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/response"
)

const defaultCheckTimeout = 2 * time.Second

// Pinger adalah dependensi minimal yang dibutuhkan health check. *pgxpool.Pool
// memenuhi interface ini.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Payload adalah data health check ketika layanan sehat. Payload yang sama
// disertakan sebagai details pada respons 503 ketika database tidak siap.
type Payload struct {
	Status    string            `json:"status"`
	Service   string            `json:"service"`
	Version   string            `json:"version"`
	Checks    map[string]string `json:"checks"`
	Timestamp time.Time         `json:"timestamp"`
}

// Handler melayani GET /healthz.
type Handler struct {
	db      Pinger
	service string
	version string
	logger  *slog.Logger
	timeout time.Duration
	now     func() time.Time
}

// NewHandler membuat handler health check dengan timeout 2 detik untuk ping DB.
func NewHandler(db Pinger, service, version string, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		db:      db,
		service: service,
		version: version,
		logger:  logger,
		timeout: defaultCheckTimeout,
		now:     time.Now,
	}
}

// Check memeriksa koneksi database dan mengembalikan 200 bila siap atau 503
// bila database tidak dapat dijangkau. Detail error hanya dicatat di log.
func (h *Handler) Check(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()

	checks := map[string]string{"database": "up"}
	pingErr := h.db.Ping(ctx)

	payload := Payload{
		Status:    "ok",
		Service:   h.service,
		Version:   h.version,
		Checks:    checks,
		Timestamp: h.now().UTC(),
	}

	if pingErr != nil {
		checks["database"] = "down"
		payload.Status = "unavailable"
		h.logger.ErrorContext(ctx, "health check gagal: ping database gagal", "service", h.service, "error", pingErr)
		response.Error(
			c,
			http.StatusServiceUnavailable,
			response.CodeServiceUnavailable,
			"Layanan belum siap.",
			payload,
		)
		return
	}

	response.Success(c, http.StatusOK, payload)
}
