package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	sessionTokenBytes  = 32
	sessionTokenLength = sessionTokenBytes * 2
)

// generateSessionToken membuat token opaque acak dan hash SHA-256-nya.
// Hanya hash yang disimpan di database; token mentah hanya dikirim ke klien.
func generateSessionToken() (rawToken, tokenHash string, err error) {
	buffer := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", "", fmt.Errorf("membuat token sesi: %w", err)
	}
	rawToken = hex.EncodeToString(buffer)
	return rawToken, hashSessionToken(rawToken), nil
}

func hashSessionToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func isValidSessionToken(rawToken string) bool {
	if len(rawToken) != sessionTokenLength {
		return false
	}
	_, err := hex.DecodeString(rawToken)
	return err == nil
}

// parseBearerToken mengambil token dari header Authorization: Bearer <token>.
// Skema bearer tidak case-sensitive; token dinormalisasi ke huruf kecil.
func parseBearerToken(header string) (string, bool) {
	fields := strings.Fields(header)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}

	token := strings.ToLower(fields[1])
	if !isValidSessionToken(token) {
		return "", false
	}
	return token, true
}
