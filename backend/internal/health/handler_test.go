package health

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

type fakePinger struct {
	err   error
	delay time.Duration
}

func (f *fakePinger) Ping(ctx context.Context) error {
	if f.delay > 0 {
		timer := time.NewTimer(f.delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.err
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func setupRouter(handler *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/healthz", handler.Check)
	return router
}

func TestCheckHealthy(t *testing.T) {
	now := time.Date(2026, 12, 29, 8, 30, 0, 0, time.UTC)
	handler := NewHandler(&fakePinger{}, "employee-management-api", "test-version", testLogger())
	handler.now = func() time.Time { return now }
	router := setupRouter(handler)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}

	var body struct {
		Data Payload `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v; body=%s", err, recorder.Body.String())
	}
	if body.Data.Status != "ok" {
		t.Errorf("data.status = %q, want ok", body.Data.Status)
	}
	if body.Data.Service != "employee-management-api" || body.Data.Version != "test-version" {
		t.Errorf("identitas layanan tidak sesuai: %+v", body.Data)
	}
	if body.Data.Checks["database"] != "up" {
		t.Errorf("data.checks.database = %q, want up", body.Data.Checks["database"])
	}
	if !body.Data.Timestamp.Equal(now) {
		t.Errorf("data.timestamp = %v, want %v", body.Data.Timestamp, now)
	}
}

func TestCheckDatabaseDown(t *testing.T) {
	sentinel := errors.New("detail internal yang tidak boleh bocor ke klien")
	now := time.Date(2026, 12, 29, 8, 31, 0, 0, time.UTC)
	handler := NewHandler(&fakePinger{err: sentinel}, "employee-management-api", "test-version", testLogger())
	handler.now = func() time.Time { return now }
	router := setupRouter(handler)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusServiceUnavailable, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), sentinel.Error()) {
		t.Fatalf("body membocorkan error internal: %s", recorder.Body.String())
	}

	var body struct {
		Error struct {
			Code    string  `json:"code"`
			Message string  `json:"message"`
			Details Payload `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v; body=%s", err, recorder.Body.String())
	}
	if body.Error.Code != "SERVICE_UNAVAILABLE" {
		t.Errorf("error.code = %q, want SERVICE_UNAVAILABLE", body.Error.Code)
	}
	if body.Error.Message == "" {
		t.Error("error.message kosong")
	}
	if body.Error.Details.Status != "unavailable" {
		t.Errorf("details.status = %q, want unavailable", body.Error.Details.Status)
	}
	if body.Error.Details.Checks["database"] != "down" {
		t.Errorf("details.checks.database = %q, want down", body.Error.Details.Checks["database"])
	}
	if !body.Error.Details.Timestamp.Equal(now) {
		t.Errorf("details.timestamp = %v, want %v", body.Error.Details.Timestamp, now)
	}
}

func TestCheckDatabaseTimeout(t *testing.T) {
	now := time.Date(2026, 12, 29, 8, 32, 0, 0, time.UTC)
	handler := NewHandler(&fakePinger{delay: 500 * time.Millisecond}, "employee-management-api", "test-version", testLogger())
	handler.timeout = 25 * time.Millisecond
	handler.now = func() time.Time { return now }
	router := setupRouter(handler)

	start := time.Now()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(recorder, request)
	elapsed := time.Since(start)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if elapsed > 250*time.Millisecond {
		t.Errorf("health check tidak menghormati timeout: %v", elapsed)
	}
}
