package attendance

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/testdb"
)

const testWorkDate = "2026-12-29" // Selasa

func setupOrganizationSchedule(t *testing.T, pool *pgxpool.Pool) (adminID, scheduleID string) {
	t.Helper()
	ctx := context.Background()

	err := pool.QueryRow(
		ctx,
		`INSERT INTO users (name, email, role, status)
		 VALUES ('Admin Uji', 'admin@example.com', 'admin_hr', 'active')
		 RETURNING id::text`,
	).Scan(&adminID)
	if err != nil {
		t.Fatalf("insert admin uji: %v", err)
	}

	err = pool.QueryRow(
		ctx,
		`INSERT INTO work_schedules
			(scope, work_start, work_end, late_tolerance_minutes, work_days,
			 timezone, effective_from, created_by)
		 VALUES ('organization', '08:00', '17:00', 15, ARRAY[1,2,3,4,5]::smallint[],
		         'Asia/Jakarta', '2026-01-01', $1::uuid)
		 RETURNING id::text`,
		adminID,
	).Scan(&scheduleID)
	if err != nil {
		t.Fatalf("insert jadwal organisasi: %v", err)
	}
	return adminID, scheduleID
}

func insertTestUser(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()

	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users (name, email, role, status)
		 VALUES ('Pengguna Uji', $1, 'karyawan', 'active')
		 RETURNING id::text`,
		email,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user %s: %v", email, err)
	}
	return id
}

func newIntegrationService(t *testing.T, pool *pgxpool.Pool) *Service {
	t.Helper()
	service, err := NewService(NewRepository(pool))
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return service
}

func TestServiceIntegrationCheckInOutFlow(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	_, scheduleID := setupOrganizationSchedule(t, schema.Pool)
	userID := insertTestUser(t, schema.Pool, "u1@example.com")

	location := jakartaLocation(t)
	clock := time.Date(2026, 12, 29, 8, 5, 0, 0, location)
	if clock.Weekday() != time.Tuesday {
		t.Fatalf("tanggal uji bukan Selasa: %s", clock.Weekday())
	}

	service := newIntegrationService(t, schema.Pool)
	service.now = func() time.Time { return clock }

	// Belum check-in pada hari kerja.
	view, err := service.Today(ctx, userID)
	if err != nil {
		t.Fatalf("Today() error = %v", err)
	}
	if view.WorkDate != testWorkDate || view.Timezone != "Asia/Jakarta" || !view.IsWorkday {
		t.Errorf("identitas hari tidak sesuai: %+v", view)
	}
	if view.Status != StatusBelumCheckIn || view.CheckInAt != nil || view.CheckOutAt != nil || view.HasCorrection {
		t.Errorf("status awal tidak sesuai: %+v", view)
	}
	if !view.CanCheckIn || view.CanCheckOut {
		t.Errorf("flag aksi awal tidak sesuai: can_in=%v can_out=%v", view.CanCheckIn, view.CanCheckOut)
	}
	if !view.ServerTime.Equal(clock) {
		t.Errorf("server_time = %v, want %v", view.ServerTime, clock)
	}
	if _, offset := view.ServerTime.Zone(); offset != 7*3600 {
		t.Errorf("offset server_time = %d, want 25200 (+07:00)", offset)
	}
	schedule := view.Schedule
	if schedule.ID != scheduleID || schedule.Scope != ScopeOrganization {
		t.Errorf("identitas jadwal = %+v", schedule)
	}
	if schedule.WorkStart != "08:00" || schedule.WorkEnd != "17:00" || schedule.LateAfter != "08:15" || schedule.LateToleranceMinutes != 15 {
		t.Errorf("jam jadwal tidak sesuai: %+v", schedule)
	}
	if !slices.Equal(schedule.WorkDays, []int16{1, 2, 3, 4, 5}) {
		t.Errorf("work_days = %v", schedule.WorkDays)
	}
	if schedule.Timezone != "Asia/Jakarta" || schedule.EffectiveFrom != "2026-01-01" || schedule.EffectiveTo != nil {
		t.Errorf("metadata jadwal tidak sesuai: %+v", schedule)
	}

	// Check-out sebelum check-in ditolak.
	if _, err := service.CheckOut(ctx, userID); !errors.Is(err, ErrNotCheckedIn) {
		t.Fatalf("CheckOut() sebelum check-in error = %v, want ErrNotCheckedIn", err)
	}

	// Check-in tepat waktu pada 08:05 (batas terlambat 08:15).
	checkedIn, err := service.CheckIn(ctx, userID)
	if err != nil {
		t.Fatalf("CheckIn() error = %v", err)
	}
	if checkedIn.Status != StatusSudahCheckIn {
		t.Errorf("status check-in = %q, want %q", checkedIn.Status, StatusSudahCheckIn)
	}
	if checkedIn.CheckInAt == nil || !checkedIn.CheckInAt.Equal(clock) {
		t.Errorf("check_in_at = %v, want %v", checkedIn.CheckInAt, clock)
	}
	if checkedIn.CheckOutAt != nil || checkedIn.CanCheckIn || !checkedIn.CanCheckOut {
		t.Errorf("status setelah check-in tidak sesuai: %+v", checkedIn)
	}

	// Snapshot jadwal tersimpan di attendances.
	var (
		dbStatus, dbSource, dbScope, dbStart, dbEnd, dbTimezone, dbScheduleID, dbWorkDate string
		dbTolerance                                                                       int
		dbHasCorrection                                                                   bool
		dbCheckIn                                                                         time.Time
	)
	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT status, source, schedule_scope, to_char(scheduled_start, 'HH24:MI'),
		        to_char(scheduled_end, 'HH24:MI'), late_tolerance_minutes, timezone,
		        work_schedule_id::text, to_char(work_date, 'YYYY-MM-DD'), has_correction, check_in_at
		 FROM attendances WHERE user_id = $1::uuid`,
		userID,
	).Scan(
		&dbStatus, &dbSource, &dbScope, &dbStart, &dbEnd, &dbTolerance, &dbTimezone,
		&dbScheduleID, &dbWorkDate, &dbHasCorrection, &dbCheckIn,
	); err != nil {
		t.Fatalf("query absensi: %v", err)
	}
	if dbStatus != StatusSudahCheckIn || dbSource != "web" || dbScope != ScopeOrganization {
		t.Errorf("kolom absensi = status %q source %q scope %q", dbStatus, dbSource, dbScope)
	}
	if dbStart != "08:00" || dbEnd != "17:00" || dbTolerance != 15 || dbTimezone != "Asia/Jakarta" {
		t.Errorf("snapshot jadwal = %q-%q tol %d tz %q", dbStart, dbEnd, dbTolerance, dbTimezone)
	}
	if dbScheduleID != scheduleID || dbWorkDate != testWorkDate || dbHasCorrection || !dbCheckIn.Equal(clock) {
		t.Errorf("snapshot absensi tidak sesuai: schedule=%s date=%s correction=%v checkin=%v", dbScheduleID, dbWorkDate, dbHasCorrection, dbCheckIn)
	}

	// Check-in ganda ditolak dan tidak menambah baris.
	clock = clock.Add(5 * time.Minute)
	if _, err := service.CheckIn(ctx, userID); !errors.Is(err, ErrAlreadyCheckedIn) {
		t.Fatalf("CheckIn() kedua error = %v, want ErrAlreadyCheckedIn", err)
	}
	var count int
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM attendances WHERE user_id = $1::uuid`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("jumlah absensi = %d, want 1", count)
	}

	// Check-out pada 17:00; status tetap sudah_check_in.
	checkOutTime := time.Date(2026, 12, 29, 17, 0, 0, 0, location)
	clock = checkOutTime
	checkedOut, err := service.CheckOut(ctx, userID)
	if err != nil {
		t.Fatalf("CheckOut() error = %v", err)
	}
	if checkedOut.Status != StatusSudahCheckIn {
		t.Errorf("status setelah check-out = %q, want tetap %q", checkedOut.Status, StatusSudahCheckIn)
	}
	if checkedOut.CheckOutAt == nil || !checkedOut.CheckOutAt.Equal(checkOutTime) {
		t.Errorf("check_out_at = %v, want %v", checkedOut.CheckOutAt, checkOutTime)
	}
	if checkedOut.CheckInAt == nil || !checkedOut.CheckInAt.Equal(time.Date(2026, 12, 29, 8, 5, 0, 0, location)) {
		t.Errorf("check_in_at berubah setelah check-out: %v", checkedOut.CheckInAt)
	}
	if checkedOut.CanCheckIn || checkedOut.CanCheckOut {
		t.Errorf("setelah check-out kedua aksi harus false: %+v", checkedOut)
	}

	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT check_out_at, status FROM attendances WHERE user_id = $1::uuid`,
		userID,
	).Scan(&dbCheckIn, &dbStatus); err != nil {
		t.Fatal(err)
	}
	if !dbCheckIn.Equal(checkOutTime) || dbStatus != StatusSudahCheckIn {
		t.Errorf("check-out di database = %v status %q", dbCheckIn, dbStatus)
	}

	// Check-out ganda dan check-in ulang setelah check-out ditolak.
	if _, err := service.CheckOut(ctx, userID); !errors.Is(err, ErrAlreadyCheckedOut) {
		t.Errorf("CheckOut() kedua error = %v, want ErrAlreadyCheckedOut", err)
	}
	clock = clock.Add(time.Minute)
	if _, err := service.CheckIn(ctx, userID); !errors.Is(err, ErrAlreadyCheckedIn) {
		t.Errorf("CheckIn() setelah check-out error = %v, want ErrAlreadyCheckedIn", err)
	}
}

