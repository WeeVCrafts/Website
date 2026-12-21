package commerce

import (
	"context"
	"errors"
	"testing"

	"github.com/wecratfs/commerce/internal/ports"
)

type marketplaceMemory struct {
	ports.MarketplaceStore
	order    ports.ShippingOrder
	attempts int
}

type cancellationMemory struct {
	marketplaceMemory
	completed int
}

func (s *cancellationMemory) CancellationPackages(context.Context, int64) ([]ports.MarketplacePackage, error) {
	return []ports.MarketplacePackage{{ID: 1, Shipment: s.order.Shipment}}, nil
}

func (s *cancellationMemory) CompleteCancellation(context.Context, int64) error {
	s.completed++
	return nil
}

type cancellationCourier struct {
	marketplaceCourier
	status        string
	cancelledAWBs []string
}

func (g *cancellationCourier) Status(_ context.Context, shipment ports.Shipment) (ports.Shipment, error) {
	shipment.ProviderStatus = g.status
	return shipment, nil
}

func (g *cancellationCourier) Cancel(_ context.Context, shipment ports.Shipment) error {
	g.cancelledAWBs = append(g.cancelledAWBs, shipment.AWB)
	return ports.ErrShippingPending
}

func TestMarketplaceCancellationReconcilesLostResponseWithoutRepeatingPost(t *testing.T) {
	store := &cancellationMemory{}
	store.order.Shipment = ports.Shipment{Reference: "parcel-one", ProviderOrderID: 10, ProviderShipmentID: 20, AWB: "affected-awb", PickupReference: "shared-pickup"}
	gateway := &cancellationCourier{status: "PICKUP SCHEDULED"}
	processor := MarketplaceProcessor{Store: store, Shipping: gateway}
	for _, status := range []string{"PICKUP SCHEDULED", "PICKUP SCHEDULED", "CANCELLATION REQUESTED", "PICKUP EXCEPTION"} {
		gateway.status = status
		if err := processor.cancelItems(t.Context(), 1); !errors.Is(err, ports.ErrShippingPending) {
			t.Fatalf("%s: %v", status, err)
		}
	}
	if store.completed != 0 || len(gateway.cancelledAWBs) != 1 || gateway.cancelledAWBs[0] != "affected-awb" {
		t.Fatalf("unexpected completion or carrier writes: completed=%d, AWBs=%v", store.completed, gateway.cancelledAWBs)
	}
	gateway.status = "CANCELED"
	if err := processor.cancelItems(t.Context(), 1); err != nil || store.completed != 1 || store.order.PendingAction != "" {
		t.Fatalf("cancelled reconciliation: completed=%d, shipment=%+v, err=%v", store.completed, store.order.Shipment, err)
	}
}

func TestMarketplaceCancellationStopsAfterAuthenticatedHandover(t *testing.T) {
	store := &cancellationMemory{}
	store.order.Shipment = ports.Shipment{Reference: "parcel-one", ProviderOrderID: 10, ProviderShipmentID: 20, AWB: "collected-awb"}
	gateway := &cancellationCourier{status: "PICKED UP"}
	processor := MarketplaceProcessor{Store: store, Shipping: gateway}
	if err := processor.cancelItems(t.Context(), 1); !errors.Is(err, ports.ErrCancellationAfterHandover) {
		t.Fatal(err)
	}
	if store.completed != 0 || len(gateway.cancelledAWBs) != 0 || store.order.ProviderStatus != "PICKED UP" {
		t.Fatalf("unexpected completion or carrier writes after handover: %+v, %v", store.order.Shipment, gateway.cancelledAWBs)
	}
}

func (s *marketplaceMemory) ClaimJob(context.Context, int64) (ports.MarketplaceJob, bool, error) {
	s.attempts++
	return ports.MarketplaceJob{ID: 1, ResourceID: 1, Kind: "book_package", Attempts: s.attempts}, true, nil
}
func (s *marketplaceMemory) FinishJob(context.Context, ports.MarketplaceJob, error) error { return nil }
func (s *marketplaceMemory) ShippingOrder(context.Context, int64) (ports.ShippingOrder, error) {
	return s.order, nil
}
func (s *marketplaceMemory) StartPackageAction(_ context.Context, _ int64, action string) error {
	if s.order.PendingAction != "" {
		return ports.ErrShippingPending
	}
	s.order.PendingAction = action
	return nil
}
func (s *marketplaceMemory) SavePackage(_ context.Context, _ int64, v ports.Shipment, pending string) error {
	s.order.Shipment = v
	s.order.PendingAction = pending
	return nil
}
func (s *marketplaceMemory) RejectPackageAction(_ context.Context, _ int64, _ string, courier int64) error {
	s.order.PendingAction = ""
	if courier > 0 {
		s.order.RejectedCourierIDs = append(s.order.RejectedCourierIDs, courier)
	}
	return nil
}

