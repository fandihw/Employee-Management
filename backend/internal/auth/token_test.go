package auth

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestGenerateSessionToken(t *testing.T) {
	raw, hash, err := generateSessionToken()
	if err != nil {
		t.Fatalf("generateSessionToken() error = %v", err)
	}
	if len(raw) != 64 {
		t.Errorf("panjang raw token = %d, want 64", len(raw))
	}
	if _, err := hex.DecodeString(raw); err != nil {
		t.Errorf("raw token bukan hex valid: %v", err)
	}
	if len(hash) != 64 {
		t.Errorf("panjang hash = %d, want 64", len(hash))
	}
	if hash != hashSessionToken(raw) {
		t.Errorf("hash tidak sesuai dengan hashSessionToken(raw)")
	}
	if hash == raw {
		t.Error("hash tidak boleh sama dengan raw token")
	}
	if !isValidSessionToken(raw) {
		t.Error("raw token hasil generate harus valid")
	}

	raw2, hash2, err := generateSessionToken()
	if err != nil {
		t.Fatalf("generateSessionToken() kedua error = %v", err)
	}
	if raw == raw2 || hash == hash2 {
		t.Error("dua pemanggilan harus menghasilkan token yang berbeda")
	}
}

func TestParseBearerToken(t *testing.T) {
	token := strings.Repeat("ab", 32)

	tests := []struct {
		name   string
		header string
		want   string
		wantOK bool
	}{
		{name: "valid", header: "Bearer " + token, want: token, wantOK: true},
		{name: "lowercase scheme", header: "bearer " + token, want: token, wantOK: true},
		{name: "uppercase token normalized", header: "BEARER " + strings.ToUpper(token), want: token, wantOK: true},
		{name: "extra whitespace", header: "  Bearer   " + token + "  ", want: token, wantOK: true},
		{name: "empty", header: "", wantOK: false},
		{name: "missing token", header: "Bearer", wantOK: false},
		{name: "wrong scheme", header: "Basic " + token, wantOK: false},
		{name: "extra field", header: "Bearer " + token + " extra", wantOK: false},
		{name: "too short", header: "Bearer " + token[:63], wantOK: false},
		{name: "not hex", header: "Bearer " + strings.Repeat("zz", 32), wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseBearerToken(tc.header)
			if ok != tc.wantOK {
				t.Fatalf("parseBearerToken() ok = %v, want %v", ok, tc.wantOK)
			}
			if got != tc.want {
				t.Errorf("parseBearerToken() = %q, want %q", got, tc.want)
			}
		})
	}
}
