package auth

import (
	"strings"
	"testing"
)

var fastPasswordParams = PasswordParams{
	MemoryKiB:   1024,
	Iterations:  1,
	Parallelism: 1,
}

func TestHasherHashAndVerify(t *testing.T) {
	hasher := newHasher(fastPasswordParams)

	first, err := hasher.Hash("Rahasia123")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	second, err := hasher.Hash("Rahasia123")
	if err != nil {
		t.Fatalf("Hash() kedua error = %v", err)
	}

	if !strings.HasPrefix(first, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Errorf("format hash tidak sesuai: %q", first)
	}
	if first == second {
		t.Error("dua hash dari password sama tidak boleh identik (salt harus acak)")
	}
	if strings.Contains(first, "Rahasia123") {
		t.Errorf("hash memuat password mentah: %q", first)
	}

	matches, err := hasher.Verify("Rahasia123", first)
	if err != nil || !matches {
		t.Errorf("Verify(password benar) = (%v, %v), want (true, nil)", matches, err)
	}
	matches, err = hasher.Verify("Rahasia124", first)
	if err != nil || matches {
		t.Errorf("Verify(password salah) = (%v, %v), want (false, nil)", matches, err)
	}
}

func TestDefaultHasherProducesProductionParams(t *testing.T) {
	hasher := NewHasher()

	hash, err := hasher.Hash("Rahasia123")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Errorf("hash default tidak memakai parameter produksi: %q", hash)
	}
	matches, err := hasher.Verify("Rahasia123", hash)
	if err != nil || !matches {
		t.Errorf("Verify() = (%v, %v), want (true, nil)", matches, err)
	}
}

func TestHasherHashRejectsEmptyPassword(t *testing.T) {
	if _, err := newHasher(fastPasswordParams).Hash(""); err == nil {
		t.Fatal("Hash(\"\") error = nil, want error")
	}
}

func TestHasherHashRejectsInvalidParams(t *testing.T) {
	invalid := []PasswordParams{
		{MemoryKiB: 0, Iterations: 1, Parallelism: 1},
		{MemoryKiB: maxPasswordMemoryKiB + 1, Iterations: 1, Parallelism: 1},
		{MemoryKiB: 1024, Iterations: 0, Parallelism: 1},
		{MemoryKiB: 1024, Iterations: maxPasswordIterations + 1, Parallelism: 1},
		{MemoryKiB: 1024, Iterations: 1, Parallelism: 0},
		{MemoryKiB: 1024, Iterations: 1, Parallelism: maxPasswordParallelism + 1},
	}
	for _, params := range invalid {
		if _, err := newHasher(params).Hash("Rahasia123"); err == nil {
			t.Errorf("Hash() dengan params %+v error = nil, want error", params)
		}
	}
}

func TestHasherVerifyRejectsMalformedHash(t *testing.T) {
	valid, err := newHasher(fastPasswordParams).Hash("Rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(valid, "$")

	withPart := func(index int, replacement string) string {
		copied := append([]string(nil), parts...)
		copied[index] = replacement
		return strings.Join(copied, "$")
	}

	tests := []struct {
		name string
		hash string
	}{
		{name: "empty", hash: ""},
		{name: "plain text", hash: "Rahasia123"},
		{name: "too few parts", hash: "$argon2id$v=19$m=1024,t=1,p=1$salt"},
		{name: "wrong algorithm", hash: withPart(1, "argon2i")},
		{name: "wrong version", hash: withPart(2, "v=18")},
		{name: "bad version format", hash: withPart(2, "version=19")},
		{name: "missing params", hash: withPart(3, "m=1024,t=1")},
		{name: "memory over limit", hash: withPart(3, "m=999999,t=1,p=1")},
		{name: "bad salt base64", hash: withPart(4, "!!!")},
		{name: "short salt", hash: withPart(4, "YWJj")},
		{name: "bad key base64", hash: withPart(5, "!!!")},
		{name: "short key", hash: withPart(5, "YWJjZGVmZw")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			matches, err := newHasher(fastPasswordParams).Verify("Rahasia123", tc.hash)
			if err == nil {
				t.Fatalf("Verify() error = nil, want error")
			}
			if matches {
				t.Error("Verify() matches = true, want false")
			}
		})
	}
}

func TestValidateNewPassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  string
	}{
		{name: "empty", password: "", wantErr: "wajib diisi"},
		{name: "too short", password: "Ab1", wantErr: "minimal 8 karakter"},
		{name: "only digits", password: "12345678", wantErr: "satu huruf dan satu angka"},
		{name: "only letters", password: "abcdefgh", wantErr: "satu huruf dan satu angka"},
		{name: "too long", password: strings.Repeat("a", 128) + "1", wantErr: "maksimal 128 karakter"},
		{name: "valid", password: "Rahasia123", wantErr: ""},
		{name: "valid with symbol", password: "Sandi-Kuat!9", wantErr: ""},
		{name: "valid unicode", password: "katasandi1é", wantErr: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ValidateNewPassword(tc.password)
			if tc.wantErr == "" && got != "" {
				t.Errorf("ValidateNewPassword() = %q, want kosong", got)
			}
			if tc.wantErr != "" && !strings.Contains(got, tc.wantErr) {
				t.Errorf("ValidateNewPassword() = %q, want mengandung %q", got, tc.wantErr)
			}
		})
	}
}

func TestValidateEmail(t *testing.T) {
	tests := []struct {
		email   string
		wantErr bool
	}{
		{email: "admin@example.com", wantErr: false},
		{email: "user.name+tag@sub.example.co.id", wantErr: false},
		{email: "", wantErr: true},
		{email: "bukan-email", wantErr: true},
		{email: "admin@", wantErr: true},
		{email: "admin@localhost", wantErr: true},
		{email: "admin contoh@example.com", wantErr: true},
		{email: strings.Repeat("a", 250) + "@example.com", wantErr: true},
	}

	for _, tc := range tests {
		got := ValidateEmail(tc.email)
		if tc.wantErr && got == "" {
			t.Errorf("ValidateEmail(%q) = kosong, want error", tc.email)
		}
		if !tc.wantErr && got != "" {
			t.Errorf("ValidateEmail(%q) = %q, want kosong", tc.email, got)
		}
	}
}
