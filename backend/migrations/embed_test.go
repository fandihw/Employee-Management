package migrations_test

import (
	"testing"

	"employee-management/backend/internal/migrate"
	"employee-management/backend/migrations"
)

func TestEmbeddedMigrationsAreValid(t *testing.T) {
	set, err := migrate.Load(migrations.FS)
	if err != nil {
		t.Fatalf("Load(migrations.FS) error = %v", err)
	}
	items := set.Items()
	if len(items) < 2 {
		t.Fatalf("jumlah migrasi ter-embed = %d, want minimal 2", len(items))
	}
	if items[0].Version != 1 || items[0].Name != "create_core_schema" {
		t.Errorf("migrasi pertama = %d_%s, want 1_create_core_schema", items[0].Version, items[0].Name)
	}
	if items[1].Version != 2 || items[1].Name != "add_password_change_flag" {
		t.Errorf("migrasi kedua = %d_%s, want 2_add_password_change_flag", items[1].Version, items[1].Name)
	}
}
