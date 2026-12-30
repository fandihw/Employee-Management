package attendance

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// parseHistoryFilter membaca query string riwayat tanpa pernah menerima
// user_id dari klien. Kesalahan dikembalikan per field dalam bahasa Indonesia.
//
// Parameter: month (YYYY-MM) ATAU from+to (YYYY-MM-DD inklusif), page (>=1),
// per_page (1-100). Default page=1, per_page=10.
func parseHistoryFilter(c *gin.Context) (HistoryFilter, map[string]string) {
	query := c.Request.URL.Query()
	month := strings.TrimSpace(query.Get("month"))
	from := strings.TrimSpace(query.Get("from"))
	to := strings.TrimSpace(query.Get("to"))

	filter := HistoryFilter{
		Page:    defaultHistoryPage,
		PerPage: defaultHistoryPerPage,
	}
	fields := make(map[string]string)

	switch {
	case month != "" && (from != "" || to != ""):
		fields["month"] = "Gunakan salah satu filter: month atau from/to, tidak keduanya."
	case month != "":
		if !validMonth(month) {
			fields["month"] = "Format bulan tidak valid. Gunakan YYYY-MM."
		} else {
			filter.Month = month
		}
	case from != "" || to != "":
		validFrom, validTo := true, true
		if from == "" {
			fields["from"] = "Tanggal mulai wajib diisi bila tanggal akhir diisi."
			validFrom = false
		} else if !validDate(from) {
			fields["from"] = "Format tanggal tidak valid. Gunakan YYYY-MM-DD."
			validFrom = false
		}
		if to == "" {
			fields["to"] = "Tanggal akhir wajib diisi bila tanggal mulai diisi."
			validTo = false
		} else if !validDate(to) {
			fields["to"] = "Format tanggal tidak valid. Gunakan YYYY-MM-DD."
			validTo = false
		}
		if validFrom && validTo && from > to {
			fields["to"] = "Tanggal akhir tidak boleh lebih awal dari tanggal mulai."
			validTo = false
		}
		if validFrom && validTo {
			filter.From = from
			filter.To = to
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
