package employee

import (
	"strings"
	"testing"

	"employee-management/backend/internal/auth"
)

func TestGenerateTemporaryPassword(t *testing.T) {
	seen := make(map[string]struct{})
	for i := 0; i < 25; i++ {
		password, err := generateTemporaryPassword()
		if err != nil {
			t.Fatalf("generateTemporaryPassword() error = %v", err)
		}
		if len(password) != temporaryPasswordLength {
			t.Errorf("panjang password = %d, want %d", len(password), temporaryPasswordLength)
		}
		for _, char := range password {
			if !strings.ContainsRune(temporaryPasswordAlphabet, char) {
				t.Errorf("password %q memuat karakter di luar alphabet: %q", password, char)
			}
		}
		if message := auth.ValidateNewPassword(password); message != "" {
			t.Errorf("password %q tidak memenuhi kebijakan: %s", password, message)
		}
		if _, duplicate := seen[password]; duplicate {
			t.Errorf("password berulang: %q", password)
		}
		seen[password] = struct{}{}
	}
}
