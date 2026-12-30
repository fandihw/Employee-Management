package attendance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"employee-management/backend/internal/auth"
)

// ManualCorrection membuat atau memperbarui absensi secara langsung oleh
// Admin/HR. Perubahan selalu dicatat di attendance_audit_logs dengan aksi
// koreksi_manual dan alasan wajib.
func (s *Service) ManualCorrection(
	ctx context.Context,
	actor auth.Principal,
	input ManualCorrectionInput,
) (ManualCorrectionResult, error) {
	if actor.User.Role != auth.RoleAdminHR {
		return ManualCorrectionResult{}, ErrForbidden
	}

	employeeID := strings.ToLower(strings.TrimSpace(input.EmployeeID))
	workDate := strings.TrimSpace(input.WorkDate)
	reason := strings.TrimSpace(input.Reason)
	fields := make(map[string]string)

	if employeeID == "" {
		fields["employee_id"] = "Karyawan wajib dipilih."
	} else if !isValidUUID(employeeID) {
		fields["employee_id"] = "Format employee_id tidak valid."
	}
	if workDate == "" {
		fields["work_date"] = "Tanggal kerja wajib diisi."
	} else if !validDate(workDate) {
		fields["work_date"] = "Format tanggal tidak valid. Gunakan YYYY-MM-DD."
	}
	if reason == "" {
		fields["reason"] = "Alasan wajib diisi."
	} else if runeCount(reason) > maxReasonLength {
		fields["reason"] = fmt.Sprintf("Alasan maksimal %d karakter.", maxReasonLength)
	}

	checkIn, checkInMessage := parseRequiredManualTime(input.CheckInAt, "Waktu check-in wajib diisi.")
	if checkInMessage != "" {
		fields["check_in_at"] = checkInMessage
	}
	var checkOut *time.Time
	if input.CheckOutAt != nil {
		trimmed := strings.TrimSpace(*input.CheckOutAt)
		if trimmed != "" {
			parsed, err := time.Parse(time.RFC3339, trimmed)
			if err != nil {
				fields["check_out_at"] = invalidManualTimeMessage
			} else {
				checkOut = &parsed
			}
		}
	}

	if len(fields) > 0 {
		return ManualCorrectionResult{}, &ValidationError{Fields: fields}
	}

	var (
		action       = ManualActionCreated
		attendanceID string
		auditID      int64
	)

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		timezone, err := OrganizationTimezone(ctx, tx)
		if errors.Is(err, ErrOrganizationSettingsNotFound) {
			return ErrScheduleNotConfigured
		}
		if err != nil {
			return err
		}
		location, err := time.LoadLocation(timezone)
		if err != nil {
			return fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
		}

		now := s.now()
		today := now.In(location).Format(dateLayout)
		temporalFields := make(map[string]string)
		if workDate > today {
			temporalFields["work_date"] = "Tanggal kerja tidak boleh di masa depan."
		}
		if checkIn.In(location).Format(dateLayout) != workDate {
			temporalFields["check_in_at"] = "Waktu check-in harus berada pada tanggal kerja."
		} else if checkIn.After(now) {
			temporalFields["check_in_at"] = "Waktu check-in tidak boleh di masa depan."
		}
		if checkOut != nil {
			if checkOut.In(location).Format(dateLayout) != workDate {
				temporalFields["check_out_at"] = "Waktu check-out harus berada pada tanggal kerja."
			} else if checkOut.After(now) {
				temporalFields["check_out_at"] = "Waktu check-out tidak boleh di masa depan."
			}
			if !checkOut.After(*checkIn) {
				temporalFields["check_out_at"] = "Waktu check-out harus setelah waktu check-in."
			}
		}
		if len(temporalFields) > 0 {
			return &ValidationError{Fields: temporalFields}
		}

		if _, err := s.repo.getUserSummary(ctx, tx, employeeID); err != nil {
			return err
		}

		existing, err := s.repo.findAttendanceForManual(ctx, tx, employeeID, workDate, true)
		if err != nil {
			return err
		}

		if existing != nil {
			action = ManualActionUpdated
			attLocation, err := time.LoadLocation(existing.Timezone)
			if err != nil {
				return fmt.Errorf("zona waktu absensi %q tidak valid: %w", existing.Timezone, err)
			}
			status, err := CheckInStatus(
				*checkIn, workDate, existing.ScheduledStart, existing.LateToleranceMinutes, attLocation,
			)
			if err != nil {
				return err
			}
			if err := s.repo.updateManualAttendance(ctx, tx, existing.ID, *checkIn, checkOut, status); err != nil {
				return err
			}
			oldStatus := existing.Status
			newStatus := status
			auditID, err = s.repo.insertManualAudit(ctx, tx, manualAuditParams{
				AttendanceID:  existing.ID,
				ActorID:       actor.User.ID,
				Action:        AuditActionManual,
				OldCheckInAt:  &existing.CheckInAt,
				NewCheckInAt:  checkIn,
				OldCheckOutAt: existing.CheckOutAt,
				NewCheckOutAt: checkOut,
				OldStatus:     &oldStatus,
				NewStatus:     &newStatus,
				Reason:        reason,
			})
			if err != nil {
				return err
			}
			attendanceID = existing.ID
			return nil
		}

		schedule, err := FindEffectiveSchedule(ctx, tx, employeeID, workDate, timezone)
		if errors.Is(err, ErrScheduleNotFound) {
			return &ValidationError{Fields: map[string]string{
				"work_date": "Tidak ada jadwal kerja yang berlaku pada tanggal tersebut.",
			}}
		}
		if err != nil {
			return err
		}
		scheduleLocation, err := time.LoadLocation(schedule.Timezone)
		if err != nil {
			return fmt.Errorf("zona waktu jadwal %q tidak valid: %w", schedule.Timezone, err)
		}
		status, err := CheckInStatus(
			*checkIn, workDate, schedule.WorkStart, schedule.LateToleranceMinutes, scheduleLocation,
		)
		if err != nil {
			return err
		}
		newID, err := s.repo.insertManualAttendance(ctx, tx, insertManualAttendanceParams{
			UserID:               employeeID,
			WorkDate:             workDate,
			CheckInAt:            *checkIn,
			CheckOutAt:           checkOut,
			Status:               status,
			WorkScheduleID:       schedule.ID,
			ScheduleScope:        schedule.Scope,
			ScheduledStart:       schedule.WorkStart,
			ScheduledEnd:         schedule.WorkEnd,
			LateToleranceMinutes: schedule.LateToleranceMinutes,
			Timezone:             schedule.Timezone,
		})
		if err != nil {
			return err
		}
		attendanceID = newID
		newStatus := status
		auditID, err = s.repo.insertManualAudit(ctx, tx, manualAuditParams{
			AttendanceID:  newID,
			ActorID:       actor.User.ID,
			Action:        AuditActionManual,
			NewCheckInAt:  checkIn,
			NewCheckOutAt: checkOut,
			NewStatus:     &newStatus,
			Reason:        reason,
		})
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return ManualCorrectionResult{}, err
	}

	return s.manualCorrectionResult(ctx, action, attendanceID, auditID)
}

