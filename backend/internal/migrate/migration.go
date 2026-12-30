// Package migrate mengelola pembacaan file migrasi SQL, pencatatan versi yang
// sudah diterapkan, rollback, dan pembuatan kerangka migrasi baru.
package migrate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Direction menyatakan arah eksekusi sebuah file migrasi.
type Direction string

const (
	DirectionUp   Direction = "up"
	DirectionDown Direction = "down"
)

var migrationFilePattern = regexp.MustCompile(`^(\d{6})_([a-z][a-z0-9_]*)\.(up|down)\.sql$`)

// Definition adalah isi satu file migrasi beserta checksum-nya.
type Definition struct {
	SQL      string
	Checksum string
}

// Migration adalah pasangan file up/down dengan versi yang sama.
type Migration struct {
	Version int64
	Name    string
	Up      Definition
	Down    Definition
}

// Set adalah kumpulan migrasi terurut berdasarkan versi.
type Set struct {
	items     []Migration
	byVersion map[int64]Migration
}

// Load membaca seluruh file migrasi dari fsys. Setiap versi wajib memiliki
// pasangan .up.sql dan .down.sql dengan nama yang sama.
func Load(fsys fs.FS) (*Set, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("membaca folder migrasi: %w", err)
	}

	type builder struct {
		name string
		up   *Definition
		down *Definition
	}
	builders := make(map[int64]*builder)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		fileName := entry.Name()
		matches := migrationFilePattern.FindStringSubmatch(fileName)
		if matches == nil {
			return nil, fmt.Errorf(
				"nama file migrasi tidak valid %q; gunakan format NNNNNN_nama.up.sql atau NNNNNN_nama.down.sql",
				fileName,
			)
		}

		version, err := strconv.ParseInt(matches[1], 10, 64)
		if err != nil || version < 1 {
			return nil, fmt.Errorf("versi migrasi pada %q harus lebih besar dari 0", fileName)
		}
		name := matches[2]
		direction := Direction(matches[3])

		content, err := fs.ReadFile(fsys, fileName)
		if err != nil {
			return nil, fmt.Errorf("membaca %s: %w", fileName, err)
		}
		content = normalizeLineEndings(content)
		if strings.TrimSpace(string(content)) == "" {
			return nil, fmt.Errorf("file migrasi %q kosong", fileName)
		}

		definition := &Definition{
			SQL:      string(content),
			Checksum: checksum(content),
		}

		builderForVersion, exists := builders[version]
		if !exists {
			builderForVersion = &builder{name: name}
			builders[version] = builderForVersion
		}
		if builderForVersion.name != name {
			return nil, fmt.Errorf(
				"versi migrasi %06d dipakai oleh dua nama berbeda: %q dan %q",
				version, builderForVersion.name, name,
			)
		}

		switch direction {
		case DirectionUp:
			if builderForVersion.up != nil {
				return nil, fmt.Errorf("migrasi %06d_%s memiliki lebih dari satu file up", version, name)
			}
			builderForVersion.up = definition
		case DirectionDown:
			if builderForVersion.down != nil {
				return nil, fmt.Errorf("migrasi %06d_%s memiliki lebih dari satu file down", version, name)
			}
			builderForVersion.down = definition
		default:
			return nil, fmt.Errorf("arah migrasi tidak dikenal %q pada %s", direction, fileName)
		}
	}

	versions := make([]int64, 0, len(builders))
	for version := range builders {
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i] < versions[j] })

	set := &Set{
		items:     make([]Migration, 0, len(versions)),
		byVersion: make(map[int64]Migration, len(versions)),
	}
	for _, version := range versions {
		b := builders[version]
		if b.up == nil {
			return nil, fmt.Errorf("migrasi %06d_%s tidak memiliki file .up.sql", version, b.name)
		}
		if b.down == nil {
			return nil, fmt.Errorf("migrasi %06d_%s tidak memiliki file .down.sql", version, b.name)
		}
		migration := Migration{
			Version: version,
			Name:    b.name,
			Up:      *b.up,
			Down:    *b.down,
		}
		set.items = append(set.items, migration)
		set.byVersion[version] = migration
	}

	return set, nil
}

// Items mengembalikan salinan seluruh migrasi terurut dari versi terkecil.
func (s *Set) Items() []Migration {
	out := make([]Migration, len(s.items))
	copy(out, s.items)
	return out
}

// Len mengembalikan jumlah migrasi.
func (s *Set) Len() int {
	return len(s.items)
}

func (s *Set) get(version int64) (Migration, bool) {
	migration, ok := s.byVersion[version]
	return migration, ok
}

// normalizeLineEndings membuat checksum konsisten antara Windows (CRLF) dan
// Unix (LF) serta menghindari perbedaan isi SQL hanya karena line ending.
func normalizeLineEndings(content []byte) []byte {
	content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(content, []byte("\r"), []byte("\n"))
}

func checksum(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
