package correction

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
	testToken        = "abababababababababababababababababababababababababababababababab"
	testCorrectionID = "11111111-1111-4111-8111-111111111111"
	testEmployeeID   = "22222222-2222-4222-8222-222222222222"
	testCreatorID    = "33333333-3333-4333-8333-333333333333"
	testReviewerID   = "44444444-4444-4444-8444-444444444444"
	testTeamID       = "55555555-5555-4555-8555-555555555555"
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
	createFn    func(ctx context.Context, actor auth.Principal, employeeID string, input RequestInput) (CorrectionView, error)
	getFn       func(ctx context.Context, actor auth.Principal, id string) (CorrectionView, error)
	listFn      func(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error)
	updateFn    func(ctx context.Context, actor auth.Principal, id string, input RequestInput) (CorrectionView, error)
	decideFn    func(ctx context.Context, actor auth.Principal, id string, input DecisionInput) (CorrectionView, error)
	historiesFn func(ctx context.Context, actor auth.Principal, id string) (HistoriesView, error)

	createCalls    int
	getCalls       int
	listCalls      int
	updateCalls    int
	decideCalls    int
	historiesCalls int

	lastActor      auth.Principal
	lastEmployeeID string
	lastInput      RequestInput
	lastID         string
	lastFilter     ListFilter
	lastDecision   DecisionInput
}

func (f *fakeUseCase) Create(ctx context.Context, actor auth.Principal, employeeID string, input RequestInput) (CorrectionView, error) {
	f.createCalls++
	f.lastActor = actor
	f.lastEmployeeID = employeeID
	f.lastInput = input
	if f.createFn != nil {
		return f.createFn(ctx, actor, employeeID, input)
	}
	return CorrectionView{}, nil
}

