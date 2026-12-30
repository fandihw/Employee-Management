package correction

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestServiceIntegrationApproveForgotCheckIn(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()

	request := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:           "2026-12-28",
		ProblemType:        ProblemForgotCheckIn,
		ProposedCheckInAt:  f.timeString(2026, time.December, 28, 8, 10),
		ProposedCheckOutAt: f.timeString(2026, time.December, 28, 17, 0),
		Reason:             "Lupa check-in",
	})

	view, err := f.service.Decide(ctx, f.admin, request.ID, DecisionInput{
		Decision:     " Approve ",
		DecisionNote: stringPointer("Sesuai catatan"),
	})
	if err != nil {
		t.Fatalf("Decide(approve) error = %v", err)
	}
	if view.Status != StatusApproved || view.ReviewedBy == nil || view.ReviewedBy.ID != f.admin.User.ID {
		t.Errorf("status/reviewer tidak sesuai: %+v", view)
	}
	if view.DecisionNote == nil || *view.DecisionNote != "Sesuai catatan" || view.DecidedAt == nil {
		t.Errorf("decision_note/decided_at tidak sesuai: %+v", view)
	}
	if view.CurrentAttendance == nil {
		t.Fatal("current_attendance harus terisi setelah approve lupa_check_in")
	}
	if view.CurrentAttendance.Status != "sudah_check_in" {
		t.Errorf("status absensi = %q, want sudah_check_in (check-in 08:10 <= batas 08:15)", view.CurrentAttendance.Status)
	}
	if got := view.CurrentAttendance.CheckInAt.Format(time.RFC3339); got != "2026-12-28T08:10:00+07:00" {
		t.Errorf("check_in_at = %q", got)
	}
	if view.CurrentAttendance.CheckOutAt == nil || view.CurrentAttendance.CheckOutAt.Format(time.RFC3339) != "2026-12-28T17:00:00+07:00" {
		t.Errorf("check_out_at = %v", view.CurrentAttendance.CheckOutAt)
	}

	// Verifikasi baris attendances dan snapshot jadwal.
	var (
		attendanceID, status, source, scope, start, end, timezone, scheduleID string
		checkIn                                                               time.Time
		checkOut                                                              *time.Time
		tolerance                                                             int
		hasCorrection                                                         bool
	)
	if err := f.schema.Pool.QueryRow(
		ctx,
		`SELECT id::text, check_in_at, check_out_at, status, source, has_correction,
		        schedule_scope, to_char(scheduled_start, 'HH24:MI'), to_char(scheduled_end, 'HH24:MI'),
		        late_tolerance_minutes, timezone, work_schedule_id::text
		 FROM attendances
		 WHERE user_id = $1::uuid AND work_date = '2026-12-28'`,
		f.empA1.User.ID,
	).Scan(
		&attendanceID, &checkIn, &checkOut, &status, &source, &hasCorrection,
		&scope, &start, &end, &tolerance, &timezone, &scheduleID,
	); err != nil {
		t.Fatalf("query attendance hasil approve: %v", err)
	}
	if !checkIn.Equal(f.at(2026, time.December, 28, 8, 10)) {
		t.Errorf("check_in_at database = %v", checkIn)
	}
	if checkOut == nil || !checkOut.Equal(f.at(2026, time.December, 28, 17, 0)) {
		t.Errorf("check_out_at database = %v", checkOut)
	}
	if status != "sudah_check_in" || source != "koreksi_pengajuan" || !hasCorrection {
		t.Errorf("kolom absensi = status %q source %q has_correction %v", status, source, hasCorrection)
	}
	if scope != "organization" || start != "08:00" || end != "17:00" || tolerance != 15 || timezone != "Asia/Jakarta" || scheduleID != f.scheduleID {
		t.Errorf("snapshot jadwal = scope %q start %q end %q tolerance %d tz %q schedule %q", scope, start, end, tolerance, timezone, scheduleID)
	}
	if attendanceID != view.CurrentAttendance.ID {
		t.Errorf("current_attendance.id = %q, want attendance id %q", view.CurrentAttendance.ID, attendanceID)
	}

	// Audit log mencatat nilai lama null dan nilai baru.
	audits := f.auditRows(t, request.ID)
	if len(audits) != 1 {
		t.Fatalf("jumlah audit = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.AttendanceID != attendanceID || audit.ActorID != f.admin.User.ID || audit.Action != "koreksi_pengajuan" {
		t.Errorf("identitas audit tidak sesuai: %+v", audit)
	}
	if audit.OldCheckInAt != nil || audit.OldCheckOutAt != nil || audit.OldStatus != nil {
		t.Errorf("nilai lama harus NULL untuk absensi baru: %+v", audit)
	}
	if audit.NewCheckInAt == nil || !audit.NewCheckInAt.Equal(f.at(2026, time.December, 28, 8, 10)) {
		t.Errorf("new_check_in_at audit = %v", audit.NewCheckInAt)
	}
	if audit.NewCheckOutAt == nil || !audit.NewCheckOutAt.Equal(f.at(2026, time.December, 28, 17, 0)) {
		t.Errorf("new_check_out_at audit = %v", audit.NewCheckOutAt)
	}
	if audit.NewStatus == nil || *audit.NewStatus != "sudah_check_in" || audit.Reason != "Lupa check-in" || audit.RequestID != request.ID {
		t.Errorf("nilai baru audit tidak sesuai: %+v", audit)
	}

	// Riwayat pengajuan: created lalu approved.
	histories := f.historyRows(t, request.ID)
	if len(histories) != 2 || histories[0].Action != "created" || histories[1].Action != "approved" || histories[1].ActorID != f.admin.User.ID {
		t.Fatalf("riwayat pengajuan tidak sesuai: %+v", histories)
	}
	if !strings.Contains(histories[1].Changes, `"disetujui"`) || !strings.Contains(histories[1].Changes, "Sesuai catatan") {
		t.Errorf("changes approved tidak memuat status/catatan: %s", histories[1].Changes)
	}

	// Keputusan kedua dan update setelah diputuskan ditolak.
	if _, err := f.service.Decide(ctx, f.admin, request.ID, DecisionInput{Decision: DecisionApprove}); !errors.Is(err, ErrNotPending) {
		t.Errorf("Decide() kedua error = %v, want ErrNotPending", err)
	}
	if _, err := f.service.Update(ctx, f.managerA, request.ID, RequestInput{
		WorkDate:          "2026-12-28",
		ProblemType:       ProblemForgotCheckIn,
		ProposedCheckInAt: f.timeString(2026, time.December, 28, 8, 10),
		Reason:            "Ubah setelah approve",
	}); !errors.Is(err, ErrNotPending) {
		t.Errorf("Update() setelah approve error = %v, want ErrNotPending", err)
	}
}

