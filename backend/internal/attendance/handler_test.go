package attendance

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

	"employee-management/backend/internal/auth"
)

const testToken = "abababababababababababababababababababababababababababababababab"

type stubAuthUseCase struct {
	principal         auth.Principal
	authenticateErr   error
	authenticateCalls int
}

func (s *stubAuthUseCase) Login(context.Context, string, string) (auth.LoginResult, error) {
	return auth.LoginResult{}, nil
}

func (s *stubAuthUseCase) Profile(context.Context, string) (auth.Profile, error) {
	return auth.Profile{}, nil
}
func (s *stubAuthUseCase) Authenticate(context.Context, string) (auth.Principal, error) {
	s.authenticateCalls++
	if s.authenticateErr != nil {
		return auth.Principal{}, s.authenticateErr
	}
	return s.principal, nil
}

func (s *stubAuthUseCase) Logout(context.Context, string) error { return nil }

func (s *stubAuthUseCase) ChangePassword(context.Context, string, string, string, string) error {
	return nil
}

type fakeUseCase struct {
	todayFn     func(ctx context.Context, userID string) (TodayView, error)
	checkInFn   func(ctx context.Context, userID string) (TodayView, error)
	checkOutFn  func(ctx context.Context, userID string) (TodayView, error)
	historyFn   func(ctx context.Context, userID string, filter HistoryFilter) (HistoryView, error)
	manualFn    func(ctx context.Context, actor auth.Principal, input ManualCorrectionInput) (ManualCorrectionResult, error)
	auditLogsFn func(ctx context.Context, actor auth.Principal, filter AuditLogFilter) (AuditLogListView, error)
	recordsFn   func(ctx context.Context, actor auth.Principal, filter RecordsFilter) (RecordsListView, error)
	recordDetFn func(ctx context.Context, actor auth.Principal, attendanceID string) (RecordDetailView, error)

	todayCalls      int
	recordsCalls    int
	recordDetCalls  int
	checkInCalls    int
	checkOutCalls   int
	historyCalls    int
	manualCalls     int
	auditCalls      int
	lastUserID      string
	lastFilter      HistoryFilter
	lastActor       auth.Principal
	lastManual      ManualCorrectionInput
	lastAuditFilter AuditLogFilter
}

func (f *fakeUseCase) Today(ctx context.Context, userID string) (TodayView, error) {
	f.todayCalls++
	f.lastUserID = userID
	if f.todayFn != nil {
		return f.todayFn(ctx, userID)
	}
	return TodayView{}, nil
}

func (f *fakeUseCase) CheckIn(ctx context.Context, userID string) (TodayView, error) {
	f.checkInCalls++
	f.lastUserID = userID
	if f.checkInFn != nil {
		return f.checkInFn(ctx, userID)
	}
	return TodayView{}, nil
}

func (f *fakeUseCase) CheckOut(ctx context.Context, userID string) (TodayView, error) {
	f.checkOutCalls++
	f.lastUserID = userID
	if f.checkOutFn != nil {
		return f.checkOutFn(ctx, userID)
	}
	return TodayView{}, nil
}

func (f *fakeUseCase) History(ctx context.Context, userID string, filter HistoryFilter) (HistoryView, error) {
	f.historyCalls++
	f.lastUserID = userID
	f.lastFilter = filter
	if f.historyFn != nil {
		return f.historyFn(ctx, userID, filter)
	}
	return HistoryView{}, nil
}

func (f *fakeUseCase) ManualCorrection(ctx context.Context, actor auth.Principal, input ManualCorrectionInput) (ManualCorrectionResult, error) {
	f.manualCalls++
	f.lastActor = actor
	f.lastManual = input
	if f.manualFn != nil {
		return f.manualFn(ctx, actor, input)
	}
	return ManualCorrectionResult{}, nil
}

func (f *fakeUseCase) AuditLogs(ctx context.Context, actor auth.Principal, filter AuditLogFilter) (AuditLogListView, error) {
	f.auditCalls++
	f.lastActor = actor
	f.lastAuditFilter = filter
	if f.auditLogsFn != nil {
		return f.auditLogsFn(ctx, actor, filter)
	}
	return AuditLogListView{}, nil
}

