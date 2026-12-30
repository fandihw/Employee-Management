package server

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

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/config"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error {
	return s.err
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testRouter(pinger stubPinger) *gin.Engine {
	return NewRouter(RouterConfig{
		Env:     config.EnvTest,
		Service: "employee-management-api",
		Version: "test",
		Logger:  discardLogger(),
		DB:      pinger,
	})
}

func TestHealthzRouteHealthy(t *testing.T) {
	router := testRouter(stubPinger{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var body struct {
		Data struct {
			Status  string            `json:"status"`
			Service string            `json:"service"`
			Version string            `json:"version"`
			Checks  map[string]string `json:"checks"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v; body=%s", err, recorder.Body.String())
	}
	if body.Data.Status != "ok" || body.Data.Service != "employee-management-api" || body.Data.Version != "test" {
		t.Errorf("data tidak sesuai: %+v", body.Data)
	}
	if body.Data.Checks["database"] != "up" {
		t.Errorf("checks.database = %q, want up", body.Data.Checks["database"])
	}
}

func TestHealthzRouteUnavailable(t *testing.T) {
	router := testRouter(stubPinger{err: errors.New("database mati")})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body=%s", recorder.Code, recorder.Body.String())
	}

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != "SERVICE_UNAVAILABLE" {
		t.Errorf("error.code = %q, want SERVICE_UNAVAILABLE", body.Error.Code)
	}
}

func TestSwaggerRoutesAvailableOnlyOutsideProduction(t *testing.T) {
	nonProduction := []string{config.EnvDevelopment, config.EnvTest}
	for _, env := range nonProduction {
		router := NewRouter(RouterConfig{
			Env: env, Service: "employee-management-api", Version: "test",
			Logger: discardLogger(), DB: stubPinger{},
		})
		for _, path := range []string{"/swagger/index.html", "/swagger/openapi.json", "/swagger/openapi.yaml"} {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
			if recorder.Code != http.StatusOK {
				t.Errorf("env %s GET %s status = %d, want 200", env, path, recorder.Code)
			}
		}
	}

	production := NewRouter(RouterConfig{
		Env: config.EnvProduction, Service: "employee-management-api", Version: "test",
		Logger: discardLogger(), DB: stubPinger{},
	})
	for _, path := range []string{"/swagger", "/swagger/", "/swagger/index.html", "/swagger/openapi.json", "/swagger/openapi.yaml"} {
		recorder := httptest.NewRecorder()
		production.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Errorf("production GET %s status = %d, want 404", path, recorder.Code)
		}
		assertErrorCode(t, recorder, "NOT_FOUND")
	}
}

func TestUnknownRouteReturnsJSON404(t *testing.T) {
	router := testRouter(stubPinger{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/tidak-ada", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	assertErrorCode(t, recorder, "NOT_FOUND")
}

func TestWrongMethodReturnsJSON405(t *testing.T) {
	router := testRouter(stubPinger{})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405; body=%s", recorder.Code, recorder.Body.String())
	}
	assertErrorCode(t, recorder, "METHOD_NOT_ALLOWED")
}

func TestRecoveryReturnsJSON500WithoutLeakingPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	router := gin.New()
	router.Use(recovery(logger))
	router.GET("/panic", func(*gin.Context) {
		panic("detail rahasia yang tidak boleh keluar")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/panic", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "detail rahasia") {
		t.Fatalf("body membocorkan detail panic: %s", recorder.Body.String())
	}
	assertErrorCode(t, recorder, "INTERNAL_SERVER_ERROR")

	if !strings.Contains(logs.String(), "panic recovered") {
		t.Errorf("log tidak mencatat panic: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "stack=") {
		t.Errorf("log tidak memuat stack trace: %s", logs.String())
	}
}

func TestRequestLoggerLogsRequestWithoutQueryString(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	router := gin.New()
	router.Use(requestLogger(logger))
	router.GET("/contoh", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/contoh?token=rahasia-sekali", nil)
	router.ServeHTTP(recorder, request)

	output := logs.String()
	if !strings.Contains(output, "method=GET") || !strings.Contains(output, "status=204") || !strings.Contains(output, "path=/contoh") {
		t.Errorf("log request tidak lengkap: %s", output)
	}
	if strings.Contains(output, "rahasia-sekali") {
		t.Errorf("log memuat query string sensitif: %s", output)
	}
}

func assertErrorCode(t *testing.T, recorder *httptest.ResponseRecorder, wantCode string) {
	t.Helper()

	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}

	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v; body=%s", err, recorder.Body.String())
	}
	if body.Error.Code != wantCode {
		t.Errorf("error.code = %q, want %q", body.Error.Code, wantCode)
	}
	if body.Error.Message == "" {
		t.Error("error.message kosong")
	}
}