func TestServiceIntegrationApproveForgotCheckOut(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	attendanceID := f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-29",
		f.at(2026, time.December, 29, 8, 20), nil, "terlambat",
	)

	request := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:           "2026-12-29",
		ProblemType:        ProblemForgotCheckOut,
		ProposedCheckOutAt: f.timeString(2026, time.December, 29, 17, 0),
		Reason:             "Lupa check-out",
	})
	if request.CurrentAttendance == nil || request.CurrentAttendance.CheckOutAt != nil || request.CurrentAttendance.Status != "terlambat" {
		t.Fatalf("current_attendance saat pengajuan tidak sesuai: %+v", request.CurrentAttendance)
	}

	view, err := f.service.Decide(ctx, f.admin, request.ID, DecisionInput{Decision: DecisionApprove})
	if err != nil {
		t.Fatalf("Decide(approve) error = %v", err)
	}
	if view.Status != StatusApproved || view.DecisionNote != nil || view.ReviewedBy == nil {
		t.Errorf("hasil keputusan tidak sesuai: %+v", view)
	}
	if view.CurrentAttendance == nil || view.CurrentAttendance.ID != attendanceID {
		t.Fatalf("current_attendance tidak sesuai: %+v", view.CurrentAttendance)
	}
	if view.CurrentAttendance.Status != "terlambat" {
		t.Errorf("status harus tetap terlambat, got %q", view.CurrentAttendance.Status)
	}
	if view.CurrentAttendance.CheckOutAt == nil || view.CurrentAttendance.CheckOutAt.Format(time.RFC3339) != "2026-12-29T17:00:00+07:00" {
		t.Errorf("check_out_at = %v", view.CurrentAttendance.CheckOutAt)
	}

	var (
		checkIn, checkOut time.Time
		status, source    string
		hasCorrection     bool
	)
	if err := f.schema.Pool.QueryRow(
		ctx,
		`SELECT check_in_at, check_out_at, status, source, has_correction
		 FROM attendances WHERE id = $1::uuid`,
		attendanceID,
	).Scan(&checkIn, &checkOut, &status, &source, &hasCorrection); err != nil {
		t.Fatalf("query attendance: %v", err)
	}
	if !checkIn.Equal(f.at(2026, time.December, 29, 8, 20)) || !checkOut.Equal(f.at(2026, time.December, 29, 17, 0)) {
		t.Errorf("waktu absensi berubah tidak sesuai: in=%v out=%v", checkIn, checkOut)
	}
	if status != "terlambat" || source != "koreksi_pengajuan" || !hasCorrection {
		t.Errorf("kolom absensi = status %q source %q has_correction %v", status, source, hasCorrection)
	}

	audits := f.auditRows(t, request.ID)
	if len(audits) != 1 {
		t.Fatalf("jumlah audit = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.OldCheckOutAt != nil || audit.NewCheckOutAt == nil || !audit.NewCheckOutAt.Equal(f.at(2026, time.December, 29, 17, 0)) {
		t.Errorf("old/new check_out audit tidak sesuai: old=%v new=%v", audit.OldCheckOutAt, audit.NewCheckOutAt)
	}
	if audit.OldCheckInAt == nil || audit.NewCheckInAt == nil || !audit.OldCheckInAt.Equal(*audit.NewCheckInAt) {
		t.Errorf("check_in audit harus sama sebelum/sesudah: old=%v new=%v", audit.OldCheckInAt, audit.NewCheckInAt)
	}
	if audit.OldStatus == nil || audit.NewStatus == nil || *audit.OldStatus != "terlambat" || *audit.NewStatus != "terlambat" {
		t.Errorf("status audit tidak sesuai: old=%v new=%v", audit.OldStatus, audit.NewStatus)
	}
}