func (f *fakeUseCase) Records(ctx context.Context, actor auth.Principal, filter RecordsFilter) (RecordsListView, error) {
	f.recordsCalls++
	f.lastActor = actor
	if f.recordsFn != nil {
		return f.recordsFn(ctx, actor, filter)
	}
	return RecordsListView{}, nil
}

func (f *fakeUseCase) RecordDetail(ctx context.Context, actor auth.Principal, attendanceID string) (RecordDetailView, error) {
	f.recordDetCalls++
	f.lastActor = actor
	if f.recordDetFn != nil {
		return f.recordDetFn(ctx, actor, attendanceID)
	}
	return RecordDetailView{}, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func jakartaLocation(t *testing.T) *time.Location {
	t.Helper()
	location, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}
	return location
}

func testPrincipal() auth.Principal {
	return auth.Principal{
		User: auth.User{
			ID:     "11111111-1111-1111-1111-111111111111",
			Name:   "Karyawan Demo",
			Email:  "karyawan@example.com",
			Role:   auth.RoleKaryawan,
			Status: auth.StatusActive,
		},
		SessionID: "22222222-2222-2222-2222-222222222222",
		ExpiresAt: time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC),
	}
}

func baseView(t *testing.T) TodayView {
	t.Helper()
	workStart := time.Date(2026, 12, 29, 8, 5, 0, 0, jakartaLocation(t))
	return TodayView{
		WorkDate:    "2026-12-29",
		ServerTime:  workStart,
		Timezone:    "Asia/Jakarta",
		IsWorkday:   true,
		Status:      StatusBelumCheckIn,
		CanCheckIn:  true,
		CanCheckOut: false,
		Schedule: ScheduleView{
			ID:                   "33333333-3333-3333-3333-333333333333",
			Scope:                ScopeOrganization,
			WorkStart:            "08:00",
			WorkEnd:              "17:00",
			LateToleranceMinutes: 15,
			LateAfter:            "08:15",
			WorkDays:             []int16{1, 2, 3, 4, 5},
			Timezone:             "Asia/Jakarta",
			EffectiveFrom:        "2026-01-01",
		},
	}
}

func newTestRouter(authUseCase *stubAuthUseCase, service UseCase) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := testLogger()
	authHandler := auth.NewHandler(authUseCase, logger)
	attendanceHandler := NewHandler(service, logger)

	router := gin.New()
	attendanceHandler.RegisterRoutes(router.Group("/api/v1"), authHandler)
	return router
}

