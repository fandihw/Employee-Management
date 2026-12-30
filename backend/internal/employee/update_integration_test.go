package employee

import (
	"context"
	"errors"
	"testing"

	"employee-management/backend/internal/auth"
)

func sessionCounts(t *testing.T, f *testFixture, userID string) (active, revoked int) {
	t.Helper()
	err := f.schema.Pool.QueryRow(
		context.Background(),
		`SELECT
			count(*) FILTER (WHERE revoked_at IS NULL),
			count(*) FILTER (WHERE revoked_at IS NOT NULL)
		 FROM sessions WHERE user_id = $1::uuid`,
		userID,
	).Scan(&active, &revoked)
	if err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	return active, revoked
}

func TestServiceIntegrationUpdateAccountAndValidation(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	teamB, teamA := f.teamB, f.teamA
	managerA, managerB := f.managerA.User.ID, f.managerB.User.ID

	f.insertSession(t, f.empA1.User.ID)
	f.insertSession(t, f.empA1.User.ID)

	// Pindah tim + ganti atasan + ubah data dasar.
	updated, err := f.service.Update(ctx, f.admin, f.empA1.User.ID, Input{
		Name:         "  Karyawan A1 Baru  ",
		Email:        "  A1.BARU@Example.com ",
		Role:         "karyawan",
		Status:       "active",
		TeamID:       &teamB,
		ManagerID:    &managerB,
		EmployeeCode: strPtr("  EMP-A1-NEW  "),
		Position:     strPtr("  Senior Staff  "),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.ID != f.empA1.User.ID || updated.Name != "Karyawan A1 Baru" || updated.Email != "a1.baru@example.com" {
		t.Errorf("identitas setelah update tidak sesuai: %+v", updated)
	}
	if updated.Role != auth.RoleKaryawan || updated.Status != auth.StatusActive || updated.MustChangePassword {
		t.Errorf("role/status/must_change setelah update tidak sesuai: %+v", updated)
	}
	if updated.Team == nil || updated.Team.ID != teamB || updated.Team.Name != "Tim B" {
		t.Errorf("team setelah update tidak sesuai: %+v", updated.Team)
	}
	if updated.Manager == nil || updated.Manager.ID != managerB || updated.Manager.Name != "Manajer B" {
		t.Errorf("manager setelah update tidak sesuai: %+v", updated.Manager)
	}
	if updated.EmployeeCode == nil || *updated.EmployeeCode != "EMP-A1-NEW" || updated.Position == nil || *updated.Position != "Senior Staff" {
		t.Errorf("employee_code/position setelah update tidak sesuai: %+v", updated)
	}
	if active, revoked := sessionCounts(t, f, f.empA1.User.ID); active != 2 || revoked != 0 {
		t.Errorf("update status active tidak boleh mencabut sesi: active=%d revoked=%d", active, revoked)
	}

	// Email duplikat (case-insensitive).
	_, err = f.service.Update(ctx, f.admin, f.empA1.User.ID, Input{
		Name: "Karyawan A1 Baru", Email: "A2@EXAMPLE.COM", Role: "karyawan", Status: "active",
		TeamID: &teamB, ManagerID: &managerB, EmployeeCode: strPtr("EMP-A1-NEW"),
	})
	assertValidationFields(t, err, map[string]string{"email": "Email sudah digunakan"})

	// Kode karyawan duplikat.
	_, err = f.service.Update(ctx, f.admin, f.empA1.User.ID, Input{
		Name: "Karyawan A1 Baru", Email: "a1.baru@example.com", Role: "karyawan", Status: "active",
		TeamID: &teamB, ManagerID: &managerB, EmployeeCode: strPtr("EMP-A2"),
	})
	assertValidationFields(t, err, map[string]string{"employee_code": "Kode karyawan sudah digunakan"})

	// Atasan tidak boleh diri sendiri.
	_, err = f.service.Update(ctx, f.admin, f.empA1.User.ID, Input{
		Name: "Karyawan A1 Baru", Email: "a1.baru@example.com", Role: "karyawan", Status: "active",
		TeamID: &teamB, ManagerID: &f.empA1.User.ID, EmployeeCode: strPtr("EMP-A1-NEW"),
	})
	assertValidationFields(t, err, map[string]string{"manager_id": "Atasan tidak boleh diri sendiri"})

	// Role manajer wajib tim.
	_, err = f.service.Update(ctx, f.admin, f.empA1.User.ID, Input{
		Name: "Karyawan A1 Baru", Email: "a1.baru@example.com", Role: "manajer", Status: "active",
		TeamID: nil, ManagerID: nil, EmployeeCode: strPtr("EMP-A1-NEW"),
	})
	assertValidationFields(t, err, map[string]string{"team_id": "Tim wajib diisi untuk role manajer"})

	// Siklus atasan: Manajer C adalah bawahan Manajer A, maka Manajer A tidak boleh
	// menjadikan Manajer C sebagai atasannya.
	managerC := f.create(t, Input{
		Name: "Manajer C", Email: "manajer.c@example.com", Role: "manajer",
		TeamID: &teamA, ManagerID: &managerA,
	})
	_, err = f.service.Update(ctx, f.admin, f.managerA.User.ID, Input{
		Name: "Manajer A", Email: "manajer.a@example.com", Role: "manajer", Status: "active",
		TeamID: &teamA, ManagerID: &managerC.Employee.ID, EmployeeCode: strPtr("MGR-A"),
	})
	assertValidationFields(t, err, map[string]string{"manager_id": "Relasi atasan tidak boleh membentuk siklus"})

	// Promosi karyawan menjadi manajer pada tim yang sama dengan atasannya.
	promoted, err := f.service.Update(ctx, f.admin, f.empA1.User.ID, Input{
		Name: "Karyawan A1 Baru", Email: "a1.baru@example.com", Role: "manajer", Status: "active",
		TeamID: &teamB, ManagerID: &managerB, EmployeeCode: strPtr("EMP-A1-NEW"), Position: strPtr("Senior Staff"),
	})
	if err != nil {
		t.Fatalf("Update() promosi manajer error = %v", err)
	}
	if promoted.Role != auth.RoleManajer {
		t.Errorf("role setelah promosi = %q, want manajer", promoted.Role)
	}

	// Non-Admin/HR ditolak.
	_, err = f.service.Update(ctx, f.managerA, f.empA1.User.ID, Input{
		Name: "Karyawan A1 Baru", Email: "a1.baru@example.com", Role: "karyawan", Status: "active",
		TeamID: &teamB, ManagerID: &managerB, EmployeeCode: strPtr("EMP-A1-NEW"),
	})
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Update() oleh manajer error = %v, want ErrForbidden", err)
	}

	// ID tidak ditemukan.
	_, err = f.service.Update(ctx, f.admin, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", Input{
		Name: "Tidak Ada", Email: "tidak.ada@example.com", Role: "karyawan", Status: "active",
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Update() id tidak ada error = %v, want ErrNotFound", err)
	}
}

func TestServiceIntegrationUpdateAndDeactivateProtections(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	teamA, teamB := f.teamA, f.teamB
	managerA, managerB := f.managerA.User.ID, f.managerB.User.ID

	f.insertSession(t, f.empA1.User.ID)
	f.insertSession(t, f.empA1.User.ID)
	f.insertSession(t, f.empA2.User.ID)
	f.insertSession(t, f.admin2.User.ID)

	managerAInput := func() Input {
		return Input{
			Name: "Manajer A", Email: "manajer.a@example.com", Role: "manajer", Status: "active",
			TeamID: &teamA, EmployeeCode: strPtr("MGR-A"),
		}
	}

	// Manajer dengan bawahan tidak dapat dinonaktifkan/diubah role-nya.
	inactiveManager := managerAInput()
	inactiveManager.Status = "inactive"
	_, err := f.service.Update(ctx, f.admin, managerA, inactiveManager)
	assertValidationFields(t, err, map[string]string{"status": "masih memiliki bawahan"})

	demotedManager := managerAInput()
	demotedManager.Role = "karyawan"
	_, err = f.service.Update(ctx, f.admin, managerA, demotedManager)
	assertValidationFields(t, err, map[string]string{"role": "masih memiliki bawahan"})

	movedManager := managerAInput()
	movedManager.TeamID = &teamB
	_, err = f.service.Update(ctx, f.admin, managerA, movedManager)
	assertValidationFields(t, err, map[string]string{"team_id": "masih ada bawahan di tim lain"})

	renamedManager := managerAInput()
	renamedManager.Name = "Manajer A Diperbarui"
	renamed, err := f.service.Update(ctx, f.admin, managerA, renamedManager)
	if err != nil {
		t.Fatalf("Update() nama manajer error = %v", err)
	}
	if renamed.Name != "Manajer A Diperbarui" {
		t.Errorf("nama manajer tidak berubah: %q", renamed.Name)
	}

	// Perlindungan Admin/HR terhadap akun sendiri.
	adminInput := func() Input {
		return Input{
			Name: "Admin HR", Email: "admin@example.com", Role: "admin_hr", Status: "active",
			EmployeeCode: strPtr("ADM-001"),
		}
	}
	selfInactive := adminInput()
	selfInactive.Status = "inactive"
	_, err = f.service.Update(ctx, f.admin, f.admin.User.ID, selfInactive)
	assertValidationFields(t, err, map[string]string{"status": "Anda tidak dapat menonaktifkan akun sendiri"})

	selfDemote := adminInput()
	selfDemote.Role = "manajer"
	selfDemote.TeamID = &teamA
	_, err = f.service.Update(ctx, f.admin, f.admin.User.ID, selfDemote)
	assertValidationFields(t, err, map[string]string{"role": "Anda tidak dapat mengubah role akun sendiri"})

	updatedAdmin, err := f.service.Update(ctx, f.admin, f.admin.User.ID, Input{
		Name: "Admin HR Diperbarui", Email: "admin@example.com", Role: "admin_hr", Status: "active",
		EmployeeCode: strPtr("ADM-001"),
	})
	if err != nil {
		t.Fatalf("Update() nama admin sendiri error = %v", err)
	}
	if updatedAdmin.Name != "Admin HR Diperbarui" {
		t.Errorf("nama admin tidak berubah: %q", updatedAdmin.Name)
	}

	// Admin lain dapat dinonaktifkan; sesinya dicabut. Idempoten.
	deactivatedAdmin, err := f.service.Deactivate(ctx, f.admin, f.admin2.User.ID)
	if err != nil {
		t.Fatalf("Deactivate() admin kedua error = %v", err)
	}
	if deactivatedAdmin.Status != auth.StatusInactive {
		t.Errorf("status admin kedua = %q, want inactive", deactivatedAdmin.Status)
	}
	if active, revoked := sessionCounts(t, f, f.admin2.User.ID); active != 0 || revoked != 1 {
		t.Errorf("sesi admin kedua: active=%d revoked=%d, want 0 dan 1", active, revoked)
	}
	if _, err := f.service.Deactivate(ctx, f.admin, f.admin2.User.ID); err != nil {
		t.Errorf("Deactivate() kedua harus idempoten: %v", err)
	}
	if active, revoked := sessionCounts(t, f, f.admin2.User.ID); active != 0 || revoked != 1 {
		t.Errorf("sesi admin kedua setelah deactivate ulang: active=%d revoked=%d", active, revoked)
	}

	// Update status menjadi inactive via PUT mencabut sesi karyawan tersebut saja.
	empA1Inactive := Input{
		Name: "Karyawan A1", Email: "a1@example.com", Role: "karyawan", Status: "inactive",
		TeamID: &teamA, ManagerID: &managerA, EmployeeCode: strPtr("EMP-A1"),
	}
	updatedA1, err := f.service.Update(ctx, f.admin, f.empA1.User.ID, empA1Inactive)
	if err != nil {
		t.Fatalf("Update() nonaktifkan A1 error = %v", err)
	}
	if updatedA1.Status != auth.StatusInactive {
		t.Errorf("status A1 = %q, want inactive", updatedA1.Status)
	}
	if active, revoked := sessionCounts(t, f, f.empA1.User.ID); active != 0 || revoked != 2 {
		t.Errorf("sesi A1 setelah nonaktif: active=%d revoked=%d, want 0 dan 2", active, revoked)
	}
	if active, revoked := sessionCounts(t, f, f.empA2.User.ID); active != 1 || revoked != 0 {
		t.Errorf("sesi A2 tidak boleh ikut tercabut: active=%d revoked=%d", active, revoked)
	}

	// Aktivasi kembali via PUT; sesi lama tetap tercabut.
	empA1Inactive.Status = "active"
	reactivatedA1, err := f.service.Update(ctx, f.admin, f.empA1.User.ID, empA1Inactive)
	if err != nil {
		t.Fatalf("Update() aktifkan kembali A1 error = %v", err)
	}
	if reactivatedA1.Status != auth.StatusActive {
		t.Errorf("status A1 setelah aktivasi = %q, want active", reactivatedA1.Status)
	}
	if active, revoked := sessionCounts(t, f, f.empA1.User.ID); active != 0 || revoked != 2 {
		t.Errorf("sesi lama A1 harus tetap tercabut: active=%d revoked=%d", active, revoked)
	}

	// Deactivate A2 (tanpa bawahan) mencabut sesinya dan idempoten.
	deactivatedA2, err := f.service.Deactivate(ctx, f.admin, f.empA2.User.ID)
	if err != nil {
		t.Fatalf("Deactivate() A2 error = %v", err)
	}
	if deactivatedA2.Status != auth.StatusInactive {
		t.Errorf("status A2 = %q, want inactive", deactivatedA2.Status)
	}
	if active, revoked := sessionCounts(t, f, f.empA2.User.ID); active != 0 || revoked != 1 {
		t.Errorf("sesi A2 setelah nonaktif: active=%d revoked=%d, want 0 dan 1", active, revoked)
	}
	if _, err := f.service.Deactivate(ctx, f.admin, f.empA2.User.ID); err != nil {
		t.Errorf("Deactivate() A2 kedua harus idempoten: %v", err)
	}

	// Bawahan yang sudah inactive tetap dihitung: manajer belum bisa dinonaktifkan.
	if _, err := f.service.Deactivate(ctx, f.admin, managerA); err == nil {
		t.Fatal("Deactivate() manajer yang masih punya bawahan error = nil, want ValidationError")
	} else {
		assertValidationFields(t, err, map[string]string{"status": "masih memiliki bawahan"})
	}

	// Pindahkan kedua bawahan ke Manajer B / Tim B.
	if _, err := f.service.Update(ctx, f.admin, f.empA1.User.ID, Input{
		Name: "Karyawan A1", Email: "a1@example.com", Role: "karyawan", Status: "active",
		TeamID: &teamB, ManagerID: &managerB, EmployeeCode: strPtr("EMP-A1"),
	}); err != nil {
		t.Fatalf("Update() pindahkan A1 error = %v", err)
	}
	if _, err := f.service.Update(ctx, f.admin, f.empA2.User.ID, Input{
		Name: "Karyawan A2", Email: "a2@example.com", Role: "karyawan", Status: "inactive",
		TeamID: &teamB, ManagerID: &managerB, EmployeeCode: strPtr("EMP-A2"),
	}); err != nil {
		t.Fatalf("Update() pindahkan A2 error = %v", err)
	}

	// Setelah tidak ada bawahan, Manajer A dapat dinonaktifkan.
	deactivatedManager, err := f.service.Deactivate(ctx, f.admin, managerA)
	if err != nil {
		t.Fatalf("Deactivate() manajer tanpa bawahan error = %v", err)
	}
	if deactivatedManager.Status != auth.StatusInactive {
		t.Errorf("status manajer = %q, want inactive", deactivatedManager.Status)
	}

	// Admin tidak dapat menonaktifkan diri sendiri lewat endpoint deactivate.
	_, err = f.service.Deactivate(ctx, f.admin, f.admin.User.ID)
	assertValidationFields(t, err, map[string]string{"status": "Anda tidak dapat menonaktifkan akun sendiri"})

	// ID tidak ditemukan & non-Admin/HR.
	if _, err := f.service.Deactivate(ctx, f.admin, "dddddddd-dddd-4ddd-8ddd-dddddddddddd"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Deactivate() id tidak ada error = %v, want ErrNotFound", err)
	}
	if _, err := f.service.Deactivate(ctx, f.managerB, f.empA1.User.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("Deactivate() oleh manajer error = %v, want ErrForbidden", err)
	}
	if _, err := f.service.Update(ctx, f.managerB, f.empA1.User.ID, Input{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("Update() oleh manajer error = %v, want ErrForbidden", err)
	}
}
