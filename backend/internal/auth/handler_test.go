package auth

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
)

const testValidToken = "abababababababababababababababababababababababababababababababab"

type fakeUseCase struct {
	loginFn          func(ctx context.Context, email, password string) (LoginResult, error)
	profileFn        func(ctx context.Context, userID string) (Profile, error)
	authenticateFn   func(ctx context.Context, rawToken string) (Principal, error)
	logoutFn         func(ctx context.Context, sessionID string) error
	changePasswordFn func(ctx context.Context, userID, sessionID, currentPassword, newPassword string) error

	loginCalls          int
	profileCalls        int
	authenticateCalls   int
	logoutCalls         int
	changePasswordCalls int

	lastEmail           string
	lastProfileUserID   string
	lastPassword        string
	lastToken           string
	lastSessionID       string
	lastUserID          string
	lastCurrentPassword string
	lastNewPassword     string
}

func (f *fakeUseCase) Login(ctx context.Context, email, password string) (LoginResult, error) {
	f.loginCalls++
	f.lastEmail = email
	f.lastPassword = password
	if f.loginFn != nil {
		return f.loginFn(ctx, email, password)
	}
	return LoginResult{}, nil
}

func (f *fakeUseCase) Profile(ctx context.Context, userID string) (Profile, error) {
	f.profileCalls++
	f.lastProfileUserID = userID
	if f.profileFn != nil {
		return f.profileFn(ctx, userID)
	}
	return Profile{}, errUserNotFound
}

func (f *fakeUseCase) Authenticate(ctx context.Context, rawToken string) (Principal, error) {
	f.authenticateCalls++
	f.lastToken = rawToken
	if f.authenticateFn != nil {
		return f.authenticateFn(ctx, rawToken)
	}
	return Principal{}, ErrInvalidSession
}

func (f *fakeUseCase) Logout(ctx context.Context, sessionID string) error {
	f.logoutCalls++
	f.lastSessionID = sessionID
	if f.logoutFn != nil {
		return f.logoutFn(ctx, sessionID)
	}
	return nil
}

func (f *fakeUseCase) ChangePassword(
	ctx context.Context,
	userID, sessionID, currentPassword, newPassword string,
) error {
	f.changePasswordCalls++
	f.lastUserID = userID
	f.lastSessionID = sessionID
	f.lastCurrentPassword = currentPassword
	f.lastNewPassword = newPassword
	if f.changePasswordFn != nil {
		return f.changePasswordFn(ctx, userID, sessionID, currentPassword, newPassword)
	}
	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newAuthRouter(useCase UseCase) (*Handler, *gin.Engine) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler(useCase, testLogger())
	router := gin.New()
	handler.RegisterRoutes(router.Group("/api/v1"))
	return handler, router
}

func stringPtr(value string) *string {
	return &value
}

func sampleUser() User {
	createdAt := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	return User{
		ID:           "11111111-1111-1111-1111-111111111111",
		Name:         "Admin HR Demo",
		Email:        "admin@example.com",
		Role:         RoleAdminHR,
		Status:       StatusActive,
		EmployeeCode: stringPtr("DEMO-ADM-001"),
		Position:     stringPtr("Admin/HR"),
		CreatedAt:    createdAt,
		UpdatedAt:    updatedAt,
	}
}

func samplePrincipal() Principal {
	return Principal{
		User:      sampleUser(),
		SessionID: "22222222-2222-2222-2222-222222222222",
		ExpiresAt: time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC),
	}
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

