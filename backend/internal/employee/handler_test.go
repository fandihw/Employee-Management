package employee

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
)

const (
	testToken      = "abababababababababababababababababababababababababababababababab"
	testAdminID    = "11111111-1111-4111-8111-111111111111"
	testEmployeeID = "22222222-2222-4222-8222-222222222222"
	testManagerID  = "33333333-3333-4333-8333-333333333333"
	testTeamID     = "44444444-4444-4444-8444-444444444444"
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
	createFn     func(ctx context.Context, actor auth.Principal, input Input) (CreateResult, error)
	listFn       func(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error)
	getFn        func(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error)
	updateFn     func(ctx context.Context, actor auth.Principal, id string, input Input) (EmployeeView, error)
	deactivateFn func(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error)

	createCalls     int
	listCalls       int
	getCalls        int
	updateCalls     int
	deactivateCalls int

	lastActor  auth.Principal
	lastID     string
	lastInput  Input
	lastFilter ListFilter
}

func (f *fakeUseCase) Create(ctx context.Context, actor auth.Principal, input Input) (CreateResult, error) {
	f.createCalls++
	f.lastActor = actor
	f.lastInput = input
	if f.createFn != nil {
		return f.createFn(ctx, actor, input)
	}
	return CreateResult{}, nil
}

func (f *fakeUseCase) List(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error) {
	f.listCalls++
	f.lastActor = actor
	f.lastFilter = filter
	if f.listFn != nil {
		return f.listFn(ctx, actor, filter)
	}
	return ListView{}, nil
}

func (f *fakeUseCase) Get(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error) {
	f.getCalls++
	f.lastActor = actor
	f.lastID = id
	if f.getFn != nil {
		return f.getFn(ctx, actor, id)
	}
	return EmployeeView{}, nil
}

func (f *fakeUseCase) Update(ctx context.Context, actor auth.Principal, id string, input Input) (EmployeeView, error) {
	f.updateCalls++
	f.lastActor = actor
	f.lastID = id
	f.lastInput = input
	if f.updateFn != nil {
		return f.updateFn(ctx, actor, id, input)
	}
	return EmployeeView{}, nil
}

func (f *fakeUseCase) Deactivate(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error) {
	f.deactivateCalls++
	f.lastActor = actor
	f.lastID = id
	if f.deactivateFn != nil {
		return f.deactivateFn(ctx, actor, id)
	}
	return EmployeeView{}, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testPrincipal(role auth.Role) auth.Principal {
	user := auth.User{
		ID:     testAdminID,
		Name:   "Admin HR",
		Email:  "admin@example.com",
		Role:   role,
		Status: auth.StatusActive,
	}
	return auth.Principal{
		User:      user,
		SessionID: "session-uji",
		ExpiresAt: time.Date(2027, 1, 9, 8, 0, 0, 0, time.UTC),
	}
}

func pointer(value string) *string {
	return &value
}

func sampleEmployeeView(t *testing.T) EmployeeView {
	t.Helper()
	location, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}
	createdAt := time.Date(2026, 12, 29, 9, 0, 0, 0, location)
	updatedAt := createdAt
	return EmployeeView{
		ID:                 testEmployeeID,
		Name:               "Karyawan Baru",
		Email:              "baru@example.com",
		Role:               auth.RoleKaryawan,
		Status:             auth.StatusActive,
		EmployeeCode:       pointer("EMP-100"),
		Position:           pointer("Staf"),
		Team:               &TeamSummary{ID: testTeamID, Name: "Tim Operasional"},
		Manager:            &ManagerSummary{ID: testManagerID, Name: "Manajer Demo", Email: "manajer@example.com"},
		CreatedBy:          &CreatorSummary{ID: testAdminID, Name: "Admin HR", Email: "admin@example.com"},
		MustChangePassword: true,
		CreatedAt:          createdAt,
		UpdatedAt:          updatedAt,
	}
}

