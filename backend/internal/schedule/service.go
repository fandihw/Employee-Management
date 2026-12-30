package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"employee-management/backend/internal/auth"
)

// Service berisi use case pengaturan jadwal organisasi dan jadwal individual.
type Service struct {
	repo *Repository
	now  func() time.Time
}

// NewService membuat service jadwal dengan sumber waktu server (time.Now).
func NewService(repo *Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("repository jadwal tidak boleh nil")
	}
	return &Service{repo: repo, now: time.Now}, nil
}

func (s *Service) requireAdmin(actor auth.Principal) error {
	if actor.User.Role != auth.RoleAdminHR {
		return ErrForbidden
	}
	return nil
}

func (s *Service) requireManager(actor auth.Principal) error {
	if actor.User.Role != auth.RoleManajer {
		return ErrForbidden
	}
	return nil
}

// GetOrganization mengembalikan jadwal organisasi yang sedang terbuka beserta
// zona waktu organisasi saat ini. Schedule bernilai nil bila belum ada jadwal.
func (s *Service) GetOrganization(ctx context.Context, actor auth.Principal) (OrganizationView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return OrganizationView{}, err
	}

	timezone, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return OrganizationView{}, err
	}

	view := OrganizationView{Timezone: timezone}
	row, err := s.repo.getOpenOrganizationSchedule(ctx, s.repo.pool, false)
	if errors.Is(err, errScheduleNotFound) {
		return view, nil
	}
	if err != nil {
		return OrganizationView{}, err
	}
	presented, err := presentSchedule(row, timezone, location)
	if err != nil {
		return OrganizationView{}, err
	}
	view.Schedule = &presented
	return view, nil
}