type marketplaceCourier struct {
	creates, pickups int
	assigned         []int64
	rejectFirst      bool
}

func (g *marketplaceCourier) Create(_ context.Context, o ports.ShippingOrder) (ports.Shipment, error) {
	g.creates++
	s := o.Shipment
	s.ProviderOrderID = 10
	s.ProviderShipmentID = 20
	s.ProviderStatus = "NEW"
	return s, nil
}
func (g *marketplaceCourier) Find(context.Context, string) (ports.Shipment, error) {
	return ports.Shipment{}, ports.ErrShippingPending
}
func (g *marketplaceCourier) Status(_ context.Context, s ports.Shipment) (ports.Shipment, error) {
	return s, nil
}
func (g *marketplaceCourier) CourierOptions(context.Context, ports.Shipment) ([]ports.CourierOption, error) {
	return []ports.CourierOption{{ID: 10, Name: "Recommended", RateCents: 1000, EstimatedDays: "3", Recommended: true}, {ID: 11, Name: "Alternative", RateCents: 500, EstimatedDays: "5"}}, nil
}
func (g *marketplaceCourier) Assign(_ context.Context, s ports.Shipment, id int64) (ports.Shipment, error) {
	g.assigned = append(g.assigned, id)
	if g.rejectFirst && id == 10 {
		return s, ports.ErrShippingRejected
	}
	s.AWB = "confirmed-waybill"
	return s, nil
}
func (g *marketplaceCourier) Pickup(_ context.Context, s ports.Shipment) (ports.Shipment, error) {
	g.pickups++
	s.PickupReference = "confirmed-pickup"
	return s, nil
}
func (g *marketplaceCourier) Label(_ context.Context, s ports.Shipment) (ports.Shipment, error) {
	s.LabelURL = "https://shiprocket.in/fixture-label.pdf"
	return s, nil
}
func (g *marketplaceCourier) Manifest(_ context.Context, s ports.Shipment) (ports.Shipment, error) {
	s.ManifestURL = "https://shiprocket.in/fixture-manifest.pdf"
	return s, nil
}
func TestMarketplaceCourierRejectionTriesAlternativeWithoutNewShipment(t *testing.T) {
	store := &marketplaceMemory{order: ports.ShippingOrder{Shipment: ports.Shipment{Reference: "stable-reference"}}}
	gateway := &marketplaceCourier{rejectFirst: true}
	processor := &MarketplaceProcessor{Store: store, Shipping: gateway, BookingsEnabled: true}
	if err := processor.Process(t.Context(), 1); !errors.Is(err, ports.ErrShippingRejected) {
		t.Fatal(err)
	}
	if err := processor.Process(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if gateway.creates != 1 || len(gateway.assigned) != 2 || gateway.assigned[0] != 10 || gateway.assigned[1] != 11 || gateway.pickups != 1 {
		t.Fatalf("provider side effects %+v", gateway)
	}
}
func TestMarketplaceDoesNotSchedulePickupAfterCollection(t *testing.T) {
	store := &marketplaceMemory{order: ports.ShippingOrder{Shipment: ports.Shipment{Reference: "stable-reference", ProviderOrderID: 10, ProviderShipmentID: 20, ProviderStatus: "IN TRANSIT", AWB: "collected-waybill"}}}
	gateway := &marketplaceCourier{}
	processor := &MarketplaceProcessor{Store: store, Shipping: gateway, BookingsEnabled: true}
	if err := processor.Process(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if gateway.pickups != 0 || gateway.creates != 0 || len(gateway.assigned) != 0 {
		t.Fatalf("collected parcel was booked again %+v", gateway)
	}
}

func TestPaidParcelRequiresTheQuotedCourierAtOrBelowQuotedRate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		courier int64
		budget  int64
		days    int
		allowed bool
	}{
		{"at quoted rate", 11, 500, 5, true},
		{"rate increased", 10, 999, 3, false},
		{"courier disappeared", 12, 1000, 5, false},
		{"delivery takes longer", 11, 500, 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &marketplaceMemory{order: ports.ShippingOrder{Shipment: ports.Shipment{
				Reference: "paid-parcel", CheckoutCourierID: tc.courier, CheckoutRateCents: tc.budget, CheckoutTransitDays: tc.days,
			}}}
			gateway := &marketplaceCourier{}
			processor := &MarketplaceProcessor{Store: store, Shipping: gateway, BookingsEnabled: true}
			err := processor.book(t.Context(), 1)
			if tc.allowed {
				if err != nil || len(gateway.assigned) != 1 || gateway.assigned[0] != tc.courier || gateway.pickups != 1 {
					t.Fatalf("quoted courier was not booked: %v, %+v", err, gateway)
				}
			} else if !errors.Is(err, ports.ErrShippingUnavailable) || len(gateway.assigned) != 0 || gateway.pickups != 0 {
				t.Fatalf("booking should stop before assignment and pickup: %v, %+v", err, gateway)
			}
		})
	}
}

