package employee

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/testdb"
)

type testFixture struct {
	schema  *testdb.Schema
	service *Service
	hasher  *auth.Hasher

	admin    auth.Principal
	admin2   auth.Principal
	managerA auth.Principal
	managerB auth.Principal
	empA1    auth.Principal
	empA2    auth.Principal
	empB1    auth.Principal

	teamA string
	teamB string
}

func strPtr(value string) *string {
	return &value
}

func uuidArg(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func newTestFixture(t *testing.T) *testFixture {
	t.Helper()
	schema := testdb.Setup(t, "employee")
	pool := schema.Pool

	admin := insertFixtureUser(t, pool, "Admin HR", "admin@example.com", auth.RoleAdminHR, auth.StatusActive, nil, nil, nil, strPtr("ADM-001"))
	teamA := insertFixtureTeam(t, pool, "Tim A", admin.User.ID)
	teamB := insertFixtureTeam(t, pool, "Tim B", admin.User.ID)

	admin2 := insertFixtureUser(t, pool, "Admin HR Dua", "admin2@example.com", auth.RoleAdminHR, auth.StatusActive, nil, nil, &admin.User.ID, strPtr("ADM-002"))

	managerA := insertFixtureUser(t, pool, "Manajer A", "manajer.a@example.com", auth.RoleManajer, auth.StatusActive, &teamA, nil, &admin.User.ID, strPtr("MGR-A"))
	managerB := insertFixtureUser(t, pool, "Manajer B", "manajer.b@example.com", auth.RoleManajer, auth.StatusActive, &teamB, nil, &admin.User.ID, strPtr("MGR-B"))

	empA1 := insertFixtureUser(t, pool, "Karyawan A1", "a1@example.com", auth.RoleKaryawan, auth.StatusActive, &teamA, &managerA.User.ID, &admin.User.ID, strPtr("EMP-A1"))
	empA2 := insertFixtureUser(t, pool, "Karyawan A2", "a2@example.com", auth.RoleKaryawan, auth.StatusActive, &teamA, &managerA.User.ID, &admin.User.ID, strPtr("EMP-A2"))
	empB1 := insertFixtureUser(t, pool, "Karyawan B1", "b1@example.com", auth.RoleKaryawan, auth.StatusActive, &teamB, &managerB.User.ID, &admin.User.ID, strPtr("EMP-B1"))

	hasher := auth.NewHasher()
	service, err := NewService(NewRepository(pool), hasher)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	return &testFixture{
		schema:   schema,
		service:  service,
		hasher:   hasher,
		admin:    admin,
		admin2:   admin2,
		managerA: managerA,
		managerB: managerB,
		empA1:    empA1,
		empA2:    empA2,
		empB1:    empB1,
		teamA:    teamA,
		teamB:    teamB,
	}
}

func insertFixtureUser(
	t *testing.T,
	pool *pgxpool.Pool,
	name, email string,
	role auth.Role,
	status auth.UserStatus,
	teamID, managerID, createdBy, employeeCode *string,
) auth.Principal {
	t.Helper()

	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users
			(name, email, role, status, team_id, manager_id, created_by, employee_code)
		 VALUES ($1, $2, $3, $4, $5::uuid, $6::uuid, $7::uuid, $8)
		 RETURNING id::text`,
		name, email, string(role), string(status),
		uuidArg(teamID), uuidArg(managerID), uuidArg(createdBy), employeeCode,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert fixture user %s: %v", email, err)
	}

	return auth.Principal{
		User: auth.User{
			ID:           id,
			Name:         name,
			Email:        email,
			Role:         role,
			Status:       status,
			EmployeeCode: employeeCode,
			TeamID:       teamID,
			ManagerID:    managerID,
		},
		SessionID: "session-" + email,
	}
}

func insertFixtureTeam(t *testing.T, pool *pgxpool.Pool, name, createdBy string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(
		context.Background(),
		`INSERT INTO teams (name, created_by) VALUES ($1, $2::uuid) RETURNING id::text`,
		name, createdBy,
	).Scan(&id); err != nil {
		t.Fatalf("insert fixture team %s: %v", name, err)
	}
	return id
}

func (f *testFixture) create(t *testing.T, input Input) CreateResult {
	t.Helper()
	result, err := f.service.Create(context.Background(), f.admin, input)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return result
}

func (f *testFixture) insertSession(t *testing.T, userID string) string {
	t.Helper()

	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("nonce sesi: %v", err)
	}
	sum := sha256.Sum256(append([]byte(userID), nonce...))

	var id string
	err := f.schema.Pool.QueryRow(
		context.Background(),
		`INSERT INTO sessions (user_id, token_hash, expires_at)
		 VALUES ($1::uuid, $2, now() + interval '1 hour')
		 RETURNING id::text`,
		userID, hex.EncodeToString(sum[:]),
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert session: %v", err)
	}
	return id
}
