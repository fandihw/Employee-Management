package schedule

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/response"
)

const (
	testToken      = "abababababababababababababababababababababababababababababababab"
	testAdminID    = "11111111-1111-4111-8111-111111111111"
	testEmployeeID = "22222222-2222-4222-8222-222222222222"
)

type stubAuthUseCase struct {
	principal auth.Principal
}

func (s *stubAuthUseCase) Login(context.Context, string, string) (auth.LoginResult, error) {
	return auth.LoginResult{}, nil
}
func (s *stubAuthUseCase) Profile(context.Context, string) (auth.Profile, error) {
	return auth.Profile{}, nil
}
func (s *stubAuthUseCase) Authenticate(context.Context, string) (auth.Principal, error) {
	return s.principal, nil
}
func (s *stubAuthUseCase) Logout(context.Context, string) error { return nil }
func (s *stubAuthUseCase) ChangePassword(context.Context, string, string, string, string) error {
	return nil
}

type fakeUseCase struct {
	getOrgFn    func(context.Context, auth.Principal) (OrganizationView, error)
	updateOrgFn func(context.Context, auth.Principal, OrganizationInput) (OrganizationView, error)
	getIndFn    func(context.Context, auth.Principal, string) (IndividualView, error)
	putIndFn    func(context.Context, auth.Principal, string, ScheduleInput) (IndividualView, error)
	delIndFn    func(context.Context, auth.Principal, string) (IndividualView, error)
	listIndFn   func(context.Context, auth.Principal) (IndividualListView, error)
	auditFn     func(context.Context, auth.Principal, AuditLogFilter) (AuditLogListView, error)

	calls     int
	lastID    string
	lastOrg   OrganizationInput
	lastInd   ScheduleInput
	lastActor auth.Principal
}

func (f *fakeUseCase) GetOrganization(ctx context.Context, actor auth.Principal) (OrganizationView, error) {
	f.calls++
	f.lastActor = actor
	if f.getOrgFn != nil {
		return f.getOrgFn(ctx, actor)
	}
	return OrganizationView{}, nil
}
func (f *fakeUseCase) UpdateOrganization(ctx context.Context, actor auth.Principal, input OrganizationInput) (OrganizationView, error) {
	f.calls++
	f.lastActor = actor
	f.lastOrg = input
	if f.updateOrgFn != nil {
		return f.updateOrgFn(ctx, actor, input)
	}
	return OrganizationView{}, nil
}
func (f *fakeUseCase) GetIndividual(ctx context.Context, actor auth.Principal, employeeID string) (IndividualView, error) {
	f.calls++
	f.lastActor = actor
	f.lastID = employeeID
	if f.getIndFn != nil {
		return f.getIndFn(ctx, actor, employeeID)
	}
	return IndividualView{}, nil
}
func (f *fakeUseCase) PutIndividual(ctx context.Context, actor auth.Principal, employeeID string, input ScheduleInput) (IndividualView, error) {
	f.calls++
	f.lastActor = actor
	f.lastID = employeeID
	f.lastInd = input
	if f.putIndFn != nil {
		return f.putIndFn(ctx, actor, employeeID, input)
	}
	return IndividualView{}, nil
}
func (f *fakeUseCase) DeleteIndividual(ctx context.Context, actor auth.Principal, employeeID string) (IndividualView, error) {
	f.calls++
	f.lastActor = actor
	f.lastID = employeeID
	if f.delIndFn != nil {
		return f.delIndFn(ctx, actor, employeeID)
	}
	return IndividualView{}, nil
}

func (f *fakeUseCase) ListIndividual(ctx context.Context, actor auth.Principal) (IndividualListView, error) {
	f.lastActor = actor
	if f.listIndFn != nil {
		return f.listIndFn(ctx, actor)
	}
	return IndividualListView{}, nil
}

func (f *fakeUseCase) AuditLogs(ctx context.Context, actor auth.Principal, filter AuditLogFilter) (AuditLogListView, error) {
	f.lastActor = actor
	if f.auditFn != nil {
		return f.auditFn(ctx, actor, filter)
	}
	return AuditLogListView{}, nil
}

func testPrincipal(role auth.Role, mustChange bool) auth.Principal {
	return auth.Principal{
		User: auth.User{
			ID:                 testAdminID,
			Name:               "Pengguna Uji",
			Email:              "user@example.com",
			Role:               role,
			Status:             auth.StatusActive,
			MustChangePassword: mustChange,
		},
		SessionID: "session-uji",
		ExpiresAt: time.Date(2027, 1, 9, 8, 0, 0, 0, time.UTC),
	}
}

func setupRouter(service UseCase, principal auth.Principal) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authHandler := auth.NewHandler(&stubAuthUseCase{principal: principal}, logger)
	handler := NewHandler(service, logger)
	router := gin.New()
	api := router.Group("/api/v1")
	handler.RegisterRoutes(api, authHandler)
	return router
}

