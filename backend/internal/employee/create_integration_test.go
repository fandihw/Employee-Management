package employee

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"employee-management/backend/internal/auth"
)

func assertValidationFields(t *testing.T, err error, want map[string]string) {
	t.Helper()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("error = %v, want *ValidationError", err)
	}
	if len(validationErr.Fields) != len(want) {
		t.Errorf("jumlah field error = %d, want %d; fields=%v", len(validationErr.Fields), len(want), validationErr.Fields)
	}
	for field, substring := range want {
		message, exists := validationErr.Fields[field]
		if !exists {
			t.Errorf("field error %q tidak ada; fields=%v", field, validationErr.Fields)
			continue
		}
		if substring != "" && !strings.Contains(message, substring) {
			t.Errorf("pesan field %q = %q, want mengandung %q", field, message, substring)
		}
	}
}

func TestServiceIntegrationCreateEmployee(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	teamA, teamB := f.teamA, f.teamB
	managerAID, managerBID := f.managerA.User.ID, f.managerB.User.ID

	result, err := f.service.Create(ctx, f.admin, Input{
		Name:         "  Budi Santoso  ",
		Email:        "  Budi.Santoso@Example.COM ",
		Role:         "karyawan",
		TeamID:       &teamA,
		ManagerID:    &managerAID,
		EmployeeCode: strPtr("  EMP-100  "),
		Position:     strPtr("  Staf  "),
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	view := result.Employee
	if view.ID == "" || view.Name != "Budi Santoso" || view.Email != "budi.santoso@example.com" {
		t.Errorf("identitas hasil create tidak sesuai: %+v", view)
	}
	if view.Role != auth.RoleKaryawan || view.Status != auth.StatusActive || !view.MustChangePassword {
		t.Errorf("role/status/must_change_password tidak sesuai: role=%q status=%q must=%v", view.Role, view.Status, view.MustChangePassword)
	}
	if view.EmployeeCode == nil || *view.EmployeeCode != "EMP-100" || view.Position == nil || *view.Position != "Staf" {
		t.Errorf("employee_code/position tidak sesuai: %+v", view)
	}
	if view.Team == nil || view.Team.ID != teamA || view.Team.Name != "Tim A" {
		t.Errorf("team tidak sesuai: %+v", view.Team)
	}
	if view.Manager == nil || view.Manager.ID != managerAID || view.Manager.Name != "Manajer A" || view.Manager.Email != "manajer.a@example.com" {
		t.Errorf("manager tidak sesuai: %+v", view.Manager)
	}
	if view.CreatedBy == nil || view.CreatedBy.ID != f.admin.User.ID || view.CreatedBy.Name != "Admin HR" || view.CreatedBy.Email != "admin@example.com" {
		t.Errorf("created_by tidak sesuai: %+v", view.CreatedBy)
	}
	if _, offset := view.CreatedAt.Zone(); offset != 7*3600 {
		t.Errorf("offset created_at = %d, want +07:00", offset)
	}

	// Kata sandi sementara memenuhi kebijakan, berbeda dari hash, dan tersimpan sebagai hash.
	if auth.ValidateNewPassword(result.TemporaryPassword) != "" {
		t.Errorf("temporary_password tidak memenuhi kebijakan: %q", result.TemporaryPassword)
	}
	var (
		passwordHash      string
		mustChange        bool
		createdBy, status string
		dbEmail           string
	)
	if err := f.schema.Pool.QueryRow(
		ctx,
		`SELECT password_hash, must_change_password, created_by::text, status, email
		 FROM users WHERE id = $1::uuid`,
		view.ID,
	).Scan(&passwordHash, &mustChange, &createdBy, &status, &dbEmail); err != nil {
		t.Fatalf("query user baru: %v", err)
	}
	if passwordHash == result.TemporaryPassword || passwordHash == "" {
		t.Error("password_hash tidak boleh sama dengan kata sandi sementara atau kosong")
	}
	matches, err := f.hasher.Verify(result.TemporaryPassword, passwordHash)
	if err != nil || !matches {
		t.Errorf("hash kata sandi sementara tidak cocok: matches=%v err=%v", matches, err)
	}
	if !mustChange || createdBy != f.admin.User.ID || status != "active" || dbEmail != "budi.santoso@example.com" {
		t.Errorf("data database tidak sesuai: must=%v created_by=%q status=%q email=%q", mustChange, createdBy, status, dbEmail)
	}

	// Respons publik tidak membawa kata sandi sementara atau hash.
	encoded, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), result.TemporaryPassword) || strings.Contains(string(encoded), "password_hash") || strings.Contains(string(encoded), passwordHash) {
		t.Errorf("EmployeeView membocorkan kredensial: %s", encoded)
	}

	authService, err := auth.NewService(auth.NewRepository(f.schema.Pool), f.hasher, time.Hour)
	if err != nil {
		t.Fatalf("auth.NewService() error = %v", err)
	}

	// Admin/HR dapat menetapkan kata sandi sementara sendiri; hash tersimpan
	// cocok dan kata sandi itu dapat dipakai login.
	chosenPassword := "RahasiaHR2026"
	chosenResult := f.create(t, Input{
		Name: "Karyawan Sandi Pilihan", Email: "sandi.pilihan@example.com", Role: "karyawan",
		TeamID: &teamA, ManagerID: &managerAID, TemporaryPassword: chosenPassword,
	})
	if chosenResult.TemporaryPassword != chosenPassword {
		t.Errorf("temporary_password = %q, want %q", chosenResult.TemporaryPassword, chosenPassword)
	}
	var chosenHash string
	if err := f.schema.Pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1::uuid`, chosenResult.Employee.ID).Scan(&chosenHash); err != nil {
		t.Fatalf("query hash karyawan sandi pilihan: %v", err)
	}
	if matches, err := f.hasher.Verify(chosenPassword, chosenHash); err != nil || !matches {
		t.Errorf("hash kata sandi pilihan tidak cocok: matches=%v err=%v", matches, err)
	}
	if _, err := authService.Login(ctx, "sandi.pilihan@example.com", chosenPassword); err != nil {
		t.Errorf("login dengan kata sandi pilihan error = %v", err)
	}

	// Akun dapat login dengan kata sandi sementara dan wajib mengganti kata sandi.
	login, err := authService.Login(ctx, "budi.santoso@example.com", result.TemporaryPassword)
	if err != nil {
		t.Fatalf("login dengan kata sandi sementara error = %v", err)
	}
	if !login.User.MustChangePassword || login.User.Role != auth.RoleKaryawan {
		t.Errorf("login user baru tidak sesuai: %+v", login.User)
	}

	// Manajer wajib tim; dengan tim dan atasan satu tim diperbolehkan.
	if _, err := f.service.Create(ctx, f.admin, Input{
		Name: "Manajer Tanpa Tim", Email: "manajer.tanpa.tim@example.com", Role: "manajer",
	}); err == nil {
		t.Fatal("Create(manajer tanpa tim) error = nil, want ValidationError")
	} else {
		assertValidationFields(t, err, map[string]string{"team_id": "wajib diisi untuk role manajer"})
	}
	managerResult := f.create(t, Input{
		Name: "Manajer Baru", Email: "manajer.baru@example.com", Role: "manajer",
		TeamID: &teamA, ManagerID: &managerAID,
	})
	if managerResult.Employee.Role != auth.RoleManajer || managerResult.Employee.Team == nil || managerResult.Employee.Team.ID != teamA {
		t.Errorf("manajer baru tidak sesuai: %+v", managerResult.Employee)
	}
	if managerResult.Employee.Manager == nil || managerResult.Employee.Manager.ID != managerAID {
		t.Errorf("atasan manajer baru tidak sesuai: %+v", managerResult.Employee.Manager)
	}

	// Admin/HR tambahan dapat dibuat tanpa tim/manajer.
	adminResult := f.create(t, Input{
		Name: "Admin HR Tiga", Email: "admin3@example.com", Role: "admin_hr",
	})
	if adminResult.Employee.Role != auth.RoleAdminHR || adminResult.Employee.Status != auth.StatusActive || adminResult.Employee.Team != nil || adminResult.Employee.Manager != nil {
		t.Errorf("admin baru tidak sesuai: %+v", adminResult.Employee)
	}
	if adminResult.TemporaryPassword == result.TemporaryPassword || adminResult.TemporaryPassword == managerResult.TemporaryPassword {
		t.Error("kata sandi sementara harus acak dan berbeda antar akun")
	}

	// Status awal inactive dapat dibuat; login ditolak sampai diaktifkan.
	inactiveResult := f.create(t, Input{
		Name: "Karyawan Nonaktif Baru", Email: "nonaktif.baru@example.com", Role: "karyawan",
		Status: "inactive", TeamID: &teamB, ManagerID: &managerBID,
	})
	if inactiveResult.Employee.Status != auth.StatusInactive || !inactiveResult.Employee.MustChangePassword {
		t.Errorf("akun inactive tidak sesuai: %+v", inactiveResult.Employee)
	}
	if _, err := authService.Login(ctx, "nonaktif.baru@example.com", inactiveResult.TemporaryPassword); !errors.Is(err, auth.ErrAccountInactive) {
		t.Errorf("login akun inactive error = %v, want ErrAccountInactive", err)
	}

	// Non-Admin/HR ditolak di service.
	if _, err := f.service.Create(ctx, f.managerA, Input{Name: "X", Email: "x@example.com", Role: "karyawan"}); !errors.Is(err, ErrForbidden) {
		t.Errorf("Create() oleh manajer error = %v, want ErrForbidden", err)
	}
}

func TestServiceIntegrationCreateValidationRules(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()
	teamA, teamB := f.teamA, f.teamB
	managerA := f.managerA.User.ID

	// Manajer inactive untuk menguji validasi atasan.
	inactiveManager := f.create(t, Input{
		Name: "Manajer Nonaktif", Email: "manajer.nonaktif@example.com", Role: "manajer",
		Status: "inactive", TeamID: &teamA,
	})

	valid := func() Input {
		return Input{
			Name: "Karyawan Uji", Email: "uji.valid@example.com", Role: "karyawan",
			TeamID: &teamA, ManagerID: &managerA,
		}
	}

	tests := []struct {
		name  string
		input Input
		want  map[string]string
	}{
		{
			name:  "semua field wajib kosong",
			input: Input{},
			want: map[string]string{
				"name": "Nama wajib diisi", "email": "Email wajib diisi", "role": "Role wajib diisi",
			},
		},
		{
			name:  "nama terlalu panjang",
			input: func() Input { in := valid(); in.Name = strings.Repeat("a", maxNameLength+1); return in }(),
			want:  map[string]string{"name": "maksimal 150"},
		},
		{
			name:  "email tidak valid",
			input: func() Input { in := valid(); in.Email = "bukan-email"; return in }(),
			want:  map[string]string{"email": "Format email tidak valid"},
		},
		{
			name:  "role tidak valid",
			input: func() Input { in := valid(); in.Role = "owner"; return in }(),
			want:  map[string]string{"role": "Role harus karyawan, manajer, atau admin_hr"},
		},
		{
			name:  "status tidak valid",
			input: func() Input { in := valid(); in.Status = "pending_activation"; return in }(),
			want:  map[string]string{"status": "Status harus active atau inactive"},
		},
		{
			name:  "format team_id tidak valid",
			input: func() Input { in := valid(); in.TeamID = strPtr("bukan-uuid"); return in }(),
			want:  map[string]string{"team_id": "Format team_id tidak valid"},
		},
		{
			name:  "format manager_id tidak valid",
			input: func() Input { in := valid(); in.ManagerID = strPtr("bukan-uuid"); return in }(),
			want:  map[string]string{"manager_id": "Format manager_id tidak valid"},
		},
		{
			name: "employee_code terlalu panjang",
			input: func() Input {
				in := valid()
				in.EmployeeCode = strPtr(strings.Repeat("a", maxEmployeeCodeLength+1))
				return in
			}(),
			want: map[string]string{"employee_code": "maksimal 50"},
		},
		{
			name:  "position terlalu panjang",
			input: func() Input { in := valid(); in.Position = strPtr(strings.Repeat("a", maxPositionLength+1)); return in }(),
			want:  map[string]string{"position": "maksimal 150"},
		},
		{
			name:  "manajer tanpa tim",
			input: Input{Name: "Manajer", Email: "manajer.uji@example.com", Role: "manajer"},
			want:  map[string]string{"team_id": "wajib diisi untuk role manajer"},
		},
		{
			name:  "email duplikat case-insensitive",
			input: func() Input { in := valid(); in.Email = "A1@EXAMPLE.COM"; return in }(),
			want:  map[string]string{"email": "Email sudah digunakan"},
		},
		{
			name:  "kode karyawan duplikat",
			input: func() Input { in := valid(); in.EmployeeCode = strPtr("emp-a1"); return in }(),
			want:  map[string]string{"employee_code": "Kode karyawan sudah digunakan"},
		},
		{
			name: "tim tidak ditemukan",
			input: func() Input {
				in := valid()
				in.TeamID = strPtr("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
				in.ManagerID = nil
				return in
			}(),
			want: map[string]string{"team_id": "Tim tidak ditemukan"},
		},
		{
			name:  "atasan tidak ditemukan",
			input: func() Input { in := valid(); in.ManagerID = strPtr("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"); return in }(),
			want:  map[string]string{"manager_id": "Atasan harus pengguna aktif dengan role manajer"},
		},
		{
			name:  "atasan bukan manajer",
			input: func() Input { in := valid(); in.ManagerID = &f.empA1.User.ID; return in }(),
			want:  map[string]string{"manager_id": "Atasan harus pengguna aktif dengan role manajer"},
		},
		{
			name:  "atasan nonaktif",
			input: func() Input { in := valid(); in.ManagerID = &inactiveManager.Employee.ID; return in }(),
			want:  map[string]string{"manager_id": "Atasan harus pengguna aktif dengan role manajer"},
		},
		{
			name:  "atasan beda tim",
			input: func() Input { in := valid(); in.TeamID = &teamB; return in }(),
			want:  map[string]string{"manager_id": "Atasan harus berada pada tim yang sama"},
		},
		{
			name:  "tanpa tim dengan atasan",
			input: func() Input { in := valid(); in.TeamID = nil; return in }(),
			want:  map[string]string{"manager_id": "Atasan harus berada pada tim yang sama"},
		},
		{
			name:  "kata sandi sementara terlalu pendek",
			input: func() Input { in := valid(); in.TemporaryPassword = "Ab1"; return in }(),
			want:  map[string]string{"temporary_password": "Kata sandi sementara minimal 8 karakter"},
		},
		{
			name:  "kata sandi sementara tanpa angka",
			input: func() Input { in := valid(); in.TemporaryPassword = "hanyahuruf"; return in }(),
			want:  map[string]string{"temporary_password": "harus mengandung minimal satu huruf dan satu angka"},
		},
		{
			name:  "kata sandi sementara tanpa huruf",
			input: func() Input { in := valid(); in.TemporaryPassword = "12345678"; return in }(),
			want:  map[string]string{"temporary_password": "harus mengandung minimal satu huruf dan satu angka"},
		},
		{
			name:  "kata sandi sementara terlalu panjang",
			input: func() Input { in := valid(); in.TemporaryPassword = strings.Repeat("a1", 65); return in }(),
			want:  map[string]string{"temporary_password": "maksimal 128 karakter"},
		},
	}

	before := countUsers(t, f, "")
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.service.Create(ctx, f.admin, tc.input)
			assertValidationFields(t, err, tc.want)
		})
	}
	if after := countUsers(t, f, ""); after != before {
		t.Errorf("input invalid tidak boleh menambah pengguna: before=%d after=%d", before, after)
	}

	// Validasi gabungan: beberapa field error sekaligus.
	_, err := f.service.Create(ctx, f.admin, Input{
		Name: "", Email: "bukan-email", Role: "owner", Status: "hapus",
		TeamID: strPtr("x"), ManagerID: strPtr("y"),
		EmployeeCode:      strPtr(strings.Repeat("k", 51)),
		Position:          strPtr(strings.Repeat("p", 151)),
		TemporaryPassword: "pendek",
	})
	assertValidationFields(t, err, map[string]string{
		"name": "wajib diisi", "email": "Format email", "role": "Role harus", "status": "Status harus",
		"team_id": "Format team_id", "manager_id": "Format manager_id",
		"employee_code": "maksimal 50", "position": "maksimal 150",
		"temporary_password": "Kata sandi sementara minimal 8 karakter",
	})

	// Tim yang sama, atasan valid, dan kode kosong untuk beberapa akun.
	first := f.create(t, Input{Name: "Valid Satu", Email: "valid.satu@example.com", Role: "karyawan", TeamID: &teamA, ManagerID: &managerA})
	second := f.create(t, Input{Name: "Valid Dua", Email: "valid.dua@example.com", Role: "karyawan", TeamID: &teamA, ManagerID: &managerA})
	if first.Employee.ID == second.Employee.ID || first.TemporaryPassword == second.TemporaryPassword {
		t.Error("dua akun valid harus memiliki ID dan kata sandi sementara berbeda")
	}
}

func countUsers(t *testing.T, f *testFixture, email string) int {
	t.Helper()
	var count int
	var err error
	if email == "" {
		err = f.schema.Pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&count)
	} else {
		err = f.schema.Pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE lower(email) = lower($1)`, email).Scan(&count)
	}
	if err != nil {
		t.Fatalf("count users: %v", err)
	}
	return count
}