func TestServiceIntegrationLateStatusAndBoundaries(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	_, _ = setupOrganizationSchedule(t, schema.Pool)

	location := jakartaLocation(t)
	clock := time.Date(2026, 12, 29, 8, 15, 0, 0, location)

	atCutoffUser := insertTestUser(t, schema.Pool, "tepat-batas@example.com")
	lateUser := insertTestUser(t, schema.Pool, "terlambat@example.com")
	onTimeUser := insertTestUser(t, schema.Pool, "tepat-waktu@example.com")

	service := newIntegrationService(t, schema.Pool)
	service.now = func() time.Time { return clock }

	// Tepat di batas toleransi (08:15:00) belum dihitung terlambat.
	view, err := service.CheckIn(ctx, atCutoffUser)
	if err != nil {
		t.Fatalf("CheckIn() di batas toleransi error = %v", err)
	}
	if view.Status != StatusSudahCheckIn {
		t.Errorf("status pada 08:15:00 = %q, want %q", view.Status, StatusSudahCheckIn)
	}

	// Lewat satu detik dari batas toleransi dihitung terlambat.
	clock = time.Date(2026, 12, 29, 8, 15, 1, 0, location)
	view, err = service.CheckIn(ctx, lateUser)
	if err != nil {
		t.Fatalf("CheckIn() terlambat error = %v", err)
	}
	if view.Status != StatusTerlambat {
		t.Fatalf("status pada 08:15:01 = %q, want %q", view.Status, StatusTerlambat)
	}

	// Check-out tidak mengubah status terlambat.
	clock = time.Date(2026, 12, 29, 17, 1, 0, 0, location)
	view, err = service.CheckOut(ctx, lateUser)
	if err != nil {
		t.Fatalf("CheckOut() user terlambat error = %v", err)
	}
	if view.Status != StatusTerlambat {
		t.Errorf("status setelah check-out = %q, want tetap %q", view.Status, StatusTerlambat)
	}

	// Check-in sebelum jam mulai tetap sudah_check_in.
	clock = time.Date(2026, 12, 29, 8, 0, 0, 0, location)
	view, err = service.CheckIn(ctx, onTimeUser)
	if err != nil {
		t.Fatalf("CheckIn() tepat waktu error = %v", err)
	}
	if view.Status != StatusSudahCheckIn {
		t.Errorf("status pada 08:00:00 = %q, want %q", view.Status, StatusSudahCheckIn)
	}
}

