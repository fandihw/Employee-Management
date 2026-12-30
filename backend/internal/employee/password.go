package employee

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"employee-management/backend/internal/auth"
)

// Alphabet menghindari karakter yang mudah tertukar (0/O, 1/l/I) dan hanya
// berisi huruf serta angka.
const temporaryPasswordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// generateTemporaryPassword membuat kata sandi acak 16 karakter yang memenuhi
// kebijakan kata sandi (mengandung huruf dan angka).
func generateTemporaryPassword() (string, error) {
	alphabetSize := big.NewInt(int64(len(temporaryPasswordAlphabet)))
	for attempt := 0; attempt < 20; attempt++ {
		var builder strings.Builder
		builder.Grow(temporaryPasswordLength)
		for i := 0; i < temporaryPasswordLength; i++ {
			index, err := rand.Int(rand.Reader, alphabetSize)
			if err != nil {
				return "", fmt.Errorf("membuat kata sandi sementara: %w", err)
			}
			builder.WriteByte(temporaryPasswordAlphabet[index.Int64()])
		}
		password := builder.String()
		if auth.ValidateNewPassword(password) == "" {
			return password, nil
		}
	}
	return "", errors.New("gagal menghasilkan kata sandi sementara yang memenuhi kebijakan")
}