func perform(router *gin.Engine, method, path, body string, token bool) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token {
		request.Header.Set("Authorization", "Bearer "+testToken)
	}
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestHandlerGatesAndRoles(t *testing.T) {
	service := &fakeUseCase{}
	admin := testPrincipal(auth.RoleAdminHR, false)
	manager := testPrincipal(auth.RoleManajer, false)

	// Tanpa token.
	router := setupRouter(service, admin)
	recorder := perform(router, http.MethodGet, "/api/v1/work-schedules/organization", "", false)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa token status = %d, want 401", recorder.Code)
	}

	// Password sementara.
	router = setupRouter(service, testPrincipal(auth.RoleAdminHR, true))
	recorder = perform(router, http.MethodGet, "/api/v1/work-schedules/organization", "", true)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "PASSWORD_CHANGE_REQUIRED") {
		t.Fatalf("password sementara status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	// Organisasi hanya Admin/HR.
	for _, role := range []auth.Role{auth.RoleKaryawan, auth.RoleManajer} {
		router = setupRouter(service, testPrincipal(role, false))
		recorder = perform(router, http.MethodGet, "/api/v1/work-schedules/organization", "", true)
		if recorder.Code != http.StatusForbidden || service.calls != 0 {
			t.Fatalf("role %s org status = %d calls=%d", role, recorder.Code, service.calls)
		}
	}

	// Individual hanya Manajer.
	for _, role := range []auth.Role{auth.RoleKaryawan, auth.RoleAdminHR} {
		router = setupRouter(service, testPrincipal(role, false))
		recorder = perform(router, http.MethodGet, "/api/v1/work-schedules/individual/"+testEmployeeID, "", true)
		if recorder.Code != http.StatusForbidden || service.calls != 0 {
			t.Fatalf("role %s individual status = %d calls=%d", role, recorder.Code, service.calls)
		}
	}

	// Manajer tidak boleh PutOrganization (403).
	router = setupRouter(service, manager)
	recorder = perform(router, http.MethodPut, "/api/v1/work-schedules/organization", `{}`, true)
	if recorder.Code != http.StatusForbidden || service.calls != 0 {
		t.Fatalf("manajer update org status = %d calls=%d", recorder.Code, service.calls)
	}
}

func TestHandlerOrganizationValidationAndErrors(t *testing.T) {
	service := &fakeUseCase{}
	router := setupRouter(service, testPrincipal(auth.RoleAdminHR, false))

	// Body rusak / field asing / tipe salah.
	for _, body := range []string{`{`, `{"work_start":"08:00","unknown":1}`, `{"late_tolerance_minutes":"lima"}`} {
		recorder := perform(router, http.MethodPut, "/api/v1/work-schedules/organization", body, true)
		if recorder.Code != http.StatusBadRequest || service.calls != 0 {
			t.Errorf("body %q status = %d calls=%d", body, recorder.Code, service.calls)
		}
	}

	// Service ValidationError → 422.
	service.updateOrgFn = func(context.Context, auth.Principal, OrganizationInput) (OrganizationView, error) {
		return OrganizationView{}, &ValidationError{Fields: map[string]string{"work_start": "wajib"}}
	}
	recorder := perform(router, http.MethodPut, "/api/v1/work-schedules/organization",
		`{"work_start":"","work_end":"17:00","late_tolerance_minutes":15,"work_days":[1],"timezone":"Asia/Jakarta"}`, true)
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), `"work_start"`) {
		t.Fatalf("validation status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	// Error mapping.
	cases := []struct {
		err  error
		code string
		http int
	}{
		{ErrScheduleNotConfigured, response.CodeScheduleNotConfigured, http.StatusConflict},
		{ErrForbidden, response.CodeForbidden, http.StatusForbidden},
		{errors.New("detail internal"), response.CodeInternalError, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		local := tc
		service.getOrgFn = func(context.Context, auth.Principal) (OrganizationView, error) {
			return OrganizationView{}, local.err
		}
		recorder = perform(router, http.MethodGet, "/api/v1/work-schedules/organization", "", true)
		if recorder.Code != local.http || !strings.Contains(recorder.Body.String(), local.code) {
			t.Errorf("err %v status=%d body=%s", local.err, recorder.Code, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), "detail internal") {
			t.Errorf("error internal bocor: %s", recorder.Body.String())
		}
	}
}

func TestHandlerIndividualValidationAndSuccess(t *testing.T) {
	service := &fakeUseCase{}
	manager := testPrincipal(auth.RoleManajer, false)
	router := setupRouter(service, manager)

	// UUID path invalid → 404 tanpa memanggil service.
	recorder := perform(router, http.MethodGet, "/api/v1/work-schedules/individual/bukan-uuid", "", true)
	if recorder.Code != http.StatusNotFound || service.calls != 0 {
		t.Fatalf("uuid invalid status = %d calls=%d", recorder.Code, service.calls)
	}

	// Field asing (timezone untuk individual) ditolak.
	recorder = perform(router, http.MethodPut, "/api/v1/work-schedules/individual/"+testEmployeeID,
		`{"work_start":"07:00","work_end":"15:00","late_tolerance_minutes":5,"work_days":[1,2,3,4,5],"timezone":"Asia/Jakarta"}`, true)
	if recorder.Code != http.StatusBadRequest || service.calls != 0 {
		t.Fatalf("timezone di payload individual status = %d calls=%d", recorder.Code, service.calls)
	}

	// Scope error → 404; ValidationError → 422.
	service.putIndFn = func(context.Context, auth.Principal, string, ScheduleInput) (IndividualView, error) {
		return IndividualView{}, ErrNotFound
	}
	recorder = perform(router, http.MethodPut, "/api/v1/work-schedules/individual/"+testEmployeeID,
		`{"work_start":"07:00","work_end":"15:00","late_tolerance_minutes":5,"work_days":[1,2,3,4,5]}`, true)
	if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), "NOT_FOUND") {
		t.Fatalf("scope error status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	service.putIndFn = func(context.Context, auth.Principal, string, ScheduleInput) (IndividualView, error) {
		return IndividualView{}, &ValidationError{Fields: map[string]string{"work_days": "wajib"}}
	}
	recorder = perform(router, http.MethodPut, "/api/v1/work-schedules/individual/"+testEmployeeID, `{"work_days":[]}`, true)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("validation status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	// Sukses GET/PUT/DELETE meneruskan input dan employee ID yang benar.
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	view := IndividualView{
		Employee: UserSummary{ID: testEmployeeID, Name: "Karyawan", Email: "k@example.com"},
		Schedule: &ScheduleView{
			ID: "55555555-5555-4555-8555-555555555555", Scope: "individual",
			WorkStart: "07:00", WorkEnd: "15:00", LateToleranceMinutes: 5,
			LateAfter: "07:05", WorkDays: []int16{1, 2, 3, 4, 5},
			Timezone: "Asia/Jakarta", EffectiveFrom: "2026-12-29",
			CreatedAt: now, UpdatedAt: now,
		},
	}
	service.getIndFn = func(context.Context, auth.Principal, string) (IndividualView, error) {
		return view, nil
	}
	service.putIndFn = func(context.Context, auth.Principal, string, ScheduleInput) (IndividualView, error) {
		return view, nil
	}
	service.delIndFn = func(context.Context, auth.Principal, string) (IndividualView, error) {
		return IndividualView{Employee: view.Employee}, nil
	}

	recorder = perform(router, http.MethodGet, "/api/v1/work-schedules/individual/"+testEmployeeID, "", true)
	if recorder.Code != http.StatusOK || service.lastID != testEmployeeID || !strings.Contains(recorder.Body.String(), `"work_start":"07:00"`) {
		t.Fatalf("get individual status=%d id=%s body=%s", recorder.Code, service.lastID, recorder.Body.String())
	}
	recorder = perform(router, http.MethodPut, "/api/v1/work-schedules/individual/"+testEmployeeID,
		`{"work_start":"07:00","work_end":"15:00","late_tolerance_minutes":5,"work_days":[1,2,3,4,5]}`, true)
	if recorder.Code != http.StatusOK || service.lastInd.WorkStart != "07:00" ||
		service.lastInd.LateToleranceMinutes != 5 || len(service.lastInd.WorkDays) != 5 {
		t.Fatalf("put individual status=%d input=%+v body=%s", recorder.Code, service.lastInd, recorder.Body.String())
	}
	recorder = perform(router, http.MethodDelete, "/api/v1/work-schedules/individual/"+testEmployeeID, "", true)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"schedule":null`) {
		t.Fatalf("delete individual status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestHandlerOrganizationSuccess(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	org := OrganizationView{
		Timezone: "Asia/Jakarta",
		Schedule: &ScheduleView{
			ID: "44444444-4444-4444-8444-444444444444", Scope: "organization",
			WorkStart: "08:00", WorkEnd: "17:00", LateToleranceMinutes: 15,
			LateAfter: "08:15", WorkDays: []int16{1, 2, 3, 4, 5},
			Timezone: "Asia/Jakarta", EffectiveFrom: "2026-01-01",
			CreatedAt: now, UpdatedAt: now,
		},
	}
	service := &fakeUseCase{
		getOrgFn: func(context.Context, auth.Principal) (OrganizationView, error) { return org, nil },
		updateOrgFn: func(context.Context, auth.Principal, OrganizationInput) (OrganizationView, error) {
			return org, nil
		},
	}
	router := setupRouter(service, testPrincipal(auth.RoleAdminHR, false))

	recorder := perform(router, http.MethodGet, "/api/v1/work-schedules/organization", "", true)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"timezone":"Asia/Jakarta"`) {
		t.Fatalf("get org status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = perform(router, http.MethodPut, "/api/v1/work-schedules/organization",
		`{"work_start":"08:00","work_end":"17:00","late_tolerance_minutes":15,"work_days":[1,2,3,4,5],"timezone":"Asia/Jakarta"}`, true)
	if recorder.Code != http.StatusOK || service.lastOrg.Timezone != "Asia/Jakarta" ||
		service.lastOrg.WorkStart != "08:00" || len(service.lastOrg.WorkDays) != 5 {
		t.Fatalf("put org status=%d input=%+v body=%s", recorder.Code, service.lastOrg, recorder.Body.String())
	}
}
