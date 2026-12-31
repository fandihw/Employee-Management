package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

// PasswordHasher adalah dependensi minimal untuk hashing kata sandi sementara.
type PasswordHasher interface {
	Hash(password string) (string, error)
}

// Service berisi use case manajemen akun karyawan oleh Admin/HR.
type Service struct {
	repo             *Repository
	hasher           PasswordHasher
	generatePassword func() (string, error)
}

// NewService membuat service manajemen karyawan.
func NewService(repo *Repository, hasher PasswordHasher) (*Service, error) {
	if repo == nil {
		return nil, errors.New("repository karyawan tidak boleh nil")
	}
	if hasher == nil {
		return nil, errors.New("hasher password tidak boleh nil")
	}
	return &Service{
		repo:             repo,
		hasher:           hasher,
		generatePassword: generateTemporaryPassword,
	}, nil
}

// temporaryPasswordMessage menyesuaikan pesan kebijakan kata sandi dari paket
// auth agar konteksnya kata sandi sementara yang ditetapkan Admin/HR.
func temporaryPasswordMessage(message string) string {
	return strings.Replace(message, "Kata sandi baru", "Kata sandi sementara", 1)
}

func (s *Service) requireAdmin(actor auth.Principal) error {
	if actor.User.Role != auth.RoleAdminHR {
		return ErrForbidden
	}
	return nil
}

// Create membuat akun baru berstatus active (default) atau inactive dengan
// kata sandi sementara. Bila Admin/HR mengisi temporary_password, kata sandi
// itu yang dipakai (tetap divalidasi kebijakan password); bila kosong, server
// membuat kata sandi acak 16 karakter. Kata sandi sementara dikembalikan
// sekali dalam CreateResult dan tidak disimpan mentah.
func (s *Service) Create(ctx context.Context, actor auth.Principal, input Input) (CreateResult, error) {
	if err := s.requireAdmin(actor); err != nil {
		return CreateResult{}, err
	}

	fields := make(map[string]string)
	normalized := normalizeInput(input, true, "", fields)
	providedPassword := input.TemporaryPassword
	if providedPassword != "" {
		if message := auth.ValidateNewPassword(providedPassword); message != "" {
			addField(fields, "temporary_password", temporaryPasswordMessage(message))
		}
	}
	if len(fields) > 0 {
		return CreateResult{}, &ValidationError{Fields: fields}
	}

	var (
		createdID         string
		temporaryPassword string
	)

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		fields := make(map[string]string)
		if err := s.checkUniqueness(ctx, tx, "", normalized.Email, normalized.EmployeeCode, fields); err != nil {
			return err
		}
		if err := s.checkRelations(ctx, tx, "", normalized.Role, normalized.TeamID, normalized.ManagerID, fields); err != nil {
			return err
		}
		if len(fields) > 0 {
			return &ValidationError{Fields: fields}
		}

		password := providedPassword
		if password == "" {
			generated, err := s.generatePassword()
			if err != nil {
				return err
			}
			password = generated
		}
		passwordHash, err := s.hasher.Hash(password)
		if err != nil {
			return fmt.Errorf("membuat hash kata sandi sementara: %w", err)
		}

		id, err := s.repo.insertEmployee(ctx, tx, insertEmployeeParams{
			Name:         normalized.Name,
			Email:        normalized.Email,
			PasswordHash: passwordHash,
			Role:         normalized.Role,
			Status:       normalized.Status,
			EmployeeCode: normalized.EmployeeCode,
			Position:     normalized.Position,
			TeamID:       normalized.TeamID,
			ManagerID:    normalized.ManagerID,
			CreatedBy:    actor.User.ID,
		})
		if err != nil {
			return err
		}

		createdID = id
		temporaryPassword = password
		return nil
	})
	if err != nil {
		return CreateResult{}, err
	}

	view, err := s.Get(ctx, actor, createdID)
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{Employee: view, TemporaryPassword: temporaryPassword}, nil
}

// Get mengembalikan detail satu akun karyawan.
func (s *Service) Get(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return EmployeeView{}, err
	}

	view, err := s.repo.getEmployeeView(ctx, s.repo.pool, id)
	if err != nil {
		return EmployeeView{}, err
	}
	_, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return EmployeeView{}, err
	}
	return presentEmployee(view, location), nil
}

