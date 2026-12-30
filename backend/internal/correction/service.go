package correction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

const invalidTimeMessage = "Format waktu tidak valid. Gunakan RFC3339 (contoh 2026-12-29T08:00:00+07:00)."

// Service berisi use case pengajuan koreksi, persetujuan, dan audit trail.
type Service struct {
	repo *Repository
	now  func() time.Time
}

// NewService membuat service koreksi absensi dengan sumber waktu server.
func NewService(repo *Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("repository koreksi tidak boleh nil")
	}
	return &Service{repo: repo, now: time.Now}, nil
}

type timeContext struct {
	timezone string
	location *time.Location
	localNow time.Time
	workDate string
}

type preparedRequest struct {
	WorkDate           string
	ProblemType        string
	ProposedCheckInAt  *time.Time
	ProposedCheckOutAt *time.Time
	Reason             string
	AttendanceID       *string
}

type requestSnapshot struct {
	WorkDate           string     `json:"work_date"`
	ProblemType        string     `json:"problem_type"`
	ProposedCheckInAt  *time.Time `json:"proposed_check_in_at"`
	ProposedCheckOutAt *time.Time `json:"proposed_check_out_at"`
	Reason             string     `json:"reason"`
}

// Create membuat pengajuan koreksi. employeeID kosong berarti pengajuan untuk
// diri sendiri; Manajer dapat mengisi ID anggota tim yang menjadi tanggung
// jawabnya. Pengajuan disimpan berstatus menunggu beserta riwayat "created".
func (s *Service) Create(
	ctx context.Context,
	actor auth.Principal,
	employeeID string,
	input RequestInput,
) (CorrectionView, error) {
	var requestID string

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		target, err := s.resolveCreateTarget(ctx, tx, actor, employeeID)
		if err != nil {
			return err
		}

		now := s.now()
		tc, err := s.timeContext(ctx, tx, now)
		if err != nil {
			return err
		}

		prepared, err := s.prepareRequest(ctx, tx, target.ID, input, now, tc)
		if err != nil {
			return err
		}

		newID, err := s.repo.insertCorrectionRequest(ctx, tx, insertCorrectionParams{
			EmployeeID:         target.ID,
			AttendanceID:       prepared.AttendanceID,
			WorkDate:           prepared.WorkDate,
			ProblemType:        prepared.ProblemType,
			ProposedCheckInAt:  prepared.ProposedCheckInAt,
			ProposedCheckOutAt: prepared.ProposedCheckOutAt,
			Reason:             prepared.Reason,
			CreatedBy:          actor.User.ID,
		})
		if err != nil {
			return err
		}

		changes, err := changesJSON(map[string]any{"after": snapshotPrepared(prepared)})
		if err != nil {
			return err
		}
		if err := s.repo.insertHistory(ctx, tx, newID, "created", actor.User.ID, changes); err != nil {
			return err
		}

		requestID = newID
		return nil
	})
	if err != nil {
		return CorrectionView{}, err
	}

	return s.Get(ctx, actor, requestID)
}

// Get mengembalikan detail satu pengajuan bila berada dalam cakupan akses aktor.
func (s *Service) Get(ctx context.Context, actor auth.Principal, id string) (CorrectionView, error) {
	view, err := s.repo.getCorrectionView(ctx, s.repo.pool, id)
	if err != nil {
		return CorrectionView{}, err
	}

	allowed, err := s.canView(ctx, s.repo.pool, actor, view.Employee.ID)
	if err != nil {
		return CorrectionView{}, err
	}
	if !allowed {
		return CorrectionView{}, ErrNotFound
	}

	_, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return CorrectionView{}, err
	}
	return presentView(view, location), nil
}

// Histories mengembalikan riwayat audit satu pengajuan dengan scope akses
// yang sama seperti Get (pemilik, Manajer pembimbing, Admin/HR).
func (s *Service) Histories(ctx context.Context, actor auth.Principal, id string) (HistoriesView, error) {
	view, err := s.repo.getCorrectionView(ctx, s.repo.pool, id)
	if err != nil {
		return HistoriesView{}, err
	}
	allowed, err := s.canView(ctx, s.repo.pool, actor, view.Employee.ID)
	if err != nil {
		return HistoriesView{}, err
	}
	if !allowed {
		return HistoriesView{}, ErrNotFound
	}

	items, err := s.repo.listHistories(ctx, s.repo.pool, id)
	if err != nil {
		return HistoriesView{}, err
	}
	_, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return HistoriesView{}, err
	}
	for i := range items {
		items[i].CreatedAt = items[i].CreatedAt.In(location)
	}
	return HistoriesView{CorrectionID: id, Items: items}, nil
}

