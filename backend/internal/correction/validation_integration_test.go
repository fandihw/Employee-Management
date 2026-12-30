package correction

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func assertValidationFields(t *testing.T, err error, want map[string]string) {
	t.Helper()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("error = %v, want *ValidationError", err)
	}
	if len(validationErr.Fields) != len(want) {
		t.Errorf("jumlah field error = %d, want %d; fields=%v", len(validationErr.Fields), len(want), validationErr.Fields)
	}
	for field, substring := range want {
		message, exists := validationErr.Fields[field]
		if !exists {
			t.Errorf("field error %q tidak ada; fields=%v", field, validationErr.Fields)
			continue
		}
		if substring != "" && !strings.Contains(message, substring) {
			t.Errorf("pesan field %q = %q, want mengandung %q", field, message, substring)
		}
	}
}

func TestServiceIntegrationCreateValidationRules(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()

	// Data absensi yang sudah ada untuk menguji aturan per jenis masalah.
	f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-29",
		f.at(2026, time.December, 29, 8, 20), nil, "terlambat",
	)
	f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-30",
		f.at(2026, time.December, 30, 8, 0), timePointer(f.at(2026, time.December, 30, 17, 0)), "sudah_check_in",
	)
	f.insertAttendance(
		t, f.empA1.User.ID, "2027-01-08",
		f.at(2027, time.January, 8, 8, 0), nil, "sudah_check_in",
	)

	text := func(value string) *string { return &value }
	longReason := strings.Repeat("a", maxReasonLength+1)

	tests := []struct {
		name   string
		input  RequestInput
		fields map[string]string
	}{
		{
			name:  "semua field wajib kosong",
			input: RequestInput{},
			fields: map[string]string{
				"work_date":    "wajib diisi",
				"problem_type": "wajib diisi",
				"reason":       "wajib diisi",
			},
		},
		{
			name: "format dasar salah",
			input: RequestInput{
				WorkDate: "2026-02-30", ProblemType: "x", Reason: "   ",
			},
			fields: map[string]string{
				"work_date":    "Format tanggal",
				"problem_type": "Jenis masalah tidak valid",
				"reason":       "wajib diisi",
			},
		},
		{
			name: "alasan terlalu panjang",
			input: RequestInput{
				WorkDate: "2026-12-30", ProblemType: ProblemOther, Reason: longReason,
			},
			fields: map[string]string{"reason": "maksimal 1000"},
		},
		{
			name: "format waktu bukan RFC3339",
			input: RequestInput{
				WorkDate: "2026-12-28", ProblemType: ProblemForgotCheckIn,
				ProposedCheckInAt: text("2026-12-28 08:00"), Reason: "Lupa",
			},
			fields: map[string]string{"proposed_check_in_at": "RFC3339"},
		},
		{
			name: "tanggal kerja di masa depan",
			input: RequestInput{
				WorkDate: "2027-01-09", ProblemType: ProblemOther, Reason: "Masa depan",
			},
			fields: map[string]string{"work_date": "tidak boleh di masa depan"},
		},
		{
			name: "waktu usulan beda tanggal",
			input: RequestInput{
				WorkDate: "2026-12-28", ProblemType: ProblemForgotCheckIn,
				ProposedCheckInAt: f.timeString(2026, time.December, 29, 8, 0), Reason: "Lupa",
			},
			fields: map[string]string{"proposed_check_in_at": "harus berada pada tanggal kerja"},
		},
		{
			name: "waktu usulan di masa depan",
			input: RequestInput{
				WorkDate: "2027-01-08", ProblemType: ProblemForgotCheckOut,
				ProposedCheckOutAt: f.timeString(2027, time.January, 8, 11, 0), Reason: "Lupa check-out",
			},
			fields: map[string]string{"proposed_check_out_at": "tidak boleh di masa depan"},
		},
		{
			name: "dua waktu usulan terbalik",
			input: RequestInput{
				WorkDate: "2026-12-28", ProblemType: ProblemForgotCheckIn,
				ProposedCheckInAt:  f.timeString(2026, time.December, 28, 8, 30),
				ProposedCheckOutAt: f.timeString(2026, time.December, 28, 8, 0),
				Reason:             "Lupa",
			},
			fields: map[string]string{"proposed_check_out_at": "setelah waktu check-in usulan"},
		},
		{
			name: "lupa check-in pada tanggal yang sudah punya absensi",
			input: RequestInput{
				WorkDate: "2026-12-29", ProblemType: ProblemForgotCheckIn,
				ProposedCheckInAt: f.timeString(2026, time.December, 29, 8, 0), Reason: "Lupa",
			},
			fields: map[string]string{"problem_type": "belum memiliki catatan absensi"},
		},
		{
			name: "lupa check-in pada hari Minggu",
			input: RequestInput{
				WorkDate: "2027-01-03", ProblemType: ProblemForgotCheckIn,
				ProposedCheckInAt: f.timeString(2027, time.January, 3, 8, 0), Reason: "Lupa",
			},
			fields: map[string]string{"work_date": "bukan hari kerja"},
		},
		{
			name: "lupa check-in tanpa jadwal efektif",
			input: RequestInput{
				WorkDate: "2025-12-29", ProblemType: ProblemForgotCheckIn,
				ProposedCheckInAt: f.timeString(2025, time.December, 29, 8, 0), Reason: "Lupa",
			},
			fields: map[string]string{"work_date": "Tidak ada jadwal kerja"},
		},
		{
			name: "lupa check-in tanpa waktu usulan",
			input: RequestInput{
				WorkDate: "2026-12-28", ProblemType: ProblemForgotCheckIn, Reason: "Lupa",
			},
			fields: map[string]string{"proposed_check_in_at": "wajib diisi untuk lupa_check_in"},
		},
		{
			name: "lupa check-out tanpa absensi",
			input: RequestInput{
				WorkDate: "2026-12-28", ProblemType: ProblemForgotCheckOut,
				ProposedCheckOutAt: f.timeString(2026, time.December, 28, 17, 0), Reason: "Lupa",
			},
			fields: map[string]string{"problem_type": "memerlukan catatan check-in"},
		},
		{
			name: "lupa check-out pada absensi yang sudah check-out",
			input: RequestInput{
				WorkDate: "2026-12-30", ProblemType: ProblemForgotCheckOut,
				ProposedCheckOutAt: f.timeString(2026, time.December, 30, 17, 30), Reason: "Lupa",
			},
			fields: map[string]string{"problem_type": "sudah memiliki waktu check-out"},
		},
		{
			name: "lupa check-out sebelum check-in tercatat",
			input: RequestInput{
				WorkDate: "2026-12-29", ProblemType: ProblemForgotCheckOut,
				ProposedCheckOutAt: f.timeString(2026, time.December, 29, 8, 0), Reason: "Lupa",
			},
			fields: map[string]string{"proposed_check_out_at": "setelah waktu check-in yang tercatat"},
		},
		{
			name: "lupa check-out tidak memakai waktu check-in usulan",
			input: RequestInput{
				WorkDate: "2026-12-29", ProblemType: ProblemForgotCheckOut,
				ProposedCheckInAt:  f.timeString(2026, time.December, 29, 8, 0),
				ProposedCheckOutAt: f.timeString(2026, time.December, 29, 17, 0),
				Reason:             "Lupa",
			},
			fields: map[string]string{"proposed_check_in_at": "tidak digunakan untuk lupa_check_out"},
		},
		{
			name: "waktu tercatat keliru tanpa absensi",
			input: RequestInput{
				WorkDate: "2026-12-28", ProblemType: ProblemWrongTime,
				ProposedCheckInAt: f.timeString(2026, time.December, 28, 8, 0), Reason: "Keliru",
			},
			fields: map[string]string{"problem_type": "memerlukan catatan absensi"},
		},
		{
			name: "waktu tercatat keliru tanpa usulan waktu",
			input: RequestInput{
				WorkDate: "2026-12-30", ProblemType: ProblemWrongTime, Reason: "Keliru",
			},
			fields: map[string]string{"proposed_check_in_at": "minimal salah satu"},
		},
		{
			name: "waktu tercatat keliru sama dengan check-in saat ini",
			input: RequestInput{
				WorkDate: "2026-12-30", ProblemType: ProblemWrongTime,
				ProposedCheckInAt: f.timeString(2026, time.December, 30, 8, 0), Reason: "Keliru",
			},
			fields: map[string]string{"proposed_check_in_at": "berbeda dari catatan saat ini"},
		},
		{
			name: "waktu tercatat keliru sama dengan check-out saat ini",
			input: RequestInput{
				WorkDate: "2026-12-30", ProblemType: ProblemWrongTime,
				ProposedCheckOutAt: f.timeString(2026, time.December, 30, 17, 0), Reason: "Keliru",
			},
			fields: map[string]string{"proposed_check_out_at": "berbeda dari catatan saat ini"},
		},
		{
			name: "waktu tercatat keliru check-out sebelum check-in",
			input: RequestInput{
				WorkDate: "2026-12-29", ProblemType: ProblemWrongTime,
				ProposedCheckOutAt: f.timeString(2026, time.December, 29, 8, 10), Reason: "Keliru",
			},
			fields: map[string]string{"proposed_check_out_at": "harus setelah waktu check-in"},
		},
		{
			name: "lainnya tidak memakai waktu usulan",
			input: RequestInput{
				WorkDate: "2026-12-30", ProblemType: ProblemOther,
				ProposedCheckInAt:  f.timeString(2026, time.December, 30, 8, 0),
				ProposedCheckOutAt: f.timeString(2026, time.December, 30, 17, 0),
				Reason:             "Lainnya",
			},
			fields: map[string]string{
				"proposed_check_in_at":  "tidak digunakan untuk jenis masalah lainnya",
				"proposed_check_out_at": "tidak digunakan untuk jenis masalah lainnya",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.service.Create(ctx, f.empA1, "", tc.input)
			assertValidationFields(t, err, tc.fields)
		})
	}

	var count int
	if err := f.schema.Pool.QueryRow(ctx, `SELECT count(*) FROM correction_requests`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("tidak boleh ada pengajuan tersimpan dari input invalid, count=%d", count)
	}
}
