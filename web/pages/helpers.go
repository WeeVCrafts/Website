package pages

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/identity"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func privacyDate(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format("02 Jan 2006")
}

func privacyGrantedValue(enabled bool) string {
	if enabled {
		return "false"
	}
	return "true"
}

func privacyEnabledLabel(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}

func privacyConsentStatus(granted bool) string {
	if granted {
		return "granted"
	}
	return "withdrawn"
}

func privacyConsentAction(enabled bool, purpose string) string {
	if enabled {
		if purpose == "marketing" {
			return "Withdraw marketing consent"
		}
		return "Withdraw analytics consent"
	}
	if purpose == "marketing" {
		return "Allow marketing email"
	}
	return "Allow optional analytics"
}

func privacyRequestID(value int64) string { return strconv.FormatInt(value, 10) }

func customerLocale(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "hi":
		return "hi-IN"
	case "te":
		return "te-IN"
	default:
		return "en-IN"
	}
}

func pageIsIndexable(p viewmodels.CustomerPage) bool {
	if p.StorefrontPage != nil {
		return !p.StorefrontPage.Hidden
	}
	switch {
	case p.Route == "/returns-replacements-authenticity":
		return true
	case p.Route == "/", p.Route == "/categories", p.Route == "/brands", p.Route == "/products", p.Route == "/makers", p.Route == "/our-story", p.Route == "/about", p.Route == "/contact", p.Route == "/shipping", p.Route == "/faq", p.Route == "/sustainability", p.Route == "/privacy", p.Route == "/terms", p.Route == "/size-guide", p.Route == "/press", p.Route == "/careers":
		return true
	case strings.HasPrefix(p.Route, "/products/"), strings.HasPrefix(p.Route, "/categories/"), strings.HasPrefix(p.Route, "/brands/"), strings.HasPrefix(p.Route, "/makers/"):
		return true
	default:
		return false
	}
}

