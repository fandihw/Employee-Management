package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

const (
	defaultAuditPage    = 1
	defaultAuditPerPage = 10
	maxAuditPerPage     = 100
)

// ListIndividual mengembalikan daftar jadwal individual. Admin/HR melihat
// seluruh karyawan yang memiliki jadwal individual terbuka; Manajer melihat
// seluruh anggota tim aktifnya beserta jadwal individual (bila ada).
func (s *Service) ListIndividual(ctx context.Context, actor auth.Principal) (IndividualListView, error) {
	if actor.User.Role != auth.RoleAdminHR && actor.User.Role != auth.RoleManajer {
		return IndividualListView{}, ErrForbidden
	}

	timezone, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return IndividualListView{}, err
	}
	view := IndividualListView{
		Items:    make([]IndividualListItem, 0),
		Timezone: timezone,
	}

	orgRow, err := s.repo.getOpenOrganizationSchedule(ctx, s.repo.pool, false)
	if err == nil {
		presented, err := presentSchedule(orgRow, timezone, location)
		if err != nil {
			return IndividualListView{}, err
		}
		view.OrganizationSchedule = &presented
	} else if !errors.Is(err, errScheduleNotFound) {
		return IndividualListView{}, err
	}

	var rows []individualListRow
	if actor.User.Role == auth.RoleAdminHR {
		rows, err = s.repo.listOpenIndividualMembers(ctx, s.repo.pool)
	} else {
		if actor.User.TeamID == nil {
			return view, nil
		}
		rows, err = s.repo.listTeamMembersWithSchedule(ctx, s.repo.pool, actor.User.ID, *actor.User.TeamID)
	}
	if err != nil {
		return IndividualListView{}, err
	}

	for _, row := range rows {
		item := IndividualListItem{Employee: row.Employee}
		if row.Schedule != nil {
			presented, err := presentSchedule(*row.Schedule, timezone, location)
			if err != nil {
				return IndividualListView{}, err
			}
			employee := UserSummary{ID: row.Employee.ID, Name: row.Employee.Name, Email: row.Employee.Email}
			presented.Employee = &employee
			item.Schedule = &presented
		}
		view.Items = append(view.Items, item)
	}
	return view, nil
}

