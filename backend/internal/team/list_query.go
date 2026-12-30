package team

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// parseListFilter membaca query GET /api/v1/teams. Filter opsional: search,
// page, per_page. Parameter asing diabaikan.
func parseListFilter(c *gin.Context) (ListFilter, map[string]string) {
	query := c.Request.URL.Query()
	filter := ListFilter{
		Page:    defaultListPage,
		PerPage: defaultListPerPage,
	}
	fields := make(map[string]string)

	search := strings.TrimSpace(query.Get("search"))
	if search != "" {
		if runeCount(search) > maxSearchLength {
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
		if err != nil || parsed < 1 || parsed > maxListPerPage {
			fields["per_page"] = "Jumlah per halaman harus berupa bilangan bulat 1-100."
		} else {
			filter.PerPage = int(parsed)
		}
	}

	return filter, fields
}
