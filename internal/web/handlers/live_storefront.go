package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/adapters/postgres"
	"github.com/wecratfs/commerce/internal/transport/market"
	"golang.org/x/sync/singleflight"

	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	applicationcatalog "github.com/wecratfs/commerce/internal/application/catalog"
	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	domaincatalog "github.com/wecratfs/commerce/internal/domain/catalog"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/identity"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/assets"
	"github.com/wecratfs/commerce/web/components"
	"github.com/wecratfs/commerce/web/pages"
)

// LiveStorefrontHandler keeps customer-facing pages in the shared web/pages
// visual system while sourcing their state from the live application services.
// The transport/web handler remains responsible for mutations and API routes.
type LiveStorefrontHandler struct {
	publicDirectory singleflight.Group
	publicPages     browseCache
	paymentRecovery interface {
		Refresh(context.Context, int64, string) error
	}
	catalog            *applicationcatalog.Service
	search             *applicationcatalog.SearchService
	cart               *applicationcommerce.CartService
	orders             *applicationcommerce.OrderService
	sessions           *applicationauth.SessionService
	pool               *pgxpool.Pool
	paymentMode        string
	paymentPublicKey   string
	paymentReady       bool
	policyCheckout     bool
	checkoutEnabled    bool
	noPaymentDemo      bool
	publicURL          string
	cfAnalyticsToken   string
	supportAttachments *applicationcommerce.SupportAttachmentService
	profileStorage     ports.ObjectStorage
	deliveryChecker    ports.ProductDeliveryReader
	fallback           http.Handler
}

func (h *LiveStorefrontHandler) SetCheckoutAvailability(policyCheckout, enabled bool) {
	h.policyCheckout, h.checkoutEnabled = policyCheckout, enabled
}

func (h *LiveStorefrontHandler) SetCloudflareAnalyticsToken(token string) {
	h.cfAnalyticsToken = strings.TrimSpace(token)
}

func (h *LiveStorefrontHandler) SetDeliveryChecker(checker ports.ProductDeliveryReader) {
	h.deliveryChecker = checker
}

func NewLiveStorefrontHandler(catalog *applicationcatalog.Service, search *applicationcatalog.SearchService, cart *applicationcommerce.CartService, orders *applicationcommerce.OrderService, sessions *applicationauth.SessionService, pool *pgxpool.Pool, paymentMode, paymentPublicKey string, paymentConfigured bool, fallback http.Handler, noPaymentDemo ...interface{}) *LiveStorefrontHandler {
	mode := strings.ToLower(strings.TrimSpace(paymentMode))
	ready := paymentReady(mode, paymentConfigured)
	demo := false
	publicURL := ""
	var supportAttachments *applicationcommerce.SupportAttachmentService
	for _, option := range noPaymentDemo {
		switch value := option.(type) {
		case bool:
			demo = value
		case *applicationcommerce.SupportAttachmentService:
			supportAttachments = value
		case string:
			publicURL = strings.TrimRight(strings.TrimSpace(value), "/")
		}
	}
	return &LiveStorefrontHandler{
		catalog: catalog, search: search, cart: cart, orders: orders, sessions: sessions, pool: pool,
		paymentMode: mode, paymentPublicKey: paymentPublicKey, paymentReady: ready, noPaymentDemo: demo, publicURL: publicURL, supportAttachments: supportAttachments, fallback: fallback,
	}
}

func paymentReady(mode string, paymentConfigured bool) bool {
	return mode == "local" || mode == "razorpay" && paymentConfigured
}

func (h *LiveStorefrontHandler) filterGiftFinderDelivery(ctx context.Context, products []domaincatalog.Product, postalCode, neededByRaw string) []domaincatalog.Product {
	postalCode = strings.TrimSpace(postalCode)
	neededBy, err := time.Parse("2006-01-02", strings.TrimSpace(neededByRaw))
	if postalCode == "" || err != nil || h.deliveryChecker == nil {
		return products
	}
	neededBy = neededBy.UTC()
	confirmed := make([]domaincatalog.Product, 0, len(products))
	for _, product := range products {
		result, deliveryErr := h.deliveryChecker.ProductDelivery(ctx, product.Slug, product.VariantID, 1, postalCode)
		if deliveryErr != nil || !strings.EqualFold(result.State, "available") {
			continue
		}
		prepDays := 0
		if result.PreparationDays != nil {
			prepDays = *result.PreparationDays
		}
		readyBy := time.Now().UTC().AddDate(0, 0, prepDays+result.TransitDays)
		if !readyBy.After(neededBy.Add(24 * time.Hour)) {
			confirmed = append(confirmed, product)
		}
	}
	return confirmed
}