// List mengembalikan pengajuan yang terlihat oleh aktor:
// Karyawan hanya miliknya; Manajer miliknya dan anggota tim yang dibimbingnya;
// Admin/HR seluruh pengajuan.
func (s *Service) List(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error) {
	if filter.Page < 1 {
		return ListView{}, errors.New("halaman daftar koreksi harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxListPerPage {
		return ListView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxListPerPage)
	}

	_, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return ListView{}, err
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	views, total, err := s.repo.listCorrectionViews(
		ctx, s.repo.pool, actor, filter, filter.PerPage, offset,
	)
	if err != nil {
		return ListView{}, err
	}

	items := make([]CorrectionView, 0, len(views))
	for _, view := range views {
		items = append(items, presentView(view, location))
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	pagination := attendance.Pagination{
		Page:        filter.Page,
		PerPage:     filter.PerPage,
		TotalItems:  total,
		TotalPages:  totalPages,
		HasPrevious: filter.Page > 1,
		HasNext:     filter.Page < totalPages,
	}

	filterView := ListFilterView{}
	if filter.Status != "" {
		status := filter.Status
		filterView.Status = &status
	}
	if filter.EmployeeID != "" {
		employeeID := filter.EmployeeID
		filterView.EmployeeID = &employeeID
	}
	if filter.TeamID != "" {
		teamID := filter.TeamID
		filterView.TeamID = &teamID
	}
	if filter.Search != "" {
		search := filter.Search
		filterView.Search = &search
	}
	if filter.From != "" {
		from := filter.From
		filterView.From = &from
	}
	if filter.To != "" {
		to := filter.To
		filterView.To = &to
	}

	return ListView{Items: items, Pagination: pagination, Filter: filterView}, nil
}

// Update mengubah pengajuan yang masih menunggu. Hanya Manajer yang boleh
// mengubah, dan hanya untuk anggota tim yang menjadi tanggung jawabnya.
func (s *Service) Update(
	ctx context.Context,
	actor auth.Principal,
	id string,
	input RequestInput,
) (CorrectionView, error) {
	if actor.User.Role != auth.RoleManajer {
		return CorrectionView{}, ErrForbidden
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		request, err := s.repo.lockCorrectionRequest(ctx, tx, id)
		if err != nil {
			return err
		}

		target, err := s.repo.getUserAccess(ctx, tx, request.EmployeeID)
		if errors.Is(err, errUserNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !canManage(actor, target) {
			return ErrForbidden
		}
		if request.Status != StatusPending {
			return ErrNotPending
		}

		now := s.now()
		tc, err := s.timeContext(ctx, tx, now)
		if err != nil {
			return err
		}

		prepared, err := s.prepareRequest(ctx, tx, request.EmployeeID, input, now, tc)
		if err != nil {
			return err
		}

		if err := s.repo.updateCorrectionRequest(ctx, tx, updateCorrectionParams{
			ID:                 request.ID,
			AttendanceID:       prepared.AttendanceID,
			WorkDate:           prepared.WorkDate,
			ProblemType:        prepared.ProblemType,
			ProposedCheckInAt:  prepared.ProposedCheckInAt,
			ProposedCheckOutAt: prepared.ProposedCheckOutAt,
			Reason:             prepared.Reason,
		}); err != nil {
			return err
		}

		changes, err := changesJSON(map[string]any{
			"before": snapshotRequest(request),
			"after":  snapshotPrepared(prepared),
		})
		if err != nil {
			return err
		}
		return s.repo.insertHistory(ctx, tx, request.ID, "updated", actor.User.ID, changes)
	})
	if err != nil {
		return CorrectionView{}, err
	}

	return s.Get(ctx, actor, id)
}

// Decide memutuskan pengajuan (approve/reject). Hanya Admin/HR. Penolakan
// mewajibkan decision_note. Persetujuan menerapkan perubahan absensi, mencatat
// audit log, dan memperbarui pengajuan dalam satu transaksi.
func (s *Service) Decide(
	ctx context.Context,
	actor auth.Principal,
	id string,
	input DecisionInput,
) (CorrectionView, error) {
	if actor.User.Role != auth.RoleAdminHR {
		return CorrectionView{}, ErrForbidden
	}

	decision := normalizeDecision(input.Decision)
	fields := make(map[string]string)
	if !validDecision(decision) {
		fields["decision"] = "Keputusan harus approve atau reject."
	}

	note := ""
	if input.DecisionNote != nil {
		note = strings.TrimSpace(*input.DecisionNote)
	}
	if runeCount(note) > maxDecisionNoteLength {
		fields["decision_note"] = fmt.Sprintf("Catatan keputusan maksimal %d karakter.", maxDecisionNoteLength)
	}
	if decision == DecisionReject && note == "" {
		fields["decision_note"] = "Catatan keputusan wajib diisi saat menolak pengajuan."
	}
	if len(fields) > 0 {
		return CorrectionView{}, &ValidationError{Fields: fields}
	}

	var finalNote *string
	if note != "" {
		finalNote = &note
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		request, err := s.repo.lockCorrectionRequest(ctx, tx, id)
		if err != nil {
			return err
		}
		if request.Status != StatusPending {
			return ErrNotPending
		}

		if decision == DecisionReject {
			if err := s.repo.markRejected(ctx, tx, id, actor.User.ID, note); err != nil {
				return err
			}
			changes, err := changesJSON(decisionChanges(request.Status, StatusRejected, finalNote))
			if err != nil {
				return err
			}
			return s.repo.insertHistory(ctx, tx, id, "rejected", actor.User.ID, changes)
		}

		attendanceID, err := s.applyApproval(ctx, tx, actor, request)
		if err != nil {
			return err
		}
		if err := s.repo.markApproved(ctx, tx, id, actor.User.ID, finalNote, attendanceID); err != nil {
			return err
		}
		changes, err := changesJSON(decisionChanges(request.Status, StatusApproved, finalNote))
		if err != nil {
			return err
		}
		return s.repo.insertHistory(ctx, tx, id, "approved", actor.User.ID, changes)
	})
	if err != nil {
		return CorrectionView{}, err
	}

	return s.Get(ctx, actor, id)
}

