package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const dummyPasswordForTiming = "dummy-password-untuk-penyamaan-waktu"

// Service berisi use case autentikasi dan sesi.
type Service struct {
	repo       *Repository
	hasher     *Hasher
	sessionTTL time.Duration
	dummyHash  string
}

// NewService membuat service autentikasi. dummyHash dihitung sekali agar email
// yang tidak terdaftar tetap melewati verifikasi Argon2id dengan biaya serupa.
func NewService(repo *Repository, hasher *Hasher, sessionTTL time.Duration) (*Service, error) {
	if repo == nil {
		return nil, errors.New("repository autentikasi tidak boleh nil")
	}
	if hasher == nil {
		return nil, errors.New("hasher password tidak boleh nil")
	}
	if sessionTTL <= 0 {
		return nil, errors.New("durasi sesi harus lebih besar dari 0")
	}

	dummyHash, err := hasher.Hash(dummyPasswordForTiming)
	if err != nil {
		return nil, fmt.Errorf("menyiapkan dummy hash: %w", err)
	}

	return &Service{
		repo:       repo,
		hasher:     hasher,
		sessionTTL: sessionTTL,
		dummyHash:  dummyHash,
	}, nil
}

// Login memvalidasi email dan password lalu membuat sesi baru.
//
// Email yang tidak terdaftar dan password yang salah mengembalikan error yang
// sama (ErrInvalidCredentials). Akun yang password-nya benar tetapi tidak aktif
// mengembalikan ErrAccountInactive.
func (s *Service) Login(ctx context.Context, email, password string) (LoginResult, error) {
	email = normalizeEmail(email)

	record, err := s.repo.findUserByEmail(ctx, email)
	if errors.Is(err, errUserNotFound) {
		_, _ = s.hasher.Verify(password, s.dummyHash)
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}

	if record.PasswordHash == "" {
		_, _ = s.hasher.Verify(password, s.dummyHash)
		return LoginResult{}, ErrInvalidCredentials
	}

	matches, err := s.hasher.Verify(password, record.PasswordHash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("memverifikasi kata sandi: %w", err)
	}
	if !matches {
		return LoginResult{}, ErrInvalidCredentials
	}
	if record.Status != StatusActive {
		return LoginResult{}, ErrAccountInactive
	}

	rawToken, tokenHash, err := generateSessionToken()
	if err != nil {
		return LoginResult{}, err
	}

	_, expiresAt, err := s.repo.createSession(ctx, record.User.ID, tokenHash, s.sessionTTL)
	if err != nil {
		return LoginResult{}, err
	}

	return LoginResult{
		Token:     rawToken,
		ExpiresAt: expiresAt,
		User:      record.User,
	}, nil
}

// Profile mengembalikan data pengguna yang sedang login beserta tim, atasan
// langsung, dan zona waktu organisasi.
func (s *Service) Profile(ctx context.Context, userID string) (Profile, error) {
	profile, err := s.repo.findProfile(ctx, userID)
	if errors.Is(err, errUserNotFound) {
		return Profile{}, ErrInvalidSession
	}
	if err != nil {
		return Profile{}, err
	}
	return profile, nil
}

// Authenticate memvalidasi token sesi dan mengembalikan principal pengguna aktif.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (Principal, error) {
	if !isValidSessionToken(rawToken) {
		return Principal{}, ErrInvalidSession
	}
	return s.repo.findSessionPrincipal(ctx, hashSessionToken(rawToken))
}

// Logout mencabut sesi yang sedang dipakai.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	return s.repo.revokeSession(ctx, sessionID)
}

// ChangePassword mengganti kata sandi pengguna setelah memverifikasi kata sandi
// saat ini, mematikan flag must_change_password, dan mencabut sesi lain.
func (s *Service) ChangePassword(
	ctx context.Context,
	userID, currentSessionID, currentPassword, newPassword string,
) error {
	if message := ValidateNewPassword(newPassword); message != "" {
		return &ValidationError{Fields: map[string]string{"new_password": message}}
	}

	record, err := s.repo.findUserByID(ctx, userID)
	if errors.Is(err, errUserNotFound) {
		return ErrInvalidSession
	}
	if err != nil {
		return err
	}
	if record.PasswordHash == "" {
		return ErrInvalidCurrentPassword
	}

	matches, err := s.hasher.Verify(currentPassword, record.PasswordHash)
	if err != nil {
		return fmt.Errorf("memverifikasi kata sandi saat ini: %w", err)
	}
	if !matches {
		return ErrInvalidCurrentPassword
	}
	if newPassword == currentPassword {
		return ErrPasswordReuse
	}

	newHash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("membuat hash kata sandi baru: %w", err)
	}

	return s.repo.updatePassword(ctx, userID, currentSessionID, newHash)
}
