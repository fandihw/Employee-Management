package attendance

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/testdb"
)

func insertHistoryAttendance(
	t *testing.T,
	pool *pgxpool.Pool,
	userID, scheduleID, workDate string,
	checkInAt time.Time,
	checkOutAt *time.Time,
	status string,
	hasCorrection bool,
) string {
	t.Helper()

	var checkOutArg any
	if checkOutAt != nil {
		checkOutArg = *checkOutAt
	}

	var id string
	err := pool.QueryRow(
		context.Background(),
		`INSERT INTO attendances
			(user_id, work_date, check_in_at, check_out_at, status, source,
			 work_schedule_id, schedule_scope, scheduled_start, scheduled_end,
			 late_tolerance_minutes, timezone, has_correction)
		 VALUES
			($1::uuid, $2::date, $3, $4, $5, 'web',
			 $6::uuid, 'organization', '08:00', '17:00',
			 15, 'Asia/Jakarta', $7)
		 RETURNING id::text`,
		userID, workDate, checkInAt, checkOutArg, status, scheduleID, hasCorrection,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert history attendance %s: %v", workDate, err)
	}
	return id
}

func requireStringPtr(t *testing.T, name string, got *string, want string) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %q", name, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %q, want %q", name, *got, want)
	}
}

func itemIDs(items []HistoryItem) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}

func requireItemIDs(t *testing.T, items []HistoryItem, want ...string) {
	t.Helper()
	got := itemIDs(items)
	if len(got) != len(want) {
		t.Fatalf("jumlah item = %d, want %d; ids=%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("items[%d].ID = %q, want %q (urutan terbaru dulu)", i, got[i], want[i])
		}
	}
}

