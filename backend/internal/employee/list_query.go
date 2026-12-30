package employee

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// parseListFilter membaca query GET /api/v1/employees. Semua filter opsional:
// search (nama/email/kode), role, status, team_id, manager_id, page, per_page.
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

	role := strings.ToLower(strings.TrimSpace(query.Get("role")))
	if role != "" {
		if !validRole(role) {
			fields["role"] = "Role tidak valid. Gunakan karyawan, manajer, atau admin_hr."
		} else {
			filter.Role = role
		}
	}

	status := strings.ToLower(strings.TrimSpace(query.Get("status")))
	if status != "" {
		if !validListStatus(status) {
			fields["status"] = "Status tidak valid. Gunakan active, inactive, atau pending_activation."
		} else {
			filter.Status = status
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

	managerID := strings.ToLower(strings.TrimSpace(query.Get("manager_id")))
	if managerID != "" {
		if !isValidUUID(managerID) {
			fields["manager_id"] = "Format manager_id tidak valid."
		} else {
			filter.ManagerID = managerID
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