// UpdateOrganization mengubah jam kerja organisasi. Perubahan ditulis dalam
// satu transaksi bersama organization_settings.timezone agar zona waktu jadwal
// organisasi dan pengaturan organisasi tetap sama. Versi lama ditutup pada
// tanggal efektif dan versi baru dibuat; bila versi terbuka sudah berlaku pada
// tanggal yang sama, baris tersebut diperbarui di tempat.
func (s *Service) UpdateOrganization(
	ctx context.Context,
	actor auth.Principal,
	input OrganizationInput,
) (OrganizationView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return OrganizationView{}, err
	}

	normalized, fields := normalizeScheduleInput(
		input.WorkStart, input.WorkEnd, input.LateToleranceMinutes, input.WorkDays,
		input.Timezone, true,
	)
	if len(fields) > 0 {
		return OrganizationView{}, &ValidationError{Fields: fields}
	}

	newLocation, err := time.LoadLocation(normalized.Timezone)
	if err != nil {
		return OrganizationView{}, fmt.Errorf("zona waktu %q tidak valid: %w", normalized.Timezone, err)
	}
	effectiveDate := s.now().In(newLocation).Format(dateLayout)
	timezone := normalized.Timezone

	err = pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		if _, err := s.repo.lockOrganizationTimezone(ctx, tx); err != nil {
			if errors.Is(err, errOrganizationSettingsNotFound) {
				return ErrScheduleNotConfigured
			}
			return err
		}

		old, err := s.repo.getOpenOrganizationSchedule(ctx, tx, true)
		hasOld := err == nil
		if err != nil && !errors.Is(err, errScheduleNotFound) {
			return err
		}

		switch {
		case !hasOld:
			newID, err := s.repo.insertSchedule(ctx, tx, insertScheduleParams{
				Scope:                "organization",
				WorkStart:            normalized.WorkStart,
				WorkEnd:              normalized.WorkEnd,
				LateToleranceMinutes: normalized.LateToleranceMinutes,
				WorkDays:             normalized.WorkDays,
				Timezone:             &timezone,
				EffectiveFrom:        effectiveDate,
				CreatedBy:            actor.User.ID,
			})
			if err != nil {
				return err
			}
			after, err := marshalSnapshot(snapshotNormalized(
				normalized, effectiveDate, nil,
			))
			if err != nil {
				return err
			}
			if err := s.repo.insertScheduleAudit(ctx, tx, auditLogParams{
				ScheduleID:    newID,
				Scope:         "organization",
				ActorID:       actor.User.ID,
				AfterValues:   after,
				EffectiveFrom: effectiveDate,
			}); err != nil {
				return err
			}

		case old.EffectiveFrom >= effectiveDate:
			if err := s.repo.updateScheduleFields(ctx, tx, updateScheduleParams{
				ID:                   old.ID,
				WorkStart:            normalized.WorkStart,
				WorkEnd:              normalized.WorkEnd,
				LateToleranceMinutes: normalized.LateToleranceMinutes,
				WorkDays:             normalized.WorkDays,
				Timezone:             &timezone,
				UpdatedBy:            actor.User.ID,
			}); err != nil {
				return err
			}
			before, err := marshalSnapshot(snapshotRow(old))
			if err != nil {
				return err
			}
			after, err := marshalSnapshot(snapshotNormalized(
				normalized, old.EffectiveFrom, old.EffectiveTo,
			))
			if err != nil {
				return err
			}
			if err := s.repo.insertScheduleAudit(ctx, tx, auditLogParams{
				ScheduleID:    old.ID,
				Scope:         "organization",
				ActorID:       actor.User.ID,
				BeforeValues:  before,
				AfterValues:   after,
				EffectiveFrom: old.EffectiveFrom,
			}); err != nil {
				return err
			}

		default:
			if err := s.repo.closeSchedule(ctx, tx, old.ID, effectiveDate, actor.User.ID); err != nil {
				return err
			}
			newID, err := s.repo.insertSchedule(ctx, tx, insertScheduleParams{
				Scope:                "organization",
				WorkStart:            normalized.WorkStart,
				WorkEnd:              normalized.WorkEnd,
				LateToleranceMinutes: normalized.LateToleranceMinutes,
				WorkDays:             normalized.WorkDays,
				Timezone:             &timezone,
				EffectiveFrom:        effectiveDate,
				CreatedBy:            actor.User.ID,
			})
			if err != nil {
				return err
			}
			before, err := marshalSnapshot(snapshotRow(old))
			if err != nil {
				return err
			}
			after, err := marshalSnapshot(snapshotNormalized(
				normalized, effectiveDate, nil,
			))
			if err != nil {
				return err
			}
			if err := s.repo.insertScheduleAudit(ctx, tx, auditLogParams{
				ScheduleID:    newID,
				Scope:         "organization",
				ActorID:       actor.User.ID,
				BeforeValues:  before,
				AfterValues:   after,
				EffectiveFrom: effectiveDate,
			}); err != nil {
				return err
			}
		}
		return s.repo.updateOrganizationTimezone(ctx, tx, normalized.Timezone, actor.User.ID)
	})
	if err != nil {
		return OrganizationView{}, err
	}

	return s.GetOrganization(ctx, actor)
}

// GetIndividual mengembalikan jadwal individual terbuka milik satu anggota tim
// Manajer, atau schedule null bila anggota memakai jadwal organisasi.
func (s *Service) GetIndividual(
	ctx context.Context,
	actor auth.Principal,
	employeeID string,
) (IndividualView, error) {
	if err := s.requireManager(actor); err != nil {
		return IndividualView{}, err
	}

	target, err := s.loadScopedMember(ctx, s.repo.pool, actor, employeeID)
	if err != nil {
		return IndividualView{}, err
	}

	timezone, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return IndividualView{}, err
	}

	view := IndividualView{
		Employee: UserSummary{ID: target.ID, Name: target.Name, Email: target.Email},
	}

	orgRow, err := s.repo.getOpenOrganizationSchedule(ctx, s.repo.pool, false)
	if err != nil && !errors.Is(err, errScheduleNotFound) {
		return IndividualView{}, err
	}
	if err == nil {
		presented, err := presentSchedule(orgRow, timezone, location)
		if err != nil {
			return IndividualView{}, err
		}
		view.OrganizationSchedule = &presented
	}

	row, err := s.repo.getOpenIndividualSchedule(ctx, s.repo.pool, employeeID, false)
	if errors.Is(err, errScheduleNotFound) {
		return view, nil
	}
	if err != nil {
		return IndividualView{}, err
	}
	presented, err := presentSchedule(row, timezone, location)
	if err != nil {
		return IndividualView{}, err
	}
	employee := view.Employee
	presented.Employee = &employee
	view.Schedule = &presented
	return view, nil
}

