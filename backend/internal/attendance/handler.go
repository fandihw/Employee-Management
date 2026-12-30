package attendance

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/request"
	"employee-management/backend/internal/response"
)

// UseCase adalah kontrak service absensi yang dibutuhkan Handler.
type UseCase interface {
	Today(ctx context.Context, userID string) (TodayView, error)
	CheckIn(ctx context.Context, userID string) (TodayView, error)
	CheckOut(ctx context.Context, userID string) (TodayView, error)
	History(ctx context.Context, userID string, filter HistoryFilter) (HistoryView, error)
	ManualCorrection(ctx context.Context, actor auth.Principal, input ManualCorrectionInput) (ManualCorrectionResult, error)
	AuditLogs(ctx context.Context, actor auth.Principal, filter AuditLogFilter) (AuditLogListView, error)
	Records(ctx context.Context, actor auth.Principal, filter RecordsFilter) (RecordsListView, error)
	RecordDetail(ctx context.Context, actor auth.Principal, attendanceID string) (RecordDetailView, error)
}

// Handler melayani endpoint absensi harian.
type Handler struct {
	service UseCase
	logger  *slog.Logger
}

// NewHandler membuat handler absensi.
func NewHandler(service UseCase, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

// RegisterRoutes mendaftarkan route absensi di bawah group API (/api/v1).
// Semua role adalah karyawan sehingga tidak ada pembatasan role di sini, tetapi
// seluruh route tetap mewajibkan sesi valid dan kata sandi yang sudah diganti.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, authHandler *auth.Handler) {
	group := api.Group("/attendance")
	group.Use(authHandler.RequireAuth(), authHandler.RequirePasswordChanged())

	group.GET("/today", h.Today)
	group.GET("/history", h.History)
	group.POST("/check-in", h.CheckIn)
	group.POST("/check-out", h.CheckOut)
	group.POST("/manual-corrections", authHandler.RequireRole(auth.RoleAdminHR), h.ManualCorrection)
	group.GET("/audit-logs", authHandler.RequireRole(auth.RoleAdminHR), h.AuditLogs)
	group.GET("/records", authHandler.RequireRole(auth.RoleAdminHR, auth.RoleManajer), h.Records)
	group.GET("/records/:id", h.RecordDetail)
}

// Records melayani GET /api/v1/attendance/records (Admin/HR dan Manajer).
func (h *Handler) Records(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}

	filter, fields := parseRecordsFilter(c)
	if len(fields) > 0 {
		writeFieldValidationError(c, fields)
		return
	}

	view, err := h.service.Records(c.Request.Context(), actor, filter)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// RecordDetail melayani GET /api/v1/attendance/records/:id.
func (h *Handler) RecordDetail(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}

	view, err := h.service.RecordDetail(c.Request.Context(), actor, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// ManualCorrection melayani POST /api/v1/attendance/manual-corrections (khusus
// Admin/HR).
func (h *Handler) ManualCorrection(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}

	var input ManualCorrectionInput
	if err := request.DecodeJSON(c, &input); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	result, err := h.service.ManualCorrection(c.Request.Context(), actor, input)
	if err != nil {
		h.handleError(c, err)
		return
	}
	status := http.StatusOK
	if result.Action == ManualActionCreated {
		status = http.StatusCreated
		c.Header("Location", "/api/v1/attendance/audit-logs?attendance_id="+result.Attendance.ID)
	}
	response.Success(c, status, result)
}

// AuditLogs melayani GET /api/v1/attendance/audit-logs (khusus Admin/HR).
func (h *Handler) AuditLogs(c *gin.Context) {
	actor, ok := currentActor(c)
	if !ok {
		return
	}

	filter, fields := parseAuditLogFilter(c)
	if len(fields) > 0 {
		writeFieldValidationError(c, fields)
		return
	}

	view, err := h.service.AuditLogs(c.Request.Context(), actor, filter)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// Today melayani GET /api/v1/attendance/today.
func (h *Handler) Today(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	view, err := h.service.Today(c.Request.Context(), userID)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// History melayani GET /api/v1/attendance/history.
func (h *Handler) History(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	filter, fields := parseHistoryFilter(c)
	if len(fields) > 0 {
		writeFieldValidationError(c, fields)
		return
	}

	view, err := h.service.History(c.Request.Context(), userID, filter)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, view)
}

// CheckIn melayani POST /api/v1/attendance/check-in.
func (h *Handler) CheckIn(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	view, err := h.service.CheckIn(c.Request.Context(), userID)
	if err != nil {
		h.handleError(c, err)
		return
	}
	c.Header("Location", "/api/v1/attendance/today")
	response.Success(c, http.StatusCreated, view)
}

// CheckOut melayani POST /api/v1/attendance/check-out.
func (h *Handler) CheckOut(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	view, err := h.service.CheckOut(c.Request.Context(), userID)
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
		writeFieldValidationError(c, validationErr.Fields)
	case errors.Is(err, ErrForbidden):
		response.Error(c, http.StatusForbidden, response.CodeForbidden, "Anda tidak memiliki akses untuk melakukan aksi ini.", nil)
	case errors.Is(err, ErrEmployeeNotFound):
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Karyawan tidak ditemukan.", nil)
	case errors.Is(err, errAttendanceNotFound):
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "Catatan absensi tidak ditemukan.", nil)
	case errors.Is(err, ErrScheduleNotConfigured):
		response.Error(c, http.StatusConflict, response.CodeScheduleNotConfigured, "Jadwal kerja belum dikonfigurasi. Hubungi Admin/HR.", nil)
	case errors.Is(err, ErrNonWorkingDay):
		response.Error(c, http.StatusConflict, response.CodeNonWorkingDay, "Hari ini bukan hari kerja.", nil)
	case errors.Is(err, ErrAlreadyCheckedIn):
		response.Error(c, http.StatusConflict, response.CodeAlreadyCheckedIn, "Anda sudah melakukan check-in hari ini.", nil)
	case errors.Is(err, ErrNotCheckedIn):
		response.Error(c, http.StatusConflict, response.CodeNotCheckedIn, "Anda belum melakukan check-in hari ini.", nil)
	case errors.Is(err, ErrAlreadyCheckedOut):
		response.Error(c, http.StatusConflict, response.CodeAlreadyCheckedOut, "Anda sudah melakukan check-out hari ini.", nil)
	default:
		h.logger.ErrorContext(c.Request.Context(), "permintaan absensi gagal", "error", err)
		response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "Terjadi kesalahan pada server.", nil)
	}
}

func writeFieldValidationError(c *gin.Context, fields map[string]string) {
	response.Error(
		c,
		http.StatusUnprocessableEntity,
		response.CodeValidationError,
		"Data yang dikirim tidak valid.",
		map[string]any{"fields": fields},
	)
}

func currentUserID(c *gin.Context) (string, bool) {
	principal, ok := currentActor(c)
	if !ok {
		return "", false
	}
	return principal.User.ID, true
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
