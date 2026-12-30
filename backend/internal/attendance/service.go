package attendance

import (
	"context"
	"errors"
	"fmt"
	"time"
	_ "time/tzdata" // agar IANA timezone tetap tersedia di Windows/image tanpa tzdata
)

// Service berisi use case absensi harian.
type Service struct {
	repo *Repository
	now  func() time.Time
}

// NewService membuat service absensi dengan sumber waktu server (time.Now).
func NewService(repo *Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("repository absensi tidak boleh nil")
	}
	return &Service{repo: repo, now: time.Now}, nil
}

type timeContext struct {
	timezone string
	workDate string
	localNow time.Time
}

type resolvedSchedule struct {
	schedule  timeContext
	work      WorkSchedule
	location  *time.Location
	isWorkday bool
}

// carryoverAttendance adalah catatan absensi hari kerja sebelumnya yang masih
// berada dalam jendela shift lintas hari (work_end < work_start) pada pagi
// berikutnya.
type carryoverAttendance struct {
	workDate string
	schedule WorkSchedule
	record   AttendanceRecord
	location *time.Location
}

// Today mengembalikan status absensi hari ini menurut zona waktu organisasi.
// Untuk shift lintas hari, selama shift hari kerja sebelumnya belum berakhir
// dan sudah ada catatan absensi pada hari kerja tersebut, Today mengembalikan
// catatan hari sebelumnya agar check-out setelah tengah malam tetap dapat
// dilakukan.
func (s *Service) Today(ctx context.Context, userID string) (TodayView, error) {
	now := s.now()

	current, err := s.currentTimeContext(ctx, now)
	if err != nil {
		return TodayView{}, err
	}
	carry, err := s.findCarryover(ctx, userID, current, now)
	if err != nil {
		return TodayView{}, err
	}
	if carry != nil {
		resolved := resolvedSchedule{
			schedule: timeContext{
				timezone: current.timezone,
				workDate: carry.workDate,
				localNow: current.localNow,
			},
			work:      carry.schedule,
			location:  carry.location,
			isWorkday: true,
		}
		view, err := buildTodayView(resolved, now)
		if err != nil {
			return TodayView{}, err
		}
		applyAttendanceRecord(&view, carry.record, carry.location)
		return view, nil
	}

	resolved, err := s.resolveSchedule(ctx, userID, now)
	if err != nil {
		return TodayView{}, err
	}

	view, err := buildTodayView(resolved, now)
	if err != nil {
		return TodayView{}, err
	}

	record, err := s.repo.findAttendance(ctx, userID, resolved.schedule.workDate)
	if errors.Is(err, errAttendanceNotFound) {
		return view, nil
	}
	if err != nil {
		return TodayView{}, err
	}

	applyAttendanceRecord(&view, record, resolved.location)
	return view, nil
}

