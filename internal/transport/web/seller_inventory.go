package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) sellerInventory(w http.ResponseWriter, r *http.Request) {
	if h.inventoryService == nil || r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	items, err := h.inventoryService.List(r.Context(), session.UserID)
	if errors.Is(err, ports.ErrForbidden) {
		h.renderError(w, http.StatusForbidden, "Inventory access denied", "Your seller account does not have inventory-read permission.")
		return
	}
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Inventory unavailable", "We could not load the live stock records.")
		return
	}
	h.render(w, http.StatusOK, "seller-inventory", pageData{
		Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
		Title: "Inventory · " + identity.Name, Authenticated: true, AccountUserID: session.UserID,
		CSRFToken: session.CSRFToken, Inventory: items,
	})
}

func (h *Handler) sellerInventoryAdjust(w http.ResponseWriter, r *http.Request) {
	if h.inventoryService == nil || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	if !h.validSessionCSRF(r, session) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	variantID, variantErr := strconv.ParseInt(r.FormValue("variant_id"), 10, 64)
	delta, deltaErr := inventoryDelta(r)
	var expected *int
	if raw := r.FormValue("expected_stock"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			h.renderCommerceError(w, r, applicationcommerce.ErrInvalidInventoryAdjustment, "Invalid stock quantity.")
			return
		}
		expected = &n
	}
	if variantErr != nil || deltaErr != nil {
		h.renderCommerceError(w, r, applicationcommerce.ErrInvalidInventoryAdjustment, "The stock adjustment is invalid.")
		return
	}
	adjust := h.inventoryService.Adjust
	if r.URL.Path == "/super-admin/inventory/adjust" {
		adjust = h.inventoryService.AdjustAdmin
	}
	err := adjust(r.Context(), session.UserID, domaincommerce.InventoryAdjustment{
		ExpectedAvailable: expected, VariantID: variantID,
		Delta:  delta,
		Reason: r.FormValue("reason"),
	})
	if err != nil {
		h.renderCommerceError(w, r, err, "We could not save that stock adjustment.")
		return
	}
	if r.URL.Path == "/super-admin/inventory/adjust" {
		h.redirect(w, r, "/super-admin/inventory?notice=Stock+adjustment+saved")
		return
	}
	if returnTo := safeSellerProductStockReturn(r.FormValue("return_to")); returnTo != "" {
		h.redirect(w, r, returnTo)
		return
	}
	query := url.Values{"notice": {"Stock adjustment saved."}}
	query.Set("variant", strconv.FormatInt(variantID, 10))
	query.Set("q", r.FormValue("return_query"))
	query.Set("stock", validInventoryFilter(r.FormValue("return_stock")))
	if page, err := strconv.Atoi(r.FormValue("return_page")); err == nil && page > 0 && page <= 1000000 {
		query.Set("page", strconv.Itoa(page))
	}
	h.redirect(w, r, "/seller/inventory?"+query.Encode()+"#stock-"+strconv.FormatInt(variantID, 10))
}

// Explicit direction/quantity is additive; legacy signed deltas remain valid.
func inventoryDelta(r *http.Request) (int, error) {
	if r.FormValue("adjustment_type") == "" && r.FormValue("quantity") == "" {
		return strconv.Atoi(r.FormValue("delta"))
	}
	quantity, err := strconv.Atoi(r.FormValue("quantity"))
	if err != nil || quantity < 1 || quantity > 100000 {
		return 0, applicationcommerce.ErrInvalidInventoryAdjustment
	}
	switch r.FormValue("adjustment_type") {
	case "add":
		return quantity, nil
	case "remove":
		return -quantity, nil
	default:
		return 0, applicationcommerce.ErrInvalidInventoryAdjustment
	}
}

func validInventoryFilter(value string) string {
	if value == "low" || value == "out" {
		return value
	}
	return ""
}

func safeSellerProductStockReturn(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" {
		return ""
	}
	if !strings.HasSuffix(parsed.Path, "/edit") {
		return ""
	}
	if !strings.HasPrefix(parsed.Path, "/seller-admin/products/") && !strings.HasPrefix(parsed.Path, "/seller/products/") {
		return ""
	}
	q := parsed.Query()
	if q.Get("step") == "" {
		q.Set("step", "1")
	}
	q.Set("notice", "Stock adjustment saved.")
	parsed.RawQuery = q.Encode()
	return parsed.String()
}
