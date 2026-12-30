package team

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/testdb"
)

type teamFixture struct {
	pool    *pgxpool.Pool
	service *Service
	admin   auth.Principal
	manager auth.Principal
}

func newTeamFixture(t *testing.T) *teamFixture {
	t.Helper()
	schema := testdb.Setup(t, "team")
	pool := schema.Pool

	admin := insertFixtureUser(t, pool, "Admin HR", "admin@example.com", auth.RoleAdminHR, nil)
	var initialTeamID string
	if err := pool.QueryRow(
		context.Background(),
		`INSERT INTO teams (name, created_by) VALUES ('Tim Awal', $1::uuid) RETURNING id::text`,
		admin.User.ID,
	).Scan(&initialTeamID); err != nil {
		t.Fatalf("insert tim awal: %v", err)
	}
	manager := insertFixtureUser(t, pool, "Manajer", "manajer@example.com", auth.RoleManajer, &initialTeamID)

	service, err := NewService(NewRepository(pool))
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return &teamFixture{pool: pool, service: service, admin: admin, manager: manager}
}

func insertFixtureUser(
	t *testing.T,
	pool *pgxpool.Pool,
	name, email string,
	role auth.Role,
	teamID *string,
) auth.Principal {
	t.Helper()
	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users (name, email, role, status, team_id)
		 VALUES ($1, $2, $3, 'active', $4::uuid)
		 RETURNING id::text`,
		name, email, string(role), nullableString(teamID),
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert fixture user %s: %v", email, err)
	}
	return auth.Principal{
		User: auth.User{
			ID:     id,
			Name:   name,
			Email:  email,
			Role:   role,
			Status: auth.StatusActive,
			TeamID: teamID,
		},
	}
}

func strPtr(value string) *string { return &value }

func TestServiceIntegrationTeamCRUD(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()

	// Hanya Admin/HR.
	if _, err := f.service.Create(ctx, f.manager, Input{Name: "Tim Ditolak"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Create manager error = %v, want ErrForbidden", err)
	}

	// Validasi input.
	_, err := f.service.Create(ctx, f.admin, Input{Name: "  ", Description: strPtr(strings.Repeat("x", 1001))})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("Create invalid error = %v, want ValidationError", err)
	}
	if validation.Fields["name"] == "" || validation.Fields["description"] == "" {
		t.Errorf("fields validasi tidak lengkap: %+v", validation.Fields)
	}

	// Create berhasil + created_by + member_count + offset zona waktu.
	created, err := f.service.Create(ctx, f.admin, Input{
		Name:        "  Tim Baru  ",
		Description: strPtr("  Deskripsi tim  "),
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Name != "Tim Baru" || created.Description == nil || *created.Description != "Deskripsi tim" {
		t.Errorf("data tim tidak dinormalisasi: %+v", created)
	}
	if created.CreatedBy == nil || created.CreatedBy.ID != f.admin.User.ID {
		t.Errorf("created_by = %+v", created.CreatedBy)
	}
	if created.MemberCount != 0 {
		t.Errorf("member_count = %d, want 0", created.MemberCount)
	}
	if _, offset := created.CreatedAt.Zone(); offset != 7*3600 {
		t.Errorf("offset created_at = %d, want +07:00", offset)
	}

	// Duplikat nama case-insensitive.
	_, err = f.service.Create(ctx, f.admin, Input{Name: "tim baru"})
	if !errors.As(err, &validation) || validation.Fields["name"] == "" {
		t.Fatalf("Create duplikat error = %v, want ValidationError name", err)
	}

	// Tim kedua untuk list/search/pagination.
	second, err := f.service.Create(ctx, f.admin, Input{Name: "Tim Lain", Description: strPtr("Operasional lapangan")})
	if err != nil {
		t.Fatalf("Create kedua error = %v", err)
	}
	list, err := f.service.List(ctx, f.admin, ListFilter{Search: "operasional", Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != second.ID || list.Filter.Search == nil || *list.Filter.Search != "operasional" {
		t.Errorf("List hasil tidak sesuai: %+v", list)
	}

	// Update dan get.
	updated, err := f.service.Update(ctx, f.admin, created.ID, Input{Name: "Tim Diperbarui", Description: nil})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Name != "Tim Diperbarui" || updated.Description != nil {
		t.Errorf("hasil update = %+v", updated)
	}
	if _, err := f.service.Update(ctx, f.admin, created.ID, Input{Name: "tim lain"}); !errors.As(err, &validation) || validation.Fields["name"] == "" {
		t.Fatalf("Update duplikat error = %v, want ValidationError", err)
	}
	if _, err := f.service.Get(ctx, f.admin, "11111111-1111-4111-8111-111111111111"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get tidak ada error = %v, want ErrNotFound", err)
	}

	// Tim dengan anggota tidak dapat dihapus; member_count terhitung.
	if _, err := f.pool.Exec(
		ctx,
		`UPDATE users SET team_id = $1::uuid WHERE id = $2::uuid`,
		created.ID, f.manager.User.ID,
	); err != nil {
		t.Fatal(err)
	}
	withMember, err := f.service.Get(ctx, f.admin, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if withMember.MemberCount != 1 {
		t.Errorf("member_count = %d, want 1", withMember.MemberCount)
	}
	if _, err := f.service.Delete(ctx, f.admin, created.ID); !errors.Is(err, ErrTeamInUse) {
		t.Fatalf("Delete tim beranggota error = %v, want ErrTeamInUse", err)
	}

	// Tim kosong dapat dihapus.
	if deleted, err := f.service.Delete(ctx, f.admin, second.ID); err != nil || !deleted.Deleted || deleted.ID != second.ID {
		t.Fatalf("Delete tim kosong = %+v, err = %v", deleted, err)
	}
	if _, err := f.service.Get(ctx, f.admin, second.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get setelah delete error = %v, want ErrNotFound", err)
	}
	if _, err := f.service.Delete(ctx, f.admin, second.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete kedua error = %v, want ErrNotFound", err)
	}

	// Pastikan updated_at bertahan sebagai timestamp valid.
	if updated.UpdatedAt.Before(updated.CreatedAt.Add(-time.Second)) {
		t.Errorf("updated_at %v lebih awal dari created_at %v", updated.UpdatedAt, updated.CreatedAt)
	}
}

func TestServiceIntegrationTeamMembers(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	if f.manager.User.TeamID == nil {
		t.Fatal("fixture manager harus punya tim")
	}
	teamID := *f.manager.User.TeamID

	member1 := insertFixtureUser(t, f.pool, "Anggota Satu", "satu@example.com", auth.RoleKaryawan, &teamID)
	member2 := insertFixtureUser(t, f.pool, "Anggota Dua", "dua@example.com", auth.RoleKaryawan, &teamID)
	notSubordinate := insertFixtureUser(t, f.pool, "Bukan Bawahan", "bukan@example.com", auth.RoleKaryawan, &teamID)
	for _, memberID := range []string{member1.User.ID, member2.User.ID} {
		if _, err := f.pool.Exec(
			ctx,
			`UPDATE users SET manager_id = $1::uuid WHERE id = $2::uuid`,
			f.manager.User.ID, memberID,
		); err != nil {
			t.Fatal(err)
		}
	}
	_ = notSubordinate

	// Role selain Manajer ditolak.
	if _, err := f.service.ListMembers(ctx, f.admin, ListFilter{Page: 1, PerPage: 10}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ListMembers admin error = %v, want ErrForbidden", err)
	}

	view, err := f.service.ListMembers(ctx, f.manager, ListFilter{Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("ListMembers() error = %v", err)
	}
	if len(view.Items) != 2 || view.Pagination.TotalItems != 2 {
		t.Fatalf("anggota tim = %d total=%d, want 2: %+v", len(view.Items), view.Pagination.TotalItems, view.Items)
	}
	if view.Items[0].Name != "Anggota Dua" || view.Items[1].Name != "Anggota Satu" {
		t.Errorf("urutan anggota = %q, %q", view.Items[0].Name, view.Items[1].Name)
	}
	if view.Items[0].Team == nil || view.Items[0].Team.ID != teamID {
		t.Errorf("team anggota = %+v", view.Items[0].Team)
	}
	if _, offset := view.Items[0].CreatedAt.Zone(); offset != 7*3600 {
		t.Errorf("offset created_at = %d, want +07:00", offset)
	}

	filtered, err := f.service.ListMembers(ctx, f.manager, ListFilter{Search: "satu", Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Items) != 1 || filtered.Items[0].ID != member1.User.ID || filtered.Filter.Search == nil || *filtered.Filter.Search != "satu" {
		t.Errorf("filter anggota = %+v", filtered)
	}

	// Manajer tanpa tim mengembalikan daftar kosong.
	noTeamManager := insertFixtureUser(t, f.pool, "Manajer Tanpa Tim", "tanpateam@example.com", auth.RoleKaryawan, nil)
	noTeamManager.User.Role = auth.RoleManajer
	empty, err := f.service.ListMembers(ctx, noTeamManager, ListFilter{Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Items) != 0 || empty.Pagination.TotalItems != 0 {
		t.Errorf("manajer tanpa tim harus kosong: %+v", empty)
	}
}
