package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func shippingSupport(subtotal, coupon int64, freeShipping bool, decisions []deliveryDecision) int64 {
	if freeShipping {
		return 0
	}
	var base int64
	for _, d := range decisions {
		if d.method != "shiprocket" {
			continue
		}
		charge := d.rate.RateCents
		if d.standardFreight > 0 {
			charge = min(charge, d.standardFreight)
		}
		base += charge
	}
	return domaincommerce.ShippingSupport(subtotal-coupon, base)
}

// checkoutDiscount is shared by preview and transactional order placement.
// Placement locks coupon counters before validating their remaining capacity.
func checkoutDiscount(ctx context.Context, q catalogProductQuerier, userID, cartID, shipping int64, code, country string, lock bool) (couponID, promotionID, discount int64, freeShipping bool, err error) {
	if code == "" {
		return
	}
	var kind string
	var value int64
	query := `SELECT c.id,p.id,p.discount_type,p.discount_value FROM coupons c JOIN promotions p ON p.id=c.promotion_id
	 WHERE UPPER(c.code)=UPPER($1) AND c.active AND p.status='active'
	 AND (p.starts_at IS NULL OR p.starts_at<=NOW()) AND (p.ends_at IS NULL OR p.ends_at>NOW())
	 AND (c.usage_limit IS NULL OR c.usage_count<c.usage_limit)
	 AND (p.usage_limit IS NULL OR p.usage_count<p.usage_limit)
	 AND NOT EXISTS(SELECT 1 FROM promotion_usages pu WHERE pu.coupon_id=c.id AND pu.user_id=$2)`
	if lock {
		query += " FOR UPDATE OF c,p"
	}
	err = q.QueryRow(ctx, query, code, userID).Scan(&couponID, &promotionID, &kind, &value)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ports.ErrCouponInvalid
	}
	if err != nil {
		return
	}
	var eligible int64
	priceExpr := "pv.price_cents"
	if strings.EqualFold(strings.TrimSpace(country), "US") {
		priceExpr = "COALESCE((SELECT ipl.retail_price_minor FROM international_product_listings ipl WHERE ipl.product_id=pv.product_id AND ipl.country_code='US' AND ipl.status='approved' AND ipl.retail_price_minor>0 ORDER BY ipl.updated_at DESC LIMIT 1),0)"
	}
	err = q.QueryRow(ctx, `SELECT COALESCE(SUM(ci.quantity*`+priceExpr+`),0) FROM cart_items ci JOIN product_variants pv ON pv.id=ci.variant_id JOIN promotions p ON p.id=$2
	 WHERE ci.cart_id=$1 AND (p.targeting_mode='all'
	 OR EXISTS(SELECT 1 FROM promotion_products WHERE promotion_id=$2 AND product_id=pv.product_id))`, cartID, promotionID).Scan(&eligible)
	if err != nil {
		return
	}
	if eligible <= 0 || value < 0 {
		err = ports.ErrCouponInvalid
		return
	}
	switch kind {
	case "percentage":
		if value <= 0 || value > 100 {
			err = ports.ErrCouponInvalid
			return
		}
		discount = eligible * value / 100
	case "fixed":
		discount = min(value, eligible)
	case "free_shipping":
		freeShipping = true
		discount = shipping
	default:
		err = ports.ErrCouponInvalid
	}
	return
}

func (r *CommerceRepository) QuoteOrder(ctx context.Context, userID, cartID int64, coupon string) (domaincommerce.CheckoutQuote, error) {
	return r.QuoteOrderForDelivery(ctx, userID, cartID, coupon, "")
}

