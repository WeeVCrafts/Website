package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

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
	scores   map[string]int
	base     deliveryDecision
	snapshot bool
	plans    [][]ratedParcel
	readyAt  time.Time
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
		Arrival            string `json:",omitempty"`
		RequestedDate      string `json:",omitempty"`
	}
	groups := make([]group, 0, len(decisions))
	for _, d := range decisions {
		groups = append(groups, group{d.seller, d.pickupLocation, d.pickupPostalCode, d.estimate, d.rate.ID, d.rate.RateCents, d.days, d.readyToShipBy, d.packages, d.arrival, d.requestedDate})
	}
	raw, _ := json.Marshal(groups)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (d *checkoutDelivery) pricedPlans(ctx context.Context, lines []deliveryLine, pin string, profiles map[int64]DeliveryProfile) ([]deliveryDecision, []deliveryDecision, error) {
	requested := domain.DeliveryBy(ctx)
	var today, deadline time.Time
	if requested != "" {
		ist := time.FixedZone("IST", 5*3600+30*60)
		now := time.Now().In(ist)
		today = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ist)
		var err error
		deadline, err = time.ParseInLocation(time.DateOnly, requested, ist)
		if err != nil || !deadline.After(today) || deadline.After(today.AddDate(0, 0, 60)) {
			return nil, nil, ports.ErrDeliveryDateUnavailable
		}
	}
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
		if sellerUnits[key.seller] > 32 && (groupCounts[key.seller] > 1 || slices.ContainsFunc(groups[key], func(l deliveryLine) bool { return l.wrapped != "" })) {
			return nil, nil, ports.ErrPackingLimit
		}
		group := groups[key]
		profile := profiles[key.seller]
		plans, snapshot, err := buildPackingOptions(group, profile, groupCounts[key.seller] > 1)
		if err != nil {
			return nil, nil, err
		}
		var readyAt time.Time
		if requested != "" {
			readyAt = estimatedDispatchDate(today, group)
			if !readyAt.Before(deadline) {
				return nil, nil, ports.ErrDeliveryDateUnavailable
			}
		}
		all = append(all, sellerPackingOptions{
			base:     deliveryDecision{seller: key.seller, variant: group[0].variant, method: "shiprocket", pickupLocation: key.pickup, pickupPostalCode: key.pin},
			snapshot: snapshot, plans: plans, readyAt: readyAt,
		})
	}
	if err := d.ratePackingOptions(ctx, all, pin); err != nil {
		return nil, nil, err
	}
	scores := d.performance.snapshot(ctx)
	for i := range all {
		all[i].scores = scores
	}
	if requested != "" {
		return chooseDeliveryBy(all, deadline)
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
	standard = mergeSellerPacking(standard)
	// A faster service for one maker can still help when another maker
	// determines the final arrival date of the entire order.
	if len(standard) > 1 {
		for i := range standard {
			var parts []deliveryDecision
			for _, group := range all {
				if group.base.seller != standard[i].seller {
					continue
				}
				fastest := group.fastest()
				if fastest == 0 {
					parts = nil
					break
				}
				part, ok := group.choose(fastest)
				if !ok {
					parts = nil
					break
				}
				parts = append(parts, part)
			}
			if len(parts) > 0 {
				upgrade := mergeSellerPacking(parts)[0]
				if upgrade.days > 0 && upgrade.days < standard[i].days {
					standard[i].alternative = &upgrade
				}
			}
		}
	}
	if !known || fastestDays >= standardDays {
		return standard, nil, nil
	}
	var faster []deliveryDecision
	for _, group := range all {
		best, ok := group.choose(fastestDays)
		if !ok {
			return standard, nil, nil
		}
		faster = append(faster, best)
	}
	return standard, mergeSellerPacking(faster), nil
}

func estimatedDispatchDate(today time.Time, lines []deliveryLine) time.Time {
	days := 0
	for _, line := range lines {
		if line.preparationDays.Valid {
			days = max(days, int(line.preparationDays.Int64))
			continue
		}
		var item packaging.Item
		preparation := 2
		if line.wrapped != "" && json.Unmarshal([]byte(line.wrapped), &item) == nil && item.PreparationDays >= 1 && item.PreparationDays <= 14 {
			preparation = item.PreparationDays
		}
		days = max(days, preparation)
	}
	return preparationDate(today, days)
}

