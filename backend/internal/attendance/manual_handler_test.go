package attendance

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"employee-management/backend/internal/auth"
)

func adminPrincipal() auth.Principal {
	principal := testPrincipal()
	principal.User.Role = auth.RoleAdminHR
	principal.User.Email = "admin@example.com"
	return principal
}

func managerPrincipal() auth.Principal {
	principal := testPrincipal()
	principal.User.Role = auth.RoleManajer
	return principal
}

func performJSON(router http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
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

func TestManualCorrectionAndAuditGates(t *testing.T) {
	admin := adminPrincipal()
	authStub := &stubAuthUseCase{principal: admin}
	service := &fakeUseCase{}
	router := newTestRouter(authStub, service)

	// Tanpa token dan password sementara sudah dicek; di sini uji role.
	for _, role := range []auth.Role{auth.RoleKaryawan, auth.RoleManajer} {
		principal := testPrincipal()
		principal.User.Role = role
		roleRouter := newTestRouter(&stubAuthUseCase{principal: principal}, &fakeUseCase{})
		rec := performJSON(roleRouter, http.MethodPost, "/api/v1/attendance/manual-corrections", `{}`, testToken)
		if rec.Code != http.StatusForbidden {
			t.Errorf("role %s manual status = %d, want 403", role, rec.Code)
		}
		rec = performJSON(roleRouter, http.MethodGet, "/api/v1/attendance/audit-logs", "", testToken)
		if rec.Code != http.StatusForbidden {
			t.Errorf("role %s audit status = %d, want 403", role, rec.Code)
		}
	}
	temp := adminPrincipal()
	temp.User.MustChangePassword = true
	tempRouter := newTestRouter(&stubAuthUseCase{principal: temp}, &fakeUseCase{})
	if rec := performJSON(tempRouter, http.MethodGet, "/api/v1/attendance/audit-logs", "", testToken); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "PASSWORD_CHANGE_REQUIRED") {
		t.Errorf("password sementara status = %d body=%s", rec.Code, rec.Body.String())
	}
	_ = router
}

