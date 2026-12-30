package mobileapi

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/adapters/postgres"
	domaincatalog "github.com/wecratfs/commerce/internal/domain/catalog"
	domainstorefront "github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) servePublic(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET method is required.")
		return
	}
	switch {
	case path == "/public/bootstrap":
		h.publicBootstrap(w, r)
	case path == "/public/categories":
		h.publicCategories(w, r)
	case path == "/public/makers":
		h.publicMakers(w, r)
	case strings.HasPrefix(path, "/public/makers/"):
		idRaw := strings.TrimPrefix(path, "/public/makers/")
		h.publicMakerDetail(w, r, idRaw)
	case path == "/public/brands":
		h.publicBrands(w, r)
	case path == "/public/search/suggest":
		h.publicSearchSuggest(w, r)
	case path == "/public/gift-finder":
		h.publicGiftFinder(w, r)
	case strings.HasPrefix(path, "/public/products/"):
		slug := strings.TrimPrefix(path, "/public/products/")
		h.publicProductDetail(w, r, slug)
	case path == "/public/policies":
		h.publicPolicies(w, r)
	case path == "/public/asset":
		h.publicAsset(w, r)
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Public mobile endpoint not found.")
	}
}

// publicGiftFinder keeps gifting discovery server-authoritative. Budget and
// stock are applied by the catalogue search service, while a postal code and
// needed-by date cause each returned product to be checked by the configured
// delivery reader before it is marked confirmed.
func (h *Handler) publicGiftFinder(w http.ResponseWriter, r *http.Request) {
	if h.deps.Search == nil {
		writeError(w, http.StatusServiceUnavailable, "SEARCH_UNAVAILABLE", "Gift finder is temporarily unavailable.")
		return
	}
	query := r.URL.Query()
	occasion := strings.ToLower(strings.TrimSpace(query.Get("occasion")))
	maxPrice, _ := strconv.ParseInt(strings.TrimSpace(query.Get("max_price_cents")), 10, 64)
	if maxPrice == 0 {
		if rupees, parseErr := strconv.ParseInt(strings.TrimSpace(query.Get("max_price")), 10, 64); parseErr == nil && rupees > 0 {
			maxPrice = rupees * 100
		}
	}
	if maxPrice < 0 {
		maxPrice = 0
	}
	postalCode := strings.TrimSpace(query.Get("postal_code"))
	neededByRaw := strings.TrimSpace(query.Get("needed_by"))
	var neededBy time.Time
	if neededByRaw != "" {
		parsed, err := time.Parse("2006-01-02", neededByRaw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_NEEDED_BY", "Use a needed-by date in YYYY-MM-DD format.")
			return
		}
		neededBy = parsed.UTC()
		if neededBy.Before(time.Now().UTC().Truncate(24 * time.Hour)) {
			writeError(w, http.StatusBadRequest, "INVALID_NEEDED_BY", "The needed-by date must be today or later.")
			return
		}
	}
	if postalCode != "" && (len(postalCode) != 6 || postalCode[0] == '0' || strings.Trim(postalCode, "0123456789") != "") {
		writeError(w, http.StatusBadRequest, "INVALID_POSTAL_CODE", "Enter a six-digit Indian PIN code.")
		return
	}
	occasionQuery := map[string]string{
		"birthday":     "gift",
		"housewarming": "home",
		"wedding":      "gift",
		"thank-you":    "gift",
		"thank_you":    "gift",
	}[occasion]
	searchOptions := ports.ProductSearchOptions{
		Query: occasionQuery, MaxPriceCents: maxPrice, InStock: true, DatabaseOnly: true,
		Sort: "price_asc", Limit: 12,
	}
	products, total, _, err := h.deps.Search.SearchWithFilters(r.Context(), searchOptions)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SEARCH_UNAVAILABLE", "Gift finder is temporarily unavailable.")
		return
	}
	// Occasion vocabulary is advisory. If the indexed catalogue has no exact
	// occasion matches, keep the budget/stock promise and return curated
	// in-stock alternatives rather than an avoidable blank state.
	if total == 0 && occasionQuery != "" {
		searchOptions.Query = ""
		products, _, _, err = h.deps.Search.SearchWithFilters(r.Context(), searchOptions)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SEARCH_UNAVAILABLE", "Gift finder is temporarily unavailable.")
			return
		}
	}
	status := "not_checked"
	if postalCode != "" && !neededBy.IsZero() {
		status = "delivery_unavailable"
		confirmed := make([]domaincatalog.Product, 0, len(products))
		for _, product := range products {
			if h.deps.DeliveryChecker == nil {
				continue
			}
			result, deliveryErr := h.deps.DeliveryChecker.ProductDelivery(r.Context(), product.Slug, product.VariantID, 1, postalCode)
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
		products = confirmed
		if len(products) > 0 {
			status = "delivery_confirmed"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"occasion": occasion, "max_price_cents": maxPrice, "postal_code": postalCode,
		"needed_by": neededByRaw, "delivery_status": status, "products": products,
	}})
}

