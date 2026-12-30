package auth

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	passwordMinLength = 8
	passwordMaxLength = 128
	emailMaxLength    = 255
)

var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// normalizeEmail menyeragamkan email sebelum validasi, query, dan penyimpanan.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail memvalidasi email yang sudah dinormalisasi dan mengembalikan
// pesan kesalahan berbahasa Indonesia, atau string kosong bila valid.
func ValidateEmail(email string) string {
	if email == "" {
		return "Email wajib diisi."
	}
	if len(email) > emailMaxLength {
		return fmt.Sprintf("Email maksimal %d karakter.", emailMaxLength)
	}
	if !emailPattern.MatchString(email) {
		return "Format email tidak valid."
	}
	return ""
}

// ValidateNewPassword memvalidasi kebijakan kata sandi baru:
// 8-128 karakter serta mengandung minimal satu huruf dan satu angka.
func ValidateNewPassword(password string) string {
	length := utf8.RuneCountInString(password)
	if length == 0 {
		return "Kata sandi baru wajib diisi."
	}
	if length < passwordMinLength {
		return fmt.Sprintf("Kata sandi baru minimal %d karakter.", passwordMinLength)
	}
	if length > passwordMaxLength {
		return fmt.Sprintf("Kata sandi baru maksimal %d karakter.", passwordMaxLength)
	}

	var hasLetter, hasDigit bool
	for _, char := range password {
		if unicode.IsLetter(char) {
			hasLetter = true
		}
		if unicode.IsDigit(char) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return "Kata sandi baru harus mengandung minimal satu huruf dan satu angka."
	}
	return ""
}

func validateLoginPassword(password string) string {
	if password == "" {
		return "Kata sandi wajib diisi."
	}
	if utf8.RuneCountInString(password) > passwordMaxLength {
		return fmt.Sprintf("Kata sandi maksimal %d karakter.", passwordMaxLength)
	}
	return ""
}

func validateCurrentPassword(password string) string {
	if password == "" {
		return "Kata sandi saat ini wajib diisi."
	}
	if utf8.RuneCountInString(password) > passwordMaxLength {
		return fmt.Sprintf("Kata sandi saat ini maksimal %d karakter.", passwordMaxLength)
	}
	return ""
}
