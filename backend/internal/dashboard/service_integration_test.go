package dashboard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/testdb"
)

type fixture struct {
	pool    *pgxpool.Pool
	service *Service

	admin    auth.Principal
	managerA auth.Principal
	managerB auth.Principal
	empA1    auth.Principal
	empA2    auth.Principal
	empA3    auth.Principal
	empB1    auth.Principal

	teamA string
	teamB string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	schema := testdb.Setup(t, "dashboard")
	pool := schema.Pool
	ctx := context.Background()

	admin := insertUser(t, pool, "Admin HR", "admin@example.com", auth.RoleAdminHR, nil, nil, auth.StatusActive)
	teamA := insertTeam(t, pool, "Tim A", admin.User.ID)
	teamB := insertTeam(t, pool, "Tim B", admin.User.ID)
	managerA := insertUser(t, pool, "Manajer A", "manajer.a@example.com", auth.RoleManajer, &teamA, nil, auth.StatusActive)
	managerB := insertUser(t, pool, "Manajer B", "manajer.b@example.com", auth.RoleManajer, &teamB, nil, auth.StatusActive)
	empA1 := insertUser(t, pool, "Karyawan A1", "a1@example.com", auth.RoleKaryawan, &teamA, &managerA.User.ID, auth.StatusActive)
	empA2 := insertUser(t, pool, "Karyawan A2", "a2@example.com", auth.RoleKaryawan, &teamA, &managerA.User.ID, auth.StatusActive)
	empA3 := insertUser(t, pool, "Karyawan Nonaktif", "nonaktif@example.com", auth.RoleKaryawan, &teamA, &managerA.User.ID, auth.StatusInactive)
	empB1 := insertUser(t, pool, "Karyawan B1", "b1@example.com", auth.RoleKaryawan, &teamB, &managerB.User.ID, auth.StatusActive)

	var scheduleID string
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO work_schedules
			(scope, work_start, work_end, late_tolerance_minutes, work_days,
			 timezone, effective_from, created_by)
		 VALUES ('organization', '08:00', '17:00', 15, ARRAY[1,2,3,4,5]::smallint[],
		         'Asia/Jakarta', '2026-01-01', $1::uuid)
		 RETURNING id::text`,
		admin.User.ID,
	).Scan(&scheduleID); err != nil {
		t.Fatal(err)
	}

	location, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	insertAttendance := func(userID, status string, hour, minute int) {
		if _, err := pool.Exec(
			ctx,
			`INSERT INTO attendances
				(user_id, work_date, check_in_at, status, source, work_schedule_id,
				 schedule_scope, scheduled_start, scheduled_end, late_tolerance_minutes, timezone)
			 VALUES ($1::uuid, '2026-12-29', $2, $3, 'web', $4::uuid,
			         'organization', '08:00', '17:00', 15, 'Asia/Jakarta')`,
			userID, time.Date(2026, 12, 29, hour, minute, 0, 0, location), status, scheduleID,
		); err != nil {
			t.Fatal(err)
		}
	}
	insertAttendance(empA1.User.ID, attendance.StatusSudahCheckIn, 8, 0)
	insertAttendance(empA2.User.ID, attendance.StatusTerlambat, 8, 30)
	insertAttendance(empB1.User.ID, attendance.StatusSudahCheckIn, 8, 5)

	service, err := NewService(NewRepository(pool))
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time {
		return time.Date(2026, 12, 29, 9, 0, 0, 0, location)
	}

	return &fixture{
		pool: pool, service: service,
		admin: admin, managerA: managerA, managerB: managerB,
		empA1: empA1, empA2: empA2, empA3: empA3, empB1: empB1,
		teamA: teamA, teamB: teamB,
	}
}

func insertUser(
	t *testing.T, pool *pgxpool.Pool,
	name, email string, role auth.Role, teamID, managerID *string, status auth.UserStatus,
) auth.Principal {
	t.Helper()
	var id string
	if err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users (name, email, role, status, team_id, manager_id)
		 VALUES ($1, $2, $3, $4, $5::uuid, $6::uuid) RETURNING id::text`,
		name, email, string(role), string(status), nullable(teamID), nullable(managerID),
	).Scan(&id); err != nil {
		t.Fatalf("insert user %s: %v", email, err)
	}
	return auth.Principal{
		User: auth.User{
			ID: id, Name: name, Email: email, Role: role, Status: status,
			TeamID: teamID, ManagerID: managerID,
		},
		SessionID: "session-" + email,
	}
}