// List mengembalikan daftar akun karyawan dengan filter dan pagination.
func (s *Service) List(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return ListView{}, err
	}
	if filter.Page < 1 {
		return ListView{}, errors.New("halaman daftar karyawan harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxListPerPage {
		return ListView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxListPerPage)
	}

	_, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return ListView{}, err
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	views, total, err := s.repo.listEmployeeViews(ctx, s.repo.pool, filter, filter.PerPage, offset)
	if err != nil {
		return ListView{}, err
	}

	items := make([]EmployeeView, 0, len(views))
	for _, view := range views {
		items = append(items, presentEmployee(view, location))
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	filterView := ListFilterView{
		Search:    stringPtrOrNil(filter.Search),
		Role:      stringPtrOrNil(filter.Role),
		Status:    stringPtrOrNil(filter.Status),
		TeamID:    stringPtrOrNil(filter.TeamID),
		ManagerID: stringPtrOrNil(filter.ManagerID),
	}

	return ListView{
		Items: items,
		Pagination: attendance.Pagination{
			Page:        filter.Page,
			PerPage:     filter.PerPage,
			TotalItems:  total,
			TotalPages:  totalPages,
			HasPrevious: filter.Page > 1,
			HasNext:     filter.Page < totalPages,
		},
		Filter: filterView,
	}, nil
}

// Update memperbarui data akun secara penuh. Menonaktifkan akun mencabut semua
// sesi aktif; riwayat absensi/koreksi tidak dihapus.
func (s *Service) Update(
	ctx context.Context,
	actor auth.Principal,
	id string,
	input Input,
) (EmployeeView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return EmployeeView{}, err
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		target, err := s.repo.lockUser(ctx, tx, id)
		if err != nil {
			return err
		}

		fields := make(map[string]string)
		normalized := normalizeInput(input, false, target.ID, fields)
		if len(fields) > 0 {
			return &ValidationError{Fields: fields}
		}

		if err := s.validateChangeProtections(ctx, tx, actor, target, normalized, fields); err != nil {
			return err
		}
		if len(fields) > 0 {
			return &ValidationError{Fields: fields}
		}

		if err := s.checkUniqueness(ctx, tx, target.ID, normalized.Email, normalized.EmployeeCode, fields); err != nil {
			return err
		}
		if err := s.checkRelations(ctx, tx, target.ID, normalized.Role, normalized.TeamID, normalized.ManagerID, fields); err != nil {
			return err
		}
		if len(fields) > 0 {
			return &ValidationError{Fields: fields}
		}

		if err := s.repo.updateEmployee(ctx, tx, updateEmployeeParams{
			ID:           target.ID,
			Name:         normalized.Name,
			Email:        normalized.Email,
			Role:         normalized.Role,
			Status:       normalized.Status,
			EmployeeCode: normalized.EmployeeCode,
			Position:     normalized.Position,
			TeamID:       normalized.TeamID,
			ManagerID:    normalized.ManagerID,
		}); err != nil {
			return err
		}

		if normalized.Status == auth.StatusInactive {
			if err := s.repo.revokeSessions(ctx, tx, target.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return EmployeeView{}, err
	}

	return s.Get(ctx, actor, id)
}

// Deactivate menonaktifkan akun dan mencabut semua sesi aktifnya. Operasi ini
// idempoten: akun yang sudah inactive mengembalikan data tanpa perubahan.
func (s *Service) Deactivate(ctx context.Context, actor auth.Principal, id string) (EmployeeView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return EmployeeView{}, err
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		target, err := s.repo.lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if target.Status == auth.StatusInactive {
			return s.repo.revokeSessions(ctx, tx, target.ID)
		}

		next := normalizedInput{
			Name:         target.Name,
			Email:        target.Email,
			Role:         target.Role,
			Status:       auth.StatusInactive,
			TeamID:       target.TeamID,
			ManagerID:    target.ManagerID,
			EmployeeCode: target.EmployeeCode,
			Position:     target.Position,
		}
		fields := make(map[string]string)
		if err := s.validateChangeProtections(ctx, tx, actor, target, next, fields); err != nil {
			return err
		}
		if len(fields) > 0 {
			return &ValidationError{Fields: fields}
		}

		if err := s.repo.revokeSessions(ctx, tx, target.ID); err != nil {
			return err
		}
		return s.repo.deactivateUser(ctx, tx, target.ID)
	})
	if err != nil {
		return EmployeeView{}, err
	}

	return s.Get(ctx, actor, id)
}