func (r *CommerceRepository) QuoteOrderForDelivery(ctx context.Context, userID, cartID int64, coupon, pin string) (domaincommerce.CheckoutQuote, error) {
	var quote domaincommerce.CheckoutQuote
	quote.CartID = cartID
	country := domaincommerce.DeliveryCountry(ctx)
	if !r.internationalCheckoutAllowed(country) {
		return quote, errors.Join(ports.ErrCheckoutEligibility, domaincommerce.ErrInternationalCheckoutUnavailable)
	}
	quote.DestinationCountry = country
	quote.Currency = "INR"
	domesticLiveRates := country == "IN" && r.LiveDeliveryRates()
	if domaincommerce.ExpeditedMakers(ctx) != "" && (pin == "" || !domesticLiveRates) {
		return quote, ports.ErrQuoteChanged
	}
	if domaincommerce.DeliveryBy(ctx) != "" && (pin == "" || !domesticLiveRates) {
		return quote, ports.ErrDeliveryDateUnavailable
	}
	err := WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		var internationalSettings domaincommerce.InternationalCommerceSettings
		if country == "US" {
			if err := tx.QueryRow(ctx, `SELECT us_enabled,emergency_disabled,payment_provider,fx_source,fx_rate_micros,ddp_currency,ddp_provider,ddp_guaranteed,seller_settlement_currency,duty_minor,tax_minor,brokerage_minor FROM international_commerce_settings WHERE singleton`).Scan(&internationalSettings.USEnabled, &internationalSettings.EmergencyDisabled, &internationalSettings.PaymentProvider, &internationalSettings.FXSource, &internationalSettings.FXRateMicros, &internationalSettings.DDPCurrency, &internationalSettings.DDPProvider, &internationalSettings.DDPGuaranteed, &internationalSettings.SellerSettlementCurrency, &internationalSettings.DutyMinor, &internationalSettings.TaxMinor, &internationalSettings.BrokerageMinor); err != nil {
				return err
			}
			if !internationalSettings.USEnabled || internationalSettings.EmergencyDisabled {
				return errors.Join(ports.ErrCheckoutEligibility, domaincommerce.ErrInternationalCheckoutUnavailable)
			}
			if err := internationalSettings.Validate(); err != nil {
				return err
			}
			quote.Currency = internationalSettings.DDPCurrency
		}
		revision, e := readPlacementPolicy(ctx, tx)
		if e != nil {
			return e
		}
		quote.PolicyRevision = revision.ID
		priceExpr := "pv.price_cents"
		availabilityExpr := "COALESCE(p.status='approved' AND s.status='active' AND pv.status='active',false)"
		if country == "US" {
			priceExpr = "COALESCE((SELECT ipl.retail_price_minor FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code='US' AND ipl.status='approved' AND ipl.retail_price_minor>0 ORDER BY ipl.updated_at DESC LIMIT 1),0)"
		}
		err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(ci.quantity*`+priceExpr+`),0),COALESCE(SUM(ci.quantity),0),
	 COALESCE(string_agg(ci.variant_id::text||':'||ci.quantity::text||':'||(`+priceExpr+`)::text, ',' ORDER BY ci.variant_id),''),
	 COALESCE(BOOL_AND(`+availabilityExpr+` AND COALESCE(i.available_quantity,0)>=ci.quantity),false)
	 FROM carts c JOIN cart_items ci ON ci.cart_id=c.id JOIN product_variants pv ON pv.id=ci.variant_id
	 JOIN products p ON p.id=pv.product_id LEFT JOIN sellers s ON s.id=p.seller_id LEFT JOIN inventory_stock i ON i.variant_id=pv.id
	 WHERE c.id=$1 AND c.user_id=$2 AND c.status='active' AND c.expires_at>NOW()`, cartID, userID).Scan(&quote.SubtotalCents, &quote.ItemCount, &quote.CartItemsKey, &quote.Available)
		if err != nil {
			return err
		}
		if quote.ItemCount == 0 {
			return ports.ErrCartNotFound
		}
		if country == "US" {
			var listingMissing bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cart_items ci JOIN product_variants pv ON pv.id=ci.variant_id JOIN products p ON p.id=pv.product_id WHERE ci.cart_id=$1 AND NOT EXISTS(SELECT 1 FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code='US' AND ipl.status='approved' AND ipl.retail_price_minor>0))`, cartID).Scan(&listingMissing); err != nil {
				return err
			}
			if listingMissing {
				return domaincommerce.ErrInternationalListingUnavailable
			}
		}
		if !quote.Available {
			return ports.ErrInsufficientStock
		}
		if r.policyCheckoutRequired {
			if err := checkPolicyCheckout(ctx, tx, userID, cartID, false); err != nil {
				if errors.Is(err, ports.ErrDeliveryUnavailable) {
					return errors.Join(ports.ErrCheckoutEligibility, err)
				}
				return err
			}
		}
		if strings.TrimSpace(coupon) != "" && !revision.Config.Settings.Features.Coupons {
			return ports.ErrCouponInvalid
		}
		if !domesticLiveRates {
			var available bool
			quote.ShippingCents, available = revision.Config.Settings.Policy.ShippingForCountry(country, quote.SubtotalCents)
			if !available {
				return ports.ErrDeliveryUnavailable
			}
			if country == "US" {
				quote.CheckoutDelivery.State = "confirmed"
				quote.CheckoutDelivery.TransitDays = 10
				shippingUSD, ddpErr := domaincommerce.ConvertINRMinorToUSDMinor(quote.ShippingCents, internationalSettings.FXRateMicros)
				if ddpErr != nil {
					return ddpErr
				}
				quote.ShippingCents = shippingUSD
				ddp, ddpErr := domaincommerce.NewDDPBreakdown(internationalSettings.DDPCurrency, shippingUSD, internationalSettings.DutyMinor, internationalSettings.TaxMinor, internationalSettings.BrokerageMinor)
				if ddpErr != nil {
					return ddpErr
				}
				quote.DDP = &ddp
			}
		}
		if country == "IN" && pin != "" && !revision.Config.Settings.Policy.Serves(pin) {
			return ports.ErrDeliveryUnavailable
		}
		var priced []deliveryDecision
		if r.delivery != nil && pin != "" && domesticLiveRates {
			lines, err := checkoutDeliveryLines(ctx, tx, userID, cartID, false)
			if err != nil {
				return err
			}
			var cartKey strings.Builder
			for i, line := range lines {
				if i > 0 {
					cartKey.WriteByte(',')
				}
				fmt.Fprintf(&cartKey, "%d:%d:%d", line.variant, line.quantity, line.price)
			}
			if cartKey.String() != quote.CartItemsKey {
				return ports.ErrQuoteChanged
			}
			standard, faster, err := r.delivery.checkOptions(ctx, lines, pin, r.deliveryProfiles(lines))
			if err != nil {
				return err
			}
			decisions, err := selectDeliverySpeed(ctx, standard, faster)
			if err != nil {
				return err
			}
			if domesticLiveRates {
				r.delivery.compareShipping(ctx, lines, decisions, r.deliveryProfiles(lines), pin)
			}
			quote.CheckoutDelivery = summarizeCheckoutDelivery(decisions)
			addParcelDetails(&quote.CheckoutDelivery, lines, decisions)
			if domesticLiveRates {
				priced = decisions
				quote.ShippingCents, err = checkoutDeliveryCharge(decisions)
				if err != nil {
					return err
				}
				quote.PlanKey = checkoutPlanFingerprint(decisions)
				for _, choice := range []struct {
					speed     string
					decisions []deliveryDecision
				}{{"standard", standard}, {"faster", faster}} {
					if len(choice.decisions) == 0 {
						continue
					}
					cost, _ := checkoutDeliveryCharge(choice.decisions)
					quote.Options = append(quote.Options, domaincommerce.CheckoutDeliveryOption{
						Speed: choice.speed, ShippingCents: cost, TransitDays: summarizeCheckoutDelivery(choice.decisions).TransitDays,
					})
				}
			}
		}
		quote.ShippingPending = domesticLiveRates && pin == ""
		var freeShipping bool
		_, _, quote.DiscountCents, freeShipping, err = checkoutDiscount(ctx, tx, userID, cartID, quote.ShippingCents, strings.TrimSpace(coupon), country, false)
		quote.ShippingSupportCents = shippingSupport(quote.SubtotalCents, quote.DiscountCents, freeShipping, priced)
		quote.DiscountCents += quote.ShippingSupportCents
		shippingTotal := quote.ShippingCents
		if quote.DDP != nil {
			shippingTotal = quote.DDP.TotalMinor
		}
		quote.TotalCents = quote.SubtotalCents + shippingTotal - quote.DiscountCents
		if err == nil {
			quote.CreditAvailableCents, err = creditAvailable(ctx, tx, userID)
			if domaincommerce.UsesStoreCredit(ctx) {
				quote.CreditCents = min(quote.CreditAvailableCents, quote.TotalCents)
				if due := quote.TotalCents - quote.CreditCents; due > 0 && due < 100 {
					quote.CreditCents = max(0, quote.TotalCents-100)
				}
			}
			quote.CashDueCents = quote.TotalCents - quote.CreditCents
		}
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO checkout_recovery(cart_id) VALUES($1)
				ON CONFLICT(cart_id) DO UPDATE SET last_quoted_at=now()`, cartID)
		}
		return err
	})
	if r.policyCheckoutRequired && errors.Is(err, ports.ErrDeliveryUnavailable) {
		r.rememberCheckoutWait(ctx, userID, cartID)
	}
	return quote, err
}
