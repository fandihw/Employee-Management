package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/testdb"
)

type scheduleFixture struct {
	pool    *pgxpool.Pool
	service *Service

	admin    auth.Principal
	managerA auth.Principal
	managerB auth.Principal
	empA1    auth.Principal
	empA2    auth.Principal
	empB1    auth.Principal

	orgScheduleID string
}

func newScheduleFixture(t *testing.T) *scheduleFixture {
	t.Helper()
	schema := testdb.Setup(t, "schedule")
	pool := schema.Pool
	ctx := context.Background()

	admin := insertScheduleUser(t, pool, "Admin HR", "admin@example.com", auth.RoleAdminHR, nil, nil)
	teamA := insertScheduleTeam(t, pool, "Tim A", admin.User.ID)
	teamB := insertScheduleTeam(t, pool, "Tim B", admin.User.ID)

	managerA := insertScheduleUser(t, pool, "Manajer A", "manajer.a@example.com", auth.RoleManajer, &teamA, nil)
	managerB := insertScheduleUser(t, pool, "Manajer B", "manajer.b@example.com", auth.RoleManajer, &teamB, nil)
	empA1 := insertScheduleUser(t, pool, "Karyawan A1", "a1@example.com", auth.RoleKaryawan, &teamA, &managerA.User.ID)
	empA2 := insertScheduleUser(t, pool, "Karyawan A2", "a2@example.com", auth.RoleKaryawan, &teamA, &managerA.User.ID)
	empB1 := insertScheduleUser(t, pool, "Karyawan B1", "b1@example.com", auth.RoleKaryawan, &teamB, &managerB.User.ID)

	var scheduleID string
	err := pool.QueryRow(
		ctx,
		`INSERT INTO work_schedules
			(scope, work_start, work_end, late_tolerance_minutes, work_days,
			 timezone, effective_from, created_by)
		 VALUES ('organization', '08:00', '17:00', 15, ARRAY[1,2,3,4,5]::smallint[],
		         'Asia/Jakarta', '2026-01-01', $1::uuid)
		 RETURNING id::text`,
		admin.User.ID,
	).Scan(&scheduleID)
	if err != nil {
		t.Fatalf("insert jadwal organisasi: %v", err)
	}

	service, err := NewService(NewRepository(pool))
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time {
		return time.Date(2026, 12, 29, 9, 0, 0, 0, jakarta)
	}

	return &scheduleFixture{
		pool: pool, service: service,
		admin: admin, managerA: managerA, managerB: managerB,
		empA1: empA1, empA2: empA2, empB1: empB1,
		orgScheduleID: scheduleID,
	}
}

func insertScheduleTeam(t *testing.T, pool *pgxpool.Pool, name, createdBy string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(
		context.Background(),
		`INSERT INTO teams (name, created_by) VALUES ($1, $2::uuid) RETURNING id::text`,
		name, createdBy,
	).Scan(&id); err != nil {
		t.Fatalf("insert tim %s: %v", name, err)
	}
	return id
}

