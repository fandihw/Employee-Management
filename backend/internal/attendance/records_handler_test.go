package attendance

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"employee-management/backend/internal/auth"
)

func TestRecordsRouteRoleAndFilterParsing(t *testing.T) {
	staff := testPrincipal()
	admin := testPrincipal()
	admin.User.Role = auth.RoleAdminHR

	t.Run("karyawan ditolak 403 dan service tidak dipanggil", func(t *testing.T) {
		fake := &fakeUseCase{}
		router := newTestRouter(&stubAuthUseCase{principal: staff}, fake)

		recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/records", testToken)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403; body=%s", recorder.Code, recorder.Body.String())
		}
		if fake.recordsCalls != 0 {
			t.Errorf("Records dipanggil %d kali, want 0", fake.recordsCalls)
		}
	})

	t.Run("admin meneruskan filter yang sudah diparse", func(t *testing.T) {
		var gotFilter RecordsFilter
		fake := &fakeUseCase{
			recordsFn: func(_ context.Context, _ auth.Principal, filter RecordsFilter) (RecordsListView, error) {
				gotFilter = filter
				return RecordsListView{Items: []RecordItem{}}, nil
			},
		}
		router := newTestRouter(&stubAuthUseCase{principal: admin}, fake)

		path := "/api/v1/attendance/records?search=rohan&from=2026-12-01&to=2026-12-31&status=terlambat&corrected=true&page=2&per_page=25&team_id=44444444-4444-4444-4444-444444444444"
		recorder := performRequest(router, http.MethodGet, path, testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if gotFilter.Search != "rohan" || gotFilter.From != "2026-12-01" || gotFilter.To != "2026-12-31" ||
			gotFilter.Status != StatusTerlambat || !gotFilter.Corrected || gotFilter.Page != 2 || gotFilter.PerPage != 25 ||
			gotFilter.TeamID != "44444444-4444-4444-4444-444444444444" {
			t.Errorf("filter diteruskan tidak sesuai: %+v", gotFilter)
		}
	})

	t.Run("parameter tidak valid menghasilkan 422 dengan details.fields", func(t *testing.T) {
		fake := &fakeUseCase{}
		router := newTestRouter(&stubAuthUseCase{principal: admin}, fake)

		recorder := performRequest(router, http.MethodGet,
			"/api/v1/attendance/records?status=belum_check_in&from=2026-13-01&team_id=abc&corrected=ya&page=0", testToken)
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422; body=%s", recorder.Code, recorder.Body.String())
		}
		var body errorEnvelopeForTest
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		for _, field := range []string{"status", "from", "team_id", "corrected", "page"} {
			if body.Error.Details.Fields[field] == "" {
				t.Errorf("details.fields[%q] kosong; fields=%v", field, body.Error.Details.Fields)
			}
		}
		if fake.recordsCalls != 0 {
			t.Errorf("Records dipanggil %d kali, want 0", fake.recordsCalls)
		}
	})
}

func TestRecordDetailRoute(t *testing.T) {
	staff := testPrincipal()

	t.Run("meneruskan id ke service", func(t *testing.T) {
		var gotID string
		fake := &fakeUseCase{
			recordDetFn: func(_ context.Context, _ auth.Principal, id string) (RecordDetailView, error) {
				gotID = id
				return RecordDetailView{Attendance: RecordDetailAttendance{ID: id}}, nil
			},
		}
		router := newTestRouter(&stubAuthUseCase{principal: staff}, fake)

		recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/records/abc-123", testToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if gotID != "abc-123" {
			t.Errorf("id diteruskan = %q, want abc-123", gotID)
		}
	})

	t.Run("tidak ditemukan dipetakan 404 NOT_FOUND", func(t *testing.T) {
		fake := &fakeUseCase{
			recordDetFn: func(context.Context, auth.Principal, string) (RecordDetailView, error) {
				return RecordDetailView{}, errAttendanceNotFound
			},
		}
		router := newTestRouter(&stubAuthUseCase{principal: staff}, fake)

		recorder := performRequest(router, http.MethodGet, "/api/v1/attendance/records/abc-123", testToken)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404; body=%s", recorder.Code, recorder.Body.String())
		}
		body := decodeErrorEnvelope(t, recorder)
		if body.Error.Code != "NOT_FOUND" {
			t.Errorf("error.code = %q, want NOT_FOUND", body.Error.Code)
		}
	})
}
