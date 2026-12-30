package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
	"employee-management/backend/internal/response"
)

const (
	testToken  = "abababababababababababababababababababababababababababababababab"
	testUserID = "11111111-1111-4111-8111-111111111111"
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
	getFn func(context.Context, auth.Principal, Filter) (View, error)

	calls      int
	lastActor  auth.Principal
	lastFilter Filter
}

func (f *fakeUseCase) Get(ctx context.Context, actor auth.Principal, filter Filter) (View, error) {
	f.calls++
	f.lastActor = actor
	f.lastFilter = filter
	if f.getFn != nil {
		return f.getFn(ctx, actor, filter)
	}
	return View{}, nil
}

func testPrincipal(role auth.Role, mustChange bool) auth.Principal {
	return auth.Principal{
		User: auth.User{
			ID: testUserID, Name: "Pengguna", Email: "user@example.com",
			Role: role, Status: auth.StatusActive, MustChangePassword: mustChange,
		},
		SessionID: "session-uji",
		ExpiresAt: time.Date(2027, 1, 9, 8, 0, 0, 0, time.UTC),
	}
}

func newRouter(service UseCase, principal auth.Principal) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(service, logger)
	authHandler := auth.NewHandler(&stubAuthUseCase{principal: principal}, logger)
	router := gin.New()
	handler.RegisterRoutes(router.Group("/api/v1"), authHandler)
	return router
}

func call(router *gin.Engine, path string, token bool) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if token {
		request.Header.Set("Authorization", "Bearer "+testToken)
	}
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestHandlerGates(t *testing.T) {
	service := &fakeUseCase{}
	admin := testPrincipal(auth.RoleAdminHR, false)

	if rec := call(newRouter(service, admin), "/api/v1/dashboard", false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa token status = %d", rec.Code)
	}
	if rec := call(newRouter(service, testPrincipal(auth.RoleAdminHR, true)), "/api/v1/dashboard", true); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "PASSWORD_CHANGE_REQUIRED") {
		t.Fatalf("password sementara status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call(newRouter(service, testPrincipal(auth.RoleKaryawan, false)), "/api/v1/dashboard", true); rec.Code != http.StatusForbidden {
		t.Fatalf("karyawan status = %d", rec.Code)
	}
	for _, role := range []auth.Role{auth.RoleAdminHR, auth.RoleManajer} {
		if rec := call(newRouter(&fakeUseCase{}, testPrincipal(role, false)), "/api/v1/dashboard", true); rec.Code != http.StatusOK {
			t.Errorf("role %s status = %d", role, rec.Code)
		}
	}
}

func TestHandlerQueryAndErrors(t *testing.T) {
	service := &fakeUseCase{}
	router := newRouter(service, testPrincipal(auth.RoleAdminHR, false))

	rec := call(router, "/api/v1/dashboard?date=2026-02-30&status=selesai&search="+strings.Repeat("a", 101)+"&page=0&per_page=101", true)
	if rec.Code != http.StatusUnprocessableEntity || service.calls != 0 {
		t.Fatalf("validasi query status=%d calls=%d body=%s", rec.Code, service.calls, rec.Body.String())
	}
	for _, field := range []string{"date", "status", "search", "page", "per_page"} {
		if !strings.Contains(rec.Body.String(), `"`+field+`"`) {
			t.Errorf("field %s tidak ada di error: %s", field, rec.Body.String())
		}
	}

	view := View{
		Date: "2026-12-29", Timezone: "Asia/Jakarta", Scope: ScopeOrganization,
		Summary: Summary{Total: 1, SudahCheckIn: 1, Terlambat: 0, BelumCheckIn: 0},
		Items: []Item{{
			Employee: EmployeeSummary{ID: testUserID, Name: "Karyawan", Email: "k@example.com", Role: auth.RoleKaryawan},
			WorkDate: "2026-12-29", Status: StatusSudahCheckIn,
		}},
		Filter: FilterView{Date: "2026-12-29"},
	}
	service.getFn = func(context.Context, auth.Principal, Filter) (View, error) { return view, nil }
	rec = call(router, "/api/v1/dashboard?date=2026-12-29&status=sudah_check_in&search=karyawan&page=2&per_page=5", true)
	if rec.Code != http.StatusOK || service.calls != 1 {
		t.Fatalf("sukses status=%d calls=%d body=%s", rec.Code, service.calls, rec.Body.String())
	}
	if service.lastFilter != (Filter{Date: "2026-12-29", Status: "sudah_check_in", Search: "karyawan", Page: 2, PerPage: 5}) {
		t.Errorf("filter = %+v", service.lastFilter)
	}
	var decoded struct {
		Data View `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Data.Summary.SudahCheckIn != 1 || len(decoded.Data.Items) != 1 {
		t.Errorf("data tidak sesuai: %+v", decoded.Data)
	}

	cases := []struct {
		err  error
		code string
		http int
	}{
		{&ValidationError{Fields: map[string]string{"date": "salah"}}, response.CodeValidationError, http.StatusUnprocessableEntity},
		{ErrForbidden, response.CodeForbidden, http.StatusForbidden},
		{attendance.ErrScheduleNotConfigured, response.CodeScheduleNotConfigured, http.StatusConflict},
		{errors.New("rahasia"), response.CodeInternalError, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		local := tc
		service.getFn = func(context.Context, auth.Principal, Filter) (View, error) { return View{}, local.err }
		rec = call(router, "/api/v1/dashboard", true)
		if rec.Code != local.http || !strings.Contains(rec.Body.String(), local.code) {
			t.Errorf("error %v status=%d body=%s", local.err, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "rahasia") {
			t.Errorf("detail internal bocor: %s", rec.Body.String())
		}
	}
}