func (s *Service) organizationLocation(ctx context.Context, q DBTX) (string, *time.Location, error) {
	timezone, err := attendance.OrganizationTimezone(ctx, q)
	if err != nil {
		return "", nil, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return "", nil, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}
	return timezone, location, nil
}

func presentEmployee(view EmployeeView, location *time.Location) EmployeeView {
	view.CreatedAt = view.CreatedAt.In(location)
	view.UpdatedAt = view.UpdatedAt.In(location)
	return view
}

func stringPtrOrNil(value string) *string {
	if value == "" {
		return nil
	}
	copied := value
	return &copied
}

func normalizeInput(input Input, isCreate bool, targetID string, fields map[string]string) normalizedInput {
	var normalized normalizedInput

	name := strings.TrimSpace(input.Name)
	if name == "" {
		addField(fields, "name", "Nama wajib diisi.")
	} else if runeCount(name) > maxNameLength {
		addField(fields, "name", fmt.Sprintf("Nama maksimal %d karakter.", maxNameLength))
	}
	normalized.Name = name

	email := strings.ToLower(strings.TrimSpace(input.Email))
	if message := auth.ValidateEmail(email); message != "" {
		addField(fields, "email", message)
	}
	normalized.Email = email

	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role == "" {
		addField(fields, "role", "Role wajib diisi.")
	} else if !validRole(role) {
		addField(fields, "role", "Role harus karyawan, manajer, atau admin_hr.")
	}
	normalized.Role = auth.Role(role)

	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status == "" {
		if isCreate {
			status = string(auth.StatusActive)
		} else {
			addField(fields, "status", "Status wajib diisi.")
		}
	}
	if status != "" && !validAccountStatus(status) {
		addField(fields, "status", "Status harus active atau inactive.")
	}
	normalized.Status = auth.UserStatus(status)

	employeeCode := normalizeOptionalString(input.EmployeeCode)
	if employeeCode != nil && runeCount(*employeeCode) > maxEmployeeCodeLength {
		addField(fields, "employee_code", fmt.Sprintf("Kode karyawan maksimal %d karakter.", maxEmployeeCodeLength))
	}
	normalized.EmployeeCode = employeeCode

	position := normalizeOptionalString(input.Position)
	if position != nil && runeCount(*position) > maxPositionLength {
		addField(fields, "position", fmt.Sprintf("Jabatan maksimal %d karakter.", maxPositionLength))
	}
	normalized.Position = position

	teamID, _, teamOK := normalizeOptionalUUID(input.TeamID)
	if !teamOK {
		addField(fields, "team_id", "Format team_id tidak valid.")
	}
	normalized.TeamID = teamID

	managerID, _, managerOK := normalizeOptionalUUID(input.ManagerID)
	if !managerOK {
		addField(fields, "manager_id", "Format manager_id tidak valid.")
	}
	normalized.ManagerID = managerID

	if role == string(auth.RoleManajer) && teamID == nil {
		if _, exists := fields["team_id"]; !exists {
			addField(fields, "team_id", "Tim wajib diisi untuk role manajer.")
		}
	}

	if targetID != "" && managerID != nil && strings.EqualFold(*managerID, targetID) {
		addField(fields, "manager_id", "Atasan tidak boleh diri sendiri.")
	}

	return normalized
}

func (s *Service) checkUniqueness(
	ctx context.Context,
	q DBTX,
	excludeID string,
	email string,
	employeeCode *string,
	fields map[string]string,
) error {
	emailTaken, err := s.repo.emailTaken(ctx, q, email, excludeID)
	if err != nil {
		return err
	}
	if emailTaken {
		addField(fields, "email", "Email sudah digunakan.")
	}

	if employeeCode != nil {
		codeTaken, err := s.repo.employeeCodeTaken(ctx, q, *employeeCode, excludeID)
		if err != nil {
			return err
		}
		if codeTaken {
			addField(fields, "employee_code", "Kode karyawan sudah digunakan.")
		}
	}
	return nil
}