func websiteStructuredData(p viewmodels.CustomerPage) string {
	if p.Route != "/" {
		return ""
	}
	aliases := []string{"weevcrafts.com"}
	organizationID := pageCanonicalURL(p) + "#organization"
	data := map[string]any{
		"@context": "https://schema.org",
		"@graph": []any{
			map[string]any{
				"@type":         "WebSite",
				"@id":           pageCanonicalURL(p) + "#website",
				"name":          identity.Name,
				"alternateName": aliases,
				"url":           pageCanonicalURL(p),
				"description":   identity.Description,
				"publisher":     map[string]string{"@id": organizationID},
				"potentialAction": map[string]any{
					"@type": "SearchAction",
					"target": map[string]any{
						"@type":       "EntryPoint",
						"urlTemplate": strings.TrimSuffix(strings.SplitN(pageCanonicalURL(p), "?", 2)[0], "/") + "/search?q={search_term_string}" + map[bool]string{true: "&country_code=US"}[p.DestinationCountry == "US"],
					},
					"query-input": "required name=search_term_string",
				},
			},
			map[string]any{
				"@type":         "Organization",
				"@id":           organizationID,
				"name":          identity.Name,
				"alternateName": aliases,
				"description":   identity.Description,
				"url":           pageCanonicalURL(p),
				"logo":          absolutePageURL(p, "/assets/images/brand/weevcrafts-logo.png"),
				"telephone":     "+91-8374632008",
				"email":         "support@weevcrafts.com",
				"sameAs":        []string{"https://www.instagram.com/weevcrafts/"},
				"address": map[string]any{
					"@type":           "PostalAddress",
					"streetAddress":   "Hyderabad",
					"addressLocality": "Hyderabad",
					"addressRegion":   "Telangana",
					"postalCode":      "500084",
					"addressCountry":  "IN",
				},
				"contactPoint": map[string]any{
					"@type":             "ContactPoint",
					"telephone":         "+91-8374632008",
					"contactType":       "customer service",
					"areaServed":        "IN",
					"availableLanguage": []string{"en", "hi", "te"},
				},
			},
		},
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func pageRobots(p viewmodels.CustomerPage) string {
	if p.StorefrontPreview {
		return "noindex,nofollow,noarchive"
	}
	if emptyCategoryListing(p) {
		return "noindex,follow"
	}
	if pageIsIndexable(p) {
		return "index,follow"
	}
	return "noindex,nofollow"
}

func emptyCategoryListing(p viewmodels.CustomerPage) bool {
	return (p.Route == "/products" && p.Category != "" || strings.HasPrefix(p.Route, "/categories/")) &&
		p.TotalResults == 0 && len(p.Products) == 0
}

func pageCanonicalURL(p viewmodels.CustomerPage) string {
	base := strings.TrimRight(strings.TrimSpace(p.PublicURL), "/")
	if base == "" {
		base = "http://localhost:8080"
	}
	path := p.Route
	if p.StorefrontPage != nil && p.StorefrontPage.Legacy {
		path = "/" + p.StorefrontPage.Slug
	}
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	canonical := base + path
	if p.Route == "/products" && emptyCategoryListing(p) {
		return canonical + "?category=" + url.QueryEscape(p.Category)
	}
	if p.Page > 1 && (p.Route == "/products" || strings.HasPrefix(p.Route, "/categories/")) {
		canonical += "?page=" + strconv.Itoa(p.Page)
	}
	if p.DestinationCountry == "US" && pageCountryAware(p) {
		canonical = addCountryQuery(canonical, "US")
	}
	return canonical
}

// pageCountryAware identifies public catalogue pages whose inventory and price
// can differ by destination. Private/account and checkout pages never expose
// regional SEO URLs.
func pageCountryAware(p viewmodels.CustomerPage) bool {
	if !pageIsIndexable(p) || p.StorefrontPreview {
		return false
	}
	return p.Route == "/" || p.Route == "/products" || p.Route == "/categories" ||
		p.Route == "/makers" || p.Route == "/brands" || strings.HasPrefix(p.Route, "/products/") ||
		strings.HasPrefix(p.Route, "/categories/") || strings.HasPrefix(p.Route, "/makers/") ||
		strings.HasPrefix(p.Route, "/brands/")
}

func addCountryQuery(raw, country string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	query := u.Query()
	query.Set("country_code", strings.ToUpper(strings.TrimSpace(country)))
	u.RawQuery = query.Encode()
	return u.String()
}

func pageCountryURL(p viewmodels.CustomerPage, country string) string {
	clone := p
	clone.DestinationCountry = strings.ToUpper(strings.TrimSpace(country))
	return addCountryQuery(pageCanonicalURL(clone), clone.DestinationCountry)
}

func razorpayTestMode(p viewmodels.CustomerPage) bool {
	return p.PaymentMode == "razorpay" && strings.HasPrefix(p.PaymentPublicKey, "rzp_test_")
}

func pageDocumentTitle(p viewmodels.CustomerPage) string {
	if p.Route == "/" {
		return identity.HomeTitle
	}
	title := identity.DisplayName(strings.TrimSpace(p.Title))
	if title == "" {
		return identity.Name
	}
	if strings.Contains(strings.ToLower(title), strings.ToLower(identity.Name)) {
		return title
	}
	return title + " - " + identity.Name
}

func pageOGTitle(p viewmodels.CustomerPage) string {
	return pageDocumentTitle(p)
}

func pageDescription(p viewmodels.CustomerPage) string {
	if p.Route == "/" {
		return identity.Description
	}
	if description := strings.TrimSpace(p.Description); description != "" {
		return identity.DisplayName(description)
	}
	if p.StorefrontPage != nil {
		for _, section := range p.StorefrontPage.Sections {
			if !section.Hidden && strings.TrimSpace(section.Text) != "" {
				text := []rune(strings.Join(strings.Fields(section.Text), " "))
				if len(text) > 160 {
					text = append(text[:157], '.', '.', '.')
				}
				return identity.DisplayName(string(text))
			}
		}
	}
	if strings.TrimSpace(p.Title) != "" {
		return identity.DisplayName(p.Title) + " at " + identity.Name + "."
	}
	return identity.Description
}

func pageOGDescription(p viewmodels.CustomerPage) string {
	if strings.TrimSpace(p.Product.Description) != "" && strings.HasPrefix(p.Route, "/products/") {
		return identity.DisplayName(p.Product.Description)
	}
	return pageDescription(p)
}

func pageOGType(p viewmodels.CustomerPage) string {
	if strings.HasPrefix(p.Route, "/products/") {
		return "product"
	}
	return "website"
}

func pageOGImage(p viewmodels.CustomerPage) string {
	if p.StorefrontPage != nil && p.StorefrontPage.SharingImage != "" {
		return p.StorefrontPage.SharingImage
	}
	if p.StorefrontTemplate.Image != "" {
		return p.StorefrontTemplate.Image
	}
	if strings.TrimSpace(p.Product.ImageURL) != "" && strings.HasPrefix(p.Route, "/products/") {
		return absolutePageURL(p, p.Product.ImageURL)
	}
	if p.Route == "/" {
		return absolutePageURL(p, "/assets/images/brand/weevcrafts-logo.png")
	}
	return ""
}

func absolutePageURL(p viewmodels.CustomerPage, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	base := strings.TrimRight(strings.TrimSpace(p.PublicURL), "/")
	if base == "" {
		base = "http://localhost:8080"
	}
	return base + "/" + strings.TrimLeft(value, "/")
}

func productStructuredData(p viewmodels.CustomerPage) string {
	if !strings.HasPrefix(p.Route, "/products/") || strings.TrimSpace(p.Product.Name) == "" {
		return ""
	}
	availability := "https://schema.org/OutOfStock"
	if p.Product.InStock || p.Product.Available > 0 {
		availability = "https://schema.org/InStock"
	}
	images := []string{absolutePageURL(p, p.Product.ImageURL)}
	for _, m := range p.Product.Media {
		if !m.IsVideo && m.URL != "" && m.URL != p.Product.ImageURL {
			images = append(images, absolutePageURL(p, m.URL))
		}
	}
	data := map[string]any{
		"@context":    "https://schema.org",
		"@type":       "Product",
		"name":        p.Product.Name,
		"description": pageOGDescription(p),
		"image":       images,
		"sku":         p.Product.SKU,
		"offers": map[string]any{
			"@type":         "Offer",
			"url":           pageCanonicalURL(p),
			"priceCurrency": productCurrency(p.Product.Currency),
			"price":         fmt.Sprintf("%.2f", float64(p.Product.PriceCents)/100),
			"availability":  availability,
			"itemCondition": "https://schema.org/NewCondition",
		},
	}
	if strings.TrimSpace(p.Product.Seller) != "" {
		data["brand"] = map[string]any{"@type": "Brand", "name": p.Product.Seller}
	}
	if rating, err := strconv.ParseFloat(strings.TrimSpace(p.Product.Rating), 64); err == nil && rating > 0 && p.Product.Reviews > 0 {
		data["aggregateRating"] = map[string]any{
			"@type": "AggregateRating", "ratingValue": rating, "reviewCount": p.Product.Reviews,
		}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func productCurrency(currency string) string {
	if strings.EqualFold(strings.TrimSpace(currency), "USD") {
		return "USD"
	}
	return "INR"
}

func productPostalPattern(country string) string {
	if strings.EqualFold(strings.TrimSpace(country), "US") {
		return `\d{5}(?:\d{4})?`
	}
	return `[1-9][0-9]{5}`
}

func productPostalMaxLength(country string) string {
	if strings.EqualFold(strings.TrimSpace(country), "US") {
		return "9"
	}
	return "6"
}

func productPostalPlaceholder(country string) string {
	if strings.EqualFold(strings.TrimSpace(country), "US") {
		return "5 or 9-digit ZIP code"
	}
	return "6-digit PIN code"
}

func productPostalAction(country string) string {
	if strings.EqualFold(strings.TrimSpace(country), "US") {
		return "Check ZIP"
	}
	return "Check PIN"
}

func productShippingRegion(country string) string {
	if strings.EqualFold(strings.TrimSpace(country), "US") {
		return "United States · DDP at checkout"
	}
	return "India"
}

func breadcrumbStructuredData(p viewmodels.CustomerPage) string {
	var items []map[string]any
	base := strings.TrimRight(strings.TrimSpace(p.PublicURL), "/")
	if base == "" {
		base = "https://weevcrafts.com"
	}

	items = append(items, map[string]any{
		"@type":    "ListItem",
		"position": 1,
		"name":     "Home",
		"item":     base + "/",
	})

	if strings.HasPrefix(p.Route, "/products/") && strings.TrimSpace(p.Product.Name) != "" {
		cat := strings.TrimSpace(p.Product.Category)
		if cat != "" {
			catSlug := strings.ToLower(strings.ReplaceAll(cat, " ", "-"))
			items = append(items, map[string]any{
				"@type":    "ListItem",
				"position": 2,
				"name":     cat,
				"item":     base + "/categories/" + catSlug,
			})
			items = append(items, map[string]any{
				"@type":    "ListItem",
				"position": 3,
				"name":     p.Product.Name,
				"item":     pageCanonicalURL(p),
			})
		} else {
			items = append(items, map[string]any{
				"@type":    "ListItem",
				"position": 2,
				"name":     "Products",
				"item":     base + "/products",
			})
			items = append(items, map[string]any{
				"@type":    "ListItem",
				"position": 3,
				"name":     p.Product.Name,
				"item":     pageCanonicalURL(p),
			})
		}
	} else if strings.HasPrefix(p.Route, "/categories/") {
		categoryName := strings.TrimPrefix(p.Route, "/categories/")
		categoryName = strings.ReplaceAll(categoryName, "-", " ")
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": 2,
			"name":     "Categories",
			"item":     base + "/categories",
		})
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": 3,
			"name":     strings.Title(categoryName),
			"item":     pageCanonicalURL(p),
		})
	} else if strings.HasPrefix(p.Route, "/makers/") {
		makerName := strings.TrimPrefix(p.Route, "/makers/")
		makerName = strings.ReplaceAll(makerName, "-", " ")
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": 2,
			"name":     "Meet the Makers",
			"item":     base + "/makers",
		})
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": 3,
			"name":     strings.Title(makerName),
			"item":     pageCanonicalURL(p),
		})
	} else {
		return ""
	}

	data := map[string]any{
		"@context":        "https://schema.org",
		"@type":           "BreadcrumbList",
		"itemListElement": items,
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func cartDeltaValues(variantID int64, delta int) string {
	return fmt.Sprintf(`{"variant_id":"%d","delta":"%d"}`, variantID, delta)
}

func cartQuantityValue(quantity int) string { return strconv.Itoa(quantity) }

func cartRemoveValues(variantID int64) string {
	return fmt.Sprintf(`{"variant_id":"%d","remove":"true"}`, variantID)
}

func cartWishlistValues(variantID int64) string {
	return fmt.Sprintf(`{"variant_id":"%d","source":"cart"}`, variantID)
}

func customerSupportMessageClass(role string) string {
	if strings.EqualFold(strings.TrimSpace(role), "support agent") {
		return "customer-support-message customer-support-message--agent"
	}
	return "customer-support-message customer-support-message--customer"
}

func breadcrumbHref(item string) string {
	switch strings.ToLower(strings.TrimSpace(item)) {
	case "home":
		return "/"
	case "categories":
		return "/categories"
	case "brands":
		return "/brands"
	case "deals":
		return "/deals"
	case "search results":
		return "/products"
	case "sarees":
		return "/products?category=textiles&q=saree"
	case "arts":
		return "/products?category=arts"
	case "crafts":
		return "/products?category=crafts"
	case "home & living":
		return "/products?category=home"
	case "fashion":
		return "/products?category=textiles"
	case "gifts":
		return "/products?category=crafts"
	case "my account":
		return "/account"
	case "account":
		return "/account"
	case "my orders":
		return "/orders"
	case "your cart":
		return "/cart"
	case "my wishlist":
		return "/wishlist"
	case "returns and refunds":
		return "/returns"
	case "checkout":
		return "/checkout"
	case "track order", "track your order":
		return "/tracking"
	case "payments", "payment methods":
		return "/payments"
	case "order details":
		return "/orders/WC2504267819"
	case "chanderi silk cotton saree":
		return "/products/chanderi-royal"
	default:
		return "/products"
	}
}

func authNext(filters url.Values) string {
	candidate := strings.TrimSpace(filters.Get("next"))
	if candidate == "" || !strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, "//") || strings.Contains(candidate, "\\") {
		return ""
	}
	return candidate
}

