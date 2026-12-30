package attendance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"employee-management/backend/internal/auth"
)

// Records mengembalikan daftar catatan absensi sesuai cakupan peran aktor.
// Admin/HR melihat seluruh organisasi; Manajer hanya anggota tim yang
// dibimbingnya pada tim yang sama.
func (s *Service) Records(
	ctx context.Context,
	actor auth.Principal,
	filter RecordsFilter,
) (RecordsListView, error) {
	if actor.User.Role != auth.RoleAdminHR && actor.User.Role != auth.RoleManajer {
		return RecordsListView{}, ErrForbidden
	}
	if filter.Page < 1 {
		return RecordsListView{}, errors.New("halaman daftar absensi harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxHistoryPerPage {
		return RecordsListView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxHistoryPerPage)
	}

	timezone, err := s.repo.organizationTimezone(ctx)
	if errors.Is(err, ErrOrganizationSettingsNotFound) {
		return RecordsListView{}, ErrScheduleNotConfigured
	}
	if err != nil {
		return RecordsListView{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return RecordsListView{}, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	items, total, err := s.repo.listRecords(ctx, actor, filter, filter.PerPage, offset)
	if err != nil {
		return RecordsListView{}, err
	}
	for i := range items {
		items[i].CheckInAt = items[i].CheckInAt.In(location)
		items[i].CheckOutAt = recordTimePtrInLocation(items[i].CheckOutAt, location)
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	filterView := RecordsFilterView{Timezone: timezone}
	if filter.Search != "" {
		value := filter.Search
		filterView.Search = &value
	}
	if filter.EmployeeID != "" {
		value := filter.EmployeeID
		filterView.EmployeeID = &value
	}
	if filter.From != "" {
		value := filter.From
		filterView.From = &value
	}
	if filter.To != "" {
		value := filter.To
		filterView.To = &value
	}
	if filter.Status != "" {
		value := filter.Status
		filterView.Status = &value
	}
	if filter.TeamID != "" {
		value := filter.TeamID
		filterView.TeamID = &value
	}
	if filter.Corrected {
		value := true
		filterView.Corrected = &value
	}

	return RecordsListView{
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

// RecordDetail mengembalikan detail satu catatan absensi beserta snapshot
// jadwal, audit trail, dan pengajuan koreksi terkait. Admin/HR boleh semua,
// Manajer hanya anggota timnya, Karyawan hanya catatannya sendiri. Catatan di
// luar cakupan dijawab sebagai tidak ditemukan.
func (s *Service) RecordDetail(
	ctx context.Context,
	actor auth.Principal,
	attendanceID string,
) (RecordDetailView, error) {
	id := normalizeDecisionValue(attendanceID)
	if !isValidUUID(id) {
		return RecordDetailView{}, errAttendanceNotFound
	}

	row, err := s.repo.getRecordDetail(ctx, id)
	if err != nil {
		return RecordDetailView{}, err
	}
	if !canViewRecord(actor, row) {
		return RecordDetailView{}, errAttendanceNotFound
	}

	timezone, err := s.repo.organizationTimezone(ctx)
	if errors.Is(err, ErrOrganizationSettingsNotFound) {
		return RecordDetailView{}, ErrScheduleNotConfigured
	}
	if err != nil {
		return RecordDetailView{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return RecordDetailView{}, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}

	view := row.View
	view.Attendance.CheckInAt = view.Attendance.CheckInAt.In(location)
	view.Attendance.CheckOutAt = recordTimePtrInLocation(view.Attendance.CheckOutAt, location)
	view.Attendance.CreatedAt = view.Attendance.CreatedAt.In(location)
	view.Attendance.UpdatedAt = view.Attendance.UpdatedAt.In(location)

	lateAfter, err := addMinutesToTime(view.Schedule.ScheduledStart, view.Schedule.LateToleranceMinutes)
	if err != nil {
		return RecordDetailView{}, err
	}
	view.Schedule.LateAfter = lateAfter

	auditLogs, err := s.repo.listAuditLogsForAttendance(ctx, id)
	if err != nil {
		return RecordDetailView{}, err
	}
	for i := range auditLogs {
		auditLogs[i] = presentAuditLog(auditLogs[i], location)
	}
	view.AuditLogs = auditLogs

	corrections, err := s.repo.listCorrectionsForRecord(ctx, view.Employee.ID, view.Attendance.WorkDate)
	if err != nil {
		return RecordDetailView{}, err
	}
	for i := range corrections {
		corrections[i].ProposedCheckInAt = recordTimePtrInLocation(corrections[i].ProposedCheckInAt, location)
		corrections[i].ProposedCheckOutAt = recordTimePtrInLocation(corrections[i].ProposedCheckOutAt, location)
		corrections[i].CreatedAt = corrections[i].CreatedAt.In(location)
		corrections[i].DecidedAt = recordTimePtrInLocation(corrections[i].DecidedAt, location)
	}
	view.Corrections = corrections

	return view, nil
}

func canViewRecord(actor auth.Principal, row recordDetailRow) bool {
	// Setiap pengguna boleh membaca catatan absensinya sendiri (termasuk Manajer/Admin/HR).
	if row.EmployeeID == actor.User.ID {
		return true
	}
	switch actor.User.Role {
	case auth.RoleAdminHR:
		return true
	case auth.RoleKaryawan:
		return false
	case auth.RoleManajer:
		if actor.User.TeamID == nil || row.TeamID == nil || row.ManagerID == nil {
			return false
		}
		return *row.TeamID == *actor.User.TeamID && *row.ManagerID == actor.User.ID
	default:
		return false
	}
}