// PutIndividual membuat atau memperbarui jadwal individual anggota tim yang
// dibimbing Manajer. Jadwal individual selalu mewarisi zona waktu organisasi.
func (s *Service) PutIndividual(
	ctx context.Context,
	actor auth.Principal,
	employeeID string,
	input ScheduleInput,
) (IndividualView, error) {
	if err := s.requireManager(actor); err != nil {
		return IndividualView{}, err
	}
	if !isValidUUID(employeeID) {
		return IndividualView{}, ErrNotFound
	}

	normalized, fields := normalizeScheduleInput(
		input.WorkStart, input.WorkEnd, input.LateToleranceMinutes, input.WorkDays,
		"", false,
	)
	if len(fields) > 0 {
		return IndividualView{}, &ValidationError{Fields: fields}
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		if _, err := s.loadScopedMember(ctx, tx, actor, employeeID); err != nil {
			return err
		}

		_, location, err := s.organizationLocation(ctx, tx)
		if err != nil {
			return err
		}
		effectiveDate := s.now().In(location).Format(dateLayout)

		old, err := s.repo.getOpenIndividualSchedule(ctx, tx, employeeID, true)
		hasOld := err == nil
		if err != nil && !errors.Is(err, errScheduleNotFound) {
			return err
		}

		if hasOld && old.EffectiveFrom >= effectiveDate {
			if err := s.repo.updateScheduleFields(ctx, tx, updateScheduleParams{
				ID:                   old.ID,
				WorkStart:            normalized.WorkStart,
				WorkEnd:              normalized.WorkEnd,
				LateToleranceMinutes: normalized.LateToleranceMinutes,
				WorkDays:             normalized.WorkDays,
				UpdatedBy:            actor.User.ID,
			}); err != nil {
				return err
			}
			before, err := marshalSnapshot(snapshotRow(old))
			if err != nil {
				return err
			}
			after, err := marshalSnapshot(snapshotNormalized(
				normalized, old.EffectiveFrom, old.EffectiveTo,
			))
			if err != nil {
				return err
			}
			return s.repo.insertScheduleAudit(ctx, tx, auditLogParams{
				ScheduleID:    old.ID,
				Scope:         "individual",
				EmployeeID:    &employeeID,
				ActorID:       actor.User.ID,
				BeforeValues:  before,
				AfterValues:   after,
				EffectiveFrom: old.EffectiveFrom,
			})
		}

		var before []byte
		if hasOld {
			if err := s.repo.closeSchedule(ctx, tx, old.ID, effectiveDate, actor.User.ID); err != nil {
				return err
			}
			before, err = marshalSnapshot(snapshotRow(old))
			if err != nil {
				return err
			}
		}

		newID, err := s.repo.insertSchedule(ctx, tx, insertScheduleParams{
			Scope:                "individual",
			UserID:               &employeeID,
			WorkStart:            normalized.WorkStart,
			WorkEnd:              normalized.WorkEnd,
			LateToleranceMinutes: normalized.LateToleranceMinutes,
			WorkDays:             normalized.WorkDays,
			EffectiveFrom:        effectiveDate,
			CreatedBy:            actor.User.ID,
		})
		if err != nil {
			return err
		}
		after, err := marshalSnapshot(snapshotNormalized(normalized, effectiveDate, nil))
		if err != nil {
			return err
		}
		return s.repo.insertScheduleAudit(ctx, tx, auditLogParams{
			ScheduleID:    newID,
			Scope:         "individual",
			EmployeeID:    &employeeID,
			ActorID:       actor.User.ID,
			BeforeValues:  before,
			AfterValues:   after,
			EffectiveFrom: effectiveDate,
		})
	})
	if err != nil {
		return IndividualView{}, err
	}
	return s.GetIndividual(ctx, actor, employeeID)
}

