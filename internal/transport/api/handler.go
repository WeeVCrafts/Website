package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	applicationcatalog "github.com/wecratfs/commerce/internal/application/catalog"
	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	applicationpayment "github.com/wecratfs/commerce/internal/application/payment"
	applicationprivacy "github.com/wecratfs/commerce/internal/application/privacy"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/transport/market"
)

type Handler struct {
	productLists    singleflight.Group
	catalog         *applicationcatalog.Service
	search          *applicationcatalog.SearchService
	auth            *applicationauth.Service
	phoneOTP        *applicationauth.PhoneOTPService
	sessions        *applicationauth.SessionService
	cart            *applicationcommerce.CartService
	orders          *applicationcommerce.OrderService
	privacy         *applicationprivacy.Service
	media           *applicationcommerce.MediaService
	commerceCatalog *applicationcommerce.CatalogService
	sellerStudio    ports.SellerStudioStore
	international   ports.InternationalCommerceStore
	payment         *applicationpayment.OrderService
	razorpayKeyID   string
	checkoutPayment *applicationpayment.CheckoutVerificationService
	noPaymentDemo   bool
	refunds         *applicationpayment.RefundService
	recovery        *applicationauth.RecoveryService
	secureCookies   bool
	firebase        *applicationauth.FirebaseService
}

func NewHandler(catalogService *applicationcatalog.Service) *Handler {
	return &Handler{catalog: catalogService}
}

func NewHandlerWithSearch(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService) *Handler {
	return &Handler{catalog: catalogService, search: searchService}
}

func NewFullHandler(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService, authService *applicationauth.Service, sessionService *applicationauth.SessionService, cartService *applicationcommerce.CartService, orderService *applicationcommerce.OrderService) *Handler {
	return &Handler{catalog: catalogService, search: searchService, auth: authService, sessions: sessionService, cart: cartService, orders: orderService}
}

func NewCompleteHandler(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService, authService *applicationauth.Service, sessionService *applicationauth.SessionService, cartService *applicationcommerce.CartService, orderService *applicationcommerce.OrderService, privacyService *applicationprivacy.Service) *Handler {
	return &Handler{catalog: catalogService, search: searchService, auth: authService, sessions: sessionService, cart: cartService, orders: orderService, privacy: privacyService}
}

func NewCompleteHandlerWithConfig(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService, authService *applicationauth.Service, sessionService *applicationauth.SessionService, cartService *applicationcommerce.CartService, orderService *applicationcommerce.OrderService, privacyService *applicationprivacy.Service, secureCookies bool) *Handler {
	handler := NewCompleteHandler(catalogService, searchService, authService, sessionService, cartService, orderService, privacyService)
	handler.secureCookies = secureCookies
	return handler
}

func NewCompleteHandlerWithMedia(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService, authService *applicationauth.Service, sessionService *applicationauth.SessionService, cartService *applicationcommerce.CartService, orderService *applicationcommerce.OrderService, privacyService *applicationprivacy.Service, mediaService *applicationcommerce.MediaService, secureCookies bool) *Handler {
	handler := NewCompleteHandlerWithConfig(catalogService, searchService, authService, sessionService, cartService, orderService, privacyService, secureCookies)
	handler.media = mediaService
	return handler
}

func NewCompleteHandlerWithMediaAndPayment(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService, authService *applicationauth.Service, sessionService *applicationauth.SessionService, cartService *applicationcommerce.CartService, orderService *applicationcommerce.OrderService, privacyService *applicationprivacy.Service, mediaService *applicationcommerce.MediaService, paymentService *applicationpayment.OrderService, secureCookies bool) *Handler {
	handler := NewCompleteHandlerWithMedia(catalogService, searchService, authService, sessionService, cartService, orderService, privacyService, mediaService, secureCookies)
	handler.payment = paymentService
	return handler
}

func NewCompleteHandlerWithMediaPaymentAndRefund(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService, authService *applicationauth.Service, sessionService *applicationauth.SessionService, cartService *applicationcommerce.CartService, orderService *applicationcommerce.OrderService, privacyService *applicationprivacy.Service, mediaService *applicationcommerce.MediaService, paymentService *applicationpayment.OrderService, refundService *applicationpayment.RefundService, secureCookies bool) *Handler {
	handler := NewCompleteHandlerWithMediaAndPayment(catalogService, searchService, authService, sessionService, cartService, orderService, privacyService, mediaService, paymentService, secureCookies)
	handler.refunds = refundService
	return handler
}

