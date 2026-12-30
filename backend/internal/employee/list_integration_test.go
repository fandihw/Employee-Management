package employee

import (
	"context"
	"errors"
	"testing"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

func TestServiceIntegrationListAndGet(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	teamB, managerB := f.teamB, f.managerB.User.ID

	inactive := f.create(t, Input{
		Name: "Karyawan Nonaktif", Email: "nonaktif@example.com", Role: "karyawan",
		Status: "inactive", TeamID: &teamB, ManagerID: &managerB,
		EmployeeCode: strPtr("EMP-900"),
	})

	list := func(filter ListFilter) ListView {
		t.Helper()
		if filter.Page == 0 {
			filter.Page = 1
		}
		if filter.PerPage == 0 {
			filter.PerPage = 10
		}
		view, err := f.service.List(ctx, f.admin, filter)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		return view
	}
	requireIDs := func(name string, view ListView, wantTotal int, ids ...string) {
		t.Helper()
		if view.Pagination.TotalItems != int64(wantTotal) {
			t.Errorf("%s: total_items = %d, want %d", name, view.Pagination.TotalItems, wantTotal)
		}
		set := make(map[string]struct{}, len(view.Items))
		for _, item := range view.Items {
			set[item.ID] = struct{}{}
		}
		if len(set) != len(ids) {
			t.Errorf("%s: jumlah item = %d, want %d", name, len(view.Items), len(ids))
		}
		for _, id := range ids {
			if _, ok := set[id]; !ok {
				t.Errorf("%s: id %s tidak ditemukan", name, id)
			}
		}
	}

	// Daftar default: semua akun, urut nama ASC.
	all := list(ListFilter{})
	wantOrder := []string{
		"Admin HR", "Admin HR Dua", "Karyawan A1", "Karyawan A2",
		"Karyawan B1", "Karyawan Nonaktif", "Manajer A", "Manajer B",
	}
	if all.Pagination != (attendance.Pagination{Page: 1, PerPage: 10, TotalItems: 8, TotalPages: 1}) {
		t.Errorf("pagination default = %+v", all.Pagination)
	}
	if len(all.Items) != len(wantOrder) {
		t.Fatalf("jumlah item default = %d, want %d", len(all.Items), len(wantOrder))
	}
	for i, wantName := range wantOrder {
		if all.Items[i].Name != wantName {
			t.Errorf("items[%d].Name = %q, want %q (urut nama ASC)", i, all.Items[i].Name, wantName)
		}
	}
	if all.Filter.Search != nil || all.Filter.Role != nil || all.Filter.Status != nil || all.Filter.TeamID != nil || all.Filter.ManagerID != nil {
		t.Errorf("filter default harus null: %+v", all.Filter)
	}

	// Bentuk EmployeeView lengkap.
	var a1 EmployeeView
	for _, item := range all.Items {
		if item.ID == f.empA1.User.ID {
			a1 = item
		}
	}
	if a1.ID == "" {
		t.Fatal("Karyawan A1 tidak ditemukan pada daftar")
	}
	if a1.Email != "a1@example.com" || a1.Role != auth.RoleKaryawan || a1.Status != auth.StatusActive || a1.MustChangePassword {
		t.Errorf("data A1 tidak sesuai: %+v", a1)
	}
	if a1.EmployeeCode == nil || *a1.EmployeeCode != "EMP-A1" {
		t.Errorf("employee_code A1 = %v", a1.EmployeeCode)
	}
	if a1.Team == nil || a1.Team.ID != f.teamA || a1.Team.Name != "Tim A" {
		t.Errorf("team A1 tidak sesuai: %+v", a1.Team)
	}
	if a1.Manager == nil || a1.Manager.ID != f.managerA.User.ID || a1.Manager.Name != "Manajer A" || a1.Manager.Email != "manajer.a@example.com" {
		t.Errorf("manager A1 tidak sesuai: %+v", a1.Manager)
	}
	if a1.CreatedBy == nil || a1.CreatedBy.ID != f.admin.User.ID || a1.CreatedBy.Name != "Admin HR" {
		t.Errorf("created_by A1 tidak sesuai: %+v", a1.CreatedBy)
	}
	if _, offset := a1.CreatedAt.Zone(); offset != 7*3600 {
		t.Errorf("offset created_at A1 = %d, want +07:00", offset)
	}
	// Akun seed/fixture admin dibuat tanpa created_by.
	var adminView EmployeeView
	for _, item := range all.Items {
		if item.ID == f.admin.User.ID {
			adminView = item
		}
	}
	if adminView.CreatedBy != nil || adminView.Team != nil || adminView.Manager != nil {
		t.Errorf("admin tanpa created_by/team/manager: %+v", adminView)
	}

	// Filter satu per satu.
	requireIDs("search a1@", list(ListFilter{Search: "a1@"}), 1, f.empA1.User.ID)
	requireIDs("search KARYAWAN case-insensitive", list(ListFilter{Search: "KARYAWAN"}), 4,
		f.empA1.User.ID, f.empA2.User.ID, f.empB1.User.ID, inactive.Employee.ID)
	requireIDs("search kode karyawan", list(ListFilter{Search: "emp-900"}), 1, inactive.Employee.ID)
	requireIDs("role manajer", list(ListFilter{Role: "manajer"}), 2, f.managerA.User.ID, f.managerB.User.ID)
	requireIDs("role admin_hr", list(ListFilter{Role: "admin_hr"}), 2, f.admin.User.ID, f.admin2.User.ID)
	requireIDs("status inactive", list(ListFilter{Status: "inactive"}), 1, inactive.Employee.ID)
	requireIDs("status active", list(ListFilter{Status: "active"}), 7,
		f.admin.User.ID, f.admin2.User.ID, f.managerA.User.ID, f.managerB.User.ID,
		f.empA1.User.ID, f.empA2.User.ID, f.empB1.User.ID)
	requireIDs("team B", list(ListFilter{TeamID: f.teamB}), 3,
		f.managerB.User.ID, f.empB1.User.ID, inactive.Employee.ID)
	requireIDs("manager A", list(ListFilter{ManagerID: f.managerA.User.ID}), 2, f.empA1.User.ID, f.empA2.User.ID)
	requireIDs("search + team", list(ListFilter{Search: "karyawan", TeamID: f.teamA}), 2, f.empA1.User.ID, f.empA2.User.ID)
	requireIDs("kombinasi role+status+team", list(ListFilter{Role: "karyawan", Status: "active", TeamID: f.teamB}), 1, f.empB1.User.ID)

	combined := list(ListFilter{
		Search: "karyawan", Role: "karyawan", Status: "active",
		TeamID: f.teamA, ManagerID: f.managerA.User.ID,
	})
	requireIDs("kombinasi semua filter", combined, 2, f.empA1.User.ID, f.empA2.User.ID)
	if combined.Filter.Search == nil || *combined.Filter.Search != "karyawan" ||
		combined.Filter.Role == nil || *combined.Filter.Role != "karyawan" ||
		combined.Filter.Status == nil || *combined.Filter.Status != "active" ||
		combined.Filter.TeamID == nil || *combined.Filter.TeamID != f.teamA ||
		combined.Filter.ManagerID == nil || *combined.Filter.ManagerID != f.managerA.User.ID {
		t.Errorf("filter echo tidak sesuai: %+v", combined.Filter)
	}

	// Pagination: 8 data, per_page 3.
	page1 := list(ListFilter{Page: 1, PerPage: 3})
	if len(page1.Items) != 3 || page1.Pagination != (attendance.Pagination{Page: 1, PerPage: 3, TotalItems: 8, TotalPages: 3, HasNext: true}) {
		t.Errorf("page 1 tidak sesuai: len=%d pagination=%+v", len(page1.Items), page1.Pagination)
	}
	page3 := list(ListFilter{Page: 3, PerPage: 3})
	if len(page3.Items) != 2 || page3.Pagination != (attendance.Pagination{Page: 3, PerPage: 3, TotalItems: 8, TotalPages: 3, HasPrevious: true}) {
		t.Errorf("page 3 tidak sesuai: len=%d pagination=%+v", len(page3.Items), page3.Pagination)
	}
	page4 := list(ListFilter{Page: 4, PerPage: 3})
	if page4.Items == nil || len(page4.Items) != 0 || page4.Pagination != (attendance.Pagination{Page: 4, PerPage: 3, TotalItems: 8, TotalPages: 3, HasPrevious: true}) {
		t.Errorf("page 4 di luar jangkauan tidak sesuai: items=%#v pagination=%+v", page4.Items, page4.Pagination)
	}

	// Get detail.
	detail, err := f.service.Get(ctx, f.admin, f.empA1.User.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if detail.ID != f.empA1.User.ID || detail.Name != "Karyawan A1" {
		t.Errorf("detail tidak sesuai: %+v", detail)
	}
	if _, err := f.service.Get(ctx, f.admin, "cccccccc-cccc-4ccc-8ccc-cccccccccccc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() id tidak ada error = %v, want ErrNotFound", err)
	}

	// Hanya Admin/HR.
	if _, err := f.service.List(ctx, f.managerA, ListFilter{Page: 1, PerPage: 10}); !errors.Is(err, ErrForbidden) {
		t.Errorf("List() oleh manajer error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.Get(ctx, f.empA1, f.empA1.User.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("Get() oleh karyawan error = %v, want ErrForbidden", err)
	}

	// Service menolak pagination tidak valid.
	if _, err := f.service.List(ctx, f.admin, ListFilter{Page: 0, PerPage: 10}); err == nil {
		t.Error("List() page 0 error = nil, want error")
	}
	if _, err := f.service.List(ctx, f.admin, ListFilter{Page: 1, PerPage: 101}); err == nil {
		t.Error("List() per_page 101 error = nil, want error")
	}
}