func authToken(filters url.Values) string { return filters.Get("token") }

func authRouteURL(route string, filters url.Values) string {
	if next := authNext(filters); next != "" {
		return route + "?" + url.Values{"next": {next}}.Encode()
	}
	return route
}

func isAuthPage(route string) bool {
	switch route {
	case "/login", "/register", "/forgot-password", "/reset-password", "/verify-email":
		return true
	}
	return false
}

func customerInitials(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return "W"
	}
	initials := []rune(strings.ToUpper(string([]rune(parts[0])[0])))
	if len(parts) > 1 {
		initials = append(initials, []rune(strings.ToUpper(string([]rune(parts[len(parts)-1])[0])))...)
	}
	return string(initials)
}

func liveAccountLinkClass(active, target string) string {
	if active == target {
		return "active"
	}
	return ""
}

func liveAccountCurrent(active, target string) string {
	if active == target {
		return "page"
	}
	return ""
}

func paymentMethodLabel(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "local") {
		return "Local test payment"
	}
	return "Razorpay secure checkout"
}

func breadcrumbCurrent(index, total int) string {
	if index == total-1 {
		return "page"
	}
	return ""
}

func paginationClass(page, current int) string {
	if page == current {
		return "active"
	}
	return ""
}

func paginationCurrent(page, current int) string {
	if page == current {
		return "page"
	}
	return ""
}