func NewCompleteHandlerWithMediaPaymentRefundAndRecovery(catalogService *applicationcatalog.Service, searchService *applicationcatalog.SearchService, authService *applicationauth.Service, sessionService *applicationauth.SessionService, cartService *applicationcommerce.CartService, orderService *applicationcommerce.OrderService, privacyService *applicationprivacy.Service, mediaService *applicationcommerce.MediaService, paymentService *applicationpayment.OrderService, refundService *applicationpayment.RefundService, recoveryService *applicationauth.RecoveryService, secureCookies bool) *Handler {
	handler := NewCompleteHandlerWithMediaPaymentAndRefund(catalogService, searchService, authService, sessionService, cartService, orderService, privacyService, mediaService, paymentService, refundService, secureCookies)
	handler.recovery = recoveryService
	return handler
}

func (h *Handler) WithCheckoutPaymentVerification(service *applicationpayment.CheckoutVerificationService) *Handler {
	h.checkoutPayment = service
	return h
}

func (h *Handler) WithSellerStudio(store ports.SellerStudioStore) *Handler {
	h.sellerStudio = store
	return h
}

func (h *Handler) WithInternationalCommerce(store ports.InternationalCommerceStore) *Handler {
	h.international = store
	return h
}

func (h *Handler) WithSellerCatalog(service *applicationcommerce.CatalogService) *Handler {
	h.commerceCatalog = service
	return h
}

func (h *Handler) WithNoPaymentDemo(enabled bool) *Handler {
	h.noPaymentDemo = enabled
	return h
}

