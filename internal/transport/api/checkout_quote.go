package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/observability"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) CheckoutQuote(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, ok := h.session(r)
	if r.Method != http.MethodGet || !ok || h.cart == nil || h.orders == nil {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Sign in to preview your checkout.")
		return
	}
	pin := strings.TrimSpace(r.URL.Query().Get("postal_code"))
	country, countryErr := domaincommerce.NormalizeDeliveryCountry(r.URL.Query().Get("country_code"), r.Header.Get("CF-IPCountry"))
	if countryErr != nil {
		writeError(w, http.StatusUnprocessableEntity, "COUNTRY_UNSUPPORTED", "Choose India or the United States for delivery.")
		return
	}
	if pin != "" {
		postalPattern := regexp.MustCompile(`^[1-9][0-9]{5}$`)
		message := "Enter a valid six-digit Indian PIN code."
		if country == "US" {
			postalPattern = regexp.MustCompile(`^[0-9]{5}(?:[0-9]{4})?$`)
			message = "Enter a valid five or nine-digit US ZIP code."
		}
		if !postalPattern.MatchString(pin) {
			writeError(w, http.StatusUnprocessableEntity, "PIN_INVALID", message)
			return
		}
		if country == "IN" {
			if revision, exists := storefront.Current(r.Context()); exists && !revision.Config.Settings.Policy.Serves(pin) {
				writeError(w, http.StatusUnprocessableEntity, "PIN_OUTSIDE_COVERAGE", "This PIN code is outside our delivery area. Try another address. Your cart is saved.")
				return
			}
		}
	}
	var cart domaincommerce.Cart
	r = r.WithContext(domaincommerce.WithStoreCredit(r.Context(), r.URL.Query().Get("use_store_credit") == "true"))
	speed := r.URL.Query().Get("delivery_speed")
	deliveryBy := r.URL.Query().Get("delivery_by")
	if !domaincommerce.ValidDeliveryBy(deliveryBy) || (deliveryBy != "" && speed == "faster") {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_DATE_INVALID", "Choose a valid delivery date or clear it to see regular options.")
		return
	}
	if speed != "" && speed != "standard" && speed != "faster" {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_OPTION_INVALID", "Choose an available delivery option.")
		return
	}
	ctx := domaincommerce.WithDeliveryCountry(r.Context(), country)
	ctx = domaincommerce.WithDeliverySelection(ctx, speed, "")
	ctx = domaincommerce.WithExpeditedMakers(ctx, r.URL.Query().Get("expedited_makers"))
	r = r.WithContext(domaincommerce.WithDeliveryBy(ctx, deliveryBy))
	var err error
	if token := r.URL.Query().Get("intent"); token != "" {
		cart, err = h.cart.GetCheckoutCart(r.Context(), session.UserID, token)
	} else {
		cart, err = h.cart.GetOrCreate(r.Context(), session.UserID, "")
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "CART_UNAVAILABLE", "This checkout is unavailable or expired. Return to the product and start again.")
		return
	}
	quote, err := h.orders.Quote(r.Context(), session.UserID, cart.ID, r.URL.Query().Get("coupon_code"), pin)
	if pin != "" {
		observability.Observe(observability.WebQuote, err)
	}
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrDeliveryDateUnavailable):
			writeError(w, http.StatusUnprocessableEntity, "DELIVERY_DATE_UNAVAILABLE", "We couldn’t find delivery for all items by that date. Try a later date or see regular options.")
		case errors.Is(err, ports.ErrCheckoutEligibility):
			if errors.Is(err, domaincommerce.ErrInternationalCheckoutUnavailable) {
				writeError(w, http.StatusServiceUnavailable, "INTERNATIONAL_CHECKOUT_UNAVAILABLE", "US checkout is temporarily unavailable while international payment, FX, and import-charge providers are being verified.")
			} else {
				writeError(w, http.StatusUnprocessableEntity, "ITEMS_UNAVAILABLE", "Some items in your cart cannot be checked out right now. Review your cart.")
			}
		case errors.Is(err, ports.ErrDeliveryUnavailable):
			writeError(w, http.StatusUnprocessableEntity, "PIN_UNSERVICEABLE", "Delivery is not currently available to this PIN code. Your cart is saved.")
		case errors.Is(err, ports.ErrPackingLimit):
			writeError(w, http.StatusUnprocessableEntity, "PACKING_LIMIT", "Split this purchase into orders of up to 32 units per maker for automatic packing. Your cart is saved.")
		case errors.Is(err, ports.ErrShippingParcelMissing):
			writeError(w, http.StatusUnprocessableEntity, "PARCEL_UNAVAILABLE", "One or more items are temporarily unavailable for delivery. Your cart is saved.")
		case errors.Is(err, ports.ErrShippingUnavailable), errors.Is(err, ports.ErrShippingPending), errors.Is(err, ports.ErrShippingInput), errors.Is(err, ports.ErrShippingRejected):
			writeError(w, http.StatusServiceUnavailable, "SHIPPING_QUOTE_UNAVAILABLE", "We couldn’t get a delivery price from Shiprocket. Your cart is saved. Please try again.")
		case errors.Is(err, ports.ErrCouponInvalid):
			writeError(w, http.StatusUnprocessableEntity, "COUPON_INVALID", "This coupon is invalid, expired, or unavailable for your items.")
		case errors.Is(err, ports.ErrCartNotFound):
			writeError(w, http.StatusUnprocessableEntity, "CART_EMPTY", "Your cart is empty or has expired. Add items before checkout.")
		case errors.Is(err, ports.ErrQuoteChanged):
			if speed == "faster" {
				writeError(w, http.StatusConflict, "DELIVERY_OPTION_CHANGED", "Faster delivery is no longer available. Review the current delivery options.")
				return
			}
			writeError(w, http.StatusConflict, "CART_CHANGED", "Your cart changed. Return to your cart to review the current items.")
		case errors.Is(err, ports.ErrInsufficientStock), errors.Is(err, ports.ErrInvalidState):
			writeError(w, http.StatusUnprocessableEntity, "ITEMS_UNAVAILABLE", "Remove unavailable items or update quantities in your cart before checking delivery.")
		default:
			writeError(w, http.StatusServiceUnavailable, "QUOTE_UNAVAILABLE", "Checkout could not be loaded. Please try again.")
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"data": quote})
}