func newTestRouter(principal auth.Principal, service UseCase) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := testLogger()
	authStub := &stubAuthUseCase{principal: principal}
	authHandler := auth.NewHandler(authStub, logger)
	employeeHandler := NewHandler(service, logger)

	router := gin.New()
	employeeHandler.RegisterRoutes(router.Group("/api/v1"), authHandler)
	return router
}

func performRequest(router *gin.Engine, method, path, body, token string) *httptest.ResponseRecorder {
	var request *http.Request
	if body == "" {
		request = httptest.NewRequest(method, path, nil)
	} else {
		request = httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

type errorEnvelopeForTest struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details struct {
			Fields map[string]string `json:"fields"`
		} `json:"details"`
	} `json:"error"`
}

func decodeErrorEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) errorEnvelopeForTest {
	t.Helper()
	var body errorEnvelopeForTest
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v; body=%s", err, recorder.Body.String())
	}
	return body
}

func TestEmployeeRoutesRequireAdmin(t *testing.T) {
	endpoints := []struct {
		method string
		path   string
	}{
		{method: http.MethodPost, path: "/api/v1/employees"},
		{method: http.MethodGet, path: "/api/v1/employees"},
		{method: http.MethodGet, path: "/api/v1/employees/" + testEmployeeID},
		{method: http.MethodPut, path: "/api/v1/employees/" + testEmployeeID},
		{method: http.MethodPost, path: "/api/v1/employees/" + testEmployeeID + "/deactivate"},
	}

	t.Run("missing token", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		for _, endpoint := range endpoints {
			recorder := performRequest(router, endpoint.method, endpoint.path, "", "")
			if recorder.Code != http.StatusUnauthorized {
				t.Errorf("%s %s status = %d, want 401", endpoint.method, endpoint.path, recorder.Code)
			}
		}
		assertNoServiceCalls(t, service)
	})

	t.Run("temporary password blocked", func(t *testing.T) {
		principal := testPrincipal(auth.RoleAdminHR)
		principal.User.MustChangePassword = true
		service := &fakeUseCase{}
		router := newTestRouter(principal, service)
		for _, endpoint := range endpoints {
			recorder := performRequest(router, endpoint.method, endpoint.path, "{}", testToken)
			if recorder.Code != http.StatusForbidden {
				t.Errorf("%s %s status = %d, want 403", endpoint.method, endpoint.path, recorder.Code)
			}
			if code := decodeErrorEnvelope(t, recorder).Error.Code; code != "PASSWORD_CHANGE_REQUIRED" {
				t.Errorf("%s %s code = %q", endpoint.method, endpoint.path, code)
			}
		}
		assertNoServiceCalls(t, service)
	})

	for _, role := range []auth.Role{auth.RoleKaryawan, auth.RoleManajer} {
		t.Run("role "+string(role)+" forbidden", func(t *testing.T) {
			service := &fakeUseCase{}
			router := newTestRouter(testPrincipal(role), service)
			for _, endpoint := range endpoints {
				recorder := performRequest(router, endpoint.method, endpoint.path, "{}", testToken)
				if recorder.Code != http.StatusForbidden {
					t.Errorf("%s %s status = %d, want 403; body=%s", endpoint.method, endpoint.path, recorder.Code, recorder.Body.String())
				}
				if code := decodeErrorEnvelope(t, recorder).Error.Code; code != "FORBIDDEN" {
					t.Errorf("%s %s code = %q, want FORBIDDEN", endpoint.method, endpoint.path, code)
				}
			}
			assertNoServiceCalls(t, service)
		})
	}
}

func assertNoServiceCalls(t *testing.T, service *fakeUseCase) {
	t.Helper()
	if service.createCalls+service.listCalls+service.getCalls+service.updateCalls+service.deactivateCalls != 0 {
		t.Error("service tidak boleh dipanggil saat akses ditolak")
	}
}

