package attendance

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// parseAuditLogFilter membaca query GET /api/v1/attendance/audit-logs. Semua
// filter opsional: employee_id, attendance_id, action, from, to, page, per_page.
func parseAuditLogFilter(c *gin.Context) (AuditLogFilter, map[string]string) {
	query := c.Request.URL.Query()
	filter := AuditLogFilter{
		Page:    defaultHistoryPage,
		PerPage: defaultHistoryPerPage,
	}
	fields := make(map[string]string)

	employeeID := strings.ToLower(strings.TrimSpace(query.Get("employee_id")))
	if employeeID != "" {
		if !isValidUUID(employeeID) {
			fields["employee_id"] = "Format employee_id tidak valid."
		} else {
			filter.EmployeeID = employeeID
		}
	}

	attendanceID := strings.ToLower(strings.TrimSpace(query.Get("attendance_id")))
	if attendanceID != "" {
		if !isValidUUID(attendanceID) {
			fields["attendance_id"] = "Format attendance_id tidak valid."
		} else {
			filter.AttendanceID = attendanceID
		}
	}

	action := normalizeDecisionValue(query.Get("action"))
	if action != "" {
		if !validAuditAction(action) {
			fields["action"] = "Aksi tidak valid. Gunakan koreksi_manual atau koreksi_pengajuan."
		} else {
			filter.Action = action
		}
	}

	from := strings.TrimSpace(query.Get("from"))
	if from != "" {
		if !validDate(from) {
			fields["from"] = "Format tanggal tidak valid. Gunakan YYYY-MM-DD."
		} else {
			filter.From = from
		}
	}
	to := strings.TrimSpace(query.Get("to"))
	if to != "" {
		if !validDate(to) {
			fields["to"] = "Format tanggal tidak valid. Gunakan YYYY-MM-DD."
		} else {
			filter.To = to
		}
	}
	if _, fromErr := fields["from"]; !fromErr {
		if _, toErr := fields["to"]; !toErr && from != "" && to != "" && from > to {
			fields["to"] = "Tanggal akhir tidak boleh sebelum tanggal mulai."
		}
	}

	rawPage := strings.TrimSpace(query.Get("page"))
	if rawPage != "" {
		parsed, err := strconv.ParseInt(rawPage, 10, 32)
		if err != nil || parsed < 1 {
			fields["page"] = "Halaman harus berupa bilangan bulat minimal 1."
		} else {
			filter.Page = int(parsed)
		}
	}

	rawPerPage := strings.TrimSpace(query.Get("per_page"))
	if rawPerPage != "" {
		parsed, err := strconv.ParseInt(rawPerPage, 10, 32)
		if err != nil || parsed < 1 || parsed > maxHistoryPerPage {
			fields["per_page"] = "Jumlah per halaman harus berupa bilangan bulat 1-100."
		} else {
			filter.PerPage = int(parsed)
		}
	}

	return filter, fields
}
