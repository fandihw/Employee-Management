package schedule

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

var (
	hhmmPattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

func isValidUUID(value string) bool {
	return uuidPattern.MatchString(value)
}

// normalizeScheduleInput memvalidasi field jam kerja yang sama untuk jadwal
// organisasi dan individual. timezone diisi hanya untuk jadwal organisasi.
func normalizeScheduleInput(
	workStart, workEnd string,
	tolerance int,
	workDays []int,
	timezone string,
	validateTimezone bool,
) (normalizedSchedule, map[string]string) {
	fields := make(map[string]string)
	normalized := normalizedSchedule{LateToleranceMinutes: tolerance}

	start := strings.TrimSpace(workStart)
	if start == "" {
		fields["work_start"] = "Jam mulai wajib diisi."
	} else if !hhmmPattern.MatchString(start) {
		fields["work_start"] = "Format jam mulai harus HH:MM (00:00-23:59)."
	}
	normalized.WorkStart = start

	end := strings.TrimSpace(workEnd)
	if end == "" {
		fields["work_end"] = "Jam selesai wajib diisi."
	} else if !hhmmPattern.MatchString(end) {
		fields["work_end"] = "Format jam selesai harus HH:MM (00:00-23:59)."
	}
	normalized.WorkEnd = end

	if _, hasStartErr := fields["work_start"]; !hasStartErr {
		if _, hasEndErr := fields["work_end"]; !hasEndErr && end == start {
			fields["work_end"] = "Jam selesai tidak boleh sama dengan jam mulai; untuk shift lintas hari isi jam selesai lebih kecil dari jam mulai."
		}
	}

	if tolerance < 0 || tolerance > 240 {
		fields["late_tolerance_minutes"] = "Toleransi keterlambatan harus 0-240 menit."
	}

	if len(workDays) == 0 {
		fields["work_days"] = "Hari kerja wajib dipilih minimal satu hari."
	} else {
		seen := make(map[int]struct{}, len(workDays))
		valid := true
		normalizedDays := make([]int16, 0, len(workDays))
		for _, day := range workDays {
			if day < 1 || day > 7 {
				fields["work_days"] = "Hari kerja harus berupa angka 1 (Senin) sampai 7 (Minggu)."
				valid = false
				break
			}
			if _, duplicate := seen[day]; duplicate {
				fields["work_days"] = "Hari kerja tidak boleh duplikat."
				valid = false
				break
			}
			seen[day] = struct{}{}
			normalizedDays = append(normalizedDays, int16(day))
		}
		if valid {
			slices.Sort(normalizedDays)
			normalized.WorkDays = normalizedDays
		}
	}

	if validateTimezone {
		tz := strings.TrimSpace(timezone)
		switch {
		case tz == "":
			fields["timezone"] = "Zona waktu wajib diisi."
		case utf8.RuneCountInString(tz) > maxTimezoneLength:
			fields["timezone"] = fmt.Sprintf("Zona waktu maksimal %d karakter.", maxTimezoneLength)
		default:
			if _, err := time.LoadLocation(tz); err != nil {
				fields["timezone"] = "Zona waktu IANA tidak valid."
			} else {
				normalized.Timezone = tz
			}
		}
	}

	return normalized, fields
}

func addField(fields map[string]string, key, message string) {
	if _, exists := fields[key]; !exists {
		fields[key] = message
	}
}

func lateAfter(workStart string, tolerance int) string {
	parsed, err := time.Parse(hhmmLayout, workStart)
	if err != nil {
		return workStart
	}
	total := parsed.Hour()*60 + parsed.Minute() + tolerance
	const minutesPerDay = 24 * 60
	total = ((total % minutesPerDay) + minutesPerDay) % minutesPerDay
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}
