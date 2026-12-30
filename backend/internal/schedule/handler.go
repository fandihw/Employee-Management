package schedule

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/request"
	"employee-management/backend/internal/response"
)

// UseCase adalah kontrak service jadwal yang dibutuhkan Handler.
type UseCase interface {
	GetOrganization(ctx context.Context, actor auth.Principal) (OrganizationView, error)
	UpdateOrganization(ctx context.Context, actor auth.Principal, input OrganizationInput) (OrganizationView, error)
	GetIndividual(ctx context.Context, actor auth.Principal, employeeID string) (IndividualView, error)
	PutIndividual(ctx context.Context, actor auth.Principal, employeeID string, input ScheduleInput) (IndividualView, error)
	DeleteIndividual(ctx context.Context, actor auth.Principal, employeeID string) (IndividualView, error)
	ListIndividual(ctx context.Context, actor auth.Principal) (IndividualListView, error)
	AuditLogs(ctx context.Context, actor auth.Principal, filter AuditLogFilter) (AuditLogListView, error)
}

// Handler melayani endpoint pengaturan jadwal kerja organisasi dan individual.
type Handler struct {
	service UseCase
	logger  *slog.Logger
}

// NewHandler membuat handler jadwal.
func NewHandler(service UseCase, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

// RegisterRoutes mendaftarkan route jadwal di bawah group API (/api/v1).
// Jadwal organisasi hanya untuk Admin/HR; jadwal individual hanya untuk
// Manajer dan dibatasi pada anggota tim yang dibimbingnya di service.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, authHandler *auth.Handler) {
	group := api.Group("/work-schedules")
	group.Use(authHandler.RequireAuth(), authHandler.RequirePasswordChanged())

	organization := group.Group("/organization")
	organization.Use(authHandler.RequireRole(auth.RoleAdminHR))
	organization.GET("", h.GetOrganization)
	organization.PUT("", h.UpdateOrganization)

	individual := group.Group("/individual")
	individual.GET("", authHandler.RequireRole(auth.RoleManajer, auth.RoleAdminHR), h.ListIndividual)
	individual.GET("/:employee_id", authHandler.RequireRole(auth.RoleManajer), h.GetIndividual)
	individual.PUT("/:employee_id", authHandler.RequireRole(auth.RoleManajer), h.PutIndividual)
	individual.DELETE("/:employee_id", authHandler.RequireRole(auth.RoleManajer), h.DeleteIndividual)

	audits := group.Group("/audit-logs")
	audits.Use(authHandler.RequireRole(auth.RoleAdminHR))
	audits.GET("", h.AuditLogs)
}

// GetOrganization melayani GET /api/v1/work-schedules/organization.
func (h *Handler) GetOrganization(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	view, err := h.service.GetOrganization(c.Request.Context(), actor)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// UpdateOrganization melayani PUT /api/v1/work-schedules/organization.
func (h *Handler) UpdateOrganization(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}

	var input OrganizationInput
	if err := request.DecodeJSON(c, &input); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	view, err := h.service.UpdateOrganization(c.Request.Context(), actor, input)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// ListIndividual melayani GET /api/v1/work-schedules/individual.
func (h *Handler) ListIndividual(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	view, err := h.service.ListIndividual(c.Request.Context(), actor)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// AuditLogs melayani GET /api/v1/work-schedules/audit-logs.
func (h *Handler) AuditLogs(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	filter, fields := parseAuditLogFilter(c)
	if len(fields) > 0 {
		writeFieldErrors(c, fields)
		return
	}
	view, err := h.service.AuditLogs(c.Request.Context(), actor, filter)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// GetIndividual melayani GET /api/v1/work-schedules/individual/:employee_id.
func (h *Handler) GetIndividual(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	employeeID, ok := memberID(c)
	if !ok {
		return
	}
	view, err := h.service.GetIndividual(c.Request.Context(), actor, employeeID)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// PutIndividual melayani PUT /api/v1/work-schedules/individual/:employee_id.
func (h *Handler) PutIndividual(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	employeeID, ok := memberID(c)
	if !ok {
		return
	}

	var input ScheduleInput
	if err := request.DecodeJSON(c, &input); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	view, err := h.service.PutIndividual(c.Request.Context(), actor, employeeID, input)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// DeleteIndividual melayani DELETE /api/v1/work-schedules/individual/:employee_id.
func (h *Handler) DeleteIndividual(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	employeeID, ok := memberID(c)
	if !ok {
		return
	}
	view, err := h.service.DeleteIndividual(c.Request.Context(), actor, employeeID)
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
	case errors.Is(err, ErrNotFound):
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Anggota tim tidak ditemukan.", nil)
	case errors.Is(err, ErrForbidden):
		response.Error(c, http.StatusForbidden, response.CodeForbidden, "Anda tidak memiliki akses untuk melakukan aksi ini.", nil)
	case errors.Is(err, ErrScheduleNotConfigured):
		response.Error(c, http.StatusConflict, response.CodeScheduleNotConfigured, "Jadwal kerja belum dikonfigurasi. Hubungi Admin/HR.", nil)
	default:
		h.logger.ErrorContext(c.Request.Context(), "permintaan jadwal kerja gagal", "error", err)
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

func memberID(c *gin.Context) (string, bool) {
	id := strings.ToLower(strings.TrimSpace(c.Param("employee_id")))
	if !isValidUUID(id) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Anggota tim tidak ditemukan.", nil)
		return "", false
	}
	return id, true
}
