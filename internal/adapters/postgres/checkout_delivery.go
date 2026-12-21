package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
	"golang.org/x/sync/singleflight"
)

type DeliveryProfile struct {
	PostalCode, PickupLocation string
	PackingGrams, PackingCM    int
}

type checkoutDelivery struct {
	performance courierHistory
	checker     ports.CheckoutDeliveryChecker
	environment string
	profiles    map[int64]DeliveryProfile
	sharedCache ports.Cache
	mu          sync.Mutex
	cache       map[deliveryRoute]deliveryCacheEntry
	requests    singleflight.Group
}

type deliveryRoute struct {
	origin, destination string
	parcel              ports.Parcel
}

type deliveryCacheEntry struct {
	available bool
	days      int
	rate      ports.CourierOption
	options   []ports.CourierOption
	expires   time.Time
}

type cachedDeliveryPayload struct {
	Available bool                  `json:"available"`
	Days      int                   `json:"days"`
	Rate      ports.CourierOption   `json:"rate"`
	Options   []ports.CourierOption `json:"options,omitempty"`
}

type deliveryLine struct {
	productName, maker             string
	variant, seller                int64
	price                          int64
	quantity                       int
	parcel                         ports.Parcel
	verifiedPickup, pickupLocation string
	wrapped, cartons               string
	explicitPickup                 string
	preparationDays                sql.NullInt64
}
type deliveryDecision struct {
	standardFreight                  int64
	alternative                      *deliveryDecision
	expedited                        bool
	seller, variant                  int64
	method                           string
	days                             int
	estimate                         ports.Parcel
	rate                             ports.CourierOption
	pickupLocation, pickupPostalCode string
	packages                         []ports.CheckoutParcel
	readyToShipBy                    string
	includedWith                     int64
	shippingSavings                  int64
	requestedDate, arrival, packBy   string
}

func (r *CommerceRepository) ConfigureCheckoutDelivery(checker ports.CheckoutDeliveryChecker, profiles map[int64]DeliveryProfile, environment string) {
	var shared ports.Cache
	if r.delivery != nil {
		shared = r.delivery.sharedCache
	}
	r.delivery = &checkoutDelivery{performance: courierHistory{pool: r.pool}, checker: checker, environment: environment, profiles: maps.Clone(profiles), sharedCache: shared, cache: make(map[deliveryRoute]deliveryCacheEntry)}
}

// WithDeliveryCache attaches a shared cache (e.g. Redis) for checkout delivery
// quotes so multi-instance traffic shares courier rates across replicas.
func (r *CommerceRepository) WithDeliveryCache(cache ports.Cache) *CommerceRepository {
	if r.delivery != nil {
		r.delivery.sharedCache = cache
	}
	return r
}

func (r *CommerceRepository) LiveDeliveryRates() bool {
	if r.delivery == nil || r.delivery.environment != "live" {
		return false
	}
	_, priced := r.delivery.checker.(ports.PricedDeliveryGateway)
	return priced
}

type deliveryQuery interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

const cartPackingFields = `COALESCE(origin.postal_code,''),COALESCE(origin.pickup_location,''),
	COALESCE(pm.measurements::text,''), CASE WHEN pm.variant_id IS NOT NULL THEN COALESCE((
		SELECT jsonb_agg(c.measurements || jsonb_build_object('ID',c.id,'Available',CASE WHEN c.stock IS NOT NULL THEN ` + cartonAvailable + ` END) ORDER BY c.id)::text
		FROM seller_packaging_cartons c WHERE c.seller_id=p.seller_id AND c.active AND c.pickup_location=origin.pickup_location
	),'') ELSE '' END, COALESCE(pm.pickup_location,'')`

const cartPackingJoins = `
	LEFT JOIN marketplace_shipping_profiles sp ON sp.seller_id=p.seller_id AND sp.verified
	LEFT JOIN variant_packaging_measurements pm ON pm.variant_id=v.id
	LEFT JOIN seller_packaging_pickups ap ON ap.seller_id=p.seller_id AND ap.pickup_location=pm.pickup_location
	LEFT JOIN LATERAL (
		SELECT CASE WHEN COALESCE(pm.pickup_location,'')='' OR pm.pickup_location=sp.pickup_location THEN sp.pickup_location ELSE ap.pickup_location END AS pickup_location,
		       CASE WHEN COALESCE(pm.pickup_location,'')='' OR pm.pickup_location=sp.pickup_location THEN sp.postal_code ELSE ap.postal_code END AS postal_code
	) origin ON true`

