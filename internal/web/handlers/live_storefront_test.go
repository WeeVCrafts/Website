package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domaincatalog "github.com/wecratfs/commerce/internal/domain/catalog"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"github.com/wecratfs/commerce/web/pages"
)

func TestLiveProductPreservesSellerEnteredCustomerFields(t *testing.T) {
	product := liveProduct(domaincatalog.Product{
		ID: 12, Slug: "handmade-vase", Name: "Handmade Vase", Description: "Turned by hand in a small family studio.",
		DeliveryLabel: "Dispatches in 3–5 days within India", CategoryName: "Home & Living", ImageURL: "/media/vase.webp",
	}, "csrf")

	if product.Description != "Turned by hand in a small family studio." {
		t.Errorf("description = %q, want seller-entered text", product.Description)
	}
	if product.DeliveryLabel != "Dispatches in 3–5 days within India" {
		t.Errorf("delivery label = %q, want saved label", product.DeliveryLabel)
	}
}

func TestLiveProductUsesHonestFallbackWhenImageIsMissing(t *testing.T) {
	product := liveProduct(domaincatalog.Product{Slug: "missing-photo", Name: "Missing Photo"}, "csrf")
	if product.ImageURL != "/assets/images/product-unavailable.svg" {
		t.Fatalf("ImageURL = %q, want the missing-media fallback", product.ImageURL)
	}
	if product.ImageSrcSet != "" {
		t.Fatalf("ImageSrcSet = %q, want no guessed candidates for the fallback", product.ImageSrcSet)
	}
}

func TestLiveTotalsUsesIntegerCents(t *testing.T) {
	items, shipping, discount, total := liveTotals([]viewmodels.CartItem{{
		Product: viewmodels.Product{PriceCents: 24900}, Quantity: 2,
	}})
	if items != "INR 498.00" || shipping != "INR 99.00" || discount != "INR 0.00" || total != "INR 597.00" {
		t.Fatalf("liveTotals() = (%q, %q, %q, %q)", items, shipping, discount, total)
	}
}

func TestStorefrontMoneyPreservesMinorUnits(t *testing.T) {
	if got := storefrontMoney(24950); got != "INR 249.50" {
		t.Fatalf("storefrontMoney(24950) = %q, want INR 249.50", got)
	}
	if got := storefrontMoney(17900); got != "INR 179.00" {
		t.Fatalf("storefrontMoney(17900) = %q, want INR 179.00", got)
	}
	if got := storefrontMoney(9900); got != "INR 99.00" {
		t.Fatalf("storefrontMoney(9900) = %q, want INR 99.00", got)
	}
}

func TestProjectCustomerVariantPricesUsesApprovedUSDListing(t *testing.T) {
	variants := []viewmodels.ProductVariant{{
		PriceCents: "12500", Price: "INR 125.00", CompareAtCents: "15000",
		CompareAt: "INR 150.00", Discount: "17% OFF", HasCompareAt: true,
	}}
	projectCustomerVariantPrices(variants, viewmodels.Product{Currency: "USD", PriceCents: 2499, Price: "USD 24.99"})
	if variants[0].PriceCents != "2499" || variants[0].Price != "USD 24.99" {
		t.Fatalf("projected price = (%q, %q), want approved USD listing", variants[0].PriceCents, variants[0].Price)
	}
	if variants[0].HasCompareAt || variants[0].CompareAtCents != "0" || variants[0].CompareAt != "" || variants[0].Discount != "" {
		t.Fatalf("projected compare-at fields = %+v, want cleared destination fields", variants[0])
	}
}

func TestGuestCartHashUsesOpaqueCookieValue(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/cart", nil)
	request.AddCookie(&http.Cookie{Name: guestCartCookieName, Value: "opaque-guest-token"})
	if got := guestCartHash(request); got == "" || got == "opaque-guest-token" {
		t.Fatalf("guestCartHash() = %q, want a non-empty digest", got)
	}
}

func TestLiveSlugNormalizesSellerNames(t *testing.T) {
	if got := liveSlug("Weaver's Touch"); got != "weavers-touch" {
		t.Fatalf("liveSlug() = %q, want weavers-touch", got)
	}
	if got := liveSlug("Earth & Fire"); got != "earth-and-fire" {
		t.Fatalf("liveSlug() = %q, want earth-and-fire", got)
	}
}

func TestCustomerPagesUseTheSharedStorefront(t *testing.T) {
	handler := &LiveStorefrontHandler{}
	for _, path := range []string{
		"/", "/login", "/register", "/account", "/account/profile", "/account/addresses",
		"/products", "/products/example", "/cart", "/wishlist", "/checkout", "/orders",
		"/orders/WC123", "/tracking", "/returns", "/payments", "/contact", "/faq",
	} {
		if !handler.ownsRoute(path) {
			t.Errorf("ownsRoute(%q) = false, want customer page to use shared storefront", path)
		}
	}
	for _, path := range []string{"/admin", "/seller-admin", "/support-portal", "/api/v1/products", "/health/ready"} {
		if handler.ownsRoute(path) {
			t.Errorf("ownsRoute(%q) = true, want non-storefront route to remain outside customer shell", path)
		}
	}
}

