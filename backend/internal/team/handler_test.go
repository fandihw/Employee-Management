package team

import (
	"bytes"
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
	"employee-management/backend/internal/response"
)

const (
	testToken   = "abababababababababababababababababababababababababababababababab"
	testTeamID  = "44444444-4444-4444-8444-444444444444"
	testAdminID = "11111111-1111-4111-8111-111111111111"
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
	createFn      func(context.Context, auth.Principal, Input) (TeamView, error)
	listFn        func(context.Context, auth.Principal, ListFilter) (ListView, error)
	listMembersFn func(context.Context, auth.Principal, ListFilter) (MemberListView, error)
	getFn         func(context.Context, auth.Principal, string) (TeamView, error)
	updateFn      func(context.Context, auth.Principal, string, Input) (TeamView, error)
	deleteFn      func(context.Context, auth.Principal, string) (DeleteView, error)

	calls           int
	lastID          string
	lastFilter      ListFilter
	lastMemberActor auth.Principal
	memberCalls     int
}

func (f *fakeUseCase) Create(ctx context.Context, actor auth.Principal, input Input) (TeamView, error) {
	f.calls++
	if f.createFn != nil {
		return f.createFn(ctx, actor, input)
	}
	return TeamView{}, nil
}
func (f *fakeUseCase) List(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error) {
	f.calls++
	f.lastFilter = filter
	if f.listFn != nil {
		return f.listFn(ctx, actor, filter)
	}
	return ListView{}, nil
}
func (f *fakeUseCase) ListMembers(ctx context.Context, actor auth.Principal, filter ListFilter) (MemberListView, error) {
	f.calls++
	f.memberCalls++
	f.lastMemberActor = actor
	f.lastFilter = filter
	if f.listMembersFn != nil {
		return f.listMembersFn(ctx, actor, filter)
	}
	return MemberListView{}, nil
}
func (f *fakeUseCase) Get(ctx context.Context, actor auth.Principal, id string) (TeamView, error) {
	f.calls++
	f.lastID = id
	if f.getFn != nil {
		return f.getFn(ctx, actor, id)
	}
	return TeamView{}, nil
}
func (f *fakeUseCase) Update(ctx context.Context, actor auth.Principal, id string, input Input) (TeamView, error) {
	f.calls++
	f.lastID = id
	if f.updateFn != nil {
		return f.updateFn(ctx, actor, id, input)
	}
	return TeamView{}, nil
}
func (f *fakeUseCase) Delete(ctx context.Context, actor auth.Principal, id string) (DeleteView, error) {
	f.calls++
	f.lastID = id
	if f.deleteFn != nil {
		return f.deleteFn(ctx, actor, id)
	}
	return DeleteView{}, nil
}

func testPrincipal(role auth.Role) auth.Principal {
	return auth.Principal{
		User: auth.User{
			ID:     testAdminID,
			Name:   "Admin HR",
			Email:  "admin@example.com",
			Role:   role,
			Status: auth.StatusActive,
		},
		SessionID: "session-uji",
		ExpiresAt: time.Date(2027, 1, 9, 8, 0, 0, 0, time.UTC),
	}
}

func setupRouter(service UseCase, principal auth.Principal, mustChange bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	principal.User.MustChangePassword = mustChange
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

func TestHandlerGateRolesAndAuth(t *testing.T) {
	service := &fakeUseCase{}
	admin := testPrincipal(auth.RoleAdminHR)
	router := setupRouter(service, admin, false)

	// Tanpa token.
	recorder := perform(router, http.MethodGet, "/api/v1/teams", "", false)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status tanpa token = %d, want 401", recorder.Code)
	}
	// Password belum diganti.
	changedRouter := setupRouter(service, admin, true)
	recorder = perform(changedRouter, http.MethodGet, "/api/v1/teams", "", true)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "PASSWORD_CHANGE_REQUIRED") {
		t.Fatalf("status password sementara = %d body=%s", recorder.Code, recorder.Body.String())
	}
	// Role non-Admin/HR.
	for _, role := range []auth.Role{auth.RoleKaryawan, auth.RoleManajer} {
		roleRouter := setupRouter(service, testPrincipal(role), false)
		recorder = perform(roleRouter, http.MethodPost, "/api/v1/teams", `{"name":"X"}`, true)
		if recorder.Code != http.StatusForbidden || service.calls != 0 {
			t.Fatalf("role %s status = %d calls=%d", role, recorder.Code, service.calls)
		}
	}
}