func TestServiceIntegrationApproveWrongTime(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()

	// Kasus 1: check-in dan check-out salah; status berubah terlambat -> sudah_check_in.
	attendanceA1 := f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-30",
		f.at(2026, time.December, 30, 8, 40), timePointer(f.at(2026, time.December, 30, 17, 0)), "terlambat",
	)
	requestA1 := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:           "2026-12-30",
		ProblemType:        ProblemWrongTime,
		ProposedCheckInAt:  f.timeString(2026, time.December, 30, 8, 10),
		ProposedCheckOutAt: f.timeString(2026, time.December, 30, 17, 5),
		Reason:             "Waktu tercatat keliru",
	})
	view, err := f.service.Decide(ctx, f.admin, requestA1.ID, DecisionInput{Decision: DecisionApprove})
	if err != nil {
		t.Fatalf("Decide(approve) error = %v", err)
	}
	if view.CurrentAttendance == nil || view.CurrentAttendance.Status != "sudah_check_in" {
		t.Fatalf("current_attendance status = %+v, want sudah_check_in", view.CurrentAttendance)
	}
	if got := view.CurrentAttendance.CheckInAt.Format(time.RFC3339); got != "2026-12-30T08:10:00+07:00" {
		t.Errorf("check_in_at = %q", got)
	}
	if view.CurrentAttendance.CheckOutAt == nil || view.CurrentAttendance.CheckOutAt.Format(time.RFC3339) != "2026-12-30T17:05:00+07:00" {
		t.Errorf("check_out_at = %v", view.CurrentAttendance.CheckOutAt)
	}

	var checkIn time.Time
	var checkOut *time.Time
	var status, source string
	var hasCorrection bool
	if err := f.schema.Pool.QueryRow(
		ctx,
		`SELECT check_in_at, check_out_at, status, source, has_correction
		 FROM attendances WHERE id = $1::uuid`,
		attendanceA1,
	).Scan(&checkIn, &checkOut, &status, &source, &hasCorrection); err != nil {
		t.Fatalf("query attendance A1: %v", err)
	}
	if !checkIn.Equal(f.at(2026, time.December, 30, 8, 10)) ||
		checkOut == nil || !checkOut.Equal(f.at(2026, time.December, 30, 17, 5)) {
		t.Errorf("waktu absensi A1 = in %v out %v", checkIn, checkOut)
	}
	if status != "sudah_check_in" || source != "koreksi_pengajuan" || !hasCorrection {
		t.Errorf("kolom absensi A1 = status %q source %q has_correction %v", status, source, hasCorrection)
	}

	audits := f.auditRows(t, requestA1.ID)
	if len(audits) != 1 {
		t.Fatalf("jumlah audit A1 = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.OldCheckInAt == nil || !audit.OldCheckInAt.Equal(f.at(2026, time.December, 30, 8, 40)) ||
		audit.NewCheckInAt == nil || !audit.NewCheckInAt.Equal(f.at(2026, time.December, 30, 8, 10)) {
		t.Errorf("old/new check_in audit A1 tidak sesuai: old=%v new=%v", audit.OldCheckInAt, audit.NewCheckInAt)
	}
	if audit.OldCheckOutAt == nil || !audit.OldCheckOutAt.Equal(f.at(2026, time.December, 30, 17, 0)) ||
		audit.NewCheckOutAt == nil || !audit.NewCheckOutAt.Equal(f.at(2026, time.December, 30, 17, 5)) {
		t.Errorf("old/new check_out audit A1 tidak sesuai: old=%v new=%v", audit.OldCheckOutAt, audit.NewCheckOutAt)
	}
	if audit.OldStatus == nil || *audit.OldStatus != "terlambat" || audit.NewStatus == nil || *audit.NewStatus != "sudah_check_in" {
		t.Errorf("old/new status audit A1 tidak sesuai: old=%v new=%v", audit.OldStatus, audit.NewStatus)
	}

	// Kasus 2: hanya check-out yang diusulkan; check-in dipertahankan.
	attendanceA2 := f.insertAttendance(
		t, f.empA2.User.ID, "2026-12-30",
		f.at(2026, time.December, 30, 8, 0), timePointer(f.at(2026, time.December, 30, 17, 0)), "sudah_check_in",
	)
	requestA2 := f.mustCreate(t, f.empA2, "", RequestInput{
		WorkDate:           "2026-12-30",
		ProblemType:        ProblemWrongTime,
		ProposedCheckOutAt: f.timeString(2026, time.December, 30, 17, 30),
		Reason:             "Check-out kurang 30 menit",
	})
	view, err = f.service.Decide(ctx, f.admin, requestA2.ID, DecisionInput{Decision: DecisionApprove})
	if err != nil {
		t.Fatalf("Decide(approve) A2 error = %v", err)
	}
	if view.CurrentAttendance == nil || view.CurrentAttendance.Status != "sudah_check_in" {
		t.Fatalf("current_attendance A2 tidak sesuai: %+v", view.CurrentAttendance)
	}
	if got := view.CurrentAttendance.CheckInAt.Format(time.RFC3339); got != "2026-12-30T08:00:00+07:00" {
		t.Errorf("check_in_at A2 berubah: %q", got)
	}
	if view.CurrentAttendance.CheckOutAt == nil || view.CurrentAttendance.CheckOutAt.Format(time.RFC3339) != "2026-12-30T17:30:00+07:00" {
		t.Errorf("check_out_at A2 = %v", view.CurrentAttendance.CheckOutAt)
	}
	if err := f.schema.Pool.QueryRow(
		ctx,
		`SELECT check_in_at, check_out_at, status, has_correction FROM attendances WHERE id = $1::uuid`,
		attendanceA2,
	).Scan(&checkIn, &checkOut, &status, &hasCorrection); err != nil {
		t.Fatalf("query attendance A2: %v", err)
	}
	if !checkIn.Equal(f.at(2026, time.December, 30, 8, 0)) || checkOut == nil || !checkOut.Equal(f.at(2026, time.December, 30, 17, 30)) ||
		status != "sudah_check_in" || !hasCorrection {
		t.Errorf("absensi A2 tidak sesuai: in=%v out=%v status=%q has_correction=%v", checkIn, checkOut, status, hasCorrection)
	}
}

func TestServiceIntegrationApproveOther(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()

	// A1 punya absensi: has_correction=true, source tidak berubah, audit nilai sama.
	attendanceID := f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-29",
		f.at(2026, time.December, 29, 8, 0), nil, "sudah_check_in",
	)
	requestA1 := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:    "2026-12-29",
		ProblemType: ProblemOther,
		Reason:      "Catatan kehadiran khusus",
	})
	view, err := f.service.Decide(ctx, f.admin, requestA1.ID, DecisionInput{Decision: DecisionApprove})
	if err != nil {
		t.Fatalf("Decide(approve) A1 error = %v", err)
	}
	if view.CurrentAttendance == nil || view.CurrentAttendance.ID != attendanceID || view.CurrentAttendance.Status != "sudah_check_in" {
		t.Errorf("current_attendance A1 tidak sesuai: %+v", view.CurrentAttendance)
	}
	if view.CurrentAttendance.CheckOutAt != nil {
		t.Errorf("check_out_at A1 harus tetap null: %v", view.CurrentAttendance.CheckOutAt)
	}

	var status, source string
	var checkIn time.Time
	var checkOut *time.Time
	var hasCorrection bool
	if err := f.schema.Pool.QueryRow(
		ctx,
		`SELECT check_in_at, check_out_at, status, source, has_correction
		 FROM attendances WHERE id = $1::uuid`,
		attendanceID,
	).Scan(&checkIn, &checkOut, &status, &source, &hasCorrection); err != nil {
		t.Fatalf("query attendance A1: %v", err)
	}
	if !checkIn.Equal(f.at(2026, time.December, 29, 8, 0)) || checkOut != nil || status != "sudah_check_in" {
		t.Errorf("nilai absensi A1 tidak boleh berubah: in=%v out=%v status=%q", checkIn, checkOut, status)
	}
	if !hasCorrection || source != "web" {
		t.Errorf("has_correction=%v source=%q, want true dan tetap web", hasCorrection, source)
	}

	audits := f.auditRows(t, requestA1.ID)
	if len(audits) != 1 {
		t.Fatalf("jumlah audit A1 = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.OldCheckInAt == nil || audit.NewCheckInAt == nil || !audit.OldCheckInAt.Equal(*audit.NewCheckInAt) ||
		audit.OldCheckOutAt != nil || audit.NewCheckOutAt != nil ||
		audit.OldStatus == nil || audit.NewStatus == nil || *audit.OldStatus != "sudah_check_in" || *audit.NewStatus != "sudah_check_in" {
		t.Errorf("audit lainnya A1 harus mencatat nilai sama: %+v", audit)
	}

	// A2 tidak punya absensi: persetujuan tetap sah tanpa audit absensi.
	requestA2 := f.mustCreate(t, f.empA2, "", RequestInput{
		WorkDate:    "2026-12-30",
		ProblemType: ProblemOther,
		Reason:      "Tidak ada absensi",
	})
	view, err = f.service.Decide(ctx, f.admin, requestA2.ID, DecisionInput{Decision: DecisionApprove})
	if err != nil {
		t.Fatalf("Decide(approve) A2 error = %v", err)
	}
	if view.Status != StatusApproved || view.CurrentAttendance != nil {
		t.Errorf("hasil A2 tidak sesuai: status=%q current=%+v", view.Status, view.CurrentAttendance)
	}
	if audits := f.auditRows(t, requestA2.ID); len(audits) != 0 {
		t.Errorf("audit A2 = %d, want 0 (tidak ada absensi)", len(audits))
	}
	var count int
	if err := f.schema.Pool.QueryRow(
		ctx, `SELECT count(*) FROM attendances WHERE user_id = $1::uuid`, f.empA2.User.ID,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("absensi A2 tidak boleh dibuat untuk jenis lainnya, count=%d", count)
	}
	if histories := f.historyRows(t, requestA2.ID); len(histories) != 2 || histories[1].Action != "approved" {
		t.Errorf("riwayat A2 tidak sesuai: %+v", histories)
	}
}

func TestServiceIntegrationUpdatePermissionsAndReject(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	attendanceID := f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-29",
		f.at(2026, time.December, 29, 8, 0), nil, "sudah_check_in",
	)

	request := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:           "2026-12-29",
		ProblemType:        ProblemForgotCheckOut,
		ProposedCheckOutAt: f.timeString(2026, time.December, 29, 17, 0),
		Reason:             "Lupa check-out",
	})
	updateInput := RequestInput{
		WorkDate:           "2026-12-29",
		ProblemType:        ProblemForgotCheckOut,
		ProposedCheckOutAt: f.timeString(2026, time.December, 29, 17, 15),
		Reason:             "Diperbarui manajer",
	}

	// Pembatasan update.
	if _, err := f.service.Update(ctx, f.empA1, request.ID, updateInput); !errors.Is(err, ErrForbidden) {
		t.Errorf("Update oleh karyawan error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.Update(ctx, f.admin, request.ID, updateInput); !errors.Is(err, ErrForbidden) {
		t.Errorf("Update oleh admin error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.Update(ctx, f.managerB, request.ID, updateInput); !errors.Is(err, ErrForbidden) {
		t.Errorf("Update oleh manajer tim lain error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.Update(ctx, f.managerA, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", updateInput); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update id tidak ada error = %v, want ErrNotFound", err)
	}
	ownRequest := f.mustCreate(t, f.managerA, "", RequestInput{
		WorkDate: "2026-12-30", ProblemType: ProblemOther, Reason: "Pengajuan pribadi",
	})
	if _, err := f.service.Update(ctx, f.managerA, ownRequest.ID, RequestInput{
		WorkDate: "2026-12-30", ProblemType: ProblemOther, Reason: "Ubah pengajuan sendiri",
	}); !errors.Is(err, ErrForbidden) {
		t.Errorf("Manajer update pengajuan pribadi error = %v, want ErrForbidden", err)
	}

	// Pembatasan keputusan.
	if _, err := f.service.Decide(ctx, f.empA1, request.ID, DecisionInput{Decision: DecisionApprove}); !errors.Is(err, ErrForbidden) {
		t.Errorf("Decide oleh karyawan error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.Decide(ctx, f.managerA, request.ID, DecisionInput{Decision: DecisionApprove}); !errors.Is(err, ErrForbidden) {
		t.Errorf("Decide oleh manajer error = %v, want ErrForbidden", err)
	}

	// Validasi keputusan Admin/HR.
	longNote := strings.Repeat("a", maxDecisionNoteLength+1)
	for _, tc := range []struct {
		name      string
		input     DecisionInput
		wantField string
	}{
		{name: "decision invalid", input: DecisionInput{Decision: "mungkin"}, wantField: "decision"},
		{name: "reject tanpa catatan", input: DecisionInput{Decision: DecisionReject}, wantField: "decision_note"},
		{name: "reject catatan spasi", input: DecisionInput{Decision: DecisionReject, DecisionNote: stringPointer("   ")}, wantField: "decision_note"},
		{name: "reject catatan terlalu panjang", input: DecisionInput{Decision: DecisionReject, DecisionNote: &longNote}, wantField: "decision_note"},
		{name: "approve catatan terlalu panjang", input: DecisionInput{Decision: DecisionApprove, DecisionNote: &longNote}, wantField: "decision_note"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.service.Decide(ctx, f.admin, request.ID, tc.input)
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) || validationErr.Fields[tc.wantField] == "" {
				t.Fatalf("Decide() error = %v, want ValidationError field %s", err, tc.wantField)
			}
		})
	}
	stillPending, err := f.service.Get(ctx, f.empA1, request.ID)
	if err != nil || stillPending.Status != StatusPending {
		t.Fatalf("pengajuan harus tetap menunggu setelah validasi gagal: %+v, err=%v", stillPending, err)
	}

	// Manajer A mengubah pengajuan anggota tim yang masih menunggu.
	updated, err := f.service.Update(ctx, f.managerA, request.ID, updateInput)
	if err != nil {
		t.Fatalf("Update() oleh manajer A error = %v", err)
	}
	if updated.Status != StatusPending || updated.CreatedBy.ID != f.empA1.User.ID {
		t.Errorf("created_by/status berubah tidak semestinya: status=%q created_by=%+v", updated.Status, updated.CreatedBy)
	}
	if updated.ProposedCheckOutAt == nil || updated.ProposedCheckOutAt.Format(time.RFC3339) != "2026-12-29T17:15:00+07:00" || updated.Reason != "Diperbarui manajer" {
		t.Errorf("hasil update tidak sesuai: out=%v reason=%q", updated.ProposedCheckOutAt, updated.Reason)
	}
	histories := f.historyRows(t, request.ID)
	if len(histories) != 2 || histories[1].Action != "updated" || histories[1].ActorID != f.managerA.User.ID {
		t.Fatalf("riwayat update tidak sesuai: %+v", histories)
	}
	if !strings.Contains(histories[1].Changes, `"before"`) || !strings.Contains(histories[1].Changes, `"after"`) ||
		!strings.Contains(histories[1].Changes, "17:15") || !strings.Contains(histories[1].Changes, "Diperbarui manajer") {
		t.Errorf("changes update tidak memuat before/after yang benar: %s", histories[1].Changes)
	}

	// Sebelum keputusan, absensi belum berubah.
	assertAttendanceUntouched := func() {
		t.Helper()
		var checkOut *time.Time
		var hasCorrection bool
		var source string
		if err := f.schema.Pool.QueryRow(
			ctx, `SELECT check_out_at, source, has_correction FROM attendances WHERE id = $1::uuid`, attendanceID,
		).Scan(&checkOut, &source, &hasCorrection); err != nil {
			t.Fatal(err)
		}
		if checkOut != nil || hasCorrection || source != "web" {
			t.Errorf("absensi belum boleh berubah: check_out=%v source=%q has_correction=%v", checkOut, source, hasCorrection)
		}
	}
	assertAttendanceUntouched()

	// Admin/HR menolak dengan catatan.
	rejected, err := f.service.Decide(ctx, f.admin, request.ID, DecisionInput{
		Decision:     DecisionReject,
		DecisionNote: stringPointer("  Bukti kurang  "),
	})
	if err != nil {
		t.Fatalf("Decide(reject) error = %v", err)
	}
	if rejected.Status != StatusRejected || rejected.ReviewedBy == nil || rejected.ReviewedBy.ID != f.admin.User.ID {
		t.Errorf("hasil reject tidak sesuai: %+v", rejected)
	}
	if rejected.DecisionNote == nil || *rejected.DecisionNote != "Bukti kurang" || rejected.DecidedAt == nil {
		t.Errorf("decision_note/decided_at reject tidak sesuai: %+v", rejected)
	}
	if rejected.CurrentAttendance == nil || rejected.CurrentAttendance.CheckOutAt != nil {
		t.Errorf("current_attendance setelah reject tidak sesuai: %+v", rejected.CurrentAttendance)
	}
	assertAttendanceUntouched()
	if audits := f.auditRows(t, request.ID); len(audits) != 0 {
		t.Errorf("reject tidak boleh membuat audit absensi, got %d", len(audits))
	}
	histories = f.historyRows(t, request.ID)
	if len(histories) != 3 || histories[2].Action != "rejected" || histories[2].ActorID != f.admin.User.ID {
		t.Fatalf("riwayat reject tidak sesuai: %+v", histories)
	}
	if !strings.Contains(histories[2].Changes, `"ditolak"`) || !strings.Contains(histories[2].Changes, "Bukti kurang") {
		t.Errorf("changes reject tidak sesuai: %s", histories[2].Changes)
	}

	if _, err := f.service.Decide(ctx, f.admin, request.ID, DecisionInput{Decision: DecisionApprove}); !errors.Is(err, ErrNotPending) {
		t.Errorf("Decide() setelah reject error = %v, want ErrNotPending", err)
	}
	if _, err := f.service.Update(ctx, f.managerA, request.ID, updateInput); !errors.Is(err, ErrNotPending) {
		t.Errorf("Update() setelah reject error = %v, want ErrNotPending", err)
	}
}

