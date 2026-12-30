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

func TestScopedCommissionResolverRetainsRulesButSupportsDisabledPolicy(t *testing.T) {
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
	policy, err := migrationFiles.ReadFile("migrations/0123_commission_policy.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"commission_disabled BOOLEAN NOT NULL DEFAULT TRUE",
		"SELECT 0::BIGINT, 0, 'disabled'::text",
		"WHERE NOT EXISTS",
	} {
		if !strings.Contains(string(policy), fragment) {
			t.Fatalf("commission policy migration missing %q", fragment)
		}
	}
}

func TestInternationalCommerceMigrationDefinesCurrencyListingAndDDPRecords(t *testing.T) {
	raw, err := migrationFiles.ReadFile("migrations/0124_international_commerce.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	for _, fragment := range []string{
		"display_currency TEXT NOT NULL DEFAULT 'INR'",
		"payment_currency TEXT NOT NULL DEFAULT 'INR'",
		"fx_rate_numerator BIGINT",
		"ddp_confirmed BOOLEAN NOT NULL DEFAULT FALSE",
		"CREATE TABLE IF NOT EXISTS international_product_listings",
		"country_code TEXT NOT NULL CHECK (country_code IN ('US'))",
		"export_purchase_price_cents BIGINT NOT NULL DEFAULT 0",
		"CREATE TABLE IF NOT EXISTS order_pricing_components",
		"component_type TEXT NOT NULL CHECK (component_type IN ('shipping', 'duty', 'tax', 'brokerage', 'risk_reserve', 'discount'))",
	} {
		if !strings.Contains(sql, fragment) {
			t.Fatalf("international commerce migration missing %q", fragment)
		}
	}
	fulfillment, err := migrationFiles.ReadFile("migrations/0125_international_fulfillment.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{"CREATE TABLE IF NOT EXISTS international_seller_fulfillments", "payout_status TEXT NOT NULL DEFAULT 'held'"} {
		if !strings.Contains(string(fulfillment), fragment) {
			t.Fatalf("international fulfillment migration missing %q", fragment)
		}
	}
	customs, err := migrationFiles.ReadFile("migrations/0126_international_listing_customs.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{"restricted_item BOOLEAN NOT NULL DEFAULT FALSE", "restriction_reason TEXT NOT NULL DEFAULT ''", "delivery_promise_days INTEGER NOT NULL DEFAULT 1", "international_listing_delivery_promise_check"} {
		if !strings.Contains(string(customs), fragment) {
			t.Fatalf("international customs migration missing %q", fragment)
		}
	}
}