type trackingCourier struct {
	marketplaceCourier
	cancelCalls int
	cancelOrder bool
	trackedAWB  string
}

func (g *trackingCourier) Status(_ context.Context, s ports.Shipment) (ports.Shipment, error) {
	if g.cancelOrder {
		s.ProviderStatus = "CANCELED"
	}
	return s, nil
}
func (g *trackingCourier) Cancel(_ context.Context, _ ports.Shipment) error {
	g.cancelCalls++
	g.cancelOrder = true
	return nil
}
func (g *trackingCourier) TrackAWB(_ context.Context, awb string) (ports.TrackingHistory, error) {
	g.trackedAWB = awb
	return ports.TrackingHistory{Scans: []ports.TrackingScan{{Location: "Jaipur", Status: "IN TRANSIT"}}}, nil
}

type trackingMemory struct {
	marketplaceMemory
	savedScans []ports.TrackingScan
	pkgs       []ports.MarketplacePackage
	completed  bool
}

func (s *trackingMemory) SavePackageTracking(_ context.Context, _ int64, h ports.TrackingHistory) error {
	s.savedScans = append([]ports.TrackingScan(nil), h.Scans...)
	return nil
}
func (s *trackingMemory) CancellationPackages(context.Context, int64) ([]ports.MarketplacePackage, error) {
	return s.pkgs, nil
}
func (s *trackingMemory) CompleteCancellation(context.Context, int64) error {
	s.completed = true
	return nil
}

func TestMarketplaceWorkerPrefersCheckoutCourierAndSyncsTracking(t *testing.T) {
	store := &trackingMemory{marketplaceMemory: marketplaceMemory{
		order: ports.ShippingOrder{Shipment: ports.Shipment{Reference: "pref-ref", CheckoutCourierID: 11}},
	}}
	gateway := &trackingCourier{}
	processor := &MarketplaceProcessor{Store: store, Shipping: gateway, BookingsEnabled: true}
	if err := processor.Process(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if len(gateway.assigned) != 1 || gateway.assigned[0] != 11 {
		t.Fatalf("expected checkout courier 11 first, assigned=%v", gateway.assigned)
	}
	if gateway.trackedAWB != "confirmed-waybill" || len(store.savedScans) != 1 {
		t.Fatalf("expected TrackAWB scan persistence, awb=%q scans=%+v", gateway.trackedAWB, store.savedScans)
	}
}

func TestMarketplaceWorkerCancelItemsRetriesOrderCancelWhenAWBCleared(t *testing.T) {
	store := &trackingMemory{
		pkgs: []ports.MarketplacePackage{{
			ID:       55,
			Shipment: ports.Shipment{Reference: "wc-ref", ProviderOrderID: 42, ProviderShipmentID: 17, ProviderStatus: "PICKUP SCHEDULED", PendingAction: "cancel"},
		}},
	}
	gateway := &trackingCourier{}
	processor := &MarketplaceProcessor{Store: store, Shipping: gateway}
	if err := processor.cancelItems(t.Context(), 9); err != nil {
		t.Fatal(err)
	}
	if gateway.cancelCalls != 1 || !store.completed {
		t.Fatalf("expected order-level cancel retry when AWB cleared: cancelCalls=%d completed=%t", gateway.cancelCalls, store.completed)
	}
}

func TestShippingEquivalentRecommendedCourier(t *testing.T) {
	s := ports.Shipment{CheckoutCourierID: 1, CheckoutRateCents: 7000, CheckoutTransitDays: 3}
	for _, tc := range []struct {
		rate            int64
		days            string
		recommended, ok bool
	}{
		{6900, "3", true, true}, {7001, "2", true, false}, {6900, "4", true, false}, {6900, "", true, false}, {6900, "2", false, false},
	} {
		got := approvedCheckoutCourier(s, []ports.CourierOption{{ID: 2, Recommended: tc.recommended, RateCents: tc.rate, EstimatedDays: tc.days}})
		if (got.ID == 2) != tc.ok {
			t.Fatal(tc, got)
		}
	}
}