func TestServiceIntegrationNonWorkingDay(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	_, _ = setupOrganizationSchedule(t, schema.Pool)
	userID := insertTestUser(t, schema.Pool, "libur@example.com")

	location := jakartaLocation(t)
	clock := time.Date(2027, 1, 3, 9, 0, 0, 0, location) // Minggu
	if clock.Weekday() != time.Sunday {
		t.Fatalf("tanggal uji bukan Minggu: %s", clock.Weekday())
	}

	service := newIntegrationService(t, schema.Pool)
	service.now = func() time.Time { return clock }

	view, err := service.Today(ctx, userID)
	if err != nil {
		t.Fatalf("Today() hari libur error = %v", err)
	}
	if view.WorkDate != "2027-01-03" || view.IsWorkday {
		t.Errorf("Today() hari libur = date %q is_workday %v", view.WorkDate, view.IsWorkday)
	}
	if view.Status != StatusBelumCheckIn || view.CanCheckIn || view.CanCheckOut {
		t.Errorf("flag hari libur tidak sesuai: %+v", view)
	}
	if view.Schedule.ID == "" || view.Schedule.LateAfter != "08:15" {
		t.Errorf("jadwal tetap harus ditampilkan pada hari libur: %+v", view.Schedule)
	}

	if _, err := service.CheckIn(ctx, userID); !errors.Is(err, ErrNonWorkingDay) {
		t.Errorf("CheckIn() hari libur error = %v, want ErrNonWorkingDay", err)
	}
	if _, err := service.CheckOut(ctx, userID); !errors.Is(err, ErrNotCheckedIn) {
		t.Errorf("CheckOut() tanpa absensi error = %v, want ErrNotCheckedIn", err)
	}

	var count int
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM attendances WHERE user_id = $1::uuid`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("absensi hari libur tidak boleh tersimpan, count=%d", count)
	}
}

func TestServiceIntegrationMissingSchedule(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	userID := insertTestUser(t, schema.Pool, "tanpa-jadwal@example.com")

	location := jakartaLocation(t)
	clock := time.Date(2026, 12, 29, 8, 0, 0, 0, location)

	service := newIntegrationService(t, schema.Pool)
	service.now = func() time.Time { return clock }

	if _, err := service.Today(ctx, userID); !errors.Is(err, ErrScheduleNotConfigured) {
		t.Errorf("Today() tanpa jadwal error = %v, want ErrScheduleNotConfigured", err)
	}
	if _, err := service.CheckIn(ctx, userID); !errors.Is(err, ErrScheduleNotConfigured) {
		t.Errorf("CheckIn() tanpa jadwal error = %v, want ErrScheduleNotConfigured", err)
	}
	if _, err := service.CheckOut(ctx, userID); !errors.Is(err, ErrNotCheckedIn) {
		t.Errorf("CheckOut() tanpa absensi error = %v, want ErrNotCheckedIn", err)
	}
}

func TestRepositoryIntegrationDuplicateInsertMapsToAlreadyCheckedIn(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	_, scheduleID := setupOrganizationSchedule(t, schema.Pool)
	userID := insertTestUser(t, schema.Pool, "duplikat@example.com")
	location := jakartaLocation(t)
	checkInAt := time.Date(2026, 12, 29, 8, 5, 0, 0, location)

	repo := NewRepository(schema.Pool)
	input := InsertAttendanceInput{
		UserID:               userID,
		WorkDate:             testWorkDate,
		CheckInAt:            checkInAt,
		Status:               StatusSudahCheckIn,
		WorkScheduleID:       scheduleID,
		ScheduleScope:        ScopeOrganization,
		ScheduledStart:       "08:00",
		ScheduledEnd:         "17:00",
		LateToleranceMinutes: 15,
		Timezone:             "Asia/Jakarta",
	}

	if err := repo.insertAttendance(ctx, input); err != nil {
		t.Fatalf("insertAttendance() pertama error = %v", err)
	}
	if err := repo.insertAttendance(ctx, input); !errors.Is(err, ErrAlreadyCheckedIn) {
		t.Fatalf("insertAttendance() kedua error = %v, want ErrAlreadyCheckedIn dari unique constraint", err)
	}
}

func TestServiceIntegrationIndividualScheduleOverridesOrganization(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	adminID, _ := setupOrganizationSchedule(t, schema.Pool)
	userID := insertTestUser(t, schema.Pool, "individu@example.com")

	var individualScheduleID string
	err := schema.Pool.QueryRow(
		ctx,
		`INSERT INTO work_schedules
			(scope, user_id, work_start, work_end, late_tolerance_minutes, work_days,
			 timezone, effective_from, created_by)
		 VALUES ('individual', $1::uuid, '09:00', '18:00', 0, ARRAY[2]::smallint[],
		         NULL, '2026-01-01', $2::uuid)
		 RETURNING id::text`,
		userID, adminID,
	).Scan(&individualScheduleID)
	if err != nil {
		t.Fatalf("insert jadwal individual: %v", err)
	}

	location := jakartaLocation(t)
	clock := time.Date(2026, 12, 29, 8, 30, 0, 0, location) // Selasa
	service := newIntegrationService(t, schema.Pool)
	service.now = func() time.Time { return clock }

	view, err := service.Today(ctx, userID)
	if err != nil {
		t.Fatalf("Today() error = %v", err)
	}
	if view.Schedule.ID != individualScheduleID || view.Schedule.Scope != ScopeIndividual {
		t.Errorf("jadwal individual tidak dipakai: %+v", view.Schedule)
	}
	if view.Schedule.WorkStart != "09:00" || view.Schedule.WorkEnd != "18:00" || view.Schedule.LateAfter != "09:00" {
		t.Errorf("jam jadwal individual tidak sesuai: %+v", view.Schedule)
	}
	if view.Schedule.Timezone != "Asia/Jakarta" || view.Timezone != "Asia/Jakarta" {
		t.Errorf("jadwal individual harus mewarisi zona waktu organisasi: %+v", view.Schedule)
	}
	if !slices.Equal(view.Schedule.WorkDays, []int16{2}) {
		t.Errorf("work_days individual = %v, want [2]", view.Schedule.WorkDays)
	}

	view, err = service.CheckIn(ctx, userID)
	if err != nil {
		t.Fatalf("CheckIn() dengan jadwal individual error = %v", err)
	}
	if view.Status != StatusSudahCheckIn {
		t.Errorf("status check-in 08:30 dengan jadwal mulai 09:00 = %q, want %q", view.Status, StatusSudahCheckIn)
	}

	var scope, timezone, start string
	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT schedule_scope, timezone, to_char(scheduled_start, 'HH24:MI')
		 FROM attendances WHERE user_id = $1::uuid`,
		userID,
	).Scan(&scope, &timezone, &start); err != nil {
		t.Fatal(err)
	}
	if scope != ScopeIndividual || timezone != "Asia/Jakarta" || start != "09:00" {
		t.Errorf("snapshot absensi individual = scope %q tz %q start %q", scope, timezone, start)
	}

	// Pengguna lain tanpa jadwal individual tetap memakai jadwal organisasi.
	otherUserID := insertTestUser(t, schema.Pool, "organisasi@example.com")
	otherView, err := service.Today(ctx, otherUserID)
	if err != nil {
		t.Fatalf("Today() pengguna lain error = %v", err)
	}
	if otherView.Schedule.Scope != ScopeOrganization || otherView.Schedule.LateAfter != "08:15" {
		t.Errorf("pengguna lain harus memakai jadwal organisasi: %+v", otherView.Schedule)
	}
}

