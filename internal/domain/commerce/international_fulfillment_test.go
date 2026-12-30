package commerce

import "testing"

func TestInternationalFulfillmentTransitionsRequireVerifiedHandover(t *testing.T) {
	if !CanTransitionInternationalFulfillment(InternationalAwaitingHandover, InternationalHandoverVerified) {
		t.Fatal("handover should be the first eligible transition")
	}
	if CanTransitionInternationalFulfillment(InternationalAwaitingHandover, InternationalInTransit) {
		t.Fatal("shipment cannot move before handover verification")
	}
	if !CanTransitionInternationalFulfillment(InternationalHandoverVerified, InternationalInTransit) {
		t.Fatal("verified handover should allow transit")
	}
}

func TestRecommendRetailPriceGrossesUpPaymentFee(t *testing.T) {
	price, err := RecommendRetailPrice(RetailPriceInputs{
		ExportPurchaseMinor: 1000,
		ExportCurrency:      "INR",
		RetailCurrency:      "USD",
		FXRate:              ExchangeRate{Numerator: 1, Denominator: 80},
		PaymentFeeBPS:       300,
		ShippingMinor:       500,
	})
	if err != nil {
		t.Fatal(err)
	}
	if price != 529 {
		t.Fatalf("price=%d, want 529", price)
	}
}

func TestValidateInternationalListingInputRequiresCustomsAndDeliveryContract(t *testing.T) {
	base := InternationalListingInput{
		ExportPurchaseMinor: 700, ExportCurrency: "INR", RetailPriceMinor: 900, RetailCurrency: "USD",
		HSCode: "6211", OriginCountry: "IN", Materials: "cotton", CustomsDescription: "Handwoven textile",
		Dimensions: map[string]int64{"length_mm": 300, "width_mm": 200, "height_mm": 40, "weight_g": 500}, DeliveryPromiseDays: 14,
	}
	if err := ValidateInternationalListingInput(base); err != nil {
		t.Fatalf("valid listing rejected: %v", err)
	}
	base.DeliveryPromiseDays = 0
	if err := ValidateInternationalListingInput(base); err == nil {
		t.Fatal("missing delivery promise should be rejected")
	}
	base.DeliveryPromiseDays = 14
	base.RestrictedItem = true
	if err := ValidateInternationalListingInput(base); err == nil {
		t.Fatal("restricted listing without reason should be rejected")
	}
}

func TestInternationalCommerceSettingsValidateLaunchControls(t *testing.T) {
	settings := DefaultInternationalCommerceSettings()
	if err := settings.Validate(); err != nil {
		t.Fatalf("default settings rejected: %v", err)
	}
	settings.DDPCurrency = "INR"
	if err := settings.Validate(); err == nil {
		t.Fatal("non-USD DDP currency should be rejected")
	}
	settings = DefaultInternationalCommerceSettings()
	settings.FXRateMicros = -1
	if err := settings.Validate(); err == nil {
		t.Fatal("negative FX rate should be rejected")
	}
}