func (h *Handler) Products(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only GET is supported.")
		return
	}

	country := market.Country(r)
	w.Header().Set("Cache-Control", "private, no-store")
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/products")
	if path == "" || path == "/" {
		// Share concurrent public reads only. Do not retain inventory after the query.
		category := strings.TrimSpace(r.URL.Query().Get("category"))
		rev, _ := storefront.Current(r.Context())
		ctx := r.Context()
		pending := h.productLists.DoChan(fmt.Sprintf("%d:%s:%s", rev.ID, country, category), func() (any, error) {
			work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if country == "US" && h.search != nil {
				products, _, _, err := h.search.SearchWithFilters(work, ports.ProductSearchOptions{DestinationCountry: country, CategorySlug: category, SkipFacets: true, Limit: 24})
				return products, err
			}
			return h.catalog.ListForCountry(work, category, country, 24)
		})
		var result singleflight.Result
		select {
		case <-ctx.Done():
			return
		case result = <-pending:
		}
		products, err := result.Val, result.Err
		if err != nil {
			writeError(w, http.StatusInternalServerError, "PRODUCTS_UNAVAILABLE", "Products could not be loaded.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": products, "source": "postgresql"})
		return
	}

	slug := strings.TrimPrefix(path, "/")
	if strings.Contains(slug, "/") || slug == "" {
		writeError(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "Product not found.")
		return
	}
	product, err := h.catalog.GetForCountry(r.Context(), slug, country)
	if errors.Is(err, applicationcatalog.ErrProductNotFound) {
		writeError(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "Product not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PRODUCT_UNAVAILABLE", "Product could not be loaded.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": product, "source": "postgresql"})
}

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodGet || h.search == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only GET is supported.")
		return
	}
	limit := 24
	if value := r.URL.Query().Get("limit"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			limit = parsed
		}
	}
	offset := 0
	if value := r.URL.Query().Get("offset"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			offset = parsed
		}
	}
	products, total, facets, err := h.search.SearchWithFilters(r.Context(), ports.ProductSearchOptions{
		Query: r.URL.Query().Get("q"), CategorySlug: r.URL.Query().Get("category"), Sort: r.URL.Query().Get("sort"), Limit: limit, Offset: offset,
		PriceRange: r.URL.Query().Get("price"), InStock: r.URL.Query().Get("availability") == "in-stock",
		DestinationCountry: market.Country(r),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SEARCH_UNAVAILABLE", "Search could not be completed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": products, "total": total, "facets": facets, "source": "postgresql"})
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.auth == nil || h.sessions == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only POST is supported.")
		return
	}
	var input struct {
		AccountRole           string `json:"account_role"`
		Username              string `json:"username"`
		Email                 string `json:"email"`
		DisplayName           string `json:"display_name"`
		Phone                 string `json:"phone"`
		WhatsAppSameAsPhone   *bool  `json:"whatsapp_same_as_phone"`
		WhatsAppPhone         string `json:"whatsapp_phone"`
		Password              string `json:"password"`
		ConfirmPassword       string `json:"confirm_password"`
		AcceptedTerms         bool   `json:"accepted_terms"`
		Next                  string `json:"next"`
		OTPVerificationToken  string `json:"otp_verification_token"`
		StoreName             string `json:"store_name"`
		SellerType            string `json:"seller_type"`
		BusinessRegistered    bool   `json:"business_registered"`
		GSTRegistered         bool   `json:"gst_registered"`
		LegalName             string `json:"legal_name"`
		GSTIN                 string `json:"gstin"`
		WarehouseLabel        string `json:"warehouse_label"`
		WarehouseLine1        string `json:"warehouse_line1"`
		WarehouseLine2        string `json:"warehouse_line2"`
		WarehouseCity         string `json:"warehouse_city"`
		WarehouseState        string `json:"warehouse_state"`
		WarehousePostalCode   string `json:"warehouse_postal_code"`
		PickupSameAsWarehouse *bool  `json:"pickup_same_as_warehouse"`
		PickupLabel           string `json:"pickup_label"`
		PickupContactName     string `json:"pickup_contact_name"`
		PickupPhone           string `json:"pickup_phone"`
		PickupLine1           string `json:"pickup_line1"`
		PickupLine2           string `json:"pickup_line2"`
		PickupCity            string `json:"pickup_city"`
		PickupState           string `json:"pickup_state"`
		PickupPostalCode      string `json:"pickup_postal_code"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	waSame := true
	if input.WhatsAppSameAsPhone != nil {
		waSame = *input.WhatsAppSameAsPhone
	}
	pickupSame := true
	if input.PickupSameAsWarehouse != nil {
		pickupSame = *input.PickupSameAsWarehouse
	}
	user, err := h.auth.RegisterAccount(r.Context(), applicationauth.RegisterAccountInput{
		AccountRole:          input.AccountRole,
		Username:             input.Username,
		Email:                input.Email,
		DisplayName:          input.DisplayName,
		Phone:                input.Phone,
		WhatsAppSameAsPhone:  waSame,
		WhatsAppPhone:        input.WhatsAppPhone,
		Password:             input.Password,
		ConfirmPassword:      input.ConfirmPassword,
		AcceptedTerms:        input.AcceptedTerms,
		OTPVerificationToken: input.OTPVerificationToken,
		StoreName:            input.StoreName,
		SellerType:           input.SellerType,
		BusinessRegistered:   input.BusinessRegistered,
		GSTRegistered:        input.GSTRegistered,
		LegalName:            input.LegalName,
		GSTIN:                input.GSTIN,
		WarehouseAddress: applicationauth.SellerAddressInput{
			Label:      input.WarehouseLabel,
			Line1:      input.WarehouseLine1,
			Line2:      input.WarehouseLine2,
			City:       input.WarehouseCity,
			State:      input.WarehouseState,
			PostalCode: input.WarehousePostalCode,
		},
		PickupSameAsWarehouse: pickupSame,
		PickupAddress: applicationauth.SellerAddressInput{
			Label:       input.PickupLabel,
			ContactName: input.PickupContactName,
			Phone:       input.PickupPhone,
			Line1:       input.PickupLine1,
			Line2:       input.PickupLine2,
			City:        input.PickupCity,
			State:       input.PickupState,
			PostalCode:  input.PickupPostalCode,
		},
	})
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrUsernameTaken):
			writeError(w, http.StatusConflict, "USERNAME_TAKEN", applicationauth.UsernameTakenMessage)
		case errors.Is(err, ports.ErrUserAlreadyExists):
			writeError(w, http.StatusConflict, "EMAIL_TAKEN", "An account with that email already exists.")
		case errors.Is(err, applicationauth.ErrInvalidUsername):
			writeError(w, http.StatusUnprocessableEntity, "USERNAME_INVALID", applicationauth.ErrInvalidUsername.Error()+".")
		case errors.Is(err, applicationauth.ErrPasswordMismatch):
			writeError(w, http.StatusUnprocessableEntity, "PASSWORD_MISMATCH", "Password and confirm password must match.")
		case errors.Is(err, ports.ErrOTPRequired):
			writeError(w, http.StatusUnprocessableEntity, "OTP_REQUIRED", "Verify your phone number via OTP before creating a seller account.")
		case errors.Is(err, applicationauth.ErrInvalidGSTIN):
			writeError(w, http.StatusUnprocessableEntity, "GSTIN_INVALID", applicationauth.ErrInvalidGSTIN.Error()+".")
		case errors.Is(err, applicationauth.ErrInvalidPostalCode):
			writeError(w, http.StatusUnprocessableEntity, "POSTAL_CODE_INVALID", applicationauth.ErrInvalidPostalCode.Error()+".")
		case errors.Is(err, applicationauth.ErrInvalidSellerData):
			writeError(w, http.StatusUnprocessableEntity, "SELLER_DETAILS_INVALID", "Complete your studio name and valid warehouse/pickup address details.")
		default:
			writeError(w, http.StatusUnprocessableEntity, "REGISTRATION_INVALID", "Registration details and required privacy notice agreement are invalid.")
		}
		return
	}
	session, err := h.sessions.Start(r.Context(), user, r.UserAgent(), "", applicationauth.DefaultSessionTTL)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "A secure session could not be started.")
		return
	}
	h.setSessionCookie(w, session)
	if len(user.Roles) == 1 && user.Roles[0] == domainidentity.RoleCustomer {
		h.mergeGuestCart(r.Context(), w, r, user.ID)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": user, "csrf_token": session.CSRFToken, "redirect_to": applicationauth.RedirectDestination(user.Roles, input.Next)})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.auth == nil || h.sessions == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only POST is supported.")
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
		Next     string `json:"next"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	user, err := h.auth.LoginWithUsername(r.Context(), input.Email, input.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email or password is incorrect.")
		return
	}
	ttl := applicationauth.DefaultSessionTTL
	if input.Remember {
		ttl = applicationauth.RememberSessionTTL
	}
	session, err := h.sessions.Start(r.Context(), user, r.UserAgent(), "", ttl)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "A secure session could not be started.")
		return
	}
	h.setSessionCookie(w, session)
	h.mergeGuestCart(r.Context(), w, r, user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"data": user, "csrf_token": session.CSRFToken, "redirect_to": applicationauth.RedirectDestination(user.Roles, input.Next)})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	_ = h.sessions.Revoke(r.Context(), session.ID)
	h.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "signed_out"}})
}