func TestHandlerValidationDecodeAndErrors(t *testing.T) {
	admin := testPrincipal(auth.RoleAdminHR)
	service := &fakeUseCase{}
	router := setupRouter(service, admin, false)

	// Field asing ditolak.
	recorder := perform(router, http.MethodPost, "/api/v1/teams", `{"name":"Tim","unknown":1}`, true)
	if recorder.Code != http.StatusBadRequest || service.calls != 0 {
		t.Fatalf("field asing status = %d calls=%d", recorder.Code, service.calls)
	}

	// Query invalid.
	recorder = perform(router, http.MethodGet, "/api/v1/teams?search="+strings.Repeat("a", 101)+"&page=0&per_page=101", "", true)
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), `"search"`) ||
		!strings.Contains(recorder.Body.String(), `"page"`) || !strings.Contains(recorder.Body.String(), `"per_page"`) {
		t.Fatalf("validasi query = %d body=%s", recorder.Code, recorder.Body.String())
	}

	// Path UUID invalid → 404 tanpa memanggil service.
	recorder = perform(router, http.MethodGet, "/api/v1/teams/bukan-uuid", "", true)
	if recorder.Code != http.StatusNotFound || service.calls != 0 {
		t.Fatalf("path invalid status = %d calls=%d", recorder.Code, service.calls)
	}

	// Error mapping.
	cases := []struct {
		err  error
		code string
		http int
	}{
		{&ValidationError{Fields: map[string]string{"name": "wajib"}}, response.CodeValidationError, http.StatusUnprocessableEntity},
		{ErrNotFound, response.CodeNotFound, http.StatusNotFound},
		{ErrForbidden, response.CodeForbidden, http.StatusForbidden},
		{ErrTeamInUse, response.CodeTeamInUse, http.StatusConflict},
		{errors.New("rahasia internal"), response.CodeInternalError, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		local := tc
		service.getFn = func(context.Context, auth.Principal, string) (TeamView, error) {
			return TeamView{}, local.err
		}
		recorder = perform(router, http.MethodGet, "/api/v1/teams/"+testTeamID, "", true)
		if recorder.Code != local.http || !strings.Contains(recorder.Body.String(), local.code) {
			t.Errorf("error %v status=%d body=%s", local.err, recorder.Code, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), "rahasia internal") {
			t.Errorf("error internal bocor: %s", recorder.Body.String())
		}
	}
}

