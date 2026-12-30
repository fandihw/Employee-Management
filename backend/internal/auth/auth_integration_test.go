package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/testdb"
)

func insertTestUser(
	t *testing.T,
	pool *pgxpool.Pool,
	email string,
	role Role,
	status UserStatus,
	passwordHash string,
	mustChangePassword bool,
) string {
	t.Helper()

	var hash any
	if passwordHash != "" {
		hash = passwordHash
	}

	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO users
			(name, email, password_hash, role, status, must_change_password)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id::text`,
		"Test "+string(role), email, hash, string(role), string(status), mustChangePassword,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert test user %s: %v", email, err)
	}
	return id
}

func TestServiceIntegrationLoginSessionAndPassword(t *testing.T) {
	schema := testdb.Setup(t, "auth")
	ctx := context.Background()
	hasher := newHasher(fastPasswordParams)
	repo := NewRepository(schema.Pool)

	service, err := NewService(repo, hasher, time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	initialHash, err := hasher.Hash("Rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	userID := insertTestUser(t, schema.Pool, "user@example.com", RoleKaryawan, StatusActive, initialHash, false)
	insertTestUser(t, schema.Pool, "nonaktif@example.com", RoleKaryawan, StatusInactive, initialHash, false)
	insertTestUser(t, schema.Pool, "pending@example.com", RoleKaryawan, StatusPendingActivation, "", false)

	// Kredensial salah, email tidak dikenal, dan akun tanpa password.
	for _, tc := range []struct {
		name, email, password string
	}{
		{name: "wrong password", email: "user@example.com", password: "Salah123"},
		{name: "unknown email", email: "tidak-ada@example.com", password: "Rahasia123"},
		{name: "pending without password", email: "pending@example.com", password: "Rahasia123"},
		{name: "inactive with wrong password", email: "nonaktif@example.com", password: "Salah123"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := service.Login(ctx, tc.email, tc.password); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
			}
		})
	}

	// Password benar tetapi akun tidak aktif.
	if _, err := service.Login(ctx, "nonaktif@example.com", "Rahasia123"); !errors.Is(err, ErrAccountInactive) {
		t.Fatalf("Login(akun nonaktif) error = %v, want ErrAccountInactive", err)
	}

	// Login sukses; email dinormalisasi.
	login, err := service.Login(ctx, "  User@Example.com ", "Rahasia123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if !isValidSessionToken(login.Token) {
		t.Fatalf("token login tidak valid: %q", login.Token)
	}
	if login.User.ID != userID || login.User.Email != "user@example.com" || login.User.Role != RoleKaryawan {
		t.Errorf("user login tidak sesuai: %+v", login.User)
	}
	if login.User.MustChangePassword {
		t.Error("must_change_password = true, want false")
	}
	remaining := time.Until(login.ExpiresAt)
	if remaining < 50*time.Minute || remaining > 61*time.Minute {
		t.Errorf("sisa masa berlaku sesi = %v, want sekitar 1 jam", remaining)
	}

	// Database hanya menyimpan hash token, bukan token mentah.
	var storedHash string
	var storedSessionID string
	if err := schema.Pool.QueryRow(
		ctx,
		`SELECT id::text, token_hash FROM sessions WHERE user_id = $1::uuid`,
		userID,
	).Scan(&storedSessionID, &storedHash); err != nil {
		t.Fatalf("query session: %v", err)
	}
	if storedHash == login.Token {
		t.Error("token mentah tersimpan di database")
	}
	if storedHash != hashSessionToken(login.Token) {
		t.Errorf("token_hash tidak sesuai dengan SHA-256 token")
	}

	// Authenticate mengembalikan principal dan mengisi last_seen_at.
	principal, err := service.Authenticate(ctx, login.Token)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if principal.User.ID != userID || principal.SessionID != storedSessionID {
		t.Errorf("principal tidak sesuai: %+v", principal)
	}
	var lastSeenAt *time.Time
	if err := schema.Pool.QueryRow(ctx, `SELECT last_seen_at FROM sessions WHERE id = $1::uuid`, storedSessionID).Scan(&lastSeenAt); err != nil {
		t.Fatalf("query last_seen_at: %v", err)
	}
	if lastSeenAt == nil {
		t.Error("last_seen_at masih NULL setelah Authenticate()")
	}

	// Token tidak valid.
	if _, err := service.Authenticate(ctx, "bukan-token"); !errors.Is(err, ErrInvalidSession) {
		t.Errorf("Authenticate(token invalid) error = %v, want ErrInvalidSession", err)
	}
	if _, err := service.Authenticate(ctx, "0000000000000000000000000000000000000000000000000000000000000000"); !errors.Is(err, ErrInvalidSession) {
		t.Errorf("Authenticate(token acak) error = %v, want ErrInvalidSession", err)
	}

	// ChangePassword: validasi dan verifikasi password saat ini.
	if err := service.ChangePassword(ctx, userID, storedSessionID, "Salah123", "Rahasia456"); !errors.Is(err, ErrInvalidCurrentPassword) {
		t.Errorf("ChangePassword(current salah) error = %v, want ErrInvalidCurrentPassword", err)
	}
	var validationErr *ValidationError
	if err := service.ChangePassword(ctx, userID, storedSessionID, "Rahasia123", "lemah"); !errors.As(err, &validationErr) || validationErr.Fields["new_password"] == "" {
		t.Errorf("ChangePassword(new lemah) error = %v, want ValidationError new_password", err)
	}
	if err := service.ChangePassword(ctx, userID, storedSessionID, "Rahasia123", "Rahasia123"); !errors.Is(err, ErrPasswordReuse) {
		t.Errorf("ChangePassword(password sama) error = %v, want ErrPasswordReuse", err)
	}

	// Ganti password sukses; sesi saat ini tetap aktif.
	if err := service.ChangePassword(ctx, userID, storedSessionID, "Rahasia123", "Rahasia456"); err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}
	if _, err := service.Authenticate(ctx, login.Token); err != nil {
		t.Errorf("sesi saat ini tidak boleh ikut dicabut: %v", err)
	}
	if _, err := service.Login(ctx, "user@example.com", "Rahasia123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("login dengan password lama error = %v, want ErrInvalidCredentials", err)
	}

	loginB, err := service.Login(ctx, "user@example.com", "Rahasia456")
	if err != nil {
		t.Fatalf("login dengan password baru error = %v", err)
	}
	if loginB.Token == login.Token {
		t.Error("login kedua harus membuat token sesi baru")
	}

	// Ganti password lewat sesi A harus mencabut sesi lain (sesi B).
	if err := service.ChangePassword(ctx, userID, storedSessionID, "Rahasia456", "Rahasia789"); err != nil {
		t.Fatalf("ChangePassword() kedua error = %v", err)
	}
	if _, err := service.Authenticate(ctx, loginB.Token); !errors.Is(err, ErrInvalidSession) {
		t.Errorf("sesi lain setelah ganti password error = %v, want ErrInvalidSession", err)
	}
	if _, err := service.Authenticate(ctx, login.Token); err != nil {
		t.Errorf("sesi saat ini setelah ganti password kedua error = %v", err)
	}
	if _, err := service.Login(ctx, "user@example.com", "Rahasia456"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("login dengan password lama kedua error = %v, want ErrInvalidCredentials", err)
	}

	loginC, err := service.Login(ctx, "user@example.com", "Rahasia789")
	if err != nil {
		t.Fatalf("login dengan password terbaru error = %v", err)
	}

	// Logout mencabut sesi A; idempoten untuk sesi yang sama.
	if err := service.Logout(ctx, storedSessionID); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := service.Authenticate(ctx, login.Token); !errors.Is(err, ErrInvalidSession) {
		t.Errorf("Authenticate setelah logout error = %v, want ErrInvalidSession", err)
	}
	if err := service.Logout(ctx, storedSessionID); err != nil {
		t.Errorf("Logout() kedua error = %v, want nil (idempoten)", err)
	}
	if _, err := service.Authenticate(ctx, loginC.Token); err != nil {
		t.Errorf("sesi C tidak boleh terpengaruh logout sesi A: %v", err)
	}

	// Sesi kedaluwarsa ditolak. created_at ikut dimundurkan agar constraint
	// sessions_expiry_after_creation (expires_at > created_at) tetap terpenuhi.
	if _, err := schema.Pool.Exec(
		ctx,
		`UPDATE sessions
		 SET created_at = now() - interval '2 hours', expires_at = now() - interval '1 hour'
		 WHERE token_hash = $1`,
		hashSessionToken(loginC.Token),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(ctx, loginC.Token); !errors.Is(err, ErrInvalidSession) {
		t.Errorf("Authenticate(sesi kedaluwarsa) error = %v, want ErrInvalidSession", err)
	}

	// Pengguna yang dinonaktifkan kehilangan akses walau sesinya belum kedaluwarsa.
	loginD, err := service.Login(ctx, "user@example.com", "Rahasia789")
	if err != nil {
		t.Fatalf("login D error = %v", err)
	}
	if _, err := schema.Pool.Exec(ctx, `UPDATE users SET status = 'inactive' WHERE id = $1::uuid`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(ctx, loginD.Token); !errors.Is(err, ErrInvalidSession) {
		t.Errorf("Authenticate(user nonaktif) error = %v, want ErrInvalidSession", err)
	}
}

func TestServiceIntegrationTemporaryPasswordFlow(t *testing.T) {
	schema := testdb.Setup(t, "auth")
	ctx := context.Background()
	hasher := newHasher(fastPasswordParams)

	service, err := NewService(NewRepository(schema.Pool), hasher, time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	temporaryHash, err := hasher.Hash("Sementara123")
	if err != nil {
		t.Fatal(err)
	}
	userID := insertTestUser(t, schema.Pool, "sementara@example.com", RoleKaryawan, StatusActive, temporaryHash, true)

	login, err := service.Login(ctx, "sementara@example.com", "Sementara123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if !login.User.MustChangePassword {
		t.Fatal("must_change_password = false, want true")
	}

	principal, err := service.Authenticate(ctx, login.Token)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if !principal.User.MustChangePassword {
		t.Error("principal.MustChangePassword = false, want true")
	}

	if err := service.ChangePassword(ctx, userID, principal.SessionID, "Sementara123", "Permanen123"); err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}

	after, err := service.Authenticate(ctx, login.Token)
	if err != nil {
		t.Fatalf("Authenticate() setelah ganti password error = %v", err)
	}
	if after.User.MustChangePassword {
		t.Error("must_change_password masih true setelah ChangePassword()")
	}
}