// findCarryover memeriksa apakah shift lintas hari kemarin masih berjalan pada
// waktu server saat ini dan sudah memiliki catatan absensi. Mengembalikan nil
// bila tidak ada carry-over yang berlaku.
func (s *Service) findCarryover(
	ctx context.Context,
	userID string,
	current timeContext,
	now time.Time,
) (*carryoverAttendance, error) {
	parsed, err := time.Parse(dateLayout, current.workDate)
	if err != nil {
		return nil, fmt.Errorf("menentukan tanggal kerja sebelumnya: %w", err)
	}
	prevDate := parsed.AddDate(0, 0, -1).Format(dateLayout)

	schedule, err := s.repo.findEffectiveSchedule(ctx, userID, prevDate, current.timezone)
	if errors.Is(err, ErrScheduleNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Bukan shift lintas hari: tidak ada carry-over ke hari berikutnya.
	if schedule.WorkEnd >= schedule.WorkStart {
		return nil, nil
	}
	isWorkday, err := IsWorkdayDate(schedule.WorkDays, prevDate)
	if err != nil {
		return nil, err
	}
	if !isWorkday {
		return nil, nil
	}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return nil, fmt.Errorf("zona waktu jadwal %q tidak valid: %w", schedule.Timezone, err)
	}
	// Jam selesai shift kemarin jatuh pada tanggal kalender hari ini.
	shiftEnd, err := scheduleInstant(current.workDate, schedule.WorkEnd, location)
	if err != nil {
		return nil, fmt.Errorf("menghitung akhir shift lintas hari: %w", err)
	}
	if now.After(shiftEnd) {
		return nil, nil
	}

	record, err := s.repo.findAttendance(ctx, userID, prevDate)
	if errors.Is(err, errAttendanceNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &carryoverAttendance{
		workDate: prevDate,
		schedule: schedule,
		record:   record,
		location: location,
	}, nil
}

// CheckIn membuat absensi hari ini dengan waktu server. Status ditentukan dari
// waktu mulai kerja + toleransi keterlambatan.
func (s *Service) CheckIn(ctx context.Context, userID string) (TodayView, error) {
	now := s.now()

	resolved, err := s.resolveSchedule(ctx, userID, now)
	if err != nil {
		return TodayView{}, err
	}
	if !resolved.isWorkday {
		return TodayView{}, ErrNonWorkingDay
	}

	// Selama shift lintas hari kemarin masih berjalan, hari kerja aktif masih
	// tanggal sebelumnya sehingga check-in baru untuk hari ini ditolak.
	carry, err := s.findCarryover(ctx, userID, resolved.schedule, now)
	if err != nil {
		return TodayView{}, err
	}
	if carry != nil {
		return TodayView{}, ErrAlreadyCheckedIn
	}

	_, err = s.repo.findAttendance(ctx, userID, resolved.schedule.workDate)
	if err == nil {
		return TodayView{}, ErrAlreadyCheckedIn
	}
	if !errors.Is(err, errAttendanceNotFound) {
		return TodayView{}, err
	}

	status, err := CheckInStatus(
		now,
		resolved.schedule.workDate,
		resolved.work.WorkStart,
		resolved.work.LateToleranceMinutes,
		resolved.location,
	)
	if err != nil {
		return TodayView{}, fmt.Errorf("menentukan status check-in: %w", err)
	}

	err = s.repo.insertAttendance(ctx, InsertAttendanceInput{
		UserID:               userID,
		WorkDate:             resolved.schedule.workDate,
		CheckInAt:            now,
		Status:               status,
		WorkScheduleID:       resolved.work.ID,
		ScheduleScope:        resolved.work.Scope,
		ScheduledStart:       resolved.work.WorkStart,
		ScheduledEnd:         resolved.work.WorkEnd,
		LateToleranceMinutes: resolved.work.LateToleranceMinutes,
		Timezone:             resolved.work.Timezone,
	})
	if errors.Is(err, ErrAlreadyCheckedIn) {
		return TodayView{}, ErrAlreadyCheckedIn
	}
	if err != nil {
		return TodayView{}, err
	}

	return s.Today(ctx, userID)
}

// CheckOut mengisi check-out untuk absensi hari ini. Status absensi tidak
// berubah setelah check-out (tetap sudah_check_in atau terlambat).
func (s *Service) CheckOut(ctx context.Context, userID string) (TodayView, error) {
	now := s.now()

	current, err := s.currentTimeContext(ctx, now)
	if err != nil {
		return TodayView{}, err
	}

	workDate := current.workDate
	record, err := s.repo.findAttendance(ctx, userID, workDate)
	if errors.Is(err, errAttendanceNotFound) {
		carry, carryErr := s.findCarryover(ctx, userID, current, now)
		if carryErr != nil {
			return TodayView{}, carryErr
		}
		if carry == nil {
			return TodayView{}, ErrNotCheckedIn
		}
		workDate = carry.workDate
		record = carry.record
	} else if err != nil {
		return TodayView{}, err
	}
	if record.CheckOutAt != nil {
		return TodayView{}, ErrAlreadyCheckedOut
	}
	if !now.After(record.CheckInAt) {
		return TodayView{}, fmt.Errorf(
			"waktu server check-out (%s) tidak setelah check-in (%s)",
			now.Format(time.RFC3339Nano), record.CheckInAt.Format(time.RFC3339Nano),
		)
	}

	updated, err := s.repo.checkOutAttendance(ctx, userID, workDate, now)
	if err != nil {
		return TodayView{}, err
	}
	if !updated {
		return TodayView{}, ErrAlreadyCheckedOut
	}

	return s.Today(ctx, userID)
}

// History mengembalikan riwayat absensi milik satu pengguna, terbaru lebih
// dulu, dengan filter bulan atau rentang tanggal inklusif serta pagination.
// Riwayat tidak bergantung pada jadwal kerja yang sedang berlaku.
func (s *Service) History(ctx context.Context, userID string, filter HistoryFilter) (HistoryView, error) {
	if filter.Page < 1 {
		return HistoryView{}, errors.New("halaman riwayat harus minimal 1")
	}
	if filter.PerPage < 1 || filter.PerPage > maxHistoryPerPage {
		return HistoryView{}, fmt.Errorf("jumlah per halaman harus 1-%d", maxHistoryPerPage)
	}

	from, to, month, err := resolveHistoryRange(filter.Month, filter.From, filter.To)
	if err != nil {
		return HistoryView{}, err
	}

	timezone, err := s.repo.organizationTimezone(ctx)
	if errors.Is(err, ErrOrganizationSettingsNotFound) {
		return HistoryView{}, ErrScheduleNotConfigured
	}
	if err != nil {
		return HistoryView{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return HistoryView{}, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}

	offset := int64(filter.Page-1) * int64(filter.PerPage)
	records, total, err := s.repo.listHistory(ctx, userID, from, to, filter.Status, filter.PerPage, offset)
	if err != nil {
		return HistoryView{}, err
	}

	items := make([]HistoryItem, 0, len(records))
	for _, record := range records {
		item := HistoryItem{
			ID:            record.ID,
			WorkDate:      record.WorkDate,
			CheckInAt:     record.CheckInAt.In(location),
			Status:        record.Status,
			HasCorrection: record.HasCorrection,
		}
		if record.CheckOutAt != nil {
			checkOut := record.CheckOutAt.In(location)
			item.CheckOutAt = &checkOut
		}
		items = append(items, item)
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filter.PerPage) - 1) / int64(filter.PerPage))
	}

	filterView := HistoryFilterView{
		Month:    month,
		From:     from,
		To:       to,
		Timezone: timezone,
	}
	if filter.Status != "" {
		status := filter.Status
		filterView.Status = &status
	}

	return HistoryView{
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

// resolveHistoryRange mengubah filter bulan atau rentang tanggal menjadi
// batas tanggal inklusif. Filter bulan dan rentang tidak boleh digabung.
func resolveHistoryRange(month, from, to string) (fromDate, toDate, monthValue *string, err error) {
	switch {
	case month != "":
		if !validMonth(month) {
			return nil, nil, nil, fmt.Errorf("format bulan %q tidak valid", month)
		}
		parsed, _ := time.Parse("2006-01", month)
		start := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC)
		startValue := start.Format(dateLayout)
		endValue := start.AddDate(0, 1, -1).Format(dateLayout)
		monthCopy := month
		return &startValue, &endValue, &monthCopy, nil

	case from != "" || to != "":
		if !validDate(from) || !validDate(to) {
			return nil, nil, nil, fmt.Errorf("rentang tanggal tidak valid: from=%q to=%q", from, to)
		}
		if from > to {
			return nil, nil, nil, fmt.Errorf("tanggal akhir %s lebih awal dari tanggal mulai %s", to, from)
		}
		fromCopy, toCopy := from, to
		return &fromCopy, &toCopy, nil, nil

	default:
		return nil, nil, nil, nil
	}
}