func (h *Handler) publicBootstrap(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var featured []domaincatalog.Product
	if r.URL.Query().Get("compact") != "1" && h.deps.Catalog != nil {
		if items, err := h.deps.Catalog.List(r.Context(), "", 12); err == nil {
			featured = items
		}
	}
	if featured == nil {
		featured = []domaincatalog.Product{}
	}

	categories := h.loadPublicCategories(r)
	var settings ports.StorefrontSettings
	if h.deps.Pool != nil {
		if s, err := postgres.NewManagementRepository(h.deps.Pool).StorefrontSettings(r.Context()); err == nil {
			settings = s
		}
	}

	var revision int64
	heroConfig := domainstorefront.Defaults()
	if h.deps.Pool != nil {
		if rev, err := postgres.ReadPublishedStorefront(r.Context(), h.deps.Pool); err == nil && len(rev.Config.Slides) > 0 {
			revision = rev.ID
			heroConfig = rev.Config
		}
	}
	orderedSlides := heroConfig.OrderedSlides()
	heroSlides := make([]map[string]any, 0, len(orderedSlides))
	for _, slide := range orderedSlides {
		heroSlides = append(heroSlides, map[string]any{
			"id":           slide.ID,
			"title":        slide.Title,
			"text":         slide.Text,
			"kicker":       slide.Kicker,
			"image":        slide.Image,
			"mobile_image": slide.MobileImage,
			"alt":          slide.Alt,
			"button": map[string]any{
				"label": slide.Button.Label,
				"url":   slide.Button.URL,
			},
			"secondary": map[string]any{
				"label": slide.Secondary.Label,
				"url":   slide.Secondary.URL,
			},
		})
	}

	role := "guest"
	authenticated := false
	var userID int64
	if s, _, ok := h.session(r); ok {
		authenticated = true
		userID = s.UserID
		if len(s.RoleSlugs) == 1 {
			role = s.RoleSlugs[0]
		}
	}
	cartCount := 0
	if h.deps.Cart != nil {
		_, guestHash := h.guestCartToken(r)
		if userID > 0 || guestHash != "" {
			if cart, err := h.deps.Cart.GetOrCreate(r.Context(), userID, guestHash); err == nil {
				for _, item := range cart.Items {
					cartCount += item.Quantity
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"contract_version":    1,
			"storefront_revision": revision,
			"featured_products":   featured,
			"categories":          categories,
			"hero_slides":         heroSlides,
			"hero_motion":         heroConfig.HeroMotion,
			"supported_languages": []map[string]string{{"code": "en", "label": "English"}, {"code": "hi", "label": "हिन्दी"}, {"code": "te", "label": "తెలుగు"}},
			"settings": map[string]any{
				"support_email":        settings.SupportEmail,
				"shipping_information": settings.ShippingInformation,
				"social_links":         settings.SocialLinks(),
			},
			"config": map[string]any{
				"firebase_enabled": h.deps.FirebaseEnabled,
				"checkout_enabled": h.deps.CheckoutEnabled,
				"payment_mode":     h.deps.PaymentMode,
				"razorpay_key_id":  h.deps.RazorpayKeyID,
				"no_payment_demo":  h.deps.NoPaymentDemo,
				"local_mode":       h.deps.LocalMode && !strings.EqualFold(h.deps.Environment, "production"),
			},
			"session": map[string]any{
				"authenticated": authenticated,
				"capabilities":  capabilitiesForRole(role),
				"cart_count":    cartCount,
			},
		},
	})
}

func (h *Handler) loadPublicCategories(r *http.Request) []map[string]any {
	categories := []map[string]any{}
	if h.deps.Pool == nil {
		return categories
	}
	// The subquery groups by category and product before the outer counts.
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT c.slug, c.name, COALESCE(c.description,''), COALESCE(c.image_url,''), c.display_order, c.show_in_navigation,
		       COUNT(eligible.product_id), COUNT(eligible.product_id) FILTER (WHERE eligible.stocked)
		FROM categories c
		LEFT JOIN (
			SELECT pc.category_slug, p.id AS product_id, bool_or(COALESCE(i.available_quantity,0)>0) AS stocked
			FROM product_categories pc
			JOIN products p ON p.id=pc.product_id AND p.status='approved'
			JOIN sellers s ON s.id=p.seller_id AND s.status='active'
			JOIN product_search_documents sd ON sd.product_id=p.id
			JOIN product_variants v ON v.product_id=p.id AND v.status='active'
			LEFT JOIN inventory_stock i ON i.variant_id=v.id
			GROUP BY pc.category_slug,p.id
		) eligible ON eligible.category_slug=c.slug
		GROUP BY c.slug,c.name,c.description,c.image_url,c.display_order,c.show_in_navigation
		ORDER BY c.display_order, c.name`)
	if err != nil {
		return categories
	}
	defer rows.Close()
	for rows.Next() {
		var slug, name, desc, imageURL string
		var order int
		var nav bool
		var count, stocked int64
		if rows.Scan(&slug, &name, &desc, &imageURL, &order, &nav, &count, &stocked) == nil {
			categories = append(categories, map[string]any{
				"slug":               slug,
				"name":               name,
				"description":        desc,
				"image_url":          imageURL,
				"display_order":      order,
				"show_in_navigation": nav,
				"product_count":      count,
				"in_stock_count":     stocked,
			})
		}
	}
	return categories
}

func (h *Handler) publicCategories(w http.ResponseWriter, r *http.Request) {
	writeCategories(w, r, h.loadPublicCategories(r))
}

func writeCategories(w http.ResponseWriter, r *http.Request, categories []map[string]any) {
	// Recompute inventory before validation. No shared caching and no stale stock window.
	body, err := json.Marshal(map[string]any{"data": categories})
	if err != nil {
		writeError(w, 500, "CATEGORY_ERROR", "Categories unavailable.")
		return
	}
	tag := fmt.Sprintf(`W/"%x"`, sha256.Sum256(body))
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", tag)
	for _, candidate := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimPrefix(strings.TrimSpace(candidate), "W/") == tag[2:] {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(append(body, '\n'))
}

func (h *Handler) publicMakers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	makers := []map[string]any{}
	var limit any // NULL preserves the original unbounded directory for old clients.
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = min(n, 100)
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if h.deps.Pool == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": makers})
		return
	}
	var userID int64
	if s, _, ok := h.session(r); ok {
		userID = s.UserID
	}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT s.id, s.display_name, COALESCE(s.public_location,''), COALESCE(s.public_story,''),
		       COALESCE(s.public_technique,''), COALESCE(s.public_portrait,''),
		       COUNT(DISTINCT p.id) FILTER (WHERE p.status='approved'),
		       COALESCE(ROUND(AVG(pr.rating),1)::text, ''),
		       COALESCE((SELECT image_url FROM products WHERE seller_id=s.id AND status='approved' ORDER BY id LIMIT 1), ''),
		       CASE WHEN $1::bigint>0 THEN EXISTS(SELECT 1 FROM seller_follows sf WHERE sf.user_id=$1 AND sf.seller_id=s.id) ELSE false END,
		       (SELECT COUNT(*) FROM seller_follows sf WHERE sf.seller_id=s.id)
		FROM sellers s
		JOIN products p ON p.seller_id=s.id AND p.status='approved'
		LEFT JOIN product_reviews pr ON pr.product_id=p.id AND pr.status='published'
		WHERE s.status='active'
		GROUP BY s.id, s.display_name, s.public_location, s.public_story, s.public_technique, s.public_portrait
		ORDER BY s.display_name, s.id LIMIT $2 OFFSET $3`, userID, limit, max(offset, 0))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "MAKERS_UNAVAILABLE", "Makers could not be loaded.")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, count, followers int64
		var name, loc, story, technique, portrait, rating, hero string
		var following bool
		if rows.Scan(&id, &name, &loc, &story, &technique, &portrait, &count, &rating, &hero, &following, &followers) == nil {
			makers = append(makers, map[string]any{
				"id":             id,
				"name":           name,
				"location":       loc,
				"story":          story,
				"technique":      technique,
				"portrait_url":   portrait,
				"hero_image_url": hero,
				"product_count":  count,
				"rating":         rating,
				"following":      following,
				"follower_count": followers,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": makers})
}

func (h *Handler) publicMakerDetail(w http.ResponseWriter, r *http.Request, idRaw string) {
	makerID, ok := parsePositiveID(idRaw)
	if !ok || h.deps.Pool == nil {
		writeError(w, http.StatusNotFound, "MAKER_NOT_FOUND", "Maker not found.")
		return
	}
	var userID int64
	if s, _, authOK := h.session(r); authOK {
		userID = s.UserID
	}
	var id, productCount, followerCount int64
	var name, loc, story, technique, portrait, rating string
	var specialties []string
	var following bool
	err := h.deps.Pool.QueryRow(r.Context(), `
		SELECT s.id, s.display_name, COALESCE(s.public_location,''), COALESCE(s.public_story,''),
		       COALESCE(s.public_technique,''), COALESCE(s.public_portrait,''),
		       COALESCE(s.craft_specialties, ARRAY[]::text[]),
		       COUNT(DISTINCT p.id) FILTER (WHERE p.status='approved'),
		       COALESCE(ROUND(AVG(pr.rating),1)::text, ''),
		       CASE WHEN $2::bigint>0 THEN EXISTS(SELECT 1 FROM seller_follows sf WHERE sf.user_id=$2 AND sf.seller_id=s.id) ELSE false END,
		       (SELECT COUNT(*) FROM seller_follows sf WHERE sf.seller_id=s.id)
		FROM sellers s
		LEFT JOIN products p ON p.seller_id=s.id AND p.status='approved'
		LEFT JOIN product_reviews pr ON pr.product_id=p.id AND pr.status='published'
		WHERE s.id=$1 AND s.status='active'
		GROUP BY s.id`, makerID, userID).Scan(&id, &name, &loc, &story, &technique, &portrait, &specialties, &productCount, &rating, &following, &followerCount)
	if err != nil {
		// Fall back if craft_specialties column is absent on older migrations
		err = h.deps.Pool.QueryRow(r.Context(), `
			SELECT s.id, s.display_name, COALESCE(s.public_location,''), COALESCE(s.public_story,''),
			       COALESCE(s.public_technique,''), COALESCE(s.public_portrait,''),
			       COUNT(DISTINCT p.id) FILTER (WHERE p.status='approved'),
			       COALESCE(ROUND(AVG(pr.rating),1)::text, ''),
			       CASE WHEN $2::bigint>0 THEN EXISTS(SELECT 1 FROM seller_follows sf WHERE sf.user_id=$2 AND sf.seller_id=s.id) ELSE false END,
			       (SELECT COUNT(*) FROM seller_follows sf WHERE sf.seller_id=s.id)
			FROM sellers s
			LEFT JOIN products p ON p.seller_id=s.id AND p.status='approved'
			LEFT JOIN product_reviews pr ON pr.product_id=p.id AND pr.status='published'
			WHERE s.id=$1 AND s.status='active'
			GROUP BY s.id`, makerID, userID).Scan(&id, &name, &loc, &story, &technique, &portrait, &productCount, &rating, &following, &followerCount)
		if err != nil {
			writeError(w, http.StatusNotFound, "MAKER_NOT_FOUND", "Maker not found.")
			return
		}
	}
	if specialties == nil {
		specialties = []string{}
	}
	products := []map[string]any{}
	pRows, pErr := h.deps.Pool.Query(r.Context(), `
		SELECT id, slug, name, category_slug, COALESCE(image_url,''), price_cents, COALESCE(compare_at_cents,0), rating, review_count, COALESCE(delivery_label,'')
		FROM products WHERE seller_id=$1 AND status='approved' ORDER BY featured_pinned DESC, featured_rank, id DESC`, makerID)
	if pErr == nil {
		defer pRows.Close()
		for pRows.Next() {
			var pid, price, compareAt int64
			var revCount int
			var ratingNum float64
			var slug, pname, cat, img, deliv string
			if pRows.Scan(&pid, &slug, &pname, &cat, &img, &price, &compareAt, &ratingNum, &revCount, &deliv) == nil {
				products = append(products, map[string]any{
					"id": pid, "slug": slug, "name": pname, "category_slug": cat,
					"image_url": img, "price_cents": price, "compare_at_cents": compareAt,
					"rating": ratingNum, "review_count": revCount, "delivery_label": deliv,
				})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"maker": map[string]any{
				"id": id, "name": name, "location": loc, "story": story,
				"technique": technique, "portrait_url": portrait, "specialties": specialties,
				"product_count": productCount, "rating": rating,
				"following": following, "follower_count": followerCount,
			},
			"products": products,
		},
	})
}

func (h *Handler) publicBrands(w http.ResponseWriter, r *http.Request) {
	brands := []map[string]any{}
	if h.deps.Pool == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": brands})
		return
	}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT b.slug, b.name, COUNT(p.id) FILTER (WHERE p.status='approved')
		FROM brands b
		LEFT JOIN products p ON p.brand_slug=b.slug
		GROUP BY b.slug, b.name
		HAVING COUNT(p.id) FILTER (WHERE p.status='approved') > 0
		ORDER BY b.name`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "BRANDS_UNAVAILABLE", "Brands could not be loaded.")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var slug, name string
		var count int64
		if rows.Scan(&slug, &name, &count) == nil {
			brands = append(brands, map[string]any{
				"slug": slug, "name": name, "product_count": count,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": brands})
}

func (h *Handler) publicSearchSuggest(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	result := map[string]any{
		"products":   []any{},
		"categories": []any{},
		"makers":     []any{},
	}
	if q == "" || h.deps.Pool == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": result})
		return
	}
	pattern := "%" + q + "%"
	prods := []map[string]any{}
	if rows, err := h.deps.Pool.Query(r.Context(), `SELECT slug, name, COALESCE(image_url,''), price_cents, COALESCE(category_slug,'') FROM products WHERE status='approved' AND (name ILIKE $1 OR description ILIKE $1) ORDER BY featured_rank, id DESC LIMIT 6`, pattern); err == nil {
		defer rows.Close()
		for rows.Next() {
			var slug, name, img, cat string
			var price int64
			if rows.Scan(&slug, &name, &img, &price, &cat) == nil {
				prods = append(prods, map[string]any{"slug": slug, "name": name, "image_url": img, "price_cents": price, "category_slug": cat})
			}
		}
	}
	cats := []map[string]any{}
	if rows, err := h.deps.Pool.Query(r.Context(), `SELECT slug, name FROM categories WHERE name ILIKE $1 OR slug ILIKE $1 ORDER BY display_order LIMIT 4`, pattern); err == nil {
		defer rows.Close()
		for rows.Next() {
			var slug, name string
			if rows.Scan(&slug, &name) == nil {
				cats = append(cats, map[string]any{"slug": slug, "name": name})
			}
		}
	}
	makers := []map[string]any{}
	if rows, err := h.deps.Pool.Query(r.Context(), `SELECT id, display_name, COALESCE(public_location,'') FROM sellers WHERE status='active' AND display_name ILIKE $1 ORDER BY display_name LIMIT 4`, pattern); err == nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name, loc string
			if rows.Scan(&id, &name, &loc) == nil {
				makers = append(makers, map[string]any{"id": id, "name": name, "location": loc})
			}
		}
	}
	result["products"] = prods
	result["categories"] = cats
	result["makers"] = makers
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

func (h *Handler) publicProductDetail(w http.ResponseWriter, r *http.Request, slugRaw string) {
	if h.deps.Catalog == nil {
		writeError(w, http.StatusServiceUnavailable, "CATALOG_UNAVAILABLE", "Catalog service is unavailable.")
		return
	}
	slug, err := url.PathUnescape(strings.TrimSpace(slugRaw))
	if err != nil || slug == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found.")
		return
	}
	product, err := h.deps.Catalog.GetForCountry(r.Context(), slug, r.URL.Query().Get("country_code"))
	if err != nil {
		writeError(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "Product not found.")
		return
	}

	var seller map[string]any
	var delivery *ports.ProductDeliveryResult
	prepDays := 0
	returnable := false
	returnWindowDays := 0
	returnClass := ""
	reviews := []map[string]any{}
	variants := []map[string]any{}
	related := []domaincatalog.Product{}
	wishlisted := false
	var userID int64
	if s, _, authOK := h.session(r); authOK {
		userID = s.UserID
	}
	if h.deps.Pool != nil {
		_ = h.deps.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(preparation_days, 0), COALESCE(returnable, false), COALESCE(return_window_days, 0), COALESCE(return_class, '')
			FROM products WHERE id=$1`, product.ID).Scan(&prepDays, &returnable, &returnWindowDays, &returnClass)
		var sID int64
		var sName, sLoc, sStory, sPortrait string
		var following bool
		if err := h.deps.Pool.QueryRow(r.Context(), `
			SELECT s.id, s.display_name, COALESCE(s.public_location,''), COALESCE(s.public_story,''), COALESCE(s.public_portrait,''),
			       CASE WHEN $2::bigint>0 THEN EXISTS(SELECT 1 FROM seller_follows sf WHERE sf.user_id=$2 AND sf.seller_id=s.id) ELSE false END
			FROM products p JOIN sellers s ON s.id=p.seller_id WHERE p.id=$1`, product.ID, userID).Scan(&sID, &sName, &sLoc, &sStory, &sPortrait, &following); err == nil {
			seller = map[string]any{"id": sID, "name": sName, "location": sLoc, "story": sStory, "portrait_url": sPortrait, "following": following}
		}
		if userID > 0 {
			_ = h.deps.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM wishlist_items WHERE user_id=$1 AND product_id=$2)`, userID, product.ID).Scan(&wishlisted)
		}
		if rRows, rErr := h.deps.Pool.Query(r.Context(), `
			SELECT pr.id, pr.rating, pr.title, pr.body, pr.verified_purchase, u.display_name, pr.created_at,
			       COALESCE((SELECT array_agg(rp.photo_url ORDER BY rp.id) FROM review_photos rp WHERE rp.review_id=pr.id), ARRAY[]::text[])
			FROM product_reviews pr JOIN users u ON u.id=pr.user_id
			WHERE pr.product_id=$1 AND pr.status='published'
			ORDER BY pr.created_at DESC, pr.id DESC LIMIT 30`, product.ID); rErr == nil {
			defer rRows.Close()
			for rRows.Next() {
				var rid int64
				var rating int
				var title, body, author string
				var verified bool
				var created time.Time
				var photos []string
				if rRows.Scan(&rid, &rating, &title, &body, &verified, &author, &created, &photos) == nil {
					if photos == nil {
						photos = []string{}
					}
					reviews = append(reviews, map[string]any{
						"id": rid, "rating": rating, "title": title, "body": body,
						"verified_purchase": verified, "author": author,
						"created_at": created.UTC().Format(time.RFC3339), "photos": photos,
					})
				}
			}
		}
		if vRows, vErr := h.deps.Pool.Query(r.Context(), `
			SELECT pv.id, pv.name, pv.sku, pv.price_cents, COALESCE(pv.compare_at_cents, 0),
			       pv.compare_at_cents IS NOT NULL, COALESCE(i.available_quantity, 0),
			       COALESCE(pv.attributes, '{}'::jsonb), pv.media_id, COALESCE('/media/products/'||pm.id::text, ''),
			       COALESCE(pv.shipping_weight_g, 0), COALESCE(pv.shipping_length_cm, 0),
			       COALESCE(pv.shipping_width_cm, 0), COALESCE(pv.shipping_height_cm, 0), COALESCE(pv.return_class, '')
			FROM product_variants pv
			LEFT JOIN inventory_stock i ON i.variant_id = pv.id
			LEFT JOIN product_media pm ON pm.id = pv.media_id AND pm.product_id = pv.product_id AND pm.status = 'ready' AND pm.visibility = 'public'
			WHERE pv.product_id = $1 AND pv.status = 'active'
			ORDER BY (COALESCE(i.available_quantity, 0) > 0) DESC, pv.sort_order ASC, pv.id ASC`, product.ID); vErr == nil {
			defer vRows.Close()
			for vRows.Next() {
				var vid, vPrice, vCompare int64
				var vAvail, wG, lCM, wCM, hCM int
				var vName, vSKU, vImage, vReturnClass string
				var hasCompare bool
				var attrsRaw []byte
				var mediaID *int64
				if vRows.Scan(&vid, &vName, &vSKU, &vPrice, &vCompare, &hasCompare, &vAvail, &attrsRaw, &mediaID, &vImage, &wG, &lCM, &wCM, &hCM, &vReturnClass) == nil {
					// US retail price is approved per product listing. The shared
					// variant table remains INR-facing, so expose the approved USD
					// amount consistently on every customer-facing variant choice.
					if strings.EqualFold(strings.TrimSpace(product.Currency), "USD") && product.PriceCents > 0 {
						vPrice = product.PriceCents
						vCompare = 0
						hasCompare = false
					}
					var attrs map[string]string
					if len(attrsRaw) > 0 && string(attrsRaw) != "{}" {
						_ = json.Unmarshal(attrsRaw, &attrs)
					}
					variants = append(variants, map[string]any{
						"id": vid, "name": vName, "sku": vSKU, "price_cents": vPrice,
						"compare_at_cents": vCompare, "has_compare_at": hasCompare && vCompare > vPrice,
						"available": vAvail, "attributes": attrs, "media_id": mediaID, "image_url": vImage,
						"shipping_weight_g": wG, "shipping_length_cm": lCM,
						"shipping_width_cm": wCM, "shipping_height_cm": hCM, "return_class": vReturnClass,
					})
				}
			}
		}
	}
	if product.CategorySlug != "" {
		if items, err := h.deps.Catalog.ListForCountry(r.Context(), product.CategorySlug, r.URL.Query().Get("country_code"), 8); err == nil {
			for _, item := range items {
				if item.ID != product.ID {
					related = append(related, item)
					if len(related) == 4 {
						break
					}
				}
			}
		}
	}
	if pin := strings.TrimSpace(r.URL.Query().Get("pin")); pin != "" {
		if h.deps.DeliveryChecker == nil {
			unavailable := ports.ProductDeliveryResult{State: "unavailable"}
			delivery = &unavailable
		} else {
			variantID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("variant_id")), 10, 64)
			qty, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("quantity")))
			if qty < 1 {
				qty = 1
			}
			if res, dErr := h.deps.DeliveryChecker.ProductDelivery(r.Context(), product.Slug, variantID, qty, pin); dErr == nil {
				delivery = &res
			} else {
				unavailable := ports.ProductDeliveryResult{State: "unavailable"}
				delivery = &unavailable
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"product":            product,
			"preparation_days":   prepDays,
			"returnable":         returnable,
			"return_window_days": returnWindowDays,
			"return_class":       returnClass,
			"delivery":           delivery,
			"variants":           variants,
			"seller":             seller,
			"reviews":            reviews,
			"related_products":   related,
			"wishlisted":         wishlisted,
		},
	})
}

func (h *Handler) publicAsset(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if (!strings.HasPrefix(key, "reviews/") && !strings.HasPrefix(key, "seller-portraits/")) || strings.Contains(key, "..") {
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
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = io.Copy(w, io.LimitReader(body, info.ByteSize))
}

func (h *Handler) publicPolicies(w http.ResponseWriter, r *http.Request) {
	var settings ports.StorefrontSettings
	if h.deps.Pool != nil {
		if s, err := postgres.NewManagementRepository(h.deps.Pool).StorefrontSettings(r.Context()); err == nil {
			settings = s
		}
	}
	language := publicLanguage(r)
	sections, faq := localizedPublicPolicies(language)
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"language":             language,
			"support_email":        settings.SupportEmail,
			"shipping_information": localizedShippingInformation(settings.ShippingInformation, language),
			"sections":             sections,
			"faq":                  faq,
		},
	})
}

func publicLanguage(r *http.Request) string {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
	if value == "" {
		value = strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Accept-Language"), ",")[0]))
		value = strings.Split(value, "-")[0]
	}
	switch value {
	case "hi", "te":
		return value
	default:
		return "en"
	}
}

func localizedShippingInformation(value, language string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	switch language {
	case "hi":
		return "सामान भारत भर के कारीगर स्टूडियो से भेजे जाते हैं। पार्सल डिलीवरी का अनुमान वस्तु के वजन और आपके PIN कोड के आधार पर निकाला जाता है।"
	case "te":
		return "వస్తువులు భారతదేశంలోని కళాకారుల స్టూడియోల నుంచి నేరుగా పంపబడతాయి. పార్సెల్ డెలివరీ అంచనా వస్తువు బరువు మరియు మీ PIN కోడ్ ఆధారంగా లెక్కించబడుతుంది."
	default:
		return "Items ship directly from artisan studios across India. Parcel delivery quotes calculate per craft weight and destination PIN code."
	}
}

func localizedPublicPolicies(language string) ([]map[string]string, []map[string]string) {
	copy := map[string]struct {
		sections []map[string]string
		faq      []map[string]string
	}{
		"en": {
			sections: []map[string]string{
				{"slug": "shipping", "title": "Shipping & Handcrafted Dispatch", "summary": "Items ship directly from artisan studios across India. Parcel delivery quotes calculate per craft weight and destination PIN code."},
				{"slug": "returns", "title": "Returns, Claims & Cancellations", "summary": "Eligible handloom and ceramic items accept damage, defect, or mismatch claims within the live policy window with photographic evidence."},
				{"slug": "sustainability", "title": "Artisan Craft & Sustainability", "summary": "Every purchase sustains natural dyes, hand-spun fibres, small-batch kilns, and verified rural craftspeople."},
				{"slug": "privacy", "title": "Privacy & Data Rights", "summary": "Manage consents, marketing preferences, export requests, and account deletion directly in Privacy Center."},
			},
			faq: []map[string]string{
				{"q": "How do I track an order shipped by an artisan?", "a": "Open Orders, tap your order, and open Tracking & Packages to see courier AWB scans and delivery updates."},
				{"q": "Can I combine items from multiple makers?", "a": "Yes. Multi-maker carts split into tracked maker packages at checkout with transparent per-studio shipping quotes."},
				{"q": "How do I sell on WeevCrafts?", "a": "Register through the Seller studio flow, verify your phone by OTP, and complete your storefront and bank setup."},
			},
		},
		"hi": {
			sections: []map[string]string{
				{"slug": "shipping", "title": "शिपिंग और हस्तनिर्मित डिस्पैच", "summary": "सामान भारत भर के कारीगर स्टूडियो से सीधे भेजे जाते हैं। पार्सल डिलीवरी का अनुमान वस्तु के वजन और गंतव्य PIN कोड के आधार पर निकाला जाता है।"},
				{"slug": "returns", "title": "रिटर्न, दावे और रद्दीकरण", "summary": "योग्य हथकरघा और सिरेमिक वस्तुओं के लिए नीति अवधि में नुकसान, खराबी या गलत वस्तु के दावे फोटो प्रमाण के साथ स्वीकार किए जाते हैं।"},
				{"slug": "sustainability", "title": "कारीगर शिल्प और स्थिरता", "summary": "हर खरीद प्राकृतिक रंगों, हाथ से काते रेशों, छोटे बैच की भट्टियों और सत्यापित ग्रामीण कारीगरों को सहारा देती है।"},
				{"slug": "privacy", "title": "गोपनीयता और डेटा अधिकार", "summary": "सहमति, मार्केटिंग विकल्प, डेटा निर्यात और खाता हटाने के अनुरोध सीधे प्राइवेसी सेंटर में प्रबंधित करें।"},
			},
			faq: []map[string]string{
				{"q": "कारीगर द्वारा भेजे गए ऑर्डर को कैसे ट्रैक करें?", "a": "Orders खोलें, अपना ऑर्डर चुनें और Tracking & Packages खोलकर कूरियर AWB स्कैन और डिलीवरी अपडेट देखें।"},
				{"q": "क्या मैं कई कारीगरों की वस्तुएं एक साथ मंगा सकता हूं?", "a": "हां। चेकआउट पर कई कारीगरों वाली कार्ट अलग-अलग ट्रैक किए गए पैकेज में बंटती है और हर स्टूडियो की शिपिंग लागत साफ दिखाई जाती है।"},
				{"q": "WeevCrafts पर कैसे बेचें?", "a": "Seller studio flow से पंजीकरण करें, OTP से फोन सत्यापित करें और अपनी स्टोरफ्रंट तथा बैंक जानकारी पूरी करें।"},
			},
		},
		"te": {
			sections: []map[string]string{
				{"slug": "shipping", "title": "షిప్పింగ్ మరియు హస్తకళ డిస్పాచ్", "summary": "వస్తువులు భారతదేశంలోని కళాకారుల స్టూడియోల నుంచి నేరుగా పంపబడతాయి. పార్సెల్ డెలివరీ అంచనా వస్తువు బరువు మరియు గమ్యస్థాన PIN కోడ్ ఆధారంగా లెక్కించబడుతుంది."},
				{"slug": "returns", "title": "రిటర్న్‌లు, క్లెయిమ్‌లు మరియు రద్దులు", "summary": "అర్హత ఉన్న హ్యాండ్‌లూమ్ మరియు సిరామిక్ వస్తువులకు విధాన కాలంలో నష్టం, లోపం లేదా తప్పు వస్తువు క్లెయిమ్‌లను ఫోటో ఆధారాలతో స్వీకరిస్తాము."},
				{"slug": "sustainability", "title": "కళాకారుల శిల్పం మరియు స్థిరత్వం", "summary": "ప్రతి కొనుగోలు సహజ రంగులు, చేతితో నేసిన తంతువులు, చిన్న బ్యాచ్ భట్టీలు మరియు ధృవీకరించిన గ్రామీణ కళాకారులకు మద్దతు ఇస్తుంది."},
				{"slug": "privacy", "title": "గోప్యత మరియు డేటా హక్కులు", "summary": "సమ్మతులు, మార్కెటింగ్ ఎంపికలు, డేటా ఎగుమతి మరియు ఖాతా తొలగింపు అభ్యర్థనలను Privacy Centerలో నిర్వహించండి."},
			},
			faq: []map[string]string{
				{"q": "కళాకారుడు పంపిన ఆర్డర్‌ను ఎలా ట్రాక్ చేయాలి?", "a": "Orders తెరిచి, మీ ఆర్డర్‌ను ఎంచుకుని, Tracking & Packagesలో కూరియర్ AWB స్కాన్‌లు మరియు డెలివరీ నవీకరణలను చూడండి."},
				{"q": "వేర్వేరు కళాకారుల వస్తువులను ఒకే ఆర్డర్‌లో కలపవచ్చా?", "a": "అవును. చెక్‌అవుట్‌లో బహుళ కళాకారుల కార్ట్ ట్రాక్ చేయగల ప్యాకేజీలుగా విడిపోతుంది; ప్రతి స్టూడియో షిప్పింగ్ ఖర్చు స్పష్టంగా చూపబడుతుంది."},
				{"q": "WeevCraftsలో ఎలా అమ్మాలి?", "a": "Seller studio ద్వారా నమోదు చేసి, OTPతో ఫోన్ ధృవీకరించి, మీ స్టోర్‌ఫ్రంట్ మరియు బ్యాంక్ సెటప్ పూర్తి చేయండి."},
			},
		},
	}
	selected, ok := copy[language]
	if !ok {
		selected = copy["en"]
	}
	return selected.sections, selected.faq
}