func (s *Service) checkRelations(
	ctx context.Context,
	q DBTX,
	targetID string,
	role auth.Role,
	teamID, managerID *string,
	fields map[string]string,
) error {
	if teamID != nil {
		exists, err := s.repo.teamExists(ctx, q, *teamID)
		if err != nil {
			return err
		}
		if !exists {
			addField(fields, "team_id", "Tim tidak ditemukan.")
		}
	}

	if managerID == nil {
		return nil
	}

	candidate, err := s.repo.getCandidate(ctx, q, *managerID)
	if errors.Is(err, errCandidateNotFound) {
		addField(fields, "manager_id", "Atasan harus pengguna aktif dengan role manajer.")
		return nil
	}
	if err != nil {
		return err
	}
	if candidate.Role != auth.RoleManajer || candidate.Status != auth.StatusActive {
		addField(fields, "manager_id", "Atasan harus pengguna aktif dengan role manajer.")
		return nil
	}

	if _, hasTeamError := fields["team_id"]; !hasTeamError {
		if teamID == nil || candidate.TeamID == nil || *candidate.TeamID != *teamID {
			addField(fields, "manager_id", "Atasan harus berada pada tim yang sama dengan karyawan.")
			return nil
		}
	}

	if targetID != "" {
		if _, hasManagerError := fields["manager_id"]; !hasManagerError {
			cycle, err := s.repo.wouldCreateCycle(ctx, q, targetID, *managerID)
			if err != nil {
				return err
			}
			if cycle {
				addField(fields, "manager_id", "Relasi atasan tidak boleh membentuk siklus.")
			}
		}
	}
	return nil
}

func (s *Service) validateChangeProtections(
	ctx context.Context,
	q DBTX,
	actor auth.Principal,
	target userRow,
	next normalizedInput,
	fields map[string]string,
) error {
	if target.ID == actor.User.ID {
		if next.Status == auth.StatusInactive {
			addField(fields, "status", "Anda tidak dapat menonaktifkan akun sendiri.")
		}
		if next.Role != target.Role {
			addField(fields, "role", "Anda tidak dapat mengubah role akun sendiri.")
		}
	}

	if target.Role == auth.RoleAdminHR && target.Status == auth.StatusActive &&
		(next.Role != auth.RoleAdminHR || next.Status != auth.StatusActive) {
		activeAdmins, err := s.repo.lockActiveAdmins(ctx, q)
		if err != nil {
			return err
		}
		others := 0
		for _, adminID := range activeAdmins {
			if adminID != target.ID {
				others++
			}
		}
		if others == 0 {
			if next.Status != auth.StatusActive {
				addField(fields, "status", "Harus tersedia minimal satu Admin/HR aktif.")
			}
			if next.Role != auth.RoleAdminHR {
				addField(fields, "role", "Harus tersedia minimal satu Admin/HR aktif.")
			}
		}
	}

	subordinateCount, err := s.repo.countSubordinates(ctx, q, target.ID)
	if err != nil {
		return err
	}
	if subordinateCount == 0 {
		return nil
	}

	if next.Role != auth.RoleManajer {
		addField(fields, "role", "Role tidak dapat diubah karena masih memiliki bawahan. Pindahkan bawahan terlebih dahulu.")
	}
	if next.Status == auth.StatusInactive {
		addField(fields, "status", "Akun tidak dapat dinonaktifkan karena masih memiliki bawahan. Pindahkan bawahan terlebih dahulu.")
	}
	if !sameOptionalString(target.TeamID, next.TeamID) {
		outside, err := s.repo.countSubordinatesOutsideTeam(ctx, q, target.ID, next.TeamID)
		if err != nil {
			return err
		}
		if outside > 0 {
			addField(fields, "team_id", "Tim tidak dapat diubah karena masih ada bawahan di tim lain.")
		}
	}
	return nil
}

func sameOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
