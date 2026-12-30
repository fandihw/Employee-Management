package correction

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"employee-management/backend/internal/auth"
)

func TestHistoriesHandler(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	view := HistoriesView{
		CorrectionID: testCorrectionID,
		Items: []HistoryItem{{
			ID: 1, Action: "created",
			Actor:     ActorSummary{ID: testCreatorID, Name: "Karyawan", Email: "k@example.com", Role: auth.RoleKaryawan},
			Changes:   json.RawMessage(`{"after":{"status":"menunggu"}}`),
			CreatedAt: now,
		}},
	}

	t.Run("sukses dan scope diteruskan", func(t *testing.T) {
		service := &fakeUseCase{historiesFn: func(context.Context, auth.Principal, string) (HistoriesView, error) {
			return view, nil
		}}
		principal := testPrincipal(auth.RoleKaryawan)
		router := newTestRouter(principal, service)
		rec := performRequest(router, http.MethodGet, "/api/v1/corrections/"+testCorrectionID+"/histories", "", testToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if service.historiesCalls != 1 || service.lastID != testCorrectionID || service.lastActor.User.ID != principal.User.ID {
			t.Errorf("Histories dipanggil %d id=%q actor=%q", service.historiesCalls, service.lastID, service.lastActor.User.ID)
		}
		if !strings.Contains(rec.Body.String(), `"action":"created"`) {
			t.Errorf("body tidak memuat riwayat: %s", rec.Body.String())
		}
	})

	t.Run("uuid invalid", func(t *testing.T) {
		service := &fakeUseCase{}
		router := newTestRouter(testPrincipal(auth.RoleAdminHR), service)
		rec := performRequest(router, http.MethodGet, "/api/v1/corrections/bukan-uuid/histories", "", testToken)
		if rec.Code != http.StatusNotFound || service.historiesCalls != 0 {
			t.Fatalf("status=%d calls=%d", rec.Code, service.historiesCalls)
		}
	})

	t.Run("tidak ditemukan/di luar scope", func(t *testing.T) {
		service := &fakeUseCase{historiesFn: func(context.Context, auth.Principal, string) (HistoriesView, error) {
			return HistoriesView{}, ErrNotFound
		}}
		router := newTestRouter(testPrincipal(auth.RoleManajer), service)
		rec := performRequest(router, http.MethodGet, "/api/v1/corrections/"+testCorrectionID+"/histories", "", testToken)
		if rec.Code != http.StatusNotFound || decodeErrorEnvelope(t, rec).Error.Code != "NOT_FOUND" {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}
