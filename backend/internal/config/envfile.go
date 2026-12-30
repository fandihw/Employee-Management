package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// loadDotEnv memuat file environment secara opsional.
//
// Urutan pencarian:
//  1. ENV_FILE (wajib ada bila diisi)
//  2. .env di working directory
//  3. ../.env (dipakai saat command dijalankan dari folder backend/)
//
// File yang tidak ada dilewati tanpa error. Variabel yang sudah ada di proses
// tidak ditimpa.
func loadDotEnv() error {
	if path := strings.TrimSpace(os.Getenv("ENV_FILE")); path != "" {
		if err := godotenv.Load(path); err != nil {
			return fmt.Errorf("memuat ENV_FILE %q: %w", path, err)
		}
		return nil
	}

	for _, candidate := range []string{".env", "../.env"} {
		err := godotenv.Load(candidate)
		if err == nil {
			return nil
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		return fmt.Errorf("memuat %s: %w", candidate, err)
	}
	return nil
}
