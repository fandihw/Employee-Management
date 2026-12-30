package team

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

// Service berisi use case CRUD tim oleh Admin/HR.
type Service struct {
	repo *Repository
}

// NewService membuat service tim.
func NewService(repo *Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("repository tim tidak boleh nil")
	}
	return &Service{repo: repo}, nil
}

func (s *Service) requireAdmin(actor auth.Principal) error {
	if actor.User.Role != auth.RoleAdminHR {
		return ErrForbidden
	}
	return nil
}

// Create membuat tim baru dengan created_by Aktor Admin/HR.
func (s *Service) Create(ctx context.Context, actor auth.Principal, input Input) (TeamView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return TeamView{}, err
	}

	normalized, fields := normalizeInput(input)
	if len(fields) > 0 {
		return TeamView{}, &ValidationError{Fields: fields}
	}

	var id string
	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		var err error
		id, err = s.repo.insertTeam(ctx, tx, normalized, actor.User.ID)
		return err
	})
	if err != nil {
		return TeamView{}, err
	}
	return s.Get(ctx, actor, id)
}

// Get mengembalikan detail satu tim.
func (s *Service) Get(ctx context.Context, actor auth.Principal, id string) (TeamView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return TeamView{}, err
	}
	view, err := s.repo.getTeamView(ctx, s.repo.pool, id)
	if err != nil {
		return TeamView{}, err
	}
	return s.present(ctx, view)
}

// List mengembalikan daftar tim dengan filter pencarian dan pagination.
func (s *Service) List(ctx context.Context, actor auth.Principal, filter ListFilter) (ListView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return ListView{}, err
	}
	if filter.Page < 1 {
		return ListView{}, errors.New("halaman daftar tim harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxListPerPage {
		return ListView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxListPerPage)
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	views, total, err := s.repo.listTeamViews(ctx, s.repo.pool, filter, filter.PerPage, offset)
	if err != nil {
		return ListView{}, err
	}

	items := make([]TeamView, 0, len(views))
	for _, view := range views {
		presented, err := s.present(ctx, view)
		if err != nil {
			return ListView{}, err
		}
		items = append(items, presented)
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	filterView := ListFilterView{}
	if filter.Search != "" {
		search := filter.Search
		filterView.Search = &search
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

// ListMembers mengembalikan daftar anggota tim yang dibimbing Manajer. Scope
// ditentukan dari principal: manager_id = aktor dan team_id = tim aktor.
func (s *Service) ListMembers(ctx context.Context, actor auth.Principal, filter ListFilter) (MemberListView, error) {
	if actor.User.Role != auth.RoleManajer {
		return MemberListView{}, ErrForbidden
	}
	if filter.Page < 1 {
		return MemberListView{}, errors.New("halaman daftar anggota tim harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxListPerPage {
		return MemberListView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxListPerPage)
	}

	filterView := ListFilterView{}
	if filter.Search != "" {
		search := filter.Search
		filterView.Search = &search
	}

	totalPagesFor := func(total int64) int {
		if total == 0 {
			return 0
		}
		return int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	if actor.User.TeamID == nil {
		return MemberListView{
			Items: []MemberView{},
			Pagination: attendance.Pagination{
				Page: filter.Page, PerPage: filter.PerPage,
				TotalItems: 0, TotalPages: 0,
				HasPrevious: filter.Page > 1, HasNext: false,
			},
			Filter: filterView,
		}, nil
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	views, total, err := s.repo.listMemberViews(
		ctx, s.repo.pool, actor.User.ID, *actor.User.TeamID,
		filter, filter.PerPage, offset,
	)
	if err != nil {
		return MemberListView{}, err
	}

	timezone, err := attendance.OrganizationTimezone(ctx, s.repo.pool)
	if err != nil {
		return MemberListView{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return MemberListView{}, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}

	items := make([]MemberView, 0, len(views))
	for _, view := range views {
		view.CreatedAt = view.CreatedAt.In(location)
		view.UpdatedAt = view.UpdatedAt.In(location)
		items = append(items, view)
	}

	totalPages := totalPagesFor(total)
	return MemberListView{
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

// Update mengganti nama dan deskripsi tim.
func (s *Service) Update(ctx context.Context, actor auth.Principal, id string, input Input) (TeamView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return TeamView{}, err
	}

	normalized, fields := normalizeInput(input)
	if len(fields) > 0 {
		return TeamView{}, &ValidationError{Fields: fields}
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		if _, err := s.repo.lockTeam(ctx, tx, id); err != nil {
			return err
		}
		return s.repo.updateTeam(ctx, tx, id, normalized)
	})
	if err != nil {
		return TeamView{}, err
	}
	return s.Get(ctx, actor, id)
}

// Delete menghapus tim hanya bila belum memiliki anggota. Tim yang masih
// dipakai ditolak dengan ErrTeamInUse; riwayat tidak dihapus paksa.
func (s *Service) Delete(ctx context.Context, actor auth.Principal, id string) (DeleteView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return DeleteView{}, err
	}

	err := pgx.BeginFunc(ctx, s.repo.pool, func(tx pgx.Tx) error {
		if _, err := s.repo.lockTeam(ctx, tx, id); err != nil {
			return err
		}
		count, err := s.repo.countTeamMembers(ctx, tx, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return ErrTeamInUse
		}
		return s.repo.deleteTeam(ctx, tx, id)
	})
	if err != nil {
		return DeleteView{}, err
	}
	return DeleteView{ID: id, Deleted: true}, nil
}

func (s *Service) present(ctx context.Context, view TeamView) (TeamView, error) {
	timezone, err := attendance.OrganizationTimezone(ctx, s.repo.pool)
	if err != nil {
		return TeamView{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return TeamView{}, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}
	view.CreatedAt = view.CreatedAt.In(location)
	view.UpdatedAt = view.UpdatedAt.In(location)
	return view, nil
}