func chooseDeliveryBy(groups []sellerPackingOptions, deadline time.Time) ([]deliveryDecision, []deliveryDecision, error) {
	var selected []deliveryDecision
	for _, group := range groups {
		maxDays := int(deadline.Sub(group.readyAt) / (24 * time.Hour))
		if maxDays < 1 {
			return nil, nil, ports.ErrDeliveryDateUnavailable
		}
		decision, ok := group.choose(maxDays)
		if !ok {
			return nil, nil, ports.ErrDeliveryDateUnavailable
		}
		base, ok := group.choose(0)
		if !ok {
			return nil, nil, ports.ErrDeliveryDateUnavailable
		}
		decision.standardFreight = base.rate.RateCents
		decision.requestedDate = deadline.Format(time.DateOnly)
		decision.arrival = group.readyAt.AddDate(0, 0, decision.days).Format(time.DateOnly)
		decision.packBy = group.readyAt.Format(time.DateOnly)
		selected = append(selected, decision)
	}
	return mergeSellerPacking(selected), nil, nil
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
		current.standardFreight += group.standardFreight
		current.arrival = max(current.arrival, group.arrival)
		current.packBy = min(current.packBy, group.packBy)
		if current.days == 0 || group.days == 0 {
			current.days = 0
		} else {
			current.days = max(current.days, group.days)
		}
	}
	return merged
}

// The display-only comparison must never delay or invalidate a usable cart quote.
// Compare the selected plan with one separately quoted shipment per unit.
func (d *checkoutDelivery) compareShipping(ctx context.Context, lines []deliveryLine, decisions []deliveryDecision, profiles map[int64]DeliveryProfile, pin string) {
	ctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	for i := range decisions {
		decision := &decisions[i]
		if len(decision.packages) == 0 {
			continue
		}
		if slices.ContainsFunc(decision.packages, func(parcel ports.CheckoutParcel) bool {
			return parcel.Pickup != decision.pickupLocation || parcel.PickupPIN != decision.pickupPostalCode
		}) {
			continue
		}
		var items []deliveryLine
		quantity := 0
		for _, line := range lines {
			if line.seller == decision.seller {
				quantity += line.quantity
				items = append(items, line)
			}
		}
		if quantity <= len(decision.packages) {
			continue
		}
		profile := profiles[decision.seller]
		profile.PostalCode, profile.PickupLocation = decision.pickupPostalCode, decision.pickupLocation
		var separateCost int64
		comparable := true
		for _, item := range items {
			units := item.quantity
			item.quantity = 1
			maxDays := 0
			if decision.requestedDate != "" {
				ist := time.FixedZone("IST", 5*3600+30*60)
				today, _ := time.ParseInLocation(time.DateOnly, time.Now().In(ist).Format(time.DateOnly), ist)
				by, err := time.ParseInLocation(time.DateOnly, decision.requestedDate, ist)
				maxDays = int(by.Sub(estimatedDispatchDate(today, []deliveryLine{item})) / (24 * time.Hour))
				if err != nil || maxDays < 1 {
					comparable = false
					continue
				}
			} else if domain.DeliverySpeed(ctx) == "faster" {
				maxDays = decision.days
			}
			rate, ok := d.singleItemRate(ctx, item, profile, pin, maxDays)
			if !ok {
				comparable = false
				continue
			}
			separateCost += rate * int64(units)
			if quantity == 2 && decision.includedWith == 0 && rate == decision.rate.RateCents {
				decision.includedWith = item.variant
			}
		}
		if comparable && separateCost > decision.rate.RateCents {
			decision.shippingSavings = separateCost - decision.rate.RateCents
		}
	}
}

func (d *checkoutDelivery) singleItemRate(ctx context.Context, line deliveryLine, profile DeliveryProfile, pin string, maxDays int) (int64, bool) {
	plans, _, err := buildPackingOptions([]deliveryLine{line}, profile, false)
	if err != nil {
		return 0, false
	}
	var cheapest int64
	for _, plan := range plans {
		if ctx.Err() != nil || len(plan) != 1 {
			return 0, false
		}
		entry, err := d.available(ctx, deliveryRoute{profile.PostalCode, pin, plan[0].dimensions}, true)
		if err != nil {
			return 0, false
		}
		for _, option := range entry.options {
			if days := transitDays(option); maxDays > 0 && (days == 0 || days > maxDays) {
				continue
			}
			if option.ID > 0 && option.RateCents > 0 && (cheapest == 0 || option.RateCents < cheapest) {
				cheapest = option.RateCents
			}
		}
	}
	return cheapest, cheapest > 0
}