func TestStorefrontCountryUsesCloudflareOnlyAsDefault(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?country_code=IN", nil)
	request.Header.Set("CF-IPCountry", "US")
	if got := storefrontCountry(request); got != "IN" {
		t.Fatalf("explicit country selector = %q, want IN", got)
	}
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("CF-IPCountry", "US")
	if got := storefrontCountry(request); got != "US" {
		t.Fatalf("Cloudflare country default = %q, want US", got)
	}
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("CF-IPCountry", "ZZ")
	if got := storefrontCountry(request); got != "IN" {
		t.Fatalf("unsupported Cloudflare country = %q, want IN fallback", got)
	}
}

func TestCustomerPagesRequireAuthentication(t *testing.T) {
	for _, path := range []string{"/account", "/account/profile", "/wishlist", "/checkout", "/orders", "/returns", "/payments"} {
		if !requiresCustomerSession(path) {
			t.Errorf("requiresCustomerSession(%q) = false", path)
		}
	}
	for _, path := range []string{"/", "/login", "/register", "/products", "/faq", "/cart"} {
		if requiresCustomerSession(path) {
			t.Errorf("requiresCustomerSession(%q) = true", path)
		}
	}
}

func TestSafeCustomerNextBlocksExternalRedirects(t *testing.T) {
	for _, candidate := range []string{"", "https://example.com", "//example.com", "/\\example.com"} {
		if got := safeCustomerNext(candidate, "/account"); got != "/account" {
			t.Errorf("safeCustomerNext(%q) = %q, want /account", candidate, got)
		}
	}
	if got := safeCustomerNext("/checkout?step=address", "/account"); got != "/checkout?step=address" {
		t.Errorf("safeCustomerNext() = %q, want internal path", got)
	}
}

func TestLiveOrderStatusIsCustomerReadable(t *testing.T) {
	if got := displayOrderStatus("pending_payment"); got != "Awaiting payment" {
		t.Fatalf("displayOrderStatus(pending_payment) = %q", got)
	}
	if got := displayPaymentStatus("", "payment_failed"); got != "Failed" {
		t.Fatalf("displayPaymentStatus() = %q", got)
	}
}

func TestPaymentReadinessFollowsConfiguredMode(t *testing.T) {
	for _, test := range []struct {
		mode       string
		configured bool
		want       bool
	}{
		{mode: "local", want: true},
		{mode: "razorpay", configured: true, want: true},
		{mode: "razorpay", want: false},
		{mode: "unknown", configured: true, want: false},
	} {
		if got := paymentReady(test.mode, test.configured); got != test.want {
			t.Errorf("paymentReady(%q, %v) = %v, want %v", test.mode, test.configured, got, test.want)
		}
	}
}

func TestCheckoutPlaceOrderButtonTracksPaymentReadiness(t *testing.T) {
	render := func(paymentReady bool) string {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest("GET", "/checkout", nil)
		page := viewmodels.CustomerPage{Route: "/checkout", Title: "Checkout", PaymentReady: paymentReady, Cart: []viewmodels.CartItem{{Quantity: 1}}}
		if err := pages.Checkout(page).Render(request.Context(), recorder); err != nil {
			t.Fatalf("render checkout: %v", err)
		}
		return recorder.Body.String()
	}
	for _, test := range []struct {
		ready        bool
		wantDisabled bool
	}{
		{ready: true, wantDisabled: false},
		{ready: false, wantDisabled: true},
	} {
		body := render(test.ready)
		start := strings.Index(body, `data-backend-action="checkout"`)
		if start < 0 {
			t.Fatal("checkout action button was not rendered")
		}
		buttonStart := strings.LastIndex(body[:start], "<button")
		buttonEnd := strings.Index(body[start:], "</button>")
		if buttonStart < 0 || buttonEnd < 0 {
			t.Fatal("checkout action button markup is incomplete")
		}
		button := body[buttonStart : start+buttonEnd]
		if got := strings.Contains(button, " disabled"); got != test.wantDisabled {
			t.Errorf("PaymentReady=%v disabled=%v, want %v", test.ready, got, test.wantDisabled)
		}
	}
}

func TestEmptyCheckoutHasOnlyShoppingNextAction(t *testing.T) {
	response := httptest.NewRecorder()
	if err := pages.Checkout(viewmodels.CustomerPage{Route: "/checkout", PaymentReady: true}).Render(t.Context(), response); err != nil {
		t.Fatal(err)
	}
	body := response.Body.String()
	if strings.Contains(body, `id="checkout-address-form"`) || strings.Contains(body, `data-backend-action="checkout"`) || !strings.Contains(body, "Continue shopping") {
		t.Fatal("empty checkout exposed a purchase action or lost its next step")
	}
}
