package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	passwordSaltLength = 16
	passwordKeyLength  = 32

	maxPasswordMemoryKiB   = 256 * 1024 // 256 MiB
	maxPasswordIterations  = 10
	maxPasswordParallelism = 16
	minPasswordHashSaltLen = 8
	maxPasswordHashSaltLen = 64
	minPasswordHashKeyLen  = 16
	maxPasswordHashKeyLen  = 64
)

// PasswordParams adalah parameter Argon2id yang disimpan bersama hash.
type PasswordParams struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
}

// DefaultPasswordParams mengikuti rekomendasi OWASP untuk Argon2id
// (64 MiB memori, 3 iterasi, paralelisme 2).
var DefaultPasswordParams = PasswordParams{
	MemoryKiB:   64 * 1024,
	Iterations:  3,
	Parallelism: 2,
}

// Hasher melakukan hashing dan verifikasi password dengan Argon2id.
type Hasher struct {
	params PasswordParams
}

// NewHasher membuat hasher dengan parameter default.
func NewHasher() *Hasher {
	return &Hasher{params: DefaultPasswordParams}
}

// newHasher dipakai test untuk mempercepat hashing tanpa mengubah produksi.
func newHasher(params PasswordParams) *Hasher {
	return &Hasher{params: params}
}

// Hash menghasilkan hash Argon2id berformat PHC:
// $argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>.
func (h *Hasher) Hash(password string) (string, error) {
	if password == "" {
		return "", errors.New("password kosong tidak boleh di-hash")
	}
	if err := validatePasswordParams(h.params); err != nil {
		return "", err
	}

	salt := make([]byte, passwordSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("membuat salt password: %w", err)
	}

	key := argon2.IDKey(
		[]byte(password),
		salt,
		h.params.Iterations,
		h.params.MemoryKiB,
		h.params.Parallelism,
		passwordKeyLength,
	)

	encoding := base64.RawStdEncoding
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		h.params.MemoryKiB,
		h.params.Iterations,
		h.params.Parallelism,
		encoding.EncodeToString(salt),
		encoding.EncodeToString(key),
	), nil
}

// Verify memeriksa apakah password cocok dengan hash Argon2id.
// Error hanya dikembalikan bila hash tidak valid, bukan saat password salah.
func (h *Hasher) Verify(password, encodedHash string) (bool, error) {
	if encodedHash == "" {
		return false, errors.New("hash password kosong")
	}

	params, salt, expected, err := decodePasswordHash(encodedHash)
	if err != nil {
		return false, err
	}

	actual := argon2.IDKey(
		[]byte(password),
		salt,
		params.Iterations,
		params.MemoryKiB,
		params.Parallelism,
		uint32(len(expected)),
	)

	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func validatePasswordParams(params PasswordParams) error {
	switch {
	case params.MemoryKiB == 0:
		return errors.New("parameter memori Argon2id harus lebih besar dari 0")
	case params.MemoryKiB > maxPasswordMemoryKiB:
		return fmt.Errorf("parameter memori Argon2id melebihi batas %d KiB", maxPasswordMemoryKiB)
	case params.Iterations == 0:
		return errors.New("parameter iterasi Argon2id harus lebih besar dari 0")
	case params.Iterations > maxPasswordIterations:
		return fmt.Errorf("parameter iterasi Argon2id melebihi batas %d", maxPasswordIterations)
	case params.Parallelism == 0:
		return errors.New("parameter paralelisme Argon2id harus lebih besar dari 0")
	case params.Parallelism > maxPasswordParallelism:
		return fmt.Errorf("parameter paralelisme Argon2id melebihi batas %d", maxPasswordParallelism)
	}
	return nil
}

func decodePasswordHash(encodedHash string) (PasswordParams, []byte, []byte, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return PasswordParams{}, nil, nil, errors.New("format hash password tidak dikenali")
	}

	version, err := parseHashParam(parts[2], "v", 32)
	if err != nil {
		return PasswordParams{}, nil, nil, fmt.Errorf("versi hash password tidak valid: %w", err)
	}
	if version != argon2.Version {
		return PasswordParams{}, nil, nil, fmt.Errorf("versi Argon2id %d tidak didukung", version)
	}

	paramParts := strings.Split(parts[3], ",")
	if len(paramParts) != 3 {
		return PasswordParams{}, nil, nil, errors.New("parameter hash password tidak lengkap")
	}
	memory, err := parseHashParam(paramParts[0], "m", 32)
	if err != nil {
		return PasswordParams{}, nil, nil, err
	}
	iterations, err := parseHashParam(paramParts[1], "t", 32)
	if err != nil {
		return PasswordParams{}, nil, nil, err
	}
	parallelism, err := parseHashParam(paramParts[2], "p", 8)
	if err != nil {
		return PasswordParams{}, nil, nil, err
	}

	params := PasswordParams{
		MemoryKiB:   uint32(memory),
		Iterations:  uint32(iterations),
		Parallelism: uint8(parallelism),
	}
	if err := validatePasswordParams(params); err != nil {
		return PasswordParams{}, nil, nil, err
	}

	encoding := base64.RawStdEncoding
	salt, err := encoding.DecodeString(parts[4])
	if err != nil {
		return PasswordParams{}, nil, nil, fmt.Errorf("salt hash password tidak valid: %w", err)
	}
	if len(salt) < minPasswordHashSaltLen || len(salt) > maxPasswordHashSaltLen {
		return PasswordParams{}, nil, nil, errors.New("panjang salt hash password di luar batas")
	}

	key, err := encoding.DecodeString(parts[5])
	if err != nil {
		return PasswordParams{}, nil, nil, fmt.Errorf("kunci hash password tidak valid: %w", err)
	}
	if len(key) < minPasswordHashKeyLen || len(key) > maxPasswordHashKeyLen {
		return PasswordParams{}, nil, nil, errors.New("panjang kunci hash password di luar batas")
	}

	return params, salt, key, nil
}

func parseHashParam(part, name string, bitSize int) (uint64, error) {
	prefix := name + "="
	if !strings.HasPrefix(part, prefix) {
		return 0, fmt.Errorf("parameter %q tidak valid", part)
	}
	value, err := strconv.ParseUint(strings.TrimPrefix(part, prefix), 10, bitSize)
	if err != nil {
		return 0, fmt.Errorf("parameter %q tidak valid: %w", part, err)
	}
	return value, nil
}
