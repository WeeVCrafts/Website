package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/ports"
	"golang.org/x/sync/singleflight"
)

type ProductDeliveryRepository struct {
	pool        *pgxpool.Pool
	gateway     ports.DeliveryEstimateGateway
	profiles    map[int64]DeliveryProfile
	sharedCache ports.Cache
	mu          sync.Mutex
	cache       map[deliveryRoute]productDeliveryCacheEntry
	requests    singleflight.Group
	slots       chan struct{}
	packing     *checkoutDelivery
}

type productDeliveryCacheEntry struct {
	result  ports.ProductDeliveryResult
	expires time.Time
}

type cachedProductDeliveryMeta struct {
	Seller                                     int64        `json:"seller"`
	Pickup                                     string       `json:"pickup"`
	AvailableStock                             int          `json:"available_stock"`
	Parcel                                     ports.Parcel `json:"parcel"`
	Location, Wrapped, Cartons, ExplicitPickup string
}

func NewProductDeliveryRepository(pool *pgxpool.Pool, gateway ports.DeliveryEstimateGateway, profiles map[int64]DeliveryProfile) *ProductDeliveryRepository {
	r := &ProductDeliveryRepository{pool: pool, gateway: gateway, profiles: maps.Clone(profiles),
		cache: make(map[deliveryRoute]productDeliveryCacheEntry), slots: make(chan struct{}, 4)}
	if carrier, ok := gateway.(interface {
		ports.CheckoutDeliveryChecker
		ports.PricedDeliveryGateway
	}); ok {
		r.packing = &checkoutDelivery{performance: courierHistory{pool: pool}, checker: carrier, environment: "live", cache: make(map[deliveryRoute]deliveryCacheEntry)}
	}
	return r
}

// WithCache attaches a shared cache (e.g. Redis) for PDP product delivery
// metadata and Shiprocket PIN serviceability quotes.
func (r *ProductDeliveryRepository) WithCache(cache ports.Cache) *ProductDeliveryRepository {
	r.sharedCache = cache
	if r.packing != nil {
		r.packing.sharedCache = cache
	}
	return r
}

func (r *ProductDeliveryRepository) ProductDelivery(ctx context.Context, slug string, variant int64, quantity int, pin string) (ports.ProductDeliveryResult, error) {
	line := deliveryLine{variant: variant, quantity: quantity}
	var pickup string
	var availableStock int
	prepDays := 2
	metaLoaded := false
	metaKey := fmt.Sprintf("product:delivery:meta:v2:%s:%d", slug, variant)
	if r.sharedCache != nil {
		if raw, err := r.sharedCache.Get(ctx, metaKey); err == nil {
			var meta cachedProductDeliveryMeta
			if json.Unmarshal(raw, &meta) == nil {
				line.seller = meta.Seller
				pickup = meta.Pickup
				availableStock = meta.AvailableStock
				line.parcel = meta.Parcel
				line.pickupLocation, line.wrapped, line.cartons, line.explicitPickup = meta.Location, meta.Wrapped, meta.Cartons, meta.ExplicitPickup
				_ = r.pool.QueryRow(ctx, `SELECT COALESCE(preparation_days,2) FROM products WHERE slug=$1 AND status='approved'`, slug).Scan(&prepDays)
				metaLoaded = true
			}
		}
	}
	if !metaLoaded {
		err := r.pool.QueryRow(ctx, `
			SELECT p.seller_id,COALESCE(i.available_quantity,0),COALESCE(p.preparation_days,2),
				parcel.shipping_weight_g,parcel.shipping_length_cm,parcel.shipping_width_cm,parcel.shipping_height_cm,`+cartPackingFields+`
			FROM products p JOIN sellers s ON s.id=p.seller_id AND s.status='active'
			JOIN product_variants v ON v.product_id=p.id AND v.status='active'
			JOIN marketplace_variant_parcels parcel ON parcel.variant_id=v.id
			`+cartPackingJoins+`
			LEFT JOIN inventory_stock i ON i.variant_id=v.id
			WHERE p.slug=$1 AND p.status='approved' AND v.id=$2
		`, slug, variant).Scan(&line.seller, &availableStock, &prepDays, &line.parcel.WeightGrams, &line.parcel.LengthCM, &line.parcel.WidthCM, &line.parcel.HeightCM,
			&pickup, &line.pickupLocation, &line.wrapped, &line.cartons, &line.explicitPickup)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ProductDeliveryResult{}, ports.ErrNotFound
		}
		if err != nil {
			return ports.ProductDeliveryResult{}, err
		}
		if r.sharedCache != nil {
			if raw, marshalErr := json.Marshal(cachedProductDeliveryMeta{Seller: line.seller, Pickup: pickup, AvailableStock: availableStock, Parcel: line.parcel,
				Location: line.pickupLocation, Wrapped: line.wrapped, Cartons: line.cartons, ExplicitPickup: line.explicitPickup}); marshalErr == nil {
				_ = r.sharedCache.Set(ctx, metaKey, raw, 60)
			}
		}
	}
	unavailable := ports.ProductDeliveryResult{State: "unavailable"}
	if r.gateway == nil || pickup == "" || quantity < 1 || quantity > availableStock {
		return unavailable, nil
	}
	profile := r.profiles[line.seller]
	profile.PostalCode = pickup
	if r.packing != nil && line.wrapped != "" {
		line.verifiedPickup = pickup
		select {
		case r.slots <- struct{}{}:
			defer func() { <-r.slots }()
		default:
			return ports.ProductDeliveryResult{}, ports.ErrShippingUnavailable
		}
		selected, err := r.packing.check(ctx, []deliveryLine{line}, pin, map[int64]DeliveryProfile{line.seller: profile})
		if errors.Is(err, ports.ErrDeliveryUnavailable) || errors.Is(err, ports.ErrShippingParcelMissing) {
			return unavailable, nil
		}
		if err != nil {
			return ports.ProductDeliveryResult{}, err
		}
		expires := time.Now().Add(time.Minute)
		prepCopy := prepDays
		return ports.ProductDeliveryResult{State: "available", PreparationDays: &prepCopy, RateCents: selected[0].rate.RateCents, TransitDays: selected[0].days, RateExpiresAt: &expires}, nil
	}
	decisions, err := estimateCheckoutParcels([]deliveryLine{line}, map[int64]DeliveryProfile{line.seller: profile})
	if err != nil {
		return unavailable, nil
	}
	result, err := r.estimate(ctx, deliveryRoute{pickup, pin, decisions[0].estimate})
	if err == nil && result.State == "available" {
		prepCopy := prepDays
		result.PreparationDays = &prepCopy
	}
	return result, err
}

