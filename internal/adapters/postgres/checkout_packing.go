package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5"
	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/packaging"
	"github.com/wecratfs/commerce/internal/ports"
)

type ratedParcel struct {
	packing    packaging.Parcel
	dimensions ports.Parcel
	options    []ports.CourierOption
}

type sellerPackingOptions struct {
	base     deliveryDecision
	snapshot bool
	plans    [][]ratedParcel
}

func checkoutPlanVersion(parcels []ports.CheckoutParcel) int {
	if len(parcels) > 0 {
		return 1
	}
	return 0
}

func checkoutPlanFingerprint(decisions []deliveryDecision) string {
	type group struct {
		Seller             int64
		Pickup, PostalCode string
		Parcel             ports.Parcel
		Courier, Rate      int64
		Days               int
		ReadyToShipBy      string `json:",omitempty"`
		Packages           []ports.CheckoutParcel
	}
	groups := make([]group, 0, len(decisions))
	for _, d := range decisions {
		groups = append(groups, group{d.seller, d.pickupLocation, d.pickupPostalCode, d.estimate, d.rate.ID, d.rate.RateCents, d.days, d.readyToShipBy, d.packages})
	}
	raw, _ := json.Marshal(groups)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (d *checkoutDelivery) pricedPlans(ctx context.Context, lines []deliveryLine, pin string, profiles map[int64]DeliveryProfile) ([]deliveryDecision, []deliveryDecision, error) {
	type origin struct {
		seller      int64
		pickup, pin string
	}
	groups := make(map[origin][]deliveryLine)
	groupCounts := make(map[int64]int)
	sellerUnits := make(map[int64]int)
	var origins []origin
	for _, line := range lines {
		profile := profiles[line.seller]
		if line.explicitPickup != "" && line.verifiedPickup == "" {
			return nil, nil, ports.ErrShippingUnavailable
		}
		if line.verifiedPickup != "" {
			profile.PostalCode, profile.PickupLocation = line.verifiedPickup, line.pickupLocation
		}
		if profile.PostalCode == "" {
			return nil, nil, ports.ErrShippingUnavailable
		}
		key := origin{line.seller, profile.PickupLocation, profile.PostalCode}
		if _, ok := groups[key]; !ok {
			origins = append(origins, key)
			groupCounts[line.seller]++
		}
		groups[key] = append(groups[key], line)
		sellerUnits[line.seller] += line.quantity
	}
	if len(origins) > 24 {
		return nil, nil, ports.ErrShippingUnavailable
	}
	var all []sellerPackingOptions
	for _, key := range origins {
		if groupCounts[key.seller] > 1 && sellerUnits[key.seller] > 32 {
			return nil, nil, ports.ErrShippingParcelMissing
		}
		group := groups[key]
		profile := profiles[key.seller]
		plans, snapshot, err := buildPackingOptions(group, profile, groupCounts[key.seller] > 1)
		if err != nil {
			return nil, nil, err
		}
		all = append(all, sellerPackingOptions{
			base:     deliveryDecision{seller: key.seller, variant: group[0].variant, method: "shiprocket", pickupLocation: key.pickup, pickupPostalCode: key.pin},
			snapshot: snapshot, plans: plans,
		})
	}
	if err := d.ratePackingOptions(ctx, all, pin); err != nil {
		return nil, nil, err
	}
	var standard []deliveryDecision
	standardDays, fastestDays := 0, 0
	known := true
	for _, group := range all {
		best, ok := group.choose(0)
		if !ok {
			return nil, nil, ports.ErrDeliveryUnavailable
		}
		standard = append(standard, best)
		standardDays = max(standardDays, best.days)
		fastest := group.fastest()
		fastestDays = max(fastestDays, fastest)
		known = known && best.days > 0 && fastest > 0
	}
	if !known || fastestDays >= standardDays {
		return mergeSellerPacking(standard), nil, nil
	}
	var faster []deliveryDecision
	for _, group := range all {
		best, ok := group.choose(fastestDays)
		if !ok {
			return mergeSellerPacking(standard), nil, nil
		}
		faster = append(faster, best)
	}
	return mergeSellerPacking(standard), mergeSellerPacking(faster), nil
}

func mergeSellerPacking(groups []deliveryDecision) []deliveryDecision {
	var merged []deliveryDecision
	index := make(map[int64]int)
	for _, group := range groups {
		i, ok := index[group.seller]
		if !ok {
			index[group.seller] = len(merged)
			merged = append(merged, group)
			continue
		}
		current := &merged[i]
		current.packages = append(current.packages, group.packages...)
		current.estimate, current.rate.ID = ports.Parcel{}, 0
		current.rate.RateCents += group.rate.RateCents
		if current.days == 0 || group.days == 0 {
			current.days = 0
		} else {
			current.days = max(current.days, group.days)
		}
	}
	return merged
}

func buildPackingOptions(lines []deliveryLine, profile DeliveryProfile, requireSnapshot bool) ([][]ratedParcel, bool, error) {
	var items []packaging.Item
	var cartons []packaging.Carton
	configured := false
	for _, line := range lines {
		var item packaging.Item
		if line.wrapped != "" {
			configured = true
			if err := json.Unmarshal([]byte(line.wrapped), &item); err != nil {
				return nil, false, err
			}
		}
		if len(cartons) == 0 && line.cartons != "" {
			if err := json.Unmarshal([]byte(line.cartons), &cartons); err != nil {
				return nil, false, err
			}
		}
		item.Variant, item.Quantity = line.variant, line.quantity
		items = append(items, item)
	}
	if !configured && !requireSnapshot {
		old, err := estimateCheckoutParcels(lines, map[int64]DeliveryProfile{lines[0].seller: profile})
		if err != nil {
			return nil, false, err
		}
		return [][]ratedParcel{{{dimensions: old[0].estimate}}}, false, nil
	}
	var options [][]ratedParcel
	for _, plan := range packaging.Plans(items, cartons) {
		rated := make([]ratedParcel, 0, len(plan))
		for _, box := range plan {
			p := ports.Parcel{WeightGrams: box.Weight, LengthCM: (box.Outside.L + 9) / 10, WidthCM: (box.Outside.W + 9) / 10, HeightCM: (box.Outside.H + 9) / 10}
			if !p.Valid() || p.WeightGrams < 100 {
				break
			}
			rated = append(rated, ratedParcel{packing: box, dimensions: p})
		}
		if len(rated) == len(plan) {
			options = append(options, rated)
		}
	}
	var standalone []ratedParcel
	for _, line := range lines {
		p := line.parcel
		if !p.Valid() || p.WeightGrams < 100 || line.quantity < 1 || line.quantity > 32-len(standalone) {
			standalone = nil
			break
		}
		for range line.quantity {
			standalone = append(standalone, ratedParcel{
				packing:    packaging.Parcel{CartonName: "Measured standalone parcel", Items: map[int64]int{line.variant: 1}},
				dimensions: p,
			})
		}
	}
	if len(standalone) > 0 {
		options = append([][]ratedParcel{standalone}, options...)
	}
	if len(options) == 0 {
		return nil, false, ports.ErrShippingParcelMissing
	}
	return options, true, nil
}

func (d *checkoutDelivery) ratePackingOptions(ctx context.Context, groups []sellerPackingOptions, pin string) error {
	type result struct {
		options []ports.CourierOption
		err     error
	}
	type request struct {
		route  deliveryRoute
		result result
	}
	const maxRoutes = 96
	var requests []*request
	byRoute := make(map[deliveryRoute]*request)
	for _, group := range groups {
		for _, plan := range group.plans {
			for _, piece := range plan {
				route := deliveryRoute{group.base.pickupPostalCode, pin, piece.dimensions}
				if byRoute[route] == nil {
					if len(requests) == maxRoutes {
						return ports.ErrShippingUnavailable
					}
					task := &request{route: route}
					byRoute[route] = task
					requests = append(requests, task)
				}
			}
		}
	}
	var wg sync.WaitGroup
	for i := range min(8, len(requests)) {
		wg.Go(func() {
			for j := i; j < len(requests); j += min(8, len(requests)) {
				task := requests[j]
				entry, err := d.available(ctx, task.route, true)
				task.result = result{options: entry.options, err: err}
			}
		})
	}
	wg.Wait()
	for _, group := range groups {
		hasComplete := false
		var quoteErr error
		for _, plan := range group.plans {
			complete := true
			for i := range plan {
				response := byRoute[deliveryRoute{group.base.pickupPostalCode, pin, plan[i].dimensions}].result
				plan[i].options = response.options
				complete = complete && len(response.options) > 0 && response.err == nil
				if response.err != nil {
					quoteErr = response.err
				}
			}
			hasComplete = hasComplete || complete
		}
		if !hasComplete && quoteErr != nil {
			return quoteErr
		}
	}
	return nil
}

func transitDays(option ports.CourierOption) int {
	days, _ := strconv.Atoi(option.EstimatedDays)
	if days < 1 || days > 365 {
		return 0
	}
	return days
}

func (group sellerPackingOptions) fastest() int {
	best := 0
	for _, plan := range group.plans {
		planDays := 0
		for _, piece := range plan {
			fastest := 0
			for _, option := range piece.options {
				days := transitDays(option)
				if option.ID > 0 && option.RateCents > 0 && days > 0 && (fastest == 0 || days < fastest) {
					fastest = days
				}
			}
			if fastest == 0 {
				planDays = 0
				break
			}
			planDays = max(planDays, fastest)
		}
		if planDays > 0 && (best == 0 || planDays < best) {
			best = planDays
		}
	}
	return best
}

func (group sellerPackingOptions) choose(maxDays int) (deliveryDecision, bool) {
	var best deliveryDecision
	bestMaterial, bestCount := 0, 0
	for _, plan := range group.plans {
		decision := group.base
		material, allKnown, complete := 0, true, true
		for _, piece := range plan {
			var chosen ports.CourierOption
			for _, option := range piece.options {
				days := transitDays(option)
				if option.ID <= 0 || option.RateCents <= 0 || (maxDays > 0 && (days == 0 || days > maxDays)) {
					continue
				}
				if chosen.ID == 0 || checkoutCourierLess(option, chosen) {
					chosen = option
				}
			}
			if chosen.ID == 0 {
				complete = false
				break
			}
			days := transitDays(chosen)
			allKnown = allKnown && days > 0
			decision.days = max(decision.days, days)
			decision.rate.RateCents += chosen.RateCents
			material += piece.packing.MaterialCents
			if len(plan) == 1 {
				decision.estimate = piece.dimensions
				decision.rate.ID = chosen.ID
			}
			if group.snapshot {
				decision.packages = append(decision.packages, ports.CheckoutParcel{
					Plan: piece.packing, Parcel: piece.dimensions, Pickup: group.base.pickupLocation, PickupPIN: group.base.pickupPostalCode,
					CourierID: chosen.ID, Courier: chosen.Name, RateCents: chosen.RateCents, Days: days,
				})
			}
		}
		if !complete {
			continue
		}
		if !allKnown {
			decision.days = 0
		}
		if best.rate.RateCents == 0 || decision.rate.RateCents < best.rate.RateCents ||
			(decision.rate.RateCents == best.rate.RateCents && (earlierDelivery(decision.days, best.days) ||
				(decision.days == best.days && (material < bestMaterial || (material == bestMaterial && len(plan) < bestCount))))) {
			best, bestMaterial, bestCount = decision, material, len(plan)
		}
	}
	return best, best.rate.RateCents > 0
}

func earlierDelivery(a, b int) bool { return a > 0 && (b == 0 || a < b) }

func checkoutCourierLess(a, b ports.CourierOption) bool {
	if a.RateCents != b.RateCents {
		return a.RateCents < b.RateCents
	}
	if aDays, bDays := transitDays(a), transitDays(b); aDays != bDays {
		return earlierDelivery(aDays, bDays)
	}
	if a.Recommended != b.Recommended {
		return a.Recommended
	}
	return a.ID < b.ID
}

func reserveCheckoutCartons(ctx context.Context, tx pgx.Tx, order int64, d deliveryDecision) error {
	counts := make(map[int64]int)
	pickups := make(map[int64]string)
	for _, parcel := range d.packages {
		if parcel.Plan.CartonID > 0 {
			counts[parcel.Plan.CartonID]++
			pickups[parcel.Plan.CartonID] = parcel.Pickup
		}
	}
	for _, id := range slices.Sorted(maps.Keys(counts)) {
		var available *int
		err := tx.QueryRow(ctx, `SELECT CASE WHEN c.stock IS NOT NULL THEN `+cartonAvailable+` END
			FROM seller_packaging_cartons c WHERE c.id=$1 AND c.seller_id=$2 AND c.pickup_location=$3 AND c.active FOR UPDATE OF c`, id, d.seller, pickups[id]).Scan(&available)
		if err == pgx.ErrNoRows {
			return ports.ErrQuoteChanged
		}
		if err != nil {
			return err
		}
		if available == nil {
			continue
		}
		if *available < counts[id] {
			return ports.ErrQuoteChanged
		}
		if _, err := tx.Exec(ctx, `INSERT INTO checkout_carton_reservations(order_id,carton_id,quantity) VALUES($1,$2,$3)`, order, id, counts[id]); err != nil {
			return err
		}
	}
	return nil
}

func selectDeliverySpeed(ctx context.Context, standard, faster []deliveryDecision) ([]deliveryDecision, error) {
	if domain.DeliverySpeed(ctx) != "faster" {
		return standard, nil
	}
	if len(faster) == 0 {
		return nil, ports.ErrQuoteChanged
	}
	return faster, nil
}