// applyApproval menerapkan perubahan absensi sesuai jenis masalah dan menulis
// attendance_audit_logs. Dipanggil hanya di dalam transaksi keputusan.
func (s *Service) applyApproval(
	ctx context.Context,
	tx pgx.Tx,
	actor auth.Principal,
	request correctionRequest,
) (*string, error) {
	switch request.ProblemType {
	case ProblemForgotCheckIn:
		return s.approveForgotCheckIn(ctx, tx, actor, request)
	case ProblemForgotCheckOut:
		return s.approveForgotCheckOut(ctx, tx, actor, request)
	case ProblemWrongTime:
		return s.approveWrongTime(ctx, tx, actor, request)
	case ProblemOther:
		return s.approveOther(ctx, tx, actor, request)
	default:
		return nil, ErrNotApplicable
	}
}

func (s *Service) approveForgotCheckIn(
	ctx context.Context,
	tx pgx.Tx,
	actor auth.Principal,
	request correctionRequest,
) (*string, error) {
	if request.ProposedCheckInAt == nil {
		return nil, ErrNotApplicable
	}
	if request.ProposedCheckOutAt != nil && !request.ProposedCheckOutAt.After(*request.ProposedCheckInAt) {
		return nil, ErrNotApplicable
	}

	existing, err := s.repo.findAttendance(ctx, tx, request.EmployeeID, request.WorkDate, true)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrNotApplicable
	}

	orgTimezone, err := attendance.OrganizationTimezone(ctx, tx)
	if errors.Is(err, attendance.ErrOrganizationSettingsNotFound) {
		return nil, ErrOrganizationNotConfigured
	}
	if err != nil {
		return nil, err
	}

	schedule, err := attendance.FindEffectiveSchedule(ctx, tx, request.EmployeeID, request.WorkDate, orgTimezone)
	if errors.Is(err, attendance.ErrScheduleNotFound) {
		return nil, ErrNotApplicable
	}
	if err != nil {
		return nil, err
	}

	isWorkday, err := attendance.IsWorkdayDate(schedule.WorkDays, request.WorkDate)
	if err != nil {
		return nil, err
	}
	if !isWorkday {
		return nil, ErrNotApplicable
	}

	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return nil, fmt.Errorf("zona waktu jadwal %q tidak valid: %w", schedule.Timezone, err)
	}
	status, err := attendance.CheckInStatus(
		*request.ProposedCheckInAt,
		request.WorkDate,
		schedule.WorkStart,
		schedule.LateToleranceMinutes,
		location,
	)
	if err != nil {
		return nil, err
	}

	newID, err := s.repo.insertApprovedAttendance(ctx, tx, insertApprovedAttendanceParams{
		UserID:               request.EmployeeID,
		WorkDate:             request.WorkDate,
		CheckInAt:            *request.ProposedCheckInAt,
		CheckOutAt:           request.ProposedCheckOutAt,
		Status:               status,
		WorkScheduleID:       schedule.ID,
		ScheduleScope:        schedule.Scope,
		ScheduledStart:       schedule.WorkStart,
		ScheduledEnd:         schedule.WorkEnd,
		LateToleranceMinutes: schedule.LateToleranceMinutes,
		Timezone:             schedule.Timezone,
	})
	if err != nil {
		return nil, err
	}

	if err := s.repo.insertAttendanceAudit(ctx, tx, attendanceAuditEntry{
		AttendanceID:        newID,
		ActorID:             actor.User.ID,
		OldCheckInAt:        nil,
		NewCheckInAt:        request.ProposedCheckInAt,
		OldCheckOutAt:       nil,
		NewCheckOutAt:       request.ProposedCheckOutAt,
		OldStatus:           nil,
		NewStatus:           &status,
		Reason:              request.Reason,
		CorrectionRequestID: request.ID,
	}); err != nil {
		return nil, err
	}

	return &newID, nil
}

