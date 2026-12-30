package attendance

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// parseRecordsFilter membaca query GET /api/v1/attendance/records. Semua
// filter opsional: search, from, to, status, team_id, corrected, page,
// per_page. Rentang tanggal inklusif dan boleh hanya salah satu.
func parseRecordsFilter(c *gin.Context) (RecordsFilter, map[string]string) {
	query := c.Request.URL.Query()
	filter := RecordsFilter{
		Page:    defaultHistoryPage,
		PerPage: defaultHistoryPerPage,
	}
	fields := make(map[string]string)

	search := strings.TrimSpace(query.Get("search"))
	if search != "" {
		if runeCount(search) > 100 {
			fields["search"] = "Kata kunci maksimal 100 karakter."
		} else {
			filter.Search = search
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

	employeeID := strings.ToLower(strings.TrimSpace(query.Get("employee_id")))
	if employeeID != "" {
		if !isValidUUID(employeeID) {
			fields["employee_id"] = "Format employee_id tidak valid."
		} else {
			filter.EmployeeID = employeeID
		}
	}

	status := strings.TrimSpace(query.Get("status"))
	if status != "" {
		switch status {
		case StatusSudahCheckIn, StatusTerlambat:
			filter.Status = status
		default:
			fields["status"] = "Status tidak valid. Gunakan sudah_check_in atau terlambat."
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

	corrected := strings.TrimSpace(query.Get("corrected"))
	if corrected != "" {
		switch corrected {
		case "true":
			filter.Corrected = true
		case "false":
			filter.Corrected = false
		default:
			fields["corrected"] = "Parameter corrected harus true atau false."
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
