package packaging

import "testing"

func TestPlansCompareConsolidatedAndSplitCartons(t *testing.T) {
	item := Item{Variant: 5, Quantity: 2, Product: Size{90, 90, 90}, Wrapped: Size{100, 100, 100}, Weight: 150, WrappedWeight: 200}
	small := Carton{ID: 1, Inside: Size{105, 105, 105}, Outside: Size{110, 110, 110}, Tare: 55, Filler: 15, MaxGross: 500}
	large := Carton{ID: 2, Inside: Size{205, 105, 105}, Outside: Size{210, 110, 110}, Tare: 70, Filler: 30, MaxGross: 1000}
	plans := Plans([]Item{item}, []Carton{small, large})
	var combined, split bool
	for _, plan := range plans {
		if len(plan) == 1 && plan[0].CartonID == 2 && plan[0].Weight == 500 && plan[0].Items[5] == 2 {
			combined = true
		}
		if len(plan) == 2 && plan[0].CartonID == 1 && plan[1].CartonID == 1 && plan[0].Weight == 270 {
			split = true
		}
	}
	if !combined || !split {
		t.Fatalf("want both plans, got %#v", plans)
	}
	item.Separate = true
	for _, plan := range Plans([]Item{item}, []Carton{small, large}) {
		if len(plan) != 2 {
			t.Fatalf("separate items were combined: %#v", plan)
		}
	}
}

func TestPlansRequireSafeFitAndSupport(t *testing.T) {
	item := Item{Variant: 2, Quantity: 2, Product: Size{40, 40, 90}, Wrapped: Size{50, 50, 100}, Weight: 70, WrappedWeight: 100}
	carton := Carton{ID: 1, Inside: Size{51, 51, 200}, Outside: Size{60, 60, 209}, Tare: 30, MaxGross: 500}
	for _, test := range []struct {
		topLoad int
		fragile bool
		want    int
	}{{0, false, 2}, {100, false, 1}, {100, true, 2}} {
		item.TopLoad, item.Fragile = test.topLoad, test.fragile
		plans := Plans([]Item{item}, []Carton{carton})
		if len(plans) == 0 || len(plans[0]) != test.want {
			t.Fatalf("unexpected plans for top load %d, fragile %t: %#v", test.topLoad, test.fragile, plans)
		}
	}
	item.Quantity, item.Wrapped = 1, Size{100, 50, 50}
	item.Product = Size{90, 40, 40}
	if len(Plans([]Item{item}, []Carton{carton})) != 0 {
		t.Fatal("rotated an item without permission")
	}
	item.FullRotation = true
	if len(Plans([]Item{item}, []Carton{carton})) == 0 {
		t.Fatal("a permitted rotation would fit")
	}
	carton.MaxGross = 120
	if len(Plans([]Item{item}, []Carton{carton})) != 0 {
		t.Fatal("packed past the gross limit")
	}
}

func TestSturdyBaseBeforeTallFragileItem(t *testing.T) {
	base := Item{Variant: 1, Quantity: 1, Product: Size{80, 80, 20}, Wrapped: Size{80, 80, 20}, Weight: 100, WrappedWeight: 100, TopLoad: 200}
	fragile := Item{Variant: 2, Quantity: 1, Product: Size{80, 80, 90}, Wrapped: Size{80, 80, 90}, Weight: 150, WrappedWeight: 150, Fragile: true}
	box := Carton{ID: 1, Inside: Size{80, 80, 110}, Outside: Size{90, 90, 120}, Tare: 50, MaxGross: 400}
	for _, plan := range Plans([]Item{fragile, base}, []Carton{box}) {
		if len(plan) == 1 && plan[0].Placements[0].Variant == 1 && plan[0].Placements[1].Offset.H == 20 {
			return
		}
	}
	t.Fatal("no safe single-box layout")
}
