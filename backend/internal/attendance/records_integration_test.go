package attendance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/testdb"
)

func insertRecordUser(
	t *testing.T,
	pool *pgxpool.Pool,
	name, email, role string,
	teamID, managerID *string,
) string {
	t.Helper()

	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users (name, email, role, status, team_id, manager_id, employee_code, position)
		 VALUES ($1, $2, $3, 'active', $4::uuid, $5::uuid, $6, $7)
		 RETURNING id::text`,
		name, email, role, nullableStringArg(teamID), nullableStringArg(managerID),
		"KODE-"+name, "Jabatan "+name,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert record user %s: %v", email, err)
	}
	return id
}

func insertRecordTeam(t *testing.T, pool *pgxpool.Pool, name string) string {
	t.Helper()

	var id string
	if err := pool.QueryRow(
		context.Background(),
		`INSERT INTO teams (name) VALUES ($1) RETURNING id::text`,
		name,
	).Scan(&id); err != nil {
		t.Fatalf("insert team %s: %v", name, err)
	}
	return id
}

func TestServiceIntegrationRecordsAndDetail(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	_, scheduleID := setupOrganizationSchedule(t, schema.Pool)

	teamEng := insertRecordTeam(t, schema.Pool, "Engineering")
	teamFin := insertRecordTeam(t, schema.Pool, "Finance")
	managerID := insertRecordUser(t, schema.Pool, "Manajer Eng", "manajer.eng@example.com", "manajer", &teamEng, nil)
	otherManagerID := insertRecordUser(t, schema.Pool, "Manajer Fin", "manajer.fin@example.com", "manajer", &teamFin, nil)
	staffID := insertRecordUser(t, schema.Pool, "Rohan Das", "rohan@example.com", "karyawan", &teamEng, &managerID)
	otherStaffID := insertRecordUser(t, schema.Pool, "Priya Nair", "priya@example.com", "karyawan", &teamFin, &otherManagerID)
	adminID := insertRecordUser(t, schema.Pool, "Admin HR", "admin.hr@example.com", "admin_hr", &teamFin, nil)

	location := jakartaLocation(t)

	checkOut := timeDate(location, 2026, 12, 29, 16, 30)
	engAttendance := insertHistoryAttendance(t, schema.Pool, staffID, scheduleID, "2026-12-29",
		timeDate(location, 2026, 12, 29, 8, 58), &checkOut, StatusTerlambat, true)
	otherAttendance := insertHistoryAttendance(t, schema.Pool, otherStaffID, scheduleID, "2026-12-29",
		timeDate(location, 2026, 12, 29, 8, 10), nil, StatusSudahCheckIn, false)
	managerAttendance := insertHistoryAttendance(t, schema.Pool, managerID, scheduleID, "2026-12-30",
		timeDate(location, 2026, 12, 30, 8, 5), nil, StatusSudahCheckIn, false)

	// Pengajuan koreksi menunggu untuk absensi staff Engineering.
	if _, err := schema.Pool.Exec(ctx,
		`INSERT INTO correction_requests (employee_id, attendance_id, work_date, problem_type, reason, created_by)
		 VALUES ($1::uuid, $2::uuid, '2026-12-29', 'lupa_check_out', 'Lupa check-out.', $1::uuid)`,
		staffID, engAttendance,
	); err != nil {
		t.Fatalf("insert correction request: %v", err)
	}

	service := newIntegrationService(t, schema.Pool)

	actorOf := func(id, role string, team *string) auth.Principal {
		return auth.Principal{User: auth.User{ID: id, Role: auth.Role(role), Status: auth.StatusActive, TeamID: team}}
	}
	admin := actorOf(adminID, string(auth.RoleAdminHR), nil)
	manager := actorOf(managerID, string(auth.RoleManajer), &teamEng)
	staff := actorOf(staffID, string(auth.RoleKaryawan), &teamEng)

	t.Run("Admin melihat semua catatan dengan urutan terbaru dan filter", func(t *testing.T) {
		view, err := service.Records(ctx, admin, RecordsFilter{Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("Records() error = %v", err)
		}
		if view.Pagination.TotalItems != 3 || len(view.Items) != 3 {
			t.Fatalf("total = %d, items = %d, want 3", view.Pagination.TotalItems, len(view.Items))
		}
		if view.Items[0].ID != managerAttendance || view.Items[1].ID != engAttendance || view.Items[2].ID != otherAttendance {
			t.Errorf("urutan tidak sesuai: %v", []string{view.Items[0].ID, view.Items[1].ID, view.Items[2].ID})
		}
		eng := view.Items[1]
		if !eng.PendingCorrection || !eng.HasCorrection || eng.Employee.TeamName == nil || *eng.Employee.TeamName != "Engineering" {
			t.Errorf("item Engineering tidak lengkap: %+v", eng)
		}

		filtered, err := service.Records(ctx, admin, RecordsFilter{Search: "rohan", Page: 1, PerPage: 10})
		if err != nil || len(filtered.Items) != 1 || filtered.Items[0].ID != engAttendance {
			t.Errorf("filter search gagal: err=%v items=%d", err, len(filtered.Items))
		}

		late, err := service.Records(ctx, admin, RecordsFilter{Status: StatusTerlambat, Page: 1, PerPage: 10})
		if err != nil || len(late.Items) != 1 || late.Items[0].ID != engAttendance {
			t.Errorf("filter status gagal: err=%v items=%d", err, len(late.Items))
		}

		corrected, err := service.Records(ctx, admin, RecordsFilter{Corrected: true, Page: 1, PerPage: 10})
		if err != nil || len(corrected.Items) != 1 || corrected.Items[0].ID != engAttendance {
			t.Errorf("filter corrected gagal: err=%v items=%d", err, len(corrected.Items))
		}

		byTeam, err := service.Records(ctx, admin, RecordsFilter{TeamID: teamFin, Page: 1, PerPage: 10})
		if err != nil || len(byTeam.Items) != 1 || byTeam.Items[0].ID != otherAttendance {
			t.Errorf("filter team gagal: err=%v items=%d", err, len(byTeam.Items))
		}

		byDate, err := service.Records(ctx, admin, RecordsFilter{From: "2026-12-30", To: "2026-12-30", Page: 1, PerPage: 10})
		if err != nil || len(byDate.Items) != 1 || byDate.Items[0].ID != managerAttendance {
			t.Errorf("filter tanggal gagal: err=%v items=%d", err, len(byDate.Items))
		}
	})

	t.Run("Manajer hanya melihat anggota tim yang dibimbingnya pada tim sama", func(t *testing.T) {
		view, err := service.Records(ctx, manager, RecordsFilter{Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("Records() error = %v", err)
		}
		if len(view.Items) != 1 || view.Items[0].ID != engAttendance {
			t.Fatalf("items manajer = %d, want 1 (absensi staf sendiri); ids=%v", len(view.Items), recordIDs(view.Items))
		}

		// Manajer tidak boleh mengintip tim lain walau mengirim team_id.
		cross, err := service.Records(ctx, manager, RecordsFilter{TeamID: teamFin, Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("Records() lintas tim error = %v", err)
		}
		if len(cross.Items) != 0 {
			t.Errorf("manajer melihat %d catatan tim lain, want 0", len(cross.Items))
		}
	})

	t.Run("Karyawan ditolak pada daftar records", func(t *testing.T) {
		if _, err := service.Records(ctx, staff, RecordsFilter{Page: 1, PerPage: 10}); !errors.Is(err, ErrForbidden) {
			t.Errorf("err = %v, want ErrForbidden", err)
		}
	})

	t.Run("Detail absensi dengan cakupan peran", func(t *testing.T) {
		// Admin boleh melihat detail siapa pun.
		detail, err := service.RecordDetail(ctx, admin, engAttendance)
		if err != nil {
			t.Fatalf("RecordDetail(admin) error = %v", err)
		}
		if detail.Schedule.LateAfter != "08:15" || detail.Schedule.ScheduledStart != "08:00" {
			t.Errorf("snapshot jadwal tidak sesuai: %+v", detail.Schedule)
		}
		if len(detail.Corrections) != 1 || detail.Corrections[0].Status != "menunggu" {
			t.Errorf("koreksi terkait tidak sesuai: %+v", detail.Corrections)
		}
		if detail.Employee.Team == nil || detail.Employee.Team.Name != "Engineering" {
			t.Errorf("tim karyawan tidak sesuai: %+v", detail.Employee.Team)
		}
		if detail.Employee.Manager == nil || detail.Employee.Manager.Name != "Manajer Eng" {
			t.Errorf("manajer karyawan tidak sesuai: %+v", detail.Employee.Manager)
		}

		// Manajer pembimbing boleh melihat detail anggota timnya.
		if _, err := service.RecordDetail(ctx, manager, engAttendance); err != nil {
			t.Errorf("RecordDetail(manajer pembimbing) error = %v", err)
		}
		// Setiap role boleh melihat detail catatan absensinya sendiri.
		if _, err := service.RecordDetail(ctx, manager, managerAttendance); err != nil {
			t.Errorf("RecordDetail(manajer, catatan sendiri) error = %v, want bisa", err)
		}
		// Manajer lain / atasan langsung karyawan lain tidak boleh.
		if _, err := service.RecordDetail(ctx, manager, otherAttendance); !errors.Is(err, errAttendanceNotFound) {
			t.Errorf("RecordDetail(manajer lain) err = %v, want not found", err)
		}
		// Karyawan hanya boleh melihat catatannya sendiri.
		if _, err := service.RecordDetail(ctx, staff, engAttendance); err != nil {
			t.Errorf("RecordDetail(pemilik) error = %v", err)
		}
		if _, err := service.RecordDetail(ctx, staff, otherAttendance); !errors.Is(err, errAttendanceNotFound) {
			t.Errorf("RecordDetail(karyawan lain) err = %v, want not found", err)
		}
		if _, err := service.RecordDetail(ctx, admin, "bukan-uuid"); !errors.Is(err, errAttendanceNotFound) {
			t.Errorf("RecordDetail(id tidak valid) err = %v, want not found", err)
		}
	})

	t.Run("Riwayat pribadi mendukung filter status", func(t *testing.T) {
		view, err := service.History(ctx, staffID, HistoryFilter{Status: StatusTerlambat, Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("History() error = %v", err)
		}
		if len(view.Items) != 1 || view.Items[0].ID != engAttendance {
			t.Errorf("riwayat filter status = %d item, want 1", len(view.Items))
		}
		if view.Filter.Status == nil || *view.Filter.Status != StatusTerlambat {
			t.Errorf("filter.status = %v, want terlambat", view.Filter.Status)
		}
	})
}

func timeDate(location *time.Location, year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, location)
}

func recordIDs(items []RecordItem) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}