func (h *Handler) Cart(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodGet || !ok || h.cart == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to access the cart API.")
		return
	}
	cart, err := h.cart.GetOrCreate(r.Context(), session.UserID, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CART_UNAVAILABLE", "Cart could not be loaded.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": cart})
}

func (h *Handler) CartAdd(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.cart == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		VariantID int64 `json:"variant_id"`
		Quantity  int64 `json:"quantity"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	cart, err := h.cart.Add(r.Context(), session.UserID, "", input.VariantID, input.Quantity)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "CART_UPDATE_FAILED", "Cart item could not be added.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": cart})
}

func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	h.checkout(w, r, false)
}

func (h *Handler) NoPaymentCheckout(w http.ResponseWriter, r *http.Request) {
	h.checkout(w, r, true)
}

func (h *Handler) checkout(w http.ResponseWriter, r *http.Request, noPayment bool) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.cart == nil || h.orders == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	if noPayment && !h.noPaymentDemo {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "The demo checkout is not enabled.")
		return
	}
	var input struct {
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
		Address          domaincommerce.AddressInput `json:"address"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if !domaincommerce.ValidDeliveryBy(input.DeliveryBy) || (input.DeliveryBy != "" && input.DeliverySpeed == "faster") {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_DATE_INVALID", "Choose a valid delivery date or clear it to see regular options.")
		return
	}
	if (input.DeliverySpeed != "" && input.DeliverySpeed != "standard" && input.DeliverySpeed != "faster") ||
		(input.DeliveryPlan != "" && len(input.DeliveryPlan) != 64) {
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_OPTION_INVALID", "Choose an available delivery option.")
		return
	}
	r = r.WithContext(domaincommerce.WithDeliverySelection(r.Context(), input.DeliverySpeed, input.DeliveryPlan))
	r = r.WithContext(domaincommerce.WithExpeditedMakers(r.Context(), input.ExpeditedMakers))
	r = r.WithContext(domaincommerce.WithDeliveryBy(r.Context(), input.DeliveryBy))
	if headerKey := strings.TrimSpace(r.Header.Get("Idempotency-Key")); headerKey != "" {
		input.IdempotencyKey = headerKey
	}
	r = r.WithContext(domaincommerce.WithStoreCredit(r.Context(), input.UseStoreCredit))
	if input.UseStoreCredit {
		if input.ExpectedCredit == nil {
			writeError(w, 409, "QUOTE_CHANGED", "Review your store-credit allocation before placing the order.")
			return
		}
		r = r.WithContext(domaincommerce.WithExpectedCredit(r.Context(), *input.ExpectedCredit))
	}
	if input.IntentID != "" {
		intent, err := h.cart.CheckoutIntent(r.Context(), session.UserID, input.IntentID)
		if err != nil || (input.CartID > 0 && input.CartID != intent.CartID) {
			writeError(w, 404, "CHECKOUT_UNAVAILABLE", "This checkout is unavailable or expired. Return to the product and start again.")
			return
		}
		input.CartID = intent.CartID
	}
	if input.CartID <= 0 && h.cart != nil {
		activeCart, cartErr := h.cart.GetOrCreate(r.Context(), session.UserID, "")
		if cartErr == nil {
			input.CartID = activeCart.ID
		}
	}
	if len(strings.TrimSpace(input.IdempotencyKey)) < 16 {
		input.IdempotencyKey = fmt.Sprintf("order-%d-%d", session.UserID, time.Now().UnixNano())
	}
	if input.ExpectedTotal != nil && input.ExpectedPolicy == nil {
		if rev, ok := storefront.Current(r.Context()); ok && rev.ID > 0 {
			missing := int64(-1)
			input.ExpectedPolicy = &missing
		}
	}
	if input.ExpectedItems != "" {
		r = r.WithContext(domaincommerce.WithExpectedCartItems(r.Context(), input.ExpectedItems))
	}
	if input.ExpectedPolicy != nil {
		r = r.WithContext(storefront.WithExpectedPolicy(r.Context(), *input.ExpectedPolicy))
	}
	if input.ExpectedShipping != nil {
		r = r.WithContext(domaincommerce.WithExpectedShipping(r.Context(), *input.ExpectedShipping))
	}
	var order domaincommerce.Order
	var err error
	if input.ExpectedTotal != nil {
		order, err = h.orders.CreateQuoted(r.Context(), session.UserID, input.CartID, input.IdempotencyKey, input.Address, input.CouponCode, *input.ExpectedTotal)
	} else {
		order, err = h.orders.CreateWithCoupon(r.Context(), session.UserID, input.CartID, input.IdempotencyKey, input.Address, input.CouponCode)
	}
	if err != nil {
		if errors.Is(err, ports.ErrDeliveryDateUnavailable) {
			writeError(w, http.StatusConflict, "DELIVERY_DATE_UNAVAILABLE", "Delivery by that date is no longer available. Try a later date or see regular options.")
			return
		}
		if errors.Is(err, domaincommerce.ErrInternationalCheckoutUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "INTERNATIONAL_CHECKOUT_UNAVAILABLE", "US checkout is temporarily unavailable while international payment, FX, and import-charge providers are being verified.")
			return
		}
		if errors.Is(err, ports.ErrQuoteChanged) {
			writeError(w, http.StatusConflict, "QUOTE_CHANGED", "Your checkout quote changed. Refresh the quote and confirm the current total.")
			return
		}
		if errors.Is(err, ports.ErrIdempotencyConflict) {
			writeError(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "This checkout request was already processed or has a conflict. Please retry.")
			return
		}
		if errors.Is(err, ports.ErrCouponInvalid) {
			writeError(w, http.StatusUnprocessableEntity, "COUPON_INVALID", "This coupon is invalid, expired, or not available for the items in your cart.")
			return
		}
		if errors.Is(err, ports.ErrCartNotFound) {
			writeError(w, http.StatusUnprocessableEntity, "CART_EMPTY", "Your cart is empty or has expired. Please add items to your cart again.")
			return
		}
		if errors.Is(err, ports.ErrInsufficientStock) {
			writeError(w, http.StatusUnprocessableEntity, "INSUFFICIENT_STOCK", "One or more items in your cart are currently out of stock.")
			return
		}
		if errors.Is(err, ports.ErrPackingLimit) {
			writeError(w, http.StatusUnprocessableEntity, "PACKING_LIMIT", "Split this purchase into orders of up to 32 units per maker for automatic packing. Your cart is saved.")
			return
		}
		if errors.Is(err, ports.ErrShippingParcelMissing) {
			writeError(w, http.StatusUnprocessableEntity, "PARCEL_UNAVAILABLE", "One or more items are temporarily unavailable for delivery. Your cart is saved.")
			return
		}
		if errors.Is(err, ports.ErrShippingUnavailable) || errors.Is(err, ports.ErrShippingPending) || errors.Is(err, ports.ErrShippingInput) || errors.Is(err, ports.ErrShippingRejected) {
			writeError(w, http.StatusServiceUnavailable, "SHIPPING_QUOTE_UNAVAILABLE", "We couldn’t get a delivery price from Shiprocket. Your cart is saved. Please try again.")
			return
		}
		if errors.Is(err, ports.ErrDeliveryUnavailable) {
			writeError(w, http.StatusUnprocessableEntity, "DELIVERY_UNAVAILABLE", "An item or its delivery is unavailable. Your cart is saved. Review your items and delivery PIN code.")
			return
		}
		if errors.Is(err, ports.ErrInvalidState) {
			writeError(w, http.StatusUnprocessableEntity, "ITEMS_UNAVAILABLE", "One or more items in your cart are currently unavailable.")
			return
		}
		if errors.Is(err, applicationcommerce.ErrInvalidAddress) {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_ADDRESS", "Please provide a complete delivery address with recipient name, address line, city, and state.")
			return
		}
		if errors.Is(err, applicationcommerce.ErrInvalidPhone) {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_PHONE", "Please enter a valid phone number (7 to 15 digits).")
			return
		}
		writeError(w, http.StatusUnprocessableEntity, "CHECKOUT_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": order})
}

