package mobileapi

import (
	"context"
	"mime/multipart"
	"net/http"
	"strconv"

	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
	webhandlers "github.com/wecratfs/commerce/internal/web/handlers"
)

func (h *Handler) serveSeller(w http.ResponseWriter, r *http.Request, path string) {
	session, _, ok := h.requireRole(w, r, string(domainidentity.RoleSeller))
	if !ok {
		return
	}
	if h.deps.Marketplace == nil {
		writeError(w, http.StatusServiceUnavailable, "SELLER_UNAVAILABLE", "Seller fulfillment is temporarily unavailable.")
		return
	}
	switch {
	case r.Method == http.MethodGet && (path == "/seller/overview" || path == "/seller/fulfillment"):
		view, err := h.deps.Marketplace.View(r.Context(), session.UserID, r.URL.Query().Get("order_number"))
		if err != nil {
			mapServiceError(w, err, "Seller fulfillment could not be loaded.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": view})
	case r.Method == http.MethodGet && path == "/seller/packaging":
		var before int64
		if value := r.URL.Query().Get("before"); value != "" {
			var err error
			before, err = strconv.ParseInt(value, 10, 64)
			if err != nil || before < 1 {
				mapServiceError(w, ports.ErrShippingInput, "")
				return
			}
		}
		setup, err := h.deps.Marketplace.SellerParcelSetup(r.Context(), session.UserID, before)
		if err != nil {
			mapServiceError(w, err, "Parcel profiles could not be loaded.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": setup})
	case r.Method == http.MethodPost && path == "/seller/packaging/fit":
		var input struct {
			First  int64 `json:"first_variant_id"`
			Second int64 `json:"second_variant_id"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		fit, err := h.deps.Marketplace.PreviewSellerBoxFit(r.Context(), session.UserID, input.First, input.Second)
		if err != nil {
			mapServiceError(w, err, "Box fit could not be checked.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": fit})
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Seller API endpoint not found.")
	}
}

func (h *Handler) uploadPrivateMedia(ctx context.Context, header *multipart.FileHeader, allowImages bool, keyPrefix string, authorize func() error, persist func(string, string, string, int64) error) error {
	return webhandlers.UploadMarketplacePrivateMedia(ctx, h.deps.Storage, header, allowImages, keyPrefix, authorize, persist)
}

func (h *Handler) servePrivateObject(w http.ResponseWriter, r *http.Request, key, name, kind string, err error) {
	if err != nil {
		mapServiceError(w, err, "Private media could not be loaded.")
		return
	}
	webhandlers.ServeMarketplacePrivateObject(w, r, h.deps.Storage, key, name, kind)
}