func pageLabel(page int) string { return strconv.Itoa(page) }

func listingResultCount(page viewmodels.CustomerPage) int {
	if page.TotalResults > 0 || len(page.Products) == 0 {
		return page.TotalResults
	}
	return len(page.Products)
}

func orderPath(number string) string {
	return "/orders/" + strings.TrimPrefix(strings.TrimSpace(number), "#")
}

func orderSubset(orders []viewmodels.Order, status string) []viewmodels.Order {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		return orders
	}
	filtered := make([]viewmodels.Order, 0, len(orders))
	for _, order := range orders {
		orderStatus := strings.ToLower(strings.TrimSpace(order.State))
		if orderStatus == "" {
			orderStatus = strings.ToLower(strings.TrimSpace(order.Status))
		}
		matches := (status == "active" && (orderStatus == "pending_payment" || orderStatus == "paid" || orderStatus == "confirmed" || orderStatus == "processing" || orderStatus == "packed" || orderStatus == "shipped")) ||
			(status == "delivered" && orderStatus == "delivered") ||
			(status == "cancelled" && orderStatus == "cancelled")
		if matches {
			filtered = append(filtered, order)
		}
	}
	return filtered
}

func orderCount(orders []viewmodels.Order, status string) int {
	return len(orderSubset(orders, status))
}