func insertTeam(t *testing.T, pool *pgxpool.Pool, name, createdBy string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(
		context.Background(),
		`INSERT INTO teams (name, created_by) VALUES ($1, $2::uuid) RETURNING id::text`,
		name, createdBy,
	).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func nullable(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func TestServiceIntegrationDashboard(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	// Karyawan tidak boleh mengakses dashboard.
	if _, err := f.service.Get(ctx, f.empA1, Filter{Page: 1, PerPage: 10}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("karyawan dashboard error = %v, want ErrForbidden", err)
	}

	// Admin/HR: agregat seluruh karyawan aktif (6), terlambat subset sudah_check_in.
	org, err := f.service.Get(ctx, f.admin, Filter{Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("Get admin error = %v", err)
	}
	if org.Scope != ScopeOrganization || org.Team != nil || org.Date != "2026-12-29" || org.Timezone != "Asia/Jakarta" {
		t.Errorf("metadata admin = %+v", org)
	}
	if org.Summary.Total != 6 || org.Summary.SudahCheckIn != 3 || org.Summary.Terlambat != 1 || org.Summary.BelumCheckIn != 3 {
		t.Errorf("summary admin = %+v", org.Summary)
	}
	if len(org.Items) != 6 || org.Pagination.TotalItems != 6 {
		t.Errorf("items admin = %d total=%d", len(org.Items), org.Pagination.TotalItems)
	}
	if org.Items[0].Employee.Name != "Admin HR" {
		t.Errorf("urutan nama tidak sesuai: %s", org.Items[0].Employee.Name)
	}
	if org.Filter.Date != "2026-12-29" || org.Filter.Status != nil || org.Filter.Search != nil {
		t.Errorf("filter view admin = %+v", org.Filter)
	}

	// Manajer: hanya anggota tim langsung yang aktif (2), bukan dirinya/admin/tim lain.
	team, err := f.service.Get(ctx, f.managerA, Filter{Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("Get manager error = %v", err)
	}
	if team.Scope != ScopeTeam || team.Team == nil || team.Team.ID != f.teamA || team.Team.Name != "Tim A" {
		t.Errorf("metadata manajer = %+v", team)
	}
	if team.Summary.Total != 2 || team.Summary.SudahCheckIn != 2 || team.Summary.Terlambat != 1 || team.Summary.BelumCheckIn != 0 {
		t.Errorf("summary manajer = %+v", team.Summary)
	}
	if len(team.Items) != 2 || team.Items[0].Employee.ID != f.empA1.User.ID || team.Items[1].Employee.ID != f.empA2.User.ID {
		t.Fatalf("items manajer tidak sesuai: %+v", team.Items)
	}
	if team.Items[0].CheckInAt == nil || team.Items[0].CheckInAt.Format(time.RFC3339) != "2026-12-29T08:00:00+07:00" {
		t.Errorf("check_in_at item = %v", team.Items[0].CheckInAt)
	}
	if team.Items[1].Status != StatusTerlambat {
		t.Errorf("status item A2 = %q, want terlambat", team.Items[1].Status)
	}

	// Filter status: sudah_check_in mencakup terlambat; terlambat hanya yang terlambat.
	filtered, err := f.service.Get(ctx, f.managerA, Filter{Status: StatusSudahCheckIn, Page: 1, PerPage: 10})
	if err != nil || len(filtered.Items) != 2 || filtered.Summary.Total != 2 {
		t.Errorf("filter sudah_check_in = %+v err=%v", filtered, err)
	}
	late, err := f.service.Get(ctx, f.managerA, Filter{Status: StatusTerlambat, Page: 1, PerPage: 10})
	if err != nil || len(late.Items) != 1 || late.Items[0].Employee.ID != f.empA2.User.ID {
		t.Errorf("filter terlambat = %+v err=%v", late, err)
	}
	if late.Summary.Terlambat != 1 || late.Summary.SudahCheckIn != 2 {
		t.Errorf("summary tidak boleh berubah karena filter status: %+v", late.Summary)
	}
	empty, err := f.service.Get(ctx, f.managerA, Filter{Status: StatusBelumCheckIn, Page: 1, PerPage: 10})
	if err != nil || len(empty.Items) != 0 || empty.Pagination.TotalItems != 0 {
		t.Errorf("filter belum_check_in manajer = %+v err=%v", empty, err)
	}
	search, err := f.service.Get(ctx, f.managerA, Filter{Search: "a1", Page: 1, PerPage: 10})
	if err != nil || len(search.Items) != 1 || search.Items[0].Employee.ID != f.empA1.User.ID || search.Filter.Search == nil || *search.Filter.Search != "a1" {
		t.Errorf("search dashboard = %+v err=%v", search, err)
	}

	// Tanggal historis tanpa absensi: semua belum check-in; status no record.
	history, err := f.service.Get(ctx, f.admin, Filter{Date: "2026-12-28", Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if history.Summary.Total != 6 || history.Summary.SudahCheckIn != 0 || history.Summary.BelumCheckIn != 6 {
		t.Errorf("summary historis = %+v", history.Summary)
	}
	if history.Items[0].Status != StatusBelumCheckIn || history.Items[0].AttendanceID != nil || history.Items[0].CheckInAt != nil {
		t.Errorf("item historis = %+v", history.Items[0])
	}

	// Pagination di luar jangkauan.
	page, err := f.service.Get(ctx, f.managerA, Filter{Page: 2, PerPage: 1})
	if err != nil || len(page.Items) != 1 || page.Pagination.TotalPages != 2 || !page.Pagination.HasPrevious || page.Pagination.HasNext {
		t.Errorf("pagination = %+v err=%v", page.Pagination, err)
	}
}