func (h *Handler) Orders(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodGet || !ok || h.orders == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to access orders.")
		return
	}
	orders, err := h.orders.List(r.Context(), session.UserID, 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ORDERS_UNAVAILABLE", "Orders could not be loaded.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": orders})
}

func (h *Handler) Order(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/payment/verify") {
		h.VerifyCheckoutPayment(w, r)
		return
	}
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/payment") {
		h.PaymentOrder(w, r)
		return
	}
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/refund") {
		h.RefundOrder(w, r)
		return
	}
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/cancel") {
		h.CancelOrder(w, r)
		return
	}
	session, ok := h.session(r)
	if r.Method != http.MethodGet || !ok || h.orders == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to access orders.")
		return
	}
	orderNumber := strings.TrimPrefix(r.URL.Path, "/api/v1/orders/")
	detail, err := h.orders.Get(ports.WithOrderWorkspaceMetadata(r.Context()), session.UserID, orderNumber)
	if errors.Is(err, ports.ErrOrderNotFound) {
		writeError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "Order not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ORDER_UNAVAILABLE", "Order could not be loaded.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": detail})
}

func (h *Handler) VerifyCheckoutPayment(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only POST is supported.")
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to verify a payment.")
		return
	}
	if h.checkoutPayment == nil {
		writeError(w, http.StatusInternalServerError, "PAYMENT_VERIFICATION_UNAVAILABLE", "The payment could not be verified.")
		return
	}
	if !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "CSRF validation is required.")
		return
	}
	var input ports.PaymentVerification
	if !decodeJSON(w, r, &input) {
		return
	}
	path := strings.TrimSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/payment/verify")
	orderNumber := strings.Trim(strings.TrimPrefix(path, "/api/v1/orders/"), "/")
	if orderNumber == "" || strings.Contains(orderNumber, "/") {
		writeError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "Order not found.")
		return
	}
	if err := h.checkoutPayment.Verify(r.Context(), session.UserID, orderNumber, input); err != nil {
		if errors.Is(err, applicationpayment.ErrCheckoutPaymentUnavailable) {
			writeError(w, http.StatusInternalServerError, "PAYMENT_VERIFICATION_FAILED", "The payment could not be verified right now.")
			return
		}
		writeError(w, http.StatusBadRequest, "PAYMENT_VERIFICATION_FAILED", "The payment could not be verified. Check your payment details and try again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "authorized"}})
}

func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.orders == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	path := strings.TrimSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/cancel")
	orderNumber := strings.TrimPrefix(path, "/api/v1/orders/")
	if orderNumber == "" || strings.Contains(orderNumber, "/") {
		writeError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "Order not found.")
		return
	}
	if err := h.orders.Cancel(r.Context(), session.UserID, orderNumber); err != nil {
		if errors.Is(err, ports.ErrOrderNotFound) {
			writeError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "Order not found.")
			return
		}
		if errors.Is(err, ports.ErrInvalidState) {
			writeError(w, http.StatusConflict, "ORDER_NOT_CANCELABLE", "This order can no longer be cancelled.")
			return
		}
		writeError(w, http.StatusInternalServerError, "ORDER_CANCEL_FAILED", "The order could not be cancelled.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

// WithRazorpayKeyID supplies only the public checkout identifier.
func (h *Handler) WithRazorpayKeyID(id string) *Handler {
	h.razorpayKeyID = strings.TrimSpace(id)
	return h
}

func (h *Handler) PaymentOrder(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only POST is supported.")
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to create a payment order.")
		return
	}
	if h.payment == nil {
		writeError(w, http.StatusInternalServerError, "PAYMENT_ORDER_UNAVAILABLE", "The payment order could not be prepared.")
		return
	}
	if !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "CSRF validation is required.")
		return
	}
	path := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/orders/"), "/payment")
	path = strings.Trim(path, "/")
	if path == "" || strings.Contains(path, "/") {
		writeError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "Order not found.")
		return
	}
	intent, err := h.payment.Create(r.Context(), session.UserID, path)
	if errors.Is(err, ports.ErrPaymentNotFound) {
		writeError(w, http.StatusNotFound, "PAYMENT_ORDER_NOT_FOUND", "Payment order not found.")
		return
	}
	if errors.Is(err, ports.ErrPaymentCreationPending) {
		w.Header().Set("Retry-After", "20")
		writeError(w, http.StatusServiceUnavailable, "PAYMENT_RECOVERY_PENDING", "Your order is saved. Check payment status while we verify it with the provider.")
		return
	}
	if errors.Is(err, ports.ErrPaymentCreationReview) {
		writeError(w, http.StatusConflict, "PAYMENT_RECOVERY_REVIEW", "Your saved order needs payment review. Check its status or contact support.")
		return
	}
	if errors.Is(err, ports.ErrPaymentState) {
		writeError(w, http.StatusConflict, "PAYMENT_NOT_PAYABLE", "This order is not available for payment.")
		return
	}
	if errors.Is(err, applicationpayment.ErrPaymentAmountTooSmall) {
		writeError(w, http.StatusBadRequest, "PAYMENT_AMOUNT_TOO_SMALL", "The payment amount must be at least 100 paise.")
		return
	}
	if errors.Is(err, applicationpayment.ErrPaymentCreationFailed) {
		writeError(w, http.StatusInternalServerError, "PAYMENT_ORDER_FAILED", "The payment order could not be prepared.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PAYMENT_ORDER_FAILED", "The payment order could not be prepared.")
		return
	}
	response := struct {
		domaincommerce.PaymentIntent
		KeyID string `json:"razorpay_key_id,omitempty"`
	}{PaymentIntent: intent}
	if intent.Provider == "razorpay" && intent.ProviderOrderID != "" && !h.noPaymentDemo {
		response.KeyID = h.razorpayKeyID
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"data": response})
}