func performRequest(router *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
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

func TestAttendanceRoutesRequireValidSessionAndChangedPassword(t *testing.T) {
	endpoints := []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/api/v1/attendance/today"},
		{method: http.MethodGet, path: "/api/v1/attendance/history"},
		{method: http.MethodPost, path: "/api/v1/attendance/check-in"},
		{method: http.MethodPost, path: "/api/v1/attendance/check-out"},
	}

	t.Run("missing token", func(t *testing.T) {
		authStub := &stubAuthUseCase{principal: testPrincipal()}
		service := &fakeUseCase{todayFn: func(context.Context, string) (TodayView, error) { return TodayView{}, nil }}
		router := newTestRouter(authStub, service)

		for _, endpoint := range endpoints {
			recorder := performRequest(router, endpoint.method, endpoint.path, "")
			if recorder.Code != http.StatusUnauthorized {
				t.Errorf("%s %s status = %d, want 401", endpoint.method, endpoint.path, recorder.Code)
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != "UNAUTHORIZED" {
				t.Errorf("%s %s code = %q, want UNAUTHORIZED", endpoint.method, endpoint.path, body.Error.Code)
			}
		}
		if service.todayCalls+service.checkInCalls+service.checkOutCalls+service.historyCalls != 0 {
			t.Error("service tidak boleh dipanggil tanpa sesi valid")
		}
	})

	t.Run("invalid session", func(t *testing.T) {
		authStub := &stubAuthUseCase{authenticateErr: auth.ErrInvalidSession}
		service := &fakeUseCase{}
		router := newTestRouter(authStub, service)

		recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/today", testToken)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", recorder.Code)
		}
		if service.todayCalls != 0 {
			t.Error("service tidak boleh dipanggil saat sesi tidak valid")
		}
	})

	t.Run("temporary password blocked", func(t *testing.T) {
		principal := testPrincipal()
		principal.User.MustChangePassword = true
		authStub := &stubAuthUseCase{principal: principal}
		service := &fakeUseCase{}
		router := newTestRouter(authStub, service)

		for _, endpoint := range endpoints {
			recorder := performRequest(router, endpoint.method, endpoint.path, testToken)
			if recorder.Code != http.StatusForbidden {
				t.Errorf("%s %s status = %d, want 403; body=%s", endpoint.method, endpoint.path, recorder.Code, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != "PASSWORD_CHANGE_REQUIRED" {
				t.Errorf("%s %s code = %q, want PASSWORD_CHANGE_REQUIRED", endpoint.method, endpoint.path, body.Error.Code)
			}
		}
		if service.todayCalls+service.checkInCalls+service.checkOutCalls+service.historyCalls != 0 {
			t.Errorf("service tidak boleh dipanggil sebelum password sementara diganti")
		}
	})
}

func TestTodaySuccess(t *testing.T) {
	authStub := &stubAuthUseCase{principal: testPrincipal()}
	view := baseView(t)
	service := &fakeUseCase{
		todayFn: func(context.Context, string) (TodayView, error) {
			return view, nil
		},
	}
	router := newTestRouter(authStub, service)

	recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/today", testToken)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if service.todayCalls != 1 || service.lastUserID != testPrincipal().User.ID {
		t.Errorf("service Today dipanggil %d kali dengan user %q", service.todayCalls, service.lastUserID)
	}

	var body struct {
		Data TodayView `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v; body=%s", err, recorder.Body.String())
	}
	if body.Data.Status != StatusBelumCheckIn || !body.Data.IsWorkday || !body.Data.CanCheckIn || body.Data.CanCheckOut {
		t.Errorf("data status/flags tidak sesuai: %+v", body.Data)
	}
	if body.Data.CheckInAt != nil || body.Data.CheckOutAt != nil {
		t.Errorf("check_in_at/check_out_at harus null: %+v", body.Data)
	}
	if body.Data.Schedule.LateAfter != "08:15" || body.Data.Schedule.WorkStart != "08:00" || body.Data.Schedule.WorkEnd != "17:00" {
		t.Errorf("schedule tidak sesuai: %+v", body.Data.Schedule)
	}
	if !strings.Contains(recorder.Body.String(), `"status":"belum_check_in"`) {
		t.Errorf("body tidak memuat status belum_check_in: %s", recorder.Body.String())
	}
}

func TestCheckInAndCheckOutSuccess(t *testing.T) {
	authStub := &stubAuthUseCase{principal: testPrincipal()}
	location := jakartaLocation(t)
	checkInAt := time.Date(2026, 12, 29, 8, 5, 0, 0, location)
	checkOutAt := time.Date(2026, 12, 29, 17, 0, 0, 0, location)

	checkedInView := baseView(t)
	checkedInView.Status = StatusSudahCheckIn
	checkedInView.CanCheckIn = false
	checkedInView.CanCheckOut = true
	checkedInView.CheckInAt = &checkInAt

	checkedOutView := checkedInView
	checkedOutView.CanCheckOut = false
	checkedOutView.CheckOutAt = &checkOutAt

	service := &fakeUseCase{
		checkInFn: func(context.Context, string) (TodayView, error) {
			return checkedInView, nil
		},
		checkOutFn: func(context.Context, string) (TodayView, error) {
			return checkedOutView, nil
		},
	}
	router := newTestRouter(authStub, service)

	recorder := performRequest(router, http.MethodPost, "/api/v1/attendance/check-in", testToken)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("check-in status = %d, want 201; body=%s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Location"); got != "/api/v1/attendance/today" {
		t.Errorf("Location = %q, want /api/v1/attendance/today", got)
	}
	if service.checkInCalls != 1 || service.lastUserID != testPrincipal().User.ID {
		t.Errorf("service CheckIn dipanggil %d kali dengan user %q", service.checkInCalls, service.lastUserID)
	}
	var checkInBody struct {
		Data TodayView `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &checkInBody); err != nil {
		t.Fatalf("decode body check-in: %v", err)
	}
	if checkInBody.Data.Status != StatusSudahCheckIn || checkInBody.Data.CheckInAt == nil || !checkInBody.Data.CanCheckOut {
		t.Errorf("data check-in tidak sesuai: %+v", checkInBody.Data)
	}

	recorder = performRequest(router, http.MethodPost, "/api/v1/attendance/check-out", testToken)
	if recorder.Code != http.StatusOK {
		t.Fatalf("check-out status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if service.checkOutCalls != 1 {
		t.Errorf("service CheckOut dipanggil %d kali, want 1", service.checkOutCalls)
	}
	var checkOutBody struct {
		Data TodayView `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &checkOutBody); err != nil {
		t.Fatalf("decode body check-out: %v", err)
	}
	if checkOutBody.Data.Status != StatusSudahCheckIn || checkOutBody.Data.CheckOutAt == nil || checkOutBody.Data.CanCheckOut {
		t.Errorf("data check-out tidak sesuai: %+v", checkOutBody.Data)
	}
}

func sampleHistoryView(t *testing.T) HistoryView {
	t.Helper()
	location := jakartaLocation(t)
	checkIn := time.Date(2026, 12, 29, 8, 16, 0, 0, location)
	checkOut := time.Date(2026, 12, 29, 17, 5, 0, 0, location)
	return HistoryView{
		Items: []HistoryItem{
			{
				ID:            "44444444-4444-4444-4444-444444444444",
				WorkDate:      "2026-12-29",
				CheckInAt:     checkIn,
				CheckOutAt:    &checkOut,
				Status:        StatusTerlambat,
				HasCorrection: true,
			},
		},
		Pagination: Pagination{
			Page:        1,
			PerPage:     10,
			TotalItems:  1,
			TotalPages:  1,
			HasPrevious: false,
			HasNext:     false,
		},
		Filter: HistoryFilterView{Timezone: "Asia/Jakarta"},
	}
}

func TestHistoryDefaultResponse(t *testing.T) {
	authStub := &stubAuthUseCase{principal: testPrincipal()}
	view := sampleHistoryView(t)
	service := &fakeUseCase{
		historyFn: func(context.Context, string, HistoryFilter) (HistoryView, error) {
			return view, nil
		},
	}
	router := newTestRouter(authStub, service)

	recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/history", testToken)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if service.historyCalls != 1 || service.lastUserID != testPrincipal().User.ID {
		t.Errorf("service History dipanggil %d kali dengan user %q", service.historyCalls, service.lastUserID)
	}
	if service.lastFilter != (HistoryFilter{Page: 1, PerPage: 10}) {
		t.Errorf("filter default = %+v, want page=1 per_page=10 tanpa filter tanggal", service.lastFilter)
	}

	var body struct {
		Data HistoryView `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v; body=%s", err, recorder.Body.String())
	}
	if len(body.Data.Items) != 1 {
		t.Fatalf("jumlah item = %d, want 1", len(body.Data.Items))
	}
	item := body.Data.Items[0]
	if item.WorkDate != "2026-12-29" || item.Status != StatusTerlambat || !item.HasCorrection || item.CheckOutAt == nil {
		t.Errorf("item riwayat tidak sesuai: %+v", item)
	}
	if body.Data.Pagination.Page != 1 || body.Data.Pagination.PerPage != 10 || body.Data.Pagination.TotalItems != 1 || body.Data.Pagination.TotalPages != 1 {
		t.Errorf("pagination tidak sesuai: %+v", body.Data.Pagination)
	}
	if body.Data.Filter.Timezone != "Asia/Jakarta" || body.Data.Filter.Month != nil || body.Data.Filter.From != nil || body.Data.Filter.To != nil {
		t.Errorf("filter respons tidak sesuai: %+v", body.Data.Filter)
	}
	if strings.Contains(recorder.Body.String(), "password_hash") {
		t.Errorf("body tidak boleh memuat data internal: %s", recorder.Body.String())
	}
}

func TestHistoryQueryParsing(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  HistoryFilter
	}{
		{
			name:  "month and pagination",
			query: "?month=2026-12&page=2&per_page=5",
			want:  HistoryFilter{Month: "2026-12", Page: 2, PerPage: 5},
		},
		{
			name:  "inclusive date range",
			query: "?from=2026-12-01&to=2026-12-15&page=1&per_page=100",
			want:  HistoryFilter{From: "2026-12-01", To: "2026-12-15", Page: 1, PerPage: 100},
		},
		{
			name:  "same day range",
			query: "?from=2026-12-01&to=2026-12-01&page=3&per_page=1",
			want:  HistoryFilter{From: "2026-12-01", To: "2026-12-01", Page: 3, PerPage: 1},
		},
		{
			name:  "page only",
			query: "?page=2",
			want:  HistoryFilter{Page: 2, PerPage: 10},
		},
		{
			name:  "per page only",
			query: "?per_page=25",
			want:  HistoryFilter{Page: 1, PerPage: 25},
		},
		{
			name:  "unknown params ignored and user_id not trusted",
			query: "?user_id=99999999-9999-9999-9999-999999999999&debug=true",
			want:  HistoryFilter{Page: 1, PerPage: 10},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			authStub := &stubAuthUseCase{principal: testPrincipal()}
			service := &fakeUseCase{}
			router := newTestRouter(authStub, service)

			recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/history"+tc.query, testToken)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
			}
			if service.historyCalls != 1 {
				t.Fatalf("service History dipanggil %d kali, want 1", service.historyCalls)
			}
			if service.lastFilter != tc.want {
				t.Errorf("filter = %+v, want %+v", service.lastFilter, tc.want)
			}
			if service.lastUserID != testPrincipal().User.ID {
				t.Errorf("user id yang diteruskan = %q, want dari principal %q", service.lastUserID, testPrincipal().User.ID)
			}
		})
	}
}