func checkoutDeliveryLines(ctx context.Context, q deliveryQuery, user, cart int64, lock bool) ([]deliveryLine, error) {
	if lock {
		// Read effective profile measurements in a fresh statement after taking
		// the variant locks, so a concurrent default change is visible.
		locked, err := q.Query(ctx, `SELECT v.id FROM carts c JOIN cart_items ci ON ci.cart_id=c.id
			JOIN product_variants v ON v.id=ci.variant_id
			WHERE c.id=$1 AND c.user_id=$2 AND c.status='active' AND c.expires_at>now()
			ORDER BY v.id FOR SHARE OF v`, cart, user)
		if err != nil {
			return nil, err
		}
		for locked.Next() {
		}
		if err := locked.Err(); err != nil {
			return nil, err
		}
	}
	query := `SELECT p.name,COALESCE((SELECT display_name FROM sellers WHERE id=p.seller_id),''),v.id,COALESCE(p.seller_id,0),v.price_cents,ci.quantity,parcel.shipping_weight_g,parcel.shipping_length_cm,parcel.shipping_width_cm,parcel.shipping_height_cm,p.preparation_days,` + cartPackingFields + `
	FROM carts c JOIN cart_items ci ON ci.cart_id=c.id JOIN product_variants v ON v.id=ci.variant_id JOIN products p ON p.id=v.product_id
	JOIN marketplace_variant_parcels parcel ON parcel.variant_id=v.id` + cartPackingJoins + `
	WHERE c.id=$1 AND c.user_id=$2 AND c.status='active' AND c.expires_at>now() ORDER BY v.id`
	rows, err := q.Query(ctx, query, cart, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []deliveryLine
	for rows.Next() {
		var l deliveryLine
		if err := rows.Scan(&l.productName, &l.maker, &l.variant, &l.seller, &l.price, &l.quantity, &l.parcel.WeightGrams, &l.parcel.LengthCM, &l.parcel.WidthCM, &l.parcel.HeightCM, &l.preparationDays, &l.verifiedPickup, &l.pickupLocation, &l.wrapped, &l.cartons, &l.explicitPickup); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

func (r *CommerceRepository) CheckDelivery(ctx context.Context, user, cart int64, pin string) error {
	_, err := r.PreviewDelivery(ctx, user, cart, pin)
	return err
}

func (r *CommerceRepository) PreviewDelivery(ctx context.Context, user, cart int64, pin string) (domain.CheckoutDelivery, error) {
	if r.delivery == nil || pin == "" {
		return domain.CheckoutDelivery{}, nil
	}
	_, decisions, err := r.planCheckoutDelivery(ctx, user, cart, pin)
	return summarizeCheckoutDelivery(decisions), err
}

func (r *CommerceRepository) planCheckoutDelivery(ctx context.Context, user, cart int64, pin string) ([]deliveryLine, []deliveryDecision, error) {
	lines, err := checkoutDeliveryLines(ctx, r.pool, user, cart, false)
	if err != nil {
		return nil, nil, err
	}
	decisions, err := r.checkCheckoutDelivery(ctx, lines, pin)
	return lines, decisions, err
}

func (r *CommerceRepository) checkCheckoutDelivery(ctx context.Context, lines []deliveryLine, pin string) ([]deliveryDecision, error) {
	standard, faster, err := r.delivery.checkOptions(ctx, lines, pin, r.deliveryProfiles(lines))
	if err != nil {
		return nil, err
	}
	return selectDeliverySpeed(ctx, standard, faster)
}

func summarizeCheckoutDelivery(decisions []deliveryDecision) domain.CheckoutDelivery {
	var result domain.CheckoutDelivery
	if len(decisions) == 0 {
		return result
	}
	result.State = "confirmed"
	allEstimated, allPrepared := true, true
	for _, decision := range decisions {
		if decision.method != "shiprocket" {
			result.State = "assisted"
		}
		if decision.method == "shiprocket" && decision.rate.RateCents > 0 {
			result.Shipments = append(result.Shipments, domain.CheckoutShipmentEstimate{
				VariantID: decision.variant, ShippingCents: decision.rate.RateCents, TransitDays: decision.days, Parcels: max(1, len(decision.packages)), IncludedWithVariant: decision.includedWith, ShippingSavingsCents: decision.shippingSavings,
			})
		}
		allPrepared = allPrepared && decision.readyToShipBy != ""
		result.ReadyToShipBy = max(result.ReadyToShipBy, decision.readyToShipBy)
		allEstimated = allEstimated && decision.days > 0
		result.TransitDays = max(result.TransitDays, decision.days)
		result.EstimatedArrival = max(result.EstimatedArrival, decision.arrival)
	}
	if !allPrepared {
		result.ReadyToShipBy = ""
	}
	if !allEstimated || result.State != "confirmed" {
		result.TransitDays = 0
	}
	return result
}

func checkoutDeliveryCharge(decisions []deliveryDecision) (int64, error) {
	if len(decisions) == 0 {
		return 0, ports.ErrShippingUnavailable
	}
	var total int64
	for _, decision := range decisions {
		if decision.method != "shiprocket" || decision.rate.RateCents <= 0 {
			return 0, ports.ErrShippingUnavailable
		}
		total += decision.rate.RateCents
	}
	return total, nil
}

func (r *CommerceRepository) deliveryProfiles(lines []deliveryLine) map[int64]DeliveryProfile {
	profiles := maps.Clone(r.delivery.profiles)
	if profiles == nil || r.LiveDeliveryRates() {
		profiles = map[int64]DeliveryProfile{}
	}
	if r.delivery.environment != "live" {
		return profiles
	}
	for _, line := range lines {
		if line.verifiedPickup != "" {
			profile := r.delivery.profiles[line.seller]
			profile.PostalCode = line.verifiedPickup
			profile.PickupLocation = line.pickupLocation
			profiles[line.seller] = profile
		}
	}
	return profiles
}

func estimateCheckoutParcels(lines []deliveryLine, profiles map[int64]DeliveryProfile) ([]deliveryDecision, error) {
	var decisions []deliveryDecision
	indexes := make(map[int64]int)
	for _, line := range lines {
		i, ok := indexes[line.seller]
		if !ok {
			i = len(decisions)
			indexes[line.seller] = i
			decisions = append(decisions, deliveryDecision{seller: line.seller, variant: line.variant, method: "manual"})
		}
		if _, mapped := profiles[line.seller]; !mapped {
			continue
		}
		if !line.parcel.Valid() || line.quantity < 1 || line.quantity > 50000 {
			return nil, ports.ErrShippingParcelMissing
		}
		estimate := &decisions[i].estimate
		length, width := max(line.parcel.LengthCM, line.parcel.WidthCM), min(line.parcel.LengthCM, line.parcel.WidthCM)
		estimate.WeightGrams += line.parcel.WeightGrams * line.quantity
		estimate.LengthCM = max(estimate.LengthCM, length)
		estimate.WidthCM = max(estimate.WidthCM, width)
		estimate.HeightCM += line.parcel.HeightCM * line.quantity
		if !estimate.Valid() {
			return nil, ports.ErrShippingParcelMissing
		}
	}
	for i := range decisions {
		decision := &decisions[i]
		profile, mapped := profiles[decision.seller]
		if !mapped {
			continue
		}
		estimate := &decision.estimate
		estimate.WeightGrams = max(100, estimate.WeightGrams+profile.PackingGrams)
		estimate.LengthCM += profile.PackingCM
		estimate.WidthCM += profile.PackingCM
		estimate.HeightCM += profile.PackingCM
		if !estimate.Valid() {
			return nil, ports.ErrShippingParcelMissing
		}
	}
	return decisions, nil
}

func (d *checkoutDelivery) check(ctx context.Context, lines []deliveryLine, pin string, overrides ...map[int64]DeliveryProfile) ([]deliveryDecision, error) {
	selected, _, err := d.checkOptions(ctx, lines, pin, overrides...)
	return selected, err
}

func (d *checkoutDelivery) checkOptions(ctx context.Context, lines []deliveryLine, pin string, overrides ...map[int64]DeliveryProfile) ([]deliveryDecision, []deliveryDecision, error) {
	standard, faster, err := d.checkCourierOptions(ctx, lines, pin, overrides...)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	applyCheckoutPreparation(lines, now, standard, faster)
	for i := range standard {
		if alt := standard[i].alternative; alt != nil {
			alt.readyToShipBy = standard[i].readyToShipBy
		}
	}
	return standard, faster, nil
}

func (d *checkoutDelivery) checkCourierOptions(ctx context.Context, lines []deliveryLine, pin string, overrides ...map[int64]DeliveryProfile) ([]deliveryDecision, []deliveryDecision, error) {
	profiles := d.profiles
	if len(overrides) > 0 {
		profiles = overrides[0]
	}
	_, priced := d.checker.(ports.PricedDeliveryGateway)
	priced = priced && d.environment == "live"
	checkCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if priced {
		return d.pricedPlans(checkCtx, lines, pin, profiles)
	}
	if domain.DeliveryBy(ctx) != "" {
		return nil, nil, ports.ErrDeliveryDateUnavailable
	}
	decisions, err := estimateCheckoutParcels(lines, profiles)
	if err != nil {
		return nil, nil, err
	}
	for i := range decisions {
		decision := &decisions[i]
		profile, mapped := profiles[decision.seller]
		if !mapped {
			continue
		}
		quote, err := d.available(checkCtx, deliveryRoute{profile.PostalCode, pin, decision.estimate}, priced)
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if err != nil {
			decision.method = "manual_fallback"
			continue
		}
		if !quote.available {
			return nil, nil, ports.ErrDeliveryUnavailable
		}
		decision.method = "shiprocket"
		decision.pickupLocation = profile.PickupLocation
		decision.pickupPostalCode = profile.PostalCode
		decision.days = quote.days
		decision.rate = quote.rate
	}
	return decisions, nil, nil
}

func (d *checkoutDelivery) available(ctx context.Context, route deliveryRoute, priced bool) (deliveryCacheEntry, error) {
	key := fmt.Sprintf("%t:%s:%s:%d:%dx%dx%d", priced, route.origin, route.destination,
		route.parcel.WeightGrams, route.parcel.LengthCM, route.parcel.WidthCM, route.parcel.HeightCM)
	result := d.requests.DoChan(key, func() (any, error) {
		call, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		return d.lookupDelivery(call, route, priced)
	})
	select {
	case lookup := <-result:
		if lookup.Err != nil {
			return deliveryCacheEntry{}, lookup.Err
		}
		return lookup.Val.(deliveryCacheEntry), nil
	case <-ctx.Done():
		return deliveryCacheEntry{}, ctx.Err()
	}
}

func (d *checkoutDelivery) lookupDelivery(ctx context.Context, route deliveryRoute, priced bool) (deliveryCacheEntry, error) {
	now := time.Now()
	d.mu.Lock()
	entry, ok := d.cache[route]
	d.mu.Unlock()
	if ok && now.Before(entry.expires) {
		return entry, nil
	}
	cacheKey := fmt.Sprintf("delivery:route:v2:%s:%t:%s:%s:%d:%dx%dx%d",
		d.environment, priced, route.origin, route.destination, route.parcel.WeightGrams, route.parcel.LengthCM, route.parcel.WidthCM, route.parcel.HeightCM)
	if d.sharedCache != nil {
		if raw, cacheErr := d.sharedCache.Get(ctx, cacheKey); cacheErr == nil {
			var payload cachedDeliveryPayload
			if json.Unmarshal(raw, &payload) == nil {
				loaded := deliveryCacheEntry{available: payload.Available, days: payload.Days, rate: payload.Rate, options: payload.Options, expires: now.Add(time.Minute)}
				d.mu.Lock()
				if len(d.cache) < 4096 {
					d.cache[route] = loaded
				}
				d.mu.Unlock()
				return loaded, nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return deliveryCacheEntry{}, err
	}
	entry = deliveryCacheEntry{}
	var err error
	if priced {
		if gateway, ok := d.checker.(ports.DeliveryRatesGateway); ok {
			entry.options, err = gateway.DeliveryRates(ctx, route.origin, route.destination, route.parcel)
		} else {
			var option ports.CourierOption
			option, err = d.checker.(ports.PricedDeliveryGateway).DeliveryRate(ctx, route.origin, route.destination, route.parcel)
			entry.options = []ports.CourierOption{option}
		}
		entry.available = err == nil
		entry.days, _ = strconv.Atoi(entry.rate.EstimatedDays)
		if errors.Is(err, ports.ErrDeliveryUnavailable) {
			err = nil
		}
	} else if gateway, ok := d.checker.(ports.DeliveryEstimateGateway); ok {
		entry.available, entry.days, err = gateway.DeliveryEstimate(ctx, route.origin, route.destination, route.parcel)
	} else {
		entry.available, err = d.checker.DeliveryAvailable(ctx, route.origin, route.destination, route.parcel)
	}
	if err != nil {
		return deliveryCacheEntry{}, err
	}
	ttl := time.Minute
	ttlSeconds := 60
	if entry.available {
		ttl = 5 * time.Minute
		ttlSeconds = 300
	}
	if d.sharedCache != nil {
		if raw, marshalErr := json.Marshal(cachedDeliveryPayload{Available: entry.available, Days: entry.days, Rate: entry.rate, Options: entry.options}); marshalErr == nil {
			_ = d.sharedCache.Set(ctx, cacheKey, raw, ttlSeconds)
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.cache) >= 4096 {
		for key, value := range d.cache {
			if !now.Before(value.expires) {
				delete(d.cache, key)
			}
		}
	}
	if len(d.cache) < 4096 {
		entry.expires = now.Add(ttl)
		d.cache[route] = entry
	}
	return entry, nil
}

func (d *checkoutDelivery) saveDecisions(ctx context.Context, tx pgx.Tx, order int64, decisions []deliveryDecision) error {
	for _, decision := range decisions {
		estimate, err := json.Marshal(struct {
			ports.Parcel
			CourierID        int64                  `json:"courier_id,omitempty"`
			RateCents        int64                  `json:"rate_cents,omitempty"`
			TransitDays      int                    `json:"transit_days,omitempty"`
			PickupLocation   string                 `json:"pickup_location,omitempty"`
			PickupPostalCode string                 `json:"pickup_postal_code,omitempty"`
			Packages         []ports.CheckoutParcel `json:"packages,omitempty"`
			PlanVersion      int                    `json:"packing_algorithm_version,omitempty"`
			ReadyToShipBy    string                 `json:"ready_to_ship_by,omitempty"`
			RequestedDate    string                 `json:"requested_delivery_date,omitempty"`
			EstimatedArrival string                 `json:"estimated_arrival,omitempty"`
			PackBy           string                 `json:"pack_by,omitempty"`
		}{decision.estimate, decision.rate.ID, decision.rate.RateCents, decision.days, decision.pickupLocation, decision.pickupPostalCode, decision.packages, checkoutPlanVersion(decision.packages), decision.readyToShipBy, decision.requestedDate, decision.arrival, decision.packBy})
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO order_delivery_decisions(order_id,seller_id,decision,estimate) VALUES($1,$2,$3,$4)`, order, decision.seller, decision.method, estimate); err != nil {
			return err
		}
		if err := reserveCheckoutCartons(ctx, tx, order, decision); err != nil {
			return err
		}
		if decision.method == "manual_fallback" {
			if err = openDeliveryException(ctx, tx, order, decision.seller, d.environment, "checkout_fallback"); err != nil {
				return err
			}
		}
	}
	return nil
}

func openDeliveryException(ctx context.Context, tx pgx.Tx, order, seller int64, environment, kind string) error {
	_, err := tx.Exec(ctx, `INSERT INTO delivery_exceptions(order_id,seller_id,environment,kind) VALUES($1,$2,$3,$4)
 ON CONFLICT(order_id,seller_id,environment,kind) DO UPDATE SET opened_at=now(),assignee_id=NULL,resolved_at=NULL,resolved_by=NULL,resolution=''
 WHERE delivery_exceptions.resolved_at IS NOT NULL AND excluded.kind IN ('pending_operation','document_failed')`, order, seller, environment, kind)
	return err
}
