package employee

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

// UseCase adalah kontrak service manajemen karyawan yang dibutuhkan Handler.
type UseCase interface {
	Create(ctx context.Context, actor auth.Principal, input Input) (CreateResult, error)
	List(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error)
	Get(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error)
	Update(ctx context.Context, actor auth.Principal, id string, input Input) (EmployeeView, error)
	Deactivate(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error)
}

// Handler melayani endpoint manajemen akun karyawan (khusus Admin/HR).
type Handler struct {
	service UseCase
	logger  *slog.Logger
}

// NewHandler membuat handler manajemen karyawan.
func NewHandler(service UseCase, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

type employeePayload struct {
	Name         string  `json:"name"`
	Email        string  `json:"email"`
	Role         string  `json:"role"`
	Status       string  `json:"status"`
	TeamID       *string `json:"team_id"`
	ManagerID    *string `json:"manager_id"`
	EmployeeCode *string `json:"employee_code"`
	Position     *string `json:"position"`
}

type createEmployeePayload struct {
	employeePayload
	TemporaryPassword string `json:"temporary_password"`
}

type createResponse struct {
	Employee          EmployeeView `json:"employee"`
	TemporaryPassword string       `json:"temporary_password"`
}

// RegisterRoutes mendaftarkan route manajemen karyawan di bawah group API.
// Seluruh route hanya dapat diakses Admin/HR dengan sesi valid dan kata sandi
// yang sudah diganti.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, authHandler *auth.Handler) {
	group := api.Group("/employees")
	group.Use(
		authHandler.RequireAuth(),
		authHandler.RequirePasswordChanged(),
		authHandler.RequireRole(auth.RoleAdminHR),
	)

	group.POST("", h.Create)
	group.GET("", h.List)
	group.GET("/:id", h.Get)
	group.PUT("/:id", h.Update)
	group.POST("/:id/deactivate", h.Deactivate)
}

// Create melayani POST /api/v1/employees.
func (h *Handler) Create(c *gin.Context) {
	actor, ok := currentAdmin(c)
	if !ok {
		return
	}

	var payload createEmployeePayload
	if err := request.DecodeJSON(c, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	result, err := h.service.Create(c.Request.Context(), actor, payload.toInput())
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.Header("Location", "/api/v1/employees/"+result.Employee.ID)
	response.Success(c, http.StatusCreated, createResponse{
		Employee:          result.Employee,
		TemporaryPassword: result.TemporaryPassword,
	})
}

// List melayani GET /api/v1/employees.
func (h *Handler) List(c *gin.Context) {
	actor, ok := currentAdmin(c)
	if !ok {
		return
	}

	filter, fields := parseListFilter(c)
	if len(fields) > 0 {
		writeFieldErrors(c, fields)
		return
	}

	view, err := h.service.List(c.Request.Context(), actor, filter)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// Get melayani GET /api/v1/employees/:id.
func (h *Handler) Get(c *gin.Context) {
	actor, ok := currentAdmin(c)
	if !ok {
		return
	}
	id, ok := employeeID(c)
	if !ok {
		return
	}

	view, err := h.service.Get(c.Request.Context(), actor, id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// Update melayani PUT /api/v1/employees/:id.
func (h *Handler) Update(c *gin.Context) {
	actor, ok := currentAdmin(c)
	if !ok {
		return
	}
	id, ok := employeeID(c)
	if !ok {
		return
	}

	var payload employeePayload
	if err := request.DecodeJSON(c, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	view, err := h.service.Update(c.Request.Context(), actor, id, payload.toInput())
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// Deactivate melayani POST /api/v1/employees/:id/deactivate.
func (h *Handler) Deactivate(c *gin.Context) {
	actor, ok := currentAdmin(c)
	if !ok {
		return
	}
	id, ok := employeeID(c)
	if !ok {
		return
	}

	view, err := h.service.Deactivate(c.Request.Context(), actor, id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

func (p employeePayload) toInput() Input {
	return Input{
		Name:         p.Name,
		Email:        p.Email,
		Role:         p.Role,
		Status:       p.Status,
		TeamID:       p.TeamID,
		ManagerID:    p.ManagerID,
		EmployeeCode: p.EmployeeCode,
		Position:     p.Position,
	}
}

func (p createEmployeePayload) toInput() Input {
	input := p.employeePayload.toInput()
	input.TemporaryPassword = p.TemporaryPassword
	return input
}

func (h *Handler) handleError(c *gin.Context, err error) {
	var validationErr *ValidationError
	switch {
	case errors.As(err, &validationErr):
		writeFieldErrors(c, validationErr.Fields)
	case errors.Is(err, ErrNotFound):
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Karyawan tidak ditemukan.", nil)
	case errors.Is(err, ErrForbidden):
		response.Error(c, http.StatusForbidden, response.CodeForbidden, "Anda tidak memiliki akses untuk melakukan aksi ini.", nil)
	default:
		h.logger.ErrorContext(c.Request.Context(), "permintaan manajemen karyawan gagal", "error", err)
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

func currentAdmin(c *gin.Context) (auth.Principal, bool) {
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

func employeeID(c *gin.Context) (string, bool) {
	id := strings.ToLower(strings.TrimSpace(c.Param("id")))
	if !isValidUUID(id) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Karyawan tidak ditemukan.", nil)
		return "", false
	}
	return id, true
}