func (s *Service) approveForgotCheckOut(
	ctx context.Context,
	tx pgx.Tx,
	actor auth.Principal,
	request correctionRequest,
) (*string, error) {
	if request.ProposedCheckOutAt == nil {
		return nil, ErrNotApplicable
	}

	existing, err := s.repo.findAttendance(ctx, tx, request.EmployeeID, request.WorkDate, true)
	if err != nil {
		return nil, err
	}
	if existing == nil || existing.CheckOutAt != nil {
		return nil, ErrNotApplicable
	}
	if !request.ProposedCheckOutAt.After(existing.CheckInAt) {
		return nil, ErrNotApplicable
	}

	if err := s.repo.updateApprovedAttendance(
		ctx, tx, existing.ID, existing.CheckInAt, request.ProposedCheckOutAt, existing.Status,
	); err != nil {
		return nil, err
	}

	oldStatus := existing.Status
	newStatus := existing.Status
	if err := s.repo.insertAttendanceAudit(ctx, tx, attendanceAuditEntry{
		AttendanceID:        existing.ID,
		ActorID:             actor.User.ID,
		OldCheckInAt:        &existing.CheckInAt,
		NewCheckInAt:        &existing.CheckInAt,
		OldCheckOutAt:       nil,
		NewCheckOutAt:       request.ProposedCheckOutAt,
		OldStatus:           &oldStatus,
		NewStatus:           &newStatus,
		Reason:              request.Reason,
		CorrectionRequestID: request.ID,
	}); err != nil {
		return nil, err
	}

	return &existing.ID, nil
}

func (s *Service) approveWrongTime(
	ctx context.Context,
	tx pgx.Tx,
	actor auth.Principal,
	request correctionRequest,
) (*string, error) {
	existing, err := s.repo.findAttendance(ctx, tx, request.EmployeeID, request.WorkDate, true)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, ErrNotApplicable
	}

	newCheckIn := existing.CheckInAt
	if request.ProposedCheckInAt != nil {
		newCheckIn = *request.ProposedCheckInAt
	}
	newCheckOut := existing.CheckOutAt
	if request.ProposedCheckOutAt != nil {
		newCheckOut = request.ProposedCheckOutAt
	}
	if newCheckOut != nil && !newCheckOut.After(newCheckIn) {
		return nil, ErrNotApplicable
	}

	location, err := time.LoadLocation(existing.Timezone)
	if err != nil {
		return nil, fmt.Errorf("zona waktu absensi %q tidak valid: %w", existing.Timezone, err)
	}
	newStatus, err := attendance.CheckInStatus(
		newCheckIn,
		request.WorkDate,
		existing.ScheduledStart,
		existing.LateToleranceMinutes,
		location,
	)
	if err != nil {
		return nil, err
	}

	if err := s.repo.updateApprovedAttendance(
		ctx, tx, existing.ID, newCheckIn, newCheckOut, newStatus,
	); err != nil {
		return nil, err
	}

	oldStatus := existing.Status
	if err := s.repo.insertAttendanceAudit(ctx, tx, attendanceAuditEntry{
		AttendanceID:        existing.ID,
		ActorID:             actor.User.ID,
		OldCheckInAt:        &existing.CheckInAt,
		NewCheckInAt:        &newCheckIn,
		OldCheckOutAt:       existing.CheckOutAt,
		NewCheckOutAt:       newCheckOut,
		OldStatus:           &oldStatus,
		NewStatus:           &newStatus,
		Reason:              request.Reason,
		CorrectionRequestID: request.ID,
	}); err != nil {
		return nil, err
	}

	return &existing.ID, nil
}

