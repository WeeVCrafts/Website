package postgres

import (
	"io/fs"
	"strings"
	"testing"
)

func TestMigrationVersion(t *testing.T) {
	version, err := migrationVersion("0007_example.sql")
	if err != nil || version != 7 {
		t.Fatalf("expected version 7, got %d, err=%v", version, err)
	}
}

func TestMigrationVersionRejectsUnversionedFile(t *testing.T) {
	if _, err := migrationVersion("initial.sql"); err == nil {
		t.Fatal("expected unversioned migration to fail")
	}
}

func TestMigrationVersionsAreUnique(t *testing.T) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	seen := make(map[int64]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		version, err := migrationVersion(entry.Name())
		if err != nil {
			t.Fatalf("migration %s: %v", entry.Name(), err)
		}
		if previous, exists := seen[version]; exists {
			t.Fatalf("migration version %d is used by both %s and %s", version, previous, entry.Name())
		}
		seen[version] = entry.Name()
	}
}

func TestScopedCommissionResolverUsesRequestedProductAndFifteenPercentFallback(t *testing.T) {
	raw, err := migrationFiles.ReadFile("migrations/0117_scoped_commission_rules.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	for _, fragment := range []string{
		"JOIN product p ON p.id = r.product_id AND p.seller_id = r.seller_id",
		"JOIN product p ON p.seller_id = r.seller_id",
		"FROM commission_rules r JOIN product p ON p.category_slug = r.category_slug",
		"r.percentage_basis_points BETWEEN 900 AND 1500",
		"VALUES ('Default marketplace commission', NULL, 1500, TRUE)",
		"SELECT 0::BIGINT, 1500, 'default'::text, 5",
	} {
		if !strings.Contains(sql, fragment) {
			t.Fatalf("scoped commission migration missing %q", fragment)
		}
	}
}
