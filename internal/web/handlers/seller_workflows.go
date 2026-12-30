package handlers

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

type sellerProductRecoveryKey struct{}
type sellerProductRecovery struct {
	input         map[string]string
	draftVariants []viewmodels.DraftVariantFormRow
	message       string
	field         string
}

type sellerVariantRecoveryKey struct{}
type sellerVariantRecovery struct {
	input     map[string]string
	variantID string
	action    string
	message   string
	field     string
}

// Only the existing application handler can commit a product mutation. Buffer
// its rejected response so native form submissions get their entered data back.
type sellerProductResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *sellerProductResponse) Header() http.Header { return w.header }
func (w *sellerProductResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *sellerProductResponse) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(b)
}

func parseSellerMutationForm(w http.ResponseWriter, r *http.Request, maxBytes int64) (func(), error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		err = r.ParseMultipartForm(min(maxBytes, 10<<20))
	} else {
		err = r.ParseForm()
	}
	cleanup := func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}
	if err != nil {
		cleanup()
		return func() {}, err
	}
	return cleanup, nil
}

func (h *LivePortalHandler) delegateSellerProduct(w http.ResponseWriter, r *http.Request, legacy string, userID int64, csrf string) {
	mutation := requestWithPath(r, legacy)
	// Category names are authoritative database metadata, including without JS.
	{
		cleanup, parseErr := parseSellerMutationForm(w, mutation, 30<<20)
		if parseErr != nil {
			http.Error(w, "The product form could not be read. Choose an image up to 25 MB and try again.", http.StatusBadRequest)
			return
		}
		defer cleanup()
		var name string
		if err := h.queryRow(r, `SELECT name FROM categories WHERE slug=$1`, mutation.FormValue("category_slug")).Scan(&name); err == nil {
			mutation.Form.Set("category_name", name)
		}
	}
	response := &sellerProductResponse{header: make(http.Header)}
	h.delegateWithPortalRedirect(response, mutation, "/seller-admin")
	field := response.header.Get("X-Seller-Product-Field")
	stockConflict := response.status == http.StatusConflict && field == "initial_stock"
	if response.status == http.StatusUnprocessableEntity || response.status == http.StatusServiceUnavailable || response.status == http.StatusConflict || stockConflict {
		input := make(map[string]string)
		for _, name := range []string{"name", "category_slug", "category_name", "product_type", "sku", "initial_variant_name", "initial_variant_color", "initial_variant_size", "price_rupees", "compare_at_rupees", "cost_price_rupees", "initial_stock", "description", "delivery_label", "materials", "dimensions", "care", "technique", "search_tags", "image_url", "listing_parcel", "shipping_weight_g", "shipping_length_cm", "shipping_width_cm", "shipping_height_cm", "returnable", "return_window_days"} {
			input[name] = mutation.FormValue(name)
		}
		if _, present := mutation.Form["preparation_days"]; present {
			input["preparation_days"] = mutation.FormValue("preparation_days")
		}
		for k, vals := range mutation.Form {
			if strings.HasPrefix(k, "craft_attr_") && len(vals) > 0 {
				input[k] = vals[0]
			}
		}
		for _, prefix := range []string{"price", "compare_at", "cost_price"} {
			if _, present := mutation.Form[prefix+"_rupees"]; !present {
				if cents, err := strconv.ParseInt(mutation.FormValue(prefix+"_cents"), 10, 64); err == nil && cents >= 0 {
					input[prefix+"_rupees"] = strconv.FormatInt(cents/100, 10) + "." + fmt.Sprintf("%02d", cents%100)
				}
			}
		}
		draftVariants := extractDraftVariantRows(mutation)
		message := "Product draft could not be saved. Check the product details, category, unique SKU and prices, then try again. Your entered values are retained; choose the image again if needed."
		switch field {
		case "sku":
			message = "That SKU is already in use by another product or option. Choose a unique SKU."
		case "variant_price":
			message = "Check each variant option's name, unique SKU, selling price, compare-at MRP, and stock."
		case "price_rupees":
			message = "Enter a price greater than zero, with up to two decimal places."
		case "compare_at_rupees":
			message = "Enter a compare-at price at least as high as the selling price, with up to two decimal places."
		case "cost_price_rupees":
			message = "Enter a non-negative unit cost, with up to two decimal places."
		case "initial_stock":
			message = "Enter a whole stock quantity between zero and 100,000."
		case "preparation_days":
			message = "Choose a preparation time from same working day to 14 working days."
		case "return_window_days":
			message = "Choose a return window between 7 and 30 days for returnable items."
		case "image_file":
			message = "Choose a JPEG, PNG or WebP image up to 25 MB."
		case "listing_parcel":
			message = "Choose an available seller parcel default or enter this product’s packed measurements."
		case "shipping_weight_g":
			message = "Enter a packed weight of at least 100 grams and all three dimensions in whole centimetres."
		default:
			field = ""
		}
		if response.status == http.StatusServiceUnavailable {
			message = "Product saving is temporarily unavailable. Your entered values are retained. Check the saved product list before retrying if the connection was interrupted."
		}
		if stockConflict {
			delete(input, "initial_stock")
			message = "Stock or listing status changed while you were editing. The current quantity is shown below. Review it before saving again."
		}
		target := r.URL.Path
		if target == "/seller-admin/products" {
			target = "/seller-admin/products/new"
		}
		recovery := requestWithPath(r, target)
		recovery = recovery.WithContext(context.WithValue(recovery.Context(), sellerProductRecoveryKey{}, sellerProductRecovery{input: input, draftVariants: draftVariants, message: message, field: field}))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-store")
		if field != "" {
			w.Header().Set("X-Seller-Product-Field", field)
		}
		w.WriteHeader(response.status)
		h.renderSellerProductForm(w, recovery, userID, h.userDisplayName(r, userID), true, nil, csrf)
		return
	}
	for key, values := range response.header {
		w.Header()[key] = values
	}
	if response.status == 0 {
		response.status = http.StatusOK
	}
	w.WriteHeader(response.status)
	_, _ = w.Write(response.body.Bytes())
}