func orderItemCount(order viewmodels.Order) int {
	count := 0
	for _, item := range order.Items {
		count += item.Quantity
	}
	return count
}

func orderSeller(order viewmodels.Order) string {
	item, ok := firstCartItem(order.Items)
	if !ok || strings.TrimSpace(item.Product.Seller) == "" {
		return "Independent maker"
	}
	return item.Product.Seller
}

func orderDeliveryCopy(order viewmodels.Order) string {
	if order.PaymentReview || (!order.Confirmed() && order.PaymentExpired) {
		return orderStatusCopy(order)
	}
	switch orderState(order) {
	case "pending_payment":
		return "Your order is awaiting payment."
	case "payment_failed":
		return "Payment was not completed."
	case "shipped":
		return "Your order has been shipped."
	case "refunded":
		return "Your order has been refunded."
	case "delivered":
		return "Delivered"
	case "cancelled":
		return "Order cancelled"
	default:
		return "Delivery status will update as the maker ships"
	}
}

func orderTabClass(filters url.Values, status string) string {
	if strings.EqualFold(filters.Get("status"), status) || (status == "" && filters.Get("status") == "") {
		return "active"
	}
	return ""
}

func orderTabCurrent(filters url.Values, status string) string {
	if orderTabClass(filters, status) == "active" {
		return "page"
	}
	return ""
}

func tabSelected(active bool) string {
	if active {
		return "true"
	}
	return "false"
}

func productSlice(products []viewmodels.Product, start, end int) []viewmodels.Product {
	if start < 0 {
		start = 0
	}
	if start > len(products) {
		start = len(products)
	}
	if end < start {
		end = start
	}
	if end > len(products) {
		end = len(products)
	}
	return products[start:end]
}

func firstCartItem(items []viewmodels.CartItem) (viewmodels.CartItem, bool) {
	if len(items) == 0 {
		return viewmodels.CartItem{}, false
	}
	return items[0], true
}

func firstCartItemValue(items []viewmodels.CartItem) viewmodels.CartItem {
	item, _ := firstCartItem(items)
	return item
}

func orderSlice(orders []viewmodels.Order, start int) []viewmodels.Order {
	if start < 0 {
		start = 0
	}
	if start > len(orders) {
		start = len(orders)
	}
	return orders[start:]
}

func firstOrderList(orders []viewmodels.Order) []viewmodels.Order {
	if len(orders) == 0 {
		return nil
	}
	return orders[:1]
}

func firstOrder(orders []viewmodels.Order) viewmodels.Order {
	if len(orders) == 0 {
		return viewmodels.Order{}
	}
	return orders[0]
}

func orderStatusTitle(order viewmodels.Order) string {
	if order.PaymentReview {
		return "Payment received — review in progress."
	}
	if order.PaymentCreationReview && order.State == "pending_payment" {
		return "Payment setup under review"
	}
	if order.PaymentCreationPending && order.State == "pending_payment" {
		return "Checking payment setup"
	}
	if order.PaymentExpired && orderState(order) != "cancelled" && orderState(order) != "refunded" && !order.Confirmed() {
		return "Payment window expired"
	}
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(order.Status), " ", "_")) {
	case "packing":
		return "Your maker is packing your order."
	case "ready_to_deliver":
		return "Your order is ready to deliver."
	}
	switch orderState(order) {
	case "pending_payment":
		if order.PaymentState == "failed" && !order.PaymentInProgress {
			return "Payment failed"
		}
		return "Awaiting payment confirmation"
	case "paid":
		if order.Confirmed() {
			return "Order confirmed"
		}
		return "Awaiting payment confirmation"
	case "payment_failed":
		return "Payment was not completed."
	case "shipped":
		return "Your order has been shipped."
	case "refunded":
		return "Your order has been refunded."
	case "delivered":
		return "Your order has arrived safely."
	case "cancelled":
		return "This order was cancelled."
	default:
		return "Your order is being prepared with care."
	}
}