func TestCreateEmployeeHandler(t *testing.T) {
	t.Run("sukses", func(t *testing.T) {
		service := &fakeUseCase{
			createFn: func(context.Context, auth.Principal, Input) (CreateResult, error) {
				return CreateResult{Employee: sampleEmployeeView(t), TemporaryPassword: "Sementara123"}, nil
			},
		}
		principal := testPrincipal(auth.RoleAdminHR)
		router := newTestRouter(principal, service)
		body := `{"name":"Karyawan Baru","email":"baru@example.com","role":"karyawan","team_id":"` + testTeamID + `","manager_id":"` + testManagerID + `","employee_code":"EMP-100","position":"Staf","temporary_password":"Rahasia123"}`
		recorder := performRequest(router, http.MethodPost, "/api/v1/employees", body, testToken)

		if recorder.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", recorder.Code, recorder.Body.String())
		}
		if got := recorder.Header().Get("Location"); got != "/api/v1/employees/"+testEmployeeID {
			t.Errorf("Location = %q", got)
		}
		if service.createCalls != 1 || service.lastActor.User.ID != principal.User.ID {
			t.Errorf("Create dipanggil %d kali dengan actor %q", service.createCalls, service.lastActor.User.ID)
		}
		input := service.lastInput
		if input.Name != "Karyawan Baru" || input.Email != "baru@example.com" || input.Role != "karyawan" ||
			input.Status != "" || input.TeamID == nil || *input.TeamID != testTeamID ||
			input.ManagerID == nil || *input.ManagerID != testManagerID ||
			input.EmployeeCode == nil || *input.EmployeeCode != "EMP-100" ||
			input.Position == nil || *input.Position != "Staf" ||
			input.TemporaryPassword != "Rahasia123" {
			t.Errorf("input create = %+v", input)
		}

		var decoded struct {
			Data struct {
				Employee          EmployeeView `json:"employee"`
				TemporaryPassword string       `json:"temporary_password"`
			} `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if decoded.Data.Employee.ID != testEmployeeID || decoded.Data.TemporaryPassword != "Sementara123" {
			t.Errorf("data respons tidak sesuai: %+v", decoded.Data)
		}
	})

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "json rusak", body: `{"name":`},
		{name: "body kosong", body: ``},
		{name: "field asing", body: `{"name":"A","email":"a@example.com","role":"karyawan","password":"x"}`},
		{name: "bukan objek", body: `[]`},
	} {
		t.Run("decode error "+tc.name, func(t *testing.T) {
			service := &fakeUseCase{}
			router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
			recorder := performRequest(router, http.MethodPost, "/api/v1/employees", tc.body, testToken)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
			}
			if service.createCalls != 0 {
				t.Error("service tidak boleh dipanggil saat decode gagal")
			}
		})
	}

	t.Run("validation error dari service", func(t *testing.T) {
		service := &fakeUseCase{
			createFn: func(context.Context, auth.Principal, Input) (CreateResult, error) {
				return CreateResult{}, &ValidationError{Fields: map[string]string{"email": "Email sudah digunakan."}}
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		recorder := performRequest(router, http.MethodPost, "/api/v1/employees", `{"name":"A","email":"a@example.com","role":"karyawan"}`, testToken)
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", recorder.Code)
		}
		body := decodeErrorEnvelope(t, recorder)
		if body.Error.Code != "VALIDATION_ERROR" || body.Error.Details.Fields["email"] == "" {
			t.Errorf("error tidak sesuai: %+v", body.Error)
		}
	})

	t.Run("error internal tidak bocor", func(t *testing.T) {
		service := &fakeUseCase{
			createFn: func(context.Context, auth.Principal, Input) (CreateResult, error) {
				return CreateResult{}, errors.New("detail internal rahasia")
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		recorder := performRequest(router, http.MethodPost, "/api/v1/employees", `{"name":"A","email":"a@example.com","role":"karyawan"}`, testToken)
		if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "detail internal rahasia") {
			t.Errorf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	})
}

func TestListEmployeesHandler(t *testing.T) {
	validTeam := testTeamID
	validManager := testManagerID
	validCases := []struct {
		name  string
		query string
		want  ListFilter
	}{
		{name: "default", query: "", want: ListFilter{Page: 1, PerPage: 10}},
		{
			name:  "semua filter",
			query: "?search=Karyawan&role=manajer&status=active&team_id=" + strings.ToUpper(validTeam) + "&manager_id=" + validManager + "&page=2&per_page=5",
			want: ListFilter{
				Search: "Karyawan", Role: "manajer", Status: "active",
				TeamID: validTeam, ManagerID: validManager, Page: 2, PerPage: 5,
			},
		},
		{name: "parameter asing diabaikan", query: "?debug=1&sort=name", want: ListFilter{Page: 1, PerPage: 10}},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeUseCase{
				listFn: func(context.Context, auth.Principal, ListFilter) (ListView, error) {
					return ListView{
						Items: []EmployeeView{sampleEmployeeView(t)},
						Pagination: attendance.Pagination{
							Page: 1, PerPage: 10, TotalItems: 1, TotalPages: 1,
						},
					}, nil
				},
			}
			principal := testPrincipal(auth.RoleAdminHR)
			router := newTestRouter(principal, service)
			recorder := performRequest(router, http.MethodGet, "/api/v1/employees"+tc.query, "", testToken)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
			}
			if service.listCalls != 1 || service.lastFilter != tc.want {
				t.Errorf("filter = %+v, want %+v", service.lastFilter, tc.want)
			}
			if service.lastActor.User.ID != principal.User.ID {
				t.Errorf("actor = %q", service.lastActor.User.ID)
			}
		})
	}

	validationCases := []struct {
		name       string
		query      string
		wantFields []string
	}{
		{name: "search terlalu panjang", query: "?search=" + strings.Repeat("a", 101), wantFields: []string{"search"}},
		{name: "role invalid", query: "?role=owner", wantFields: []string{"role"}},
		{name: "status invalid", query: "?status=deleted", wantFields: []string{"status"}},
		{name: "team_id invalid", query: "?team_id=bukan-uuid", wantFields: []string{"team_id"}},
		{name: "manager_id invalid", query: "?manager_id=bukan-uuid", wantFields: []string{"manager_id"}},
		{name: "page nol", query: "?page=0", wantFields: []string{"page"}},
		{name: "per_page di atas 100", query: "?per_page=101", wantFields: []string{"per_page"}},
		{
			name:       "beberapa error",
			query:      "?role=x&status=y&team_id=z&manager_id=w&page=0&per_page=0",
			wantFields: []string{"role", "status", "team_id", "manager_id", "page", "per_page"},
		},
	}
	for _, tc := range validationCases {
		t.Run("validasi "+tc.name, func(t *testing.T) {
			service := &fakeUseCase{}
			router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
			recorder := performRequest(router, http.MethodGet, "/api/v1/employees"+tc.query, "", testToken)
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422; body=%s", recorder.Code, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if len(body.Error.Details.Fields) != len(tc.wantFields) {
				t.Errorf("fields = %v, want %v", body.Error.Details.Fields, tc.wantFields)
			}
			for _, field := range tc.wantFields {
				if body.Error.Details.Fields[field] == "" {
					t.Errorf("field %q tidak punya pesan", field)
				}
			}
			if service.listCalls != 0 {
				t.Error("service tidak boleh dipanggil saat validasi gagal")
			}
		})
	}
}

func TestGetUpdateDeactivateEmployeeHandler(t *testing.T) {
	t.Run("get menormalkan uuid", func(t *testing.T) {
		service := &fakeUseCase{
			getFn: func(context.Context, auth.Principal, string) (EmployeeView, error) {
				return sampleEmployeeView(t), nil
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		recorder := performRequest(router, http.MethodGet, "/api/v1/employees/"+strings.ToUpper(testEmployeeID), "", testToken)
		if recorder.Code != http.StatusOK || service.getCalls != 1 || service.lastID != testEmployeeID {
			t.Errorf("status=%d calls=%d id=%q", recorder.Code, service.getCalls, service.lastID)
		}
	})

	t.Run("uuid tidak valid", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		for _, endpoint := range []struct {
			method, path, body string
		}{
			{http.MethodGet, "/api/v1/employees/bukan-uuid", ""},
			{http.MethodPut, "/api/v1/employees/bukan-uuid", "{}"},
			{http.MethodPost, "/api/v1/employees/bukan-uuid/deactivate", ""},
		} {
			recorder := performRequest(router, endpoint.method, endpoint.path, endpoint.body, testToken)
			if recorder.Code != http.StatusNotFound {
				t.Errorf("%s %s status = %d, want 404", endpoint.method, endpoint.path, recorder.Code)
			}
		}
		assertNoServiceCalls(t, service)
	})

	t.Run("update sukses", func(t *testing.T) {
		service := &fakeUseCase{
			updateFn: func(context.Context, auth.Principal, string, Input) (EmployeeView, error) {
				return sampleEmployeeView(t), nil
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		body := `{"name":"Nama Baru","email":"baru@example.com","role":"manajer","status":"active","team_id":"` + testTeamID + `","manager_id":null,"employee_code":null,"position":"Manajer"}`
		recorder := performRequest(router, http.MethodPut, "/api/v1/employees/"+testEmployeeID, body, testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if service.updateCalls != 1 || service.lastID != testEmployeeID || service.lastInput.Role != "manajer" || service.lastInput.Status != "active" {
			t.Errorf("Update tidak dipanggil dengan benar: calls=%d id=%q input=%+v", service.updateCalls, service.lastID, service.lastInput)
		}
		if service.lastInput.TeamID == nil || *service.lastInput.TeamID != testTeamID || service.lastInput.ManagerID != nil || service.lastInput.EmployeeCode != nil {
			t.Errorf("field opsional update tidak sesuai: %+v", service.lastInput)
		}
	})

	t.Run("update decode error", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		for _, body := range []string{`{"name":`, `{"name":"A","email":"a@example.com","role":"karyawan","status":"active","extra":1}`, `{"name":"A","email":"a@example.com","role":"karyawan","status":"active","temporary_password":"Rahasia123"}`} {
			recorder := performRequest(router, http.MethodPut, "/api/v1/employees/"+testEmployeeID, body, testToken)
			if recorder.Code != http.StatusBadRequest || service.updateCalls != 0 {
				t.Errorf("status=%d calls=%d, want 400 dan 0", recorder.Code, service.updateCalls)
			}
		}
	})

	t.Run("deactivate sukses", func(t *testing.T) {
		view := sampleEmployeeView(t)
		view.Status = auth.StatusInactive
		service := &fakeUseCase{
			deactivateFn: func(context.Context, auth.Principal, string) (EmployeeView, error) {
				return view, nil
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		recorder := performRequest(router, http.MethodPost, "/api/v1/employees/"+testEmployeeID+"/deactivate", "", testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if service.deactivateCalls != 1 || service.lastID != testEmployeeID {
			t.Errorf("Deactivate calls=%d id=%q", service.deactivateCalls, service.lastID)
		}
		var decoded struct {
			Data EmployeeView `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil || decoded.Data.Status != auth.StatusInactive {
			t.Errorf("data deactivate tidak sesuai: %+v (err=%v)", decoded.Data, err)
		}
	})
}

func TestEmployeeErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantField  string
		leak       string
	}{
		{name: "not found", err: ErrNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "forbidden", err: ErrForbidden, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{
			name:       "validation",
			err:        &ValidationError{Fields: map[string]string{"email": "Email sudah digunakan."}},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
			wantField:  "email",
		},
		{
			name:       "unexpected",
			err:        errors.New("detail internal rahasia"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
			leak:       "detail internal rahasia",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeUseCase{
				getFn: func(context.Context, auth.Principal, string) (EmployeeView, error) {
					return EmployeeView{}, tc.err
				},
			}
			router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
			recorder := performRequest(router, http.MethodGet, "/api/v1/employees/"+testEmployeeID, "", testToken)
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, tc.wantCode)
			}
			if tc.wantField != "" && body.Error.Details.Fields[tc.wantField] == "" {
				t.Errorf("field %q tidak ada", tc.wantField)
			}
			if tc.leak != "" && strings.Contains(recorder.Body.String(), tc.leak) {
				t.Errorf("body membocorkan detail internal")
			}
		})
	}
}