func (s *Service) resolveSchedule(ctx context.Context, userID string, now time.Time) (resolvedSchedule, error) {
	current, err := s.currentTimeContext(ctx, now)
	if err != nil {
		return resolvedSchedule{}, err
	}

	schedule, err := s.repo.findEffectiveSchedule(ctx, userID, current.workDate, current.timezone)
	if errors.Is(err, ErrScheduleNotFound) {
		return resolvedSchedule{}, ErrScheduleNotConfigured
	}
	if err != nil {
		return resolvedSchedule{}, err
	}

	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return resolvedSchedule{}, fmt.Errorf("zona waktu jadwal %q tidak valid: %w", schedule.Timezone, err)
	}

	return resolvedSchedule{
		schedule:  current,
		work:      schedule,
		location:  location,
		isWorkday: containsWorkDay(schedule.WorkDays, isoWeekday(current.localNow.Weekday())),
	}, nil
}

func (s *Service) currentTimeContext(ctx context.Context, now time.Time) (timeContext, error) {
	timezone, err := s.repo.organizationTimezone(ctx)
	if errors.Is(err, ErrOrganizationSettingsNotFound) {
		return timeContext{}, ErrScheduleNotConfigured
	}
	if err != nil {
		return timeContext{}, err
	}

	location, err := time.LoadLocation(timezone)
	if err != nil {
		return timeContext{}, fmt.Errorf("zona waktu organisasi %q tidak valid: %w", timezone, err)
	}

	localNow := now.In(location)
	return timeContext{
		timezone: timezone,
		workDate: localNow.Format(dateLayout),
		localNow: localNow,
	}, nil
}