func orderStatusCopy(order viewmodels.Order) string {
	if order.PaymentReview {
		return "Your captured payment is recorded. Fulfilment and payout are held while our team reviews stock or a refund. Do not pay again."
	}
	if order.PaymentCreationReview && order.State == "pending_payment" {
		return "Your order reference is saved. Contact support for help with payment setup before trying to pay again."
	}
	if order.PaymentCreationPending && order.State == "pending_payment" {
		return "Your order reference is saved. Check payment status while we verify payment setup with our provider."
	}
	if order.PaymentExpired && orderState(order) != "cancelled" && orderState(order) != "refunded" && !order.Confirmed() {
		return "The stock hold has ended. If you tried to pay, check the payment status before starting a new checkout."
	}
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(order.Status), " ", "_")) {
	case "packing":
		return "Your maker is preparing the parcel for its next journey."
	case "ready_to_deliver":
		return "The parcel is with the delivery route and will arrive soon."
	}
	switch orderState(order) {
	case "pending_payment":
		if order.PaymentState == "failed" && !order.PaymentInProgress {
			return "Your order reference is saved. You can continue payment while the stock hold is active."
		}
		return "Your order reference is saved. We’ll confirm the order after payment is captured. If you tried to pay, check the status before paying again."
	case "payment_failed":
		return "This order remains in your history. No shipment is confirmed; contact support if you need help."
	case "shipped":
		return "See the maker's shipment updates in order tracking."
	case "refunded":
		return "Check your payment history for the recorded refund status."
	case "delivered":
		return "We hope it brings something beautiful into your everyday."
	case "cancelled":
		return "If you need help with this cancellation, our customer care team is here."
	default:
		if !order.Confirmed() {
			return "Check the payment status for the next step."
		}
		return "We will notify you as soon as it ships."
	}
}

func checkoutMoney(amount string) string {
	if value, ok := strings.CutPrefix(amount, "INR "); ok {
		return "₹" + value
	}
	return amount
}

func orderDateLabel(order viewmodels.Order) string {
	if order.Confirmed() || order.HasPaymentReceipt() {
		return "Order date"
	}
	return "Saved on"
}

func orderState(order viewmodels.Order) string {
	state := strings.TrimSpace(order.State)
	if state == "" {
		state = order.Status
	}
	return strings.ToLower(strings.TrimSpace(state))
}

func firstReturn(returns []viewmodels.Return) viewmodels.Return {
	if len(returns) == 0 {
		return viewmodels.Return{}
	}
	return returns[0]
}

func returnAt(returns []viewmodels.Return, index int) viewmodels.Return {
	if index < 0 || index >= len(returns) {
		return viewmodels.Return{}
	}
	return returns[index]
}

func returnCount(returns []viewmodels.Return, tab string) int {
	count := 0
	for _, item := range returns {
		if returnMatchesTab(item.Status, tab) {
			count++
		}
	}
	return count
}

func returnSubset(returns []viewmodels.Return, tab string) []viewmodels.Return {
	tab = strings.ToLower(strings.TrimSpace(tab))
	filtered := make([]viewmodels.Return, 0, len(returns))
	for _, item := range returns {
		if returnMatchesTab(item.Status, tab) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func returnMatchesTab(status, tab string) bool {
	status = strings.ToLower(strings.TrimSpace(status))
	switch strings.ToLower(strings.TrimSpace(tab)) {
	case "refunds":
		return status == "refunded" || strings.Contains(status, "refund")
	case "closed":
		return status == "declined" || status == "rejected" || status == "cancelled" || status == "closed"
	default:
		return !returnMatchesTab(status, "refunds") && !returnMatchesTab(status, "closed")
	}
}

func returnStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pending":
		return "Pending review"
	case "approved":
		return "Approved"
	case "received":
		return "Item received"
	case "rejected":
		return "Declined"
	case "refunded":
		return "Refunded"
	default:
		return status
	}
}

func returnActionLabel(status string) string {
	if strings.Contains(strings.ToLower(strings.TrimSpace(status)), "refund") {
		return "View refund details"
	}
	return "View request"
}

func returnTabClass(filters url.Values, tab string) string {
	if strings.EqualFold(filters.Get("tab"), tab) || (tab == "" && filters.Get("tab") == "") {
		return "active"
	}
	return ""
}

func returnTabCurrent(filters url.Values, tab string) string {
	if returnTabClass(filters, tab) == "active" {
		return "page"
	}
	return ""
}