func (s *Service) approveOther(
	ctx context.Context,
	tx pgx.Tx,
	actor auth.Principal,
	request correctionRequest,
) (*string, error) {
	existing, err := s.repo.findAttendance(ctx, tx, request.EmployeeID, request.WorkDate, true)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}

	if err := s.repo.markAttendanceCorrected(ctx, tx, existing.ID); err != nil {
		return nil, err
	}

	oldStatus := existing.Status
	newStatus := existing.Status
	if err := s.repo.insertAttendanceAudit(ctx, tx, attendanceAuditEntry{
		AttendanceID:        existing.ID,
		ActorID:             actor.User.ID,
		OldCheckInAt:        &existing.CheckInAt,
		NewCheckInAt:        &existing.CheckInAt,
		OldCheckOutAt:       existing.CheckOutAt,
		NewCheckOutAt:       existing.CheckOutAt,
		OldStatus:           &oldStatus,
		NewStatus:           &newStatus,
		Reason:              request.Reason,
		CorrectionRequestID: request.ID,
	}); err != nil {
		return nil, err
	}

	return &existing.ID, nil
}

func (s *Service) resolveCreateTarget(
	ctx context.Context,
	q DBTX,
	actor auth.Principal,
	employeeID string,
) (userAccess, error) {
	requested := strings.ToLower(strings.TrimSpace(employeeID))
	if requested == "" || requested == strings.ToLower(actor.User.ID) {
		return userAccess{ID: actor.User.ID}, nil
	}
	if !isValidUUID(requested) {
		return userAccess{}, &ValidationError{Fields: map[string]string{
			"employee_id": "Format employee_id tidak valid.",
		}}
	}

	target, err := s.repo.getUserAccess(ctx, q, requested)
	if errors.Is(err, errUserNotFound) {
		return userAccess{}, ErrForbidden
	}
	if err != nil {
		return userAccess{}, err
	}
	if !canManage(actor, target) {
		return userAccess{}, ErrForbidden
	}
	return target, nil
}

