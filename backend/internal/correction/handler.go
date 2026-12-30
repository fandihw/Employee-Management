package correction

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

// UseCase adalah kontrak service koreksi yang dibutuhkan Handler.
type UseCase interface {
	Create(ctx context.Context, actor auth.Principal, employeeID string, input RequestInput) (CorrectionView, error)
	Get(ctx context.Context, actor auth.Principal, id string) (CorrectionView, error)
	List(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error)
	Histories(ctx context.Context, actor auth.Principal, id string) (HistoriesView, error)
	Update(ctx context.Context, actor auth.Principal, id string, input RequestInput) (CorrectionView, error)
	Decide(ctx context.Context, actor auth.Principal, id string, input DecisionInput) (CorrectionView, error)
}

// Handler melayani endpoint pengajuan koreksi absensi.
type Handler struct {
	service UseCase
	logger  *slog.Logger
}

// NewHandler membuat handler koreksi absensi.
func NewHandler(service UseCase, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

type createPayload struct {
	EmployeeID         string  `json:"employee_id"`
	WorkDate           string  `json:"work_date"`
	ProblemType        string  `json:"problem_type"`
	ProposedCheckInAt  *string `json:"proposed_check_in_at"`
	ProposedCheckOutAt *string `json:"proposed_check_out_at"`
	Reason             string  `json:"reason"`
}

type updatePayload struct {
	WorkDate           string  `json:"work_date"`
	ProblemType        string  `json:"problem_type"`
	ProposedCheckInAt  *string `json:"proposed_check_in_at"`
	ProposedCheckOutAt *string `json:"proposed_check_out_at"`
	Reason             string  `json:"reason"`
}

type decisionPayload struct {
	Decision     string  `json:"decision"`
	DecisionNote *string `json:"decision_note"`
}

// RegisterRoutes mendaftarkan route koreksi di bawah group API (/api/v1).
// Semua route memerlukan sesi valid dan kata sandi yang sudah diganti.
// Update dibatasi untuk Manajer; keputusan dibatasi untuk Admin/HR.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, authHandler *auth.Handler) {
	group := api.Group("/corrections")
	group.Use(authHandler.RequireAuth(), authHandler.RequirePasswordChanged())

	group.POST("", h.Create)
	group.GET("", h.List)
	group.GET("/:id", h.Get)
	group.GET("/:id/histories", h.Histories)
	group.PUT("/:id", authHandler.RequireRole(auth.RoleManajer), h.Update)
	group.POST("/:id/decision", authHandler.RequireRole(auth.RoleAdminHR), h.Decide)
}

// Create melayani POST /api/v1/corrections.
func (h *Handler) Create(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}

	var payload createPayload
	if err := request.DecodeJSON(c, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	view, err := h.service.Create(c.Request.Context(), actor, payload.EmployeeID, RequestInput{
		WorkDate:           payload.WorkDate,
		ProblemType:        payload.ProblemType,
		ProposedCheckInAt:  payload.ProposedCheckInAt,
		ProposedCheckOutAt: payload.ProposedCheckOutAt,
		Reason:             payload.Reason,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.Header("Location", "/api/v1/corrections/"+view.ID)
	response.Success(c, http.StatusCreated, view)
}

// List melayani GET /api/v1/corrections.
func (h *Handler) List(c *gin.Context) {
	actor, ok := currentActor(c)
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

// Get melayani GET /api/v1/corrections/:id.
func (h *Handler) Get(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	id, ok := correctionID(c)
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

// Histories melayani GET /api/v1/corrections/:id/histories.
func (h *Handler) Histories(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	id, ok := correctionID(c)
	if !ok {
		return
	}

	view, err := h.service.Histories(c.Request.Context(), actor, id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// Update melayani PUT /api/v1/corrections/:id (khusus Manajer).
func (h *Handler) Update(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	id, ok := correctionID(c)
	if !ok {
		return
	}

	var payload updatePayload
	if err := request.DecodeJSON(c, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	view, err := h.service.Update(c.Request.Context(), actor, id, RequestInput{
		WorkDate:           payload.WorkDate,
		ProblemType:        payload.ProblemType,
		ProposedCheckInAt:  payload.ProposedCheckInAt,
		ProposedCheckOutAt: payload.ProposedCheckOutAt,
		Reason:             payload.Reason,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// Decide melayani POST /api/v1/corrections/:id/decision (khusus Admin/HR).
func (h *Handler) Decide(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}
	id, ok := correctionID(c)
	if !ok {
		return
	}

	var payload decisionPayload
	if err := request.DecodeJSON(c, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	view, err := h.service.Decide(c.Request.Context(), actor, id, DecisionInput{
		Decision:     payload.Decision,
		DecisionNote: payload.DecisionNote,
	})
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
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Pengajuan koreksi tidak ditemukan.", nil)
	case errors.Is(err, ErrForbidden):
		response.Error(c, http.StatusForbidden, response.CodeForbidden, "Anda tidak memiliki akses untuk melakukan aksi ini.", nil)
	case errors.Is(err, ErrNotPending):
		response.Error(c, http.StatusConflict, response.CodeCorrectionNotPending, "Pengajuan sudah diputuskan dan tidak dapat diubah atau diputuskan ulang.", nil)
	case errors.Is(err, ErrDuplicatePending):
		response.Error(c, http.StatusConflict, response.CodeDuplicateCorrection, "Masih ada pengajuan menunggu dengan tanggal dan jenis masalah yang sama.", nil)
	case errors.Is(err, ErrNotApplicable):
		response.Error(c, http.StatusConflict, response.CodeCorrectionNotApplicable, "Pengajuan tidak dapat diterapkan karena data absensi pada tanggal tersebut sudah berubah atau tidak sesuai.", nil)
	default:
		h.logger.ErrorContext(c.Request.Context(), "permintaan koreksi absensi gagal", "error", err)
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

func correctionID(c *gin.Context) (string, bool) {
	id := strings.ToLower(strings.TrimSpace(c.Param("id")))
	if !isValidUUID(id) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Pengajuan koreksi tidak ditemukan.", nil)
		return "", false
	}
	return id, true
}
