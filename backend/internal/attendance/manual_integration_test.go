package attendance

import (
	"context"
	"errors"
	"testing"
	"time"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/testdb"
)

func TestServiceIntegrationManualCorrectionAndAudit(t *testing.T) {
	schema := testdb.Setup(t, "attendance_manual")
	ctx := context.Background()
	pool := schema.Pool
	adminID, scheduleID := setupOrganizationSchedule(t, pool)
	admin := auth.Principal{User: auth.User{ID: adminID, Name: "Admin Uji", Email: "admin@example.com", Role: auth.RoleAdminHR, Status: auth.StatusActive}}

	emp1ID := insertTestUser(t, pool, "manual1@example.com")
	emp2ID := insertTestUser(t, pool, "manual2@example.com")
	emp1 := auth.Principal{User: auth.User{ID: emp1ID, Role: auth.RoleKaryawan, Status: auth.StatusActive}}

	service := newIntegrationService(t, pool)
	location := jakartaLocation(t)
	now := time.Date(2026, 12, 29, 18, 0, 0, 0, location)
	service.now = func() time.Time { return now }

	// Hanya Admin/HR.
	if _, err := service.ManualCorrection(ctx, emp1, ManualCorrectionInput{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ManualCorrection karyawan error = %v, want ErrForbidden", err)
	}
	if _, err := service.AuditLogs(ctx, emp1, AuditLogFilter{Page: 1, PerPage: 10}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("AuditLogs karyawan error = %v, want ErrForbidden", err)
	}

	timeString := func(value time.Time) *string {
		s := value.Format(time.RFC3339)
		return &s
	}

	// Validasi field dikumpulkan.
	_, err := service.ManualCorrection(ctx, admin, ManualCorrectionInput{})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("input kosong error = %v, want ValidationError", err)
	}
	for _, field := range []string{"employee_id", "work_date", "check_in_at", "reason"} {
		if validation.Fields[field] == "" {
			t.Errorf("field %s tidak punya error: %+v", field, validation.Fields)
		}
	}

	// Check-out sebelum check-in.
	_, err = service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp1ID, WorkDate: "2026-12-29",
		CheckInAt:  timeString(time.Date(2026, 12, 29, 8, 0, 0, 0, location)),
		CheckOutAt: timeString(time.Date(2026, 12, 29, 7, 0, 0, 0, location)),
		Reason:     "Terbalik",
	})
	if !errors.As(err, &validation) || validation.Fields["check_out_at"] == "" {
		t.Fatalf("checkout sebelum checkin error = %v", err)
	}

	// Karyawan tidak ditemukan.
	_, err = service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: "00000000-0000-4000-8000-000000000000",
		WorkDate:   "2026-12-28",
		CheckInAt:  timeString(time.Date(2026, 12, 28, 8, 0, 0, 0, location)),
		Reason:     "Tidak ada",
	})
	if !errors.Is(err, ErrEmployeeNotFound) {
		t.Fatalf("karyawan tidak ada error = %v, want ErrEmployeeNotFound", err)
	}

	// Tanggal/waktu di masa depan dan tanggal tidak sesuai.
	_, err = service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp1ID, WorkDate: "2026-12-30",
		CheckInAt: timeString(time.Date(2026, 12, 30, 8, 0, 0, 0, location)),
		Reason:    "Masa depan",
	})
	if !errors.As(err, &validation) || validation.Fields["work_date"] == "" {
		t.Fatalf("tanggal masa depan error = %v", err)
	}
	_, err = service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp1ID, WorkDate: "2026-12-28",
		CheckInAt: timeString(time.Date(2026, 12, 29, 8, 0, 0, 0, location)),
		Reason:    "Tanggal salah",
	})
	if !errors.As(err, &validation) || validation.Fields["check_in_at"] == "" {
		t.Fatalf("tanggal check-in tidak sesuai error = %v", err)
	}
	_, err = service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp1ID, WorkDate: "2026-12-29",
		CheckInAt: timeString(time.Date(2026, 12, 29, 19, 0, 0, 0, location)),
		Reason:    "Masa depan jam",
	})
	if !errors.As(err, &validation) || validation.Fields["check_in_at"] == "" {
		t.Fatalf("waktu masa depan error = %v", err)
	}

	// 1. Buat absensi baru lewat koreksi manual.
	created, err := service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp1ID,
		WorkDate:   "2026-12-28",
		CheckInAt:  timeString(time.Date(2026, 12, 28, 8, 10, 0, 0, location)),
		CheckOutAt: timeString(time.Date(2026, 12, 28, 17, 0, 0, 0, location)),
		Reason:     "Menambahkan check-in manual",
	})
	if err != nil {
		t.Fatalf("ManualCorrection create error = %v", err)
	}
	if created.Action != ManualActionCreated {
		t.Errorf("action = %q, want created", created.Action)
	}
	att := created.Attendance
	if att.Employee.ID != emp1ID || att.WorkDate != "2026-12-28" ||
		att.Status != StatusSudahCheckIn || att.Source != SourceManualCorrection || !att.HasCorrection {
		t.Errorf("attendance hasil create = %+v", att)
	}
	if att.CheckInAt.Format(time.RFC3339) != "2026-12-28T08:10:00+07:00" ||
		att.CheckOutAt == nil || att.CheckOutAt.Format(time.RFC3339) != "2026-12-28T17:00:00+07:00" {
		t.Errorf("waktu attendance = %v / %v", att.CheckInAt, att.CheckOutAt)
	}
	if att.Schedule.ScheduleID != scheduleID || att.Schedule.Scope != ScopeOrganization ||
		att.Schedule.ScheduledStart != "08:00" || att.Schedule.ScheduledEnd != "17:00" ||
		att.Schedule.LateToleranceMinutes != 15 || att.Schedule.Timezone != "Asia/Jakarta" {
		t.Errorf("snapshot jadwal = %+v", att.Schedule)
	}
	audit := created.AuditLog
	if audit.Action != AuditActionManual || audit.AttendanceID != att.ID ||
		audit.Actor.ID != adminID || audit.Employee.ID != emp1ID || audit.WorkDate != "2026-12-28" {
		t.Errorf("audit create = %+v", audit)
	}
	if audit.OldCheckInAt != nil || audit.OldCheckOutAt != nil || audit.OldStatus != nil ||
		audit.NewCheckInAt == nil || audit.NewCheckOutAt == nil || audit.NewStatus == nil ||
		*audit.NewStatus != StatusSudahCheckIn || audit.Reason != "Menambahkan check-in manual" ||
		audit.CorrectionRequestID != nil {
		t.Errorf("nilai audit create = %+v", audit)
	}
	if _, offset := audit.CreatedAt.Zone(); offset != 7*3600 {
		t.Errorf("offset created_at audit = %d, want +07:00", offset)
	}

	// 2. Update absensi yang sama → status berubah terlambat, audit old/new.
	updated, err := service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp1ID,
		WorkDate:   "2026-12-28",
		CheckInAt:  timeString(time.Date(2026, 12, 28, 8, 30, 0, 0, location)),
		CheckOutAt: timeString(time.Date(2026, 12, 28, 17, 30, 0, 0, location)),
		Reason:     "Koreksi ulang jam",
	})
	if err != nil {
		t.Fatalf("ManualCorrection update error = %v", err)
	}
	if updated.Action != ManualActionUpdated || updated.Attendance.ID != att.ID ||
		updated.Attendance.Status != StatusTerlambat {
		t.Errorf("hasil update = %+v", updated)
	}
	if updated.AuditLog.OldStatus == nil || *updated.AuditLog.OldStatus != StatusSudahCheckIn ||
		updated.AuditLog.NewStatus == nil || *updated.AuditLog.NewStatus != StatusTerlambat ||
		updated.AuditLog.OldCheckInAt == nil || updated.AuditLog.OldCheckInAt.Format(time.RFC3339) != "2026-12-28T08:10:00+07:00" ||
		updated.AuditLog.NewCheckInAt == nil || updated.AuditLog.NewCheckInAt.Format(time.RFC3339) != "2026-12-28T08:30:00+07:00" {
		t.Errorf("audit update = %+v", updated.AuditLog)
	}

	var attendanceCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM attendances WHERE user_id = $1::uuid`, emp1ID).Scan(&attendanceCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM attendance_audit_logs WHERE attendance_id = $1::uuid`, att.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if attendanceCount != 1 || auditCount != 2 {
		t.Errorf("attendance=%d audit=%d, want 1 dan 2", attendanceCount, auditCount)
	}

	// 3. Koreksi absensi web yang sudah ada (emp2, 2026-12-29) memakai snapshot
	// absensi lama dan menghitung ulang status.
	webAttendanceID := insertHistoryAttendance(
		t, pool, emp2ID, scheduleID, "2026-12-29",
		time.Date(2026, 12, 29, 9, 0, 0, 0, location), nil, StatusTerlambat, false,
	)
	updatedWeb, err := service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp2ID, WorkDate: "2026-12-29",
		CheckInAt:  timeString(time.Date(2026, 12, 29, 8, 0, 0, 0, location)),
		CheckOutAt: timeString(time.Date(2026, 12, 29, 17, 0, 0, 0, location)),
		Reason:     "Memperbaiki jam check-in",
	})
	if err != nil {
		t.Fatalf("ManualCorrection update web error = %v", err)
	}
	if updatedWeb.Action != ManualActionUpdated || updatedWeb.Attendance.ID != webAttendanceID ||
		updatedWeb.Attendance.Status != StatusSudahCheckIn ||
		updatedWeb.Attendance.Source != SourceManualCorrection || !updatedWeb.Attendance.HasCorrection {
		t.Errorf("hasil update web = %+v", updatedWeb)
	}
	if updatedWeb.AuditLog.OldStatus == nil || *updatedWeb.AuditLog.OldStatus != StatusTerlambat ||
		updatedWeb.AuditLog.NewStatus == nil || *updatedWeb.AuditLog.NewStatus != StatusSudahCheckIn ||
		updatedWeb.AuditLog.OldCheckInAt.Format(time.RFC3339) != "2026-12-29T09:00:00+07:00" {
		t.Errorf("audit update web = %+v", updatedWeb.AuditLog)
	}

	// 4. Buat absensi baru tanpa check-out; check-in terlambat.
	createdNoOut, err := service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp2ID, WorkDate: "2026-12-25",
		CheckInAt: timeString(time.Date(2026, 12, 25, 8, 20, 0, 0, location)),
		Reason:    "Check-in manual tanpa check-out",
	})
	if err != nil {
		t.Fatal(err)
	}
	if createdNoOut.Action != ManualActionCreated || createdNoOut.Attendance.Status != StatusTerlambat ||
		createdNoOut.Attendance.CheckOutAt != nil || createdNoOut.AuditLog.OldCheckOutAt != nil ||
		createdNoOut.AuditLog.NewCheckOutAt != nil {
		t.Errorf("hasil create tanpa checkout = %+v", createdNoOut)
	}

	// 5. Jadwal individual dipakai sebagai snapshot untuk absensi baru.
	var individualScheduleID string
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO work_schedules
			(scope, user_id, work_start, work_end, late_tolerance_minutes, work_days,
			 timezone, effective_from, created_by)
		 VALUES ('individual', $1::uuid, '07:00', '14:00', 0, ARRAY[1,2,3,4,5]::smallint[],
		         NULL, '2026-12-24', $2::uuid)
		 RETURNING id::text`,
		emp2ID, adminID,
	).Scan(&individualScheduleID); err != nil {
		t.Fatal(err)
	}
	withIndividual, err := service.ManualCorrection(ctx, admin, ManualCorrectionInput{
		EmployeeID: emp2ID, WorkDate: "2026-12-24",
		CheckInAt: timeString(time.Date(2026, 12, 24, 7, 10, 0, 0, location)),
		Reason:    "Memakai jadwal individual",
	})
	if err != nil {
		t.Fatal(err)
	}
	if withIndividual.Attendance.Status != StatusTerlambat ||
		withIndividual.Attendance.Schedule.ScheduleID != individualScheduleID ||
		withIndividual.Attendance.Schedule.Scope != ScopeIndividual ||
		withIndividual.Attendance.Schedule.ScheduledStart != "07:00" ||
		withIndividual.Attendance.Schedule.ScheduledEnd != "14:00" ||
		withIndividual.Attendance.Schedule.LateToleranceMinutes != 0 ||
		withIndividual.Attendance.Schedule.Timezone != "Asia/Jakarta" {
		t.Errorf("snapshot jadwal individual = %+v", withIndividual.Attendance.Schedule)
	}

	// 6. Daftar audit log: terbaru dulu, filter, pagination, offset zona waktu.
	list, err := service.AuditLogs(ctx, admin, AuditLogFilter{Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("AuditLogs() error = %v", err)
	}
	if list.Pagination.TotalItems != 5 || len(list.Items) != 5 {
		t.Errorf("total audit = %d items=%d, want 5", list.Pagination.TotalItems, len(list.Items))
	}
	if list.Filter.Timezone != "Asia/Jakarta" || list.Filter.Action != nil {
		t.Errorf("filter audit = %+v", list.Filter)
	}
	if list.Items[0].ID < list.Items[1].ID {
		t.Errorf("urutan audit harus terbaru dulu: %d, %d", list.Items[0].ID, list.Items[1].ID)
	}
	if _, offset := list.Items[0].CreatedAt.Zone(); offset != 7*3600 {
		t.Errorf("offset created_at audit = %d, want +07:00", offset)
	}

	byEmployee, err := service.AuditLogs(ctx, admin, AuditLogFilter{EmployeeID: emp1ID, Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if byEmployee.Pagination.TotalItems != 2 || len(byEmployee.Items) != 2 {
		t.Errorf("audit emp1 = %d, want 2", byEmployee.Pagination.TotalItems)
	}
	for _, item := range byEmployee.Items {
		if item.Employee.ID != emp1ID || item.Action != AuditActionManual {
			t.Errorf("item audit emp1 tidak sesuai: %+v", item)
		}
	}
	byAttendance, err := service.AuditLogs(ctx, admin, AuditLogFilter{
		AttendanceID: att.ID, Action: AuditActionManual, From: "2026-12-28", To: "2026-12-28",
		Page: 1, PerPage: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if byAttendance.Pagination.TotalItems != 2 || byAttendance.Filter.AttendanceID == nil ||
		*byAttendance.Filter.AttendanceID != att.ID || byAttendance.Filter.From == nil || *byAttendance.Filter.From != "2026-12-28" ||
		byAttendance.Filter.Action == nil || *byAttendance.Filter.Action != AuditActionManual {
		t.Errorf("audit attendance filter = %+v", byAttendance.Filter)
	}
	page, err := service.AuditLogs(ctx, admin, AuditLogFilter{Page: 2, PerPage: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Pagination.TotalPages != 3 || !page.Pagination.HasPrevious || !page.Pagination.HasNext {
		t.Errorf("pagination audit = %+v items=%d", page.Pagination, len(page.Items))
	}
	outOfRange, err := service.AuditLogs(ctx, admin, AuditLogFilter{Page: 99, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(outOfRange.Items) != 0 || outOfRange.Pagination.TotalItems != 5 {
		t.Errorf("audit halaman 99 = %+v", outOfRange)
	}

	// Riwayat absensi pribadi menandai has_correction=true untuk hasil manual.
	history, err := service.History(ctx, emp1ID, HistoryFilter{From: "2026-12-28", To: "2026-12-28", Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Items) != 1 || history.Items[0].Status != StatusTerlambat || !history.Items[0].HasCorrection {
		t.Errorf("riwayat setelah koreksi manual = %+v", history.Items)
	}

	// Koreksi manual tidak membuat pengajuan koreksi.
	var correctionCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM correction_requests`).Scan(&correctionCount); err != nil {
		t.Fatal(err)
	}
	if correctionCount != 0 {
		t.Errorf("correction_requests = %d, want 0", correctionCount)
	}
}
