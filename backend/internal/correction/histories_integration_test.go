package correction

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"employee-management/backend/internal/auth"
)

func TestServiceIntegrationCorrectionHistories(t *testing.T) {
	f := newTestFixture(t)
	ctx := context.Background()

	request := f.mustCreate(t, f.empA1, "", RequestInput{
		WorkDate:          "2026-12-28",
		ProblemType:       ProblemForgotCheckIn,
		ProposedCheckInAt: f.timeString(2026, time.December, 28, 8, 10),
		Reason:            "Lupa check-in",
	})
	if _, err := f.service.Update(ctx, f.managerA, request.ID, RequestInput{
		WorkDate:          "2026-12-28",
		ProblemType:       ProblemForgotCheckIn,
		ProposedCheckInAt: f.timeString(2026, time.December, 28, 8, 5),
		Reason:            "Diubah manajer",
	}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if _, err := f.service.Decide(ctx, f.admin, request.ID, DecisionInput{Decision: "approve"}); err != nil {
		t.Fatalf("Decide() error = %v", err)
	}

	// Admin/HR melihat seluruh riwayat berurutan.
	histories, err := f.service.Histories(ctx, f.admin, request.ID)
	if err != nil {
		t.Fatalf("Histories admin error = %v", err)
	}
	if histories.CorrectionID != request.ID || len(histories.Items) != 3 {
		t.Fatalf("riwayat = %+v", histories)
	}
	wantActions := []string{"created", "updated", "approved"}
	wantActors := []string{f.empA1.User.ID, f.managerA.User.ID, f.admin.User.ID}
	for i, item := range histories.Items {
		if item.Action != wantActions[i] || item.Actor.ID != wantActors[i] {
			t.Errorf("item[%d] action=%q actor=%q, want %q/%q", i, item.Action, item.Actor.ID, wantActions[i], wantActors[i])
		}
		if len(item.Changes) == 0 {
			t.Errorf("item[%d] changes kosong", i)
		}
		if _, offset := item.CreatedAt.Zone(); offset != 7*3600 {
			t.Errorf("item[%d] offset created_at = %d, want +07:00", i, offset)
		}
	}
	if !strings.Contains(string(histories.Items[2].Changes), `"disetujui"`) {
		t.Errorf("changes approved = %s", histories.Items[2].Changes)
	}

	// Pemilik dan Manajer pembimbing boleh membaca; di luar scope 404/ErrNotFound.
	if own, err := f.service.Histories(ctx, f.empA1, request.ID); err != nil || len(own.Items) != 3 {
		t.Errorf("Histories pemilik = %+v err=%v", own, err)
	}
	if team, err := f.service.Histories(ctx, f.managerA, request.ID); err != nil || len(team.Items) != 3 {
		t.Errorf("Histories manajer = %+v err=%v", team, err)
	}
	for _, actor := range []struct {
		name string
		p    auth.Principal
	}{
		{name: "manajer tim lain", p: f.managerB},
		{name: "karyawan lain", p: f.empA2},
	} {
		if _, err := f.service.Histories(ctx, actor.p, request.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s error = %v, want ErrNotFound", actor.name, err)
		}
	}
	if _, err := f.service.Histories(ctx, f.admin, "11111111-1111-4111-8111-111111111111"); !errors.Is(err, ErrNotFound) {
		t.Errorf("request tidak ada error = %v, want ErrNotFound", err)
	}
}