func TestServiceIntegrationHistory(t *testing.T) {
	schema := testdb.Setup(t, "attendance")
	ctx := context.Background()
	_, scheduleID := setupOrganizationSchedule(t, schema.Pool)

	userID := insertTestUser(t, schema.Pool, "riwayat@example.com")
	otherUserID := insertTestUser(t, schema.Pool, "pengguna-lain@example.com")
	emptyUserID := insertTestUser(t, schema.Pool, "kosong@example.com")

	location := jakartaLocation(t)
	dt := func(year int, month time.Month, day, hour, minute int) time.Time {
		return time.Date(year, month, day, hour, minute, 0, 0, location)
	}

	checkOut1 := dt(2026, time.December, 29, 17, 5)
	checkOut3 := dt(2026, time.December, 31, 16, 30)

	// Data utama: 5 catatan milik userID lintas Desember 2026 - Januari 2027.
	id1 := insertHistoryAttendance(t, schema.Pool, userID, scheduleID, "2026-12-29",
		dt(2026, time.December, 29, 8, 16), &checkOut1, StatusTerlambat, false)
	id2 := insertHistoryAttendance(t, schema.Pool, userID, scheduleID, "2026-12-30",
		dt(2026, time.December, 30, 8, 0), nil, StatusSudahCheckIn, true)
	id3 := insertHistoryAttendance(t, schema.Pool, userID, scheduleID, "2026-12-31",
		dt(2026, time.December, 31, 7, 55), &checkOut3, StatusSudahCheckIn, false)
	id4 := insertHistoryAttendance(t, schema.Pool, userID, scheduleID, "2027-01-04",
		dt(2027, time.January, 4, 8, 10), nil, StatusSudahCheckIn, false)
	id5 := insertHistoryAttendance(t, schema.Pool, userID, scheduleID, "2027-01-05",
		dt(2027, time.January, 5, 8, 20), nil, StatusTerlambat, false)

	// Data pengguna lain pada tanggal yang sama tidak boleh ikut terbaca.
	insertHistoryAttendance(t, schema.Pool, otherUserID, scheduleID, "2026-12-29",
		dt(2026, time.December, 29, 8, 0), nil, StatusSudahCheckIn, false)

	service := newIntegrationService(t, schema.Pool)

	t.Run("default tanpa filter terbaru dulu dan hanya milik sendiri", func(t *testing.T) {
		view, err := service.History(ctx, userID, HistoryFilter{Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("History() error = %v", err)
		}
		requireItemIDs(t, view.Items, id5, id4, id3, id2, id1)
		if view.Pagination != (Pagination{Page: 1, PerPage: 10, TotalItems: 5, TotalPages: 1}) {
			t.Errorf("pagination = %+v", view.Pagination)
		}
		if view.Filter.Timezone != "Asia/Jakarta" || view.Filter.Month != nil || view.Filter.From != nil || view.Filter.To != nil {
			t.Errorf("filter respons = %+v", view.Filter)
		}

		// Item terbaru: 2027-01-05, terlambat, belum check-out.
		if view.Items[0].WorkDate != "2027-01-05" || view.Items[0].Status != StatusTerlambat || view.Items[0].CheckOutAt != nil {
			t.Errorf("item terbaru tidak sesuai: %+v", view.Items[0])
		}
		// Item dengan has_correction=true dan belum check-out.
		dec30 := view.Items[3]
		if dec30.ID != id2 || dec30.WorkDate != "2026-12-30" || dec30.Status != StatusSudahCheckIn || !dec30.HasCorrection || dec30.CheckOutAt != nil {
			t.Errorf("item 30 Desember tidak sesuai: %+v", dec30)
		}
		if got := dec30.CheckInAt.Format(time.RFC3339); got != "2026-12-30T08:00:00+07:00" {
			t.Errorf("check_in_at 30 Desember = %q, want offset +07:00", got)
		}
		// Item terlama: check-out terisi dan dikonversi ke offset zona waktu organisasi.
		dec29 := view.Items[4]
		if dec29.ID != id1 || dec29.Status != StatusTerlambat || dec29.HasCorrection || dec29.CheckOutAt == nil {
			t.Errorf("item 29 Desember tidak sesuai: %+v", dec29)
		}
		if got := dec29.CheckInAt.Format(time.RFC3339); got != "2026-12-29T08:16:00+07:00" {
			t.Errorf("check_in_at 29 Desember = %q", got)
		}
		if got := dec29.CheckOutAt.Format(time.RFC3339); got != "2026-12-29T17:05:00+07:00" {
			t.Errorf("check_out_at 29 Desember = %q", got)
		}
	})

	t.Run("filter bulan Desember dengan pagination", func(t *testing.T) {
		page1, err := service.History(ctx, userID, HistoryFilter{Month: "2026-12", Page: 1, PerPage: 2})
		if err != nil {
			t.Fatalf("History() Desember halaman 1 error = %v", err)
		}
		requireItemIDs(t, page1.Items, id3, id2)
		if page1.Pagination != (Pagination{Page: 1, PerPage: 2, TotalItems: 3, TotalPages: 2, HasPrevious: false, HasNext: true}) {
			t.Errorf("pagination Desember halaman 1 = %+v", page1.Pagination)
		}
		if page1.Filter.Month == nil || *page1.Filter.Month != "2026-12" {
			t.Errorf("filter.month = %v, want 2026-12", page1.Filter.Month)
		}
		requireStringPtr(t, "filter.from", page1.Filter.From, "2026-12-01")
		requireStringPtr(t, "filter.to", page1.Filter.To, "2026-12-31")

		page2, err := service.History(ctx, userID, HistoryFilter{Month: "2026-12", Page: 2, PerPage: 2})
		if err != nil {
			t.Fatalf("History() Desember halaman 2 error = %v", err)
		}
		requireItemIDs(t, page2.Items, id1)
		if page2.Pagination != (Pagination{Page: 2, PerPage: 2, TotalItems: 3, TotalPages: 2, HasPrevious: true, HasNext: false}) {
			t.Errorf("pagination Desember halaman 2 = %+v", page2.Pagination)
		}
	})

	t.Run("filter bulan Januari 2027", func(t *testing.T) {
		view, err := service.History(ctx, userID, HistoryFilter{Month: "2027-01", Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("History() Januari error = %v", err)
		}
		requireItemIDs(t, view.Items, id5, id4)
		if view.Pagination != (Pagination{Page: 1, PerPage: 10, TotalItems: 2, TotalPages: 1}) {
			t.Errorf("pagination Januari = %+v", view.Pagination)
		}
		requireStringPtr(t, "filter.from", view.Filter.From, "2027-01-01")
		requireStringPtr(t, "filter.to", view.Filter.To, "2027-01-31")
	})

	t.Run("rentang tanggal inklusif dan pagination", func(t *testing.T) {
		filter := HistoryFilter{From: "2026-12-30", To: "2027-01-04", Page: 1, PerPage: 2}
		page1, err := service.History(ctx, userID, filter)
		if err != nil {
			t.Fatalf("History() rentang halaman 1 error = %v", err)
		}
		requireItemIDs(t, page1.Items, id4, id3)
		if page1.Pagination != (Pagination{Page: 1, PerPage: 2, TotalItems: 3, TotalPages: 2, HasPrevious: false, HasNext: true}) {
			t.Errorf("pagination rentang halaman 1 = %+v", page1.Pagination)
		}
		if page1.Filter.Month != nil {
			t.Errorf("filter.month = %v, want nil untuk filter rentang", *page1.Filter.Month)
		}
		requireStringPtr(t, "filter.from", page1.Filter.From, "2026-12-30")
		requireStringPtr(t, "filter.to", page1.Filter.To, "2027-01-04")

		filter.Page = 2
		page2, err := service.History(ctx, userID, filter)
		if err != nil {
			t.Fatalf("History() rentang halaman 2 error = %v", err)
		}
		requireItemIDs(t, page2.Items, id2)
		if page2.Pagination != (Pagination{Page: 2, PerPage: 2, TotalItems: 3, TotalPages: 2, HasPrevious: true, HasNext: false}) {
			t.Errorf("pagination rentang halaman 2 = %+v", page2.Pagination)
		}
	})

	t.Run("hasil kosong dan halaman di luar jangkauan", func(t *testing.T) {
		empty, err := service.History(ctx, userID, HistoryFilter{From: "2026-12-01", To: "2026-12-15", Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("History() rentang kosong error = %v", err)
		}
		if empty.Items == nil || len(empty.Items) != 0 {
			t.Errorf("items kosong harus slice non-nil, got %#v", empty.Items)
		}
		if empty.Pagination != (Pagination{Page: 1, PerPage: 10, TotalItems: 0, TotalPages: 0}) {
			t.Errorf("pagination hasil kosong = %+v", empty.Pagination)
		}
		requireStringPtr(t, "filter.from", empty.Filter.From, "2026-12-01")
		requireStringPtr(t, "filter.to", empty.Filter.To, "2026-12-15")

		noRecords, err := service.History(ctx, emptyUserID, HistoryFilter{Page: 1, PerPage: 10})
		if err != nil {
			t.Fatalf("History() pengguna tanpa catatan error = %v", err)
		}
		if noRecords.Items == nil || len(noRecords.Items) != 0 || noRecords.Pagination.TotalItems != 0 || noRecords.Pagination.TotalPages != 0 {
			t.Errorf("riwayat pengguna tanpa catatan tidak sesuai: %+v", noRecords)
		}

		outOfRange, err := service.History(ctx, userID, HistoryFilter{Month: "2026-12", Page: 9, PerPage: 2})
		if err != nil {
			t.Fatalf("History() halaman di luar jangkauan error = %v", err)
		}
		if len(outOfRange.Items) != 0 || outOfRange.Items == nil {
			t.Errorf("halaman di luar jangkauan harus sukses dengan items kosong: %#v", outOfRange.Items)
		}
		if outOfRange.Pagination != (Pagination{Page: 9, PerPage: 2, TotalItems: 3, TotalPages: 2, HasPrevious: true, HasNext: false}) {
			t.Errorf("pagination halaman di luar jangkauan = %+v", outOfRange.Pagination)
		}
	})
}
