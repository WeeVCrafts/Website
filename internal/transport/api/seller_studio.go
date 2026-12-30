package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

// CategoryAttributes handles GET /api/v1/seller/categories/{slug}/attributes
func (h *Handler) CategoryAttributes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Use GET to inspect category craft attributes.")
		return
	}
	if _, ok := h.session(r); !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}
	if h.sellerStudio == nil {
		writeError(w, http.StatusServiceUnavailable, "STUDIO_UNAVAILABLE", "Category schemas are temporarily unavailable.")
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/v1/seller/categories/")
	if !strings.HasSuffix(trimmed, "/attributes") {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Unsupported category attributes endpoint.")
		return
	}
	slug := strings.Trim(strings.TrimSuffix(trimmed, "/attributes"), "/")
	if slug == "" || strings.Contains(slug, "/") {
		writeError(w, http.StatusBadRequest, "CATEGORY_INVALID", "A valid category slug is required.")
		return
	}
	schema, err := h.sellerStudio.GetCategorySchemaBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			writeError(w, http.StatusNotFound, "CATEGORY_NOT_FOUND", "Category schema not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "STUDIO_UNAVAILABLE", "Could not load category attributes.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": schema})
}

// MediaReorder handles POST /api/v1/seller/products/media-reorder
func (h *Handler) MediaReorder(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.media == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		ProductID int64   `json:"product_id"`
		MediaIDs  []int64 `json:"media_ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.ProductID <= 0 || len(input.MediaIDs) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "MEDIA_REORDER_INVALID", "Product and media order list are required.")
		return
	}
	if err := h.media.ReorderMedia(r.Context(), session.UserID, input.ProductID, input.MediaIDs); err != nil {
		h.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"reordered": true}})
}

// MediaPrimary handles POST /api/v1/seller/products/media-primary
func (h *Handler) MediaPrimary(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.media == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		ProductID int64 `json:"product_id"`
		MediaID   int64 `json:"media_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.ProductID <= 0 || input.MediaID <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "MEDIA_INVALID", "Product and media ID are required.")
		return
	}
	record, err := h.media.SetPrimaryMedia(r.Context(), session.UserID, input.ProductID, input.MediaID)
	if err != nil {
		h.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": record})
}

// ProductAutosave handles POST /api/v1/seller/products/autosave
// It creates a draft immediately (even with just photo/title started) or updates an existing draft.
func (h *Handler) ProductAutosave(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.commerceCatalog == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		ProductID                int64             `json:"product_id"`
		Name                     string            `json:"name"`
		CategorySlug             string            `json:"category_slug"`
		ProductType              string            `json:"product_type"`
		CraftAttributes          map[string]string `json:"craft_attributes"`
		Description              string            `json:"description"`
		SKU                      string            `json:"sku"`
		PriceRupees              string            `json:"price_rupees"`
		CompareAtRupees          string            `json:"compare_at_rupees"`
		CostPriceRupees          string            `json:"cost_price_rupees"`
		InitialStock             string            `json:"initial_stock"`
		SearchTags               string            `json:"search_tags"`
		DeliveryLabel            string            `json:"delivery_label"`
		PreparationDays          *int              `json:"preparation_days"`
		Returnable               *bool             `json:"returnable"`
		ReturnWindowDays         *int              `json:"return_window_days"`
		CustomizationRequired    *bool             `json:"customization_required"`
		InitialVariantName       string            `json:"initial_variant_name"`
		InitialVariantAttributes map[string]string `json:"initial_variant_attributes"`
		Variants                 []struct {
			Name            string            `json:"name"`
			SKU             string            `json:"sku"`
			PriceRupees     string            `json:"price_rupees"`
			CompareAtRupees string            `json:"compare_at_rupees"`
			CostPriceRupees string            `json:"cost_price_rupees"`
			InitialStock    string            `json:"initial_stock"`
			Attributes      map[string]string `json:"attributes"`
		} `json:"variants"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	profile, err := h.commerceCatalog.SellerProfile(r.Context(), session.UserID)
	if err != nil || profile.Status != "active" {
		writeError(w, http.StatusForbidden, "SELLER_INACTIVE", "An active seller studio is required to auto-save product drafts.")
		return
	}

	var existing domaincommerce.ManagedProduct
	if input.ProductID > 0 {
		existing, err = h.commerceCatalog.GetSellerProduct(r.Context(), session.UserID, input.ProductID)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) || errors.Is(err, ports.ErrForbidden) {
				writeError(w, http.StatusForbidden, "FORBIDDEN", "You cannot modify this product draft.")
				return
			}
			writeError(w, http.StatusServiceUnavailable, "STUDIO_UNAVAILABLE", "Could not load existing product draft.")
			return
		}
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		if existing.Name != "" {
			name = existing.Name
		} else {
			name = "Untitled Handcrafted Product"
		}
	}
	categorySlug := strings.TrimSpace(input.CategorySlug)
	if categorySlug == "" {
		if existing.CategorySlug != "" {
			categorySlug = existing.CategorySlug
		} else if h.sellerStudio != nil {
			if schemas, sErr := h.sellerStudio.ListCategorySchemas(r.Context()); sErr == nil && len(schemas) > 0 {
				categorySlug = schemas[0].CategorySlug
			}
		}
	}
	categoryName := existing.CategoryName
	if categoryName == "" {
		categoryName = "Crafts"
	}
	if categorySlug != "" && h.sellerStudio != nil {
		if schema, sErr := h.sellerStudio.GetCategorySchemaBySlug(r.Context(), categorySlug); sErr == nil {
			categoryName = schema.CategoryName
		}
	}
	priceCents := parseAutosaveRupees(input.PriceRupees)
	if priceCents <= 0 {
		if existing.PriceCents > 0 {
			priceCents = existing.PriceCents
		} else {
			priceCents = 100
		}
	}
	var compareAt *int64
	if strings.TrimSpace(input.CompareAtRupees) != "" {
		if v := parseAutosaveRupees(input.CompareAtRupees); v >= priceCents && v > 0 {
			compareAt = &v
		}
	} else if existing.HasCompareAt && existing.CompareAtCents >= priceCents {
		v := existing.CompareAtCents
		compareAt = &v
	}
	var costPrice *int64
	if strings.TrimSpace(input.CostPriceRupees) != "" {
		if v := parseAutosaveRupees(input.CostPriceRupees); v >= 0 {
			costPrice = &v
		}
	}
	stock := existing.Stock
	if strings.TrimSpace(input.InitialStock) != "" {
		if parsed, sErr := strconv.Atoi(strings.TrimSpace(input.InitialStock)); sErr == nil && parsed >= 0 && parsed <= 100000 {
			stock = parsed
		}
	}
	description := strings.TrimSpace(input.Description)
	if description == "" {
		description = existing.Description
	}
	if len(description) < 10 {
		description = "Handcrafted piece prepared in the artisan studio."
	}
	sku := strings.TrimSpace(strings.ToUpper(input.SKU))
	if sku == "" {
		sku = existing.SKU
	}
	if sku == "" {
		sku = "WC-DRF-" + randomDraftToken()
	}
	slug := existing.Slug
	if slug == "" {
		baseSlug := makeDraftSlug(name)
		if baseSlug == "" {
			baseSlug = "artisan-draft"
		}
		slug = baseSlug + "-" + strings.ToLower(randomDraftToken())
	}
	brandName := strings.TrimSpace(profile.DisplayName)
	if brandName == "" {
		brandName = "WeevCrafts Artisan"
	}
	brandSlug := makeDraftSlug(brandName)
	if brandSlug == "" {
		brandSlug = "weevcrafts-artisan"
	}
	delivery := strings.TrimSpace(input.DeliveryLabel)
	if delivery == "" {
		delivery = existing.DeliveryLabel
	}
	if delivery == "" {
		delivery = "Delivery to serviceable PIN codes in India"
	}
	productType := strings.TrimSpace(input.ProductType)
	if productType == "" {
		productType = existing.ProductType
	}
	craftAttrs := input.CraftAttributes
	if craftAttrs == nil {
		craftAttrs = existing.CraftAttributes
	}
	returnable := existing.Returnable
	returnWindowDays := existing.ReturnWindowDays
	customizationRequired := existing.CustomizationRequired
	if input.Returnable != nil {
		returnable = *input.Returnable
		if !returnable {
			returnWindowDays = 0
		} else if input.ReturnWindowDays != nil {
			returnWindowDays = *input.ReturnWindowDays
		} else if returnWindowDays < 7 {
			returnWindowDays = 7
		}
	} else if returnable && input.ReturnWindowDays != nil {
		returnWindowDays = *input.ReturnWindowDays
	}
	if input.CustomizationRequired != nil {
		customizationRequired = *input.CustomizationRequired
	}
	draftInput := domaincommerce.ProductDraftInput{
		Slug:                     slug,
		BrandSlug:                brandSlug,
		BrandName:                brandName,
		CategorySlug:             categorySlug,
		CategoryName:             categoryName,
		Name:                     name,
		Description:              description,
		PriceCents:               priceCents,
		CompareAtCents:           compareAt,
		CostPriceCents:           costPrice,
		SKU:                      sku,
		InitialStock:             stock,
		DeliveryLabel:            delivery,
		PreparationDays:          input.PreparationDays,
		Returnable:               returnable,
		ReturnWindowDays:         returnWindowDays,
		CustomizationRequired:    customizationRequired,
		SearchTags:               strings.Split(input.SearchTags, ","),
		ProductType:              productType,
		CraftAttributes:          craftAttrs,
		InitialVariantName:       strings.TrimSpace(input.InitialVariantName),
		InitialVariantAttributes: input.InitialVariantAttributes,
	}
	if input.ProductID == 0 && len(input.Variants) > 0 {
		var staged []domaincommerce.ProductVariantInput
		primaryName := strings.TrimSpace(input.InitialVariantName)
		if primaryName == "" && len(input.InitialVariantAttributes) == 0 {
			primaryName = "Default variant"
		}
		staged = append(staged, domaincommerce.ProductVariantInput{
			Name: primaryName, SKU: sku, PriceCents: priceCents, CompareAtCents: compareAt, CostPriceCents: costPrice,
			InitialStock: stock, Attributes: input.InitialVariantAttributes,
		})
		for _, v := range input.Variants {
			vPrice := parseAutosaveRupees(v.PriceRupees)
			if vPrice <= 0 {
				vPrice = priceCents
			}
			var vComp *int64
			if strings.TrimSpace(v.CompareAtRupees) != "" {
				if cv := parseAutosaveRupees(v.CompareAtRupees); cv >= vPrice && cv > 0 {
					vComp = &cv
				}
			}
			var vCost *int64
			if strings.TrimSpace(v.CostPriceRupees) != "" {
				if cv := parseAutosaveRupees(v.CostPriceRupees); cv >= 0 {
					vCost = &cv
				}
			}
			vStock := 0
			if parsed, sErr := strconv.Atoi(strings.TrimSpace(v.InitialStock)); sErr == nil && parsed >= 0 && parsed <= 100000 {
				vStock = parsed
			}
			vName := strings.TrimSpace(v.Name)
			if vName == "" && len(v.Attributes) == 0 {
				continue
			}
			staged = append(staged, domaincommerce.ProductVariantInput{
				Name: vName, SKU: strings.TrimSpace(v.SKU), PriceCents: vPrice, CompareAtCents: vComp, CostPriceCents: vCost,
				InitialStock: vStock, Attributes: v.Attributes,
			})
		}
		if len(staged) > 1 {
			draftInput.Variants = staged
		}
	}

	var saved domaincommerce.ManagedProduct
	statusCode := http.StatusOK
	if input.ProductID == 0 {
		saved, err = h.commerceCatalog.CreateDraft(r.Context(), session.UserID, draftInput)
		statusCode = http.StatusCreated
	} else {
		saved, err = h.commerceCatalog.UpdateDraft(r.Context(), session.UserID, input.ProductID, draftInput)
	}
	if err != nil {
		if errors.Is(err, ports.ErrDuplicateSKU) {
			writeError(w, http.StatusConflict, "DUPLICATE_SKU", "That SKU is already in use. Choose a unique SKU.")
			return
		}
		if errors.Is(err, applicationcommerce.ErrInvalidProduct) || errors.Is(err, applicationcommerce.ErrInvalidProductVariant) {
			writeError(w, http.StatusUnprocessableEntity, "PRODUCT_INVALID", "Check product title, category, price, and SKU before saving.")
			return
		}
		if errors.Is(err, ports.ErrForbidden) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "You cannot modify this listing.")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "AUTOSAVE_FAILED", "Could not auto-save product draft.")
		return
	}
	variants, _ := h.commerceCatalog.SellerProductVariants(r.Context(), session.UserID, saved.ID)
	writeJSON(w, statusCode, map[string]any{"data": map[string]any{
		"product_id": saved.ID,
		"slug":       saved.Slug,
		"sku":        saved.SKU,
		"stock":      saved.Stock,
		"variant_id": strconv.FormatInt(saved.VariantID, 10),
		"status":     saved.Status,
		"variants":   variants,
		"saved_at":   time.Now().UTC().Format(time.RFC3339),
	}})
}

func parseAutosaveRupees(raw string) int64 {
	clean := strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if clean == "" {
		return 0
	}
	val, err := strconv.ParseFloat(clean, 64)
	if err != nil || val < 0 {
		return 0
	}
	return int64(val*100 + 0.5)
}

func randomDraftToken() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

func makeDraftSlug(input string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(input)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 48 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}