func (s *Service) canView(
	ctx context.Context,
	q DBTX,
	actor auth.Principal,
	employeeID string,
) (bool, error) {
	if actor.User.Role == auth.RoleAdminHR {
		return true, nil
	}
	if employeeID == actor.User.ID {
		return true, nil
	}
	if actor.User.Role != auth.RoleManajer {
		return false, nil
	}

	target, err := s.repo.getUserAccess(ctx, q, employeeID)
	if errors.Is(err, errUserNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return canManage(actor, target), nil
}

func canManage(actor auth.Principal, target userAccess) bool {
	if actor.User.Role != auth.RoleManajer || actor.User.TeamID == nil {
		return false
	}
	if target.ID == actor.User.ID || target.TeamID == nil || target.ManagerID == nil {
		return false
	}
	return *target.TeamID == *actor.User.TeamID && *target.ManagerID == actor.User.ID
}

func (s *Service) organizationLocation(ctx context.Context, q DBTX) (string, *time.Location, error) {
	timezone, err := attendance.OrganizationTimezone(ctx, q)
	if errors.Is(err, attendance.ErrOrganizationSettingsNotFound) {
		return "", nil, ErrOrganizationNotConfigured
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

func (s *Service) timeContext(ctx context.Context, q DBTX, now time.Time) (timeContext, error) {
	timezone, location, err := s.organizationLocation(ctx, q)
	if err != nil {
		return timeContext{}, err
	}
	localNow := now.In(location)
	return timeContext{
		timezone: timezone,
		location: location,
		localNow: localNow,
		workDate: localNow.Format(dateLayout),
	}, nil
}

// prepareRequest memvalidasi input pengajuan dan aturan per jenis masalah.
// Semua kesalahan field dikumpulkan dalam satu ValidationError.
func (s *Service) prepareRequest(
	ctx context.Context,
	q DBTX,
	targetID string,
	input RequestInput,
	now time.Time,
	tc timeContext,
) (*preparedRequest, error) {
	fields := make(map[string]string)

	workDate := strings.TrimSpace(input.WorkDate)
	if workDate == "" {
		fields["work_date"] = "Tanggal kerja wajib diisi."
	} else if !validDate(workDate) {
		fields["work_date"] = "Format tanggal tidak valid. Gunakan YYYY-MM-DD."
	}

	problemType := strings.ToLower(strings.TrimSpace(input.ProblemType))
	if problemType == "" {
		fields["problem_type"] = "Jenis masalah wajib diisi."
	} else if !validProblemType(problemType) {
		fields["problem_type"] = "Jenis masalah tidak valid. Gunakan lupa_check_in, lupa_check_out, waktu_tercatat_keliru, atau lainnya."
	}

	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		fields["reason"] = "Alasan wajib diisi."
	} else if runeCount(reason) > maxReasonLength {
		fields["reason"] = fmt.Sprintf("Alasan maksimal %d karakter.", maxReasonLength)
	}

	proposedIn, err := parseProposedTime(input.ProposedCheckInAt)
	if err != nil {
		fields["proposed_check_in_at"] = invalidTimeMessage
	}
	proposedOut, err := parseProposedTime(input.ProposedCheckOutAt)
	if err != nil {
		fields["proposed_check_out_at"] = invalidTimeMessage
	}

	// Hentikan lebih awal bila format dasar belum valid.
	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}

	if workDate > tc.workDate {
		fields["work_date"] = "Tanggal kerja tidak boleh di masa depan."
	}

	validateProposedTime := func(value *time.Time, field string) {
		if value == nil {
			return
		}
		if value.In(tc.location).Format(dateLayout) != workDate {
			fields[field] = "Waktu usulan harus berada pada tanggal kerja."
			return
		}
		if value.After(now) {
			fields[field] = "Waktu usulan tidak boleh di masa depan."
		}
	}
	validateProposedTime(proposedIn, "proposed_check_in_at")
	validateProposedTime(proposedOut, "proposed_check_out_at")

	if proposedIn != nil && proposedOut != nil && !proposedOut.After(*proposedIn) {
		fields["proposed_check_out_at"] = "Waktu check-out usulan harus setelah waktu check-in usulan."
	}

	existing, err := s.repo.findAttendance(ctx, q, targetID, workDate, false)
	if err != nil {
		return nil, err
	}

	switch problemType {
	case ProblemForgotCheckIn:
		if proposedIn == nil {
			fields["proposed_check_in_at"] = "Waktu check-in usulan wajib diisi untuk lupa_check_in."
		}
		if existing != nil {
			fields["problem_type"] = "lupa_check_in hanya dapat diajukan untuk tanggal yang belum memiliki catatan absensi."
		}
		if _, hasWorkDateError := fields["work_date"]; !hasWorkDateError {
			schedule, scheduleErr := attendance.FindEffectiveSchedule(ctx, q, targetID, workDate, tc.timezone)
			if errors.Is(scheduleErr, attendance.ErrScheduleNotFound) {
				fields["work_date"] = "Tidak ada jadwal kerja yang berlaku pada tanggal tersebut."
			} else if scheduleErr != nil {
				return nil, scheduleErr
			} else {
				isWorkday, workdayErr := attendance.IsWorkdayDate(schedule.WorkDays, workDate)
				if workdayErr != nil {
					return nil, workdayErr
				}
				if !isWorkday {
					fields["work_date"] = "Tanggal tersebut bukan hari kerja menurut jadwal."
				}
			}
		}

	case ProblemForgotCheckOut:
		if proposedIn != nil {
			fields["proposed_check_in_at"] = "Waktu check-in usulan tidak digunakan untuk lupa_check_out."
		}
		if proposedOut == nil {
			fields["proposed_check_out_at"] = "Waktu check-out usulan wajib diisi untuk lupa_check_out."
		}
		if existing == nil {
			fields["problem_type"] = "lupa_check_out memerlukan catatan check-in pada tanggal tersebut."
		} else if existing.CheckOutAt != nil {
			fields["problem_type"] = "Absensi pada tanggal tersebut sudah memiliki waktu check-out."
		} else if proposedOut != nil && !proposedOut.After(existing.CheckInAt) {
			fields["proposed_check_out_at"] = "Waktu check-out usulan harus setelah waktu check-in yang tercatat."
		}

	case ProblemWrongTime:
		if existing == nil {
			fields["problem_type"] = "waktu_tercatat_keliru memerlukan catatan absensi pada tanggal tersebut."
		}
		if proposedIn == nil && proposedOut == nil {
			fields["proposed_check_in_at"] = "Isi minimal salah satu waktu usulan (check-in atau check-out)."
		}
		if existing != nil && (proposedIn != nil || proposedOut != nil) {
			newIn := existing.CheckInAt
			newOut := existing.CheckOutAt
			if proposedIn != nil {
				if proposedIn.Equal(existing.CheckInAt) {
					fields["proposed_check_in_at"] = "Waktu check-in usulan harus berbeda dari catatan saat ini."
				}
				newIn = *proposedIn
			}
			if proposedOut != nil {
				if existing.CheckOutAt != nil && proposedOut.Equal(*existing.CheckOutAt) {
					fields["proposed_check_out_at"] = "Waktu check-out usulan harus berbeda dari catatan saat ini."
				}
				newOut = proposedOut
			}
			if newOut != nil && !newOut.After(newIn) {
				fields["proposed_check_out_at"] = "Waktu check-out harus setelah waktu check-in."
			}
		}

	case ProblemOther:
		if proposedIn != nil {
			fields["proposed_check_in_at"] = "Waktu usulan tidak digunakan untuk jenis masalah lainnya."
		}
		if proposedOut != nil {
			fields["proposed_check_out_at"] = "Waktu usulan tidak digunakan untuk jenis masalah lainnya."
		}
	}

	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}

	prepared := &preparedRequest{
		WorkDate:           workDate,
		ProblemType:        problemType,
		ProposedCheckInAt:  proposedIn,
		ProposedCheckOutAt: proposedOut,
		Reason:             reason,
	}
	if existing != nil {
		prepared.AttendanceID = &existing.ID
	}
	return prepared, nil
}

