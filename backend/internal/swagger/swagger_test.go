package swagger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSpecJSONIsValidAndComplete(t *testing.T) {
	raw, err := SpecJSON()
	if err != nil {
		t.Fatalf("SpecJSON() error = %v", err)
	}

	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("JSON spesifikasi tidak valid: %v", err)
	}
	if version, _ := document["openapi"].(string); !strings.HasPrefix(version, "3.0.") {
		t.Errorf("openapi = %q, want 3.0.x", version)
	}
	info, _ := document["info"].(map[string]any)
	if info["title"] == "" || info["version"] == "" {
		t.Errorf("info tidak lengkap: %+v", info)
	}

	components, _ := document["components"].(map[string]any)
	securitySchemes, _ := components["securitySchemes"].(map[string]any)
	if _, ok := securitySchemes["bearerAuth"]; !ok {
		t.Error("securitySchemes.bearerAuth tidak ada")
	}

	paths, _ := document["paths"].(map[string]any)
	expectedPaths := []string{
		"/healthz",
		"/api/v1/auth/login",
		"/api/v1/auth/me",
		"/api/v1/auth/logout",
		"/api/v1/auth/change-password",
		"/api/v1/attendance/today",
		"/api/v1/attendance/history",
		"/api/v1/attendance/check-in",
		"/api/v1/attendance/check-out",
		"/api/v1/attendance/manual-corrections",
		"/api/v1/attendance/audit-logs",
		"/api/v1/attendance/records",
		"/api/v1/attendance/records/{id}",
		"/api/v1/corrections",
		"/api/v1/corrections/{id}",
		"/api/v1/corrections/{id}/histories",
		"/api/v1/corrections/{id}/decision",
		"/api/v1/employees",
		"/api/v1/employees/{id}",
		"/api/v1/employees/{id}/deactivate",
		"/api/v1/teams",
		"/api/v1/teams/{id}",
		"/api/v1/team-members",
		"/api/v1/work-schedules/organization",
		"/api/v1/work-schedules/individual",
		"/api/v1/work-schedules/individual/{employee_id}",
		"/api/v1/work-schedules/audit-logs",
		"/api/v1/dashboard",
	}
	for _, path := range expectedPaths {
		if _, ok := paths[path]; !ok {
			t.Errorf("path %s tidak ada di spesifikasi", path)
		}
	}

	methods := map[string]bool{"get": true, "post": true, "put": true, "delete": true, "patch": true}
	operationCount := 0
	for path, rawPath := range paths {
		pathItem, ok := rawPath.(map[string]any)
		if !ok {
			t.Fatalf("path item %s bukan map", path)
		}
		for method, rawOperation := range pathItem {
			if !methods[method] {
				continue
			}
			operationCount++
			operation, ok := rawOperation.(map[string]any)
			if !ok {
				t.Fatalf("%s %s operation bukan map", method, path)
			}
			if operationID, _ := operation["operationId"].(string); operationID == "" {
				t.Errorf("%s %s tidak punya operationId", method, path)
			}
			responses, _ := operation["responses"].(map[string]any)
			if len(responses) == 0 {
				t.Errorf("%s %s tidak punya responses", method, path)
			}
			if _, hasSecurity := operation["security"]; !hasSecurity {
				t.Errorf("%s %s tidak punya definisi security", method, path)
			}
			if _, hasTags := operation["tags"]; !hasTags {
				t.Errorf("%s %s tidak punya tags", method, path)
			}
		}
	}
	if operationCount != 38 {
		t.Errorf("jumlah operasi = %d, want 38", operationCount)
	}

	// Pastikan semua $ref menunjuk komponen yang ada.
	var refs []string
	collectRefs(document, &refs)
	for _, ref := range refs {
		if !strings.HasPrefix(ref, "#/components/") {
			t.Errorf("$ref di luar komponen: %s", ref)
			continue
		}
		parts := strings.Split(strings.TrimPrefix(ref, "#/components/"), "/")
		if len(parts) != 2 {
			t.Errorf("format $ref tidak dikenal: %s", ref)
			continue
		}
		section, _ := components[parts[0]].(map[string]any)
		if _, ok := section[parts[1]]; !ok {
			t.Errorf("$ref tidak ditemukan: %s", ref)
		}
	}
	if len(refs) == 0 {
		t.Error("spesifikasi tidak memakai $ref sama sekali")
	}
}

func collectRefs(value any, refs *[]string) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if key == "$ref" {
				if ref, ok := child.(string); ok {
					*refs = append(*refs, ref)
				}
				continue
			}
			collectRefs(child, refs)
		}
	case []any:
		for _, child := range typed {
			collectRefs(child, refs)
		}
	}
}

func TestSwaggerRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router)

	cases := []struct {
		path        string
		status      int
		contentType string
		contains    string
	}{
		{path: "/swagger", status: http.StatusFound, contains: "/swagger/index.html"},
		{path: "/swagger/", status: http.StatusOK, contentType: "text/html", contains: "SwaggerUIBundle"},
		{path: "/swagger/index.html", status: http.StatusOK, contentType: "text/html", contains: "/swagger/openapi.json"},
		{path: "/swagger/openapi.json", status: http.StatusOK, contentType: "application/json", contains: `"openapi":"3.0.3"`},
		{path: "/swagger/doc.json", status: http.StatusOK, contentType: "application/json", contains: `"paths"`},
		{path: "/swagger/openapi.yaml", status: http.StatusOK, contentType: "application/yaml", contains: "openapi: 3.0.3"},
		{path: "/swagger/swagger-ui.css", status: http.StatusOK, contentType: "text/css", contains: "swagger-ui"},
		{path: "/swagger/swagger-ui-bundle.js", status: http.StatusOK, contentType: "application/javascript", contains: "SwaggerUIBundle"},
		{path: "/swagger/swagger-ui-standalone-preset.js", status: http.StatusOK, contentType: "application/javascript", contains: "SwaggerUIStandalonePreset"},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, tc.path, nil)
		router.ServeHTTP(recorder, request)
		if recorder.Code != tc.status {
			t.Errorf("GET %s status = %d, want %d", tc.path, recorder.Code, tc.status)
			continue
		}
		if tc.contentType != "" && !strings.HasPrefix(recorder.Header().Get("Content-Type"), tc.contentType) {
			t.Errorf("GET %s content-type = %q, want prefix %q", tc.path, recorder.Header().Get("Content-Type"), tc.contentType)
		}
		if tc.contains != "" && !strings.Contains(recorder.Body.String(), tc.contains) {
			t.Errorf("GET %s body tidak memuat %q", tc.path, tc.contains)
		}
		if tc.path == "/swagger" && recorder.Header().Get("Location") != "/swagger/index.html" {
			t.Errorf("redirect location = %q", recorder.Header().Get("Location"))
		}
	}
}