func (f *fakeUseCase) Get(ctx context.Context, actor auth.Principal, id string) (CorrectionView, error) {
	f.getCalls++
	f.lastActor = actor
	f.lastID = id
	if f.getFn != nil {
		return f.getFn(ctx, actor, id)
	}
	return CorrectionView{}, nil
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

func (f *fakeUseCase) Update(ctx context.Context, actor auth.Principal, id string, input RequestInput) (CorrectionView, error) {
	f.updateCalls++
	f.lastActor = actor
	f.lastID = id
	f.lastInput = input
	if f.updateFn != nil {
		return f.updateFn(ctx, actor, id, input)
	}
	return CorrectionView{}, nil
}

func (f *fakeUseCase) Decide(ctx context.Context, actor auth.Principal, id string, input DecisionInput) (CorrectionView, error) {
	f.decideCalls++
	f.lastActor = actor
	f.lastID = id
	f.lastDecision = input
	if f.decideFn != nil {
		return f.decideFn(ctx, actor, id, input)
	}
	return CorrectionView{}, nil
}

func (f *fakeUseCase) Histories(ctx context.Context, actor auth.Principal, id string) (HistoriesView, error) {
	f.historiesCalls++
	f.lastActor = actor
	f.lastID = id
	if f.historiesFn != nil {
		return f.historiesFn(ctx, actor, id)
	}
	return HistoriesView{}, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testPrincipal(role auth.Role) auth.Principal {
	user := auth.User{
		ID:     testCreatorID,
		Name:   "Pengguna Uji",
		Email:  "pengguna@example.com",
		Role:   role,
		Status: auth.StatusActive,
	}
	teamID := testTeamID
	switch role {
	case auth.RoleAdminHR:
		user.Email = "admin@example.com"
	case auth.RoleManajer:
		user.Email = "manajer@example.com"
		user.TeamID = &teamID
	default:
		user.Email = "karyawan@example.com"
		user.TeamID = &teamID
		managerID := testEmployeeID
		user.ManagerID = &managerID
	}
	return auth.Principal{
		User:      user,
		SessionID: "session-uji",
		ExpiresAt: time.Date(2027, 1, 9, 8, 0, 0, 0, time.UTC),
	}
}

func sampleCorrectionView(t *testing.T) CorrectionView {
	t.Helper()
	location := jakartaLocation(t)
	proposedIn := time.Date(2026, 12, 28, 8, 0, 0, 0, location)
	createdAt := time.Date(2026, 12, 29, 9, 0, 0, 0, location)
	updatedAt := createdAt
	return CorrectionView{
		ID: testCorrectionID,
		Employee: EmployeeSummary{
			ID: testEmployeeID, Name: "Karyawan A1", Email: "a1@example.com",
			Role: auth.RoleKaryawan, TeamID: stringPointer(testTeamID),
		},
		WorkDate:          "2026-12-28",
		ProblemType:       ProblemForgotCheckIn,
		ProposedCheckInAt: &proposedIn,
		Reason:            "Lupa check-in",
		Status:            StatusPending,
		CreatedBy: ActorSummary{
			ID: testCreatorID, Name: "Karyawan A1", Email: "a1@example.com", Role: auth.RoleKaryawan,
		},
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
}

func sampleListView(t *testing.T) ListView {
	t.Helper()
	status := StatusPending
	employeeID := testEmployeeID
	return ListView{
		Items: []CorrectionView{sampleCorrectionView(t)},
		Pagination: attendance.Pagination{
			Page: 1, PerPage: 10, TotalItems: 1, TotalPages: 1,
		},
		Filter: ListFilterView{Status: &status, EmployeeID: &employeeID},
	}
}

func newTestRouter(principal auth.Principal, service UseCase) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := testLogger()
	authStub := &stubAuthUseCase{principal: principal}
	authHandler := auth.NewHandler(authStub, logger)
	correctionHandler := NewHandler(service, logger)

	router := gin.New()
	correctionHandler.RegisterRoutes(router.Group("/api/v1"), authHandler)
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

func TestCorrectionRoutesRequireSessionPasswordAndRoles(t *testing.T) {
	endpoints := []struct {
		method string
		path   string
	}{
		{method: http.MethodPost, path: "/api/v1/corrections"},
		{method: http.MethodGet, path: "/api/v1/corrections"},
		{method: http.MethodGet, path: "/api/v1/corrections/" + testCorrectionID},
		{method: http.MethodPut, path: "/api/v1/corrections/" + testCorrectionID},
		{method: http.MethodPost, path: "/api/v1/corrections/" + testCorrectionID + "/decision"},
		{method: http.MethodGet, path: "/api/v1/corrections/" + testCorrectionID + "/histories"},
	}

	t.Run("missing token", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		for _, endpoint := range endpoints {
			recorder := performRequest(router, endpoint.method, endpoint.path, "", "")
			if recorder.Code != http.StatusUnauthorized {
				t.Errorf("%s %s status = %d, want 401", endpoint.method, endpoint.path, recorder.Code)
			}
			if code := decodeErrorEnvelope(t, recorder).Error.Code; code != "UNAUTHORIZED" {
				t.Errorf("%s %s code = %q, want UNAUTHORIZED", endpoint.method, endpoint.path, code)
			}
		}
		if service.createCalls+service.getCalls+service.listCalls+service.updateCalls+service.decideCalls+service.historiesCalls != 0 {
			t.Error("service tidak boleh dipanggil tanpa sesi")
		}
	})

	t.Run("temporary password blocked", func(t *testing.T) {
		principal := testPrincipal(auth.RoleAdminHR)
		principal.User.MustChangePassword = true
		service := &fakeUseCase{}
		router := newTestRouter(principal, service)
		for _, endpoint := range endpoints {
			recorder := performRequest(router, endpoint.method, endpoint.path, "", testToken)
			if recorder.Code != http.StatusForbidden {
				t.Errorf("%s %s status = %d, want 403; body=%s", endpoint.method, endpoint.path, recorder.Code, recorder.Body.String())
			}
			if code := decodeErrorEnvelope(t, recorder).Error.Code; code != "PASSWORD_CHANGE_REQUIRED" {
				t.Errorf("%s %s code = %q, want PASSWORD_CHANGE_REQUIRED", endpoint.method, endpoint.path, code)
			}
		}
		if service.createCalls+service.getCalls+service.listCalls+service.updateCalls+service.decideCalls+service.historiesCalls != 0 {
			t.Error("service tidak boleh dipanggil sebelum password sementara diganti")
		}
	})

	roleCases := []struct {
		name     string
		role     auth.Role
		method   string
		path     string
		wantCode string
		check    func(*fakeUseCase) int
	}{
		{
			name: "karyawan cannot update", role: auth.RoleKaryawan,
			method: http.MethodPut, path: "/api/v1/corrections/" + testCorrectionID,
			check: func(f *fakeUseCase) int { return f.updateCalls },
		},
		{
			name: "admin cannot update", role: auth.RoleAdminHR,
			method: http.MethodPut, path: "/api/v1/corrections/" + testCorrectionID,
			check: func(f *fakeUseCase) int { return f.updateCalls },
		},
		{
			name: "manajer cannot decide", role: auth.RoleManajer,
			method: http.MethodPost, path: "/api/v1/corrections/" + testCorrectionID + "/decision",
			check: func(f *fakeUseCase) int { return f.decideCalls },
		},
		{
			name: "karyawan cannot decide", role: auth.RoleKaryawan,
			method: http.MethodPost, path: "/api/v1/corrections/" + testCorrectionID + "/decision",
			check: func(f *fakeUseCase) int { return f.decideCalls },
		},
	}
	for _, tc := range roleCases {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeUseCase{}
			router := newTestRouter(testPrincipal(tc.role), service)
			recorder := performRequest(router, tc.method, tc.path, `{}`, testToken)
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403; body=%s", recorder.Code, recorder.Body.String())
			}
			if code := decodeErrorEnvelope(t, recorder).Error.Code; code != "FORBIDDEN" {
				t.Errorf("code = %q, want FORBIDDEN", code)
			}
			if tc.check(service) != 0 {
				t.Error("service tidak boleh dipanggil saat role ditolak middleware")
			}
		})
	}
}