func TestLoginSuccess(t *testing.T) {
	expiresAt := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	user := sampleUser()
	fake := &fakeUseCase{
		loginFn: func(context.Context, string, string) (LoginResult, error) {
			return LoginResult{Token: testValidToken, ExpiresAt: expiresAt, User: user}, nil
		},
	}
	_, router := newAuthRouter(fake)

	recorder := performRequest(
		router,
		http.MethodPost,
		"/api/v1/auth/login",
		`{"email":"  Admin@Example.com ","password":"Admin123!"}`,
		"",
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}
	if fake.loginCalls != 1 {
		t.Fatalf("loginCalls = %d, want 1", fake.loginCalls)
	}
	if fake.lastEmail != "admin@example.com" {
		t.Errorf("email yang diteruskan ke service = %q, want sudah lowercase dan trim", fake.lastEmail)
	}
	if fake.lastPassword != "Admin123!" {
		t.Errorf("password yang diteruskan ke service = %q", fake.lastPassword)
	}

	rawBody := recorder.Body.String()
	if strings.Contains(rawBody, "password_hash") || strings.Contains(rawBody, "Admin123!") {
		t.Errorf("body membocorkan password/hash: %s", rawBody)
	}

	var body struct {
		Data struct {
			Token     string    `json:"token"`
			TokenType string    `json:"token_type"`
			ExpiresAt time.Time `json:"expires_at"`
			User      User      `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Data.Token != testValidToken || body.Data.TokenType != "Bearer" {
		t.Errorf("token/token_type tidak sesuai: %+v", body.Data)
	}
	if !body.Data.ExpiresAt.Equal(expiresAt) {
		t.Errorf("expires_at = %v, want %v", body.Data.ExpiresAt, expiresAt)
	}
	if body.Data.User.ID != user.ID || body.Data.User.Role != RoleAdminHR || body.Data.User.MustChangePassword {
		t.Errorf("user tidak sesuai: %+v", body.Data.User)
	}
}

func TestLoginValidationAndMalformedBody(t *testing.T) {
	longPassword := strings.Repeat("x", passwordMaxLength+1)
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
		wantFields []string
	}{
		{
			name:       "missing both fields",
			body:       `{}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
			wantFields: []string{"email", "password"},
		},
		{
			name:       "invalid email",
			body:       `{"email":"bukan-email","password":"Rahasia123"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
			wantFields: []string{"email"},
		},
		{
			name:       "missing password",
			body:       `{"email":"admin@example.com","password":""}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
			wantFields: []string{"password"},
		},
		{
			name:       "password too long",
			body:       `{"email":"admin@example.com","password":"` + longPassword + `"}`,
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "VALIDATION_ERROR",
			wantFields: []string{"password"},
		},
		{
			name:       "unknown field",
			body:       `{"email":"admin@example.com","password":"Rahasia123","extra":true}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "malformed json",
			body:       `{"email":`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "empty body",
			body:       ``,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeUseCase{}
			_, router := newAuthRouter(fake)

			recorder := performRequest(router, http.MethodPost, "/api/v1/auth/login", tc.body, "")

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", body.Error.Code, tc.wantCode)
			}
			for _, field := range tc.wantFields {
				if body.Error.Details.Fields[field] == "" {
					t.Errorf("details.fields[%q] kosong; body=%s", field, recorder.Body.String())
				}
			}
			if fake.loginCalls != 0 {
				t.Errorf("service Login dipanggil %d kali, want 0", fake.loginCalls)
			}
		})
	}
}

func TestLoginServiceErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		leak       string
	}{
		{
			name:       "invalid credentials",
			err:        ErrInvalidCredentials,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_CREDENTIALS",
		},
		{
			name:       "inactive account",
			err:        ErrAccountInactive,
			wantStatus: http.StatusForbidden,
			wantCode:   "ACCOUNT_INACTIVE",
		},
		{
			name:       "unexpected error",
			err:        errors.New("detail internal rahasia"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
			leak:       "detail internal rahasia",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeUseCase{
				loginFn: func(context.Context, string, string) (LoginResult, error) {
					return LoginResult{}, tc.err
				},
			}
			_, router := newAuthRouter(fake)

			recorder := performRequest(
				router,
				http.MethodPost,
				"/api/v1/auth/login",
				`{"email":"admin@example.com","password":"Rahasia123"}`,
				"",
			)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			body := decodeErrorEnvelope(t, recorder)
			if body.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", body.Error.Code, tc.wantCode)
			}
			if tc.leak != "" && strings.Contains(recorder.Body.String(), tc.leak) {
				t.Errorf("body membocorkan detail internal: %s", recorder.Body.String())
			}
		})
	}
}

func TestMeAuthentication(t *testing.T) {
	principal := samplePrincipal()

	t.Run("missing header", func(t *testing.T) {
		fake := &fakeUseCase{}
		_, router := newAuthRouter(fake)

		recorder := performRequest(router, http.MethodGet, "/api/v1/auth/me", "", "")
		assertUnauthorized(t, recorder)
		if fake.authenticateCalls != 0 {
			t.Errorf("Authenticate dipanggil %d kali, want 0", fake.authenticateCalls)
		}
	})

	t.Run("malformed header", func(t *testing.T) {
		fake := &fakeUseCase{}
		_, router := newAuthRouter(fake)

		request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		request.Header.Set("Authorization", "Basic sesuatu")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		assertUnauthorized(t, recorder)
		if fake.authenticateCalls != 0 {
			t.Errorf("Authenticate dipanggil %d kali, want 0", fake.authenticateCalls)
		}
	})

	t.Run("invalid session", func(t *testing.T) {
		fake := &fakeUseCase{
			authenticateFn: func(context.Context, string) (Principal, error) {
				return Principal{}, ErrInvalidSession
			},
		}
		_, router := newAuthRouter(fake)

		recorder := performRequest(router, http.MethodGet, "/api/v1/auth/me", "", testValidToken)
		assertUnauthorized(t, recorder)
		if fake.lastToken != testValidToken {
			t.Errorf("token yang diteruskan = %q, want %q", fake.lastToken, testValidToken)
		}
	})

	t.Run("unexpected error", func(t *testing.T) {
		fake := &fakeUseCase{
			authenticateFn: func(context.Context, string) (Principal, error) {
				return Principal{}, errors.New("database error rahasia")
			},
		}
		_, router := newAuthRouter(fake)

		recorder := performRequest(router, http.MethodGet, "/api/v1/auth/me", "", testValidToken)
		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500; body=%s", recorder.Code, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), "database error rahasia") {
			t.Errorf("body membocorkan error internal: %s", recorder.Body.String())
		}
	})

	t.Run("success", func(t *testing.T) {
		fake := &fakeUseCase{
			authenticateFn: func(context.Context, string) (Principal, error) {
				return principal, nil
			},
			profileFn: func(_ context.Context, userID string) (Profile, error) {
				if userID != principal.User.ID {
					t.Fatalf("userID = %q, want %q", userID, principal.User.ID)
				}
				return Profile{
					User:                 principal.User,
					OrganizationTimezone: "Asia/Jakarta",
				}, nil
			},
		}
		_, router := newAuthRouter(fake)

		recorder := performRequest(router, http.MethodGet, "/api/v1/auth/me", "", testValidToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}

		var body struct {
			Data Profile `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if fake.profileCalls != 1 {
			t.Errorf("Profile dipanggil %d kali, want 1", fake.profileCalls)
		}
		if body.Data.OrganizationTimezone != "Asia/Jakarta" {
			t.Errorf("organization_timezone = %q, want Asia/Jakarta", body.Data.OrganizationTimezone)
		}
		if body.Data.ID != principal.User.ID || body.Data.Email != principal.User.Email {
			t.Errorf("data user tidak sesuai: %+v", body.Data)
		}
		if body.Data.MustChangePassword {
			t.Error("must_change_password = true, want false")
		}
		if fake.lastToken != testValidToken {
			t.Errorf("token yang diteruskan = %q", fake.lastToken)
		}
	})
}

func TestLogout(t *testing.T) {
	principal := samplePrincipal()

	t.Run("success", func(t *testing.T) {
		fake := &fakeUseCase{
			authenticateFn: func(context.Context, string) (Principal, error) {
				return principal, nil
			},
		}
		_, router := newAuthRouter(fake)

		recorder := performRequest(router, http.MethodPost, "/api/v1/auth/logout", "", testValidToken)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if fake.logoutCalls != 1 || fake.lastSessionID != principal.SessionID {
			t.Errorf("Logout dipanggil %d kali dengan session %q", fake.logoutCalls, fake.lastSessionID)
		}
		if !strings.Contains(recorder.Body.String(), "Logout berhasil.") {
			t.Errorf("body tidak memuat pesan sukses: %s", recorder.Body.String())
		}
	})

	t.Run("service error", func(t *testing.T) {
		fake := &fakeUseCase{
			authenticateFn: func(context.Context, string) (Principal, error) {
				return principal, nil
			},
			logoutFn: func(context.Context, string) error {
				return errors.New("db error rahasia")
			},
		}
		_, router := newAuthRouter(fake)

		recorder := performRequest(router, http.MethodPost, "/api/v1/auth/logout", "", testValidToken)
		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", recorder.Code)
		}
		if strings.Contains(recorder.Body.String(), "db error rahasia") {
			t.Errorf("body membocorkan error internal: %s", recorder.Body.String())
		}
	})
}

