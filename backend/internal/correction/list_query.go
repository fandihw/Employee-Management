package correction

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// parseListFilter membaca query GET /api/v1/corrections tanpa pernah menerima
// pembatasan role dari klien. Status dan employee_id opsional; page >= 1;
// per_page 1-100 (default 10).
func parseListFilter(c *gin.Context) (ListFilter, map[string]string) {
	query := c.Request.URL.Query()
	filter := ListFilter{
		Page:    defaultListPage,
		PerPage: defaultListPerPage,
	}
	fields := make(map[string]string)

	status := strings.TrimSpace(query.Get("status"))
	if status != "" {
		switch status {
		case StatusPending, StatusApproved, StatusRejected:
			filter.Status = status
		default:
			fields["status"] = "Status tidak valid. Gunakan menunggu, disetujui, atau ditolak."
		}
	}

	employeeID := strings.TrimSpace(query.Get("employee_id"))
	if employeeID != "" {
		normalized := strings.ToLower(employeeID)
		if !isValidUUID(normalized) {
			fields["employee_id"] = "Format employee_id tidak valid."
		} else {
			filter.EmployeeID = normalized
		}
	}

	search := strings.TrimSpace(query.Get("search"))
	if search != "" {
		if runeCount(search) > 100 {
			fields["search"] = "Kata kunci maksimal 100 karakter."
		} else {
			filter.Search = search
		}
	}

	teamID := strings.ToLower(strings.TrimSpace(query.Get("team_id")))
	if teamID != "" {
		if !isValidUUID(teamID) {
			fields["team_id"] = "Format team_id tidak valid."
		} else {
			filter.TeamID = teamID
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
	if _, hasFromErr := fields["from"]; !hasFromErr {
		if _, hasToErr := fields["to"]; !hasToErr && filter.From != "" && filter.To != "" && filter.From > filter.To {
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
		if err != nil || parsed < 1 || parsed > maxListPerPage {
			fields["per_page"] = "Jumlah per halaman harus berupa bilangan bulat 1-100."
		} else {
			filter.PerPage = int(parsed)
		}
	}

	return filter, fields
}