func buildTodayView(resolved resolvedSchedule, now time.Time) (TodayView, error) {
	lateAfter, err := addMinutesToTime(resolved.work.WorkStart, resolved.work.LateToleranceMinutes)
	if err != nil {
		return TodayView{}, fmt.Errorf("menghitung batas keterlambatan: %w", err)
	}

	workDays := make([]int16, len(resolved.work.WorkDays))
	copy(workDays, resolved.work.WorkDays)

	return TodayView{
		WorkDate:   resolved.schedule.workDate,
		ServerTime: now.In(resolved.location),
		Timezone:   resolved.work.Timezone,
		IsWorkday:  resolved.isWorkday,
		Status:     StatusBelumCheckIn,
		CanCheckIn: resolved.isWorkday,
		Schedule: ScheduleView{
			ID:                   resolved.work.ID,
			Scope:                resolved.work.Scope,
			WorkStart:            resolved.work.WorkStart,
			WorkEnd:              resolved.work.WorkEnd,
			LateToleranceMinutes: resolved.work.LateToleranceMinutes,
			LateAfter:            lateAfter,
			WorkDays:             workDays,
			Timezone:             resolved.work.Timezone,
			EffectiveFrom:        resolved.work.EffectiveFrom,
			EffectiveTo:          resolved.work.EffectiveTo,
		},
	}, nil
}

func applyAttendanceRecord(view *TodayView, record AttendanceRecord, location *time.Location) {
	checkIn := record.CheckInAt.In(location)
	view.CheckInAt = &checkIn
	if record.CheckOutAt != nil {
		checkOut := record.CheckOutAt.In(location)
		view.CheckOutAt = &checkOut
	}
	view.Status = record.Status
	view.HasCorrection = record.HasCorrection
	view.CanCheckIn = false
	view.CanCheckOut = record.CheckOutAt == nil
}

func scheduleInstant(workDate, hhmm string, location *time.Location) (time.Time, error) {
	return time.ParseInLocation(dateLayout+" "+hhmmLayout, workDate+" "+hhmm, location)
}

func addMinutesToTime(value string, minutes int) (string, error) {
	parsed, err := time.Parse(hhmmLayout, value)
	if err != nil {
		return "", fmt.Errorf("format jam %q tidak valid: %w", value, err)
	}
	total := parsed.Hour()*60 + parsed.Minute() + minutes
	const minutesPerDay = 24 * 60
	total = ((total % minutesPerDay) + minutesPerDay) % minutesPerDay
	return fmt.Sprintf("%02d:%02d", total/60, total%60), nil
}

func isoWeekday(day time.Weekday) int16 {
	if day == time.Sunday {
		return 7
	}
	return int16(day)
}

func containsWorkDay(workDays []int16, day int16) bool {
	for _, candidate := range workDays {
		if candidate == day {
			return true
		}
	}
	return false
}
