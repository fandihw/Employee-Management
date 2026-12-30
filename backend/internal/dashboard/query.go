package dashboard

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// parseFilter membaca query GET /api/v1/dashboard: date, status, search, page,
// per_page. Parameter asing diabaikan.
func parseFilter(c *gin.Context) (Filter, map[string]string) {
	query := c.Request.URL.Query()
	filter := Filter{
		Page:    defaultPage,
		PerPage: defaultPerPage,
	}
	fields := make(map[string]string)

	date := strings.TrimSpace(query.Get("date"))
	if date != "" {
		if !validDate(date) {
			fields["date"] = "Format tanggal tidak valid. Gunakan YYYY-MM-DD."
		} else {
			filter.Date = date
		}
	}

	status := strings.ToLower(strings.TrimSpace(query.Get("status")))
	if status != "" {
		switch status {
		case StatusBelumCheckIn, StatusSudahCheckIn, StatusTerlambat:
			filter.Status = status
		default:
			fields["status"] = "Status tidak valid. Gunakan belum_check_in, sudah_check_in, atau terlambat."
		}
	}

	search := strings.TrimSpace(query.Get("search"))
	if search != "" {
		if len([]rune(search)) > maxSearch {
			fields["search"] = "Kata kunci maksimal 100 karakter."
		} else {
			filter.Search = search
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
		if err != nil || parsed < 1 || parsed > maxPerPage {
			fields["per_page"] = "Jumlah per halaman harus berupa bilangan bulat 1-100."
		} else {
			filter.PerPage = int(parsed)
		}
	}

	return filter, fields
}