func TestServiceIntegrationApprovalConflicts(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()

	// Konflik 1: pengajuan lupa_check_in, lalu absensi sudah tercipta sebelum diputuskan.
	request := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:          "2026-12-28",
		ProblemType:       ProblemForgotCheckIn,
		ProposedCheckInAt: f.timeString(2026, time.December, 28, 8, 0),
		Reason:            "Lupa check-in",
	})
	f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-28",
		f.at(2026, time.December, 28, 8, 5), nil, "sudah_check_in",
	)
	if _, err := f.service.Decide(ctx, f.admin, request.ID, DecisionInput{Decision: DecisionApprove}); !errors.Is(err, ErrNotApplicable) {
		t.Fatalf("Decide() lupa_check_in konflik error = %v, want ErrNotApplicable", err)
	}
	after, err := f.service.Get(ctx, f.admin, request.ID)
	if err != nil {
		t.Fatalf("Get() setelah konflik error = %v", err)
	}
	if after.Status != StatusPending || after.ReviewedBy != nil || after.DecidedAt != nil {
		t.Errorf("pengajuan harus tetap menunggu setelah konflik: %+v", after)
	}
	if audits := f.auditRows(t, request.ID); len(audits) != 0 {
		t.Errorf("konflik tidak boleh menulis audit, got %d", len(audits))
	}
	if histories := f.historyRows(t, request.ID); len(histories) != 1 {
		t.Errorf("riwayat harus tetap hanya created, got %+v", histories)
	}
	var existingCount int
	var hasCorrection bool
	if err := f.schema.Pool.QueryRow(
		ctx,
		`SELECT count(*), bool_or(has_correction) FROM attendances WHERE user_id = $1::uuid AND work_date = '2026-12-28'`,
		f.empA1.User.ID,
	).Scan(&existingCount, &hasCorrection); err != nil {
		t.Fatal(err)
	}
	if existingCount != 1 || hasCorrection {
		t.Errorf("absensi yang sudah ada tidak boleh berubah: count=%d has_correction=%v", existingCount, hasCorrection)
	}

	// Konflik 2: pengajuan lupa_check_out, lalu check-out sudah terisi sebelum diputuskan.
	attendanceID := f.insertAttendance(
		t, f.empA1.User.ID, "2026-12-29",
		f.at(2026, time.December, 29, 8, 0), nil, "sudah_check_in",
	)
	checkOutRequest := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:           "2026-12-29",
		ProblemType:        ProblemForgotCheckOut,
		ProposedCheckOutAt: f.timeString(2026, time.December, 29, 17, 0),
		Reason:             "Lupa check-out",
	})
	if _, err := f.schema.Pool.Exec(
		ctx,
		`UPDATE attendances SET check_out_at = $2 WHERE id = $1::uuid`,
		attendanceID, f.at(2026, time.December, 29, 17, 0),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Decide(ctx, f.admin, checkOutRequest.ID, DecisionInput{Decision: DecisionApprove}); !errors.Is(err, ErrNotApplicable) {
		t.Fatalf("Decide() lupa_check_out konflik error = %v, want ErrNotApplicable", err)
	}
	after, err = f.service.Get(ctx, f.admin, checkOutRequest.ID)
	if err != nil {
		t.Fatalf("Get() setelah konflik check-out error = %v", err)
	}
	if after.Status != StatusPending {
		t.Errorf("pengajuan lupa_check_out harus tetap menunggu, got %q", after.Status)
	}
	if audits := f.auditRows(t, checkOutRequest.ID); len(audits) != 0 {
		t.Errorf("konflik check-out tidak boleh menulis audit, got %d", len(audits))
	}
}

func timePointer(value time.Time) *time.Time {
	return &value
}
