package dashboard

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/response"
)

// UseCase adalah kontrak service dashboard yang dibutuhkan Handler.
type UseCase interface {
	Get(ctx context.Context, actor auth.Principal, filter Filter) (View, error)
}

// Handler melayani endpoint dashboard Manajer/Admin/HR.
type Handler struct {
	service UseCase
	logger  *slog.Logger
}

// NewHandler membuat handler dashboard.
func NewHandler(service UseCase, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

// RegisterRoutes mendaftarkan GET /api/v1/dashboard untuk Manajer dan Admin/HR.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, authHandler *auth.Handler) {
	group := api.Group("/dashboard")
	group.Use(
		authHandler.RequireAuth(),
		authHandler.RequirePasswordChanged(),
		authHandler.RequireRole(auth.RoleManajer, auth.RoleAdminHR),
	)
	group.GET("", h.Get)
}

// Get melayani GET /api/v1/dashboard.
func (h *Handler) Get(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}

	filter, fields := parseFilter(c)
	if len(fields) > 0 {
		writeFieldErrors(c, fields)
		return
	}

	view, err := h.service.Get(c.Request.Context(), actor, filter)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	var validationErr *ValidationError
	switch {
	case errors.As(err, &validationErr):
		writeFieldErrors(c, validationErr.Fields)
	case errors.Is(err, ErrForbidden):
		response.Error(c, http.StatusForbidden, response.CodeForbidden, "Anda tidak memiliki akses untuk melakukan aksi ini.", nil)
	case errors.Is(err, attendance.ErrScheduleNotConfigured):
		response.Error(c, http.StatusConflict, response.CodeScheduleNotConfigured, "Jadwal kerja belum dikonfigurasi. Hubungi Admin/HR.", nil)
	default:
		h.logger.ErrorContext(c.Request.Context(), "permintaan dashboard gagal", "error", err)
		response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "Terjadi kesalahan pada server.", nil)
	}
}

func writeFieldErrors(c *gin.Context, fields map[string]string) {
	response.Error(
		c,
		http.StatusUnprocessableEntity,
		response.CodeValidationError,
		"Data yang dikirim tidak valid.",
		map[string]any{"fields": fields},
	)
}

func currentActor(c *gin.Context) (auth.Principal, bool) {
	principal, ok := auth.PrincipalFromContext(c)
	if !ok || principal.User.ID == "" {
		c.Header("WWW-Authenticate", "Bearer")
		response.Error(
			c,
			http.StatusUnauthorized,
			response.CodeUnauthorized,
			"Sesi tidak valid atau sudah berakhir. Silakan login kembali.",
			nil,
		)
		return auth.Principal{}, false
	}
	return principal, true
}
