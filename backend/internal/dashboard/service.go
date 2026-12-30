package dashboard

import (
	"context"
	"errors"
	"fmt"
	"time"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

// Service berisi use case ringkasan dashboard Manajer dan Admin/HR.
type Service struct {
	repo *Repository
	now  func() time.Time
}

// NewService membuat service dashboard dengan sumber waktu server.
func NewService(repo *Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("repository dashboard tidak boleh nil")
	}
	return &Service{repo: repo, now: time.Now}, nil
}

// Get mengembalikan KPI dan daftar status absensi untuk tanggal tertentu
// (default hari ini menurut zona waktu organisasi).
func (s *Service) Get(ctx context.Context, actor auth.Principal, filter Filter) (View, error) {
	if actor.User.Role != auth.RoleAdminHR && actor.User.Role != auth.RoleManajer {
		return View{}, ErrForbidden
	}
	if filter.Page < 1 {
		return View{}, errors.New("halaman dashboard harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxPerPage {
		return View{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxPerPage)
	}

	timezone, err := attendance.OrganizationTimezone(ctx, s.repo.pool)
	if errors.Is(err, attendance.ErrOrganizationSettingsNotFound) {
		return View{}, attendance.ErrScheduleNotConfigured
	}
	if err != nil {
		return View{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return View{}, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}

	workDate := filter.Date
	if workDate == "" {
		workDate = s.now().In(location).Format(dateLayout)
	} else if !validDate(workDate) {
		return View{}, &ValidationError{Fields: map[string]string{
			"date": "Format tanggal tidak valid. Gunakan YYYY-MM-DD.",
		}}
	}

	scope := ScopeOrganization
	var team *TeamSummary
	if actor.User.Role == auth.RoleManajer {
		scope = ScopeTeam
		if actor.User.TeamID != nil {
			team, err = s.repo.getTeamSummary(ctx, *actor.User.TeamID)
			if err != nil {
				return View{}, err
			}
		}
	}

	summary, err := s.repo.summary(ctx, actor, workDate)
	if err != nil {
		return View{}, err
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	items, total, err := s.repo.listItems(ctx, actor, filter, workDate, filter.PerPage, offset)
	if err != nil {
		return View{}, err
	}
	for i := range items {
		if items[i].CheckInAt != nil {
			converted := items[i].CheckInAt.In(location)
			items[i].CheckInAt = &converted
		}
		if items[i].CheckOutAt != nil {
			converted := items[i].CheckOutAt.In(location)
			items[i].CheckOutAt = &converted
		}
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	filterView := FilterView{Date: workDate}
	if filter.Status != "" {
		status := filter.Status
		filterView.Status = &status
	}
	if filter.Search != "" {
		search := filter.Search
		filterView.Search = &search
	}

	return View{
		Date:     workDate,
		Timezone: timezone,
		Scope:    scope,
		Team:     team,
		Summary:  summary,
		Items:    items,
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