func TestManualCorrectionHandlerSuccessAndErrors(t *testing.T) {
	admin := adminPrincipal()
	authStub := &stubAuthUseCase{principal: admin}
	result := ManualCorrectionResult{
		Action: ManualActionCreated,
		Attendance: AttendanceDetailView{
			ID:       "44444444-4444-4444-8444-444444444444",
			Employee: UserSummary{ID: "22222222-2222-4222-8222-222222222222", Name: "Karyawan", Email: "k@example.com", Role: "karyawan"},
			WorkDate: "2026-12-28", Status: StatusSudahCheckIn, Source: SourceManualCorrection,
		},
		AuditLog: AuditLogView{ID: 1, Action: AuditActionManual, Reason: "Koreksi"},
	}

	t.Run("created", func(t *testing.T) {
		service := &fakeUseCase{manualFn: func(context.Context, auth.Principal, ManualCorrectionInput) (ManualCorrectionResult, error) {
			return result, nil
		}}
		router := newTestRouter(authStub, service)
		body := `{"employee_id":"22222222-2222-4222-8222-222222222222","work_date":"2026-12-28","check_in_at":"2026-12-28T08:00:00+07:00","check_out_at":"2026-12-28T17:00:00+07:00","reason":"Koreksi"}`
		rec := performJSON(router, http.MethodPost, "/api/v1/attendance/manual-corrections", body, testToken)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Location"); got != "/api/v1/attendance/audit-logs?attendance_id=44444444-4444-4444-8444-444444444444" {
			t.Errorf("Location = %q", got)
		}
		if service.manualCalls != 1 || service.lastActor.User.Role != auth.RoleAdminHR ||
			service.lastManual.WorkDate != "2026-12-28" || service.lastManual.Reason != "Koreksi" ||
			service.lastManual.CheckInAt == nil || service.lastManual.CheckOutAt == nil {
			t.Errorf("input manual = %+v calls=%d", service.lastManual, service.manualCalls)
		}
	})

	t.Run("updated", func(t *testing.T) {
		result.Action = ManualActionUpdated
		service := &fakeUseCase{manualFn: func(context.Context, auth.Principal, ManualCorrectionInput) (ManualCorrectionResult, error) {
			return result, nil
		}}
		router := newTestRouter(authStub, service)
		body := `{"employee_id":"22222222-2222-4222-8222-222222222222","work_date":"2026-12-28","check_in_at":"2026-12-28T08:00:00+07:00","reason":"Koreksi"}`
		rec := performJSON(router, http.MethodPost, "/api/v1/attendance/manual-corrections", body, testToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("decode errors", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(authStub, service)
		for _, body := range []string{`{`, ``, `{"employee_id":"x","extra":1}`} {
			rec := performJSON(router, http.MethodPost, "/api/v1/attendance/manual-corrections", body, testToken)
			if rec.Code != http.StatusBadRequest || service.manualCalls != 0 {
				t.Errorf("body %q status = %d calls=%d", body, rec.Code, service.manualCalls)
			}
		}
	})

	t.Run("error mapping", func(t *testing.T) {
		cases := []struct {
			err  error
			http int
			code string
		}{
			{&ValidationError{Fields: map[string]string{"reason": "wajib"}}, http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
			{ErrForbidden, http.StatusForbidden, "FORBIDDEN"},
			{ErrEmployeeNotFound, http.StatusNotFound, "NOT_FOUND"},
			{ErrScheduleNotConfigured, http.StatusConflict, "SCHEDULE_NOT_CONFIGURED"},
			{errors.New("rahasia"), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR"},
		}
		for _, tc := range cases {
			local := tc
			service := &fakeUseCase{manualFn: func(context.Context, auth.Principal, ManualCorrectionInput) (ManualCorrectionResult, error) {
				return ManualCorrectionResult{}, local.err
			}}
			router := newTestRouter(authStub, service)
			rec := performJSON(router, http.MethodPost, "/api/v1/attendance/manual-corrections", `{}`, testToken)
			if rec.Code != local.http || !strings.Contains(rec.Body.String(), local.code) {
				t.Errorf("err %v status=%d body=%s", local.err, rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "rahasia") {
				t.Errorf("detail internal bocor: %s", rec.Body.String())
			}
		}
	})
}

func TestAuditLogsHandler(t *testing.T) {
	admin := adminPrincipal()
	authStub := &stubAuthUseCase{principal: admin}

	view := AuditLogListView{
		Items: []AuditLogView{{
			ID: 1, Action: AuditActionManual, Reason: "Koreksi",
			CreatedAt: time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC),
		}},
		Pagination: Pagination{Page: 1, PerPage: 10, TotalItems: 1, TotalPages: 1},
		Filter:     AuditLogFilterView{Timezone: "Asia/Jakarta"},
	}

	t.Run("default dan filter valid", func(t *testing.T) {
		service := &fakeUseCase{auditLogsFn: func(context.Context, auth.Principal, AuditLogFilter) (AuditLogListView, error) {
			return view, nil
		}}
		router := newTestRouter(authStub, service)
		rec := performJSON(router, http.MethodGet, "/api/v1/attendance/audit-logs", "", testToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if service.auditCalls != 1 || service.lastAuditFilter != (AuditLogFilter{Page: 1, PerPage: 10}) {
			t.Errorf("filter default = %+v", service.lastAuditFilter)
		}

		query := "?employee_id=22222222-2222-4222-8222-222222222222&attendance_id=44444444-4444-4444-8444-444444444444&action=koreksi_manual&from=2026-12-01&to=2026-12-31&page=2&per_page=5"
		rec = performJSON(router, http.MethodGet, "/api/v1/attendance/audit-logs"+query, "", testToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		want := AuditLogFilter{
			EmployeeID:   "22222222-2222-4222-8222-222222222222",
			AttendanceID: "44444444-4444-4444-8444-444444444444",
			Action:       AuditActionManual, From: "2026-12-01", To: "2026-12-31", Page: 2, PerPage: 5,
		}
		if service.lastAuditFilter != want {
			t.Errorf("filter = %+v, want %+v", service.lastAuditFilter, want)
		}
	})

	t.Run("validasi query", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(authStub, service)
		rec := performJSON(router, http.MethodGet,
			"/api/v1/attendance/audit-logs?employee_id=x&attendance_id=y&action=lain&from=2026-02-30&to=2026-12-01&page=0&per_page=101",
			"", testToken)
		if rec.Code != http.StatusUnprocessableEntity || service.auditCalls != 0 {
			t.Fatalf("status=%d calls=%d body=%s", rec.Code, service.auditCalls, rec.Body.String())
		}
		for _, field := range []string{"employee_id", "attendance_id", "action", "from", "page", "per_page"} {
			if !strings.Contains(rec.Body.String(), `"`+field+`"`) {
				t.Errorf("field %s tidak ada di error: %s", field, rec.Body.String())
			}
		}
		rec = performJSON(router, http.MethodGet, "/api/v1/attendance/audit-logs?from=2026-12-31&to=2026-12-01", "", testToken)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"to"`) {
			t.Errorf("from > to status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("error mapping", func(t *testing.T) {
		for _, tc := range []struct {
			err  error
			code string
			http int
		}{
			{ErrForbidden, "FORBIDDEN", http.StatusForbidden},
			{ErrScheduleNotConfigured, "SCHEDULE_NOT_CONFIGURED", http.StatusConflict},
			{errors.New("rahasia"), "INTERNAL_SERVER_ERROR", http.StatusInternalServerError},
		} {
			local := tc
			service := &fakeUseCase{auditLogsFn: func(context.Context, auth.Principal, AuditLogFilter) (AuditLogListView, error) {
				return AuditLogListView{}, local.err
			}}
			router := newTestRouter(authStub, service)
			rec := performJSON(router, http.MethodGet, "/api/v1/attendance/audit-logs", "", testToken)
			if rec.Code != local.http || !strings.Contains(rec.Body.String(), local.code) {
				t.Errorf("err %v status=%d body=%s", local.err, rec.Code, rec.Body.String())
			}
		}
	})
}