func TestCreateCorrectionHandler(t *testing.T) {
	t.Run("karyawan membuat pengajuan pribadi", func(t *testing.T) {
		service := &fakeUseCase{
			createFn: func(context.Context, auth.Principal, string, RequestInput) (CorrectionView, error) {
				return sampleCorrectionView(t), nil
			},
		}
		principal := testPrincipal(auth.RoleKaryawan)
		router := newTestRouter(principal, service)

		body := `{"work_date":"2026-12-28","problem_type":"lupa_check_in","proposed_check_in_at":"2026-12-28T08:00:00+07:00","reason":"Lupa check-in"}`
		recorder := performRequest(router, http.MethodPost, "/api/v1/corrections", body, testToken)
		if recorder.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", recorder.Code, recorder.Body.String())
		}
		if got := recorder.Header().Get("Location"); got != "/api/v1/corrections/"+testCorrectionID {
			t.Errorf("Location = %q", got)
		}
		if service.createCalls != 1 || service.lastActor.User.ID != principal.User.ID {
			t.Errorf("Create dipanggil %d kali dengan actor %q", service.createCalls, service.lastActor.User.ID)
		}
		if service.lastEmployeeID != "" {
			t.Errorf("employee_id = %q, want kosong (pribadi)", service.lastEmployeeID)
		}
		if service.lastInput.WorkDate != "2026-12-28" || service.lastInput.ProblemType != ProblemForgotCheckIn || service.lastInput.Reason != "Lupa check-in" {
			t.Errorf("input yang diteruskan = %+v", service.lastInput)
		}
		if service.lastInput.ProposedCheckInAt == nil || *service.lastInput.ProposedCheckInAt != "2026-12-28T08:00:00+07:00" {
			t.Errorf("proposed_check_in_at = %v", service.lastInput.ProposedCheckInAt)
		}
		if service.lastInput.ProposedCheckOutAt != nil {
			t.Errorf("proposed_check_out_at = %v, want nil", service.lastInput.ProposedCheckOutAt)
		}

		var decoded struct {
			Data CorrectionView `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if decoded.Data.ID != testCorrectionID || decoded.Data.Status != StatusPending {
			t.Errorf("data respons tidak sesuai: %+v", decoded.Data)
		}
	})

	t.Run("manajer membuat atas nama anggota tim", func(t *testing.T) {
		service := &fakeUseCase{
			createFn: func(context.Context, auth.Principal, string, RequestInput) (CorrectionView, error) {
				return sampleCorrectionView(t), nil
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleManajer), service)
		body := `{"employee_id":"` + testEmployeeID + `","work_date":"2026-12-28","problem_type":"lainnya","reason":"Untuk anggota tim"}`
		recorder := performRequest(router, http.MethodPost, "/api/v1/corrections", body, testToken)
		if recorder.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", recorder.Code, recorder.Body.String())
		}
		if service.lastEmployeeID != testEmployeeID {
			t.Errorf("employee_id = %q, want %q", service.lastEmployeeID, testEmployeeID)
		}
	})

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "json rusak", body: `{"work_date":`},
		{name: "body kosong", body: ``},
		{name: "field asing", body: `{"work_date":"2026-12-28","problem_type":"lainnya","reason":"x","extra":true}`},
		{name: "bukan objek", body: `[{"work_date":"2026-12-28"}]`},
	} {
		t.Run("decode error "+tc.name, func(t *testing.T) {
			service := &fakeUseCase{}
			router := newTestRouter(testPrincipal(auth.RoleKaryawan), service)
			recorder := performRequest(router, http.MethodPost, "/api/v1/corrections", tc.body, testToken)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
			}
			if code := decodeErrorEnvelope(t, recorder).Error.Code; code != "BAD_REQUEST" {
				t.Errorf("code = %q, want BAD_REQUEST", code)
			}
			if service.createCalls != 0 {
				t.Error("service tidak boleh dipanggil saat decode gagal")
			}
		})
	}
}

func TestListCorrectionsHandler(t *testing.T) {
	t.Run("default dan query valid", func(t *testing.T) {
		tests := []struct {
			name  string
			query string
			want  ListFilter
		}{
			{name: "default", query: "", want: ListFilter{Page: 1, PerPage: 10}},
			{
				name:  "semua filter",
				query: "?status=menunggu&employee_id=" + strings.ToUpper(testEmployeeID) + "&page=2&per_page=5",
				want:  ListFilter{Status: StatusPending, EmployeeID: testEmployeeID, Page: 2, PerPage: 5},
			},
			{name: "hanya status", query: "?status=disetujui", want: ListFilter{Status: StatusApproved, Page: 1, PerPage: 10}},
			{name: "parameter asing diabaikan", query: "?role=admin_hr&debug=1", want: ListFilter{Page: 1, PerPage: 10}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				service := &fakeUseCase{
					listFn: func(context.Context, auth.Principal, ListFilter) (ListView, error) {
						return sampleListView(t), nil
					},
				}
				principal := testPrincipal(auth.RoleAdminHR)
				router := newTestRouter(principal, service)
				recorder := performRequest(router, http.MethodGet, "/api/v1/corrections"+tc.query, "", testToken)
				if recorder.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
				}
				if service.listCalls != 1 || service.lastFilter != tc.want {
					t.Errorf("filter = %+v, want %+v (calls=%d)", service.lastFilter, tc.want, service.listCalls)
				}
				if service.lastActor.User.ID != principal.User.ID {
					t.Errorf("actor yang diteruskan = %q", service.lastActor.User.ID)
				}
				var decoded struct {
					Data ListView `json:"data"`
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if len(decoded.Data.Items) != 1 || decoded.Data.Pagination.TotalItems != 1 {
					t.Errorf("data list tidak sesuai: %+v", decoded.Data)
				}
			})
		}
	})

	validationCases := []struct {
		name       string
		query      string
		wantFields []string
	}{
		{name: "status invalid", query: "?status=selesai", wantFields: []string{"status"}},
		{name: "employee_id bukan uuid", query: "?employee_id=bukan-uuid", wantFields: []string{"employee_id"}},
		{name: "page nol", query: "?page=0", wantFields: []string{"page"}},
		{name: "page bukan angka", query: "?page=abc", wantFields: []string{"page"}},
		{name: "page overflow", query: "?page=99999999999999", wantFields: []string{"page"}},
		{name: "per_page nol", query: "?per_page=0", wantFields: []string{"per_page"}},
		{name: "per_page di atas 100", query: "?per_page=101", wantFields: []string{"per_page"}},
		{name: "beberapa error", query: "?status=x&employee_id=y&page=0&per_page=101", wantFields: []string{"status", "employee_id", "page", "per_page"}},
	}
	for _, tc := range validationCases {
		t.Run("validasi "+tc.name, func(t *testing.T) {
			service := &fakeUseCase{}
			router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
			recorder := performRequest(router, http.MethodGet, "/api/v1/corrections"+tc.query, "", testToken)
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422; body=%s", recorder.Code, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != "VALIDATION_ERROR" || len(body.Error.Details.Fields) != len(tc.wantFields) {
				t.Errorf("error tidak sesuai: code=%q fields=%v", body.Error.Code, body.Error.Details.Fields)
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

func TestGetAndUpdateCorrectionHandler(t *testing.T) {
	t.Run("get valid menormalkan uuid", func(t *testing.T) {
		service := &fakeUseCase{
			getFn: func(context.Context, auth.Principal, string) (CorrectionView, error) {
				return sampleCorrectionView(t), nil
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleKaryawan), service)
		recorder := performRequest(router, http.MethodGet, "/api/v1/corrections/"+strings.ToUpper(testCorrectionID), "", testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if service.getCalls != 1 || service.lastID != testCorrectionID {
			t.Errorf("id yang diteruskan = %q (calls=%d), want lowercase", service.lastID, service.getCalls)
		}
	})

	t.Run("get uuid tidak valid", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleKaryawan), service)
		recorder := performRequest(router, http.MethodGet, "/api/v1/corrections/bukan-uuid", "", testToken)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", recorder.Code)
		}
		if decodeErrorEnvelope(t, recorder).Error.Code != "NOT_FOUND" {
			t.Error("code harus NOT_FOUND")
		}
		if service.getCalls != 0 {
			t.Error("service tidak boleh dipanggil untuk uuid tidak valid")
		}
	})

	t.Run("update oleh manajer", func(t *testing.T) {
		service := &fakeUseCase{
			updateFn: func(context.Context, auth.Principal, string, RequestInput) (CorrectionView, error) {
				return sampleCorrectionView(t), nil
			},
		}
		principal := testPrincipal(auth.RoleManajer)
		router := newTestRouter(principal, service)
		body := `{"work_date":"2026-12-28","problem_type":"lupa_check_in","proposed_check_in_at":"2026-12-28T08:05:00+07:00","reason":"Diperbarui"}`
		recorder := performRequest(router, http.MethodPut, "/api/v1/corrections/"+testCorrectionID, body, testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if service.updateCalls != 1 || service.lastID != testCorrectionID || service.lastActor.User.ID != principal.User.ID {
			t.Errorf("Update tidak dipanggil dengan benar: calls=%d id=%q", service.updateCalls, service.lastID)
		}
		if service.lastInput.Reason != "Diperbarui" || service.lastInput.ProposedCheckInAt == nil ||
			*service.lastInput.ProposedCheckInAt != "2026-12-28T08:05:00+07:00" {
			t.Errorf("input update = %+v", service.lastInput)
		}
	})

	t.Run("update menolak field employee_id", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleManajer), service)
		body := `{"employee_id":"` + testEmployeeID + `","work_date":"2026-12-28","problem_type":"lainnya","reason":"x"}`
		recorder := performRequest(router, http.MethodPut, "/api/v1/corrections/"+testCorrectionID, body, testToken)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
		}
		if service.updateCalls != 0 {
			t.Error("service tidak boleh dipanggil saat body punya field asing")
		}
	})

	t.Run("update uuid tidak valid", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleManajer), service)
		recorder := performRequest(router, http.MethodPut, "/api/v1/corrections/bukan-uuid", `{}`, testToken)
		if recorder.Code != http.StatusNotFound || service.updateCalls != 0 {
			t.Errorf("status = %d calls=%d, want 404 dan 0", recorder.Code, service.updateCalls)
		}
	})
}

func TestDecideCorrectionHandler(t *testing.T) {
	t.Run("admin approve dengan catatan", func(t *testing.T) {
		service := &fakeUseCase{
			decideFn: func(context.Context, auth.Principal, string, DecisionInput) (CorrectionView, error) {
				return sampleCorrectionView(t), nil
			},
		}
		principal := testPrincipal(auth.RoleAdminHR)
		router := newTestRouter(principal, service)
		body := `{"decision":"approve","decision_note":"Sesuai catatan"}`
		recorder := performRequest(router, http.MethodPost, "/api/v1/corrections/"+testCorrectionID+"/decision", body, testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if service.decideCalls != 1 || service.lastID != testCorrectionID || service.lastActor.User.ID != principal.User.ID {
			t.Errorf("Decide tidak dipanggil dengan benar: calls=%d id=%q", service.decideCalls, service.lastID)
		}
		if service.lastDecision.Decision != DecisionApprove || service.lastDecision.DecisionNote == nil ||
			*service.lastDecision.DecisionNote != "Sesuai catatan" {
			t.Errorf("decision input = %+v", service.lastDecision)
		}
	})

	t.Run("admin reject tanpa decision_note diteruskan nil", func(t *testing.T) {
		service := &fakeUseCase{
			decideFn: func(context.Context, auth.Principal, string, DecisionInput) (CorrectionView, error) {
				return sampleCorrectionView(t), nil
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		recorder := performRequest(router, http.MethodPost, "/api/v1/corrections/"+testCorrectionID+"/decision", `{"decision":"reject"}`, testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		if service.lastDecision.Decision != DecisionReject || service.lastDecision.DecisionNote != nil {
			t.Errorf("decision input = %+v", service.lastDecision)
		}
	})

	t.Run("service validation error menjadi 422", func(t *testing.T) {
		service := &fakeUseCase{
			decideFn: func(context.Context, auth.Principal, string, DecisionInput) (CorrectionView, error) {
				return CorrectionView{}, &ValidationError{Fields: map[string]string{"decision_note": "Catatan keputusan wajib diisi saat menolak pengajuan."}}
			},
		}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		recorder := performRequest(router, http.MethodPost, "/api/v1/corrections/"+testCorrectionID+"/decision", `{"decision":"reject"}`, testToken)
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", recorder.Code)
		}
		body := decodeErrorEnvelope(t, recorder)
		if body.Error.Code != "VALIDATION_ERROR" || body.Error.Details.Fields["decision_note"] == "" {
			t.Errorf("error tidak sesuai: %+v", body.Error)
		}
	})

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "json rusak", body: `{"decision":`},
		{name: "field asing", body: `{"decision":"approve","extra":1}`},
		{name: "body kosong", body: ``},
	} {
		t.Run("decode error "+tc.name, func(t *testing.T) {
			service := &fakeUseCase{}
			router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
			recorder := performRequest(router, http.MethodPost, "/api/v1/corrections/"+testCorrectionID+"/decision", tc.body, testToken)
			if recorder.Code != http.StatusBadRequest || service.decideCalls != 0 {
				t.Errorf("status = %d calls=%d, want 400 dan 0", recorder.Code, service.decideCalls)
			}
		})
	}
}

func TestCorrectionErrorMapping(t *testing.T) {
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
		{name: "not pending", err: ErrNotPending, wantStatus: http.StatusConflict, wantCode: "CORRECTION_NOT_PENDING"},
		{name: "duplicate", err: ErrDuplicatePending, wantStatus: http.StatusConflict, wantCode: "DUPLICATE_CORRECTION"},
		{name: "not applicable", err: ErrNotApplicable, wantStatus: http.StatusConflict, wantCode: "CORRECTION_NOT_APPLICABLE"},
		{
			name:       "validation error",
			err:        &ValidationError{Fields: map[string]string{"reason": "Alasan wajib diisi."}},
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
			wantField:  "reason",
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
				getFn: func(context.Context, auth.Principal, string) (CorrectionView, error) {
					return CorrectionView{}, tc.err
				},
			}
			router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
			recorder := performRequest(router, http.MethodGet, "/api/v1/corrections/"+testCorrectionID, "", testToken)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, tc.wantCode)
			}
			if body.Error.Message == "" {
				t.Error("message kosong")
			}
			if tc.wantField != "" && body.Error.Details.Fields[tc.wantField] == "" {
				t.Errorf("details.fields[%q] kosong; body=%s", tc.wantField, recorder.Body.String())
			}
			if tc.leak != "" && strings.Contains(recorder.Body.String(), tc.leak) {
				t.Errorf("body membocorkan detail internal: %s", recorder.Body.String())
			}
		})
	}
}
