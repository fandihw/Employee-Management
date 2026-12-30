package attendance

import (
	"errors"
	"fmt"
	"time"
)

// IsWorkdayDate melaporkan apakah tanggal kalender workDate (YYYY-MM-DD)
// termasuk dalam workDays (ISO 1=Senin ... 7=Minggu). Fungsi ini murni
// kalender; zona waktu tidak memengaruhi nama hari suatu tanggal.
func IsWorkdayDate(workDays []int16, workDate string) (bool, error) {
	parsed, err := time.Parse(dateLayout, workDate)
	if err != nil {
		return false, fmt.Errorf("tanggal kerja %q tidak valid: %w", workDate, err)
	}
	return containsWorkDay(workDays, isoWeekday(parsed.Weekday())), nil
}

// CheckInStatus menentukan status absensi dari waktu check-in terhadap jam
// mulai kerja + toleransi pada tanggal dan zona waktu tertentu.
// Check-in tepat pada batas toleransi dianggap sudah_check_in; hanya waktu
// setelah batas yang dianggap terlambat.
func CheckInStatus(
	checkInAt time.Time,
	workDate string,
	workStart string,
	toleranceMinutes int,
	location *time.Location,
) (string, error) {
	if location == nil {
		return "", errors.New("zona waktu tidak boleh nil")
	}
	startAt, err := scheduleInstant(workDate, workStart, location)
	if err != nil {
		return "", fmt.Errorf("menghitung waktu mulai kerja: %w", err)
	}
	lateCutoff := startAt.Add(time.Duration(toleranceMinutes) * time.Minute)
	if checkInAt.After(lateCutoff) {
		return StatusTerlambat, nil
	}
	return StatusSudahCheckIn, nil
}