func productAt(products []viewmodels.Product, index int) viewmodels.Product {
	if index < 0 || index >= len(products) {
		return viewmodels.Product{}
	}
	return products[index]
}

func brandProducts(products []viewmodels.Product, brand string) []viewmodels.Product {
	result := make([]viewmodels.Product, 0)
	for _, product := range products {
		if strings.EqualFold(product.BrandName, brand) || strings.EqualFold(product.Seller, brand) {
			result = append(result, product)
		}
	}
	return result
}

func sellerProducts(products []viewmodels.Product, seller string) []viewmodels.Product {
	result := make([]viewmodels.Product, 0)
	for _, product := range products {
		if strings.EqualFold(product.Seller, seller) {
			result = append(result, product)
		}
	}
	return result
}

func paymentStateLabel(state string) string {
	switch state {
	case "success":
		return "Success"
	case "failed":
		return "Failed"
	default:
		return "Pending"
	}
}

func paymentStateTitle(state string) string {
	switch state {
	case "success":
		return "Payment successful"
	case "failed":
		return "Payment failed"
	default:
		return "Payment pending"
	}
}

func paymentStateDescription(state string) string {
	switch state {
	case "success":
		return "Your payment was captured and matched to the order."
	case "failed":
		return "The payment did not complete. Your order was not charged twice."
	default:
		return "The payment is waiting for confirmation from the payment network."
	}
}

func paymentStateHeading(state string) string {
	switch state {
	case "success":
		return "Payment captured"
	case "failed":
		return "Action needed"
	default:
		return "Reconciliation in progress"
	}
}

func paymentStateCopy(state string) string {
	switch state {
	case "success":
		return "The payment gateway confirmed the transaction and Weevcrafts has recorded it against your order."
	case "failed":
		return "You can retry with another method or contact support with the reference below. No duplicate order will be created."
	default:
		return "We are checking the gateway callback. If the status does not change, support can reconcile the reference manually."
	}
}

func paymentStateReference(state string) string {
	switch state {
	case "success":
		return "#PAY25603421"
	case "failed":
		return "#PAY25601432"
	default:
		return "#PAY25602912"
	}
}

func paymentStateNextStep(state string) string {
	switch state {
	case "success":
		return "No action required"
	case "failed":
		return "Retry or contact support"
	default:
		return "Wait for gateway confirmation"
	}
}

func paymentStateIcon(state string) string {
	switch state {
	case "success":
		return "check_circle"
	case "failed":
		return "error"
	default:
		return "hourglass_top"
	}
}

func paymentActivityClass(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "failed":
		return "danger"
	case "pending":
		return "review"
	default:
		return "success"
	}
}

func productReturnDays(p viewmodels.Product) int {
	if p.ReturnWindowDays > 0 {
		return p.ReturnWindowDays
	}
	return 7
}

func productPreparationText(days int) string {
	if days <= 0 {
		return "Same working day"
	}
	if days == 1 {
		return "1 working day"
	}
	return fmt.Sprintf("%d working days", days)
}

func listingTitle(p viewmodels.CustomerPage) string {
	if p.Route == "/featured-products" {
		return "Featured products"
	}

	if p.StorefrontTemplate.Title != "" {
		return p.StorefrontTemplate.Title
	}
	if p.Query != "" {
		return "Search results for “" + p.Query + "”"
	}
	if p.Category == "home" {
		return "Explore Home & Living"
	}
	if p.Category != "" {
		return strings.Title(strings.ReplaceAll(p.Category, "-", " "))
	}
	if p.DestinationCountry == "US" {
		return "Shop the US collection"
	}
	return "Explore handmade finds"
}

func listingDescription(p viewmodels.CustomerPage) string {
	if p.DestinationCountry == "US" {
		return "Prices in USD. Review shipping, duties and taxes at checkout."
	}
	if p.Route == "/featured-products" {
		return "Maker selections and customer favourites, available now."
	}

	if p.StorefrontTemplate.Description != "" {
		return p.StorefrontTemplate.Description
	}
	if p.Query != "" {
		return "Thoughtfully made pieces that match your search, from verified Indian makers."
	}
	if p.Category == "home" {
		return "Handcrafted home decor that brings warmth, heritage and meaning to your everyday spaces."
	}
	if p.Category != "" {
		return "Thoughtful pieces from independent Indian makers, made slowly and meant to last."
	}
	return "Timeless pieces and the stories of the people who make them."
}

func normalizedSort(sort string) string {
	if sort == "" {
		return "relevance"
	}
	return sort
}

func hasFilter(filters url.Values, key, value string) bool {
	for _, candidate := range filters[key] {
		if candidate == value || key == "category" && equivalentTextileCategory(candidate, value) {
			return true
		}
	}
	return false
}