// AuditLogs mengembalikan riwayat audit absensi (koreksi pengajuan dan koreksi
// manual) hanya untuk Admin/HR.
func (s *Service) AuditLogs(
	ctx context.Context,
	actor auth.Principal,
	filter AuditLogFilter,
) (AuditLogListView, error) {
	if actor.User.Role != auth.RoleAdminHR {
		return AuditLogListView{}, ErrForbidden
	}
	if filter.Page < 1 {
		return AuditLogListView{}, errors.New("halaman audit log harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxHistoryPerPage {
		return AuditLogListView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxHistoryPerPage)
	}

	timezone, location, err := s.manualOrganizationLocation(ctx, s.repo.pool)
	if err != nil {
		return AuditLogListView{}, err
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	items, total, err := s.repo.listAuditLogViews(
		ctx, s.repo.pool, filter, filter.PerPage, offset,
	)
	if err != nil {
		return AuditLogListView{}, err
	}
	for i := range items {
		items[i] = presentAuditLog(items[i], location)
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	filterView := AuditLogFilterView{Timezone: timezone}
	if filter.EmployeeID != "" {
		value := filter.EmployeeID
		filterView.EmployeeID = &value
	}
	if filter.AttendanceID != "" {
		value := filter.AttendanceID
		filterView.AttendanceID = &value
	}
	if filter.Action != "" {
		value := filter.Action
		filterView.Action = &value
	}
	if filter.From != "" {
		value := filter.From
		filterView.From = &value
	}
	if filter.To != "" {
		value := filter.To
		filterView.To = &value
	}

	return AuditLogListView{
		Items: items,
		Pagination: Pagination{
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

func (s *Service) manualCorrectionResult(
	ctx context.Context,
	action, attendanceID string,
	auditID int64,
) (ManualCorrectionResult, error) {
	_, location, err := s.manualOrganizationLocation(ctx, s.repo.pool)
	if err != nil {
		return ManualCorrectionResult{}, err
	}
	attendanceView, err := s.repo.getAttendanceDetailView(ctx, s.repo.pool, attendanceID)
	if err != nil {
		return ManualCorrectionResult{}, err
	}
	attendanceView.CheckInAt = attendanceView.CheckInAt.In(location)
	if attendanceView.CheckOutAt != nil {
		converted := attendanceView.CheckOutAt.In(location)
		attendanceView.CheckOutAt = &converted
	}
	auditView, err := s.repo.getAuditLogView(ctx, s.repo.pool, auditID)
	if err != nil {
		return ManualCorrectionResult{}, err
	}
	auditView = presentAuditLog(auditView, location)
	return ManualCorrectionResult{
		Action:     action,
		Attendance: attendanceView,
		AuditLog:   auditView,
	}, nil
}

func (s *Service) manualOrganizationLocation(ctx context.Context, q Queryer) (string, *time.Location, error) {
	timezone, err := OrganizationTimezone(ctx, q)
	if errors.Is(err, ErrOrganizationSettingsNotFound) {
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

func parseRequiredManualTime(raw *string, requiredMessage string) (*time.Time, string) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, requiredMessage
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw))
	if err != nil {
		return nil, invalidManualTimeMessage
	}
	return &parsed, ""
}

func presentAuditLog(view AuditLogView, location *time.Location) AuditLogView {
	view.OldCheckInAt = timePointerInLocation(view.OldCheckInAt, location)
	view.NewCheckInAt = timePointerInLocation(view.NewCheckInAt, location)
	view.OldCheckOutAt = timePointerInLocation(view.OldCheckOutAt, location)
	view.NewCheckOutAt = timePointerInLocation(view.NewCheckOutAt, location)
	view.CreatedAt = view.CreatedAt.In(location)
	return view
}

func timePointerInLocation(value *time.Time, location *time.Location) *time.Time {
	if value == nil {
		return nil
	}
	converted := value.In(location)
	return &converted
}
