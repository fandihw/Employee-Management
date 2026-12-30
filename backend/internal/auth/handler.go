package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/request"
	"employee-management/backend/internal/response"
)

// UseCase adalah kontrak service autentikasi yang dibutuhkan Handler.
// *Service memenuhi interface ini.
type UseCase interface {
	Login(ctx context.Context, email, password string) (LoginResult, error)
	Profile(ctx context.Context, userID string) (Profile, error)
	Authenticate(ctx context.Context, rawToken string) (Principal, error)
	Logout(ctx context.Context, sessionID string) error
	ChangePassword(ctx context.Context, userID, currentSessionID, currentPassword, newPassword string) error
}

// Handler melayani endpoint autentikasi dan menyediakan middleware terkait.
type Handler struct {
	service UseCase
	logger  *slog.Logger
}

// NewHandler membuat handler autentikasi.
func NewHandler(service UseCase, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: service, logger: logger}
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	TokenType string    `json:"token_type"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type messageResponse struct {
	Message string `json:"message"`
}

// RegisterRoutes mendaftarkan route autentikasi di bawah group API (mis. /api/v1).
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	group := api.Group("/auth")

	group.POST("/login", h.Login)

	protected := group.Group("")
	protected.Use(h.RequireAuth())
	protected.GET("/me", h.Me)
	protected.POST("/logout", h.Logout)
	protected.POST("/change-password", h.ChangePassword)
}

// Login melayani POST /api/v1/auth/login.
func (h *Handler) Login(c *gin.Context) {
	var payload loginRequest
	if err := request.DecodeJSON(c, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	email := normalizeEmail(payload.Email)
	fields := make(map[string]string)
	if message := ValidateEmail(email); message != "" {
		fields["email"] = message
	}
	if message := validateLoginPassword(payload.Password); message != "" {
		fields["password"] = message
	}
	if len(fields) > 0 {
		writeValidationError(c, fields)
		return
	}

	result, err := h.service.Login(c.Request.Context(), email, payload.Password)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(c, http.StatusOK, loginResponse{
		Token:     result.Token,
		TokenType: "Bearer",
		ExpiresAt: result.ExpiresAt,
		User:      result.User,
	})
}

// Me melayani GET /api/v1/auth/me.
func (h *Handler) Me(c *gin.Context) {
	principal, ok := PrincipalFromContext(c)
	if !ok {
		abortUnauthorized(c)
		return
	}
	profile, err := h.service.Profile(c.Request.Context(), principal.User.ID)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, profile)
}

// Logout melayani POST /api/v1/auth/logout.
func (h *Handler) Logout(c *gin.Context) {
	principal, ok := PrincipalFromContext(c)
	if !ok {
		abortUnauthorized(c)
		return
	}

	if err := h.service.Logout(c.Request.Context(), principal.SessionID); err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, messageResponse{Message: "Logout berhasil."})
}

// ChangePassword melayani POST /api/v1/auth/change-password.
func (h *Handler) ChangePassword(c *gin.Context) {
	principal, ok := PrincipalFromContext(c)
	if !ok {
		abortUnauthorized(c)
		return
	}

	var payload changePasswordRequest
	if err := request.DecodeJSON(c, &payload); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeBadRequest, "Format JSON tidak valid.", nil)
		return
	}

	fields := make(map[string]string)
	if message := validateCurrentPassword(payload.CurrentPassword); message != "" {
		fields["current_password"] = message
	}
	if message := ValidateNewPassword(payload.NewPassword); message != "" {
		fields["new_password"] = message
	}
	if len(fields) > 0 {
		writeValidationError(c, fields)
		return
	}

	err := h.service.ChangePassword(
		c.Request.Context(),
		principal.User.ID,
		principal.SessionID,
		payload.CurrentPassword,
		payload.NewPassword,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(c, http.StatusOK, messageResponse{Message: "Kata sandi berhasil diperbarui."})
}

func (h *Handler) handleError(c *gin.Context, err error) {
	var validationErr *ValidationError
	switch {
	case errors.As(err, &validationErr):
		writeValidationError(c, validationErr.Fields)
	case errors.Is(err, ErrInvalidCredentials):
		response.Error(c, http.StatusUnauthorized, response.CodeInvalidCredentials, "Email atau kata sandi salah.", nil)
	case errors.Is(err, ErrAccountInactive):
		response.Error(c, http.StatusForbidden, response.CodeAccountInactive, "Akun Anda tidak aktif. Hubungi Admin/HR.", nil)
	case errors.Is(err, ErrInvalidSession):
		abortUnauthorized(c)
	case errors.Is(err, ErrInvalidCurrentPassword):
		writeValidationError(c, map[string]string{"current_password": "Kata sandi saat ini salah."})
	case errors.Is(err, ErrPasswordReuse):
		writeValidationError(c, map[string]string{"new_password": "Kata sandi baru harus berbeda dari kata sandi saat ini."})
	default:
		h.logger.ErrorContext(c.Request.Context(), "permintaan autentikasi gagal", "error", err)
		response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "Terjadi kesalahan pada server.", nil)
	}
}

func writeValidationError(c *gin.Context, fields map[string]string) {
	response.Error(
		c,
		http.StatusUnprocessableEntity,
		response.CodeValidationError,
		"Data yang dikirim tidak valid.",
		map[string]any{"fields": fields},
	)
}