// DeleteIndividual menonaktifkan overriding jadwal individual sehingga anggota
// kembali memakai jadwal organisasi. Operasi idempoten bila tidak ada jadwal
// individual terbuka.
func (s *Service) DeleteIndividual(
	ctx context.Context,
	actor auth.Principal,
	employeeID string,
) (IndividualView, error) {
	if err := s.requireManager(actor); err != nil {
		return IndividualView{}, err
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		if _, err := s.loadScopedMember(ctx, tx, actor, employeeID); err != nil {
			return err
		}

		_, location, err := s.organizationLocation(ctx, tx)
		if err != nil {
			return err
		}
		effectiveDate := s.now().In(location).Format(dateLayout)

		old, err := s.repo.getOpenIndividualSchedule(ctx, tx, employeeID, true)
		if errors.Is(err, errScheduleNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		if old.EffectiveFrom < effectiveDate {
			if err := s.repo.closeSchedule(ctx, tx, old.ID, effectiveDate, actor.User.ID); err != nil {
				return err
			}
			return s.writeDeactivationAudit(ctx, tx, actor, employeeID, old, effectiveDate)
		}

		// Jadwal baru dibuat pada tanggal yang sama: bila belum pernah dipakai
		// absensi, versi tersebut dihapus beserta audit pembuatannya agar override
		// langsung tidak berlaku. Bila sudah direferensikan absensi, tutup mulai
		// hari berikutnya agar snapshot absensi dan FK tetap aman.
		refs, err := s.repo.countAttendanceReferences(ctx, tx, old.ID)
		if err != nil {
			return err
		}
		if refs == 0 {
			if err := s.repo.deleteScheduleAudits(ctx, tx, old.ID); err != nil {
				return err
			}
			if err := s.repo.deleteSchedule(ctx, tx, old.ID); err != nil {
				if errors.Is(err, errScheduleInUse) {
					return s.closeSameDayOverride(ctx, tx, actor, employeeID, old, effectiveDate)
				}
				return err
			}
			return nil
		}
		return s.closeSameDayOverride(ctx, tx, actor, employeeID, old, effectiveDate)
	})
	if err != nil {
		return IndividualView{}, err
	}
	return s.GetIndividual(ctx, actor, employeeID)
}

func (s *Service) closeSameDayOverride(
	ctx context.Context,
	tx pgx.Tx,
	actor auth.Principal,
	employeeID string,
	old scheduleRow,
	effectiveDate string,
) error {
	closeDate, err := nextDate(effectiveDate)
	if err != nil {
		return err
	}
	if closeDate <= old.EffectiveFrom {
		parsed, parseErr := time.Parse(dateLayout, old.EffectiveFrom)
		if parseErr != nil {
			return fmt.Errorf("tanggal efektif jadwal tidak valid: %w", parseErr)
		}
		closeDate = parsed.AddDate(0, 0, 1).Format(dateLayout)
	}
	if err := s.repo.closeSchedule(ctx, tx, old.ID, closeDate, actor.User.ID); err != nil {
		return err
	}
	before, err := marshalSnapshot(snapshotRow(old))
	if err != nil {
		return err
	}
	afterRow := old
	afterRow.EffectiveTo = &closeDate
	afterBytes, err := marshalSnapshot(snapshotRow(afterRow))
	if err != nil {
		return err
	}
	return s.repo.insertScheduleAudit(ctx, tx, auditLogParams{
		ScheduleID:    old.ID,
		Scope:         "individual",
		EmployeeID:    &employeeID,
		ActorID:       actor.User.ID,
		BeforeValues:  before,
		AfterValues:   afterBytes,
		EffectiveFrom: old.EffectiveFrom,
	})
}

func (s *Service) writeDeactivationAudit(
	ctx context.Context,
	tx pgx.Tx,
	actor auth.Principal,
	employeeID string,
	old scheduleRow,
	effectiveDate string,
) error {
	before, err := marshalSnapshot(snapshotRow(old))
	if err != nil {
		return err
	}
	afterRow := old
	afterRow.EffectiveTo = &effectiveDate
	afterBytes, err := marshalSnapshot(snapshotRow(afterRow))
	if err != nil {
		return err
	}
	return s.repo.insertScheduleAudit(ctx, tx, auditLogParams{
		ScheduleID:    old.ID,
		Scope:         "individual",
		EmployeeID:    &employeeID,
		ActorID:       actor.User.ID,
		BeforeValues:  before,
		AfterValues:   afterBytes,
		EffectiveFrom: old.EffectiveFrom,
	})
}