func TestServiceIntegrationOvernightShiftCarryover(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	_, _ = setupOrganizationSchedule(t, schema.Pool)
	userID := insertTestUser(t, schema.Pool, "malam@example.com")

	if _, err := schema.Pool.Exec(
		ctx,
		`UPDATE work_schedules
		 SET work_start = '17:00', work_end = '08:04', late_tolerance_minutes = 15
		 WHERE scope = 'organization' AND effective_to IS NULL`,
	); err != nil {
		t.Fatalf("menyiapkan jadwal shift malam: %v", err)
	}

	location := jakartaLocation(t)
	// Senin, 28 Desember 2026: check-in awal shift malam.
	mondayCheckIn := time.Date(2026, 12, 28, 17, 5, 0, 0, location)
	clock := mondayCheckIn
	service := newIntegrationService(t, schema.Pool)
	service.now = func() time.Time { return clock }

	checkedIn, err := service.CheckIn(ctx, userID)
	if err != nil {
		t.Fatalf("CheckIn() shift malam error = %v", err)
	}
	if checkedIn.WorkDate != "2026-12-28" || checkedIn.Status != StatusSudahCheckIn {
		t.Fatalf("check-in shift malam tidak sesuai: %+v", checkedIn)
	}

	// Selasa, 29 Desember 2026 dini hari: shift Senin masih berjalan.
	clock = time.Date(2026, 12, 29, 2, 0, 0, 0, location)
	view, err := service.Today(ctx, userID)
	if err != nil {
		t.Fatalf("Today() carry-over error = %v", err)
	}
	if view.WorkDate != "2026-12-28" || view.Status != StatusSudahCheckIn {
		t.Errorf("today harus memakai tanggal kerja Senin: %+v", view)
	}
	if view.CanCheckIn || !view.CanCheckOut {
		t.Errorf("flag aksi carry-over tidak sesuai: can_in=%v can_out=%v", view.CanCheckIn, view.CanCheckOut)
	}
	if view.CheckInAt == nil || !view.CheckInAt.Equal(mondayCheckIn) {
		t.Errorf("check_in_at carry-over = %v, want %v", view.CheckInAt, mondayCheckIn)
	}
	if _, err := service.CheckIn(ctx, userID); !errors.Is(err, ErrAlreadyCheckedIn) {
		t.Fatalf("CheckIn() saat carry-over error = %v, want ErrAlreadyCheckedIn", err)
	}

	// Check-out dini hari mengisi catatan tanggal kerja Senin.
	clock = time.Date(2026, 12, 29, 2, 5, 0, 0, location)
	checkedOut, err := service.CheckOut(ctx, userID)
	if err != nil {
		t.Fatalf("CheckOut() carry-over error = %v", err)
	}
	if checkedOut.WorkDate != "2026-12-28" {
		t.Errorf("work_date setelah check-out carry-over = %q, want 2026-12-28", checkedOut.WorkDate)
	}
	if checkedOut.CheckOutAt == nil || !checkedOut.CheckOutAt.Equal(clock) {
		t.Errorf("check_out_at carry-over = %v, want %v", checkedOut.CheckOutAt, clock)
	}
	if checkedOut.CanCheckOut || checkedOut.CanCheckIn {
		t.Errorf("flag aksi setelah check-out carry-over tidak sesuai: %+v", checkedOut)
	}

	// Setelah jam selesai shift (08:04), hari kerja kembali ke tanggal hari ini.
	clock = time.Date(2026, 12, 29, 8, 5, 0, 0, location)
	nextDay, err := service.Today(ctx, userID)
	if err != nil {
		t.Fatalf("Today() setelah shift selesai error = %v", err)
	}
	if nextDay.WorkDate != "2026-12-29" || nextDay.Status != StatusBelumCheckIn || !nextDay.CanCheckIn {
		t.Errorf("today setelah shift selesai tidak sesuai: %+v", nextDay)
	}
	if _, err := service.CheckOut(ctx, userID); !errors.Is(err, ErrNotCheckedIn) {
		t.Fatalf("CheckOut() setelah shift selesai error = %v, want ErrNotCheckedIn", err)
	}

	// Check-in shift Selasa tetap dapat dilakukan malam harinya.
	clock = time.Date(2026, 12, 29, 17, 10, 0, 0, location)
	tuesday, err := service.CheckIn(ctx, userID)
	if err != nil {
		t.Fatalf("CheckIn() hari berikutnya error = %v", err)
	}
	if tuesday.WorkDate != "2026-12-29" || tuesday.CheckInAt == nil {
		t.Errorf("check-in hari berikutnya tidak sesuai: %+v", tuesday)
	}
}