func buildPackingOptions(lines []deliveryLine, profile DeliveryProfile, requireSnapshot bool) ([][]ratedParcel, bool, error) {
	var missing, measured []deliveryLine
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
		if line.wrapped == "" {
			missing = append(missing, line)
		} else {
			measured = append(measured, line)
		}
		items = append(items, item)
	}
	if !configured && !requireSnapshot {
		old, err := estimateCheckoutParcels(lines, map[int64]DeliveryProfile{lines[0].seller: profile})
		if err != nil {
			return nil, false, err
		}
		return [][]ratedParcel{{{dimensions: old[0].estimate}}}, false, nil
	}
	// Preserve the safe multi-item plans for fully measured items. Unmeasured
	// variants can only travel in their own measured standalone parcels.
	if configured && len(missing) > 0 {
		plans, _, err := buildPackingOptions(measured, profile, true)
		if err != nil {
			return nil, false, err
		}
		separate, _, err := buildPackingOptions(missing, profile, true)
		if err != nil {
			return nil, false, err
		}
		units := 0
		for _, line := range lines {
			units += line.quantity
		}
		if units > 32 {
			return nil, false, ports.ErrShippingParcelMissing
		}
		for i := range plans {
			plans[i] = append(plans[i], separate[0]...)
		}
		return plans, true, nil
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
				if chosen.ID == 0 || preferCourier(option, chosen, group.scores) {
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
		// Lock first. A SELECT started before a competing reservation commits
		// otherwise counts reservations using the old statement snapshot.
		if _, err := tx.Exec(ctx, `SELECT id FROM seller_packaging_cartons WHERE id=$1 FOR UPDATE`, id); err != nil {
			return err
		}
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
	if raw := domain.ExpeditedMakers(ctx); raw != "" {
		if len(raw) > 504 || domain.DeliverySpeed(ctx) == "faster" || domain.DeliveryBy(ctx) != "" {
			return nil, ports.ErrQuoteChanged
		}
		result := slices.Clone(standard)
		for _, id := range strings.Split(raw, ",") {
			i := slices.IndexFunc(standard, func(d deliveryDecision) bool { return strconv.FormatInt(d.variant, 10) == id })
			if i < 0 || standard[i].alternative == nil || result[i].expedited {
				return nil, ports.ErrQuoteChanged
			}
			previous := standard[i]
			previous.alternative = nil
			result[i] = *standard[i].alternative
			result[i].alternative = &previous
			result[i].expedited = true
			result[i].standardFreight = previous.rate.RateCents
		}
		return result, nil
	}
	if domain.DeliverySpeed(ctx) != "faster" {
		return standard, nil
	}
	if len(faster) == 0 {
		return nil, ports.ErrQuoteChanged
	}
	for i := range faster {
		for _, s := range standard {
			if faster[i].seller == s.seller {
				faster[i].standardFreight = s.rate.RateCents
				break
			}
		}
	}
	return faster, nil
}

// Expose only customer-facing fields. Keep pickup addresses and carton costs private.
func addParcelDetails(delivery *domain.CheckoutDelivery, lines []deliveryLine, decisions []deliveryDecision) {
	for i := range delivery.Shipments {
		summary := &delivery.Shipments[i]
		for _, d := range decisions {
			if d.variant != summary.VariantID {
				continue
			}
			if alt := d.alternative; alt != nil {
				speed := "faster"
				if d.expedited {
					speed = "standard"
				}
				summary.Expedited = d.expedited
				summary.Upgrade = &domain.CheckoutDeliveryOption{Speed: speed, ShippingCents: alt.rate.RateCents, TransitDays: alt.days}
			}
			add := func(items map[int64]int, amount int64, days int) {
				p := domain.ShipmentParcel{ShippingCents: amount, TransitDays: days}
				if ready, err := time.Parse(time.DateOnly, d.readyToShipBy); err == nil && days > 0 {
					p.Arrival = ready.AddDate(0, 0, days).Format(time.DateOnly)
				}
				for _, l := range lines {
					if l.seller != d.seller {
						continue
					}
					n := l.quantity
					if items != nil {
						n = items[l.variant]
					}
					if n > 0 {
						summary.Maker = l.maker
						p.Contents = append(p.Contents, fmt.Sprintf("%s × %d", l.productName, n))
					}
				}
				summary.Details = append(summary.Details, p)
			}
			if len(d.packages) == 0 {
				add(nil, d.rate.RateCents, d.days)
			}
			for _, p := range d.packages {
				add(p.Plan.Items, p.RateCents, p.Days)
			}
			break
		}
	}
}