func TestChangePassword(t *testing.T) {
	principal := samplePrincipal()

	authSuccess := func(fake *fakeUseCase) {
		fake.authenticateFn = func(context.Context, string) (Principal, error) {
			return principal, nil
		}
	}

	t.Run("validation errors", func(t *testing.T) {
		tests := []struct {
			name       string
			body       string
			wantFields []string
		}{
			{
				name:       "missing both",
				body:       `{}`,
				wantFields: []string{"current_password", "new_password"},
			},
			{
				name:       "weak new password",
				body:       `{"current_password":"Lama1234","new_password":"pendek"}`,
				wantFields: []string{"new_password"},
			},
			{
				name:       "no digit in new password",
				body:       `{"current_password":"Lama1234","new_password":"hanyahuruf"}`,
				wantFields: []string{"new_password"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				fake := &fakeUseCase{}
				authSuccess(fake)
				_, router := newAuthRouter(fake)

				recorder := performRequest(router, http.MethodPost, "/api/v1/auth/change-password", tc.body, testValidToken)
				if recorder.Code != http.StatusUnprocessableEntity {
					t.Fatalf("status = %d, want 422; body=%s", recorder.Code, recorder.Body.String())
				}
				body := decodeErrorEnvelope(t, recorder)
				for _, field := range tc.wantFields {
					if body.Error.Details.Fields[field] == "" {
						t.Errorf("details.fields[%q] kosong; body=%s", field, recorder.Body.String())
					}
				}
				if fake.changePasswordCalls != 0 {
					t.Errorf("ChangePassword dipanggil %d kali, want 0", fake.changePasswordCalls)
				}
			})
		}
	})

	t.Run("service errors", func(t *testing.T) {
		tests := []struct {
			name       string
			err        error
			wantStatus int
			wantCode   string
			wantField  string
		}{
			{
				name:       "wrong current password",
				err:        ErrInvalidCurrentPassword,
				wantStatus: http.StatusUnprocessableEntity,
				wantCode:   "VALIDATION_ERROR",
				wantField:  "current_password",
			},
			{
				name:       "reuse password",
				err:        ErrPasswordReuse,
				wantStatus: http.StatusUnprocessableEntity,
				wantCode:   "VALIDATION_ERROR",
				wantField:  "new_password",
			},
			{
				name:       "service validation",
				err:        &ValidationError{Fields: map[string]string{"new_password": "pesan dari service"}},
				wantStatus: http.StatusUnprocessableEntity,
				wantCode:   "VALIDATION_ERROR",
				wantField:  "new_password",
			},
			{
				name:       "unexpected",
				err:        errors.New("internal rahasia"),
				wantStatus: http.StatusInternalServerError,
				wantCode:   "INTERNAL_SERVER_ERROR",
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				fake := &fakeUseCase{
					changePasswordFn: func(context.Context, string, string, string, string) error {
						return tc.err
					},
				}
				authSuccess(fake)
				_, router := newAuthRouter(fake)

				recorder := performRequest(
					router,
					http.MethodPost,
					"/api/v1/auth/change-password",
					`{"current_password":"Lama1234","new_password":"Baru12345"}`,
					testValidToken,
				)
				if recorder.Code != tc.wantStatus {
					t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
				}
				body := decodeErrorEnvelope(t, recorder)
				if body.Error.Code != tc.wantCode {
					t.Errorf("error.code = %q, want %q", body.Error.Code, tc.wantCode)
				}
				if tc.wantField != "" && body.Error.Details.Fields[tc.wantField] == "" {
					t.Errorf("details.fields[%q] kosong; body=%s", tc.wantField, recorder.Body.String())
				}
				if strings.Contains(recorder.Body.String(), "internal rahasia") {
					t.Errorf("body membocorkan error internal: %s", recorder.Body.String())
				}
			})
		}
	})

	t.Run("success", func(t *testing.T) {
		fake := &fakeUseCase{}
		authSuccess(fake)
		_, router := newAuthRouter(fake)

		recorder := performRequest(
			router,
			http.MethodPost,
			"/api/v1/auth/change-password",
			`{"current_password":"Lama1234","new_password":"Baru12345"}`,
			testValidToken,
		)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
		}
		if fake.changePasswordCalls != 1 {
			t.Fatalf("ChangePassword dipanggil %d kali, want 1", fake.changePasswordCalls)
		}
		if fake.lastUserID != principal.User.ID || fake.lastSessionID != principal.SessionID {
			t.Errorf("identitas yang diteruskan = user %q session %q", fake.lastUserID, fake.lastSessionID)
		}
		if fake.lastCurrentPassword != "Lama1234" || fake.lastNewPassword != "Baru12345" {
			t.Errorf("password yang diteruskan tidak sesuai")
		}
		if !strings.Contains(recorder.Body.String(), "Kata sandi berhasil diperbarui.") {
			t.Errorf("body tidak memuat pesan sukses: %s", recorder.Body.String())
		}
	})
}

func TestRequirePasswordChangedAndRoleMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	admin := samplePrincipal()
	admin.User.Role = RoleAdminHR

	manager := samplePrincipal()
	manager.User.Role = RoleManajer

	employee := samplePrincipal()
	employee.User.Role = RoleKaryawan

	mustChange := samplePrincipal()
	mustChange.User.Role = RoleAdminHR
	mustChange.User.MustChangePassword = true

	tests := []struct {
		name       string
		principal  Principal
		wantStatus int
		wantCode   string
	}{
		{name: "admin allowed", principal: admin, wantStatus: http.StatusOK},
		{name: "manager allowed", principal: manager, wantStatus: http.StatusOK},
		{name: "employee forbidden", principal: employee, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "must change password blocked", principal: mustChange, wantStatus: http.StatusForbidden, wantCode: "PASSWORD_CHANGE_REQUIRED"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			principal := tc.principal
			fake := &fakeUseCase{
				authenticateFn: func(context.Context, string) (Principal, error) {
					return principal, nil
				},
			}
			handler := NewHandler(fake, testLogger())
			router := gin.New()
			router.GET(
				"/protected",
				handler.RequireAuth(),
				handler.RequirePasswordChanged(),
				handler.RequireRole(RoleAdminHR, RoleManajer),
				func(c *gin.Context) {
					c.JSON(http.StatusOK, gin.H{"data": gin.H{"ok": true}})
				},
			)

			recorder := performRequest(router, http.MethodGet, "/protected", "", testValidToken)
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			if tc.wantCode != "" {
				body := decodeErrorEnvelope(t, recorder)
				if body.Error.Code != tc.wantCode {
					t.Errorf("error.code = %q, want %q", body.Error.Code, tc.wantCode)
				}
			}
		})
	}

	t.Run("role specific route rejects another role", func(t *testing.T) {
		fake := &fakeUseCase{
			authenticateFn: func(context.Context, string) (Principal, error) {
				return manager, nil
			},
		}
		handler := NewHandler(fake, testLogger())
		router := gin.New()
		router.GET(
			"/admin-only",
			handler.RequireAuth(),
			handler.RequireRole(RoleAdminHR),
			func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"data": gin.H{"ok": true}})
			},
		)

		recorder := performRequest(router, http.MethodGet, "/admin-only", "", testValidToken)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403; body=%s", recorder.Code, recorder.Body.String())
		}
		body := decodeErrorEnvelope(t, recorder)
		if body.Error.Code != "FORBIDDEN" {
			t.Errorf("error.code = %q, want FORBIDDEN", body.Error.Code)
		}
	})

	t.Run("empty role list denies everyone", func(t *testing.T) {
		fake := &fakeUseCase{
			authenticateFn: func(context.Context, string) (Principal, error) {
				return admin, nil
			},
		}
		handler := NewHandler(fake, testLogger())
		router := gin.New()
		router.GET(
			"/closed",
			handler.RequireAuth(),
			handler.RequireRole(),
			func(c *gin.Context) {
				c.Status(http.StatusOK)
			},
		)

		recorder := performRequest(router, http.MethodGet, "/closed", "", testValidToken)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", recorder.Code)
		}
	})
}

func assertUnauthorized(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("WWW-Authenticate"); got != "Bearer" {
		t.Errorf("WWW-Authenticate = %q, want Bearer", got)
	}
	body := decodeErrorEnvelope(t, recorder)
	if body.Error.Code != "UNAUTHORIZED" {
		t.Errorf("error.code = %q, want UNAUTHORIZED", body.Error.Code)
	}
}
