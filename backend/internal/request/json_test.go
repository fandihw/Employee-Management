package request

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDecodeJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "valid object", body: `{"email":"a@example.com","password":"rahasia"}`, wantErr: false},
		{name: "unknown field", body: `{"email":"a@example.com","extra":true}`, wantErr: true},
		{name: "malformed json", body: `{"email":`, wantErr: true},
		{name: "empty body", body: ``, wantErr: true},
		{name: "two objects", body: `{"email":"a"} {"email":"b"}`, wantErr: true},
		{name: "array instead of object", body: `[{"email":"a"}]`, wantErr: true},
		{name: "trailing garbage", body: `{"email":"a"} trailing`, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var dst struct {
				Email    string `json:"email"`
				Password string `json:"password"`
			}

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))

			err := DecodeJSON(c, &dst)
			if tc.wantErr && err == nil {
				t.Fatalf("DecodeJSON() error = nil, want error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("DecodeJSON() error = %v", err)
			}
		})
	}
}

func TestDecodeJSONRejectsOversizedBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	large := `{"email":"` + strings.Repeat("a", maxJSONBodyBytes+10) + `"}`
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(large))

	var dst struct {
		Email string `json:"email"`
	}
	if err := DecodeJSON(c, &dst); err == nil {
		t.Fatal("DecodeJSON() error = nil, want error untuk body terlalu besar")
	}
}