func (r *ProductDeliveryRepository) estimate(ctx context.Context, route deliveryRoute) (ports.ProductDeliveryResult, error) {
	if result, ok := r.cached(ctx, route); ok {
		return result, nil
	}
	key := fmt.Sprintf("%s/%s/%+v", route.origin, route.destination, route.parcel)
	call := r.requests.DoChan(key, func() (any, error) {
		if result, ok := r.cached(ctx, route); ok {
			return result, nil
		}
		select {
		case r.slots <- struct{}{}:
			defer func() { <-r.slots }()
		default:
			return nil, ports.ErrShippingUnavailable
		}
		checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		result, err := r.quoteRoute(checkCtx, route)
		if err != nil {
			return nil, err
		}
		ttl := time.Minute
		if result.State == "available" {
			ttl = 5 * time.Minute
		}
		expires := time.Now().Add(ttl)
		if result.RateCents > 0 {
			result.RateExpiresAt = &expires
		}
		if r.sharedCache != nil {
			if raw, marshalErr := json.Marshal(result); marshalErr == nil {
				_ = r.sharedCache.Set(ctx, productDeliveryRouteKey(route), raw, int(ttl/time.Second))
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.cache) >= 1024 {
			for k, v := range r.cache {
				if !time.Now().Before(v.expires) {
					delete(r.cache, k)
				}
			}
		}
		if len(r.cache) < 1024 {
			r.cache[route] = productDeliveryCacheEntry{result, expires}
		}
		return result, nil
	})
	select {
	case <-ctx.Done():
		return ports.ProductDeliveryResult{}, ctx.Err()
	case loaded := <-call:
		if loaded.Err != nil {
			return ports.ProductDeliveryResult{}, loaded.Err
		}
		return loaded.Val.(ports.ProductDeliveryResult), nil
	}
}

func (r *ProductDeliveryRepository) quoteRoute(ctx context.Context, route deliveryRoute) (ports.ProductDeliveryResult, error) {
	unserviceable := ports.ProductDeliveryResult{State: "unserviceable"}
	if gateway, ok := r.gateway.(ports.PricedDeliveryGateway); ok {
		option, err := gateway.DeliveryRate(ctx, route.origin, route.destination, route.parcel)
		if errors.Is(err, ports.ErrDeliveryUnavailable) {
			return unserviceable, nil
		}
		if err != nil {
			return ports.ProductDeliveryResult{}, err
		}
		days, _ := strconv.Atoi(option.EstimatedDays)
		return ports.ProductDeliveryResult{State: "available", TransitDays: days, RateCents: option.RateCents}, nil
	}
	available, days, err := r.gateway.DeliveryEstimate(ctx, route.origin, route.destination, route.parcel)
	if err != nil || !available {
		return unserviceable, err
	}
	return ports.ProductDeliveryResult{State: "available", TransitDays: days}, nil
}

func productDeliveryRouteKey(route deliveryRoute) string {
	return fmt.Sprintf("product:delivery:route:v2:%s:%s:%d:%dx%dx%d",
		route.origin, route.destination, route.parcel.WeightGrams, route.parcel.LengthCM, route.parcel.WidthCM, route.parcel.HeightCM)
}

func (r *ProductDeliveryRepository) cached(ctx context.Context, route deliveryRoute) (ports.ProductDeliveryResult, bool) {
	r.mu.Lock()
	entry, ok := r.cache[route]
	r.mu.Unlock()
	if ok && time.Now().Before(entry.expires) {
		return entry.result, true
	}
	if r.sharedCache != nil {
		if raw, err := r.sharedCache.Get(ctx, productDeliveryRouteKey(route)); err == nil {
			var result ports.ProductDeliveryResult
			if json.Unmarshal(raw, &result) == nil {
				now := time.Now()
				expires := now.Add(time.Minute)
				if result.RateExpiresAt != nil {
					if !now.Before(*result.RateExpiresAt) {
						return ports.ProductDeliveryResult{}, false
					}
					if result.RateExpiresAt.Before(expires) {
						expires = *result.RateExpiresAt
					}
				}
				r.mu.Lock()
				if len(r.cache) < 1024 {
					r.cache[route] = productDeliveryCacheEntry{result, expires}
				}
				r.mu.Unlock()
				return result, true
			}
		}
	}
	return ports.ProductDeliveryResult{}, false
}