func insertScheduleUser(
	t *testing.T,
	pool *pgxpool.Pool,
	name, email string,
	role auth.Role,
	teamID, managerID *string,
) auth.Principal {
	t.Helper()
	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users (name, email, role, status, team_id, manager_id)
		 VALUES ($1, $2, $3, 'active', $4::uuid, $5::uuid)
		 RETURNING id::text`,
		name, email, string(role), nullableString(teamID), nullableString(managerID),
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user %s: %v", email, err)
	}
	return auth.Principal{
		User: auth.User{
			ID:        id,
			Name:      name,
			Email:     email,
			Role:      role,
			Status:    auth.StatusActive,
			TeamID:    teamID,
			ManagerID: managerID,
		},
		SessionID: "session-" + email,
	}
}

func TestServiceIntegrationOrganizationSchedule(t *testing.T) {
	f := newScheduleFixture(t)
	ctx := context.Background()

	// Hanya Admin/HR yang dapat membaca/mengubah jadwal organisasi.
	if _, err := f.service.GetOrganization(ctx, f.managerA); !errors.Is(err, ErrForbidden) {
		t.Fatalf("GetOrganization manager error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.UpdateOrganization(ctx, f.managerA, OrganizationInput{
		WorkStart: "09:00", WorkEnd: "18:00", LateToleranceMinutes: 10,
		WorkDays: []int{1, 2, 3, 4, 5}, Timezone: "Asia/Jakarta",
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("UpdateOrganization manager error = %v, want ErrForbidden", err)
	}

	organization, err := f.service.GetOrganization(ctx, f.admin)
	if err != nil {
		t.Fatalf("GetOrganization() error = %v", err)
	}
	if organization.Timezone != "Asia/Jakarta" || organization.Schedule == nil {
		t.Fatalf("GetOrganization hasil = %+v", organization)
	}
	if organization.Schedule.ID != f.orgScheduleID ||
		organization.Schedule.WorkStart != "08:00" ||
		organization.Schedule.LateAfter != "08:15" ||
		organization.Schedule.EffectiveFrom != "2026-01-01" ||
		organization.Schedule.EffectiveTo != nil {
		t.Errorf("jadwal organisasi awal tidak sesuai: %+v", organization.Schedule)
	}

	// Validasi field dikumpulkan.
	_, err = f.service.UpdateOrganization(ctx, f.admin, OrganizationInput{
		WorkStart: "", WorkEnd: "25:00", LateToleranceMinutes: 241,
		WorkDays: []int{0, 1, 1}, Timezone: "Mars/Olympus",
	})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("UpdateOrganization invalid error = %v, want ValidationError", err)
	}
	for _, field := range []string{"work_start", "work_end", "late_tolerance_minutes", "work_days", "timezone"} {
		if validation.Fields[field] == "" {
			t.Errorf("field %s tidak punya pesan error: %+v", field, validation.Fields)
		}
	}

	// Ubah jadwal organisasi + zona waktu; versi lama ditutup, versi baru dibuat.
	updated, err := f.service.UpdateOrganization(ctx, f.admin, OrganizationInput{
		WorkStart: "09:00", WorkEnd: "18:00", LateToleranceMinutes: 10,
		WorkDays: []int{6, 1, 2, 3, 4, 5}, Timezone: "Asia/Makassar",
	})
	if err != nil {
		t.Fatalf("UpdateOrganization() error = %v", err)
	}
	if updated.Timezone != "Asia/Makassar" || updated.Schedule == nil {
		t.Fatalf("hasil update = %+v", updated)
	}
	schedule := updated.Schedule
	if schedule.ID == f.orgScheduleID || schedule.Scope != "organization" ||
		schedule.WorkStart != "09:00" || schedule.WorkEnd != "18:00" ||
		schedule.LateToleranceMinutes != 10 || schedule.LateAfter != "09:10" ||
		schedule.Timezone != "Asia/Makassar" ||
		schedule.EffectiveFrom != "2026-12-29" || schedule.EffectiveTo != nil {
		t.Errorf("jadwal baru tidak sesuai: %+v", schedule)
	}
	if len(schedule.WorkDays) != 6 || schedule.WorkDays[0] != 1 || schedule.WorkDays[5] != 6 {
		t.Errorf("work_days tidak diurutkan: %v", schedule.WorkDays)
	}
	if schedule.CreatedBy == nil || schedule.CreatedBy.ID != f.admin.User.ID {
		t.Errorf("created_by jadwal = %+v", schedule.CreatedBy)
	}

	// Invariant: organization_settings.timezone dan jadwal organisasi terbuka sama.
	var settingsTZ, openTZ, oldEffectiveTo string
	var updatedBy string
	if err := f.pool.QueryRow(
		ctx,
		`SELECT timezone, updated_by::text FROM organization_settings WHERE id = 1`,
	).Scan(&settingsTZ, &updatedBy); err != nil {
		t.Fatal(err)
	}
	if settingsTZ != "Asia/Makassar" || updatedBy != f.admin.User.ID {
		t.Errorf("organization_settings = tz %q updated_by %q", settingsTZ, updatedBy)
	}
	if err := f.pool.QueryRow(
		ctx,
		`SELECT timezone FROM work_schedules
		 WHERE scope = 'organization' AND effective_to IS NULL`,
	).Scan(&openTZ); err != nil {
		t.Fatal(err)
	}
	if openTZ != settingsTZ {
		t.Errorf("timezone jadwal terbuka %q != settings %q", openTZ, settingsTZ)
	}
	if err := f.pool.QueryRow(
		ctx,
		`SELECT to_char(effective_to, 'YYYY-MM-DD') FROM work_schedules WHERE id = $1::uuid`,
		f.orgScheduleID,
	).Scan(&oldEffectiveTo); err != nil {
		t.Fatal(err)
	}
	if oldEffectiveTo != "2026-12-29" {
		t.Errorf("effective_to versi lama = %q, want 2026-12-29", oldEffectiveTo)
	}

	// Audit log tercatat dengan nilai sebelum/sesudah.
	var (
		auditScope, auditActor string
		beforeRaw, afterRaw    []byte
	)
	if err := f.pool.QueryRow(
		ctx,
		`SELECT scope, actor_id::text, before_values, after_values
		 FROM work_schedule_audit_logs ORDER BY id DESC LIMIT 1`,
	).Scan(&auditScope, &auditActor, &beforeRaw, &afterRaw); err != nil {
		t.Fatal(err)
	}
	if auditScope != "organization" || auditActor != f.admin.User.ID {
		t.Errorf("audit scope=%q actor=%q", auditScope, auditActor)
	}
	var before, after map[string]any
	if err := json.Unmarshal(beforeRaw, &before); err != nil {
		t.Fatalf("decode before_values: %v", err)
	}
	if err := json.Unmarshal(afterRaw, &after); err != nil {
		t.Fatalf("decode after_values: %v", err)
	}
	if before["work_start"] != "08:00" || after["work_start"] != "09:00" ||
		before["timezone"] != "Asia/Jakarta" || after["timezone"] != "Asia/Makassar" {
		t.Errorf("isi audit tidak sesuai: before=%v after=%v", before, after)
	}

	// Resolver jadwal: tanggal lama memakai versi lama, tanggal baru versi baru.
	oldResolved, err := attendance.FindEffectiveSchedule(ctx, f.pool, f.empA1.User.ID, "2026-12-28", "Asia/Makassar")
	if err != nil {
		t.Fatalf("FindEffectiveSchedule lama error = %v", err)
	}
	if oldResolved.ID != f.orgScheduleID || oldResolved.WorkStart != "08:00" || oldResolved.Timezone != "Asia/Jakarta" {
		t.Errorf("jadwal lama berubah: %+v", oldResolved)
	}
	newResolved, err := attendance.FindEffectiveSchedule(ctx, f.pool, f.empA1.User.ID, "2026-12-29", "Asia/Makassar")
	if err != nil {
		t.Fatalf("FindEffectiveSchedule baru error = %v", err)
	}
	if newResolved.ID != schedule.ID || newResolved.WorkStart != "09:00" || newResolved.Timezone != "Asia/Makassar" {
		t.Errorf("jadwal baru tidak berlaku: %+v", newResolved)
	}

	// Update pada tanggal efektif yang sama memperbarui baris terbuka di tempat.
	sameDay, err := f.service.UpdateOrganization(ctx, f.admin, OrganizationInput{
		WorkStart: "08:30", WorkEnd: "17:30", LateToleranceMinutes: 5,
		WorkDays: []int{1, 2, 3, 4, 5}, Timezone: "Asia/Makassar",
	})
	if err != nil {
		t.Fatalf("UpdateOrganization same day error = %v", err)
	}
	if sameDay.Schedule == nil || sameDay.Schedule.ID != schedule.ID ||
		sameDay.Schedule.WorkStart != "08:30" || sameDay.Schedule.LateToleranceMinutes != 5 {
		t.Errorf("update same day tidak memperbarui baris yang sama: %+v", sameDay.Schedule)
	}
	var scheduleCount, auditCount int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM work_schedules`).Scan(&scheduleCount); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM work_schedule_audit_logs`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if scheduleCount != 2 || auditCount != 2 {
		t.Errorf("jumlah jadwal=%d audit=%d, want 2 dan 2", scheduleCount, auditCount)
	}
}

func TestServiceIntegrationIndividualSchedule(t *testing.T) {
	f := newScheduleFixture(t)
	ctx := context.Background()

	// Scope Manajer: bukan anggota tim / bukan manajer / invalid UUID.
	if _, err := f.service.GetIndividual(ctx, f.admin, f.empA1.User.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Admin GetIndividual error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.GetIndividual(ctx, f.managerA, f.empB1.User.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetIndividual tim lain error = %v, want ErrNotFound", err)
	}
	if _, err := f.service.PutIndividual(ctx, f.managerA, f.empB1.User.ID, ScheduleInput{
		WorkStart: "07:00", WorkEnd: "15:00", WorkDays: []int{1, 2, 3, 4, 5},
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("PutIndividual tim lain error = %v, want ErrNotFound", err)
	}
	if _, err := f.service.PutIndividual(ctx, f.managerA, "bukan-uuid", ScheduleInput{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("PutIndividual uuid invalid error = %v, want ErrNotFound", err)
	}
	// Manajer mengatur dirinya sendiri juga ditolak.
	if _, err := f.service.PutIndividual(ctx, f.managerA, f.managerA.User.ID, ScheduleInput{
		WorkStart: "07:00", WorkEnd: "15:00", WorkDays: []int{1},
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("PutIndividual diri sendiri error = %v, want ErrNotFound", err)
	}

	// Validasi jadwal individual.
	_, err := f.service.PutIndividual(ctx, f.managerA, f.empA1.User.ID, ScheduleInput{
		WorkStart: "8:00", WorkEnd: "25:00", LateToleranceMinutes: -1,
		WorkDays: []int{1, 8},
	})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("PutIndividual invalid error = %v, want ValidationError", err)
	}
	for _, field := range []string{"work_start", "work_end", "late_tolerance_minutes", "work_days"} {
		if validation.Fields[field] == "" {
			t.Errorf("field %s tidak punya pesan error: %+v", field, validation.Fields)
		}
	}

	// Buat override individual.
	created, err := f.service.PutIndividual(ctx, f.managerA, f.empA1.User.ID, ScheduleInput{
		WorkStart: "07:00", WorkEnd: "15:00", LateToleranceMinutes: 5,
		WorkDays: []int{1, 2, 3, 4, 5},
	})
	if err != nil {
		t.Fatalf("PutIndividual() error = %v", err)
	}
	if created.Employee.ID != f.empA1.User.ID || created.Schedule == nil || created.OrganizationSchedule == nil {
		t.Fatalf("hasil PutIndividual = %+v", created)
	}
	if created.Schedule.Scope != "individual" || created.Schedule.WorkStart != "07:00" ||
		created.Schedule.Timezone != "Asia/Jakarta" || created.Schedule.Employee == nil ||
		created.Schedule.Employee.ID != f.empA1.User.ID ||
		created.Schedule.EffectiveFrom != "2026-12-29" {
		t.Errorf("jadwal individual baru tidak sesuai: %+v", created.Schedule)
	}
	firstID := created.Schedule.ID

	// Resolver: anggota dengan override memakai jadwal individual; anggota lain tetap organisasi.
	individualResolved, err := attendance.FindEffectiveSchedule(ctx, f.pool, f.empA1.User.ID, "2026-12-29", "Asia/Jakarta")
	if err != nil {
		t.Fatalf("FindEffectiveSchedule individual error = %v", err)
	}
	if individualResolved.ID != firstID || individualResolved.Scope != "individual" || individualResolved.WorkStart != "07:00" {
		t.Errorf("resolver individual = %+v", individualResolved)
	}
	orgResolved, err := attendance.FindEffectiveSchedule(ctx, f.pool, f.empA2.User.ID, "2026-12-29", "Asia/Jakarta")
	if err != nil {
		t.Fatalf("FindEffectiveSchedule anggota lain error = %v", err)
	}
	if orgResolved.ID != f.orgScheduleID || orgResolved.Scope != "organization" {
		t.Errorf("resolver anggota lain = %+v", orgResolved)
	}

	// Update same day → baris yang sama diperbarui.
	updated, err := f.service.PutIndividual(ctx, f.managerA, f.empA1.User.ID, ScheduleInput{
		WorkStart: "07:30", WorkEnd: "15:30", LateToleranceMinutes: 0,
		WorkDays: []int{1, 2, 3, 4, 5},
	})
	if err != nil {
		t.Fatalf("PutIndividual update same day error = %v", err)
	}
	if updated.Schedule == nil || updated.Schedule.ID != firstID || updated.Schedule.WorkStart != "07:30" {
		t.Errorf("update same day individual = %+v", updated.Schedule)
	}
	var individualCount int
	if err := f.pool.QueryRow(
		ctx,
		`SELECT count(*) FROM work_schedules WHERE scope = 'individual' AND user_id = $1::uuid`,
		f.empA1.User.ID,
	).Scan(&individualCount); err != nil {
		t.Fatal(err)
	}
	if individualCount != 1 {
		t.Errorf("jumlah jadwal individual = %d, want 1", individualCount)
	}

	// Hari berikutnya update → versi lama ditutup dan versi baru berlaku.
	jakarta, _ := time.LoadLocation("Asia/Jakarta")
	f.service.now = func() time.Time {
		return time.Date(2026, 12, 30, 9, 0, 0, 0, jakarta)
	}
	nextDay, err := f.service.PutIndividual(ctx, f.managerA, f.empA1.User.ID, ScheduleInput{
		WorkStart: "06:00", WorkEnd: "14:00", LateToleranceMinutes: 10,
		WorkDays: []int{1, 2, 3, 4, 5},
	})
	if err != nil {
		t.Fatalf("PutIndividual next day error = %v", err)
	}
	if nextDay.Schedule == nil || nextDay.Schedule.ID == firstID ||
		nextDay.Schedule.WorkStart != "06:00" || nextDay.Schedule.EffectiveFrom != "2026-12-30" {
		t.Errorf("jadwal individual hari berikutnya = %+v", nextDay.Schedule)
	}
	var oldTo string
	if err := f.pool.QueryRow(
		ctx,
		`SELECT to_char(effective_to, 'YYYY-MM-DD') FROM work_schedules WHERE id = $1::uuid`,
		firstID,
	).Scan(&oldTo); err != nil {
		t.Fatal(err)
	}
	if oldTo != "2026-12-30" {
		t.Errorf("effective_to versi individual lama = %q, want 2026-12-30", oldTo)
	}
	historic, err := attendance.FindEffectiveSchedule(ctx, f.pool, f.empA1.User.ID, "2026-12-29", "Asia/Jakarta")
	if err != nil || historic.ID != firstID {
		t.Errorf("resolusi tanggal historis = %+v err=%v, want %s", historic, err, firstID)
	}
	current, err := attendance.FindEffectiveSchedule(ctx, f.pool, f.empA1.User.ID, "2026-12-30", "Asia/Jakarta")
	if err != nil || current.ID != nextDay.Schedule.ID {
		t.Errorf("resolusi tanggal baru = %+v err=%v, want %s", current, err, nextDay.Schedule.ID)
	}
	// Audit mencatat before/after untuk update lintas hari.
	var beforeRaw, afterRaw []byte
	if err := f.pool.QueryRow(
		ctx,
		`SELECT before_values, after_values FROM work_schedule_audit_logs
		 WHERE work_schedule_id = $1::uuid ORDER BY id DESC LIMIT 1`,
		nextDay.Schedule.ID,
	).Scan(&beforeRaw, &afterRaw); err != nil {
		t.Fatal(err)
	}
	var before, after map[string]any
	if err := json.Unmarshal(beforeRaw, &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(afterRaw, &after); err != nil {
		t.Fatal(err)
	}
	if before["work_start"] != "07:30" || after["work_start"] != "06:00" {
		t.Errorf("audit individual before=%v after=%v", before, after)
	}

	// Nonaktifkan jadwal pada hari berikutnya: versi ditutup, kembali ke organisasi.
	f.service.now = func() time.Time {
		return time.Date(2026, 12, 31, 9, 0, 0, 0, jakarta)
	}
	deactivated, err := f.service.DeleteIndividual(ctx, f.managerA, f.empA1.User.ID)
	if err != nil {
		t.Fatalf("DeleteIndividual() error = %v", err)
	}
	if deactivated.Schedule != nil || deactivated.OrganizationSchedule == nil {
		t.Errorf("hasil DeleteIndividual = %+v", deactivated)
	}
	reverted, err := attendance.FindEffectiveSchedule(ctx, f.pool, f.empA1.User.ID, "2026-12-31", "Asia/Jakarta")
	if err != nil || reverted.Scope != "organization" {
		t.Errorf("resolusi setelah nonaktif = %+v err=%v, want organization", reverted, err)
	}
	// Idempoten bila sudah tidak ada jadwal terbuka.
	if again, err := f.service.DeleteIndividual(ctx, f.managerA, f.empA1.User.ID); err != nil || again.Schedule != nil {
		t.Errorf("DeleteIndividual kedua = %+v err=%v", again, err)
	}

	// Override dibuat dan dihapus pada hari yang sama tanpa absensi: baris dihapus
	// agar override langsung tidak berlaku (termasuk audit pembuatannya).
	sameDay, err := f.service.PutIndividual(ctx, f.managerA, f.empA2.User.ID, ScheduleInput{
		WorkStart: "10:00", WorkEnd: "18:00", WorkDays: []int{1, 2, 3, 4, 5},
	})
	if err != nil {
		t.Fatalf("PutIndividual same day error = %v", err)
	}
	sameDayID := sameDay.Schedule.ID
	sameDayDeleted, err := f.service.DeleteIndividual(ctx, f.managerA, f.empA2.User.ID)
	if err != nil {
		t.Fatalf("DeleteIndividual same day error = %v", err)
	}
	if sameDayDeleted.Schedule != nil {
		t.Errorf("override same day masih terbuka: %+v", sameDayDeleted.Schedule)
	}
	var exists bool
	if err := f.pool.QueryRow(
		ctx, `SELECT EXISTS (SELECT 1 FROM work_schedules WHERE id = $1::uuid)`, sameDayID,
	).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("jadwal same-day yang belum dipakai absensi seharusnya dihapus")
	}
	var audits int
	if err := f.pool.QueryRow(
		ctx, `SELECT count(*) FROM work_schedule_audit_logs WHERE work_schedule_id = $1::uuid`, sameDayID,
	).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 0 {
		t.Errorf("audit jadwal same-day terhapus = %d, want 0", audits)
	}

	// Override same-day yang sudah direferensikan absensi ditutup mulai besok.
	used, err := f.service.PutIndividual(ctx, f.managerA, f.empA2.User.ID, ScheduleInput{
		WorkStart: "10:00", WorkEnd: "18:00", WorkDays: []int{1, 2, 3, 4, 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(
		ctx,
		`INSERT INTO attendances
			(user_id, work_date, check_in_at, status, source, work_schedule_id,
			 schedule_scope, scheduled_start, scheduled_end, late_tolerance_minutes, timezone)
		 VALUES ($1::uuid, '2026-12-31', '2026-12-31T10:00:00+07:00', 'sudah_check_in', 'web',
		         $2::uuid, 'individual', '10:00', '18:00', 0, 'Asia/Jakarta')`,
		f.empA2.User.ID, used.Schedule.ID,
	); err != nil {
		t.Fatalf("insert absensi referensi jadwal: %v", err)
	}
	usedDeleted, err := f.service.DeleteIndividual(ctx, f.managerA, f.empA2.User.ID)
	if err != nil {
		t.Fatalf("DeleteIndividual override terpakai error = %v", err)
	}
	if usedDeleted.Schedule != nil {
		t.Errorf("override terpakai masih terbuka: %+v", usedDeleted.Schedule)
	}
	var usedTo string
	if err := f.pool.QueryRow(
		ctx,
		`SELECT to_char(effective_to, 'YYYY-MM-DD') FROM work_schedules WHERE id = $1::uuid`,
		used.Schedule.ID,
	).Scan(&usedTo); err != nil {
		t.Fatal(err)
	}
	if usedTo != "2027-01-01" {
		t.Errorf("effective_to override terpakai = %q, want 2027-01-01", usedTo)
	}
	// Absensi yang sudah ada tidak berubah.
	var attendanceCount int
	if err := f.pool.QueryRow(
		ctx, `SELECT count(*) FROM attendances WHERE user_id = $1::uuid`, f.empA2.User.ID,
	).Scan(&attendanceCount); err != nil {
		t.Fatal(err)
	}
	if attendanceCount != 1 {
		t.Errorf("jumlah absensi = %d, want 1", attendanceCount)
	}
}