func extractDraftVariantRows(r *http.Request) []viewmodels.DraftVariantFormRow {
	names := r.Form["variant_row_name[]"]
	skus := r.Form["variant_row_sku[]"]
	prices := r.Form["variant_row_price_rupees[]"]
	compares := r.Form["variant_row_compare_at_rupees[]"]
	costs := r.Form["variant_row_cost_price_rupees[]"]
	stocks := r.Form["variant_row_initial_stock[]"]
	colors := r.Form["variant_row_color[]"]
	sizes := r.Form["variant_row_size[]"]
	weights := r.Form["variant_row_weight_g[]"]
	lengths := r.Form["variant_row_length_cm[]"]
	widths := r.Form["variant_row_width_cm[]"]
	heights := r.Form["variant_row_height_cm[]"]
	count := len(names)
	for _, l := range [][]string{skus, prices, compares, costs, stocks, colors, sizes} {
		if len(l) > count {
			count = len(l)
		}
	}
	if count == 0 {
		return nil
	}
	at := func(list []string, i int) string {
		if i < len(list) {
			return list[i]
		}
		return ""
	}
	rows := make([]viewmodels.DraftVariantFormRow, 0, count)
	for i := 0; i < count; i++ {
		row := viewmodels.DraftVariantFormRow{
			Name:            at(names, i),
			SKU:             at(skus, i),
			PriceRupees:     at(prices, i),
			CompareAtRupees: at(compares, i),
			CostPriceRupees: at(costs, i),
			InitialStock:    at(stocks, i),
			Color:           at(colors, i),
			Size:            at(sizes, i),
			WeightGrams:     at(weights, i),
			LengthCM:        at(lengths, i),
			WidthCM:         at(widths, i),
			HeightCM:        at(heights, i),
		}
		if row.Name == "" && row.SKU == "" && row.PriceRupees == "" && row.Color == "" && row.Size == "" {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func (h *LivePortalHandler) delegateSellerVariant(w http.ResponseWriter, r *http.Request, legacy string, userID int64, csrf string) {
	mutation := requestWithPath(r, legacy)
	cleanup, err := parseSellerMutationForm(w, mutation, 1<<20)
	if err != nil {
		http.Error(w, "The variant form could not be read. Try again.", http.StatusBadRequest)
		return
	}
	defer cleanup()
	response := &sellerProductResponse{header: make(http.Header)}
	h.delegateWithPortalRedirect(response, mutation, "/seller-admin")
	if response.status >= 400 && response.status != http.StatusForbidden {
		productID := strings.TrimSpace(mutation.FormValue("product_id"))
		if id, err := strconv.ParseInt(productID, 10, 64); err == nil && id > 0 {
			action := "update"
			switch {
			case strings.HasSuffix(legacy, "/create"):
				action = "create"
			case strings.HasSuffix(legacy, "/archive"):
				action = "archive"
			case strings.HasSuffix(legacy, "/restore"):
				action = "restore"
			}
			variantID := strings.TrimSpace(mutation.FormValue("variant_id"))
			if action == "create" {
				variantID = "create"
			}
			field := response.header.Get("X-Seller-Variant-Field")
			input := make(map[string]string)
			for _, k := range []string{"name", "sku", "price_rupees", "compare_at_rupees", "cost_price_rupees", "initial_stock", "attr_color", "attr_size", "attr_material", "media_id", "sort_order", "shipping_weight_g", "shipping_length_cm", "shipping_width_cm", "shipping_height_cm", "return_class_request"} {
				if _, ok := mutation.Form[k]; ok {
					input[k] = mutation.FormValue(k)
				}
			}
			message := sellerVariantRecoveryMessage(response.body.String(), field, action)
			recovery := requestWithPath(r, "/seller-admin/products/"+productID+"/edit")
			q := recovery.URL.Query()
			q.Set("step", "3")
			recovery.URL.RawQuery = q.Encode()
			recovery = recovery.WithContext(context.WithValue(recovery.Context(), sellerVariantRecoveryKey{}, sellerVariantRecovery{
				input: input, variantID: variantID, action: action, message: message, field: field,
			}))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "private, no-store")
			w.WriteHeader(response.status)
			h.renderSellerProductForm(w, recovery, userID, h.userDisplayName(r, userID), true, nil, csrf)
			return
		}
	}
	for key, values := range response.header {
		w.Header()[key] = values
	}
	if response.status == 0 {
		response.status = http.StatusOK
	}
	w.WriteHeader(response.status)
	_, _ = w.Write(response.body.Bytes())
}

func sellerVariantRecoveryMessage(body, field, action string) string {
	lower := strings.ToLower(body)
	switch {
	case field == "sku" || strings.Contains(lower, "sku is already in use") || strings.Contains(lower, "unique sku"):
		return "That SKU is already in use by another option or product. Choose a unique SKU."
	case strings.Contains(lower, "final active"):
		return "Keep at least one active option so customers can still order this product."
	case strings.Contains(lower, "reserved"):
		return "This option has units reserved for customer orders. Fulfil or release those reservations before archiving it."
	case field == "shipping_weight_g" || strings.Contains(lower, "shipping measurements"):
		return "Enter a packed weight of at least 100 grams and all three dimensions in whole centimetres."
	case field == "compare_at_rupees":
		return "Compare-at MRP must be at least the selling price, with up to two decimal places."
	case field == "cost_price_rupees":
		return "Enter a non-negative unit cost, with up to two decimal places."
	case field == "price_rupees":
		return "Enter a selling price greater than zero, with up to two decimal places."
	case field == "initial_stock":
		return "Enter a whole stock quantity between 0 and 100,000."
	case field == "name":
		return "Enter an option name or a colour/size attribute."
	case action == "restore":
		return "Could not restore this variant option. Refresh and try again."
	case action == "archive":
		return "Could not archive this variant option. Refresh and try again."
	default:
		return "Could not save that variant option. Check the option name, unique SKU, prices, and dimensions."
	}
}

func applySellerProductInput(r *http.Request, form *viewmodels.SellerProductForm) {
	if vState, ok := r.Context().Value(sellerVariantRecoveryKey{}).(sellerVariantRecovery); ok {
		form.VariantErrorMessage = vState.message
		form.VariantErrorID = vState.variantID
		form.VariantAction = vState.action
		form.VariantInput = vState.input
		form.ErrorField = vState.field
	}
	state, ok := r.Context().Value(sellerProductRecoveryKey{}).(sellerProductRecovery)
	if !ok {
		return
	}
	form.Input, form.ErrorMessage = state.input, state.message
	form.DraftVariants = state.draftVariants
	form.InitialVariantName = state.input["initial_variant_name"]
	form.InitialVariantColor = state.input["initial_variant_color"]
	form.InitialVariantSize = state.input["initial_variant_size"]
	form.SearchTags = state.input["search_tags"]
	form.ErrorField = state.field
	form.Name, form.CategorySlug, form.CategoryName = state.input["name"], state.input["category_slug"], state.input["category_name"]
	form.SKU, form.DeliveryLabel = state.input["sku"], state.input["delivery_label"]
	if stock, exists := state.input["initial_stock"]; exists {
		form.InitialStock = stock
	}
	if days, exists := state.input["preparation_days"]; exists {
		form.PreparationDays = days
	}
	if ret, exists := state.input["returnable"]; exists {
		form.Returnable = ret == "1" || ret == "true" || ret == "yes" || ret == "on"
	}
	if custom, exists := state.input["customization_required"]; exists {
		form.CustomizationRequired = custom == "1" || custom == "true" || custom == "yes" || custom == "on"
	}
	if rw, exists := state.input["return_window_days"]; exists {
		form.ReturnWindowDays = rw
	}
	form.Description, form.Image = state.input["description"], state.input["image_url"]
}

func sellerStockFilter(value string) string {
	if value == "low" || value == "out" {
		return value
	}
	return ""
}

func (h *LivePortalHandler) sellerInventoryHistory(r *http.Request, sellerID, variantID int64) []viewmodels.SellerInventoryTransaction {
	rows, err := h.query(r, `SELECT to_char(t.created_at,'DD Mon YYYY HH24:MI'),t.delta::text,t.before_quantity::text,t.after_quantity::text,t.reason FROM inventory_transactions t JOIN product_variants v ON v.id=t.variant_id JOIN products p ON p.id=v.product_id WHERE t.seller_id=$1 AND p.seller_id=$1 AND t.variant_id=$2 ORDER BY t.created_at DESC,t.id DESC LIMIT 20`, sellerID, variantID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var history []viewmodels.SellerInventoryTransaction
	for rows.Next() {
		var item viewmodels.SellerInventoryTransaction
		if rows.Scan(&item.Date, &item.Delta, &item.Before, &item.After, &item.Reason) == nil {
			if delta, _ := strconv.Atoi(item.Delta); delta > 0 {
				item.Delta = "+" + item.Delta
			}
			history = append(history, item)
		}
	}
	return history
}
