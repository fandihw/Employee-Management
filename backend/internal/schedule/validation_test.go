package schedule

import "testing"

func TestNormalizeScheduleInputShiftTypes(t *testing.T) {
	t.Run("shift siang biasa 08:00-17:00 diterima", func(t *testing.T) {
		normalized, fields := normalizeScheduleInput("08:00", "17:00", 15, []int{1, 2, 3, 4, 5}, "Asia/Jakarta", true)
		if len(fields) > 0 {
			t.Fatalf("fields = %v, want kosong", fields)
		}
		if normalized.WorkStart != "08:00" || normalized.WorkEnd != "17:00" {
			t.Errorf("jam kerja = %s-%s, want 08:00-17:00", normalized.WorkStart, normalized.WorkEnd)
		}
	})

	t.Run("shift malam lintas hari 17:00-08:04 diterima", func(t *testing.T) {
		normalized, fields := normalizeScheduleInput("17:00", "08:04", 10, []int{1, 2, 3, 4, 5}, "Asia/Jakarta", true)
		if len(fields) > 0 {
			t.Fatalf("fields = %v, want kosong (shift lintas hari)", fields)
		}
		if normalized.WorkStart != "17:00" || normalized.WorkEnd != "08:04" {
			t.Errorf("jam kerja = %s-%s, want 17:00-08:04", normalized.WorkStart, normalized.WorkEnd)
		}
	})

	t.Run("shift malam 22:00-06:00 diterima dan late_after melewati tengah malam", func(t *testing.T) {
		normalized, fields := normalizeScheduleInput("22:00", "06:00", 15, []int{7}, "Asia/Jakarta", true)
		if len(fields) > 0 {
			t.Fatalf("fields = %v, want kosong", fields)
		}
		if got := lateAfter(normalized.WorkStart, normalized.LateToleranceMinutes); got != "22:15" {
			t.Errorf("lateAfter = %q, want 22:15", got)
		}
		if got := lateAfter("23:50", 20); got != "00:10" {
			t.Errorf("lateAfter melewati tengah malam = %q, want 00:10", got)
		}
	})

	t.Run("jam mulai dan selesai sama ditolak", func(t *testing.T) {
		_, fields := normalizeScheduleInput("08:00", "08:00", 15, []int{1}, "Asia/Jakarta", true)
		if fields["work_end"] == "" {
			t.Errorf("fields.work_end kosong, want pesan error untuk jam sama")
		}
	})

	t.Run("format dan batas lain tetap divalidasi", func(t *testing.T) {
		_, fields := normalizeScheduleInput("24:00", "08:00", 241, []int{}, "Mars/Olympus", true)
		for _, field := range []string{"work_start", "late_tolerance_minutes", "work_days", "timezone"} {
			if fields[field] == "" {
				t.Errorf("field %s tidak punya pesan error: %v", field, fields)
			}
		}
	})
}
