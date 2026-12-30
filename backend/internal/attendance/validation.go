package attendance

import (
	"regexp"
	"time"
)

var (
	monthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
	datePattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// validMonth memastikan format YYYY-MM dan bulan 01-12 dengan tahun >= 1.
func validMonth(value string) bool {
	if !monthPattern.MatchString(value) {
		return false
	}
	parsed, err := time.Parse("2006-01", value)
	return err == nil && parsed.Year() >= 1
}

// validDate memastikan format YYYY-MM-DD dan tanggal benar-benar ada di kalender.
func validDate(value string) bool {
	if !datePattern.MatchString(value) {
		return false
	}
	parsed, err := time.Parse(dateLayout, value)
	return err == nil && parsed.Year() >= 1
}
