package mobileapi

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	localpayment "github.com/wecratfs/commerce/internal/adapters/localpayment"
	"github.com/wecratfs/commerce/internal/adapters/postgres"
	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	applicationpayment "github.com/wecratfs/commerce/internal/application/payment"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/observability"
	"github.com/wecratfs/commerce/internal/ports"
)

const (
	maxAvatarBytes      = 5 << 20
	maxReviewPhotoBytes = 5 << 20
)

var indianPinPattern = regexp.MustCompile(`^[1-9][0-9]{5}$`)

func validOptionalPhone(phone string) bool {
	if phone == "" {
		return true
	}
	if len(phone) > 24 {
		return false
	}
	digits := 0
	for i, c := range phone {
		if c >= '0' && c <= '9' {
			digits++
			continue
		}
		if c == '+' && i == 0 {
			continue
		}
		if !strings.ContainsRune(" ()-", c) {
			return false
		}
	}
	return digits >= 7 && digits <= 15
}

func normalizeJPEGImage(input []byte, maxDim, maxBytes int) ([]byte, error) {
	if len(input) == 0 || len(input) > maxBytes {
		return nil, errors.New("choose an image up to 5 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(input))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return nil, errors.New("choose a valid JPEG, PNG, or WebP image")
	}
	src, _, err := image.Decode(bytes.NewReader(input))
	if err != nil {
		return nil, errors.New("image could not be decoded")
	}
	w, h := cfg.Width, cfg.Height
	if w > maxDim || h > maxDim {
		if w >= h {
			h = max(1, h*maxDim/w)
			w = maxDim
		} else {
			w = max(1, w*maxDim/h)
			h = maxDim
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// ---------- CART ----------

func (h *Handler) serveCart(w http.ResponseWriter, r *http.Request, path string) {
	if h.deps.Cart == nil {
		writeError(w, http.StatusServiceUnavailable, "CART_UNAVAILABLE", "Cart service is unavailable.")
		return
	}
	var userID int64
	if s, usedBearer, ok := h.session(r); ok {
		role, ok := h.authenticateSessionRole(w, r, s, usedBearer)
		if !ok || !h.authorizeRole(w, r, s.UserID, role, "customer") {
			return
		}
		userID = s.UserID
	} else if bearerToken(r) != "" {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to continue.")
		return
	}
	rawGuest, guestHash := h.guestCartToken(r)
	ensureGuestToken := func() string {
		if userID > 0 {
			return ""
		}
		if rawGuest != "" {
			return rawGuest
		}
		buf := make([]byte, 24)
		_, _ = rand.Read(buf)
		rawGuest = hex.EncodeToString(buf)
		sum := sha256.Sum256([]byte(rawGuest))
		guestHash = hex.EncodeToString(sum[:])
		http.SetCookie(w, &http.Cookie{
			Name:     "wecratfs_guest_cart",
			Value:    rawGuest,
			Path:     "/",
			HttpOnly: true,
			Secure:   h.deps.SecureCookies,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   30 * 24 * 3600,
		})
		return rawGuest
	}

	switch {
	case path == "/cart" && r.Method == http.MethodGet:
		if userID == 0 && guestHash == "" {
			writeJSON(w, http.StatusOK, map[string]any{"data": domaincommerce.Cart{Items: []domaincommerce.CartItem{}}})
			return
		}
		cart, err := h.deps.Cart.GetOrCreate(r.Context(), userID, guestHash)
		if err != nil {
			mapServiceError(w, err, "Cart could not be loaded.")
			return
		}
		if cart.Items == nil {
			cart.Items = []domaincommerce.CartItem{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": cart, "guest_token": rawGuest})
	case path == "/cart/items" && r.Method == http.MethodPost:
		var in struct {
			VariantID int64 `json:"variant_id"`
			Quantity  int64 `json:"quantity"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		token := ensureGuestToken()
		cart, err := h.deps.Cart.Add(r.Context(), userID, guestHash, in.VariantID, in.Quantity)
		if err != nil {
			mapServiceError(w, err, "Item could not be added to cart.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": cart, "guest_token": token})
	case path == "/cart/items" && r.Method == http.MethodPatch:
		var in struct {
			VariantID int64 `json:"variant_id"`
			Quantity  int64 `json:"quantity"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		ensureGuestToken()
		var cart domaincommerce.Cart
		var err error
		if in.Quantity <= 0 {
			cart, err = h.deps.Cart.Remove(r.Context(), userID, guestHash, in.VariantID)
		} else {
			cart, err = h.deps.Cart.Update(r.Context(), userID, guestHash, in.VariantID, in.Quantity)
		}
		if err != nil {
			mapServiceError(w, err, "Cart quantity could not be updated.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": cart, "guest_token": rawGuest})
	case strings.HasPrefix(path, "/cart/items/") && r.Method == http.MethodDelete:
		variantID, ok := parsePositiveID(strings.TrimPrefix(path, "/cart/items/"))
		if !ok {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Cart variant not found.")
			return
		}
		ensureGuestToken()
		cart, err := h.deps.Cart.Remove(r.Context(), userID, guestHash, variantID)
		if err != nil {
			mapServiceError(w, err, "Item could not be removed from cart.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": cart, "guest_token": rawGuest})
	case path == "/cart/move-to-wishlist" && r.Method == http.MethodPost:
		if userID == 0 {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to move items to your wishlist.")
			return
		}
		var in struct {
			VariantID int64 `json:"variant_id"`
			ProductID int64 `json:"product_id"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		cart, err := h.deps.Cart.MoveToWishlist(r.Context(), userID, in.VariantID, in.ProductID)
		if err != nil {
			mapServiceError(w, err, "Item could not be moved to wishlist.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": cart})
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Cart endpoint not found.")
	}
}

// ---------- CHECKOUT & PAYMENTS ----------

func (h *Handler) serveCheckout(w http.ResponseWriter, r *http.Request, path string) {
	s, _, ok := h.requireRole(w, r, "customer")
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	switch path {
	case "/checkout/quote":
		h.checkoutQuote(w, r, s)
	case "/checkout/intents":
		h.checkoutCreateIntent(w, r, s)
	case "/checkout/place":
		h.checkoutPlace(w, r, s)
	case "/checkout/payment/verify":
		h.checkoutPaymentVerify(w, r, s)
	case "/checkout/payment/local-complete":
		h.checkoutLocalPaymentComplete(w, r, s)
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Checkout endpoint not found.")
	}
}

func (h *Handler) checkoutQuote(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Cart == nil || h.deps.Orders == nil {
		writeError(w, http.StatusServiceUnavailable, "CHECKOUT_UNAVAILABLE", "Checkout service is unavailable.")
		return
	}
	var in struct {
		Intent          string `json:"intent"`
		PostalCode      string `json:"postal_code"`
		CountryCode     string `json:"country_code"`
		CouponCode      string `json:"coupon_code"`
		UseStoreCredit  bool   `json:"use_store_credit"`
		ExpeditedMakers string `json:"expedited_makers"`
		DeliverySpeed   string `json:"delivery_speed"`
		DeliveryBy      string `json:"delivery_by"`
		IncludeItems    bool   `json:"include_items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	pin := strings.TrimSpace(in.PostalCode)
	country, countryErr := domaincommerce.NormalizeDeliveryCountry(in.CountryCode, r.Header.Get("CF-IPCountry"))
	if countryErr != nil {
		writeError(w, http.StatusUnprocessableEntity, "COUNTRY_UNSUPPORTED", "Choose India or the United States for delivery.")
		return
	}
	if pin != "" {
		validPostal := indianPinPattern.MatchString(pin)
		message := "Enter a valid six-digit Indian PIN code."
		if country == "US" {
			validPostal = regexp.MustCompile(`^[0-9]{5}(?:[0-9]{4})?$`).MatchString(pin)
			message = "Enter a valid five or nine-digit US ZIP code."
		}
		if !validPostal {
			writeError(w, http.StatusUnprocessableEntity, "PIN_INVALID", message)
			return
		}
		if country == "IN" {
			if revision, exists := storefront.Current(r.Context()); exists && !revision.Config.Settings.Policy.Serves(pin) {
				writeError(w, http.StatusUnprocessableEntity, "PIN_OUTSIDE_COVERAGE", "This PIN code is outside our delivery area.")
				return
			}
		}
	}
	if in.DeliverySpeed != "" && in.DeliverySpeed != "standard" && in.DeliverySpeed != "faster" {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_OPTION_INVALID", "Choose standard or faster delivery.")
		return
	}
	if !domaincommerce.ValidDeliveryBy(in.DeliveryBy) || (in.DeliveryBy != "" && in.DeliverySpeed == "faster") {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_DATE_INVALID", "Choose a valid delivery date or clear it to see regular options.")
		return
	}
	ctx := domaincommerce.WithDeliveryCountry(r.Context(), country)
	ctx = domaincommerce.WithStoreCredit(ctx, in.UseStoreCredit)
	ctx = domaincommerce.WithExpeditedMakers(ctx, in.ExpeditedMakers)
	ctx = domaincommerce.WithDeliverySelection(ctx, in.DeliverySpeed, "")
	ctx = domaincommerce.WithDeliveryBy(ctx, in.DeliveryBy)
	var cart domaincommerce.Cart
	var err error
	if strings.TrimSpace(in.Intent) != "" {
		cart, err = h.deps.Cart.GetCheckoutCart(ctx, s.UserID, strings.TrimSpace(in.Intent))
	} else {
		cart, err = h.deps.Cart.GetOrCreate(ctx, s.UserID, "")
	}
	if err != nil {
		mapServiceError(w, err, "Checkout cart could not be loaded.")
		return
	}
	quote, err := h.deps.Orders.Quote(ctx, s.UserID, cart.ID, strings.TrimSpace(in.CouponCode), pin)
	if pin != "" {
		observability.Observe(observability.MobileQuote, err)
	}
	if err != nil {
		mapServiceError(w, err, "Checkout quote could not be calculated.")
		return
	}
	if !in.IncludeItems {
		writeJSON(w, http.StatusOK, map[string]any{"data": quote})
		return
	}
	// Match the display rows to the variant, quantity and price snapshot
	// used to compute the quote.
	variantItems := slices.Clone(cart.Items)
	slices.SortFunc(variantItems, func(a, b domaincommerce.CartItem) int {
		return cmp.Compare(a.VariantID, b.VariantID)
	})
	var itemsKey strings.Builder
	for i, item := range variantItems {
		if i > 0 {
			itemsKey.WriteByte(',')
		}
		fmt.Fprintf(&itemsKey, "%d:%d:%d", item.VariantID, item.Quantity, item.UnitPriceCents)
	}
	if quote.CartItemsKey != "" && quote.CartItemsKey != itemsKey.String() {
		mapServiceError(w, ports.ErrQuoteChanged, "Your bag changed. Review the updated items before paying.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": struct {
		domaincommerce.CheckoutQuote
		Items []domaincommerce.CartItem `json:"items"`
	}{CheckoutQuote: quote, Items: cart.Items}})
}

func (h *Handler) checkoutCreateIntent(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Cart == nil {
		writeError(w, http.StatusServiceUnavailable, "CHECKOUT_UNAVAILABLE", "Cart service unavailable.")
		return
	}
	var in struct {
		VariantID      int64  `json:"variant_id"`
		Quantity       int64  `json:"quantity"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(strings.TrimSpace(in.IdempotencyKey)) < 16 {
		in.IdempotencyKey = fmt.Sprintf("intent-%d-%d", s.UserID, time.Now().UnixNano())
	}
	intent, err := h.deps.Cart.CreateCheckoutIntent(r.Context(), s.UserID, in.VariantID, in.Quantity, in.IdempotencyKey)
	if err != nil {
		mapServiceError(w, err, "Buy Now checkout could not be prepared.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": intent})
}

func (h *Handler) checkoutPlace(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Cart == nil || h.deps.Orders == nil {
		writeError(w, http.StatusServiceUnavailable, "CHECKOUT_UNAVAILABLE", "Order service unavailable.")
		return
	}
	var in struct {
		CartID           int64                       `json:"cart_id"`
		IntentID         string                      `json:"checkout_intent_id"`
		IdempotencyKey   string                      `json:"idempotency_key"`
		CouponCode       string                      `json:"coupon_code"`
		UseStoreCredit   bool                        `json:"use_store_credit"`
		ExpectedCredit   *int64                      `json:"expected_credit_cents"`
		ExpectedItems    string                      `json:"expected_cart_items_key"`
		ExpectedPolicy   *int64                      `json:"expected_policy_revision"`
		ExpectedTotal    *int64                      `json:"expected_total_cents"`
		ExpectedShipping *int64                      `json:"expected_shipping_cents"`
		ExpeditedMakers  string                      `json:"expedited_makers"`
		DeliverySpeed    string                      `json:"delivery_speed"`
		DeliveryPlan     string                      `json:"expected_delivery_plan_key"`
		DeliveryBy       string                      `json:"delivery_by"`
		NoPayment        bool                        `json:"no_payment"`
		Address          domaincommerce.AddressInput `json:"address"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.NoPayment && !h.deps.NoPaymentDemo {
		writeError(w, http.StatusForbidden, "NO_PAYMENT_DISABLED", "Demo no-payment checkout is disabled.")
		return
	}
	if (in.DeliverySpeed != "" && in.DeliverySpeed != "standard" && in.DeliverySpeed != "faster") || (in.DeliveryPlan != "" && len(in.DeliveryPlan) != 64) {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_OPTION_INVALID", "Choose an available delivery option.")
		return
	}
	if !domaincommerce.ValidDeliveryBy(in.DeliveryBy) || (in.DeliveryBy != "" && in.DeliverySpeed == "faster") {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_DATE_INVALID", "Choose a valid delivery date or clear it to see regular options.")
		return
	}
	ctx := domaincommerce.WithDeliverySelection(r.Context(), in.DeliverySpeed, in.DeliveryPlan)
	ctx = domaincommerce.WithExpeditedMakers(ctx, in.ExpeditedMakers)
	ctx = domaincommerce.WithDeliveryBy(ctx, in.DeliveryBy)
	ctx = domaincommerce.WithStoreCredit(ctx, in.UseStoreCredit)
	if in.UseStoreCredit {
		if in.ExpectedCredit == nil {
			writeError(w, http.StatusConflict, "QUOTE_CHANGED", "Confirm your store-credit allocation before placing order.")
			return
		}
		ctx = domaincommerce.WithExpectedCredit(ctx, *in.ExpectedCredit)
	}
	if strings.TrimSpace(in.IntentID) != "" {
		intent, err := h.deps.Cart.CheckoutIntent(ctx, s.UserID, strings.TrimSpace(in.IntentID))
		if err != nil || (in.CartID > 0 && in.CartID != intent.CartID) {
			writeError(w, http.StatusNotFound, "CHECKOUT_UNAVAILABLE", "This checkout session expired.")
			return
		}
		in.CartID = intent.CartID
	}
	if in.CartID <= 0 {
		if cart, err := h.deps.Cart.GetOrCreate(ctx, s.UserID, ""); err == nil {
			in.CartID = cart.ID
		}
	}
	if key := strings.TrimSpace(r.Header.Get("Idempotency-Key")); key != "" {
		in.IdempotencyKey = key
	}
	if len(strings.TrimSpace(in.IdempotencyKey)) < 16 {
		in.IdempotencyKey = fmt.Sprintf("mobile-order-%d-%d", s.UserID, time.Now().UnixNano())
	}
	if in.ExpectedTotal != nil && in.ExpectedPolicy == nil {
		if rev, ok := storefront.Current(ctx); ok && rev.ID > 0 {
			missing := int64(-1)
			in.ExpectedPolicy = &missing
		}
	}
	if in.ExpectedItems != "" {
		ctx = domaincommerce.WithExpectedCartItems(ctx, in.ExpectedItems)
	}
	if in.ExpectedPolicy != nil {
		ctx = storefront.WithExpectedPolicy(ctx, *in.ExpectedPolicy)
	}
	if in.ExpectedShipping != nil {
		ctx = domaincommerce.WithExpectedShipping(ctx, *in.ExpectedShipping)
	}
	var order domaincommerce.Order
	var err error
	if in.ExpectedTotal != nil {
		order, err = h.deps.Orders.CreateQuoted(ctx, s.UserID, in.CartID, in.IdempotencyKey, in.Address, in.CouponCode, *in.ExpectedTotal)
	} else {
		order, err = h.deps.Orders.CreateWithCoupon(ctx, s.UserID, in.CartID, in.IdempotencyKey, in.Address, in.CouponCode)
	}
	if err != nil {
		if errors.Is(err, applicationcommerce.ErrInvalidAddress) || errors.Is(err, applicationcommerce.ErrInvalidPhone) {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_ADDRESS", err.Error())
			return
		}
		mapServiceError(w, err, "Order could not be placed.")
		return
	}

	var paymentIntent *domaincommerce.PaymentIntent
	if !in.NoPayment && order.TotalCents > 0 && h.deps.PaymentOrders != nil {
		if pi, piErr := h.deps.PaymentOrders.Create(ctx, s.UserID, order.OrderNumber); piErr == nil {
			paymentIntent = &pi
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"order":            order,
			"payment_intent":   paymentIntent,
			"payment_mode":     h.deps.PaymentMode,
			"razorpay_key_id":  h.deps.RazorpayKeyID,
			"local_dev_helper": !strings.EqualFold(h.deps.Environment, "production") && strings.EqualFold(h.deps.PaymentMode, "local"),
		},
	})
}

func (h *Handler) checkoutPaymentVerify(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.CheckoutPay == nil {
		writeError(w, http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Payment verification unavailable.")
		return
	}
	var in struct {
		OrderNumber string `json:"order_number"`
		OrderID     string `json:"razorpay_order_id"`
		PaymentID   string `json:"razorpay_payment_id"`
		Signature   string `json:"razorpay_signature"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	err := h.deps.CheckoutPay.Verify(r.Context(), s.UserID, in.OrderNumber, ports.PaymentVerification{
		ProviderOrderID:   in.OrderID,
		ProviderPaymentID: in.PaymentID,
		Signature:         in.Signature,
	})
	if err != nil {
		if errors.Is(err, applicationpayment.ErrCheckoutPaymentUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "PAYMENT_VERIFICATION_UNAVAILABLE", "Payment verification is unavailable.")
			return
		}
		writeError(w, http.StatusBadRequest, "PAYMENT_VERIFICATION_FAILED", "Payment verification failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "verified"}})
}

func (h *Handler) checkoutLocalPaymentComplete(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if strings.EqualFold(h.deps.Environment, "production") || (!strings.EqualFold(h.deps.PaymentMode, "local") && !h.deps.LocalMode) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Local payment simulation is disabled.")
		return
	}
	if h.deps.Pool == nil || h.deps.PaymentRepo == nil {
		writeError(w, http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Payment storage unavailable.")
		return
	}
	var in struct {
		OrderNumber string `json:"order_number"`
		Action      string `json:"action"` // capture | fail | pending
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Action == "" {
		in.Action = "capture"
	}
	if in.Action != "capture" && in.Action != "fail" && in.Action != "pending" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Action must be capture, fail, or pending.")
		return
	}
	var orderID, amount int64
	var providerOrderID, currency string
	err := h.deps.Pool.QueryRow(r.Context(), `
		SELECT o.id, COALESCE(pa.provider_order_id,''), COALESCE(pa.amount_cents, o.total_cents), COALESCE(pa.currency, o.currency, 'INR')
		FROM orders o LEFT JOIN payment_attempts pa ON pa.order_id=o.id
		WHERE o.order_number=$1 AND o.user_id=$2
		ORDER BY pa.id DESC NULLS LAST LIMIT 1`, in.OrderNumber, s.UserID).Scan(&orderID, &providerOrderID, &amount, &currency)
	if err != nil {
		writeError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "Order not found for payment.")
		return
	}
	if providerOrderID == "" {
		providerOrderID = "local_order_" + in.OrderNumber
		_, _ = h.deps.Pool.Exec(r.Context(), `
			INSERT INTO payment_attempts(order_id, provider, provider_order_id, status, amount_cents, currency)
			VALUES ($1, 'local', $2, 'pending', $3, $4) ON CONFLICT DO NOTHING`, orderID, providerOrderID, amount, currency)
	}
	eventType, status := "payment.pending", "pending"
	if in.Action == "capture" {
		eventType, status = "payment.captured", "captured"
	} else if in.Action == "fail" {
		eventType, status = "payment.failed", "failed"
	}
	eventID := fmt.Sprintf("mobile_local_evt_%s_%s_%d", in.OrderNumber, in.Action, time.Now().UnixNano())
	paymentID := localpayment.PaymentID(in.OrderNumber)
	body, err := localpayment.WebhookPayload(eventID, eventType, providerOrderID, paymentID, status, amount, currency)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PAYMENT_ERROR", err.Error())
		return
	}
	var processed bool
	if h.deps.PaymentService != nil && h.deps.LocalGateway != nil {
		processed, err = h.deps.PaymentService.HandleWebhook(r.Context(), body, h.deps.LocalGateway.Sign(string(body)))
	}
	if err != nil || !processed {
		processed, err = h.deps.PaymentRepo.ProcessWebhook(r.Context(), ports.PaymentWebhook{
			EventID:           eventID,
			EventType:         eventType,
			ProviderOrderID:   providerOrderID,
			ProviderPaymentID: paymentID,
			Status:            status,
			AmountCents:       amount,
			Currency:          currency,
		}, body)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "PAYMENT_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"order_number": in.OrderNumber, "action": in.Action, "status": status, "processed": processed}})
}

// ---------- CUSTOMER ACCOUNT, ORDERS, REVIEWS, SUPPORT ----------

func (h *Handler) serveCustomer(w http.ResponseWriter, r *http.Request, path string) {
	s, _, ok := h.requireRole(w, r, "customer")
	if !ok {
		return
	}
	switch {
	case path == "/customer/wishlist":
		h.customerWishlist(w, r, s)
	case strings.HasPrefix(path, "/customer/wishlist/"):
		h.customerWishlistDelete(w, r, s, strings.TrimPrefix(path, "/customer/wishlist/"))
	case path == "/customer/product-alerts":
		h.customerProductAlerts(w, r, s, "")
	case strings.HasPrefix(path, "/customer/product-alerts/"):
		h.customerProductAlerts(w, r, s, strings.TrimPrefix(path, "/customer/product-alerts/"))
	case path == "/customer/following":
		h.customerFollowing(w, r, s)
	case strings.HasPrefix(path, "/customer/following/"):
		h.customerFollowToggle(w, r, s, strings.TrimPrefix(path, "/customer/following/"))
	case path == "/customer/profile":
		h.customerProfile(w, r, s)
	case path == "/customer/profile/avatar":
		h.customerAvatar(w, r, s)
	case path == "/customer/addresses":
		h.customerAddresses(w, r, s)
	case strings.HasPrefix(path, "/customer/addresses/"):
		h.customerAddressItem(w, r, s, strings.TrimPrefix(path, "/customer/addresses/"))
	case path == "/customer/notification-preferences":
		h.customerNotificationPrefs(w, r, s)
	case strings.HasPrefix(path, "/customer/privacy"):
		h.customerPrivacy(w, r, s, strings.TrimPrefix(path, "/customer/privacy"))
	case path == "/customer/orders":
		h.customerOrdersList(w, r, s)
	case strings.HasPrefix(path, "/customer/orders/"):
		h.customerOrderRoute(w, r, s, strings.TrimPrefix(path, "/customer/orders/"))
	case path == "/customer/returns":
		h.customerReturns(w, r, s)
	case path == "/customer/payments":
		h.customerPayments(w, r, s)
	case path == "/customer/reviews":
		h.customerReviews(w, r, s)
	case strings.HasPrefix(path, "/customer/reviews/photo"):
		h.customerReviewPhotoStream(w, r)
	case path == "/customer/support":
		h.customerSupportListCreate(w, r, s)
	case strings.HasPrefix(path, "/customer/support/attachments/"):
		h.customerSupportAttachmentDownload(w, r, s, strings.TrimPrefix(path, "/customer/support/attachments/"))
	case strings.HasPrefix(path, "/customer/support/"):
		h.customerSupportDetailAction(w, r, s, strings.TrimPrefix(path, "/customer/support/"))
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Customer endpoint not found.")
	}
}

func (h *Handler) customerProductAlerts(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, rawID string) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "ALERTS_UNAVAILABLE", "Product alerts are unavailable.")
		return
	}
	if r.Method == http.MethodGet && rawID == "" {
		rows, err := h.deps.Pool.Query(r.Context(), `
			SELECT product_id, alert_kind, active, created_at, updated_at
			FROM customer_product_alerts WHERE user_id=$1 ORDER BY updated_at DESC`, s.UserID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "ALERTS_UNAVAILABLE", "Product alerts could not be loaded.")
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var productID int64
			var kind string
			var active bool
			var createdAt, updatedAt time.Time
			if err := rows.Scan(&productID, &kind, &active, &createdAt, &updatedAt); err == nil {
				items = append(items, map[string]any{"product_id": productID, "alert_kind": kind, "active": active, "created_at": createdAt, "updated_at": updatedAt})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": items})
		return
	}
	if rawID == "" && (r.Method == http.MethodPost || r.Method == http.MethodPut) {
		var in struct {
			ProductID int64  `json:"product_id"`
			Kind      string `json:"alert_kind"`
		}
		if !decodeJSON(w, r, &in) || in.ProductID <= 0 {
			writeError(w, http.StatusUnprocessableEntity, "ALERT_INVALID", "Choose a valid product.")
			return
		}
		if strings.TrimSpace(in.Kind) == "" {
			in.Kind = "stock"
		}
		if in.Kind != "stock" {
			writeError(w, http.StatusUnprocessableEntity, "ALERT_INVALID", "Only stock alerts are currently supported.")
			return
		}
		_, err := h.deps.Pool.Exec(r.Context(), `
			INSERT INTO customer_product_alerts(user_id, product_id, alert_kind, active, updated_at)
			SELECT $1, id, $3, true, now() FROM products WHERE id=$2 AND status='approved'
			ON CONFLICT(user_id, product_id, alert_kind) DO UPDATE SET active=true, updated_at=now()`, s.UserID, in.ProductID, in.Kind)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "ALERT_SAVE_FAILED", "The stock alert could not be saved.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"product_id": in.ProductID, "alert_kind": in.Kind, "active": true}})
		return
	}
	if rawID != "" && r.Method == http.MethodDelete {
		productID, ok := parsePositiveID(rawID)
		if !ok {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Product alert not found.")
			return
		}
		if _, err := h.deps.Pool.Exec(r.Context(), `DELETE FROM customer_product_alerts WHERE user_id=$1 AND product_id=$2 AND alert_kind='stock'`, s.UserID, productID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "ALERT_DELETE_FAILED", "The stock alert could not be removed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"product_id": productID, "active": false}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Use GET, POST, PUT or DELETE.")
}

func (h *Handler) customerWishlist(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Cart == nil {
		writeError(w, http.StatusServiceUnavailable, "WISHLIST_UNAVAILABLE", "Wishlist unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.deps.Cart.ListWishlist(r.Context(), s.UserID)
		if err != nil {
			mapServiceError(w, err, "Wishlist could not be loaded.")
			return
		}
		if items == nil {
			items = []domaincommerce.WishlistItem{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": items})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			ProductID int64 `json:"product_id"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Cart.AddWishlist(r.Context(), s.UserID, in.ProductID); err != nil {
			mapServiceError(w, err, "Item could not be saved.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST is required.")
}

func (h *Handler) customerWishlistDelete(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, rawID string) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "DELETE is required.")
		return
	}
	productID, ok := parsePositiveID(rawID)
	if !ok || h.deps.Cart == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found.")
		return
	}
	if err := h.deps.Cart.RemoveWishlist(r.Context(), s.UserID, productID); err != nil {
		mapServiceError(w, err, "Item could not be removed from wishlist.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "removed"}})
}

func (h *Handler) customerFollowing(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET is required.")
		return
	}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT s.id, s.display_name, COALESCE(s.public_location,''), COALESCE(s.public_portrait,''),
		       COUNT(p.id) FILTER (WHERE p.status='approved')
		FROM seller_follows sf
		JOIN sellers s ON s.id=sf.seller_id
		LEFT JOIN products p ON p.seller_id=s.id AND p.status='approved'
		WHERE sf.user_id=$1 AND s.status='active'
		GROUP BY s.id, s.display_name, s.public_location, s.public_portrait, sf.created_at
		ORDER BY sf.created_at DESC`, s.UserID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "FOLLOWING_UNAVAILABLE", "Followed makers could not be loaded.")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, count int64
		var name, loc, portrait string
		if rows.Scan(&id, &name, &loc, &portrait, &count) == nil {
			items = append(items, map[string]any{"id": id, "name": name, "location": loc, "portrait_url": portrait, "product_count": count})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) customerFollowToggle(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, rawID string) {
	sellerID, ok := parsePositiveID(rawID)
	if !ok || h.deps.Pool == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Maker not found.")
		return
	}
	switch r.Method {
	case http.MethodPost:
		if _, err := h.deps.Pool.Exec(r.Context(), `INSERT INTO seller_follows(user_id, seller_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, s.UserID, sellerID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "FOLLOW_FAILED", "Could not follow maker.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]bool{"following": true}})
	case http.MethodDelete:
		if _, err := h.deps.Pool.Exec(r.Context(), `DELETE FROM seller_follows WHERE user_id=$1 AND seller_id=$2`, s.UserID, sellerID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNFOLLOW_FAILED", "Could not unfollow maker.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]bool{"following": false}})
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST or DELETE is required.")
	}
}

func (h *Handler) customerProfile(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "PROFILE_UNAVAILABLE", "Profile unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		var email, phone, name, username, language string
		var emailVerified, phoneVerified, hasAvatar, hasPassword bool
		err := h.deps.Pool.QueryRow(r.Context(), `
			SELECT email, COALESCE(phone,''), display_name, COALESCE(username,''), COALESCE(preferred_language,'en'),
			       email_verified_at IS NOT NULL, phone_verified_at IS NOT NULL,
			       EXISTS(SELECT 1 FROM user_avatars WHERE user_id=$1),
			       EXISTS(SELECT 1 FROM credentials WHERE user_id=$1)
		FROM users WHERE id=$1 AND status='active'`, s.UserID).Scan(&email, &phone, &name, &username, &language, &emailVerified, &phoneVerified, &hasAvatar, &hasPassword)
		if err != nil {
			writeError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", "Profile not found.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"user_id": s.UserID, "email": email, "phone": phone, "display_name": name,
				"username": username, "language": language, "email_verified": emailVerified, "phone_verified": phoneVerified, "has_avatar": hasAvatar, "has_password": hasPassword,
			},
		})
		return
	}
	if r.Method == http.MethodPatch {
		var in struct {
			DisplayName string `json:"display_name"`
			Phone       string `json:"phone"`
			Language    string `json:"language"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		name := strings.TrimSpace(in.DisplayName)
		phone := strings.TrimSpace(in.Phone)
		language := strings.TrimSpace(strings.ToLower(in.Language))
		if language == "" {
			language = "en"
		}
		if len([]rune(name)) < 2 || len([]rune(name)) > 100 || !validOptionalPhone(phone) || (language != "en" && language != "hi" && language != "te") {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Display name must be between 2 and 100 characters, and phone must be empty or 7 to 15 digits.")
			return
		}
		if _, err := h.deps.Pool.Exec(r.Context(), `
			UPDATE users SET display_name=$1, phone=$2, preferred_language=$4,
			                 phone_verified_at=CASE WHEN phone IS DISTINCT FROM $2 THEN NULL ELSE phone_verified_at END,
			                 updated_at=NOW()
			WHERE id=$3 AND status='active'`, name, phone, s.UserID, language); err != nil {
			writeError(w, http.StatusServiceUnavailable, "PROFILE_UPDATE_FAILED", "Profile could not be saved.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or PATCH is required.")
}

func (h *Handler) customerAvatar(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Avatar service unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		var key string
		if err := h.deps.Pool.QueryRow(r.Context(), `SELECT object_key FROM user_avatars WHERE user_id=$1`, s.UserID).Scan(&key); err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reader, ok := h.deps.Storage.(ports.ObjectStorageContentReader)
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		body, info, err := reader.OpenObject(r.Context(), key)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer body.Close()
		if info.ByteSize <= 0 || info.ByteSize > maxAvatarBytes || (info.ContentType != "" && info.ContentType != "image/jpeg") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, no-store")
		_, _ = io.Copy(w, io.LimitReader(body, info.ByteSize))
	case http.MethodPost:
		writer, ok := h.deps.Storage.(ports.ObjectStorageWriter)
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Photo storage unavailable.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+(1<<20))
		if err := r.ParseMultipartForm(maxAvatarBytes + (1 << 20)); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Upload an image under 5 MiB.")
			return
		}
		file, _, err := r.FormFile("photo")
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "FILE_REQUIRED", "Select a photo to upload.")
			return
		}
		defer file.Close()
		raw, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "FILE_INVALID", "Could not read photo.")
			return
		}
		normalized, err := normalizeJPEGImage(raw, 512, maxAvatarBytes)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "IMAGE_INVALID", err.Error())
			return
		}
		token := make([]byte, 16)
		_, _ = rand.Read(token)
		key := fmt.Sprintf("avatars/%d/%s", s.UserID, hex.EncodeToString(token))
		_, _ = h.deps.Pool.Exec(r.Context(), `INSERT INTO avatar_cleanup(object_key) VALUES($1)`, key)
		if err := writer.PutObject(r.Context(), key, "image/jpeg", int64(len(normalized)), bytes.NewReader(normalized)); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UPLOAD_FAILED", "Avatar upload failed.")
			return
		}
		err = postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO user_avatars(user_id,object_key) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET object_key=EXCLUDED.object_key,updated_at=NOW()`, s.UserID, key); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM avatar_cleanup WHERE object_key=$1`, key)
			return err
		})
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SAVE_FAILED", "Avatar could not be linked.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "uploaded"}})
	case http.MethodDelete:
		if _, err := h.deps.Pool.Exec(r.Context(), `DELETE FROM user_avatars WHERE user_id=$1`, s.UserID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "DELETE_FAILED", "Avatar could not be removed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "removed"}})
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET, POST, or DELETE required.")
	}
}

func (h *Handler) customerAddresses(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "ADDRESS_UNAVAILABLE", "Addresses unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		rows, err := h.deps.Pool.Query(r.Context(), `SELECT id, recipient_name, COALESCE(phone,''), line1, line2, city, state, postal_code, country_code FROM addresses WHERE user_id=$1 ORDER BY id DESC`, s.UserID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "ADDRESS_UNAVAILABLE", "Addresses could not be loaded.")
			return
		}
		defer rows.Close()
		list := []map[string]any{}
		for rows.Next() {
			var id int64
			var name, phone, l1, l2, city, state, pin, cc string
			if rows.Scan(&id, &name, &phone, &l1, &l2, &city, &state, &pin, &cc) == nil {
				list = append(list, map[string]any{
					"id": id, "recipient_name": name, "phone": phone, "line1": l1, "line2": l2,
					"city": city, "state": state, "postal_code": pin, "country_code": cc,
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": list})
		return
	}
	if r.Method == http.MethodPost {
		var in domaincommerce.AddressInput
		if !decodeJSON(w, r, &in) {
			return
		}
		norm, err := applicationcommerce.NormalizeAddressInput(in)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_ADDRESS", err.Error())
			return
		}
		if norm.CountryCode == "" {
			norm.CountryCode = "IN"
		}
		var newID int64
		if err := h.deps.Pool.QueryRow(r.Context(), `
			INSERT INTO addresses(user_id, recipient_name, phone, line1, line2, city, state, postal_code, country_code)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
			s.UserID, norm.RecipientName, norm.Phone, norm.Line1, norm.Line2, norm.City, norm.State, norm.PostalCode, norm.CountryCode).Scan(&newID); err != nil {
			writeError(w, http.StatusServiceUnavailable, "ADDRESS_SAVE_FAILED", "Address could not be saved.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": newID}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST is required.")
}

func (h *Handler) customerAddressItem(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, rawID string) {
	id, ok := parsePositiveID(rawID)
	if !ok || h.deps.Pool == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Address not found.")
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var in domaincommerce.AddressInput
		if !decodeJSON(w, r, &in) {
			return
		}
		norm, err := applicationcommerce.NormalizeAddressInput(in)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_ADDRESS", err.Error())
			return
		}
		if norm.CountryCode == "" {
			norm.CountryCode = "IN"
		}
		tag, err := h.deps.Pool.Exec(r.Context(), `
			UPDATE addresses SET recipient_name=$1, phone=$2, line1=$3, line2=$4, city=$5, state=$6, postal_code=$7, country_code=$8, updated_at=NOW()
			WHERE id=$9 AND user_id=$10`,
			norm.RecipientName, norm.Phone, norm.Line1, norm.Line2, norm.City, norm.State, norm.PostalCode, norm.CountryCode, id, s.UserID)
		if err != nil || tag.RowsAffected() == 0 {
			writeError(w, http.StatusNotFound, "ADDRESS_NOT_FOUND", "Address not found.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
	case http.MethodDelete:
		tag, err := h.deps.Pool.Exec(r.Context(), `DELETE FROM addresses WHERE id=$1 AND user_id=$2`, id, s.UserID)
		if err != nil || tag.RowsAffected() == 0 {
			writeError(w, http.StatusNotFound, "ADDRESS_NOT_FOUND", "Address not found.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "deleted"}})
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "PATCH or DELETE is required.")
	}
}

func (h *Handler) customerNotificationPrefs(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "PREFS_UNAVAILABLE", "Preferences unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		orderUpdates, makerMessages, makerStories := true, true, false
		_ = h.deps.Pool.QueryRow(r.Context(), `SELECT order_updates, maker_messages, maker_stories FROM notification_preferences WHERE user_id=$1`, s.UserID).Scan(&orderUpdates, &makerMessages, &makerStories)
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]bool{
			"order_updates": orderUpdates, "maker_messages": makerMessages, "maker_stories": makerStories,
		}})
		return
	}
	if r.Method == http.MethodPut || r.Method == http.MethodPost {
		var in struct {
			OrderUpdates  bool `json:"order_updates"`
			MakerMessages bool `json:"maker_messages"`
			MakerStories  bool `json:"maker_stories"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if _, err := h.deps.Pool.Exec(r.Context(), `
			INSERT INTO notification_preferences(user_id, order_updates, maker_messages, maker_stories, updated_at)
			VALUES ($1,$2,$3,$4,NOW())
			ON CONFLICT(user_id) DO UPDATE SET order_updates=EXCLUDED.order_updates, maker_messages=EXCLUDED.maker_messages, maker_stories=EXCLUDED.maker_stories, updated_at=NOW()`,
			s.UserID, in.OrderUpdates, in.MakerMessages, in.MakerStories); err != nil {
			writeError(w, http.StatusServiceUnavailable, "SAVE_FAILED", "Preferences could not be saved.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or PUT is required.")
}

func (h *Handler) customerPrivacy(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if h.deps.Privacy == nil {
		writeError(w, http.StatusServiceUnavailable, "PRIVACY_UNAVAILABLE", "Privacy center unavailable.")
		return
	}
	switch {
	case sub == "" && r.Method == http.MethodGet:
		center, err := h.deps.Privacy.Center(r.Context(), s.UserID)
		if err != nil {
			mapServiceError(w, err, "Privacy center unavailable.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": center})
	case sub == "/consent" && r.Method == http.MethodPost:
		var in struct {
			Purpose string `json:"purpose"`
			Granted bool   `json:"granted"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Privacy.SetConsent(r.Context(), s.UserID, in.Purpose, in.Granted); err != nil {
			mapServiceError(w, err, "Consent update failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
	case sub == "/marketing" && r.Method == http.MethodPost:
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Privacy.SetMarketing(r.Context(), s.UserID, in.Enabled); err != nil {
			mapServiceError(w, err, "Marketing preference update failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
	case sub == "/requests" && r.Method == http.MethodPost:
		var in struct {
			Type    string `json:"request_type"`
			Details string `json:"details"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		req, err := h.deps.Privacy.Request(r.Context(), s.UserID, in.Type, in.Details)
		if err != nil {
			mapServiceError(w, err, "Privacy request could not be created.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": req})
	case sub == "/delete" && r.Method == http.MethodPost:
		var in struct {
			RequestID int64 `json:"request_id"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Privacy.ExecuteDeletion(r.Context(), s.UserID, in.RequestID); err != nil {
			mapServiceError(w, err, "Account deletion could not run.")
			return
		}
		if h.deps.Sessions != nil {
			_ = h.deps.Sessions.RevokeAll(r.Context(), s.UserID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "deleted"}})
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Privacy endpoint not found.")
	}
}

type mobileCustomerOrderSummary struct {
	domaincommerce.Order
	PaymentStatus   string `json:"payment_status,omitempty"`
	CanPay          bool   `json:"can_pay,omitempty"`
	ItemCount       int    `json:"item_count,omitempty"`
	TotalQuantity   int    `json:"total_quantity,omitempty"`
	FirstItemName   string `json:"first_item_name,omitempty"`
	FirstItemImage  string `json:"first_item_image,omitempty"`
	FirstItemSeller string `json:"first_item_seller,omitempty"`
}

func (h *Handler) customerOrdersList(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Orders == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET is required.")
		return
	}
	orders, err := h.deps.Orders.List(r.Context(), s.UserID, 100)
	if err != nil {
		mapServiceError(w, err, "Orders could not be loaded.")
		return
	}
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusFilter != "" && statusFilter != "all" {
		filtered := make([]domaincommerce.Order, 0, len(orders))
		for _, o := range orders {
			switch statusFilter {
			case "active":
				if o.Status != "delivered" && o.Status != "cancelled" && o.Status != "payment_failed" && o.Status != "refunded" {
					filtered = append(filtered, o)
				}
			case "failed_refunded", "issues":
				if o.Status == "payment_failed" || o.Status == "refunded" || o.Status == "cancelled" {
					filtered = append(filtered, o)
				}
			case "delivered", "cancelled", "payment_failed", "refunded":
				if o.Status == statusFilter {
					filtered = append(filtered, o)
				}
			default:
				filtered = append(filtered, o)
			}
		}
		orders = filtered
	}
	enriched := make([]mobileCustomerOrderSummary, 0, len(orders))
	byID := make(map[int64]*mobileCustomerOrderSummary, len(orders))
	ids := make([]int64, 0, len(orders))
	for _, o := range orders {
		enriched = append(enriched, mobileCustomerOrderSummary{Order: o})
		byID[o.ID] = &enriched[len(enriched)-1]
		ids = append(ids, o.ID)
	}
	if h.deps.Pool != nil && len(ids) > 0 {
		rows, err := h.deps.Pool.Query(r.Context(), `
			SELECT o.id,
			       COALESCE(CASE WHEN pa.status='pending' AND lp.status='failed' THEN 'failed' ELSE pa.status END, ''),
			       COALESCE(o.status IN ('pending_payment','payment_failed') AND COALESCE(pa.status,'') NOT IN ('captured','refunded'), false),
			       COALESCE(it.item_count, 0),
			       COALESCE(it.total_qty, 0),
			       COALESCE(it.first_name, ''),
			       COALESCE(it.first_image, ''),
			       COALESCE(it.first_seller, '')
			FROM orders o
			LEFT JOIN LATERAL (SELECT id, status FROM payment_attempts WHERE order_id = o.id ORDER BY id DESC LIMIT 1) pa ON TRUE
			LEFT JOIN LATERAL (SELECT status FROM provider_payment_attempts WHERE payment_attempt_id = pa.id ORDER BY (status='pending') DESC, updated_at DESC, provider_payment_id DESC LIMIT 1) lp ON TRUE
			LEFT JOIN LATERAL (
				SELECT COUNT(*)::int AS item_count,
				       COALESCE(SUM(oi.quantity), 0)::int AS total_qty,
				       (SELECT opd.name FROM order_product_display opd WHERE opd.order_id = o.id ORDER BY opd.id ASC LIMIT 1) AS first_name,
				       (SELECT opd.image FROM order_product_display opd WHERE opd.order_id = o.id ORDER BY opd.id ASC LIMIT 1) AS first_image,
				       (SELECT COALESCE(s.display_name, '') FROM order_items oi2 LEFT JOIN sellers s ON s.id = oi2.seller_id WHERE oi2.order_id = o.id ORDER BY oi2.id ASC LIMIT 1) AS first_seller
				FROM order_items oi WHERE oi.order_id = o.id
			) it ON TRUE
			WHERE o.id = ANY($1::bigint[]) AND o.user_id = $2`, ids, s.UserID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var orderID int64
				var paymentStatus, firstName, firstImage, firstSeller string
				var canPay bool
				var itemCount, totalQty int
				if scanErr := rows.Scan(&orderID, &paymentStatus, &canPay, &itemCount, &totalQty, &firstName, &firstImage, &firstSeller); scanErr == nil {
					if target := byID[orderID]; target != nil {
						target.PaymentStatus = paymentStatus
						target.CanPay = canPay
						target.ItemCount = itemCount
						target.TotalQuantity = totalQty
						target.FirstItemName = firstName
						target.FirstItemImage = firstImage
						target.FirstItemSeller = firstSeller
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": enriched})
}

func (h *Handler) customerOrderRoute(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Order number required.")
		return
	}
	number, err := url.PathUnescape(parts[0])
	if err != nil || number == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Order not found.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		if h.deps.Orders == nil {
			writeError(w, http.StatusServiceUnavailable, "ORDERS_UNAVAILABLE", "Order service unavailable.")
			return
		}
		detail, err := h.deps.Orders.Get(ports.WithOrderWorkspaceMetadata(r.Context()), s.UserID, number)
		if err != nil {
			mapServiceError(w, err, "Order could not be loaded.")
			return
		}
		var workspace map[string]any
		if h.deps.Marketplace != nil {
			if summary, mv, reqs, mErr := h.deps.Marketplace.OrderWorkspace(r.Context(), s.UserID, number, ports.RequestQuery{}); mErr == nil {
				workspace = map[string]any{
					"summary":  summary,
					"view":     mv,
					"requests": reqs,
				}
			}
		}
		var ret *domaincommerce.ReturnRequest
		if h.deps.Returns != nil {
			if rr, rErr := h.deps.Returns.Get(r.Context(), s.UserID, number); rErr == nil {
				ret = &rr
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"detail":    detail,
				"workspace": workspace,
				"return":    ret,
			},
		})
		return
	}
	if len(parts) == 2 && parts[1] == "refresh" && r.Method == http.MethodPost {
		if h.deps.PaymentOrders == nil {
			writeError(w, http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Payment refresh unavailable.")
			return
		}
		if err := h.deps.PaymentOrders.Refresh(r.Context(), s.UserID, number); err != nil {
			mapServiceError(w, err, "Payment status could not be refreshed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "refreshed"}})
		return
	}
	if len(parts) == 2 && parts[1] == "cancel" && r.Method == http.MethodPost {
		if h.deps.Orders == nil {
			writeError(w, http.StatusServiceUnavailable, "ORDERS_UNAVAILABLE", "Orders unavailable.")
			return
		}
		if err := h.deps.Orders.Cancel(r.Context(), s.UserID, number); err != nil {
			mapServiceError(w, err, "Order could not be cancelled.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "cancelled"}})
		return
	}
	if len(parts) == 2 && parts[1] == "fulfillment-action" && r.Method == http.MethodPost {
		if h.deps.Marketplace == nil {
			writeError(w, http.StatusServiceUnavailable, "FULFILLMENT_UNAVAILABLE", "Fulfillment unavailable.")
			return
		}
		var cmd ports.MarketplaceCommand
		if !decodeJSON(w, r, &cmd) {
			return
		}
		cmd.Number = number
		if strings.TrimSpace(cmd.Key) == "" {
			buf := make([]byte, 16)
			_, _ = rand.Read(buf)
			cmd.Key = hex.EncodeToString(buf)
		}
		if err := h.deps.Marketplace.Act(r.Context(), s.UserID, cmd); err != nil {
			mapServiceError(w, err, "Fulfillment action could not be completed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	if len(parts) == 4 && parts[1] == "invoices" && parts[3] == "pdf" && r.Method == http.MethodGet {
		id, ok := parsePositiveID(parts[2])
		if !ok || h.deps.Marketplace == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found.")
			return
		}
		mv, err := h.deps.Marketplace.View(r.Context(), s.UserID, number)
		if err != nil {
			mapServiceError(w, err, "Order invoices unavailable.")
			return
		}
		var all []ports.MarketplaceInvoice
		all = append(all, mv.Invoices...)
		all = append(all, mv.CreditNotes...)
		for _, inv := range all {
			if inv.ID == id {
				pdfBytes := inv.PDF
				if len(pdfBytes) == 0 && h.deps.InvoiceRenderer != nil && len(inv.Snapshot) > 0 {
					var doc ports.InvoiceDocument
					if json.Unmarshal(inv.Snapshot, &doc) == nil {
						pdfBytes, _ = h.deps.InvoiceRenderer(doc)
					}
				}
				if len(pdfBytes) == 0 {
					writeError(w, http.StatusNotFound, "PDF_UNAVAILABLE", "Invoice PDF is not available.")
					return
				}
				w.Header().Set("Content-Type", "application/pdf")
				w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.pdf", inv.Number))
				_, _ = w.Write(pdfBytes)
				return
			}
		}
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found.")
		return
	}
	if len(parts) == 2 && parts[1] == "evidence" && r.Method == http.MethodPost {
		if h.deps.Marketplace == nil {
			writeError(w, http.StatusServiceUnavailable, "FULFILLMENT_UNAVAILABLE", "Claim service unavailable.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 200<<20+(1<<20))
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Evidence file too large.")
			return
		}
		defer r.MultipartForm.RemoveAll()
		claimID, _ := strconv.ParseInt(r.FormValue("claim_id"), 10, 64)
		file, fh, err := r.FormFile("file")
		if file != nil {
			_ = file.Close()
		}
		if err != nil || claimID <= 0 {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "claim_id and file are required.")
			return
		}
		if err := h.uploadPrivateMedia(r.Context(), fh, true, "private/claim-evidence/", func() error {
			return h.deps.Marketplace.AuthorizeClaimEvidence(r.Context(), s.UserID, claimID, true)
		}, func(key, name, kind string, size int64) error {
			return h.deps.Marketplace.SaveClaimEvidence(r.Context(), s.UserID, claimID, key, name, kind, size)
		}); err != nil {
			mapServiceError(w, err, "Claim evidence upload failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "uploaded"}})
		return
	}
	if len(parts) == 3 && parts[1] == "evidence" && r.Method == http.MethodGet {
		evID, ok := parsePositiveID(parts[2])
		if !ok || h.deps.Marketplace == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Evidence not found.")
			return
		}
		key, name, kind, err := h.deps.Marketplace.ClaimEvidenceObject(r.Context(), s.UserID, evID)
		h.servePrivateObject(w, r, key, name, kind, err)
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Order action not found.")
}

func (h *Handler) customerReturns(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method == http.MethodGet {
		v1 := []domaincommerce.ReturnRequest{}
		var v2 *ports.RequestPage
		if h.deps.Orders != nil {
			// Check user's orders + return_requests in DB
			if h.deps.Pool != nil {
				rows, err := h.deps.Pool.Query(r.Context(), `
					SELECT rr.id, o.order_number, o.user_id, o.total_cents, o.currency, rr.status, rr.reason, rr.created_at, rr.updated_at
					FROM return_requests rr JOIN orders o ON o.id=rr.order_id
					WHERE o.user_id=$1 ORDER BY rr.created_at DESC`, s.UserID)
				if err == nil {
					defer rows.Close()
					for rows.Next() {
						var rr domaincommerce.ReturnRequest
						if rows.Scan(&rr.ID, &rr.OrderNumber, &rr.UserID, &rr.AmountCents, &rr.Currency, &rr.Status, &rr.Reason, &rr.CreatedAt, &rr.UpdatedAt) == nil {
							v1 = append(v1, rr)
						}
					}
				}
			}
		}
		if h.deps.Marketplace != nil {
			if page, err := h.deps.Marketplace.CommerceReads().RequestsForActor(r.Context(), s.UserID, ports.RequestQuery{}); err == nil {
				v2 = &page
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"legacy_returns": v1, "claims_and_requests": v2}})
		return
	}
	if r.Method == http.MethodPost {
		if h.deps.Returns == nil {
			writeError(w, http.StatusServiceUnavailable, "RETURNS_UNAVAILABLE", "Returns unavailable.")
			return
		}
		var in struct {
			OrderNumber string `json:"order_number"`
			Reason      string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		req, err := h.deps.Returns.Create(r.Context(), s.UserID, in.OrderNumber, in.Reason)
		if err != nil {
			mapServiceError(w, err, "Return request could not be submitted.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": req})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST is required.")
}

func (h *Handler) customerPayments(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET is required.")
		return
	}
	payments := []map[string]any{}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT o.order_number, pa.provider, COALESCE(pa.provider_payment_id,''), pa.status, pa.amount_cents, pa.currency, COALESCE(pa.failure_code,''), pa.created_at
		FROM payment_attempts pa JOIN orders o ON o.id=pa.order_id
		WHERE o.user_id=$1 ORDER BY pa.created_at DESC LIMIT 50`, s.UserID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var num, prov, payID, status, curr, fail string
			var amt int64
			var created time.Time
			if rows.Scan(&num, &prov, &payID, &status, &amt, &curr, &fail, &created) == nil {
				payments = append(payments, map[string]any{
					"order_number": num, "provider": prov, "provider_payment_id": payID,
					"status": status, "amount_cents": amt, "currency": curr, "failure_code": fail,
					"created_at": created.UTC().Format(time.RFC3339),
				})
			}
		}
	}
	var availableCredit int64
	_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COALESCE(SUM(remaining_cents),0) FROM store_credit_grants WHERE user_id=$1 AND expires_at>NOW()`, s.UserID).Scan(&availableCredit)
	creditHistory := []map[string]any{}
	if cRows, cErr := h.deps.Pool.Query(r.Context(), `
		SELECT h.id, h.kind, h.amount_cents, COALESCE(o.order_number,''), h.created_at
		FROM store_credit_history h LEFT JOIN orders o ON o.id=h.order_id
		WHERE h.user_id=$1 ORDER BY h.created_at DESC LIMIT 50`, s.UserID); cErr == nil {
		defer cRows.Close()
		for cRows.Next() {
			var id, amt int64
			var kind, ordNum string
			var created time.Time
			if cRows.Scan(&id, &kind, &amt, &ordNum, &created) == nil {
				creditHistory = append(creditHistory, map[string]any{
					"id": id, "kind": kind, "amount_cents": amt, "order_number": ordNum, "created_at": created.UTC().Format(time.RFC3339),
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"payments":             payments,
			"store_credit_cents":   availableCredit,
			"store_credit_history": creditHistory,
		},
	})
}

func (h *Handler) customerReviews(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "REVIEWS_UNAVAILABLE", "Reviews unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		eligible := []map[string]any{}
		if rows, err := h.deps.Pool.Query(r.Context(), `
			SELECT DISTINCT o.id, o.order_number, p.id, p.name, p.slug, COALESCE(p.image_url,'')
			FROM orders o
			JOIN order_items oi ON oi.order_id=o.id
			JOIN product_variants pv ON pv.id=oi.variant_id
			JOIN products p ON p.id=pv.product_id
			JOIN seller_fulfillments sf ON sf.order_id=o.id AND sf.seller_id=p.seller_id AND sf.status='delivered'
			LEFT JOIN product_reviews pr ON pr.user_id=o.user_id AND pr.order_id=o.id AND pr.product_id=p.id
			WHERE o.user_id=$1 AND pr.id IS NULL
			ORDER BY o.id DESC, p.id LIMIT 40`, s.UserID); err == nil {
			defer rows.Close()
			for rows.Next() {
				var oid, pid int64
				var onum, pname, pslug, pimg string
				if rows.Scan(&oid, &onum, &pid, &pname, &pslug, &pimg) == nil {
					eligible = append(eligible, map[string]any{
						"order_id": oid, "order_number": onum, "product_id": pid,
						"product_name": pname, "product_slug": pslug, "image_url": pimg,
					})
				}
			}
		}
		submitted := []map[string]any{}
		if rows, err := h.deps.Pool.Query(r.Context(), `
			SELECT pr.id, pr.product_id, p.name, p.slug, pr.rating, pr.title, pr.body, pr.status, pr.created_at,
			       COALESCE((SELECT array_agg(rp.photo_url ORDER BY rp.id) FROM review_photos rp WHERE rp.review_id=pr.id), ARRAY[]::text[])
			FROM product_reviews pr JOIN products p ON p.id=pr.product_id
			WHERE pr.user_id=$1 ORDER BY pr.created_at DESC, pr.id DESC LIMIT 50`, s.UserID); err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, pid int64
				var rating int
				var pname, pslug, title, body, status string
				var created time.Time
				var photos []string
				if rows.Scan(&id, &pid, &pname, &pslug, &rating, &title, &body, &status, &created, &photos) == nil {
					if photos == nil {
						photos = []string{}
					}
					submitted = append(submitted, map[string]any{
						"id": id, "product_id": pid, "product_name": pname, "product_slug": pslug,
						"rating": rating, "title": title, "body": body, "status": status,
						"created_at": created.UTC().Format(time.RFC3339), "photos": photos,
					})
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"eligible": eligible, "submitted": submitted}})
		return
	}
	if r.Method == http.MethodPost {
		var orderID, productID int64
		var rating int
		var title, body string
		var uploadedKeys []string

		ct := r.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/form-data") {
			r.Body = http.MaxBytesReader(w, r.Body, 4*maxReviewPhotoBytes+(1<<20))
			if err := r.ParseMultipartForm(4*maxReviewPhotoBytes + (1 << 20)); err != nil {
				writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Review upload exceeded limit.")
				return
			}
			orderID, _ = strconv.ParseInt(r.FormValue("order_id"), 10, 64)
			productID, _ = strconv.ParseInt(r.FormValue("product_id"), 10, 64)
			rating, _ = strconv.Atoi(r.FormValue("rating"))
			title = strings.TrimSpace(r.FormValue("title"))
			body = strings.TrimSpace(r.FormValue("body"))
			if r.MultipartForm != nil && len(r.MultipartForm.File["photos"]) > 0 {
				writer, wOK := h.deps.Storage.(ports.ObjectStorageWriter)
				if !wOK {
					writeError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Review photo storage unavailable.")
					return
				}
				files := r.MultipartForm.File["photos"]
				if len(files) > 4 {
					files = files[:4]
				}
				for _, fh := range files {
					f, fErr := fh.Open()
					if fErr != nil {
						continue
					}
					raw, rErr := io.ReadAll(io.LimitReader(f, maxReviewPhotoBytes+1))
					_ = f.Close()
					if rErr != nil {
						continue
					}
					norm, nErr := normalizeJPEGImage(raw, 1200, maxReviewPhotoBytes)
					if nErr != nil {
						writeError(w, http.StatusUnprocessableEntity, "IMAGE_INVALID", nErr.Error())
						return
					}
					tok := make([]byte, 12)
					_, _ = rand.Read(tok)
					key := fmt.Sprintf("reviews/%d/%s.jpg", s.UserID, hex.EncodeToString(tok))
					if err := writer.PutObject(r.Context(), key, "image/jpeg", int64(len(norm)), bytes.NewReader(norm)); err != nil {
						writeError(w, http.StatusServiceUnavailable, "UPLOAD_FAILED", "Photo upload failed.")
						return
					}
					uploadedKeys = append(uploadedKeys, key)
				}
			}
		} else {
			var in struct {
				OrderID   int64  `json:"order_id"`
				ProductID int64  `json:"product_id"`
				Rating    int    `json:"rating"`
				Title     string `json:"title"`
				Body      string `json:"body"`
			}
			if !decodeJSON(w, r, &in) {
				return
			}
			orderID, productID, rating, title, body = in.OrderID, in.ProductID, in.Rating, strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
		}
		if productID <= 0 || rating < 1 || rating > 5 || len([]rune(title)) < 2 || len([]rune(title)) > 120 || len([]rune(body)) < 10 || len([]rune(body)) > 2000 {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Provide a rating (1-5), title (2-120 chars), and review (10-2000 chars).")
			return
		}
		var reviewID int64
		err := postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			err := tx.QueryRow(ctx, `
				INSERT INTO product_reviews(product_id, user_id, order_id, rating, title, body, status, verified_purchase)
				SELECT $1, $2, o.id, $4, $5, $6, 'published', TRUE
				FROM orders o
				JOIN order_items oi ON oi.order_id=o.id
				JOIN product_variants pv ON pv.id=oi.variant_id
				JOIN products p ON p.id=pv.product_id
				JOIN seller_fulfillments sf ON sf.order_id=o.id AND sf.seller_id=p.seller_id AND sf.status='delivered'
				WHERE o.id=$3 AND o.user_id=$2 AND pv.product_id=$1
				ON CONFLICT DO NOTHING
				RETURNING id`, productID, s.UserID, orderID, rating, title, body).Scan(&reviewID)
			if err != nil {
				return err
			}
			for _, key := range uploadedKeys {
				photoURL := "/api/v1/mobile/customer/reviews/photo?key=" + url.QueryEscape(key)
				if _, err := tx.Exec(ctx, `INSERT INTO review_photos(review_id, product_id, user_id, photo_url) VALUES($1,$2,$3,$4)`, reviewID, productID, s.UserID, photoURL); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `
				UPDATE products p SET
					review_count = COALESCE(review_stats.review_count, 0),
					rating = COALESCE(review_stats.average_rating, 0),
					updated_at = NOW()
				FROM (SELECT ROUND(AVG(rating), 1)::numeric(2,1) AS average_rating, COUNT(*)::integer AS review_count
				      FROM product_reviews WHERE product_id=$1 AND status='published') review_stats
				WHERE p.id=$1`, productID); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,metadata) VALUES($1,'review.published','product_review',$2,jsonb_build_object('product_id',$3::bigint,'rating',$4::int,'photos',$5::int))`,
				fmt.Sprint(s.UserID), fmt.Sprint(reviewID), productID, rating, len(uploadedKeys))
			return nil
		})
		if err != nil || reviewID == 0 {
			writeError(w, http.StatusUnprocessableEntity, "REVIEW_NOT_ELIGIBLE", "A delivered purchase is required and each purchase can be reviewed once.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": reviewID, "status": "published"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) customerReviewPhotoStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if !strings.HasPrefix(key, "reviews/") || strings.Contains(key, "..") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	reader, ok := h.deps.Storage.(ports.ObjectStorageContentReader)
	if !ok {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	body, info, err := reader.OpenObject(r.Context(), key)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = io.Copy(w, io.LimitReader(body, info.ByteSize))
}

func (h *Handler) customerSupportListCreate(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Support == nil {
		writeError(w, http.StatusServiceUnavailable, "SUPPORT_UNAVAILABLE", "Support unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		tickets, err := h.deps.Support.ListCustomer(r.Context(), s.UserID)
		if err != nil {
			mapServiceError(w, err, "Tickets could not be loaded.")
			return
		}
		if tickets == nil {
			tickets = []domaincommerce.SupportTicket{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": tickets})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			OrderNumber string `json:"order_number"`
			Subject     string `json:"subject"`
			Message     string `json:"message"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		ticket, err := h.deps.Support.Create(r.Context(), s.UserID, in.OrderNumber, in.Subject, in.Message)
		if err != nil {
			mapServiceError(w, err, "Support ticket could not be created.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": ticket})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) customerSupportAttachmentDownload(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, rawID string) {
	if r.Method != http.MethodGet || h.deps.SupportAttach == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	attID, ok := parsePositiveID(rawID)
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Attachment not found.")
		return
	}
	body, info, err := h.deps.SupportAttach.Open(r.Context(), s.UserID, attID)
	if err != nil {
		mapServiceError(w, err, "Attachment unavailable.")
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", info.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, io.LimitReader(body, info.ByteSize))
}

func (h *Handler) customerSupportDetailAction(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Ticket ID required.")
		return
	}
	ticketID, ok := parsePositiveID(parts[0])
	if !ok || h.deps.Support == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Support ticket not found.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		tickets, err := h.deps.Support.ListCustomer(r.Context(), s.UserID)
		if err != nil {
			mapServiceError(w, err, "Support ticket unavailable.")
			return
		}
		var target *domaincommerce.SupportTicket
		for i := range tickets {
			if tickets[i].ID == ticketID {
				target = &tickets[i]
				break
			}
		}
		if target == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Ticket not found.")
			return
		}
		messages := h.loadSupportMessages(r, ticketID)
		var attachments []domaincommerce.SupportAttachment
		if h.deps.SupportAttach != nil {
			attachments, _ = h.deps.SupportAttach.List(r.Context(), ticketID)
		}
		if attachments == nil {
			attachments = []domaincommerce.SupportAttachment{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"ticket": target, "messages": messages, "attachments": attachments}})
		return
	}
	if len(parts) == 2 && parts[1] == "reply" && r.Method == http.MethodPost {
		var in struct {
			Message string `json:"message"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		msgID, err := h.deps.Support.ReplyCustomerWithMessageID(r.Context(), s.UserID, ticketID, in.Message)
		if err != nil {
			mapServiceError(w, err, "Reply could not be posted.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"message_id": msgID, "status": "replied"}})
		return
	}
	if len(parts) == 2 && parts[1] == "attachments" && r.Method == http.MethodPost {
		if h.deps.SupportAttach == nil {
			writeError(w, http.StatusServiceUnavailable, "ATTACHMENTS_UNAVAILABLE", "Attachments unavailable.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 25<<20)
		if err := r.ParseMultipartForm(25 << 20); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Attachments exceed maximum upload size.")
			return
		}
		msgID, _ := strconv.ParseInt(r.FormValue("message_id"), 10, 64)
		files := r.MultipartForm.File["files"]
		if len(files) == 0 {
			files = r.MultipartForm.File["file"]
		}
		if err := h.deps.SupportAttach.Validate(files); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", err.Error())
			return
		}
		if err := h.deps.SupportAttach.Store(r.Context(), s.UserID, ticketID, msgID, files); err != nil {
			mapServiceError(w, err, "Attachment upload failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "uploaded"}})
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Support action not found.")
}

func (h *Handler) loadSupportMessages(r *http.Request, ticketID int64) []map[string]any {
	msgs := []map[string]any{}
	if h.deps.Pool == nil {
		return msgs
	}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT m.id, u.display_name, m.author_role, m.body, m.created_at
		FROM support_ticket_messages m JOIN users u ON u.id=m.author_id
		WHERE m.ticket_id=$1 ORDER BY m.created_at, m.id`, ticketID)
	if err != nil {
		return msgs
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var author, role, body string
		var created time.Time
		if rows.Scan(&id, &author, &role, &body, &created) == nil {
			msgs = append(msgs, map[string]any{
				"id": id, "author": author, "author_role": role, "body": body,
				"created_at": created.UTC().Format(time.RFC3339),
			})
		}
	}
	return msgs
}
