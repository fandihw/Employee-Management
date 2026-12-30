package schedule

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"employee-management/backend/internal/auth"
)

func TestListIndividualRouteAccess(t *testing.T) {
	cases := []struct {
		name   string
		role   auth.Role
		status int
	}{
		{name: "admin", role: auth.RoleAdminHR, status: http.StatusOK},
		{name: "manajer", role: auth.RoleManajer, status: http.StatusOK},
		{name: "karyawan", role: auth.RoleKaryawan, status: http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotActor auth.Principal
			fake := &fakeUseCase{
				listIndFn: func(_ context.Context, actor auth.Principal) (IndividualListView, error) {
					gotActor = actor
					return IndividualListView{Items: []IndividualListItem{}, Timezone: "Asia/Jakarta"}, nil
				},
			}
			router := setupRouter(fake, testPrincipal(tc.role, false))
			recorder := perform(router, http.MethodGet, "/api/v1/work-schedules/individual", "", true)
			if recorder.Code != tc.status {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.status, recorder.Body.String())
			}
			if tc.status == http.StatusOK && gotActor.User.Role != tc.role {
				t.Errorf("actor role = %q, want %q", gotActor.User.Role, tc.role)
			}
		})
	}
}

func TestAuditLogsRoute(t *testing.T) {
	t.Run("hanya admin", func(t *testing.T) {
		fake := &fakeUseCase{}
		router := setupRouter(fake, testPrincipal(auth.RoleManajer, false))
		recorder := perform(router, http.MethodGet, "/api/v1/work-schedules/audit-logs", "", true)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403; body=%s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("admin menerima filter yang diparse", func(t *testing.T) {
		var gotFilter AuditLogFilter
		fake := &fakeUseCase{
			auditFn: func(_ context.Context, _ auth.Principal, filter AuditLogFilter) (AuditLogListView, error) {
				gotFilter = filter
				return AuditLogListView{Items: []AuditLogView{}}, nil
			},
		}
		router := setupRouter(fake, testPrincipal(auth.RoleAdminHR, false))
		recorder := perform(router, http.MethodGet, "/api/v1/work-schedules/audit-logs?scope=individual&page=2&per_page=5", "", true)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if gotFilter.Scope != "individual" || gotFilter.Page != 2 || gotFilter.PerPage != 5 {
			t.Errorf("filter diteruskan tidak sesuai: %+v", gotFilter)
		}
	})

	t.Run("scope tidak valid 422", func(t *testing.T) {
		fake := &fakeUseCase{}
		router := setupRouter(fake, testPrincipal(auth.RoleAdminHR, false))
		recorder := perform(router, http.MethodGet, "/api/v1/work-schedules/audit-logs?scope=semua", "", true)
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422; body=%s", recorder.Code, recorder.Body.String())
		}
		var body struct {
			Error struct {
				Details struct {
					Fields map[string]string `json:"fields"`
				} `json:"details"`
			} `json:"error"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body.Error.Details.Fields["scope"] == "" {
			t.Errorf("details.fields.scope kosong: %s", recorder.Body.String())
		}
	})
}
