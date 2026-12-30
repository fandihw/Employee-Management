package correction

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"employee-management/backend/internal/auth"
)

func TestServiceIntegrationCreateScopeAndList(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	svc := f.service

	// R1: Karyawan A1 membuat pengajuan pribadi lupa check-in.
	r1 := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:           "2026-12-28",
		ProblemType:        ProblemForgotCheckIn,
		ProposedCheckInAt:  f.timeString(2026, time.December, 28, 8, 0),
		ProposedCheckOutAt: f.timeString(2026, time.December, 28, 17, 0),
		Reason:             "  Lupa check-in  ",
	})
	if r1.Status != StatusPending || r1.Employee.ID != f.empA1.User.ID || r1.Employee.Role != auth.RoleKaryawan {
		t.Errorf("pengajuan baru tidak sesuai: %+v", r1)
	}
	if r1.Employee.TeamID == nil || *r1.Employee.TeamID != f.teamA {
		t.Errorf("team_id employee = %v, want %s", r1.Employee.TeamID, f.teamA)
	}
	if r1.CreatedBy.ID != f.empA1.User.ID || r1.CreatedBy.Role != auth.RoleKaryawan {
		t.Errorf("created_by tidak sesuai: %+v", r1.CreatedBy)
	}
	if r1.Reason != "Lupa check-in" {
		t.Errorf("reason = %q, want sudah di-trim", r1.Reason)
	}
	if r1.ProposedCheckInAt == nil || r1.ProposedCheckInAt.Format(time.RFC3339) != "2026-12-28T08:00:00+07:00" {
		t.Errorf("proposed_check_in_at = %v", r1.ProposedCheckInAt)
	}
	if r1.ProposedCheckOutAt == nil || r1.ProposedCheckOutAt.Format(time.RFC3339) != "2026-12-28T17:00:00+07:00" {
		t.Errorf("proposed_check_out_at = %v", r1.ProposedCheckOutAt)
	}
	if r1.ReviewedBy != nil || r1.DecisionNote != nil || r1.DecidedAt != nil || r1.CurrentAttendance != nil {
		t.Errorf("pengajuan menunggu tidak boleh punya data keputusan/absensi: %+v", r1)
	}
	if _, offset := r1.CreatedAt.Zone(); offset != 7*3600 {
		t.Errorf("offset created_at = %d, want +07:00", offset)
	}

	histories := f.historyRows(t, r1.ID)
	if len(histories) != 1 || histories[0].Action != "created" || histories[0].ActorID != f.empA1.User.ID {
		t.Errorf("riwayat created tidak sesuai: %+v", histories)
	}
	if !strings.Contains(histories[0].Changes, `"lupa_check_in"`) || !strings.Contains(histories[0].Changes, `"2026-12-28"`) {
		t.Errorf("changes created tidak memuat data pengajuan: %s", histories[0].Changes)
	}

	// Duplikat menunggu untuk employee + tanggal + jenis yang sama ditolak.
	_, err := svc.Create(ctx, f.empA1, "", RequestInput{
		WorkDate:          "2026-12-28",
		ProblemType:       ProblemForgotCheckIn,
		ProposedCheckInAt: f.timeString(2026, time.December, 28, 8, 5),
		Reason:            "Pengajuan kedua",
	})
	if !errors.Is(err, ErrDuplicatePending) {
		t.Fatalf("Create() duplikat error = %v, want ErrDuplicatePending", err)
	}

	// Pengajuan lain untuk scope dan filter.
	r2 := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:    "2026-12-29",
		ProblemType: ProblemOther,
		Reason:      "Koreksi keterangan",
	})
	r3 := f.mustCreate(t, f.empA2, "", RequestInput{
		WorkDate:    "2026-12-29",
		ProblemType: ProblemOther,
		Reason:      "Koreksi keterangan A2",
	})
	r4 := f.mustCreate(t, f.managerA, f.empA2.User.ID, RequestInput{
		WorkDate:    "2026-12-30",
		ProblemType: ProblemOther,
		Reason:      "Diajukan manajer untuk A2",
	})
	if r4.CreatedBy.ID != f.managerA.User.ID || r4.Employee.ID != f.empA2.User.ID {
		t.Errorf("pengajuan atas nama anggota tim tidak sesuai: created_by=%+v employee=%+v", r4.CreatedBy, r4.Employee)
	}
	r5 := f.mustCreate(t, f.empB1, "", RequestInput{
		WorkDate:    "2026-12-29",
		ProblemType: ProblemOther,
		Reason:      "Koreksi keterangan B1",
	})
	r6 := f.mustCreate(t, f.managerA, "", RequestInput{
		WorkDate:    "2026-12-31",
		ProblemType: ProblemOther,
		Reason:      "Pengajuan pribadi manajer",
	})
	if r6.CreatedBy.ID != f.managerA.User.ID || r6.Employee.ID != f.managerA.User.ID {
		t.Errorf("pengajuan pribadi manajer tidak sesuai: %+v", r6)
	}

	validOther := RequestInput{WorkDate: "2026-12-28", ProblemType: ProblemOther, Reason: "Tidak boleh"}

	// Pembatasan pembuatan atas nama orang lain.
	for _, tc := range []struct {
		name       string
		actor      auth.Principal
		employeeID string
	}{
		{name: "karyawan untuk karyawan lain", actor: f.empA1, employeeID: f.empA2.User.ID},
		{name: "admin untuk karyawan", actor: f.admin, employeeID: f.empA1.User.ID},
		{name: "manajer A untuk tim B", actor: f.managerA, employeeID: f.empB1.User.ID},
		{name: "manajer B untuk tim A", actor: f.managerB, employeeID: f.empA1.User.ID},
		{name: "manajer untuk id tidak dikenal", actor: f.managerA, employeeID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"},
	} {
		t.Run("forbidden create "+tc.name, func(t *testing.T) {
			if _, err := svc.Create(ctx, tc.actor, tc.employeeID, validOther); !errors.Is(err, ErrForbidden) {
				t.Errorf("Create() error = %v, want ErrForbidden", err)
			}
		})
	}

	var validationErr *ValidationError
	if _, err := svc.Create(ctx, f.empA1, "bukan-uuid", validOther); !errors.As(err, &validationErr) || validationErr.Fields["employee_id"] == "" {
		t.Errorf("Create() employee_id invalid error = %v, want ValidationError employee_id", err)
	}

	// Detail hanya untuk pemilik / manajer pembimbing / Admin HR.
	for _, tc := range []struct {
		name  string
		actor auth.Principal
		id    string
	}{
		{name: "karyawan melihat milik orang lain", actor: f.empA1, id: r3.ID},
		{name: "manajer A melihat tim B", actor: f.managerA, id: r5.ID},
		{name: "manajer B melihat tim A", actor: f.managerB, id: r1.ID},
		{name: "id tidak ada", actor: f.admin, id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"},
	} {
		if _, err := svc.Get(ctx, tc.actor, tc.id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%s) error = %v, want ErrNotFound", tc.name, err)
		}
	}
	if _, err := svc.Get(ctx, f.managerA, r3.ID); err != nil {
		t.Errorf("manajer A harus bisa melihat pengajuan anggota tim: %v", err)
	}
	if _, err := svc.Get(ctx, f.admin, r5.ID); err != nil {
		t.Errorf("Admin HR harus bisa melihat semua pengajuan: %v", err)
	}

	list := func(actor auth.Principal, filter ListFilter) ListView {
		t.Helper()
		if filter.Page == 0 {
			filter.Page = 1
		}
		if filter.PerPage == 0 {
			filter.PerPage = 10
		}
		view, err := svc.List(ctx, actor, filter)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		return view
	}
	idSet := func(view ListView) map[string]struct{} {
		set := make(map[string]struct{}, len(view.Items))
		for _, item := range view.Items {
			set[item.ID] = struct{}{}
		}
		return set
	}
	requireSet := func(name string, view ListView, wantTotal int, wantIDs ...string) {
		t.Helper()
		if view.Pagination.TotalItems != int64(wantTotal) {
			t.Errorf("%s: total_items = %d, want %d", name, view.Pagination.TotalItems, wantTotal)
		}
		set := idSet(view)
		if len(set) != len(wantIDs) {
			t.Errorf("%s: jumlah item = %d, want %d; ids=%v", name, len(view.Items), len(wantIDs), set)
		}
		for _, id := range wantIDs {
			if _, ok := set[id]; !ok {
				t.Errorf("%s: id %s tidak ditemukan dalam hasil", name, id)
			}
		}
	}

	// Visibilitas daftar per role.
	adminList := list(f.admin, ListFilter{})
	requireSet("admin", adminList, 6, r1.ID, r2.ID, r3.ID, r4.ID, r5.ID, r6.ID)
	for i := 1; i < len(adminList.Items); i++ {
		if adminList.Items[i].CreatedAt.After(adminList.Items[i-1].CreatedAt) {
			t.Errorf("daftar harus terbaru dulu: item %d lebih baru dari item %d", i, i-1)
		}
	}
	requireSet("manager A", list(f.managerA, ListFilter{}), 5, r1.ID, r2.ID, r3.ID, r4.ID, r6.ID)
	requireSet("manager B", list(f.managerB, ListFilter{}), 1, r5.ID)
	requireSet("karyawan A1", list(f.empA1, ListFilter{}), 2, r1.ID, r2.ID)
	requireSet("karyawan A2", list(f.empA2, ListFilter{}), 2, r3.ID, r4.ID)
	requireSet("karyawan B1", list(f.empB1, ListFilter{}), 1, r5.ID)

	// Filter employee_id selalu diiris dengan scope role.
	requireSet("manager A filter A2", list(f.managerA, ListFilter{EmployeeID: f.empA2.User.ID, Page: 1, PerPage: 10}), 2, r3.ID, r4.ID)
	requireSet("manager B filter A2", list(f.managerB, ListFilter{EmployeeID: f.empA2.User.ID, Page: 1, PerPage: 10}), 0)
	requireSet("karyawan A1 filter A2", list(f.empA1, ListFilter{EmployeeID: f.empA2.User.ID, Page: 1, PerPage: 10}), 0)
	adminA2 := list(f.admin, ListFilter{EmployeeID: f.empA2.User.ID, Page: 1, PerPage: 10})
	requireSet("admin filter A2", adminA2, 2, r3.ID, r4.ID)
	if adminA2.Filter.EmployeeID == nil || *adminA2.Filter.EmployeeID != f.empA2.User.ID || adminA2.Filter.Status != nil {
		t.Errorf("filter echo tidak sesuai: %+v", adminA2.Filter)
	}

	// Pagination: 6 data, per_page 2.
	page1 := list(f.admin, ListFilter{Page: 1, PerPage: 2})
	if len(page1.Items) != 2 || page1.Pagination != (expectedPagination(1, 2, 6, 3, false, true)) {
		t.Errorf("page 1 tidak sesuai: len=%d pagination=%+v", len(page1.Items), page1.Pagination)
	}
	page2 := list(f.admin, ListFilter{Page: 2, PerPage: 2})
	if len(page2.Items) != 2 || page2.Pagination != (expectedPagination(2, 2, 6, 3, true, true)) {
		t.Errorf("page 2 tidak sesuai: len=%d pagination=%+v", len(page2.Items), page2.Pagination)
	}
	page3 := list(f.admin, ListFilter{Page: 3, PerPage: 2})
	if len(page3.Items) != 2 || page3.Pagination != (expectedPagination(3, 2, 6, 3, true, false)) {
		t.Errorf("page 3 tidak sesuai: len=%d pagination=%+v", len(page3.Items), page3.Pagination)
	}
	page4 := list(f.admin, ListFilter{Page: 4, PerPage: 2})
	if page4.Items == nil || len(page4.Items) != 0 || page4.Pagination != (expectedPagination(4, 2, 6, 3, true, false)) {
		t.Errorf("page 4 di luar jangkauan tidak sesuai: items=%#v pagination=%+v", page4.Items, page4.Pagination)
	}

	// Setujui R2 (lainnya tanpa absensi) agar filter status dapat diuji.
	approved, err := svc.Decide(ctx, f.admin, r2.ID, DecisionInput{Decision: DecisionApprove})
	if err != nil {
		t.Fatalf("Decide(approve R2) error = %v", err)
	}
	if approved.Status != StatusApproved || approved.ReviewedBy == nil || approved.ReviewedBy.ID != f.admin.User.ID || approved.DecidedAt == nil {
		t.Errorf("hasil approve R2 tidak sesuai: %+v", approved)
	}

	approvedList := list(f.admin, ListFilter{Status: StatusApproved, Page: 1, PerPage: 10})
	requireSet("admin status disetujui", approvedList, 1, r2.ID)
	if approvedList.Filter.Status == nil || *approvedList.Filter.Status != StatusApproved {
		t.Errorf("filter status echo tidak sesuai: %+v", approvedList.Filter)
	}
	requireSet("admin status menunggu", list(f.admin, ListFilter{Status: StatusPending, Page: 1, PerPage: 10}), 5, r1.ID, r3.ID, r4.ID, r5.ID, r6.ID)
	requireSet("manager A status disetujui", list(f.managerA, ListFilter{Status: StatusApproved, Page: 1, PerPage: 10}), 1, r2.ID)

	// Service menolak filter pagination yang tidak valid (handler sudah memvalidasi).
	if _, err := svc.List(ctx, f.admin, ListFilter{Page: 0, PerPage: 10}); err == nil {
		t.Error("List() page 0 error = nil, want error")
	}
	if _, err := svc.List(ctx, f.admin, ListFilter{Page: 1, PerPage: 101}); err == nil {
		t.Error("List() per_page 101 error = nil, want error")
	}
}