func TestHistoryValidationErrors(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantFields []string
	}{
		{name: "month 13", query: "?month=2026-13", wantFields: []string{"month"}},
		{name: "month without leading zero", query: "?month=2026-1", wantFields: []string{"month"}},
		{name: "month year zero", query: "?month=0000-01", wantFields: []string{"month"}},
		{name: "month combined with range", query: "?month=2026-12&from=2026-12-01&to=2026-12-31", wantFields: []string{"month"}},
		{name: "month combined with partial range", query: "?month=2026-12&from=2026-12-01", wantFields: []string{"month"}},
		{name: "from without to", query: "?from=2026-12-01", wantFields: []string{"to"}},
		{name: "to without from", query: "?to=2026-12-31", wantFields: []string{"from"}},
		{name: "nonexistent calendar date", query: "?from=2026-02-30&to=2026-03-01", wantFields: []string{"from"}},
		{name: "to before from", query: "?from=2026-12-10&to=2026-12-01", wantFields: []string{"to"}},
		{name: "page zero", query: "?page=0", wantFields: []string{"page"}},
		{name: "page not number", query: "?page=abc", wantFields: []string{"page"}},
		{name: "page overflow", query: "?page=99999999999999", wantFields: []string{"page"}},
		{name: "per page zero", query: "?per_page=0", wantFields: []string{"per_page"}},
		{name: "per page above max", query: "?per_page=101", wantFields: []string{"per_page"}},
		{name: "per page not number", query: "?per_page=abc", wantFields: []string{"per_page"}},
		{
			name:       "multiple pagination errors",
			query:      "?from=2026-12-01&to=2026-12-31&page=0&per_page=101",
			wantFields: []string{"page", "per_page"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			authStub := &stubAuthUseCase{principal: testPrincipal()}
			service := &fakeUseCase{}
			router := newTestRouter(authStub, service)

			recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/history"+tc.query, testToken)
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422; body=%s", recorder.Code, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != "VALIDATION_ERROR" {
				t.Errorf("error.code = %q, want VALIDATION_ERROR", body.Error.Code)
			}
			if len(body.Error.Details.Fields) != len(tc.wantFields) {
				t.Errorf("jumlah field error = %d, want %d; fields=%v", len(body.Error.Details.Fields), len(tc.wantFields), body.Error.Details.Fields)
			}
			for _, field := range tc.wantFields {
				if body.Error.Details.Fields[field] == "" {
					t.Errorf("details.fields[%q] kosong; body=%s", field, recorder.Body.String())
				}
			}
			if service.historyCalls != 0 {
				t.Errorf("service History dipanggil %d kali, want 0", service.historyCalls)
			}
		})
	}
}

func TestAttendanceErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		setup      func(*fakeUseCase)
		wantStatus int
		wantCode   string
		leak       string
	}{
		{
			name:   "schedule not configured",
			method: http.MethodGet,
			path:   "/api/v1/attendance/today",
			setup: func(f *fakeUseCase) {
				f.todayFn = func(context.Context, string) (TodayView, error) { return TodayView{}, ErrScheduleNotConfigured }
			},
			wantStatus: http.StatusConflict,
			wantCode:   "SCHEDULE_NOT_CONFIGURED",
		},
		{
			name:   "non working day",
			method: http.MethodPost,
			path:   "/api/v1/attendance/check-in",
			setup: func(f *fakeUseCase) {
				f.checkInFn = func(context.Context, string) (TodayView, error) { return TodayView{}, ErrNonWorkingDay }
			},
			wantStatus: http.StatusConflict,
			wantCode:   "NON_WORKING_DAY",
		},
		{
			name:   "already checked in",
			method: http.MethodPost,
			path:   "/api/v1/attendance/check-in",
			setup: func(f *fakeUseCase) {
				f.checkInFn = func(context.Context, string) (TodayView, error) { return TodayView{}, ErrAlreadyCheckedIn }
			},
			wantStatus: http.StatusConflict,
			wantCode:   "ALREADY_CHECKED_IN",
		},
		{
			name:   "not checked in",
			method: http.MethodPost,
			path:   "/api/v1/attendance/check-out",
			setup: func(f *fakeUseCase) {
				f.checkOutFn = func(context.Context, string) (TodayView, error) { return TodayView{}, ErrNotCheckedIn }
			},
			wantStatus: http.StatusConflict,
			wantCode:   "NOT_CHECKED_IN",
		},
		{
			name:   "already checked out",
			method: http.MethodPost,
			path:   "/api/v1/attendance/check-out",
			setup: func(f *fakeUseCase) {
				f.checkOutFn = func(context.Context, string) (TodayView, error) { return TodayView{}, ErrAlreadyCheckedOut }
			},
			wantStatus: http.StatusConflict,
			wantCode:   "ALREADY_CHECKED_OUT",
		},
		{
			name:   "unexpected error does not leak",
			method: http.MethodPost,
			path:   "/api/v1/attendance/check-in",
			setup: func(f *fakeUseCase) {
				f.checkInFn = func(context.Context, string) (TodayView, error) {
					return TodayView{}, errors.New("detail internal rahasia")
				}
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
			leak:       "detail internal rahasia",
		},
		{
			name:   "history unexpected error does not leak",
			method: http.MethodGet,
			path:   "/api/v1/attendance/history",
			setup: func(f *fakeUseCase) {
				f.historyFn = func(context.Context, string, HistoryFilter) (HistoryView, error) {
					return HistoryView{}, errors.New("riwayat internal rahasia")
				}
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
			leak:       "riwayat internal rahasia",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			authStub := &stubAuthUseCase{principal: testPrincipal()}
			service := &fakeUseCase{}
			tc.setup(service)
			router := newTestRouter(authStub, service)

			recorder := performRequest(router, tc.method, tc.path, testToken)
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", body.Error.Code, tc.wantCode)
			}
			if body.Error.Message == "" {
				t.Error("error.message kosong")
			}
			if tc.leak != "" && strings.Contains(recorder.Body.String(), tc.leak) {
				t.Errorf("body membocorkan detail internal: %s", recorder.Body.String())
			}
		})
	}
}
