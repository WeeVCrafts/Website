package commerce

import "testing"

func TestConvertMinorUnitsUsesBankersIndependentHalfUp(t *testing.T) {
	got, err := ConvertMinorUnits(10000, "INR", "USD", ExchangeRate{Numerator: 108, Denominator: 10000})
	if err != nil {
		t.Fatal(err)
	}
	if got != 108 {
		t.Fatalf("converted minor units = %d, want 108", got)
	}
}

func TestConvertMinorUnitsRejectsInvalidRateAndCurrency(t *testing.T) {
	for _, tc := range []struct {
		name string
		from string
		to   string
		rate ExchangeRate
	}{
		{name: "missing source", from: "", to: "USD", rate: ExchangeRate{Numerator: 1, Denominator: 1}},
		{name: "missing rate", from: "INR", to: "USD", rate: ExchangeRate{}},
		{name: "negative rate", from: "INR", to: "USD", rate: ExchangeRate{Numerator: -1, Denominator: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ConvertMinorUnits(100, tc.from, tc.to, tc.rate); err == nil {
				t.Fatal("expected conversion error")
			}
		})
	}
}

func TestDDPBreakdownTotalsAndCurrency(t *testing.T) {
	breakdown, err := NewDDPBreakdown("USD", 1200, 350, 125, 75)
	if err != nil {
		t.Fatal(err)
	}
	if breakdown.TotalMinor != 1750 {
		t.Fatalf("total = %d, want 1750", breakdown.TotalMinor)
	}
	if breakdown.Currency != "USD" || breakdown.ShippingMinor != 1200 || breakdown.DutyMinor != 350 || breakdown.TaxMinor != 125 || breakdown.BrokerageMinor != 75 {
		t.Fatalf("unexpected breakdown: %+v", breakdown)
	}
}

func TestDDPBreakdownRejectsNegativeComponents(t *testing.T) {
	if _, err := NewDDPBreakdown("USD", 1200, -1, 0, 0); err == nil {
		t.Fatal("expected negative component error")
	}
}

func TestConvertINRMinorToUSDMinorUsesReviewedMicrosRate(t *testing.T) {
	got, err := ConvertINRMinorToUSDMinor(450000, 83_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if got != 5422 {
		t.Fatalf("converted shipping = %d; want 5422", got)
	}
}