func equivalentTextileCategory(left, right string) bool {
	return (left == "sarees" && right == "textiles") || (left == "textiles" && right == "sarees")
}

func filterCount(counts map[string]int, key, value string) string {
	if count := counts[key+":"+value]; count > 0 {
		return "(" + strconv.Itoa(count) + ")"
	}
	return ""
}

func listingURL(p viewmodels.CustomerPage, page int) string {
	values := url.Values{}
	for key, entries := range p.Filters {
		if key == "page" {
			continue
		}
		for _, entry := range entries {
			values.Add(key, entry)
		}
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	query := values.Encode()
	if query == "" {
		return listingPath(p)
	}
	return listingPath(p) + "?" + query
}

func makerPath(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "mithila arts":
		return "/makers/mithila-arts"
	case "weaver's touch":
		return "/makers/weavers-touch"
	case "clay & co.":
		return "/makers/clay-and-co"
	case "the rustic home":
		return "/makers/rustic-home"
	default:
		return "/makers/mithila-arts"
	}
}

func sellerPath(product viewmodels.Product) string {
	if product.SellerSlug != "" {
		return "/makers/" + url.PathEscape(product.SellerSlug)
	}
	return makerPath(product.Seller)
}

func productDescription(product viewmodels.Product) string {
	if description := strings.TrimSpace(product.Description); description != "" {
		return description
	}
	return "The seller has not provided a product description."
}

func productStockMessage(product viewmodels.Product) string {
	for _, variant := range product.Variants {
		if (selectedProductVariant(variant, product) || len(product.Variants) == 1) && variant.StockMessage != "" {
			return variant.StockMessage
		}
	}
	if product.InStock {
		return "In stock"
	}
	return "Currently unavailable"
}

func productCheckoutBlocked(product viewmodels.Product) bool {
	for _, variant := range product.Variants {
		if selectedProductVariant(variant, product) || len(product.Variants) == 1 {
			return variant.CheckoutBlocked
		}
	}
	return false
}

func firstProductVariant(product viewmodels.Product) viewmodels.ProductVariant {
	if len(product.Variants) == 0 {
		return viewmodels.ProductVariant{}
	}
	return product.Variants[0]
}

func primaryProductMediaID(product viewmodels.Product) string {
	for _, media := range product.Media {
		if media.IsPrimary || media.URL == product.ImageURL {
			return media.ID
		}
	}
	return ""
}

func selectedProductVariant(variant viewmodels.ProductVariant, product viewmodels.Product) bool {
	return variant.ID != "" && variant.ID == strconv.FormatInt(product.VariantID, 10)
}

func quickViewVariantID(product viewmodels.Product) string {
	if len(product.Variants) == 1 && !showVariantChoice(product) {
		return product.Variants[0].ID
	}
	return ""
}

// orderDetailsURL retains the server-sanitized queue position when available.
func orderDetailsURL(order viewmodels.Order) string {
	if order.DetailsURL != "" {
		return order.DetailsURL
	}
	return orderPath(order.Number)
}

func customerQueueCount(p viewmodels.CustomerPage, status string) int {
	if p.OrderTotals != nil {
		return p.OrderTotals[status]
	}
	return orderCount(p.Orders, status)
}

func customerQueueOrders(p viewmodels.CustomerPage) []viewmodels.Order {
	if p.OrdersPageLoaded {
		return p.Orders
	}
	return orderSubset(p.Orders, p.Filters.Get("status"))
}

func customerQueuePageURL(p viewmodels.CustomerPage, page int) string {
	values := url.Values{}
	if status := p.Filters.Get("status"); status != "" {
		values.Set("status", status)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if len(values) == 0 {
		return "/orders"
	}
	return "/orders?" + values.Encode()
}

func customerQueueStart(p viewmodels.CustomerPage) int {
	if len(p.Orders) == 0 {
		return 0
	}
	return (p.Page-1)*20 + 1
}
func customerQueueEnd(p viewmodels.CustomerPage) int { return (p.Page-1)*20 + len(p.Orders) }
func customerOrderBackURL(p viewmodels.CustomerPage) string {
	if p.OrderListURL != "" {
		return p.OrderListURL
	}
	return "/orders"
}
func customerSupportURL(number string) string {
	if number == "" {
		return "/contact"
	}
	return "/contact?order=" + url.QueryEscape(number)
}

func listingPath(p viewmodels.CustomerPage) string {
	switch p.Route {
	case "/featured-products", "/search", "/gift-finder", "/deals":
		return p.Route
	}
	return "/products"
}
