package seed_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/seed"
	"employee-management/backend/internal/testdb"
)

func TestSeedIntegrationCreatesDemoAccountsIdempotently(t *testing.T) {
	schema := testdb.Setup(t, "seed")
	ctx := context.Background()
	hasher := auth.NewHasher()

	first, err := seed.Run(ctx, schema.Pool, hasher)
	if err != nil {
		t.Fatalf("seed.Run() pertama error = %v", err)
	}
	if first.TeamStatus != seed.EntryCreated {
		t.Errorf("TeamStatus = %q, want %q", first.TeamStatus, seed.EntryCreated)
	}
	if len(first.Accounts) != 3 {
		t.Fatalf("jumlah akun = %d, want 3", len(first.Accounts))
	}
	wantRoles := []auth.Role{auth.RoleAdminHR, auth.RoleManajer, auth.RoleKaryawan}
	wantEmails := []string{seed.DemoAdminEmail, seed.DemoManagerEmail, seed.DemoEmployeeEmail}
	for i, account := range first.Accounts {
		if account.Status != seed.EntryCreated {
			t.Errorf("akun %s status = %q, want %q", account.Email, account.Status, seed.EntryCreated)
		}
		if account.Role != wantRoles[i] || account.Email != wantEmails[i] {
			t.Errorf("akun[%d] = %+v, want role %q email %q", i, account, wantRoles[i], wantEmails[i])
		}
	}
	if first.TeamName != seed.DemoTeamName {
		t.Errorf("TeamName = %q, want %q", first.TeamName, seed.DemoTeamName)
	}
	if first.ScheduleStatus != seed.EntryCreated {
		t.Errorf("ScheduleStatus = %q, want %q", first.ScheduleStatus, seed.EntryCreated)
	}

	// Verifikasi isi database dan relasi tim/manajer.
	var (
		userCount, teamCount int
		adminID, teamID      string
		adminCreatedBy       *string
		managerTeamID        *string
		managerManagerID     *string
		employeeTeamID       *string
		employeeManagerID    *string
		managerID            string
		hash                 string
		status               string
		role                 string
		mustChange           bool
	)
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&userCount); err != nil {
		t.Fatal(err)
	}
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM teams`).Scan(&teamCount); err != nil {
		t.Fatal(err)
	}
	if userCount != 3 || teamCount != 1 {
		t.Errorf("userCount=%d teamCount=%d, want 3 dan 1", userCount, teamCount)
	}

	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT id::text, created_by::text, password_hash, status, role, must_change_password
		 FROM users WHERE email = $1`,
		seed.DemoAdminEmail,
	).Scan(&adminID, &adminCreatedBy, &hash, &status, &role, &mustChange); err != nil {
		t.Fatalf("query admin: %v", err)
	}
	if adminCreatedBy != nil {
		t.Errorf("created_by admin = %v, want NULL", *adminCreatedBy)
	}
	if status != "active" || role != "admin_hr" || mustChange {
		t.Errorf("admin status=%q role=%q mustChange=%v", status, role, mustChange)
	}

	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT id::text, created_by::text FROM teams WHERE name = $1`,
		seed.DemoTeamName,
	).Scan(&teamID, &adminCreatedBy); err != nil {
		t.Fatalf("query tim: %v", err)
	}
	if adminCreatedBy == nil || *adminCreatedBy != adminID {
		t.Errorf("teams.created_by = %v, want admin id %s", adminCreatedBy, adminID)
	}

	// Verifikasi jadwal kerja organisasi default.
	var (
		scheduleCount     int
		scheduleWorkStart string
		scheduleWorkEnd   string
		scheduleTolerance int
		scheduleWorkDays  []int16
		scheduleTimezone  string
		scheduleFrom      string
		scheduleTo        *string
		scheduleCreatedBy *string
		scheduleID        string
	)
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM work_schedules`).Scan(&scheduleCount); err != nil {
		t.Fatal(err)
	}
	if scheduleCount != 1 {
		t.Errorf("scheduleCount = %d, want 1", scheduleCount)
	}
	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT id::text, to_char(work_start, 'HH24:MI'), to_char(work_end, 'HH24:MI'),
		        late_tolerance_minutes, work_days, timezone,
		        to_char(effective_from, 'YYYY-MM-DD'), to_char(effective_to, 'YYYY-MM-DD'),
		        created_by::text
		 FROM work_schedules WHERE scope = 'organization'`,
	).Scan(
		&scheduleID, &scheduleWorkStart, &scheduleWorkEnd, &scheduleTolerance,
		&scheduleWorkDays, &scheduleTimezone, &scheduleFrom, &scheduleTo, &scheduleCreatedBy,
	); err != nil {
		t.Fatalf("query jadwal: %v", err)
	}
	if scheduleWorkStart != seed.DemoScheduleWorkStart || scheduleWorkEnd != seed.DemoScheduleWorkEnd {
		t.Errorf("jam kerja = %s-%s, want %s-%s", scheduleWorkStart, scheduleWorkEnd, seed.DemoScheduleWorkStart, seed.DemoScheduleWorkEnd)
	}
	if scheduleTolerance != seed.DemoScheduleLateToleranceMinute {
		t.Errorf("toleransi = %d, want %d", scheduleTolerance, seed.DemoScheduleLateToleranceMinute)
	}
	if !slices.Equal(scheduleWorkDays, seed.DemoScheduleWorkDays) {
		t.Errorf("work_days = %v, want %v", scheduleWorkDays, seed.DemoScheduleWorkDays)
	}
	if scheduleTimezone != seed.DemoScheduleTimezone || scheduleFrom != seed.DemoScheduleEffectiveFrom || scheduleTo != nil {
		t.Errorf("zona/efektif jadwal = %q %q %v", scheduleTimezone, scheduleFrom, scheduleTo)
	}
	if scheduleCreatedBy == nil || *scheduleCreatedBy != adminID {
		t.Errorf("work_schedules.created_by = %v, want admin id %s", scheduleCreatedBy, adminID)
	}
	if scheduleID == "" {
		t.Error("scheduleID kosong")
	}

	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT id::text, team_id::text, manager_id::text, password_hash
		 FROM users WHERE email = $1`,
		seed.DemoManagerEmail,
	).Scan(&managerID, &managerTeamID, &managerManagerID, &hash); err != nil {
		t.Fatalf("query manajer: %v", err)
	}
	if managerTeamID == nil || *managerTeamID != teamID {
		t.Errorf("manajer team_id = %v, want %s", managerTeamID, teamID)
	}
	if managerManagerID != nil {
		t.Errorf("manajer manager_id = %v, want NULL", *managerManagerID)
	}

	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT team_id::text, manager_id::text, employee_code, position, password_hash
		 FROM users WHERE email = $1`,
		seed.DemoEmployeeEmail,
	).Scan(&employeeTeamID, &employeeManagerID, new(string), new(string), &hash); err != nil {
		t.Fatalf("query karyawan: %v", err)
	}
	if employeeTeamID == nil || *employeeTeamID != teamID {
		t.Errorf("karyawan team_id = %v, want %s", employeeTeamID, teamID)
	}
	if employeeManagerID == nil || *employeeManagerID != managerID {
		t.Errorf("karyawan manager_id = %v, want %s", employeeManagerID, managerID)
	}

	// Akun hasil seed harus bisa login lewat service autentikasi.
	authService, err := auth.NewService(auth.NewRepository(schema.Pool), hasher, time.Hour)
	if err != nil {
		t.Fatalf("auth.NewService() error = %v", err)
	}
	credentials := []struct {
		email    string
		password string
		role     auth.Role
	}{
		{email: seed.DemoAdminEmail, password: seed.DemoAdminPassword, role: auth.RoleAdminHR},
		{email: seed.DemoManagerEmail, password: seed.DemoManagerPassword, role: auth.RoleManajer},
		{email: seed.DemoEmployeeEmail, password: seed.DemoEmployeePassword, role: auth.RoleKaryawan},
	}
	for _, credential := range credentials {
		result, err := authService.Login(ctx, credential.email, credential.password)
		if err != nil {
			t.Errorf("login %s error = %v", credential.email, err)
			continue
		}
		if result.User.Role != credential.role {
			t.Errorf("role %s = %q, want %q", credential.email, result.User.Role, credential.role)
		}
		if result.User.MustChangePassword {
			t.Errorf("must_change_password %s = true, want false", credential.email)
		}
	}

	// Seed kedua harus idempoten.
	second, err := seed.Run(ctx, schema.Pool, hasher)
	if err != nil {
		t.Fatalf("seed.Run() kedua error = %v", err)
	}
	if second.TeamStatus != seed.EntrySkipped {
		t.Errorf("TeamStatus kedua = %q, want %q", second.TeamStatus, seed.EntrySkipped)
	}
	if second.ScheduleStatus != seed.EntrySkipped {
		t.Errorf("ScheduleStatus kedua = %q, want %q", second.ScheduleStatus, seed.EntrySkipped)
	}
	for _, account := range second.Accounts {
		if account.Status != seed.EntrySkipped {
			t.Errorf("akun %s pada seed kedua status = %q, want %q", account.Email, account.Status, seed.EntrySkipped)
		}
	}

	var sessionCount int
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&sessionCount); err != nil {
		t.Fatal(err)
	}
	if sessionCount != 3 {
		t.Errorf("sessionCount = %d, want 3 (login verifikasi di atas)", sessionCount)
	}
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&userCount); err != nil {
		t.Fatal(err)
	}
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM teams`).Scan(&teamCount); err != nil {
		t.Fatal(err)
	}
	if userCount != 3 || teamCount != 1 {
		t.Errorf("setelah seed kedua userCount=%d teamCount=%d, want 3 dan 1", userCount, teamCount)
	}
	if err := schema.Pool.QueryRow(ctx, `SELECT count(*) FROM work_schedules`).Scan(&scheduleCount); err != nil {
		t.Fatal(err)
	}
	if scheduleCount != 1 {
		t.Errorf("setelah seed kedua scheduleCount=%d, want 1", scheduleCount)
	}
}
