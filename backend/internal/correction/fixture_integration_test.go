package correction

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/testdb"
)

func expectedPagination(page, perPage int, total int64, totalPages int, hasPrevious, hasNext bool) attendance.Pagination {
	return attendance.Pagination{
		Page:        page,
		PerPage:     perPage,
		TotalItems:  total,
		TotalPages:  totalPages,
		HasPrevious: hasPrevious,
		HasNext:     hasNext,
	}
}

type testFixture struct {
	schema     *testdb.Schema
	service    *Service
	location   *time.Location
	fixedNow   time.Time
	scheduleID string

	admin    auth.Principal
	managerA auth.Principal
	managerB auth.Principal
	empA1    auth.Principal
	empA2    auth.Principal
	empB1    auth.Principal

	teamA string
	teamB string
}

func jakartaLocation(t *testing.T) *time.Location {
	t.Helper()
	location, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}
	return location
}

func newTestFixture(t *testing.T) *testFixture {
	t.Helper()
	schema := testdb.Setup(t, "correction")
	ctx := context.Background()
	pool := schema.Pool

	admin := insertUser(t, pool, "Admin HR", "admin@example.com", auth.RoleAdminHR, nil, nil, nil)
	teamA := insertTeam(t, pool, "Tim A", admin.User.ID)
	teamB := insertTeam(t, pool, "Tim B", admin.User.ID)

	managerA := insertUser(t, pool, "Manajer A", "manajer.a@example.com", auth.RoleManajer, &teamA, nil, &admin.User.ID)
	managerB := insertUser(t, pool, "Manajer B", "manajer.b@example.com", auth.RoleManajer, &teamB, nil, &admin.User.ID)

	empA1 := insertUser(t, pool, "Karyawan A1", "a1@example.com", auth.RoleKaryawan, &teamA, &managerA.User.ID, &admin.User.ID)
	empA2 := insertUser(t, pool, "Karyawan A2", "a2@example.com", auth.RoleKaryawan, &teamA, &managerA.User.ID, &admin.User.ID)
	empB1 := insertUser(t, pool, "Karyawan B1", "b1@example.com", auth.RoleKaryawan, &teamB, &managerB.User.ID, &admin.User.ID)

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
	location := jakartaLocation(t)
	// Jumat, 8 Januari 2027 pukul 10:00 WIB.
	fixedNow := time.Date(2027, time.January, 8, 10, 0, 0, 0, location)
	if fixedNow.Weekday() != time.Friday {
		t.Fatalf("fixedNow bukan hari Jumat: %s", fixedNow.Weekday())
	}
	service.now = func() time.Time { return fixedNow }

	return &testFixture{
		schema:     schema,
		service:    service,
		location:   location,
		fixedNow:   fixedNow,
		scheduleID: scheduleID,
		admin:      admin,
		managerA:   managerA,
		managerB:   managerB,
		empA1:      empA1,
		empA2:      empA2,
		empB1:      empB1,
		teamA:      teamA,
		teamB:      teamB,
	}
}

func nullableUUID(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func insertUser(
	t *testing.T,
	pool *pgxpool.Pool,
	name, email string,
	role auth.Role,
	teamID, managerID, createdBy *string,
) auth.Principal {
	t.Helper()

	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users (name, email, role, status, team_id, manager_id, created_by)
		 VALUES ($1, $2, $3, 'active', $4::uuid, $5::uuid, $6::uuid)
		 RETURNING id::text`,
		name, email, string(role), nullableUUID(teamID), nullableUUID(managerID), nullableUUID(createdBy),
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

func insertTeam(t *testing.T, pool *pgxpool.Pool, name, createdBy string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO teams (name, created_by) VALUES ($1, $2::uuid) RETURNING id::text`,
		name, createdBy,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert team %s: %v", name, err)
	}
	return id
}

func (f *testFixture) at(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, f.location)
}

func (f *testFixture) timeString(year int, month time.Month, day, hour, minute int) *string {
	value := f.at(year, month, day, hour, minute).Format(time.RFC3339)
	return &value
}

func stringPointer(value string) *string {
	return &value
}

func (f *testFixture) insertAttendance(
	t *testing.T,
	userID, workDate string,
	checkInAt time.Time,
	checkOutAt *time.Time,
	status string,
) string {
	t.Helper()

	var checkOutArg any
	if checkOutAt != nil {
		checkOutArg = *checkOutAt
	}

	var id string
	err := f.schema.Pool.QueryRow(
		context.Background(),
		`INSERT INTO attendances
			(user_id, work_date, check_in_at, check_out_at, status, source,
			 work_schedule_id, schedule_scope, scheduled_start, scheduled_end,
			 late_tolerance_minutes, timezone, has_correction)
		 VALUES
			($1::uuid, $2::date, $3, $4, $5, 'web',
			 $6::uuid, 'organization', '08:00', '17:00',
			 15, 'Asia/Jakarta', false)
		 RETURNING id::text`,
		userID, workDate, checkInAt, checkOutArg, status, f.scheduleID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert attendance %s: %v", workDate, err)
	}
	return id
}

func (f *testFixture) mustCreate(
	t *testing.T,
	actor auth.Principal,
	employeeID string,
	input RequestInput,
) CorrectionView {
	t.Helper()
	view, err := f.service.Create(context.Background(), actor, employeeID, input)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return view
}

type historyRow struct {
	Action  string
	ActorID string
	Changes string
}

func (f *testFixture) historyRows(t *testing.T, requestID string) []historyRow {
	t.Helper()
	rows, err := f.schema.Pool.Query(
		context.Background(),
		`SELECT action, actor_id::text, COALESCE(changes::text, '')
		 FROM correction_request_histories
		 WHERE correction_request_id = $1::uuid
		 ORDER BY id`,
		requestID,
	)
	if err != nil {
		t.Fatalf("query riwayat pengajuan: %v", err)
	}
	defer rows.Close()

	var result []historyRow
	for rows.Next() {
		var row historyRow
		if err := rows.Scan(&row.Action, &row.ActorID, &row.Changes); err != nil {
			t.Fatalf("scan riwayat pengajuan: %v", err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterasi riwayat pengajuan: %v", err)
	}
	return result
}

type auditRow struct {
	AttendanceID  string
	ActorID       string
	Action        string
	OldCheckInAt  *time.Time
	NewCheckInAt  *time.Time
	OldCheckOutAt *time.Time
	NewCheckOutAt *time.Time
	OldStatus     *string
	NewStatus     *string
	Reason        string
	RequestID     string
}

func (f *testFixture) auditRows(t *testing.T, requestID string) []auditRow {
	t.Helper()
	rows, err := f.schema.Pool.Query(
		context.Background(),
		`SELECT attendance_id::text, actor_id::text, action,
		        old_check_in_at, new_check_in_at, old_check_out_at, new_check_out_at,
		        old_status, new_status, reason, correction_request_id::text
		 FROM attendance_audit_logs
		 WHERE correction_request_id = $1::uuid
		 ORDER BY id`,
		requestID,
	)
	if err != nil {
		t.Fatalf("query audit absensi: %v", err)
	}
	defer rows.Close()

	var result []auditRow
	for rows.Next() {
		var row auditRow
		if err := rows.Scan(
			&row.AttendanceID, &row.ActorID, &row.Action,
			&row.OldCheckInAt, &row.NewCheckInAt, &row.OldCheckOutAt, &row.NewCheckOutAt,
			&row.OldStatus, &row.NewStatus, &row.Reason, &row.RequestID,
		); err != nil {
			t.Fatalf("scan audit absensi: %v", err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterasi audit absensi: %v", err)
	}
	return result
}
