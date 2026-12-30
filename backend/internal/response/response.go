// Package response menyediakan format respons JSON yang konsisten untuk API.
package response

import "github.com/gin-gonic/gin"

// Kode error yang dipakai lintas endpoint. Kode baru ditambahkan saat fitur
// terkait dibuat agar daftar ini tidak berisi nilai yang tidak terpakai.
const (
	CodeBadRequest              = "BAD_REQUEST"
	CodeValidationError         = "VALIDATION_ERROR"
	CodeInvalidCredentials      = "INVALID_CREDENTIALS"
	CodeAccountInactive         = "ACCOUNT_INACTIVE"
	CodeUnauthorized            = "UNAUTHORIZED"
	CodeForbidden               = "FORBIDDEN"
	CodePasswordChangeRequired  = "PASSWORD_CHANGE_REQUIRED"
	CodeScheduleNotConfigured   = "SCHEDULE_NOT_CONFIGURED"
	CodeNonWorkingDay           = "NON_WORKING_DAY"
	CodeAlreadyCheckedIn        = "ALREADY_CHECKED_IN"
	CodeNotCheckedIn            = "NOT_CHECKED_IN"
	CodeAlreadyCheckedOut       = "ALREADY_CHECKED_OUT"
	CodeCorrectionNotPending    = "CORRECTION_NOT_PENDING"
	CodeDuplicateCorrection     = "DUPLICATE_CORRECTION"
	CodeCorrectionNotApplicable = "CORRECTION_NOT_APPLICABLE"
	CodeTeamInUse               = "TEAM_IN_USE"
	CodeNotFound                = "NOT_FOUND"
	CodeMethodNotAllowed        = "METHOD_NOT_ALLOWED"
	CodeInternalError           = "INTERNAL_SERVER_ERROR"
	CodeServiceUnavailable      = "SERVICE_UNAVAILABLE"
)

type successEnvelope struct {
	Data any `json:"data"`
}

type errorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody adalah isi field "error" pada respons gagal.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// Success menulis respons sukses dengan envelope {"data": ...}.
func Success(c *gin.Context, status int, data any) {
	c.JSON(status, successEnvelope{Data: data})
}

// Error menulis respons gagal dengan envelope {"error": {...}} dan
// menghentikan rantai handler berikutnya.
func Error(c *gin.Context, status int, code, message string, details any) {
	c.AbortWithStatusJSON(status, errorEnvelope{
		Error: ErrorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}