func TestHandlerSuccessResponses(t *testing.T) {
	admin := testPrincipal(auth.RoleAdminHR)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	view := TeamView{ID: testTeamID, Name: "Tim A", CreatedAt: now, UpdatedAt: now}
	service := &fakeUseCase{
		createFn: func(context.Context, auth.Principal, Input) (TeamView, error) { return view, nil },
		listFn: func(context.Context, auth.Principal, ListFilter) (ListView, error) {
			return ListView{Items: []TeamView{view}}, nil
		},
		getFn: func(context.Context, auth.Principal, string) (TeamView, error) { return view, nil },
		updateFn: func(context.Context, auth.Principal, string, Input) (TeamView, error) {
			return view, nil
		},
		deleteFn: func(context.Context, auth.Principal, string) (DeleteView, error) {
			return DeleteView{ID: testTeamID, Deleted: true}, nil
		},
	}
	router := setupRouter(service, admin, false)

	recorder := perform(router, http.MethodPost, "/api/v1/teams", `{"name":"Tim A","description":"desc"}`, true)
	if recorder.Code != http.StatusCreated || recorder.Header().Get("Location") != "/api/v1/teams/"+testTeamID {
		t.Fatalf("create status=%d location=%s body=%s", recorder.Code, recorder.Header().Get("Location"), recorder.Body.String())
	}
	var envelope struct {
		Data TeamView `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil || envelope.Data.ID != testTeamID {
		t.Fatalf("create body = %s err=%v", recorder.Body.String(), err)
	}

	recorder = perform(router, http.MethodGet, "/api/v1/teams?search=Tim&page=2&per_page=5", "", true)
	if recorder.Code != http.StatusOK || service.lastFilter.Page != 2 || service.lastFilter.PerPage != 5 || service.lastFilter.Search != "Tim" {
		t.Fatalf("list status=%d filter=%+v", recorder.Code, service.lastFilter)
	}

	recorder = perform(router, http.MethodGet, "/api/v1/teams/"+testTeamID, "", true)
	if recorder.Code != http.StatusOK || service.lastID != testTeamID {
		t.Fatalf("get status=%d id=%s", recorder.Code, service.lastID)
	}
	recorder = perform(router, http.MethodPut, "/api/v1/teams/"+testTeamID, `{"name":"Tim B"}`, true)
	if recorder.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = perform(router, http.MethodDelete, "/api/v1/teams/"+testTeamID, "", true)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"deleted":true`) {
		t.Fatalf("delete status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestHandlerTeamMembers(t *testing.T) {
	manager := testPrincipal(auth.RoleManajer)
	service := &fakeUseCase{}
	router := setupRouter(service, manager, false)

	// Hanya Manajer.
	for _, role := range []auth.Role{auth.RoleKaryawan, auth.RoleAdminHR} {
		roleRouter := setupRouter(&fakeUseCase{}, testPrincipal(role), false)
		recorder := perform(roleRouter, http.MethodGet, "/api/v1/team-members", "", true)
		if recorder.Code != http.StatusForbidden {
			t.Errorf("role %s status = %d, want 403", role, recorder.Code)
		}
	}
	// Password sementara.
	tempRouter := setupRouter(&fakeUseCase{}, manager, true)
	if recorder := perform(tempRouter, http.MethodGet, "/api/v1/team-members", "", true); recorder.Code != http.StatusForbidden {
		t.Errorf("password sementara status = %d, want 403", recorder.Code)
	}
	// Tanpa token.
	if recorder := perform(router, http.MethodGet, "/api/v1/team-members", "", false); recorder.Code != http.StatusUnauthorized {
		t.Errorf("tanpa token status = %d, want 401", recorder.Code)
	}

	// Query invalid.
	recorder := perform(router, http.MethodGet, "/api/v1/team-members?page=0", "", true)
	if recorder.Code != http.StatusUnprocessableEntity || service.memberCalls != 0 {
		t.Fatalf("query invalid status=%d calls=%d", recorder.Code, service.memberCalls)
	}

	// Sukses.
	service.listMembersFn = func(context.Context, auth.Principal, ListFilter) (MemberListView, error) {
		return MemberListView{
			Items: []MemberView{{
				ID: testAdminID, Name: "Anggota", Email: "anggota@example.com",
				Role: auth.RoleKaryawan, Status: auth.StatusActive,
				Team: &MemberTeam{ID: testTeamID, Name: "Tim A"},
			}},
			Filter: ListFilterView{Search: strPtr("Anggota")},
		}, nil
	}
	recorder = perform(router, http.MethodGet, "/api/v1/team-members?search=Anggota&page=2&per_page=5", "", true)
	if recorder.Code != http.StatusOK || service.memberCalls != 1 ||
		service.lastFilter.Search != "Anggota" || service.lastFilter.Page != 2 || service.lastFilter.PerPage != 5 {
		t.Fatalf("members status=%d calls=%d filter=%+v body=%s", recorder.Code, service.memberCalls, service.lastFilter, recorder.Body.String())
	}
	if service.lastMemberActor.User.ID != manager.User.ID || !strings.Contains(recorder.Body.String(), `"email":"anggota@example.com"`) {
		t.Errorf("respons anggota tidak sesuai: %s", recorder.Body.String())
	}
}