func (s *Service) loadScopedMember(
	ctx context.Context,
	q DBTX,
	actor auth.Principal,
	employeeID string,
) (userAccess, error) {
	id := employeeID
	if !isValidUUID(id) {
		return userAccess{}, ErrNotFound
	}
	target, err := s.repo.getUserAccess(ctx, q, id)
	if err != nil {
		return userAccess{}, err
	}
	if actor.User.Role != auth.RoleManajer || actor.User.TeamID == nil {
		return userAccess{}, ErrNotFound
	}
	if target.ID == actor.User.ID ||
		target.TeamID == nil || target.ManagerID == nil {
		return userAccess{}, ErrNotFound
	}
	if *target.TeamID != *actor.User.TeamID || *target.ManagerID != actor.User.ID {
		return userAccess{}, ErrNotFound
	}
	return target, nil
}

func (s *Service) organizationLocation(ctx context.Context, q DBTX) (string, *time.Location, error) {
	timezone, err := s.repo.organizationTimezone(ctx, q)
	if errors.Is(err, errOrganizationSettingsNotFound) {
		return "", nil, ErrScheduleNotConfigured
	}
	if err != nil {
		return "", nil, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return "", nil, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}
	return timezone, location, nil
}

func presentSchedule(row scheduleRow, orgTimezone string, location *time.Location) (ScheduleView, error) {
	timezone := orgTimezone
	if row.Scope == "organization" && row.Timezone != nil {
		timezone = *row.Timezone
	}
	workDays := make([]int16, len(row.WorkDays))
	copy(workDays, row.WorkDays)

	view := ScheduleView{
		ID:                   row.ID,
		Scope:                row.Scope,
		WorkStart:            row.WorkStart,
		WorkEnd:              row.WorkEnd,
		LateToleranceMinutes: row.LateToleranceMinutes,
		LateAfter:            lateAfter(row.WorkStart, row.LateToleranceMinutes),
		WorkDays:             workDays,
		Timezone:             timezone,
		EffectiveFrom:        row.EffectiveFrom,
		EffectiveTo:          row.EffectiveTo,
		CreatedBy:            row.CreatedBy,
		UpdatedBy:            row.UpdatedBy,
		CreatedAt:            row.CreatedAt.In(location),
		UpdatedAt:            row.UpdatedAt.In(location),
	}
	return view, nil
}

func snapshotRow(row scheduleRow) map[string]any {
	snapshot := map[string]any{
		"work_start":             row.WorkStart,
		"work_end":               row.WorkEnd,
		"late_tolerance_minutes": row.LateToleranceMinutes,
		"work_days":              row.WorkDays,
		"effective_from":         row.EffectiveFrom,
		"effective_to":           row.EffectiveTo,
	}
	if row.Scope == "organization" && row.Timezone != nil {
		snapshot["timezone"] = *row.Timezone
	}
	return snapshot
}

func snapshotNormalized(
	normalized normalizedSchedule,
	effectiveFrom string,
	effectiveTo *string,
) map[string]any {
	snapshot := map[string]any{
		"work_start":             normalized.WorkStart,
		"work_end":               normalized.WorkEnd,
		"late_tolerance_minutes": normalized.LateToleranceMinutes,
		"work_days":              normalized.WorkDays,
		"effective_from":         effectiveFrom,
		"effective_to":           effectiveTo,
	}
	if normalized.Timezone != "" {
		snapshot["timezone"] = normalized.Timezone
	}
	return snapshot
}

func marshalSnapshot(snapshot map[string]any) ([]byte, error) {
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("menyusun snapshot jadwal: %w", err)
	}
	return encoded, nil
}

func nextDate(value string) (string, error) {
	parsed, err := time.Parse(dateLayout, value)
	if err != nil {
		return "", fmt.Errorf("tanggal %q tidak valid: %w", value, err)
	}
	return parsed.AddDate(0, 0, 1).Format(dateLayout), nil
}
