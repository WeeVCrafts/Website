package postgres

import (
	"database/sql"
	"testing"
	"time"
)

func TestCheckoutPreparation(t *testing.T) {
	friday := time.Date(2026, time.December, 11, 14, 0, 0, 0, time.UTC)
	lines := []deliveryLine{
		{seller: 1, preparationDays: sql.NullInt64{Int64: 0, Valid: true}},
		{seller: 1, preparationDays: sql.NullInt64{Int64: 2, Valid: true}},
		{seller: 2, preparationDays: sql.NullInt64{Int64: 0, Valid: true}},
		{seller: 3, preparationDays: sql.NullInt64{Int64: 4, Valid: true}},
		{seller: 3},
	}
	standard := []deliveryDecision{{seller: 1, days: 3}, {seller: 2, days: 2}, {seller: 3, days: 5}}
	faster := []deliveryDecision{{seller: 1, days: 1}, {seller: 2, days: 1}, {seller: 3, days: 4}}
	before := checkoutPlanFingerprint(standard)
	applyCheckoutPreparation(lines, friday, standard, faster)
	for _, option := range [][]deliveryDecision{standard, faster} {
		if option[0].readyToShipBy != "2026-12-15" || option[1].readyToShipBy != "2026-12-11" || option[2].readyToShipBy != "" {
			t.Fatalf("unexpected preparation estimates: %+v", option)
		}
	}
	if standard[0].days != 3 || faster[0].days != 1 {
		t.Fatal("preparation changed courier transit")
	}
	if checkoutPlanFingerprint(standard) == before {
		t.Fatal("confirmed quote key did not reflect the preparation estimate")
	}
	if got := summarizeCheckoutDelivery(standard).ReadyToShipBy; got != "" {
		t.Fatalf("displayed a cart-wide estimate with an unconfigured item: %s", got)
	}
	if got := summarizeCheckoutDelivery(standard[:2]).ReadyToShipBy; got != "2026-12-15" {
		t.Fatalf("expected latest preparation date across sellers, got %s", got)
	}
}

func TestSameDayPreparationUsesIndiaWorkingDay(t *testing.T) {
	// It is still Friday in UTC, but already Saturday in India.
	lateFridayUTC := time.Date(2026, time.December, 11, 20, 0, 0, 0, time.UTC)
	if got := preparationDate(lateFridayUTC, 0).Format(time.DateOnly); got != "2026-12-14" {
		t.Fatalf("expected next working day, got %s", got)
	}
}