func (h *Handler) PrivacyCenter(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodGet || !ok || h.privacy == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to access privacy controls.")
		return
	}
	center, err := h.privacy.Center(r.Context(), session.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PRIVACY_UNAVAILABLE", "Privacy records could not be loaded.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": center, "policy_version": "privacy-2026-09"})
}

func (h *Handler) PrivacyConsent(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.privacy == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		Purpose string `json:"purpose"`
		Granted bool   `json:"granted"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := h.privacy.SetConsent(r.Context(), session.UserID, input.Purpose, input.Granted); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "CONSENT_INVALID", "Consent choice is invalid.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}

func (h *Handler) PrivacyRequest(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.privacy == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		Type    string `json:"type"`
		Details string `json:"details"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	request, err := h.privacy.Request(r.Context(), session.UserID, input.Type, input.Details)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "PRIVACY_REQUEST_INVALID", "Privacy request is invalid.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": request})
}

func (h *Handler) PrivacyDelete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.privacy == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		RequestID int64 `json:"request_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := h.privacy.ExecuteDeletion(r.Context(), session.UserID, input.RequestID); err != nil {
		if errors.Is(err, ports.ErrPrivacyRequestNotFound) {
			writeError(w, http.StatusNotFound, "PRIVACY_REQUEST_NOT_FOUND", "Deletion request not found.")
			return
		}
		if errors.Is(err, ports.ErrPrivacyRequestState) {
			writeError(w, http.StatusConflict, "PRIVACY_REQUEST_NOT_EXECUTABLE", "That deletion request is no longer executable.")
			return
		}
		writeError(w, http.StatusInternalServerError, "PRIVACY_DELETE_FAILED", "Eligible account data could not be deleted.")
		return
	}
	if h.sessions != nil {
		_ = h.sessions.RevokeAll(r.Context(), session.UserID)
	}
	h.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) CurrentSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only GET is supported.")
		return
	}
	_, authenticated := h.session(r)
	writeJSON(w, http.StatusOK, map[string]bool{"data": authenticated})
}

func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (h *Handler) session(r *http.Request) (ports.SessionRecord, bool) {
	if h.sessions == nil {
		return ports.SessionRecord{}, false
	}
	if cookie, err := r.Cookie("wecratfs_session"); err == nil && cookie.Value != "" {
		record, err := h.sessions.Get(r.Context(), cookie.Value)
		return record, err == nil
	}
	if token := bearerToken(r); token != "" {
		record, err := h.sessions.Get(r.Context(), token)
		return record, err == nil
	}
	return ports.SessionRecord{}, false
}

func (h *Handler) validCSRF(r *http.Request, session ports.SessionRecord) bool {
	if _, err := r.Cookie("wecratfs_session"); err != nil {
		if token := bearerToken(r); token != "" && session.ID != "" && subtle.ConstantTimeCompare([]byte(session.ID), []byte(token)) == 1 {
			return true
		}
	}
	return session.CSRFToken != "" && subtle.ConstantTimeCompare([]byte(session.CSRFToken), []byte(r.Header.Get("X-CSRF-Token"))) == 1
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "The JSON request is invalid.")
		return false
	}
	return true
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, session ports.SessionRecord) {
	http.SetCookie(w, &http.Cookie{Name: "wecratfs_session", Value: session.ID, Path: "/", HttpOnly: true, Secure: h.secureCookies, SameSite: http.SameSiteLaxMode, Expires: session.ExpiresAt, MaxAge: int(time.Until(session.ExpiresAt).Seconds())})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "wecratfs_session", Value: "", Path: "/", HttpOnly: true, Secure: h.secureCookies, SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

func (h *Handler) mergeGuestCart(ctx context.Context, w http.ResponseWriter, r *http.Request, userID int64) {
	if h.cart == nil {
		return
	}
	rawGuestToken := ""
	if cookie, err := r.Cookie("wecratfs_guest_cart"); err == nil && cookie.Value != "" {
		rawGuestToken = cookie.Value
	} else if headerToken := strings.TrimSpace(r.Header.Get("X-Weevcrafts-Guest-Cart")); headerToken != "" {
		rawGuestToken = headerToken
	}
	if rawGuestToken == "" {
		return
	}
	digest := sha256.Sum256([]byte(rawGuestToken))
	if err := h.cart.MergeGuest(ctx, userID, hex.EncodeToString(digest[:])); err != nil {
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "wecratfs_guest_cart", Value: "", Path: "/", HttpOnly: true, Secure: h.secureCookies, SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	requestID := w.Header().Get("X-Request-ID")
	errorBody := map[string]string{
		"code":    code,
		"message": message,
	}
	if requestID != "" {
		errorBody["request_id"] = requestID
	}
	writeJSON(w, status, map[string]any{
		"error": errorBody,
	})
}