// AuditLogs mengembalikan riwayat perubahan jadwal (khusus Admin/HR).
func (s *Service) AuditLogs(
	ctx context.Context,
	actor auth.Principal,
	filter AuditLogFilter,
) (AuditLogListView, error) {
	if actor.User.Role != auth.RoleAdminHR {
		return AuditLogListView{}, ErrForbidden
	}
	if filter.Page < 1 {
		return AuditLogListView{}, errors.New("halaman audit jadwal harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxAuditPerPage {
		return AuditLogListView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxAuditPerPage)
	}

	_, location, err := s.organizationLocation(ctx, s.repo.pool)
	if err != nil {
		return AuditLogListView{}, err
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	items, total, err := s.repo.listScheduleAuditLogs(ctx, s.repo.pool, filter, filter.PerPage, offset)
	if err != nil {
		return AuditLogListView{}, err
	}
	for i := range items {
		items[i].CreatedAt = items[i].CreatedAt.In(location)
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}
	return AuditLogListView{
		Items: items,
		Pagination: attendance.Pagination{
			Page:        filter.Page,
			PerPage:     filter.PerPage,
			TotalItems:  total,
			TotalPages:  totalPages,
			HasPrevious: filter.Page > 1,
			HasNext:     filter.Page < totalPages,
		},
		Filter: filter.Scope,
	}, nil
}

type individualListRow struct {
	Employee ScheduleMember
	Schedule *scheduleRow
}

// listOpenIndividualMembers mengembalikan seluruh karyawan yang memiliki
// jadwal individual terbuka beserta jadwalnya (khusus Admin/HR).
func (r *Repository) listOpenIndividualMembers(ctx context.Context, q DBTX) ([]individualListRow, error) {
	const query = `
		SELECT e.id::text, e.name, e.email, e.position, e.status,
		       e.team_id::text, t.name,
		       s.id::text, s.scope, COALESCE(s.user_id::text, ''),
		       to_char(s.work_start, 'HH24:MI'), to_char(s.work_end, 'HH24:MI'),
		       s.late_tolerance_minutes, s.work_days, COALESCE(s.timezone, ''),
		       to_char(s.effective_from, 'YYYY-MM-DD'),
		       COALESCE(to_char(s.effective_to, 'YYYY-MM-DD'), ''),
		       c.id::text, c.name, c.email,
		       u.id::text, u.name, u.email,
		       s.created_at, s.updated_at
		FROM work_schedules s
		JOIN users e ON e.id = s.user_id
		LEFT JOIN teams t ON t.id = e.team_id
		LEFT JOIN users c ON c.id = s.created_by
		LEFT JOIN users u ON u.id = s.updated_by
		WHERE s.scope = 'individual' AND s.effective_to IS NULL
		ORDER BY e.name ASC, e.id ASC`

	rows, err := q.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("membaca jadwal individual: %w", err)
	}
	defer rows.Close()

	items := make([]individualListRow, 0)
	for rows.Next() {
		var (
			row          individualListRow
			status       string
			scheduleID   *string
			scheduleData nullableScheduleColumns
		)
		if err := rows.Scan(
			&row.Employee.ID, &row.Employee.Name, &row.Employee.Email,
			&row.Employee.Position, &status, &row.Employee.TeamID, &row.Employee.TeamName,
			&scheduleID, &scheduleData.Scope, &scheduleData.UserID,
			&scheduleData.WorkStart, &scheduleData.WorkEnd,
			&scheduleData.LateToleranceMinutes, &scheduleData.WorkDays, &scheduleData.Timezone,
			&scheduleData.EffectiveFrom, &scheduleData.EffectiveTo,
			&scheduleData.CreatorID, &scheduleData.CreatorName, &scheduleData.CreatorEmail,
			&scheduleData.UpdaterID, &scheduleData.UpdaterName, &scheduleData.UpdaterEmail,
			&scheduleData.CreatedAt, &scheduleData.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("membaca baris jadwal individual: %w", err)
		}
		row.Employee.Status = status
		if scheduleID != nil {
			parsed := scheduleData.build(*scheduleID)
			row.Schedule = &parsed
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca jadwal individual: %w", err)
	}
	return items, nil
}

// listTeamMembersWithSchedule mengembalikan seluruh anggota tim aktif yang
// dibimbing Manajer beserta jadwal individualnya (bila ada).
func (r *Repository) listTeamMembersWithSchedule(
	ctx context.Context,
	q DBTX,
	managerID, teamID string,
) ([]individualListRow, error) {
	const query = `
		SELECT e.id::text, e.name, e.email, e.position, e.status,
		       e.team_id::text, t.name,
		       s.id::text, s.scope, COALESCE(s.user_id::text, ''),
		       to_char(s.work_start, 'HH24:MI'), to_char(s.work_end, 'HH24:MI'),
		       s.late_tolerance_minutes, s.work_days, COALESCE(s.timezone, ''),
		       to_char(s.effective_from, 'YYYY-MM-DD'),
		       COALESCE(to_char(s.effective_to, 'YYYY-MM-DD'), ''),
		       c.id::text, c.name, c.email,
		       u.id::text, u.name, u.email,
		       s.created_at, s.updated_at
		FROM users e
		LEFT JOIN teams t ON t.id = e.team_id
		LEFT JOIN work_schedules s
		       ON s.user_id = e.id AND s.scope = 'individual' AND s.effective_to IS NULL
		LEFT JOIN users c ON c.id = s.created_by
		LEFT JOIN users u ON u.id = s.updated_by
		WHERE e.manager_id = $1::uuid AND e.team_id = $2::uuid AND e.status = 'active'
		ORDER BY e.name ASC, e.id ASC`

	rows, err := q.Query(ctx, query, managerID, teamID)
	if err != nil {
		return nil, fmt.Errorf("membaca anggota tim dan jadwalnya: %w", err)
	}
	defer rows.Close()

	items := make([]individualListRow, 0)
	for rows.Next() {
		var (
			row          individualListRow
			status       string
			scheduleID   *string
			scheduleData nullableScheduleColumns
		)
		if err := rows.Scan(
			&row.Employee.ID, &row.Employee.Name, &row.Employee.Email,
			&row.Employee.Position, &status, &row.Employee.TeamID, &row.Employee.TeamName,
			&scheduleID, &scheduleData.Scope, &scheduleData.UserID,
			&scheduleData.WorkStart, &scheduleData.WorkEnd,
			&scheduleData.LateToleranceMinutes, &scheduleData.WorkDays, &scheduleData.Timezone,
			&scheduleData.EffectiveFrom, &scheduleData.EffectiveTo,
			&scheduleData.CreatorID, &scheduleData.CreatorName, &scheduleData.CreatorEmail,
			&scheduleData.UpdaterID, &scheduleData.UpdaterName, &scheduleData.UpdaterEmail,
			&scheduleData.CreatedAt, &scheduleData.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("membaca baris anggota tim: %w", err)
		}
		row.Employee.Status = status
		if scheduleID != nil {
			parsed := scheduleData.build(*scheduleID)
			row.Schedule = &parsed
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca anggota tim dan jadwalnya: %w", err)
	}
	return items, nil
}

type nullableScheduleColumns struct {
	Scope                *string
	UserID               *string
	WorkStart            *string
	WorkEnd              *string
	LateToleranceMinutes *int16
	WorkDays             []int16
	Timezone             *string
	EffectiveFrom        *string
	EffectiveTo          *string
	CreatorID            *string
	CreatorName          *string
	CreatorEmail         *string
	UpdaterID            *string
	UpdaterName          *string
	UpdaterEmail         *string
	CreatedAt            *time.Time
	UpdatedAt            *time.Time
}

func (n nullableScheduleColumns) build(id string) scheduleRow {
	row := scheduleRow{ID: id}
	if n.Scope != nil {
		row.Scope = *n.Scope
	}
	if n.UserID != nil && *n.UserID != "" {
		value := *n.UserID
		row.UserID = &value
	}
	if n.WorkStart != nil {
		row.WorkStart = *n.WorkStart
	}
	if n.WorkEnd != nil {
		row.WorkEnd = *n.WorkEnd
	}
	if n.LateToleranceMinutes != nil {
		row.LateToleranceMinutes = int(*n.LateToleranceMinutes)
	}
	row.WorkDays = n.WorkDays
	row.Timezone = n.Timezone
	if n.EffectiveFrom != nil {
		row.EffectiveFrom = *n.EffectiveFrom
	}
	row.EffectiveTo = n.EffectiveTo
	if n.CreatorID != nil {
		summary := &UserSummary{ID: *n.CreatorID}
		if n.CreatorName != nil {
			summary.Name = *n.CreatorName
		}
		if n.CreatorEmail != nil {
			summary.Email = *n.CreatorEmail
		}
		row.CreatedBy = summary
	}
	if n.UpdaterID != nil {
		summary := &UserSummary{ID: *n.UpdaterID}
		if n.UpdaterName != nil {
			summary.Name = *n.UpdaterName
		}
		if n.UpdaterEmail != nil {
			summary.Email = *n.UpdaterEmail
		}
		row.UpdatedBy = summary
	}
	if n.CreatedAt != nil {
		row.CreatedAt = *n.CreatedAt
	}
	if n.UpdatedAt != nil {
		row.UpdatedAt = *n.UpdatedAt
	}
	return row
}

// listScheduleAuditLogs membaca work_schedule_audit_logs terbaru.
func (r *Repository) listScheduleAuditLogs(
	ctx context.Context,
	q DBTX,
	filter AuditLogFilter,
	limit int,
	offset int64,
) ([]AuditLogView, int64, error) {
	where := "TRUE"
	args := make([]any, 0, 3)
	if filter.Scope != "" {
		args = append(args, filter.Scope)
		where = "l.scope = $1"
	}

	var total int64
	if err := q.QueryRow(
		ctx,
		`SELECT count(*) FROM work_schedule_audit_logs l WHERE `+where,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung audit jadwal: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := q.Query(
		ctx,
		`SELECT l.id, l.work_schedule_id::text, l.scope,
		        e.id::text, e.name, e.email,
		        a.id::text, a.name, a.email,
		        l.before_values, l.after_values,
		        to_char(l.effective_from, 'YYYY-MM-DD'), l.created_at
		 FROM work_schedule_audit_logs l
		 LEFT JOIN users e ON e.id = l.employee_id
		 JOIN users a ON a.id = l.actor_id
		 WHERE `+where+`
		 ORDER BY l.created_at DESC, l.id DESC
		 LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca audit jadwal: %w", err)
	}
	defer rows.Close()

	items := make([]AuditLogView, 0)
	for rows.Next() {
		var (
			item                      AuditLogView
			empID, empName, empEmail  *string
			beforeValues, afterValues []byte
		)
		if err := rows.Scan(
			&item.ID, &item.WorkScheduleID, &item.Scope,
			&empID, &empName, &empEmail,
			&item.Actor.ID, &item.Actor.Name, &item.Actor.Email,
			&beforeValues, &afterValues,
			&item.EffectiveFrom, &item.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("membaca baris audit jadwal: %w", err)
		}
		if empID != nil {
			summary := &UserSummary{ID: *empID}
			if empName != nil {
				summary.Name = *empName
			}
			if empEmail != nil {
				summary.Email = *empEmail
			}
			item.Employee = summary
		}
		if beforeValues != nil {
			item.BeforeValues = json.RawMessage(beforeValues)
		}
		if afterValues != nil {
			item.AfterValues = json.RawMessage(afterValues)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca audit jadwal: %w", err)
	}
	return items, total, nil
}

// parseAuditLogFilter membaca query GET /api/v1/work-schedules/audit-logs.
func parseAuditLogFilter(c *gin.Context) (AuditLogFilter, map[string]string) {
	query := c.Request.URL.Query()
	filter := AuditLogFilter{
		Page:    defaultAuditPage,
		PerPage: defaultAuditPerPage,
	}
	fields := make(map[string]string)

	scope := strings.ToLower(strings.TrimSpace(query.Get("scope")))
	if scope != "" {
		if scope != "organization" && scope != "individual" {
			fields["scope"] = "Scope tidak valid. Gunakan organization atau individual."
		} else {
			filter.Scope = scope
		}
	}

	rawPage := strings.TrimSpace(query.Get("page"))
	if rawPage != "" {
		parsed, err := strconv.ParseInt(rawPage, 10, 32)
		if err != nil || parsed < 1 {
			fields["page"] = "Halaman harus berupa bilangan bulat minimal 1."
		} else {
			filter.Page = int(parsed)
		}
	}

	rawPerPage := strings.TrimSpace(query.Get("per_page"))
	if rawPerPage != "" {
		parsed, err := strconv.ParseInt(rawPerPage, 10, 32)
		if err != nil || parsed < 1 || parsed > maxAuditPerPage {
			fields["per_page"] = "Jumlah per halaman harus berupa bilangan bulat 1-100."
		} else {
			filter.PerPage = int(parsed)
		}
	}
	return filter, fields
}
