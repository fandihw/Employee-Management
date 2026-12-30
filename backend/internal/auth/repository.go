package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository mengakses tabel users dan sessions.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat repository autentikasi di atas connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) findUserByEmail(ctx context.Context, email string) (userRecord, error) {
	const query = `
		SELECT id::text, name, email, COALESCE(password_hash, ''), role, status,
		       employee_code, position, team_id::text, manager_id::text,
		       must_change_password, created_at, updated_at
		FROM users
		WHERE lower(email) = $1`

	record, err := scanUserRecord(r.pool.QueryRow(ctx, query, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return userRecord{}, errUserNotFound
	}
	if err != nil {
		return userRecord{}, fmt.Errorf("mencari pengguna berdasarkan email: %w", err)
	}
	return record, nil
}

func (r *Repository) findProfile(ctx context.Context, userID string) (Profile, error) {
	const query = `
		SELECT u.id::text, u.name, u.email, u.role, u.status,
		       u.employee_code, u.position, u.team_id::text, u.manager_id::text,
		       u.must_change_password, u.created_at, u.updated_at,
		       t.id::text, t.name,
		       m.id::text, m.name, m.email,
		       COALESCE((SELECT timezone FROM organization_settings WHERE id = 1), '')
		FROM users u
		LEFT JOIN teams t ON t.id = u.team_id
		LEFT JOIN users m ON m.id = u.manager_id
		WHERE u.id = $1::uuid`

	var (
		profile                             Profile
		role, status                        string
		teamID, teamName                    *string
		managerID, managerName, managerMail *string
	)
	err := r.pool.QueryRow(ctx, query, userID).Scan(
		&profile.User.ID,
		&profile.User.Name,
		&profile.User.Email,
		&role,
		&status,
		&profile.User.EmployeeCode,
		&profile.User.Position,
		&profile.User.TeamID,
		&profile.User.ManagerID,
		&profile.User.MustChangePassword,
		&profile.User.CreatedAt,
		&profile.User.UpdatedAt,
		&teamID,
		&teamName,
		&managerID,
		&managerName,
		&managerMail,
		&profile.OrganizationTimezone,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, errUserNotFound
	}
	if err != nil {
		return Profile{}, fmt.Errorf("membaca profil pengguna: %w", err)
	}

	profile.User.Role = Role(role)
	profile.User.Status = UserStatus(status)
	if teamID != nil {
		team := &TeamSummary{ID: *teamID}
		if teamName != nil {
			team.Name = *teamName
		}
		profile.Team = team
	}
	if managerID != nil {
		manager := &ManagerSummary{ID: *managerID}
		if managerName != nil {
			manager.Name = *managerName
		}
		if managerMail != nil {
			manager.Email = *managerMail
		}
		profile.Manager = manager
	}
	return profile, nil
}

func (r *Repository) findUserByID(ctx context.Context, userID string) (userRecord, error) {
	const query = `
		SELECT id::text, name, email, COALESCE(password_hash, ''), role, status,
		       employee_code, position, team_id::text, manager_id::text,
		       must_change_password, created_at, updated_at
		FROM users
		WHERE id = $1::uuid`

	record, err := scanUserRecord(r.pool.QueryRow(ctx, query, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return userRecord{}, errUserNotFound
	}
	if err != nil {
		return userRecord{}, fmt.Errorf("mencari pengguna berdasarkan id: %w", err)
	}
	return record, nil
}

func (r *Repository) createSession(
	ctx context.Context,
	userID string,
	tokenHash string,
	ttl time.Duration,
) (sessionID string, expiresAt time.Time, err error) {
	const query = `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2, now() + ($3::bigint * interval '1 microsecond'))
		RETURNING id::text, expires_at`

	err = r.pool.QueryRow(ctx, query, userID, tokenHash, ttl.Microseconds()).Scan(&sessionID, &expiresAt)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("membuat sesi: %w", err)
	}
	return sessionID, expiresAt, nil
}

func (r *Repository) findSessionPrincipal(ctx context.Context, tokenHash string) (Principal, error) {
	// Data-modifying CTE di bawah memperbarui last_seen_at paling sering sekali
	// per menit, lalu query utama mengambil identitas sesi dan pengguna aktif.
	const query = `
		WITH touched AS (
			UPDATE sessions
			SET last_seen_at = now()
			WHERE token_hash = $1
			  AND revoked_at IS NULL
			  AND expires_at > now()
			  AND (last_seen_at IS NULL OR last_seen_at < now() - interval '1 minute')
			RETURNING id
		)
		SELECT s.id::text, s.expires_at,
		       u.id::text, u.name, u.email, u.role, u.status,
		       u.employee_code, u.position, u.team_id::text, u.manager_id::text,
		       u.must_change_password, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > now()
		  AND u.status = 'active'`

	var (
		principal Principal
		role      string
		status    string
	)
	err := r.pool.QueryRow(ctx, query, tokenHash).Scan(
		&principal.SessionID,
		&principal.ExpiresAt,
		&principal.User.ID,
		&principal.User.Name,
		&principal.User.Email,
		&role,
		&status,
		&principal.User.EmployeeCode,
		&principal.User.Position,
		&principal.User.TeamID,
		&principal.User.ManagerID,
		&principal.User.MustChangePassword,
		&principal.User.CreatedAt,
		&principal.User.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrInvalidSession
	}
	if err != nil {
		return Principal{}, fmt.Errorf("mencari sesi: %w", err)
	}

	principal.User.Role = Role(role)
	principal.User.Status = UserStatus(status)
	return principal, nil
}

func (r *Repository) revokeSession(ctx context.Context, sessionID string) error {
	const query = `
		UPDATE sessions
		SET revoked_at = now()
		WHERE id = $1::uuid AND revoked_at IS NULL`

	if _, err := r.pool.Exec(ctx, query, sessionID); err != nil {
		return fmt.Errorf("mencabut sesi: %w", err)
	}
	return nil
}

func (r *Repository) updatePassword(ctx context.Context, userID, currentSessionID, newHash string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(
			ctx,
			`UPDATE users
			 SET password_hash = $1, must_change_password = false, updated_at = now()
			 WHERE id = $2::uuid`,
			newHash, userID,
		)
		if err != nil {
			return fmt.Errorf("memperbarui kata sandi: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return errUserNotFound
		}

		// Sesi lain dicabut; sesi yang sedang dipakai untuk mengganti password tetap aktif.
		if _, err := tx.Exec(
			ctx,
			`UPDATE sessions
			 SET revoked_at = now()
			 WHERE user_id = $1::uuid AND id <> $2::uuid AND revoked_at IS NULL`,
			userID, currentSessionID,
		); err != nil {
			return fmt.Errorf("mencabut sesi lain: %w", err)
		}
		return nil
	})
}

func scanUserRecord(row pgx.Row) (userRecord, error) {
	var (
		record userRecord
		role   string
		status string
	)
	err := row.Scan(
		&record.User.ID,
		&record.User.Name,
		&record.User.Email,
		&record.PasswordHash,
		&role,
		&status,
		&record.User.EmployeeCode,
		&record.User.Position,
		&record.User.TeamID,
		&record.User.ManagerID,
		&record.User.MustChangePassword,
		&record.User.CreatedAt,
		&record.User.UpdatedAt,
	)
	if err != nil {
		return userRecord{}, err
	}
	record.User.Role = Role(role)
	record.User.Status = UserStatus(status)
	return record, nil
}
