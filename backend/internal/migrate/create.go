package migrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const maxMigrationVersion = 999999

// CreatedMigration adalah pasangan file migrasi yang baru dibuat.
type CreatedMigration struct {
	Version  int64
	Name     string
	UpPath   string
	DownPath string
}

// CreateMigration membuat pasangan file .up.sql dan .down.sql dengan nomor
// versi berikutnya di folder dir. File yang sudah ada tidak pernah ditimpa.
func CreateMigration(dir, rawName string) (CreatedMigration, error) {
	name, err := normalizeMigrationName(rawName)
	if err != nil {
		return CreatedMigration{}, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return CreatedMigration{}, fmt.Errorf("membaca folder migrasi %q: %w", dir, err)
	}

	var versions []int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		matches := migrationFilePattern.FindStringSubmatch(entry.Name())
		if matches == nil {
			continue
		}
		version, err := strconv.ParseInt(matches[1], 10, 64)
		if err != nil || version < 1 {
			continue
		}
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i] < versions[j] })

	var next int64 = 1
	if len(versions) > 0 {
		next = versions[len(versions)-1] + 1
	}
	if next > maxMigrationVersion {
		return CreatedMigration{}, errors.New("nomor versi migrasi sudah mencapai batas 999999")
	}

	baseName := fmt.Sprintf("%06d_%s", next, name)
	upPath := filepath.Join(dir, baseName+".up.sql")
	downPath := filepath.Join(dir, baseName+".down.sql")

	upContent := fmt.Sprintf(
		"-- %s (up)\n-- Tulis perubahan skema di sini. File ini dijalankan dalam satu transaksi.\n",
		baseName,
	)
	downContent := fmt.Sprintf(
		"-- %s (down)\n-- Tulis pernyataan untuk membatalkan perubahan di atas dengan aman.\n",
		baseName,
	)

	if err := writeExclusive(upPath, upContent); err != nil {
		return CreatedMigration{}, err
	}
	if err := writeExclusive(downPath, downContent); err != nil {
		_ = os.Remove(upPath)
		return CreatedMigration{}, err
	}

	return CreatedMigration{
		Version:  next,
		Name:     name,
		UpPath:   upPath,
		DownPath: downPath,
	}, nil
}

func writeExclusive(path, content string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("file %q sudah ada; tidak ditimpa", path)
		}
		return fmt.Errorf("membuat file %q: %w", path, err)
	}
	if _, err := file.WriteString(content); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("menulis file %q: %w", path, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("menutup file %q: %w", path, err)
	}
	return nil
}

// normalizeMigrationName mengubah input seperti "Add Teams" menjadi "add_teams".
func normalizeMigrationName(raw string) (string, error) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var builder strings.Builder
	lastUnderscore := false
	for _, char := range lower {
		isLetter := char >= 'a' && char <= 'z'
		isDigit := char >= '0' && char <= '9'
		if isLetter || isDigit {
			builder.WriteRune(char)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore && builder.Len() > 0 {
			builder.WriteByte('_')
			lastUnderscore = true
		}
	}

	name := strings.Trim(builder.String(), "_")
	if name == "" || !(name[0] >= 'a' && name[0] <= 'z') {
		return "", errors.New("nama migrasi harus diawali huruf dan hanya berisi huruf, angka, atau underscore (contoh: add_teams)")
	}
	return name, nil
}