func parseProposedTime(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil, errors.New("waktu kosong")
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func presentView(view CorrectionView, location *time.Location) CorrectionView {
	view.ProposedCheckInAt = timePtrInLocation(view.ProposedCheckInAt, location)
	view.ProposedCheckOutAt = timePtrInLocation(view.ProposedCheckOutAt, location)
	view.DecidedAt = timePtrInLocation(view.DecidedAt, location)
	view.CreatedAt = view.CreatedAt.In(location)
	view.UpdatedAt = view.UpdatedAt.In(location)

	if view.CurrentAttendance != nil {
		current := *view.CurrentAttendance
		current.CheckInAt = current.CheckInAt.In(location)
		current.CheckOutAt = timePtrInLocation(current.CheckOutAt, location)
		view.CurrentAttendance = &current
	}
	return view
}

func timePtrInLocation(value *time.Time, location *time.Location) *time.Time {
	if value == nil {
		return nil
	}
	converted := value.In(location)
	return &converted
}

func snapshotPrepared(prepared *preparedRequest) requestSnapshot {
	return requestSnapshot{
		WorkDate:           prepared.WorkDate,
		ProblemType:        prepared.ProblemType,
		ProposedCheckInAt:  prepared.ProposedCheckInAt,
		ProposedCheckOutAt: prepared.ProposedCheckOutAt,
		Reason:             prepared.Reason,
	}
}

func snapshotRequest(request correctionRequest) requestSnapshot {
	return requestSnapshot{
		WorkDate:           request.WorkDate,
		ProblemType:        request.ProblemType,
		ProposedCheckInAt:  request.ProposedCheckInAt,
		ProposedCheckOutAt: request.ProposedCheckOutAt,
		Reason:             request.Reason,
	}
}

func decisionChanges(beforeStatus, afterStatus string, note *string) map[string]any {
	after := map[string]any{"status": afterStatus}
	if note != nil {
		after["decision_note"] = *note
	}
	return map[string]any{
		"before": map[string]any{"status": beforeStatus},
		"after":  after,
	}
}

func changesJSON(changes any) ([]byte, error) {
	encoded, err := json.Marshal(changes)
	if err != nil {
		return nil, fmt.Errorf("menyusun perubahan riwayat koreksi: %w", err)
	}
	return encoded, nil
}
