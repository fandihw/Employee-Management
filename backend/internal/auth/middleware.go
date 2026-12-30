package auth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/response"
)

const principalContextKey = "auth.principal"

// PrincipalFromContext mengambil principal yang dipasang oleh RequireAuth.
func PrincipalFromContext(c *gin.Context) (Principal, bool) {
	value, exists := c.Get(principalContextKey)
	if !exists {
		return Principal{}, false
	}
	principal, ok := value.(Principal)
	return principal, ok
}

// RequireAuth memvalidasi header Authorization: Bearer <token>, lalu memasang
// Principal pada context Gin. Token tidak valid selalu menghasilkan 401.
func (h *Handler) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken, ok := parseBearerToken(c.GetHeader("Authorization"))
		if !ok {
			abortUnauthorized(c)
			return
		}

		principal, err := h.service.Authenticate(c.Request.Context(), rawToken)
		if err != nil {
			if errors.Is(err, ErrInvalidSession) {
				abortUnauthorized(c)
				return
			}
			h.logger.ErrorContext(c.Request.Context(), "autentikasi request gagal", "error", err)
			response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "Terjadi kesalahan pada server.", nil)
			return
		}

		c.Set(principalContextKey, principal)
		c.Next()
	}
}

// RequirePasswordChanged menolak pengguna yang masih memakai kata sandi
// sementara. Pasang middleware ini setelah RequireAuth pada seluruh route
// bisnis (bukan route /auth/me, /auth/logout, /auth/change-password).
func (h *Handler) RequirePasswordChanged() gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := PrincipalFromContext(c)
		if !ok {
			abortUnauthorized(c)
			return
		}
		if principal.User.MustChangePassword {
			response.Error(
				c,
				http.StatusForbidden,
				response.CodePasswordChangeRequired,
				"Anda harus mengganti kata sandi sementara sebelum melanjutkan.",
				nil,
			)
			return
		}
		c.Next()
	}
}

// RequireRole membatasi route hanya untuk role tertentu. Pasang setelah
// RequireAuth. Jika tidak ada role yang diberikan, seluruh akses ditolak.
func (h *Handler) RequireRole(roles ...Role) gin.HandlerFunc {
	allowed := make(map[Role]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}

	return func(c *gin.Context) {
		principal, ok := PrincipalFromContext(c)
		if !ok {
			abortUnauthorized(c)
			return
		}
		if _, permitted := allowed[principal.User.Role]; !permitted {
			response.Error(
				c,
				http.StatusForbidden,
				response.CodeForbidden,
				"Anda tidak memiliki akses ke resource ini.",
				nil,
			)
			return
		}
		c.Next()
	}
}

func abortUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	response.Error(
		c,
		http.StatusUnauthorized,
		response.CodeUnauthorized,
		"Sesi tidak valid atau sudah berakhir. Silakan login kembali.",
		nil,
	)
}