func (h *LiveStorefrontHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	market.Remember(w, r)
	if r.URL.Path == "/pages/returns" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		http.Redirect(w, r, "/returns-replacements-authenticity", http.StatusMovedPermanently)
		return
	}
	if r.URL.Path == "/ui/orders/status" && r.Method == http.MethodGet {
		h.orderStatusRefresh(w, r)
		return
	}
	if r.URL.Path == "/account/profile/photo" {
		h.profilePhoto(w, r)
		return
	}
	if h.serveReturnLabel(w, r) {
		return
	}
	switch r.URL.Path {
	case "/forgot-password", "/reset-password", "/verify-email":
		h.fallback.ServeHTTP(w, r)
		return
	}
	// These account endpoints have their own authenticated handlers in the
	// transport layer. Keep them out of the broad /account/* storefront route.
	if r.URL.Path == "/account/sessions" && r.Method != http.MethodGet || r.URL.Path == "/account/verify-email" {
		h.fallback.ServeHTTP(w, r)
		return
	}
	if r.URL.Path == "/account/profile" && r.Method == http.MethodPost {
		h.saveCustomerProfile(w, r)
		return
	}
	if r.URL.Path == "/account/addresses" && r.Method == http.MethodPost {
		h.saveAddress(w, r)
		return
	}
	if r.URL.Path == "/account/notifications" && r.Method == http.MethodPost {
		h.saveNotificationPreferences(w, r)
		return
	}
	if r.URL.Path == "/account/reviews" && r.Method == http.MethodPost {
		h.submitProductReview(w, r)
		return
	}
	if r.URL.Path == "/account/addresses/delete" && r.Method == http.MethodPost {
		h.deleteAddress(w, r)
		return
	}
	if r.URL.Path == "/ui/search-suggest" && r.Method == http.MethodGet {
		h.searchSuggestions(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/ui/seller-follow/") {
		h.sellerFollowMutation(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/ui/product-alert/") {
		h.productAlertMutation(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/ui/cart/") || strings.HasPrefix(r.URL.Path, "/ui/wishlist/") {
		h.uiMutation(w, r)
		return
	}
	if !h.ownsRoute(r.URL.Path) || r.Method != http.MethodGet {
		h.fallback.ServeHTTP(w, r)
		return
	}
	userID, _, authenticated := h.session(r)
	// Customer account data remains protected, while carts and checkout can be
	// used by guests. Anonymous pages still receive a real CSRF token so cart
	// mutations are protected before sign-in.
	csrf := ""
	if !authenticated {
		var csrfErr error
		csrf, csrfErr = h.ensureAnonymousCSRF(w, r)
		if csrfErr != nil {
			http.Error(w, "Customer page could not be secured", http.StatusInternalServerError)
			return
		}
	}
	if requiresCustomerSession(r.URL.Path) && !authenticated && !isDraftPreview(r) {
		next := r.URL.RequestURI()
		http.Redirect(w, r, "/login?next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	if !authenticated && r.URL.Path == "/cart" {
		guestToken := ensureGuestCartCookie(w, r)
		if guestToken == "" {
			http.Error(w, "Guest cart could not be secured", http.StatusInternalServerError)
			return
		}
		if _, err := r.Cookie(guestCartCookieName); err != nil {
			r.AddCookie(&http.Cookie{Name: guestCartCookieName, Value: guestToken})
		}
	}
	if requiresCustomerSession(r.URL.Path) && !h.customerRole(userID, r) && !isDraftPreview(r) {
		roles := h.userRoles(r, userID)
		destination := applicationauth.LoginDestination(roles)
		if r.URL.Path == "/account" || r.URL.Path == "/account/profile" {
			destination = roleAccountDestination(roles)
		}
		if destination == "/products" {
			destination = "/access-unavailable"
		}
		http.Redirect(w, r, destination, http.StatusSeeOther)
		return
	}
	if (r.URL.Path == "/login" || r.URL.Path == "/register") && authenticated && !isDraftPreview(r) {
		roles := h.userRoles(r, userID)
		destination := applicationauth.LoginDestination(roles)
		if destination == "/products" {
			destination = "/products"
		}
		if customerRoleAllowed(roles) {
			destination = applicationauth.RedirectDestination(roles, r.URL.Query().Get("next"))
		}
		http.Redirect(w, r, destination, http.StatusSeeOther)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/payments/") && !isDraftPreview(r) {
		h.legacyCustomerPayment(w, r, userID)
		return
	}
	if r.URL.Path == "/checkout" && r.URL.Query().Get("intent") != "" && !isDraftPreview(r) {
		intent, intentErr := h.cart.CheckoutIntent(r.Context(), userID, r.URL.Query().Get("intent"))
		if intentErr != nil {
			if errors.Is(intentErr, ports.ErrCartNotFound) {
				h.renderExpiredBuyNow(w, r)
			} else {
				h.renderError(w, http.StatusServiceUnavailable, "This checkout could not be loaded. Your shopping cart is saved. Please try again.")
			}
			return
		}
		if intent.OrderNumber != "" {
			http.Redirect(w, r, "/orders/"+url.PathEscape(intent.OrderNumber)+"/confirmation", 303)
			return
		}
	}
	if !authenticated && h.serveBrowse(w, r, csrf) {
		return
	}
	page, err := h.loadCustomerPage(r)
	if err != nil {
		if r.URL.Path == "/checkout" && r.URL.Query().Get("intent") != "" && errors.Is(err, ports.ErrCartNotFound) {
			h.renderExpiredBuyNow(w, r)
			return
		}
		if errors.Is(err, applicationcatalog.ErrProductNotFound) && storefrontCountry(r) == "US" && strings.HasPrefix(r.URL.Path, "/products/") {
			h.renderHeaders(w, r)
			w.WriteHeader(http.StatusNotFound)
			h.render(w, r, pages.USUnavailable(viewmodels.CustomerPage{Route: r.URL.Path, Title: "Unavailable for US delivery", DestinationCountry: "US", Brand: identity.Name, CSRFToken: csrf, Authenticated: authenticated}))
			return
		}
		if errors.Is(err, applicationcatalog.ErrProductNotFound) || errors.Is(err, ports.ErrOrderNotFound) {
			http.NotFound(w, r)
			return
		}
		page = viewmodels.CustomerPage{
			Route: r.URL.Path, Title: "We are having a little trouble", Brand: identity.Name,
			Tagline: identity.Tagline, Description: "Please try again in a moment.",
			Notice: "We could not load this page right now. Please try again in a moment.",
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		h.render(w, r, pages.Empty(page))
		return
	}
	if !isDraftPreview(r) {
		page.CloudflareAnalyticsToken = h.cfAnalyticsToken
	}
	if !authenticated {
		page.CSRFToken = csrf
	}
	setProductTokens(&page)

	if isAuthRoute(r.URL.Path) && !page.Authenticated {
		page.CSRFToken = csrf
	}
	if page.SelectedOrder.CanRequestRefund {
		key := make([]byte, 24)
		if _, err := rand.Read(key); err != nil {
			http.Error(w, "Refund form could not be secured", http.StatusInternalServerError)
			return
		}
		page.RefundKey = base64.RawURLEncoding.EncodeToString(key)
	}
	if r.URL.Path == "/" && page.CanFollowSeller {
		for i := range page.Sellers {
			if i >= 3 {
				break
			}
			page.Sellers[i].Following = h.sellerFollowed(r.Context(), userID, page.Sellers[i].ID)
		}
	}
	var component templ.Component
	listingComponent := pages.Listing(page)
	if strings.EqualFold(r.Header.Get("HX-Request"), "true") && r.Header.Get("HX-Target") == "listing-content" {
		listingComponent = pages.ListingUpdate(page)
	}
	switch {
	case r.URL.Path == "/returns-replacements-authenticity":
		var content []byte
		var effective time.Time
		if err := h.pool.QueryRow(r.Context(), `SELECT v.content,v.published_at FROM marketplace_policy_settings p JOIN marketplace_policy_versions v ON v.version=p.version WHERE p.id AND p.published_at IS NOT NULL`).Scan(&content, &effective); err != nil {
			http.Error(w, "The updated policy is being prepared. Contact support for the policy recorded with your order.", 503)
			return
		}
		if err := json.Unmarshal(content, &page.ReturnPolicySections); err != nil {
			http.Error(w, "Policy temporarily unavailable", 503)
			return
		}
		page.Title = "Returns & refunds policy"
		page.Description = "Find out when you can request a return, replacement or refund on WeevCrafts and what to include with your request."
		page.ReturnPolicyEffective = effective.In(time.FixedZone("IST", 19800)).Format("2 January 2006")
		component = pages.ReturnPolicy(page)
	case page.StorefrontPage != nil && !page.StorefrontPage.Legacy:
		component = pages.StorefrontContentPage(page)
	case page.StorefrontPage != nil && page.StorefrontPage.Legacy && strings.HasPrefix(r.URL.Path, "/pages/"):
		copy := page
		copy.Route = "/" + page.StorefrontPage.Slug
		component = pages.InfoPage(copy)
	case strings.HasPrefix(r.URL.Path, "/pages/"):
		http.NotFound(w, r)
		return
	case r.URL.Path == "/":
		component = pages.Home(page)
	case r.URL.Path == "/categories":
		directory := page
		directory.Categories = components.NavigationCategories(page)
		component = pages.Categories(directory)
	case strings.HasPrefix(r.URL.Path, "/categories/"):
		component = listingComponent
	case r.URL.Path == "/makers":
		component = pages.Makers(page)
	case r.URL.Path == "/brands":
		component = pages.Brands(page)
	case strings.HasPrefix(r.URL.Path, "/brands/"):
		component = pages.BrandDetail(page, liveBrand(r.URL.Path, page.Brands))
	case r.URL.Path == "/products" || r.URL.Path == "/search" || r.URL.Path == "/gift-finder" || r.URL.Path == "/deals" || r.URL.Path == "/featured-products":
		component = listingComponent
	case strings.HasPrefix(r.URL.Path, "/products/"):
		if strings.EqualFold(r.Header.Get("HX-Request"), "true") && r.Header.Get("HX-Target") == "product-quick-view-content" {
			component = pages.QuickView(page)
		} else {
			component = pages.ProductDetail(page)
		}
	case strings.HasPrefix(r.URL.Path, "/makers/"):
		seller := liveSeller(r.URL.Path, page.Sellers)
		if seller.ID == 0 {
			http.NotFound(w, r)
			return
		}
		if page.CanFollowSeller {
			seller.Following = h.sellerFollowed(r.Context(), userID, seller.ID)
		}
		component = pages.SellerStore(page, seller)
	case isAuthRoute(r.URL.Path):
		component = pages.Auth(page)
	case r.URL.Path == "/account":
		component = pages.LiveAccount(page)
	case strings.HasPrefix(r.URL.Path, "/account/"):
		component = pages.LiveAccountDetail(page)
	case r.URL.Path == "/wishlist":
		component = pages.Wishlist(page)
	case r.URL.Path == "/cart":
		component = pages.Cart(page)
	case r.URL.Path == "/checkout":
		if page.CartCount == 0 {
			http.Redirect(w, r, "/cart", http.StatusSeeOther)
			return
		}
		component = pages.Checkout(page)
	case r.URL.Path == "/orders":
		component = pages.LiveOrders(page)
	case strings.HasPrefix(r.URL.Path, "/orders/"):
		if page.SelectedOrder.Number == "" {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/confirmation") {
			page.Title = "Order confirmation"
			// Payment state is authoritative; never show arbitrary response bodies
			// from a legacy notice query parameter on this screen.
			page.Notice = ""
			switch r.URL.Query().Get("payment") {
			case "pending":
				page.Notice = "Your order is saved. Its recorded payment status and next steps are shown below."
			case "incomplete":
				page.Notice = "The payment window closed. Check the recorded status before continuing payment."
			case "verification-unavailable":
				page.Notice = "Payment verification could not finish. Your order is saved. Check payment status before trying again."
			case "provider-unavailable":
				page.Notice = "The payment provider could not be reached. Your order is saved. Check payment status before trying again."
			case "recovery":
				page.Notice = "Your order is saved. Check the recorded payment status below."
			}
			component = pages.OrderConfirmation(page)
		} else if strings.HasSuffix(r.URL.Path, "/invoice") {
			if !page.SelectedOrder.HasPaymentReceipt() {
				http.Error(w, "A receipt is available after payment confirmation.", http.StatusConflict)
				return
			}
			if r.URL.Query().Get("format") == "pdf" {
				receiptContext, cancel := context.WithTimeout(r.Context(), 8*time.Second)
				defer cancel()
				serveReceiptPDF(w, page.SelectedOrder, h.receiptMedia(receiptContext, page.SelectedOrder.Number))
				return
			}
			component = pages.OrderReceipt(page)
		} else if strings.HasSuffix(r.URL.Path, "/tracking") {
			component = pages.LiveTracking(page)
		} else {
			component = pages.OrderDetail(page)
		}
	case r.URL.Path == "/tracking":
		component = pages.LiveTracking(page)
	case r.URL.Path == "/returns":
		if tab := r.URL.Query().Get("tab"); tab != "" {
			component = pages.ReturnsFiltered(page, tab)
		} else {
			component = pages.Returns(page)
		}
	case strings.HasPrefix(r.URL.Path, "/returns/"):
		http.NotFound(w, r)
		return
	case r.URL.Path == "/payments":
		component = pages.Payments(page)
	case strings.HasPrefix(r.URL.Path, "/payments/"):
		switch strings.TrimPrefix(r.URL.Path, "/payments/") {
		case "success":
			component = pages.PaymentStatus(page, "success")
		case "failed":
			component = pages.PaymentStatus(page, "failed")
		default:
			component = pages.PaymentStatus(page, "pending")
		}
	case isInfoRoute(r.URL.Path):
		component = pages.InfoPage(page)
	default:
		h.fallback.ServeHTTP(w, r)
		return
	}
	// Keep the normal filter controls and recovery links on retired categories.
	// HTMX needs a successful response to swap a zero-result filter selection.
	if missingCategory(page) && !strings.EqualFold(r.Header.Get("HX-Request"), "true") {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
	}
	h.render(w, r, component)
}

func missingCategory(p viewmodels.CustomerPage) bool {
	if p.Route != "/products" || p.StorefrontPreview || p.TotalResults != 0 || len(p.Products) != 0 ||
		len(p.Filters["category"]) != 1 || len(p.Categories) == 0 {
		return false
	}
	slug := categoryForSearch(p.Category)
	if slug == "" {
		return false
	}
	for _, category := range p.Categories {
		if category.Slug == slug {
			return false
		}
	}
	return true
}

func (h *LiveStorefrontHandler) orderStatusRefresh(w http.ResponseWriter, r *http.Request) {
	userID, _, authenticated := h.session(r)
	if !authenticated || h.orders == nil {
		http.Error(w, "Sign in to refresh order status", http.StatusUnauthorized)
		return
	}
	number := strings.TrimSpace(r.URL.Query().Get("order"))
	if number == "" || strings.Contains(number, "/") {
		http.Error(w, "Order number is required", http.StatusBadRequest)
		return
	}
	detail, err := h.orders.Get(r.Context(), userID, number)
	if errors.Is(err, ports.ErrOrderNotFound) {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Order status is temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	if h.paymentRecovery != nil && (detail.Status == "pending_payment" || detail.Status == "payment_failed") && !detail.PaymentReview {
		if err := h.paymentRecovery.Refresh(r.Context(), userID, number); err != nil {
			http.Error(w, "Payment verification is temporarily unavailable. Your saved order has not changed. Try checking again.", http.StatusServiceUnavailable)
			return
		}
		detail, err = h.orders.Get(r.Context(), userID, number)
		if err != nil {
			http.Error(w, "Order status is temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("view") == "confirmation" {
		page := viewmodels.CustomerPage{SelectedOrder: refreshOrderView(detail), PaymentMode: h.paymentMode, PaymentPublicKey: h.paymentPublicKey, PaymentReady: h.paymentReady, NoPaymentDemo: h.noPaymentDemo}
		_ = pages.OrderConfirmationContent(page).Render(r.Context(), w)
		return
	}
	_ = pages.OrderStatusRegion(refreshOrderView(detail)).Render(r.Context(), w)
}

func (h *LiveStorefrontHandler) SetPaymentRecovery(recovery interface {
	Refresh(context.Context, int64, string) error
}) {
	h.paymentRecovery = recovery
}

func refreshOrderView(detail domaincommerce.OrderDetail) viewmodels.Order {
	displayStatus := detail.Status
	if domaincommerce.PrepaidOrderConfirmed(detail.Status, detail.PaymentStatus, detail.PaymentReview) {
		if stage := domaincommerce.AggregateFulfillmentStage(detail.Fulfillments); stage != domaincommerce.FulfillmentPending {
			displayStatus = domaincommerce.FulfillmentProgress(detail.Fulfillments)
		}
	}
	view := viewmodels.Order{CanPay: detail.CanPay, PaymentReview: detail.PaymentReview, ContactName: detail.Contact.RecipientName, ContactPhone: detail.Contact.Phone, Number: detail.OrderNumber, Status: displayOrderStatus(displayStatus), State: detail.Status, Payment: displayPaymentStatus(detail.PaymentStatus, detail.Status), PaymentState: detail.PaymentStatus, Date: detail.CreatedAt.Format("2 Jan 2006"), Total: storefrontMoney(detail.TotalCents), Shipments: detail.Fulfillments}
	applyCheckoutPaymentDisplay(&view, detail)
	view.Financial = detail.PaymentSummary
	view.ItemProgress = detail.ItemProgress
	if detail.PaymentSummary != nil {
		view.Payment = displayPaymentStatus(detail.PaymentSummary.DisplayStatus, detail.Status)
	}
	if detail.ProcessingStatus != "" {
		view.Status = displayOrderStatus(detail.ProcessingStatus)
	}
	for _, item := range detail.Items {
		view.Items = append(view.Items, viewmodels.CartItem{Product: viewmodels.Product{Name: item.ProductName, SKU: item.SKU, PriceCents: item.UnitPriceCents, Price: storefrontMoney(item.UnitPriceCents)}, Quantity: item.Quantity})
	}
	return view
}

func (h *LiveStorefrontHandler) ensureAnonymousCSRF(w http.ResponseWriter, r *http.Request) (string, error) {
	if cookie, err := r.Cookie("wecratfs_csrf"); err == nil && cookie.Value != "" {
		return cookie.Value, nil
	}
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buffer)
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{Name: "wecratfs_csrf", Value: token, Path: "/", Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: 3600})
	return token, nil
}

const guestCartCookieName = "wecratfs_guest_cart"

func guestCartHash(r *http.Request) string {
	cookie, err := r.Cookie(guestCartCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(cookie.Value))
	return hex.EncodeToString(digest[:])
}

func ensureGuestCartCookie(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie(guestCartCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
		return cookie.Value
	}
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return ""
	}
	token := base64.RawURLEncoding.EncodeToString(buffer)
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{Name: guestCartCookieName, Value: token, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: int((30 * 24 * time.Hour).Seconds())})
	return token
}

func (h *LiveStorefrontHandler) saveAddress(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.authenticatedAddressActor(w, r)
	if !ok {
		return
	}
	address, err := applicationcommerce.NormalizeAddressInput(domaincommerce.AddressInput{
		RecipientName: r.PostForm.Get("recipient_name"), Phone: r.PostForm.Get("phone"),
		Line1: r.PostForm.Get("line1"), Line2: r.PostForm.Get("line2"), City: r.PostForm.Get("city"),
		State: firstFormValue(r.PostForm, "state", "region", "city"), PostalCode: r.PostForm.Get("postal_code"), CountryCode: r.PostForm.Get("country_code"),
	})
	if err != nil {
		if errors.Is(err, applicationcommerce.ErrInvalidPhone) {
			http.Error(w, "Phone number must contain 7 to 15 digits.", http.StatusUnprocessableEntity)
			return
		}
		http.Error(w, "shipping address is invalid", http.StatusUnprocessableEntity)
		return
	}
	addressIDText := strings.TrimSpace(r.PostForm.Get("address_id"))
	if addressIDText == "" {
		err = postgres.WithinTransaction(r.Context(), h.pool, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('saved-address:'||$1::bigint::text,0))`, userID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `
			INSERT INTO addresses (user_id, recipient_name, phone, line1, line2, city, state, postal_code, country_code)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9 WHERE NOT EXISTS(SELECT 1 FROM addresses WHERE user_id=$1 AND recipient_name=$2 AND phone=$3 AND line1=$4 AND line2=$5 AND city=$6 AND state=$7 AND postal_code=$8 AND country_code=$9)`,
				userID, address.RecipientName, address.Phone, address.Line1, address.Line2, address.City, address.State, address.PostalCode, address.CountryCode)
			return err
		})
	} else {
		var addressID int64
		addressID, err = strconv.ParseInt(addressIDText, 10, 64)
		if err != nil || addressID <= 0 {
			http.Error(w, "invalid address id", http.StatusBadRequest)
			return
		}
		result, updateErr := h.pool.Exec(r.Context(), `
			UPDATE addresses
			SET recipient_name = $1, phone = $2, line1 = $3, line2 = $4, city = $5, state = $6, postal_code = $7, country_code = $8, updated_at = NOW()
			WHERE id = $9 AND user_id = $10`,
			address.RecipientName, address.Phone, address.Line1, address.Line2, address.City, address.State, address.PostalCode, address.CountryCode, addressID, userID)
		err = updateErr
		if err == nil && result.RowsAffected() == 0 {
			http.Error(w, "address is unavailable; reload your saved addresses", http.StatusNotFound)
			return
		}
	}
	if err != nil {
		http.Error(w, "address could not be saved", http.StatusServiceUnavailable)
		return
	}
	returnTo := r.PostForm.Get("return_to")
	if returnTo == "" || !strings.HasPrefix(returnTo, "/") {
		returnTo = "/account/addresses"
	}
	sep := "?"
	if strings.Contains(returnTo, "?") {
		sep = "&"
	}
	http.Redirect(w, r, returnTo+sep+"notice=Address+saved", http.StatusSeeOther)
}

func (h *LiveStorefrontHandler) deleteAddress(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.authenticatedAddressActor(w, r)
	if !ok {
		return
	}
	addressID, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("address_id")), 10, 64)
	if err != nil || addressID <= 0 {
		http.Error(w, "invalid address id", http.StatusBadRequest)
		return
	}
	result, err := h.pool.Exec(r.Context(), `DELETE FROM addresses WHERE id = $1 AND user_id = $2`, addressID, userID)
	if err != nil {
		http.Error(w, "address could not be deleted", http.StatusServiceUnavailable)
		return
	}
	if result.RowsAffected() == 0 {
		http.NotFound(w, r)
		return
	}
	returnTo := r.PostForm.Get("return_to")
	if returnTo == "" || !strings.HasPrefix(returnTo, "/") {
		returnTo = "/account/addresses"
	}
	sep := "?"
	if strings.Contains(returnTo, "?") {
		sep = "&"
	}
	http.Redirect(w, r, returnTo+sep+"notice=Address+deleted", http.StatusSeeOther)
}

func (h *LiveStorefrontHandler) authenticatedAddressActor(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, csrf, authenticated := h.session(r)
	if !authenticated {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return 0, false
	}
	const maxAddressFormBytes = 32 << 10
	r.Body = http.MaxBytesReader(w, r.Body, maxAddressFormBytes)
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var err error
	if mediaType == "multipart/form-data" {
		// The portal's enhanced forms send FormData. ParseForm alone leaves it unread.
		err = r.ParseMultipartForm(maxAddressFormBytes)
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		http.Error(w, "invalid address form", http.StatusBadRequest)
		return 0, false
	}
	token := r.Header.Get("X-CSRF-Token")
	if token == "" {
		token = r.PostForm.Get("csrf_token")
	}
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(csrf)) != 1 {
		http.Error(w, "invalid CSRF token", http.StatusForbidden)
		return 0, false
	}
	return userID, true
}

func (h *LiveStorefrontHandler) customerMutationActor(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, csrf, authenticated := h.session(r)
	if !authenticated {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return 0, false
	}
	if !h.customerRole(userID, r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return 0, false
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return 0, false
	}
	providedToken := r.Header.Get("X-CSRF-Token")
	if providedToken == "" {
		providedToken = r.Form.Get("csrf_token")
	}
	if subtle.ConstantTimeCompare([]byte(csrf), []byte(providedToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return 0, false
	}
	return userID, true
}

func (h *LiveStorefrontHandler) ownsRoute(path string) bool {
	return strings.HasPrefix(path, "/pages/") || path == "/" || path == "/categories" || strings.HasPrefix(path, "/categories/") || path == "/makers" || path == "/brands" || strings.HasPrefix(path, "/brands/") || path == "/products" || path == "/search" || path == "/gift-finder" || path == "/deals" || path == "/featured-products" || strings.HasPrefix(path, "/products/") || strings.HasPrefix(path, "/makers/") || isAuthRoute(path) || isCustomerAccountRoute(path) || path == "/wishlist" || path == "/cart" || path == "/checkout" || path == "/orders" || strings.HasPrefix(path, "/orders/") || path == "/tracking" || path == "/returns" || strings.HasPrefix(path, "/returns/") || path == "/payments" || strings.HasPrefix(path, "/payments/") || isInfoRoute(path)
}

func isCustomerAccountRoute(path string) bool {
	switch path {
	case "/account", "/account/profile", "/account/addresses", "/account/notifications", "/account/security", "/account/sessions", "/account/privacy", "/account/reviews", "/account/support":
		return true
	default:
		return false
	}
}

func isAuthRoute(path string) bool {
	switch path {
	case "/login", "/register", "/forgot-password", "/reset-password", "/verify-email":
		return true
	default:
		return false
	}
}

func requiresCustomerSession(path string) bool {
	return isCustomerAccountRoute(path) || path == "/wishlist" || path == "/checkout" || path == "/orders" || strings.HasPrefix(path, "/orders/") || path == "/tracking" || path == "/returns" || strings.HasPrefix(path, "/returns/") || path == "/payments" || strings.HasPrefix(path, "/payments/")
}

func isInfoRoute(path string) bool {
	switch path {
	case "/returns-replacements-authenticity", "/faq", "/contact", "/shipping", "/size-guide", "/terms", "/privacy", "/about", "/our-story", "/sustainability", "/press", "/careers":
		return true
	default:
		return false
	}
}

func safeCustomerNext(candidate, fallback string) string {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" || !strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, "//") || strings.Contains(candidate, "\\") {
		return fallback
	}
	return candidate
}

func firstFormValue(values url.Values, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(values.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func (h *LiveStorefrontHandler) page(r *http.Request) (viewmodels.CustomerPage, error) {
	r = r.WithContext(domaincommerce.WithDeliveryCountry(r.Context(), storefrontCountry(r)))
	userID, csrf, authenticated := h.session(r)
	if isDraftPreview(r) {
		userID = 0
		csrf = ""
		authenticated = false
	}
	filters := r.URL.Query()
	query := strings.TrimSpace(filters.Get("q"))
	category := strings.TrimSpace(filters.Get("category"))
	sortMode := strings.TrimSpace(filters.Get("sort"))
	if r.URL.Path == "/deals" && category == "" {
		category = "offers"
	}

	products := make([]viewmodels.Product, 0)
	totalResults, currentPage, totalPages := 0, 1, 1
	var err error
	categoryLanding := strings.HasPrefix(r.URL.Path, "/categories/")
	if categoryLanding {
		category = strings.Trim(strings.TrimPrefix(r.URL.Path, "/categories/"), "/")
		category, _ = url.PathUnescape(category)
		category = categoryForSearch(category)
		if category == "" {
			return viewmodels.CustomerPage{}, applicationcatalog.ErrProductNotFound
		}
		var categoryExists bool
		if rev, ok := storefront.Current(r.Context()); ok && len(rev.Config.Categories) > 0 {
			for _, c := range rev.Config.Categories {
				if c.Slug == category {
					categoryExists = true
					break
				}
			}
		} else if e := h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM categories WHERE slug=$1)`, category).Scan(&categoryExists); e != nil {
			return viewmodels.CustomerPage{}, e
		}

		if !categoryExists {
			return viewmodels.CustomerPage{}, applicationcatalog.ErrProductNotFound
		}
	}
	if r.URL.Path == "/products" || r.URL.Path == "/search" || r.URL.Path == "/gift-finder" || r.URL.Path == "/deals" || r.URL.Path == "/featured-products" || categoryLanding {
		currentPage = listingPage(filters.Get("page"))
		offersOnly := r.URL.Path == "/deals"
		categories := make([]string, 0, len(filters["category"]))
		for _, selected := range filters["category"] {
			if strings.EqualFold(strings.TrimSpace(selected), "offers") {
				offersOnly = true
				continue
			}
			if normalized := categoryForSearch(selected); normalized != "" {
				categories = append(categories, normalized)
			}
		}
		searchSort := map[string]string{"price-asc": applicationcatalog.SearchSortPriceAsc, "price-desc": applicationcatalog.SearchSortPriceDesc, "newest": applicationcatalog.SearchSortNewest}[sortMode]
		giftFinder := r.URL.Path == "/gift-finder"
		giftQuery := query
		if giftFinder {
			giftQuery = map[string]string{"birthday": "gift", "housewarming": "home", "wedding": "gift", "thank-you": "gift", "thank_you": "gift"}[strings.ToLower(strings.TrimSpace(filters.Get("occasion")))]
		}
		options := ports.ProductSearchOptions{
			SkipFacets: true, Featured: r.URL.Path == "/featured-products",
			Query: giftQuery, CategorySlug: category, CategorySlugs: categories, BrandSlugs: filters["brand"], Sort: searchSort,
			PriceRange: filters.Get("price"), InStock: giftFinder || r.URL.Path == "/featured-products" || hasQueryValue(filters["availability"], "in-stock"),
			OffersOnly: offersOnly, DatabaseOnly: true, DestinationCountry: storefrontCountry(r), Limit: 24, Offset: (currentPage - 1) * 24,
		}
		if giftFinder {
			if raw := strings.TrimSpace(filters.Get("max_price")); raw != "" {
				if maxPrice, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil && maxPrice >= 0 {
					options.MaxPriceCents = maxPrice * 100
				}
			}
		}
		if sectionID := filters.Get("storefront_section"); sectionID != "" {
			rev, e := postgres.ReadPublishedStorefront(r.Context(), h.pool)
			if e != nil {
				return viewmodels.CustomerPage{}, e
			}
			sections := rev.Config.Homepage
			if id := filters.Get("storefront_template"); id != "" {
				sections = nil
				for _, template := range rev.Config.Templates {
					if template.ID == id {
						sections = template.Sections
					}
				}
			} else if slug := filters.Get("storefront_page"); slug != "" {
				sections = nil
				for _, page := range rev.Config.Pages {
					if page.Slug == slug && !page.Hidden {
						sections = page.Sections
					}
				}
			}
			for _, section := range sections {
				if section.ID == sectionID && section.Type == "products" && !section.Hidden {
					selection := section.Selection
					options.MinPriceCents = selection.MinPrice
					options.MaxPriceCents = selection.MaxPrice
					if options.DestinationCountry == "US" {
						options.MinPriceCents, options.MaxPriceCents = 0, 0
					}
					options.ProductIDs = selection.Products
					options.SelectedOnly = selection.Mode == "selected"
					options.Featured = selection.Mode == "featured"
					options.InStock = selection.Available
					if selection.Category != "" {
						options.CategorySlug = selection.Category
					}
					if selection.Mode == "newest" {
						options.Sort = "newest"
					}
				}
			}
		}
		source, total, _, searchErr := h.search.SearchWithFilters(r.Context(), options)
		if searchErr != nil {
			return viewmodels.CustomerPage{}, searchErr
		}
		if giftFinder && total == 0 && giftQuery != "" {
			options.Query = ""
			source, total, _, searchErr = h.search.SearchWithFilters(r.Context(), options)
			if searchErr != nil {
				return viewmodels.CustomerPage{}, searchErr
			}
		}
		totalResults = total
		totalPages = (total + options.Limit - 1) / options.Limit
		if totalPages < 1 {
			totalPages = 1
		}
		if currentPage > totalPages {
			currentPage = totalPages
			options.Offset = (currentPage - 1) * options.Limit
			source, _, _, searchErr = h.search.SearchWithFilters(r.Context(), options)
			if searchErr != nil {
				return viewmodels.CustomerPage{}, searchErr
			}
		}
		if giftFinder && storefrontCountry(r) != "US" {
			source = h.filterGiftFinderDelivery(r.Context(), source, filters.Get("postal_code"), filters.Get("needed_by"))
		}
		products = h.productViews(r.Context(), source)
	} else if r.URL.Path != "/" && !strings.HasPrefix(r.URL.Path, "/products/") {
		products, err = h.products(r.Context(), r.URL.Path, query, category, sortMode)
		if err != nil {
			return viewmodels.CustomerPage{}, err
		}
	}
	if strings.HasPrefix(r.URL.Path, "/brands/") {
		products, err = h.productsForBrand(r.Context(), strings.TrimPrefix(r.URL.Path, "/brands/"), csrf)
		if err != nil {
			return viewmodels.CustomerPage{}, err
		}
	}
	if strings.HasPrefix(r.URL.Path, "/makers/") {
		products, err = h.productsForSeller(r.Context(), strings.TrimPrefix(r.URL.Path, "/makers/"), csrf, sortMode)
		if err != nil {
			return viewmodels.CustomerPage{}, err
		}
	}
	if requestedBrand := strings.TrimSpace(filters.Get("brand")); requestedBrand != "" && r.URL.Path != "/products" && r.URL.Path != "/search" && r.URL.Path != "/deals" {
		products, err = h.productsForBrand(r.Context(), requestedBrand, csrf)
		if err != nil {
			return viewmodels.CustomerPage{}, err
		}
	}
	customer := authenticated && h.customerRole(userID, r)
	directory, err := h.storefrontDirectory(r.Context())
	if err != nil {
		return viewmodels.CustomerPage{}, err
	}
	page := viewmodels.CustomerPage{
		Route: r.URL.Path, Title: liveTitle(r.URL.Path), Query: query, Category: category, Sort: sortMode,
		DestinationCountry: storefrontCountry(r),
		CouponCode:         strings.ToUpper(strings.TrimSpace(filters.Get("coupon"))),
		Notice:             filters.Get("notice"), Filters: filters, Brand: identity.Name,
		Tagline: identity.Tagline, Description: identity.Description,
		LiveDeliveryRates: h.orders != nil && h.orders.LiveDeliveryRates(),
		PaymentMode:       h.paymentMode, PaymentPublicKey: h.paymentPublicKey, PaymentReady: h.paymentReady, NoPaymentDemo: h.noPaymentDemo, PublicURL: h.publicURL,
		Products: products, Categories: directory.categories, Sellers: directory.sellers, Brands: directory.brands,
		Authenticated: authenticated, CanCreateSupport: customer, CanFollowSeller: customer, CSRFToken: csrf, Now: time.Now(), Page: currentPage, Pages: totalPages, TotalResults: totalResults,
	}
	if r.URL.Path == "/gift-finder" {
		page.GiftFinder = true
		page.Title = "Gift finder"
		page.GiftFinderOccasion = strings.TrimSpace(filters.Get("occasion"))
		page.GiftFinderPostalCode = strings.TrimSpace(filters.Get("postal_code"))
		page.GiftFinderNeededBy = strings.TrimSpace(filters.Get("needed_by"))
		page.GiftFinderDeliveryStatus = "not_checked"
		if page.GiftFinderPostalCode != "" && page.GiftFinderNeededBy != "" {
			page.GiftFinderDeliveryStatus = "delivery_confirmed"
			if len(products) == 0 {
				page.GiftFinderDeliveryStatus = "delivery_unavailable"
			}
		}
		if raw := strings.TrimSpace(filters.Get("max_price")); raw != "" {
			if value, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil && value >= 0 {
				page.GiftFinderMaxPriceCents = value * 100
			}
		}
	}
	if authenticated && !customer {
		page.AccountURL = roleAccountDestination(h.userRoles(r, userID))
	}
	if r.URL.Path == "/featured-products" {
		page.Title = "Featured products"
	}
	if err := h.configureStorefrontPage(r, &page); err != nil {
		return viewmodels.CustomerPage{}, err
	}
	if r.URL.Path == "/" {
		if err := h.loadHomeCatalog(r, &page); err != nil {
			return viewmodels.CustomerPage{}, err
		}
	}
	if categoryLanding {
		for _, candidate := range page.Categories {
			if candidate.Slug == category {
				page.Title = candidate.Name
				page.Description = "Shop " + candidate.Name + " on " + identity.Name + ". Browse products, prices and availability from independent Indian makers."
				if strings.TrimSpace(candidate.Description) != "" {
					page.Description = candidate.Description
				}
				break
			}
		}
	}
	if strings.HasPrefix(page.Route, "/makers/") {
		seller := liveSeller(page.Route, page.Sellers)
		if seller.ID == 0 {
			return viewmodels.CustomerPage{}, applicationcatalog.ErrProductNotFound
		}
		page.Title = seller.Name + " - Maker collection"
		page.Description = "Explore " + seller.Name + "'s collection on " + identity.Name + ". Shop pieces from this independent Indian maker."
		if strings.TrimSpace(seller.Description) != "" {
			page.Description = seller.Description
		}
	}
	if strings.HasPrefix(page.Route, "/brands/") {
		brand := liveBrand(page.Route, page.Brands)
		found := false
		for _, candidate := range page.Brands {
			if candidate.Slug == brand.Slug {
				found = true
				break
			}
		}
		if !found {
			return viewmodels.CustomerPage{}, applicationcatalog.ErrProductNotFound
		}
		page.Title = brand.Name + " collection"
		page.Description = "Discover the " + brand.Name + " collection on " + identity.Name + ". Browse products, prices and availability from independent Indian makers."
	}
	if len(page.Products) == 0 && !strings.HasPrefix(r.URL.Path, "/products/") {
		var hasPublished bool
		if err := h.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM products WHERE status='approved')`).Scan(&hasPublished); err != nil {
			return viewmodels.CustomerPage{}, err
		}
		page.CatalogueEmpty = !hasPublished
	}
	if customer {
		var hasPhoto bool
		if err := h.loadProfileSummary(r.Context(), userID, &page.UserName, &page.UserPhone, &page.UserLanguage, &hasPhoto); err != nil {
			return viewmodels.CustomerPage{}, err
		}
		page.IsCustomer = true
		page.ProfileIncomplete = !validProfile(page.UserName, "")
		if !needsAccountData(r.URL.Path) {
			var addressID int64
			addressErr := h.pool.QueryRow(r.Context(), `SELECT id, city, state, postal_code FROM addresses WHERE user_id=$1 AND country_code='IN' ORDER BY id DESC LIMIT 1`, userID).Scan(&addressID, &page.Address.City, &page.Address.State, &page.Address.PostalCode)
			if addressErr != nil && !errors.Is(addressErr, pgx.ErrNoRows) {
				return viewmodels.CustomerPage{}, addressErr
			}
			if addressErr == nil {
				page.Address.ID = strconv.FormatInt(addressID, 10)
			}
		}
		if hasPhoto {
			page.AvatarURL = "/account/profile/photo"
		}
	}
	if strings.HasPrefix(r.URL.Path, "/products/") {
		product, productErr := h.catalog.GetForCountry(r.Context(), strings.TrimPrefix(r.URL.Path, "/products/"), storefrontCountry(r))
		if productErr != nil {
			return viewmodels.CustomerPage{}, productErr
		}
		page.Product = liveProduct(product, csrf)
		page.Category = product.CategorySlug
		for _, c := range page.Categories {
			if c.Slug == product.CategorySlug {
				page.Product.Category = c.Name
				break
			}
		}
		page.Product.Seller = h.sellerName(r.Context(), product.Slug)
		page.Product.SellerSlug = liveSlug(page.Product.Seller)
		var ret bool
		var retDays, prepDays int
		if rErr := h.pool.QueryRow(r.Context(), `SELECT COALESCE(returnable,false), COALESCE(return_window_days,0), COALESCE(preparation_days,2) FROM products WHERE id=$1`, product.ID).Scan(&ret, &retDays, &prepDays); rErr == nil {
			page.Product.Returnable = ret
			page.Product.ReturnWindowDays = retDays
			page.Product.PreparationDays = prepDays
		}
		page.Title = page.Product.Name
		if strings.TrimSpace(page.Product.Description) != "" {
			page.Description = page.Product.Description
		}
		page.Products = []viewmodels.Product{page.Product}
		if h.search != nil && strings.TrimSpace(product.CategorySlug) != "" {
			related, _, _, relatedErr := h.search.SearchWithFilters(r.Context(), ports.ProductSearchOptions{
				SkipFacets: true, CategorySlug: product.CategorySlug, Limit: 8, DatabaseOnly: true, InStock: true, DestinationCountry: storefrontCountry(r),
			})
			if relatedErr != nil {
				return viewmodels.CustomerPage{}, relatedErr
			}
			for _, candidate := range related {
				if candidate.Slug == product.Slug {
					continue
				}
				page.Products = append(page.Products, liveProduct(candidate, csrf))
			}
		}
		page.ProductReviews, err = h.publishedProductReviews(r.Context(), product.ID)
		if err != nil {
			return viewmodels.CustomerPage{}, err
		}
		if len(page.ProductReviews) > 0 {
			page.Product.Reviews = len(page.ProductReviews)
			if len(page.Products) > 0 {
				page.Products[0].Reviews = page.Product.Reviews
			}
		}
	}
	if !isDraftPreview(r) && h.cart != nil && (authenticated || guestCartHash(r) != "") {
		cart, cartErr := h.liveCart(r.Context(), userID, guestCartHash(r), csrf)
		if cartErr != nil {
			return viewmodels.CustomerPage{}, cartErr
		}
		page.Cart, page.CartCount = cart, liveCartCount(cart)
		if authenticated {
			wishlist, wishlistErr := h.liveWishlist(r.Context(), userID, csrf, r.URL.Path == "/wishlist" || strings.HasPrefix(r.URL.Path, "/ui/wishlist/"))
			if wishlistErr != nil {
				return viewmodels.CustomerPage{}, wishlistErr
			}
			page.SavedProducts, page.WishlistCount = wishlist, len(wishlist)
			markSavedProducts(&page)
		}
		if r.URL.Path == "/checkout" && r.URL.Query().Get("intent") != "" {
			page.CheckoutIntentID = r.URL.Query().Get("intent")
			page.ShoppingCart = page.Cart
			page.ShoppingCartCount = page.CartCount
			selected, err := h.cart.GetCheckoutCart(r.Context(), userID, page.CheckoutIntentID)
			if err != nil {
				return viewmodels.CustomerPage{}, err
			}
			items, err := h.liveCartViews(r.Context(), selected, csrf)
			if err != nil {
				return viewmodels.CustomerPage{}, err
			}
			page.Cart = items
			page.CartCount = liveCartCount(items)
		}
		page.ItemsTotal, page.ShippingTotal, page.DiscountTotal, page.Total = liveTotalsWithPolicy(page.Cart, page.Storefront.Settings.Policy)
		if page.DestinationCountry == "US" {
			var subtotal int64
			for _, item := range page.Cart {
				subtotal += item.Product.PriceCents * int64(item.Quantity)
			}
			page.ItemsTotal = storefrontMoneyCurrency(subtotal, "USD")
			page.DiscountTotal = "USD 0.00"
			page.ShippingTotal = "Calculated at checkout"
			page.Total = "—"
			page.LiveDeliveryRates = page.Route == "/checkout"
		} else if h.orders.LiveDeliveryRates() {
			page.LiveDeliveryRates = true
			page.ShippingTotal = "Calculated with your PIN"
			page.Total = "—"
		}
	}
	if page.Route == "/checkout" {
		page.Address.CountryCode = page.DestinationCountry
	}
	if authenticated && needsAccountData(r.URL.Path) {
		if err := h.loadCustomerData(r.Context(), userID, &page, r.URL.Query().Get("ticket_id")); err != nil {
			return viewmodels.CustomerPage{}, err
		}
	}
	if authenticated && page.CanCreateSupport && (page.Route == "/contact" || page.Route == "/account/support") {
		if number := strings.TrimSpace(r.URL.Query().Get("order")); number != "" {
			detail, err := h.orders.Get(r.Context(), userID, number)
			if err != nil {
				return viewmodels.CustomerPage{}, err
			}
			page.SupportOrderNumber = detail.OrderNumber
		}
		if r.URL.Query().Get("issue") == "non_returnable_video_refund" {
			page.SupportProofMode = "non_returnable_video_refund"
			itemName := strings.TrimSpace(r.URL.Query().Get("item"))
			page.SupportItemName = itemName
			if itemName != "" {
				page.SupportSubject = "Non-returnable refund request with unboxing video: " + itemName
			} else {
				page.SupportSubject = "Non-returnable refund request with unboxing video"
			}
		}
	}
	if r.URL.Path == "/register" {
		role := "customer"
		if r.URL.Query().Get("role") == "seller" {
			role = "seller"
		}
		page.FormRole = role
		page.FormSellerType = "individual"
		page.FormWhatsAppSameAsPhone = true
		page.FormPickupSameAsWarehouse = true
		page.IndianStates = domaincommerce.IndianStates()
	}
	if r.URL.Path == "/account/sessions" && !isDraftPreview(r) {
		sessions, err := h.sessions.List(r.Context(), userID)
		if err != nil {
			return viewmodels.CustomerPage{}, err
		}
		cookie, _ := r.Cookie("wecratfs_session")
		for _, session := range sessions {
			page.Sessions = append(page.Sessions, viewmodels.CustomerSession{
				ID: session.ID, Browser: customerDeviceName(session.UserAgent), IPAddress: session.IPAddress,
				LastSeen: session.LastSeenAt.Format("2 Jan 2006, 15:04 MST"), Expires: session.ExpiresAt.Format("2 Jan 2006, 15:04 MST"),
				Current: cookie != nil && cookie.Value == session.ID,
			})
		}
		if r.URL.Query().Get("verification") == "sent" {
			page.Notice = "Verification email requested. Check your inbox for the link."
		}
	}
	if page.Storefront != nil && r.URL.Path != "/" {
		page.StorefrontTemplate = page.Storefront.Template(templateKind(page.Route), page.Category, page.Product.Slug)
		if page.StorefrontTemplate.Title != "" {
			page.Title = page.StorefrontTemplate.Title
		}
		if page.StorefrontTemplate.Description != "" {
			page.Description = page.StorefrontTemplate.Description
		}
		if e := h.loadConfiguredSections(r, &page); e != nil {
			return viewmodels.CustomerPage{}, e
		}
	}
	if isDraftPreview(r) {
		if e := h.prepareReadOnlyPreview(r, &page); e != nil {
			return viewmodels.CustomerPage{}, e
		}
	}
	return page, nil
}

func storefrontCountry(r *http.Request) string {
	return market.Country(r)
}

func needsAccountData(path string) bool {
	return path == "/account" || path == "/checkout" || path == "/orders" || strings.HasPrefix(path, "/orders/") || path == "/tracking" || path == "/returns" || path == "/payments" || strings.HasPrefix(path, "/account/")
}

func (h *LiveStorefrontHandler) loadCustomerData(ctx context.Context, userID int64, page *viewmodels.CustomerPage, selected ...string) error {
	if h.pool == nil || userID <= 0 {
		return fmt.Errorf("customer account data is unavailable")
	}
	var createdAt time.Time
	var err error
	var roleSlugs []string
	if err := h.pool.QueryRow(ctx, `SELECT display_name, email, created_at, EXISTS(SELECT 1 FROM credentials WHERE user_id = $1), COALESCE(ARRAY(SELECT role_slug FROM user_roles WHERE user_id = $1 ORDER BY role_slug), ARRAY[]::text[]) FROM users WHERE id = $1 AND status = 'active'`, userID).Scan(&page.UserName, &page.UserEmail, &createdAt, &page.HasPassword, &roleSlugs); err != nil {
		return err
	}
	if strings.TrimSpace(page.UserName) == "" {
		page.UserName = page.UserEmail
	}
	page.MemberSince = createdAt.Format("2 Jan 2006")
	page.RoleLabel = customerPortalRoleLabel(roleSlugs)
	page.PortalLabel = "Customer Account"
	if page.Route == "/account/support" {
		page.SupportTickets, err = h.customerSupportTickets(ctx, userID, page.UserName, selected...)
		if err != nil {
			return err
		}
	}
	if err := h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE user_id = $1`, userID).Scan(&page.OrderCount); err != nil {
		return err
	}
	addresses, err := h.pool.Query(ctx, `SELECT id, recipient_name, phone, line1, line2, city, state, postal_code, country_code FROM addresses WHERE user_id = $1 ORDER BY id DESC`, userID)
	if err != nil {
		return err
	}
	page.Addresses = make([]viewmodels.Address, 0)
	for addresses.Next() {
		var address viewmodels.Address
		var addressID int64
		if err := addresses.Scan(&addressID, &address.Name, &address.Phone, &address.Line1, &address.Line2, &address.City, &address.State, &address.PostalCode, &address.CountryCode); err != nil {
			addresses.Close()
			return err
		}
		address.ID = strconv.FormatInt(addressID, 10)
		address.Lines = strings.Join(nonEmptyAddressLines(address), ", ")
		if page.Route == "/checkout" && address.CountryCode != page.DestinationCountry {
			continue
		}
		page.Addresses = append(page.Addresses, address)
	}
	if err := addresses.Err(); err != nil {
		addresses.Close()
		return err
	}
	addresses.Close()
	if len(page.Addresses) > 0 {
		page.Address = page.Addresses[0]
	}

	if h.orders != nil && (page.Route == "/account" || page.Route == "/orders" || strings.HasPrefix(page.Route, "/orders/") || page.Route == "/tracking") {
		var orders []domaincommerce.Order
		if page.Route == "/orders" {
			orders, err = h.customerOrderPage(ctx, userID, page)
		} else if page.Route == "/account" || page.Route == "/tracking" && page.Filters.Get("order") == "" {
			orders, err = h.orders.List(ctx, userID, 3)
		}
		if err != nil {
			return err
		}
		page.Orders = make([]viewmodels.Order, 0, len(orders))
		for _, order := range orders {
			detail, err := h.orders.Get(ctx, userID, order.OrderNumber)
			if err != nil {
				return err
			}
			view, err := h.customerOrderView(ctx, detail)
			if err != nil {
				return err
			}
			if page.Route == "/orders" {
				view.DetailsURL = customerOrderDetailsURL(view.Number, page.Filters)
			}
			page.Orders = append(page.Orders, view)
		}
		if strings.HasPrefix(page.Route, "/orders/") {
			page.OrderListURL = customerOrderListURL(page.Filters.Get("from"))
			orderNumber := strings.TrimPrefix(page.Route, "/orders/")
			orderNumber = strings.TrimSuffix(orderNumber, "/invoice")
			orderNumber = strings.TrimSuffix(orderNumber, "/tracking")
			orderNumber = strings.TrimSuffix(orderNumber, "/confirmation")
			if orderNumber == "" || strings.Contains(orderNumber, "/") {
				return nil
			}
			detail, err := h.orders.Get(ctx, userID, orderNumber)
			if err != nil {
				return err
			}
			page.SelectedOrder, err = h.customerOrderView(ctx, detail)
			if err != nil {
				return err
			}
		}
		if page.Route == "/tracking" {
			orderNumber := strings.TrimSpace(page.Filters.Get("order"))
			if orderNumber != "" {
				detail, err := h.orders.Get(ctx, userID, orderNumber)
				if err != nil {
					return err
				}
				page.SelectedOrder, err = h.customerOrderView(ctx, detail)
				if err != nil {
					return err
				}
			} else if len(page.Orders) > 0 {
				page.SelectedOrder = page.Orders[0]
			}
		}
	}
	if page.Route == "/returns" {
		page.Returns, err = h.customerReturns(ctx, userID)
		if err != nil {
			return err
		}
	}
	if page.Route == "/payments" {
		page.PaymentActivity, err = h.customerPaymentActivity(ctx, userID)
		if err != nil {
			return err
		}
	}
	if page.Route == "/account/notifications" {
		if err := h.loadNotificationPreferences(ctx, userID, page); err != nil {
			return err
		}
		rows, err := h.pool.Query(ctx, `SELECT title,body,created_at FROM notifications WHERE user_id=$1 ORDER BY created_at DESC,id DESC LIMIT 50`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var notice viewmodels.CustomerNotification
			var created time.Time
			if err := rows.Scan(&notice.Title, &notice.Body, &created); err != nil {
				return err
			}
			notice.Date = created.Format("2 Jan 2006, 15:04")
			page.Notifications = append(page.Notifications, notice)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if page.Route == "/account/reviews" {
		if err := h.loadCustomerReviews(ctx, userID, page); err != nil {
			return err
		}
	}
	if page.Route == "/account" {
		if err := h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM product_reviews WHERE user_id=$1 AND status IN ('pending','published')`, userID).Scan(&page.ReviewCount); err != nil {
			return err
		}
	}
	return nil
}

func (h *LiveStorefrontHandler) loadNotificationPreferences(ctx context.Context, userID int64, page *viewmodels.CustomerPage) error {
	_, err := h.pool.Exec(ctx, `INSERT INTO notification_preferences (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID)
	if err != nil {
		return err
	}
	return h.pool.QueryRow(ctx, `
		SELECT np.order_updates, np.maker_messages, COALESCE(mp.email_marketing,FALSE), np.maker_stories
		FROM notification_preferences np LEFT JOIN marketing_preferences mp ON mp.user_id=np.user_id
		WHERE np.user_id=$1`, userID).Scan(
		&page.NotificationPreferences.OrderUpdates,
		&page.NotificationPreferences.MakerMessages,
		&page.NotificationPreferences.Offers,
		&page.NotificationPreferences.MakerStories,
	)
}

func (h *LiveStorefrontHandler) loadCustomerReviews(ctx context.Context, userID int64, page *viewmodels.CustomerPage) error {
	page.PendingReviews = make([]viewmodels.ProductReview, 0)
	rows, err := h.pool.Query(ctx, `
		SELECT DISTINCT p.id, o.id, p.name, p.slug, COALESCE(s.display_name,''),
		       COALESCE(NULLIF(NULLIF(p.image_url, ''), '/assets/images/product-unavailable.svg'),
		                (SELECT pm.public_url FROM product_media pm WHERE pm.product_id=p.id AND pm.status='ready' AND pm.visibility='public' AND pm.content_type LIKE 'image/%' ORDER BY pm.id DESC LIMIT 1), '')
		FROM orders o
		JOIN order_items oi ON oi.order_id=o.id
		JOIN product_variants pv ON pv.id=oi.variant_id
		JOIN products p ON p.id=pv.product_id
		JOIN seller_fulfillments sf ON sf.order_id=o.id AND sf.seller_id=p.seller_id AND sf.status='delivered'
		LEFT JOIN sellers s ON s.id=p.seller_id
		LEFT JOIN product_reviews pr ON pr.user_id=o.user_id AND pr.order_id=o.id AND pr.product_id=p.id
		WHERE o.user_id=$1 AND pr.id IS NULL
		ORDER BY o.id DESC, p.id`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var review viewmodels.ProductReview
		if err := rows.Scan(&review.ProductID, &review.OrderID, &review.ProductName, &review.ProductSlug, &review.SellerName, &review.ImageURL); err != nil {
			rows.Close()
			return err
		}
		page.PendingReviews = append(page.PendingReviews, review)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	page.WrittenReviews = make([]viewmodels.ProductReview, 0)
	rows, err = h.pool.Query(ctx, `
		SELECT pr.id, pr.product_id, COALESCE(pr.order_id,0), p.name, p.slug, COALESCE(s.display_name,''),
		       pr.rating, pr.title, pr.body, pr.status, pr.verified_purchase, pr.created_at,
		       COALESCE((SELECT array_agg(rp.photo_url ORDER BY rp.id) FROM review_photos rp WHERE rp.review_id=pr.id), ARRAY[]::text[])
		FROM product_reviews pr JOIN products p ON p.id=pr.product_id
		LEFT JOIN sellers s ON s.id=p.seller_id
		WHERE pr.user_id=$1 ORDER BY pr.created_at DESC, pr.id DESC`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var review viewmodels.ProductReview
		var created time.Time
		if err := rows.Scan(&review.ID, &review.ProductID, &review.OrderID, &review.ProductName, &review.ProductSlug, &review.SellerName, &review.Rating, &review.Title, &review.Body, &review.Status, &review.VerifiedPurchase, &created, &review.Photos); err != nil {
			return err
		}
		review.Created = created.Format("2 Jan 2006")
		page.WrittenReviews = append(page.WrittenReviews, review)
	}
	return rows.Err()
}

func (h *LiveStorefrontHandler) publishedProductReviews(ctx context.Context, productID int64) ([]viewmodels.ProductReview, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT pr.id, pr.rating, pr.title, pr.body, split_part(u.display_name,' ',1), pr.created_at, pr.verified_purchase,
		       COALESCE((SELECT array_agg(rp.photo_url ORDER BY rp.id) FROM review_photos rp WHERE rp.review_id=pr.id), ARRAY[]::text[])
		FROM product_reviews pr JOIN users u ON u.id=pr.user_id
		WHERE pr.product_id=$1 AND pr.status='published'
		ORDER BY pr.created_at DESC, pr.id DESC LIMIT 50`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]viewmodels.ProductReview, 0)
	for rows.Next() {
		var review viewmodels.ProductReview
		var created time.Time
		if err := rows.Scan(&review.ID, &review.Rating, &review.Title, &review.Body, &review.Author, &created, &review.VerifiedPurchase, &review.Photos); err != nil {
			return nil, err
		}
		review.Created = created.Format("2 Jan 2006")
		result = append(result, review)
	}
	return result, rows.Err()
}

func (h *LiveStorefrontHandler) saveNotificationPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.customerMutationActor(w, r)
	if !ok {
		return
	}
	preference := func(key string) bool {
		value := strings.TrimSpace(r.Form.Get(key))
		return value == "1" || value == "on" || value == "true"
	}
	orderUpdates, makerMessages := preference("order_updates"), preference("maker_messages")
	makerStories, offers := preference("maker_stories"), preference("offers")
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		http.Error(w, "preferences could not be saved", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `
		INSERT INTO notification_preferences (user_id,order_updates,maker_messages,maker_stories,updated_at)
		VALUES ($1,$2,$3,$4,NOW())
		ON CONFLICT (user_id) DO UPDATE SET order_updates=EXCLUDED.order_updates,
		maker_messages=EXCLUDED.maker_messages, maker_stories=EXCLUDED.maker_stories, updated_at=NOW()`,
		userID, orderUpdates, makerMessages, makerStories); err != nil {
		http.Error(w, "preferences could not be saved", http.StatusServiceUnavailable)
		return
	}
	var oldOffers bool
	_ = tx.QueryRow(r.Context(), `SELECT email_marketing FROM marketing_preferences WHERE user_id=$1`, userID).Scan(&oldOffers)
	if _, err = tx.Exec(r.Context(), `
		INSERT INTO marketing_preferences (user_id,email_marketing,updated_at) VALUES ($1,$2,NOW())
		ON CONFLICT (user_id) DO UPDATE SET email_marketing=EXCLUDED.email_marketing,updated_at=NOW()`, userID, offers); err != nil {
		http.Error(w, "preferences could not be saved", http.StatusServiceUnavailable)
		return
	}
	if oldOffers != offers {
		if _, err = tx.Exec(r.Context(), `INSERT INTO consent_records (user_id,purpose,policy_version,granted,source) VALUES ($1,'marketing','account-preferences-v1',$2,'account_notifications')`, userID, offers); err != nil {
			http.Error(w, "preferences could not be saved", http.StatusServiceUnavailable)
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		http.Error(w, "preferences could not be saved", http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, "/account/notifications?notice=Notification+preferences+saved", http.StatusSeeOther)
}

func (h *LiveStorefrontHandler) submitProductReview(w http.ResponseWriter, r *http.Request) {
	userID, csrf, authenticated := h.session(r)
	if !authenticated {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	if !h.customerRole(userID, r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var uploadedURLs []string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, 4*maxAvatarBytes+(1<<20))
		if err := r.ParseMultipartForm(4*maxAvatarBytes + (1 << 20)); err != nil {
			http.Error(w, "review photos must be up to 5 MiB each (max 4 photos)", http.StatusRequestEntityTooLarge)
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	providedToken := r.Header.Get("X-CSRF-Token")
	if providedToken == "" {
		providedToken = r.FormValue("csrf_token")
	}
	if subtle.ConstantTimeCompare([]byte(csrf), []byte(providedToken)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	productID, productErr := strconv.ParseInt(strings.TrimSpace(r.FormValue("product_id")), 10, 64)
	orderID, orderErr := strconv.ParseInt(strings.TrimSpace(r.FormValue("order_id")), 10, 64)
	rating, ratingErr := strconv.Atoi(strings.TrimSpace(r.FormValue("rating")))
	title, body := strings.TrimSpace(r.FormValue("title")), strings.TrimSpace(r.FormValue("body"))
	if productErr != nil || orderErr != nil || productID <= 0 || orderID <= 0 || ratingErr != nil || rating < 1 || rating > 5 || len([]rune(title)) < 2 || len([]rune(title)) > 120 || len([]rune(body)) < 10 || len([]rune(body)) > 2000 {
		http.Error(w, "provide a rating from 1 to 5, a title, and a review of 10 to 2000 characters", http.StatusUnprocessableEntity)
		return
	}
	if r.MultipartForm != nil && len(r.MultipartForm.File["photos"]) > 0 {
		writer, wOK := h.profileStorage.(ports.ObjectStorageWriter)
		if !wOK {
			http.Error(w, "review photo storage unavailable", http.StatusServiceUnavailable)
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
			norm, nErr := readAndNormalizeReviewPhoto(f)
			_ = f.Close()
			if nErr != nil {
				http.Error(w, nErr.Error(), http.StatusUnprocessableEntity)
				return
			}
			key, sErr := storeReviewPhoto(r.Context(), writer, userID, norm)
			if sErr != nil {
				http.Error(w, "review photo upload failed", http.StatusServiceUnavailable)
				return
			}
			uploadedURLs = append(uploadedURLs, "/api/v1/mobile/customer/reviews/photo?key="+url.QueryEscape(key))
		}
	}
	for _, photoURL := range r.Form["photos"] {
		photoURL = strings.TrimSpace(photoURL)
		if photoURL != "" && len(photoURL) < 500 {
			uploadedURLs = append(uploadedURLs, photoURL)
		}
	}
	if len(uploadedURLs) > 4 {
		uploadedURLs = uploadedURLs[:4]
	}

	var reviewID int64
	err := postgres.WithinTransaction(r.Context(), h.pool, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO product_reviews (product_id,user_id,order_id,rating,title,body,status,verified_purchase)
			SELECT $1,$2,$3,$4,$5,$6,'published',TRUE
			FROM orders o
			JOIN order_items oi ON oi.order_id=o.id
			JOIN product_variants pv ON pv.id=oi.variant_id
			JOIN products p ON p.id=pv.product_id
			JOIN seller_fulfillments sf ON sf.order_id=o.id AND sf.seller_id=p.seller_id AND sf.status='delivered'
			WHERE o.id=$3 AND o.user_id=$2 AND pv.product_id=$1
			ON CONFLICT DO NOTHING RETURNING id`, productID, userID, orderID, rating, title, body).Scan(&reviewID)
		if err != nil {
			return err
		}
		for _, photoURL := range uploadedURLs {
			if _, err := tx.Exec(ctx, `INSERT INTO review_photos (review_id, product_id, user_id, photo_url) VALUES ($1,$2,$3,$4)`, reviewID, productID, userID, photoURL); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE products p SET rating=COALESCE(review_stats.average_rating,0),
				review_count=COALESCE(review_stats.review_count,0), updated_at=NOW()
			FROM (SELECT ROUND(AVG(rating),1)::numeric(2,1) AS average_rating, COUNT(*)::integer AS review_count
			      FROM product_reviews WHERE product_id=$1 AND status='published') review_stats
			WHERE p.id=$1`, productID); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `INSERT INTO audit_logs (actor_id,action,resource_type,resource_id,request_id,metadata) VALUES ($1,'review.published','product_review',$2,$3,jsonb_build_object('product_id',$4::bigint,'rating',$5::int,'photos',$6::int))`,
			strconv.FormatInt(userID, 10), strconv.FormatInt(reviewID, 10), r.Header.Get("X-Request-ID"), productID, rating, len(uploadedURLs))
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && reviewID == 0) {
		http.Error(w, "a delivered purchase is required and each purchase can be reviewed once", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "review could not be saved", http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, "/account/reviews?notice=Review+published", http.StatusSeeOther)
}

func nonEmptyAddressLines(address viewmodels.Address) []string {
	parts := []string{address.Line1, address.Line2, address.City, address.State, address.PostalCode, address.CountryCode}
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

func customerPortalRoleLabel(roles []string) string {
	for _, role := range roles {
		if role == string(domainidentity.RoleCustomer) {
			return "Customer"
		}
	}
	return "Account"
}

func (h *LiveStorefrontHandler) customerSupportTickets(ctx context.Context, userID int64, customerName string, selected ...string) ([]viewmodels.CustomerSupportTicket, error) {
	var ticketID int64
	if len(selected) > 0 {
		ticketID, _ = strconv.ParseInt(selected[0], 10, 64)
	}
	rows, err := h.pool.Query(ctx, `SELECT t.id,t.ticket_number,t.subject,t.message,t.status,t.priority,t.created_at,COALESCE(o.order_number,'') FROM support_tickets t LEFT JOIN orders o ON o.id=t.order_id WHERE t.user_id=$1 AND ($2::bigint=0 OR t.id=$2) ORDER BY t.created_at DESC,t.id DESC LIMIT 100`, userID, ticketID)
	if err != nil {
		return nil, err
	}
	tickets := make([]viewmodels.CustomerSupportTicket, 0)
	for rows.Next() {
		var item viewmodels.CustomerSupportTicket
		var created time.Time
		if err := rows.Scan(&item.ID, &item.Number, &item.Subject, &item.InitialMessage, &item.Status, &item.Priority, &created, &item.OrderNumber); err != nil {
			rows.Close()
			return nil, err
		}
		item.Created = created.Format("2 Jan 2006, 15:04")
		item.Messages = append(item.Messages, viewmodels.CustomerSupportMessage{Author: customerName, Role: "You", Body: item.InitialMessage, Created: item.Created})
		if h.supportAttachments != nil {
			attachments, attachmentErr := h.supportAttachments.List(ctx, item.ID)
			if attachmentErr != nil {
				return nil, attachmentErr
			}
			item.Attachments = supportAttachmentViews(attachments)
			item.Messages[0].Attachments = supportAttachmentViews(filterSupportMessageAttachments(attachments, 0))
		}
		tickets = append(tickets, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for index := range tickets {
		messages, err := h.pool.Query(ctx, `SELECT m.id,u.display_name,m.author_role,m.body,m.created_at FROM support_ticket_messages m JOIN users u ON u.id=m.author_id WHERE m.ticket_id=$1 ORDER BY m.created_at,m.id`, tickets[index].ID)
		if err != nil {
			return nil, err
		}
		for messages.Next() {
			var messageID int64
			var author, authorRole, body string
			var created time.Time
			if err := messages.Scan(&messageID, &author, &authorRole, &body, &created); err != nil {
				messages.Close()
				return nil, err
			}
			role := "You"
			if authorRole == "admin" || authorRole == "super_admin" || authorRole == "support_agent" {
				role = "Company support"
			}
			message := viewmodels.CustomerSupportMessage{Author: author, Role: role, Body: body, Created: created.Format("2 Jan 2006, 15:04")}
			if h.supportAttachments != nil {
				attachments, attachmentErr := h.supportAttachments.List(ctx, tickets[index].ID)
				if attachmentErr != nil {
					messages.Close()
					return nil, attachmentErr
				}
				message.Attachments = supportAttachmentViews(filterSupportMessageAttachments(attachments, messageID))
			}
			tickets[index].Messages = append(tickets[index].Messages, message)
		}
		if err := messages.Err(); err != nil {
			messages.Close()
			return nil, err
		}
		messages.Close()
	}
	return tickets, nil
}

func supportAttachmentViews(attachments []domaincommerce.SupportAttachment) []viewmodels.CustomerSupportAttachment {
	views := make([]viewmodels.CustomerSupportAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		views = append(views, viewmodels.CustomerSupportAttachment{ID: strconv.FormatInt(attachment.ID, 10), FileName: attachment.FileName, ContentType: attachment.ContentType, Size: strconv.FormatInt(attachment.ByteSize, 10), URL: "/support/attachments/" + strconv.FormatInt(attachment.ID, 10)})
	}
	return views
}

func filterSupportMessageAttachments(attachments []domaincommerce.SupportAttachment, messageID int64) []domaincommerce.SupportAttachment {
	filtered := make([]domaincommerce.SupportAttachment, 0)
	for _, attachment := range attachments {
		if attachment.MessageID == messageID {
			filtered = append(filtered, attachment)
		}
	}
	return filtered
}

func (h *LiveStorefrontHandler) customerOrderView(ctx context.Context, order domaincommerce.OrderDetail) (viewmodels.Order, error) {
	displayStatus := order.Status
	if domaincommerce.PrepaidOrderConfirmed(order.Status, order.PaymentStatus, order.PaymentReview) {
		if stage := domaincommerce.AggregateFulfillmentStage(order.Fulfillments); stage != domaincommerce.FulfillmentPending {
			displayStatus = domaincommerce.FulfillmentProgress(order.Fulfillments)
		}
	}
	status := displayOrderStatus(displayStatus)
	payment := displayPaymentStatus(order.PaymentStatus, order.Status)
	view := viewmodels.Order{
		CanPay: order.CanPay, PaymentReview: order.PaymentReview, ContactName: order.Contact.RecipientName, ContactPhone: order.Contact.Phone,
		Shipments: order.Fulfillments,
		Number:    order.OrderNumber, Status: status, State: order.Status, Payment: payment, PaymentState: order.PaymentStatus,
		Date: order.CreatedAt.Format("2 Jan 2006"), Total: storefrontMoney(order.TotalCents),
		Subtotal: storefrontMoney(order.SubtotalCents), Shipping: storefrontMoney(order.ShippingCents), Discount: storefrontMoney(order.DiscountCents),
		CanCancel:        order.Status == "pending_payment" && !order.PaymentReview,
		WorkflowVersion:  order.WorkflowVersion,
		CanRequestReturn: order.Status == "delivered",
	}
	applyCheckoutPaymentDisplay(&view, order)
	view.Financial = order.PaymentSummary
	view.ItemProgress = order.ItemProgress
	if order.PaymentSummary != nil {
		view.Payment = displayPaymentStatus(order.PaymentSummary.DisplayStatus, order.Status)
	}
	if order.ProcessingStatus != "" {
		view.Status = displayOrderStatus(order.ProcessingStatus)
	}
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE((SELECT status FROM return_requests WHERE order_id = $1), '')`, order.ID).Scan(&view.ReturnStatus); err != nil {
		return viewmodels.Order{}, err
	}
	if view.CanRequestReturn {
		var eligible bool
		if e := h.pool.QueryRow(ctx, `SELECT COALESCE((policy_snapshot->>'standard_returns_allowed')::boolean,true) AND (COALESCE((policy_snapshot->>'return_days')::int,0)=0 OR delivered_at IS NULL OR delivered_at + make_interval(days=>COALESCE((policy_snapshot->>'return_days')::int,0))>=now()) FROM orders WHERE id=$1`, order.ID).Scan(&eligible); e != nil {
			return viewmodels.Order{}, e
		}
		view.CanRequestReturn = eligible
	}
	if view.ReturnStatus != "" {
		view.CanRequestReturn = false
	}
	if err := h.pool.QueryRow(ctx, `SELECT COALESCE((SELECT status FROM payment_refunds WHERE order_id=$1 ORDER BY id DESC LIMIT 1), '')`, order.ID).Scan(&view.RefundStatus); err != nil {
		return viewmodels.Order{}, err
	}
	view.CanRequestRefund = view.ReturnStatus == "received" && view.RefundStatus == "" && order.PaymentStatus == "captured" && (order.Status == "paid" || order.Status == "processing" || order.Status == "shipped" || order.Status == "delivered")
	rows, err := h.pool.Query(ctx, `
		SELECT oi.slug,oi.name,oi.unit_price_cents,oi.quantity,oi.sku,oi.line_total_cents,oi.image,COALESCE(s.display_name,'Independent maker')
        FROM order_product_display oi LEFT JOIN sellers s ON s.id=oi.seller_id
        WHERE oi.order_id = $1
		ORDER BY oi.id`, order.ID)
	if err != nil {
		return viewmodels.Order{}, err
	}
	defer rows.Close()
	view.Items = make([]viewmodels.CartItem, 0, len(order.Items))
	for rows.Next() {
		var slug, name, image, seller, sku string
		var cents, lineTotal int64
		var quantity int
		if err := rows.Scan(&slug, &name, &cents, &quantity, &sku, &lineTotal, &image, &seller); err != nil {
			return viewmodels.Order{}, err
		}
		if image == "" {
			image = "/assets/images/product-unavailable.svg"
		}
		product := viewmodels.Product{SKU: sku, Slug: slug, Name: name, Seller: seller, ImageURL: image, PriceCents: cents, Price: storefrontMoney(cents)}
		view.Items = append(view.Items, viewmodels.CartItem{LineTotalCents: lineTotal, Product: product, Quantity: quantity, Delivery: "See order tracking for delivery updates"})
	}
	return view, rows.Err()
}

func (h *LiveStorefrontHandler) customerReturns(ctx context.Context, userID int64) ([]viewmodels.Return, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT rr.id::text,
		       CASE WHEN pr.status = 'processed' THEN 'Refunded'
	            WHEN rr.status = 'pending' THEN 'Pending review'
	            WHEN rr.status = 'approved' THEN 'Approved'
	            WHEN rr.status = 'received' THEN 'Item received'
	            WHEN rr.status = 'rejected' THEN 'Declined'
	            ELSE INITCAP(REPLACE(rr.status, '_', ' ')) END,
		       rr.reason, TO_CHAR(rr.created_at, 'DD Mon YYYY'),
		       COALESCE((SELECT oi.product_name FROM order_items oi WHERE oi.order_id = o.id ORDER BY oi.id LIMIT 1), 'Order return'),
		       COALESCE((SELECT COALESCE(NULLIF(NULLIF(p.image_url, ''), '/assets/images/product-unavailable.svg'),
		                (SELECT pm.public_url FROM product_media pm WHERE pm.product_id=p.id AND pm.status='ready' AND pm.visibility='public' AND pm.content_type LIKE 'image/%' ORDER BY pm.id DESC LIMIT 1), '')
		        FROM order_items oi JOIN product_variants v ON v.id = oi.variant_id JOIN products p ON p.id = v.product_id WHERE oi.order_id = o.id ORDER BY oi.id LIMIT 1), '/assets/images/product-unavailable.svg'),
		       o.order_number, o.total_cents, rr.status
		FROM return_requests rr
		JOIN orders o ON o.id = rr.order_id
		LEFT JOIN payment_refunds pr ON pr.order_id = o.id
		WHERE rr.user_id = $1
		ORDER BY rr.created_at DESC, rr.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	returns := make([]viewmodels.Return, 0)
	for rows.Next() {
		var item viewmodels.Return
		var state string
		var cents int64
		if err := rows.Scan(&item.ID, &item.Status, &item.Reason, &item.Requested, &item.ProductName, &item.ImageURL, &item.OrderNumber, &cents, &state); err != nil {
			return nil, err
		}
		item.Amount = storefrontMoney(cents)
		item.CanPrintLabel = state == "approved" || state == "received"
		returns = append(returns, item)
	}
	return returns, rows.Err()
}

func (h *LiveStorefrontHandler) customerPaymentActivity(ctx context.Context, userID int64) ([]viewmodels.PaymentActivity, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(pa.provider_payment_id, ''), NULLIF(pa.provider_order_id, ''), o.order_number),
		       pa.amount_cents, pa.currency, pa.provider, o.order_number, CASE WHEN pa.refunded_amount_cents>0 AND pa.refunded_amount_cents<pa.amount_cents THEN 'partially_refunded' ELSE pa.status END, pa.created_at,CASE WHEN pa.status='refunded' AND pa.refunded_amount_cents=0 THEN pa.amount_cents ELSE pa.refunded_amount_cents END
		FROM payment_attempts pa
		JOIN orders o ON o.id = pa.order_id
		WHERE o.user_id = $1
		ORDER BY pa.created_at DESC, pa.id DESC
		LIMIT 20`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	activities := make([]viewmodels.PaymentActivity, 0)
	for rows.Next() {
		var item viewmodels.PaymentActivity
		var cents, refunded int64
		var currency, provider, status string
		var createdAt time.Time
		if err := rows.Scan(&item.Reference, &cents, &currency, &provider, &item.OrderNumber, &status, &createdAt, &refunded); err != nil {
			return nil, err
		}
		item.Amount = storefrontMoney(cents)
		item.Refunded = storefrontMoney(refunded)
		if status == "captured" || status == "partially_refunded" || status == "refunded" {
			item.Net = storefrontMoney(cents - refunded)
		}
		item.Date = createdAt.Format("2 Jan 2006")
		item.Method = strings.ToUpper(provider) + " · " + currency
		item.Status = strings.ToUpper(status[:1]) + strings.ReplaceAll(status[1:], "_", " ")
		activities = append(activities, item)
	}
	return activities, rows.Err()
}

func displayOrderStatus(status string) string {
	switch status {
	case "pending_payment", "awaiting_payment":
		return "Awaiting payment"
	case "confirmed":
		return "Confirmed"
	case "completed":
		return "Completed"
	case "payment_failed":
		return "Payment failed"
	case "paid":
		return "Confirmed"
	case "partially_shipped":
		return "Partially shipped"
	case "partially_delivered":
		return "Partially delivered"
	case "processing":
		return "Processing"
	case "packing":
		return "Packing"
	case "shipped":
		return "Shipped"
	case "out_for_delivery":
		return "Ready to deliver"
	case "delivered":
		return "Delivered"
	case "cancelled":
		return "Cancelled"
	case "refunded":
		return "Refunded"
	default:
		return "Order received"
	}
}

func displayPaymentStatus(paymentStatus, orderStatus string) string {
	if paymentStatus != "" {
		return strings.ToUpper(paymentStatus[:1]) + strings.ReplaceAll(paymentStatus[1:], "_", " ")
	}
	switch orderStatus {
	case "pending_payment":
		return "Payment pending"
	case "payment_failed":
		return "Failed"
	case "refunded":
		return "Refunded"
	case "cancelled":
		return "Cancelled"
	default:
		return "Payment unverified"
	}
}

func applyCheckoutPaymentDisplay(view *viewmodels.Order, detail domaincommerce.OrderDetail) {
	view.CreditCents = detail.CreditCents
	view.CreditUsed = storefrontMoney(detail.CreditCents)
	view.CashPaid = storefrontMoney(detail.TotalCents - detail.CreditCents)

	view.PaymentExpired = detail.PaymentExpired
	view.PaymentInProgress = detail.PaymentInProgress
	view.PaymentCreationPending = detail.PaymentCreationPending
	view.PaymentCreationReview = detail.PaymentCreationReview
	switch {
	case detail.PaymentReview:
		view.Status, view.Payment = "Payment under review", "Payment received — under review"
	case detail.Status == "refunded":
		view.Payment = "Payment refunded"
	case detail.Status == "cancelled":
		view.Payment = "Cancelled"
	case view.Confirmed():
		return
	case detail.PaymentExpired:
		view.Status, view.Payment = "Payment window expired", "Payment window expired"
	case detail.PaymentCreationReview:
		view.Status, view.Payment = "Payment setup under review", "Payment setup under review"
	case detail.PaymentCreationPending:
		view.Status, view.Payment = "Checking payment setup", "Checking payment setup"
	case detail.PaymentInProgress:
		view.Status, view.Payment = "Awaiting payment", "Awaiting payment confirmation"
	case detail.PaymentStatus == "failed":
		view.Status, view.Payment = "Payment failed", "Payment failed"
	case detail.Status == "pending_payment":
		view.Payment = "Payment pending"
	}
}

func (h *LiveStorefrontHandler) products(ctx context.Context, path, query, category, sortMode string) ([]viewmodels.Product, error) {
	var source []domaincatalog.Product
	var err error
	if domaincommerce.DeliveryCountry(ctx) == "US" || path == "/search" || query != "" || category != "" || sortMode != "" {
		searchSort := map[string]string{"price-asc": applicationcatalog.SearchSortPriceAsc, "price-desc": applicationcatalog.SearchSortPriceDesc, "newest": applicationcatalog.SearchSortNewest}[sortMode]
		source, _, _, err = h.search.SearchWithFilters(ctx, ports.ProductSearchOptions{Query: query, CategorySlug: categoryForSearch(category), Sort: searchSort, Limit: 48, DestinationCountry: domaincommerce.DeliveryCountry(ctx)})
	} else {
		source, err = h.catalog.List(ctx, "", 48)
	}
	if err != nil {
		return nil, err
	}
	if category == "offers" {
		offerProducts := make([]domaincatalog.Product, 0, len(source))
		for _, product := range source {
			if product.HasCompareAt && product.CompareAtCents > product.PriceCents {
				offerProducts = append(offerProducts, product)
			}
		}
		source = offerProducts
	}
	return h.productViews(ctx, source), nil
}

func (h *LiveStorefrontHandler) productViews(ctx context.Context, source []domaincatalog.Product) []viewmodels.Product {
	result := make([]viewmodels.Product, 0, len(source))
	sellerNames := h.sellerNames(ctx, source)
	for _, product := range source {
		view := liveProduct(product, "")
		if rev, ok := storefront.Current(ctx); ok {
			for _, c := range rev.Config.Categories {
				if c.Slug == product.CategorySlug {
					view.Category = c.Name
					break
				}
			}
		}
		if seller := sellerNames[product.Slug]; seller != "" {
			view.Seller = identity.DisplayName(seller)
			view.SellerSlug = liveSlug(seller)
		}
		result = append(result, view)
	}
	return result
}

func listingPage(raw string) int {
	page, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || page < 1 {
		return 1
	}
	if page > 417 {
		return 417
	}
	return page
}

func hasQueryValue(values []string, selected string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), selected) {
			return true
		}
	}
	return false
}

func categoryForSearch(category string) string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "offers":
		return ""
	case "sarees":
		return "textiles"
	default:
		return category
	}
}

func (h *LiveStorefrontHandler) searchSuggestions(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) < 2 {
		h.render(w, r, pages.SearchSuggestions(nil, query))
		return
	}
	source, _, _, err := h.search.SearchWithFilters(r.Context(), ports.ProductSearchOptions{Query: query, Limit: 6, DestinationCountry: storefrontCountry(r), SkipFacets: true})
	products := h.productViews(r.Context(), source)
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Search is temporarily unavailable.")
		return
	}
	page := viewmodels.CustomerPage{Query: query, Products: products}
	h.render(w, r, pages.SearchSuggestions(page.Products, query))
}

func (h *LiveStorefrontHandler) sellerFollowed(ctx context.Context, userID, sellerID int64) bool {
	if h.pool == nil || userID <= 0 || sellerID <= 0 {
		return false
	}
	var following bool
	if err := h.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM seller_follows WHERE user_id=$1 AND seller_id=$2)`, userID, sellerID).Scan(&following); err != nil {
		return false
	}
	return following
}

func (h *LiveStorefrontHandler) sellerFollowMutation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	userID, csrf, authenticated := h.session(r)
	slug := strings.Trim(strings.TrimPrefix(r.URL.Path, "/ui/seller-follow/"), "/")
	if !authenticated {
		next := "/makers/" + url.PathEscape(slug)
		http.Redirect(w, r, "/login?next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	if !h.customerRole(userID, r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if subtle.ConstantTimeCompare([]byte(csrf), []byte(r.FormValue("csrf_token"))) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var sellerID int64
	for _, seller := range h.sellers(r.Context()) {
		if seller.Slug == slug {
			sellerID = seller.ID
			break
		}
	}
	if sellerID == 0 {
		http.NotFound(w, r)
		return
	}
	switch r.FormValue("intent") {
	case "follow":
		_, err := h.pool.Exec(r.Context(), `INSERT INTO seller_follows (user_id,seller_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, userID, sellerID)
		if err != nil {
			http.Error(w, "seller follow could not be saved", http.StatusServiceUnavailable)
			return
		}
	case "unfollow":
		if _, err := h.pool.Exec(r.Context(), `DELETE FROM seller_follows WHERE user_id=$1 AND seller_id=$2`, userID, sellerID); err != nil {
			http.Error(w, "seller follow could not be removed", http.StatusServiceUnavailable)
			return
		}
	default:
		http.Error(w, "invalid seller follow action", http.StatusUnprocessableEntity)
		return
	}
	http.Redirect(w, r, "/makers/"+url.PathEscape(slug), http.StatusSeeOther)
}

func (h *LiveStorefrontHandler) productAlertMutation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	userID, csrf, authenticated := h.session(r)
	slug := strings.Trim(strings.TrimPrefix(r.URL.Path, "/ui/product-alert/"), "/")
	if !authenticated {
		http.Redirect(w, r, "/login?next="+url.QueryEscape("/products/"+url.PathEscape(slug)), http.StatusSeeOther)
		return
	}
	if !h.customerRole(userID, r) || subtle.ConstantTimeCompare([]byte(csrf), []byte(r.FormValue("csrf_token"))) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var productID int64
	if err := h.pool.QueryRow(r.Context(), `SELECT id FROM products WHERE slug=$1 AND status='approved'`, slug).Scan(&productID); err != nil {
		http.NotFound(w, r)
		return
	}
	if r.FormValue("intent") == "unsubscribe" {
		if _, err := h.pool.Exec(r.Context(), `DELETE FROM customer_product_alerts WHERE user_id=$1 AND product_id=$2 AND alert_kind='stock'`, userID, productID); err != nil {
			http.Error(w, "stock alert could not be removed", http.StatusServiceUnavailable)
			return
		}
	} else {
		if _, err := h.pool.Exec(r.Context(), `
			INSERT INTO customer_product_alerts(user_id, product_id, alert_kind, active, updated_at)
			VALUES($1,$2,'stock',true,now())
			ON CONFLICT(user_id,product_id,alert_kind) DO UPDATE SET active=true, updated_at=now()`, userID, productID); err != nil {
			http.Error(w, "stock alert could not be saved", http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"ok":true}`)
}

func (h *LiveStorefrontHandler) uiMutation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	userID, csrf, authenticated := h.session(r)
	guestHash := ""
	if !authenticated {
		if !strings.HasPrefix(r.URL.Path, "/ui/cart/") {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		guestToken := ensureGuestCartCookie(w, r)
		if guestToken == "" {
			http.Error(w, "Guest cart could not be secured", http.StatusInternalServerError)
			return
		}
		if _, err := r.Cookie(guestCartCookieName); err != nil {
			r.AddCookie(&http.Cookie{Name: guestCartCookieName, Value: guestToken})
		}
		guestHash = guestCartHash(r)
		csrf, _ = h.ensureAnonymousCSRF(w, r)
	}
	providedCSRF := r.Header.Get("X-CSRF-Token")
	if providedCSRF == "" {
		providedCSRF = r.FormValue("csrf_token")
	}
	if subtle.ConstantTimeCompare([]byte(csrf), []byte(providedCSRF)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	slug := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/ui/cart/"), "/ui/wishlist/")
	var productID, variantID int64
	requestedVariantID := int64(0)
	if raw := r.FormValue("variant_id"); raw != "" {
		requestedVariantID, _ = strconv.ParseInt(raw, 10, 64)
		if requestedVariantID <= 0 {
			http.Error(w, "invalid product option", http.StatusUnprocessableEntity)
			return
		}
	}
	variantQuery := `SELECT p.id,v.id FROM products p JOIN product_variants v ON v.product_id=p.id AND v.status='active' LEFT JOIN inventory_stock i ON i.variant_id=v.id WHERE p.slug=$1 AND p.status='approved' ORDER BY (COALESCE(i.available_quantity,0)>0) DESC,v.id LIMIT 1`
	variantArgs := []any{slug}
	if requestedVariantID > 0 {
		remove := strings.HasPrefix(r.URL.Path, "/ui/cart/") && r.FormValue("remove") == "true" && r.FormValue("intent") != "buy"
		variantQuery = `SELECT p.id,v.id FROM products p JOIN product_variants v ON v.product_id=p.id WHERE p.slug=$1 AND v.id=$2 AND ($3 OR (p.status='approved' AND v.status='active'))`
		variantArgs = append(variantArgs, requestedVariantID, remove)
	}
	if err := h.pool.QueryRow(r.Context(), variantQuery, variantArgs...).Scan(&productID, &variantID); err != nil {
		if requestedVariantID > 0 {
			http.Error(w, "invalid product option", http.StatusUnprocessableEntity)
			return
		}
		http.NotFound(w, r)
		return
	}
	removing := (strings.HasPrefix(r.URL.Path, "/ui/wishlist/") && r.FormValue("source") == "wishlist") || (strings.HasPrefix(r.URL.Path, "/ui/cart/") && r.FormValue("remove") == "true" && r.FormValue("intent") != "buy")
	if storefrontCountry(r) == "US" && !removing {
		if _, err := h.catalog.GetForCountry(r.Context(), slug, "US"); err != nil {
			http.Error(w, "Unavailable for US delivery", http.StatusUnprocessableEntity)
			return
		}
	}
	if strings.HasPrefix(r.URL.Path, "/ui/wishlist/") {
		source := r.FormValue("source")
		if source == "cart" {
			if _, err := h.cart.MoveToWishlist(r.Context(), userID, variantID, productID); err != nil {
				http.Error(w, "wishlist update failed", http.StatusUnprocessableEntity)
				return
			}
			page, _ := h.page(r)
			h.render(w, r, pages.CartUpdate(page))
			return
		}
		if source == "wishlist" {
			if err := h.cart.RemoveWishlist(r.Context(), userID, productID); err != nil {
				http.Error(w, "wishlist update failed", http.StatusUnprocessableEntity)
				return
			}
			page, _ := h.page(r)
			if r.FormValue("context") == "product-card" {
				product, _ := h.catalog.GetForCountry(r.Context(), slug, storefrontCountry(r))
				productView := liveProduct(product, csrf)
				productView.Saved = false
				productView.Seller = h.sellerName(r.Context(), slug)
				variants, variantsErr := h.customerProductVariants(r, slug)
				if variantsErr != nil {
					h.renderError(w, http.StatusServiceUnavailable, "Product options could not be loaded. Refresh to see your saved wishlist.")
					return
				}
				projectCustomerVariantPrices(variants, productView)
				productView.Variants = variants
				h.render(w, r, components.WishlistMutation(page, productView, false, r.FormValue("card_actions") != "false"))
				return
			}
			h.render(w, r, pages.WishlistGridMutation(page))
			return
		}
		if err := h.cart.AddWishlist(r.Context(), userID, productID); err != nil {
			http.Error(w, "wishlist update failed", http.StatusUnprocessableEntity)
			return
		}
		page, _ := h.page(r)
		product, _ := h.catalog.GetForCountry(r.Context(), slug, storefrontCountry(r))
		productView := liveProduct(product, csrf)
		productView.Saved = true
		productView.Seller = h.sellerName(r.Context(), slug)
		variants, variantsErr := h.customerProductVariants(r, slug)
		if variantsErr != nil {
			h.renderError(w, http.StatusServiceUnavailable, "Product options could not be loaded. Refresh to see your saved wishlist.")
			return
		}
		projectCustomerVariantPrices(variants, productView)
		productView.Variants = variants
		h.render(w, r, components.WishlistMutation(page, productView, false, r.FormValue("card_actions") != "false"))
		return
	}
	quantity := int64(1)
	if raw := r.FormValue("quantity"); raw != "" {
		quantity, _ = strconv.ParseInt(raw, 10, 64)
	}
	if r.FormValue("intent") == "buy" {
		if h.policyCheckout && !h.checkoutEnabled {
			http.Error(w, "Checkout is temporarily unavailable. Your cart is saved.", http.StatusServiceUnavailable)
			return
		}
		if !authenticated {
			http.Redirect(w, r, "/login?next="+url.QueryEscape("/products/"+slug), 303)
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			key = r.FormValue("idempotency_key")
		}
		if key == "" {
			key = editorID()
		}
		intent, err := h.cart.CreateCheckoutIntent(r.Context(), userID, variantID, quantity, key)
		if err != nil {
			http.Error(w, "This option is unavailable or exceeds current stock. Check your selection.", 422)
			return
		}
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", "/checkout?intent="+intent.ID)
		} else {
			http.Redirect(w, r, "/checkout?intent="+intent.ID, 303)
		}
		return
	}
	if raw := r.FormValue("delta"); raw != "" {
		delta, _ := strconv.ParseInt(raw, 10, 64)
		cart, cartErr := h.cart.GetOrCreate(r.Context(), userID, guestHash)
		if cartErr == nil {
			quantity = 1 + delta
			for _, item := range cart.Items {
				if item.VariantID == variantID {
					quantity = int64(item.Quantity) + delta
				}
			}
		}
	}
	if r.FormValue("remove") == "true" {
		quantity = 0
	}
	var err error
	if quantity <= 0 {
		_, err = h.cart.Remove(r.Context(), userID, guestHash, variantID)
	} else if r.FormValue("delta") != "" {
		_, err = h.cart.Update(r.Context(), userID, guestHash, variantID, quantity)
	} else {
		_, err = h.cart.Add(r.Context(), userID, guestHash, variantID, quantity)
	}
	if err != nil {
		http.Error(w, "cart update failed", http.StatusUnprocessableEntity)
		return
	}
	if r.FormValue("delta") == "" && r.FormValue("remove") != "true" {
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", "/cart")
		} else {
			http.Redirect(w, r, "/cart", 303)
		}
		return
	}
	page, pageErr := h.page(r)
	if pageErr != nil {
		http.Error(w, "Cart saved. Refresh the page to see the updated cart.", http.StatusInternalServerError)
		return
	}
	if r.Header.Get("HX-Target") == "cart-layout" {
		h.render(w, r, pages.CartUpdate(page))
		return
	}
	h.render(w, r, components.CartMutation(page))
}

func (h *LiveStorefrontHandler) liveCart(ctx context.Context, userID int64, guestHash, csrf string) ([]viewmodels.CartItem, error) {
	cart, err := h.cart.GetOrCreate(ctx, userID, guestHash)
	if err != nil {
		return nil, err
	}
	return h.liveCartViews(ctx, cart, csrf)
}

func (h *LiveStorefrontHandler) liveCartViews(ctx context.Context, cart domaincommerce.Cart, csrf string) ([]viewmodels.CartItem, error) {
	items := make([]viewmodels.CartItem, 0, len(cart.Items))
	for _, item := range cart.Items {
		var product domaincatalog.Product
		var err error
		if !item.ListingUnavailable {
			product, err = h.catalog.GetForCountry(ctx, item.ProductSlug, domaincommerce.DeliveryCountry(ctx))
		}
		if item.ListingUnavailable || errors.Is(err, applicationcatalog.ErrProductNotFound) {
			items = append(items, viewmodels.CartItem{
				ListingUnavailable: true, CheckoutBlocked: true, VariantName: item.VariantName, Quantity: item.Quantity,
				Product:  viewmodels.Product{Slug: item.ProductSlug, Name: item.ProductName, VariantID: item.VariantID, Badge: "Unavailable", ImageURL: "/assets/images/product-unavailable.svg"},
				Delivery: "Remove unavailable items to check delivery.",
			})
			continue
		}

		if err != nil {
			return nil, err
		}
		productView := liveProduct(product, csrf)
		productView.Seller = h.sellerName(ctx, product.Slug)
		productView.VariantID = item.VariantID
		productView.SKU = item.SKU
		if product.Currency != "USD" {
			productView.PriceCents = item.UnitPriceCents
			productView.Price = storefrontMoney(item.UnitPriceCents)
		}
		productView.Available = item.Available
		productView.InStock = item.Available > 0
		productView.Badge = map[bool]string{true: "In stock", false: "Sold out"}[productView.InStock]
		delivery := productView.DeliveryLabel
		if strings.TrimSpace(delivery) == "" {
			delivery = "Delivery estimate unavailable"
		}
		items = append(items, viewmodels.CartItem{Product: productView, VariantName: item.VariantName, Quantity: item.Quantity, Delivery: delivery,
			CheckoutBlocked: item.CheckoutBlocked || h.policyCheckout && !h.checkoutEnabled})
	}
	return items, nil
}

func liveCartCount(items []viewmodels.CartItem) int {
	count := 0
	for _, item := range items {
		count += item.Quantity
	}
	return count
}

func (h *LiveStorefrontHandler) liveWishlist(ctx context.Context, userID int64, csrf string, renderGrid bool) ([]viewmodels.Product, error) {
	items, err := h.cart.ListWishlist(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]viewmodels.Product, 0, len(items))
	// Hearts and counts only need the saved slugs. WishlistGrid renders six cards.
	for index, item := range items {
		if domaincommerce.DeliveryCountry(ctx) != "US" && (!renderGrid || index >= 6) {
			result = append(result, viewmodels.Product{ID: item.ProductID, Slug: item.Slug})
			continue
		}
		product, err := h.catalog.GetForCountry(ctx, item.Slug, domaincommerce.DeliveryCountry(ctx))
		if errors.Is(err, applicationcatalog.ErrProductNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !renderGrid || len(result) >= 6 {
			result = append(result, viewmodels.Product{ID: item.ProductID, Slug: item.Slug})
			continue
		}
		productView := liveProduct(product, csrf)
		productView.Seller = h.sellerName(ctx, product.Slug)
		result = append(result, productView)
	}
	return result, nil
}

func markSavedProducts(page *viewmodels.CustomerPage) {
	saved := make(map[string]struct{}, len(page.SavedProducts))
	for _, product := range page.SavedProducts {
		saved[product.Slug] = struct{}{}
	}
	for _, products := range [][]viewmodels.Product{page.Products, page.HomeNewArrivals, page.HomeCategoryProducts, page.HomeGifts} {
		for index := range products {
			_, products[index].Saved = saved[products[index].Slug]
		}
	}
	if page.Product.Slug != "" {
		_, page.Product.Saved = saved[page.Product.Slug]
	}
}

func (h *LiveStorefrontHandler) session(r *http.Request) (int64, string, bool) {
	if h.sessions == nil {
		return 0, "", false
	}
	cookie, err := r.Cookie("wecratfs_session")
	if err != nil {
		return 0, "", false
	}
	record, err := h.sessions.Get(r.Context(), cookie.Value)
	if err != nil {
		return 0, "", false
	}
	return record.UserID, record.CSRFToken, true
}

func (h *LiveStorefrontHandler) customerRole(userID int64, r *http.Request) bool {
	if h.pool == nil || userID <= 0 {
		return false
	}
	var allowed bool
	err := h.pool.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM user_roles WHERE user_id=$1 AND role_slug='customer')`, userID).Scan(&allowed)
	return err == nil && allowed
}

func (h *LiveStorefrontHandler) userRoles(r *http.Request, userID int64) []domainidentity.Role {
	if h.pool == nil || userID <= 0 {
		return nil
	}
	rows, err := h.pool.Query(r.Context(), `SELECT role_slug FROM user_roles WHERE user_id=$1 ORDER BY role_slug`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var roles []domainidentity.Role
	for rows.Next() {
		var role string
		if rows.Scan(&role) == nil {
			roles = append(roles, domainidentity.Role(role))
		}
	}
	return roles
}

type publicStorefrontDirectory struct {
	categories []viewmodels.Category
	sellers    []viewmodels.Seller
	brands     []viewmodels.Brand
}

// Share only overlapping public lookups. Never cache stock between requests or
// let a shopper's follow state mutate the directory returned to another shopper.
func (h *LiveStorefrontHandler) storefrontDirectory(ctx context.Context) (publicStorefrontDirectory, error) {
	country := domaincommerce.DeliveryCountry(ctx)
	result := h.publicDirectory.DoChan("directory:"+country, func() (any, error) {
		lookup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if country == "US" {
			lookup = domaincommerce.WithDeliveryCountry(lookup, country)
		}
		data := publicStorefrontDirectory{h.categories(lookup), h.sellers(lookup), h.brands(lookup)}
		return data, lookup.Err()
	})
	select {
	case <-ctx.Done():
		return publicStorefrontDirectory{}, ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return publicStorefrontDirectory{}, r.Err
		}
		data := r.Val.(publicStorefrontDirectory)
		if r.Shared {
			data.categories = slices.Clone(data.categories)
			data.sellers = slices.Clone(data.sellers)
			data.brands = slices.Clone(data.brands)
		}
		return data, nil
	}
}

// Scope directory counts and representative photography before grouping.
func marketProducts(ctx context.Context) string {
	if domaincommerce.DeliveryCountry(ctx) != "US" {
		return ""
	}
	return `WITH products AS (SELECT p.* FROM products p JOIN international_product_listings l ON l.product_id=p.id
 JOIN sellers s ON s.id=p.seller_id AND s.status='active'
 WHERE l.country_code='US' AND l.status='approved' AND l.retail_currency='USD' AND l.retail_price_minor>0
 AND EXISTS(SELECT 1 FROM international_commerce_settings WHERE singleton AND us_enabled)) `
}

func (h *LiveStorefrontHandler) categories(ctx context.Context) []viewmodels.Category {
	rows, err := h.pool.Query(ctx, marketProducts(ctx)+`SELECT c.slug,c.name,c.image_url,c.display_order,c.show_in_navigation,
 COUNT(e.product_id), COUNT(e.product_id) FILTER (WHERE e.stocked)
 FROM categories c LEFT JOIN (
 SELECT pc.category_slug, p.id AS product_id, bool_or(i.available_quantity>0 AND sd.product_id IS NOT NULL) AS stocked
 FROM product_categories pc
 JOIN products p ON p.id=pc.product_id AND p.status='approved'
 JOIN sellers s ON s.id=p.seller_id AND s.status='active'
 LEFT JOIN product_search_documents sd ON sd.product_id=p.id
 LEFT JOIN product_variants v ON v.product_id=p.id AND v.status='active'
 LEFT JOIN inventory_stock i ON i.variant_id=v.id
 GROUP BY pc.category_slug,p.id
 ) e ON e.category_slug=c.slug
 GROUP BY c.slug,c.name,c.image_url,c.display_order,c.show_in_navigation
 ORDER BY c.display_order,c.slug`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := []viewmodels.Category{}
	for rows.Next() {
		var c viewmodels.Category
		if err := rows.Scan(&c.Slug, &c.Name, &c.ImageURL, &c.DisplayOrder, &c.ShowInNavigation, &c.Products, &c.InStock); err != nil {
			return nil
		}
		result = append(result, c)
	}
	return result
}

func (h *LiveStorefrontHandler) sellers(ctx context.Context) []viewmodels.Seller {
	rows, err := h.pool.Query(ctx, marketProducts(ctx)+`SELECT s.id,s.display_name,s.status,
		(SELECT COUNT(*) FROM products p WHERE p.seller_id=s.id AND p.status='approved'),
		COALESCE((SELECT ROUND(AVG(pr.rating),1)::text FROM product_reviews pr JOIN products rp ON rp.id=pr.product_id WHERE rp.seller_id=s.id AND rp.status='approved' AND pr.status='published'),''),
		COALESCE((SELECT image_url FROM products WHERE seller_id=s.id AND status='approved' ORDER BY id LIMIT 1),'')
		 ,s.public_location,s.public_story,s.public_technique,s.public_portrait
 FROM sellers s WHERE s.status='active' AND EXISTS (SELECT 1 FROM products public_product WHERE public_product.seller_id=s.id AND public_product.status='approved') ORDER BY s.display_name`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := make([]viewmodels.Seller, 0)
	for rows.Next() {
		var id int64
		var name, status, rating, image, location, story, technique, portrait string
		var count int
		if rows.Scan(&id, &name, &status, &count, &rating, &image, &location, &story, &technique, &portrait) == nil {
			result = append(result, viewmodels.Seller{ID: id, Slug: liveSlug(name), Name: identity.DisplayName(name), Status: status, Rating: rating, ImageURL: image, Products: count, Location: location, Description: identity.DisplayName(story), Technique: technique, PortraitURL: portrait})
		}
	}
	return result
}

func (h *LiveStorefrontHandler) brands(ctx context.Context) []viewmodels.Brand {
	rows, err := h.pool.Query(ctx, marketProducts(ctx)+`SELECT b.slug,b.name,COUNT(p.id),COALESCE((SELECT image_url FROM products WHERE brand_slug=b.slug AND status='approved' ORDER BY id LIMIT 1),'') FROM brands b LEFT JOIN products p ON p.brand_slug=b.slug AND p.status='approved' GROUP BY b.slug,b.name ORDER BY b.name`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := make([]viewmodels.Brand, 0)
	for rows.Next() {
		var item viewmodels.Brand
		if rows.Scan(&item.Slug, &item.Name, &item.Products, &item.ImageURL) == nil {
			if domaincommerce.DeliveryCountry(ctx) == "US" && item.Products == 0 {
				continue
			}
			item.Name = identity.DisplayName(item.Name)
			item.Tagline = "Made by independent Indian makers"
			item.Description = "A live maker brand on Weevcrafts."
			item.Location = "India"
			result = append(result, item)
		}
	}
	return result
}

func (h *LiveStorefrontHandler) sellerNames(ctx context.Context, products []domaincatalog.Product) map[string]string {
	result := make(map[string]string, len(products))
	if len(products) == 0 {
		return result
	}
	slugs := make([]string, 0, len(products))
	for _, product := range products {
		slugs = append(slugs, product.Slug)
	}
	rows, err := h.pool.Query(ctx, `SELECT p.slug,s.display_name FROM products p LEFT JOIN sellers s ON s.id=p.seller_id WHERE p.slug=ANY($1::text[])`, slugs)
	if err != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		var seller *string
		if rows.Scan(&slug, &seller) == nil && seller != nil {
			result[slug] = *seller
		}
	}
	return result
}

func (h *LiveStorefrontHandler) sellerName(ctx context.Context, slug string) string {
	var seller string
	_ = h.pool.QueryRow(ctx, `SELECT COALESCE(s.display_name,'') FROM products p LEFT JOIN sellers s ON s.id=p.seller_id WHERE p.slug=$1`, slug).Scan(&seller)
	return identity.DisplayName(seller)
}

func (h *LiveStorefrontHandler) productsForBrand(ctx context.Context, slug, csrf string) ([]viewmodels.Product, error) {
	var brandSlug string
	if err := h.pool.QueryRow(ctx, `SELECT slug FROM brands WHERE slug=$1 OR lower(name)=lower($1) LIMIT 1`, slug).Scan(&brandSlug); err != nil {
		return []viewmodels.Product{}, nil
	}
	rows, err := h.pool.Query(ctx, marketProducts(ctx)+`SELECT slug FROM products WHERE brand_slug=$1 AND status='approved' ORDER BY featured_rank,id LIMIT 48`, brandSlug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []viewmodels.Product
	for rows.Next() {
		var productSlug string
		if err := rows.Scan(&productSlug); err != nil {
			return nil, err
		}
		product, err := h.catalog.GetForCountry(ctx, productSlug, domaincommerce.DeliveryCountry(ctx))
		if err != nil {
			continue
		}
		view := liveProduct(product, csrf)
		view.Seller = h.sellerName(ctx, productSlug)
		view.SellerSlug = liveSlug(view.Seller)
		result = append(result, view)
	}
	return result, rows.Err()
}

func (h *LiveStorefrontHandler) productsForSeller(ctx context.Context, slug, csrf, sortMode string) ([]viewmodels.Product, error) {
	rows, err := h.pool.Query(ctx, marketProducts(ctx)+`SELECT p.slug,s.display_name FROM products p JOIN sellers s ON s.id=p.seller_id
		LEFT JOIN LATERAL (SELECT pv.price_cents FROM product_variants pv WHERE pv.product_id=p.id AND pv.status='active' ORDER BY pv.id LIMIT 1) variant ON TRUE
		WHERE p.status='approved' AND s.status='active'
		ORDER BY CASE WHEN $1='newest' THEN p.created_at END DESC NULLS LAST,
		         CASE WHEN $1='price-asc' THEN variant.price_cents END ASC NULLS LAST,
		         CASE WHEN $1='price-desc' THEN variant.price_cents END DESC NULLS LAST,
		         p.featured_rank,p.id`, sortMode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var slugs []string
	for rows.Next() {
		var productSlug, seller string
		if err := rows.Scan(&productSlug, &seller); err != nil {
			return nil, err
		}
		if liveSlug(seller) == slug {
			slugs = append(slugs, productSlug)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result := make([]viewmodels.Product, 0, len(slugs))
	for _, productSlug := range slugs {
		product, err := h.catalog.GetForCountry(ctx, productSlug, domaincommerce.DeliveryCountry(ctx))
		if err != nil {
			continue
		}
		view := liveProduct(product, csrf)
		view.Seller = h.sellerName(ctx, productSlug)
		view.SellerSlug = liveSlug(view.Seller)
		result = append(result, view)
	}
	return result, nil
}

func isPublicEarlyHintRoute(path string) bool {
	if path == "/" || path == "/products" || path == "/categories" || path == "/brands" || path == "/makers" || path == "/deals" || path == "/featured-products" || path == "/search" {
		return true
	}
	return strings.HasPrefix(path, "/products/") || strings.HasPrefix(path, "/categories/") || strings.HasPrefix(path, "/brands/") || strings.HasPrefix(path, "/makers/")
}

func (h *LiveStorefrontHandler) renderHeaders(w http.ResponseWriter, r *http.Request) {
	// Storefront HTML contains per-browser CSRF tokens, even before sign-in.
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Expose Early Hints only for public essential font assets on anonymous public pages.
	if r.Method == http.MethodGet && !isDraftPreview(r) && !strings.EqualFold(r.Header.Get("HX-Request"), "true") && isPublicEarlyHintRoute(r.URL.Path) {
		if _, _, authenticated := h.session(r); !authenticated {
			w.Header().Add("Link", "<"+assets.URL("fonts/dm-sans-400.woff2")+">; rel=preload; as=font; type=\"font/woff2\"; crossorigin")
			w.Header().Add("Link", "<"+assets.URL("fonts/playfair-display-500.woff2")+">; rel=preload; as=font; type=\"font/woff2\"; crossorigin")
			w.Header().Add("Link", "<"+assets.URL("fonts/playfair-display-600.woff2")+">; rel=preload; as=font; type=\"font/woff2\"; crossorigin")
		}
	}
}

func (h *LiveStorefrontHandler) render(w http.ResponseWriter, r *http.Request, component templ.Component) {
	h.renderHeaders(w, r)
	if err := component.Render(r.Context(), w); err != nil {
		h.renderError(w, http.StatusInternalServerError, "The page could not be rendered.")
	}
}

func (h *LiveStorefrontHandler) renderExpiredBuyNow(w http.ResponseWriter, r *http.Request) {
	page := viewmodels.CustomerPage{Route: r.URL.Path, Title: "Buy Now checkout unavailable", Brand: identity.Name}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	h.render(w, r, pages.ExpiredBuyNow(page))
}

func (h *LiveStorefrontHandler) renderError(w http.ResponseWriter, status int, message string) {
	http.Error(w, message, status)
}

func liveProduct(product domaincatalog.Product, csrf string) viewmodels.Product {
	imageURL := components.ProductImage(product.ImageURL)
	currency := product.Currency
	if currency == "" {
		currency = "INR"
	}
	price := storefrontMoneyCurrency(product.PriceCents, currency)
	compare := ""
	if product.HasCompareAt && product.CompareAtCents > product.PriceCents {
		compare = storefrontMoneyCurrency(product.CompareAtCents, currency)
	}
	discount := ""
	if product.HasCompareAt && product.CompareAtCents > product.PriceCents {
		discount = fmt.Sprintf("%d%% OFF", (product.CompareAtCents-product.PriceCents)*100/product.CompareAtCents)
	}
	rating := ""
	if product.Rating > 0 {
		rating = strconv.FormatFloat(product.Rating, 'f', 1, 64)
	}
	return viewmodels.Product{ID: product.ID, VariantID: product.VariantID, SKU: product.SKU, PriceCents: product.PriceCents, Currency: currency, Slug: product.Slug, Name: product.Name, Description: product.Description, DeliveryLabel: product.DeliveryLabel, Seller: identity.DisplayName(product.Brand), BrandName: identity.DisplayName(product.Brand), Location: "India", Category: product.CategoryName, ImageURL: imageURL, ImageSrcSet: imageSrcSet(imageURL), Badge: map[bool]string{true: "In stock", false: "Sold out"}[product.Available > 0], Price: price, CompareAt: compare, Discount: discount, Rating: rating, Reviews: product.ReviewCount, InStock: product.Available > 0, CSRFToken: csrf}
}

func (h *LiveStorefrontHandler) customerProductVariants(r *http.Request, slug string) ([]viewmodels.ProductVariant, error) {
	var actor int64
	if h.policyCheckout {
		actor, _, _ = h.session(r)
	}
	rows, err := h.pool.Query(r.Context(), `SELECT pv.id,pv.name,pv.sku,pv.price_cents,COALESCE(pv.compare_at_cents,0),
		pv.compare_at_cents IS NOT NULL,COALESCE(i.available_quantity,0),COALESCE(i.reserved_quantity,0),pv.status,
		COALESCE(NULLIF(pv.shipping_weight_g,0)::text,''),COALESCE(NULLIF(pv.shipping_length_cm,0)::text,''),
		COALESCE(NULLIF(pv.shipping_width_cm,0)::text,''),COALESCE(NULLIF(pv.shipping_height_cm,0)::text,''),
		NOT $2 OR $3 AND marketplace_option_can_checkout(pv.id,$4,1),
		COALESCE(pv.media_id::text,''),COALESCE('/media/products/'||pm.id::text,''),COALESCE(pv.attributes,'{}'::jsonb)
		FROM products p JOIN product_variants pv ON pv.product_id=p.id AND pv.status='active'
		LEFT JOIN inventory_stock i ON i.variant_id=pv.id
		LEFT JOIN product_media pm ON pm.id=pv.media_id AND pm.product_id=p.id AND pm.status='ready' AND pm.visibility='public'
		WHERE p.slug=$1 AND p.status='approved' ORDER BY (COALESCE(i.available_quantity,0)>0) DESC,pv.sort_order ASC,pv.id ASC`, slug, h.policyCheckout, h.checkoutEnabled, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	variants := make([]viewmodels.ProductVariant, 0)
	for rows.Next() {
		var id, price, compareAt, available, reserved int64
		var name, sku, status, weight, length, width, height, mediaID, imageURL string
		var hasCompare, purchasable bool
		var attrsRaw []byte
		if err := rows.Scan(&id, &name, &sku, &price, &compareAt, &hasCompare, &available, &reserved, &status, &weight, &length, &width, &height, &purchasable, &mediaID, &imageURL, &attrsRaw); err != nil {
			return nil, err
		}
		var attrs map[string]string
		if len(attrsRaw) > 0 && string(attrsRaw) != "{}" {
			_ = json.Unmarshal(attrsRaw, &attrs)
		}
		view := viewmodels.ProductVariant{ID: strconv.FormatInt(id, 10), Name: name, SKU: sku, PriceCents: strconv.FormatInt(price, 10),
			Available: strconv.FormatInt(available, 10), Reserved: strconv.FormatInt(reserved, 10), Status: status,
			ShippingWeight: weight, ShippingLength: length, ShippingWidth: width, ShippingHeight: height,
			MediaID: mediaID, ImageURL: imageURL, Attributes: attrs,
			Price: storefrontMoney(price), InStock: available > 0, CheckoutBlocked: !purchasable, StockMessage: "Currently unavailable"}
		if view.InStock {
			view.StockMessage = "In stock"
			if h.policyCheckout && purchasable {
				view.StockMessage = "Available for checkout"
			} else if !purchasable {
				view.StockMessage = "Checkout is unavailable for this option"
			}
		}
		view.HasCompareAt = hasCompare && compareAt > price
		if view.HasCompareAt {
			view.CompareAtCents = strconv.FormatInt(compareAt, 10)
			view.CompareAt = storefrontMoney(compareAt)
			view.Discount = fmt.Sprintf("%d%% OFF", (compareAt-price)*100/compareAt)
		}
		variants = append(variants, view)
	}
	return variants, rows.Err()
}

func liveTotals(items []viewmodels.CartItem) (string, string, string, string) {
	var subtotal int64
	for _, item := range items {
		subtotal += item.Product.PriceCents * int64(item.Quantity)
	}
	shipping := domaincommerce.CheckoutShipping(subtotal)
	return storefrontMoney(subtotal), storefrontMoney(shipping), storefrontMoney(0), storefrontMoney(subtotal + shipping)
}

func cents(value string) int64 {
	value = strings.NewReplacer("INR", "", ",", "", "₹", "", " ", "").Replace(value)
	parsed, _ := strconv.ParseFloat(value, 64)
	return int64(parsed * 100)
}

func storefrontMoney(value int64) string {
	return fmt.Sprintf("INR %d.%02d", value/100, value%100)
}

func storefrontMoneyCurrency(value int64, currency string) string {
	if strings.EqualFold(strings.TrimSpace(currency), "USD") {
		return fmt.Sprintf("USD %d.%02d", value/100, value%100)
	}
	return storefrontMoney(value)
}

func imageSrcSet(value string) string {
	if !strings.HasSuffix(value, ".webp") {
		return ""
	}
	return strings.TrimSuffix(value, ".webp") + "-480.webp 480w, " + value + " 960w"
}

func liveTitle(path string) string {
	switch {
	case path == "/":
		return "Handmade Today"
	case path == "/login":
		return "Sign in"
	case path == "/register":
		return "Create your account"
	case path == "/forgot-password":
		return "Reset your password"
	case path == "/reset-password":
		return "Choose a new password"
	case path == "/account":
		return "My Account"
	case path == "/orders":
		return "My Orders"
	case path == "/cart":
		return "Your Cart"
	case path == "/wishlist":
		return "My Wishlist"
	case path == "/checkout":
		return "Checkout"
	case path == "/tracking":
		return "Track your order"
	case path == "/returns":
		return "Returns and refunds"
	case path == "/payments":
		return "Payment methods"
	case path == "/account/profile":
		return "Profile information"
	case path == "/account/addresses":
		return "Saved addresses"
	case path == "/account/notifications":
		return "Notification preferences"
	case path == "/account/security":
		return "Security and sessions"
	case path == "/account/sessions":
		return "Signed-in devices"
	case path == "/account/privacy":
		return "Privacy preferences"
	case path == "/account/reviews":
		return "Reviews"
	case path == "/account/support":
		return "Support"
	case path == "/faq":
		return "FAQs"
	case path == "/contact":
		return "Contact us"
	case path == "/shipping":
		return "Shipping information"
	case path == "/size-guide":
		return "Size guide"
	case path == "/terms":
		return "Terms and conditions"
	case path == "/privacy":
		return "Privacy policy"
	case path == "/about", path == "/our-story":
		return "Our story"
	case path == "/sustainability":
		return "Sustainability"
	case path == "/press":
		return "Press"
	case path == "/careers":
		return "Careers"
	case strings.HasPrefix(path, "/orders/"):
		return "Order details"
	case path == "/categories":
		return "Categories"
	case path == "/makers":
		return "Makers"
	case strings.HasPrefix(path, "/makers/"):
		return "Maker collection"
	case path == "/brands":
		return "Brands"
	case path == "/deals":
		return "Offers"
	case strings.HasPrefix(path, "/products/"):
		return "Product"
	default:
		return "Products"
	}
}

func liveSlug(value string) string {
	return identity.MakerSlug(value)
}

func liveBrand(path string, brands []viewmodels.Brand) viewmodels.Brand {
	slug, _ := url.PathUnescape(strings.TrimPrefix(path, "/brands/"))
	for _, brand := range brands {
		if brand.Slug == slug {
			return brand
		}
	}
	return viewmodels.Brand{Slug: slug, Name: slug}
}

func liveSeller(path string, sellers []viewmodels.Seller) viewmodels.Seller {
	slug, _ := url.PathUnescape(strings.TrimPrefix(path, "/makers/"))
	for _, seller := range sellers {
		if seller.Slug == slug {
			return seller
		}
	}
	return viewmodels.Seller{Slug: slug, Name: slug}
}

func (h *LiveStorefrontHandler) loadCustomerPage(r *http.Request) (viewmodels.CustomerPage, error) {
	page, err := h.page(r)
	if err != nil {
		return page, err
	}
	if strings.HasPrefix(r.URL.Path, "/products/") {
		variants, variantsErr := h.customerProductVariants(r, page.Product.Slug)
		if variantsErr != nil {
			return page, variantsErr
		}
		projectCustomerVariantPrices(variants, page.Product)
		page.Product.Variants = variants
		if len(variants) > 0 {
			first := variants[0]
			for _, variant := range variants {
				if variant.ID == r.URL.Query().Get("variant_id") {
					first = variant
					break
				}
			}
			page.ProductQuantity = 1
			if n, err := strconv.Atoi(r.URL.Query().Get("quantity")); err == nil && n >= 1 && n <= 99 {
				page.ProductQuantity = n
			}

			page.Product.VariantID, _ = strconv.ParseInt(first.ID, 10, 64)
			page.Product.PriceCents, _ = strconv.ParseInt(first.PriceCents, 10, 64)
			page.Product.Price, page.Product.CompareAt, page.Product.Discount = first.Price, first.CompareAt, first.Discount
			page.Product.CompareAtCents, _ = strconv.ParseInt(first.CompareAtCents, 10, 64)
			page.Product.HasCompareAt = first.HasCompareAt
			page.Product.Available, _ = strconv.Atoi(first.Available)
			page.Product.InStock = first.InStock
			page.Product.Badge = map[bool]string{true: "In stock", false: "Sold out"}[first.InStock]
		}
		media, mediaErr := productMediaViews(r.Context(), h.pool, page.Product.ID)
		if mediaErr != nil {
			return page, mediaErr
		}
		page.Product.Media = media
	}
	return page, nil
}

// US retail pricing is approved at the product listing level. Product variants
// still carry their India-facing prices in the shared table, so project the
// approved destination price onto the customer-facing variant choices before
// rendering or selecting one. This keeps the detail page from silently
// reverting to INR when a variant is selected.
func projectCustomerVariantPrices(variants []viewmodels.ProductVariant, product viewmodels.Product) {
	if !strings.EqualFold(strings.TrimSpace(product.Currency), "USD") || product.PriceCents <= 0 {
		return
	}
	for i := range variants {
		variants[i].PriceCents = strconv.FormatInt(product.PriceCents, 10)
		variants[i].Price = product.Price
		variants[i].CompareAtCents = "0"
		variants[i].CompareAt = ""
		variants[i].Discount = ""
		variants[i].HasCompareAt = false
	}
}

func setProductTokens(page *viewmodels.CustomerPage) {
	for key, products := range page.SectionProducts {
		for i := range products {
			products[i].CSRFToken = page.CSRFToken
		}
		page.SectionProducts[key] = products
	}
	for _, products := range [][]viewmodels.Product{page.Products, page.HomeNewArrivals, page.HomeCategoryProducts, page.HomeGifts} {
		for i := range products {
			products[i].CSRFToken = page.CSRFToken
		}
	}
}
