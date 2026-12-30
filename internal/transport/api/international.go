package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) InternationalListings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if !ok || h.international == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication is required.")
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/international/listings"), "/")
	if r.Method == http.MethodGet && path == "" {
		listings, err := h.international.ListInternationalListings(r.Context(), session.UserID, r.URL.Query().Get("status"))
		if err != nil {
			writeInternationalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": listings})
		return
	}
	if r.Method == http.MethodPost && path == "" {
		if !h.validCSRF(r, session) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "CSRF validation is required.")
			return
		}
		var input struct {
			ProductID int64 `json:"product_id"`
			domaincommerce.InternationalListingInput
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		listing, err := h.international.SaveInternationalListing(r.Context(), session.UserID, input.ProductID, input.InternationalListingInput)
		if err != nil {
			writeInternationalError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": listing})
		return
	}
	parts := strings.Split(path, "/")
	if len(parts) == 2 && parts[1] == "recommendation" && r.Method == http.MethodPost {
		if !h.validCSRF(r, session) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "CSRF validation is required.")
			return
		}
		productID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || productID <= 0 {
			writeError(w, http.StatusUnprocessableEntity, "LISTING_INVALID", "A valid product ID is required.")
			return
		}
		var input domaincommerce.RetailPriceRecommendationRequest
		if !decodeJSON(w, r, &input) {
			return
		}
		store, ok := h.international.(interface {
			RecommendInternationalRetailPrice(context.Context, int64, int64, domaincommerce.RetailPriceRecommendationRequest) (domaincommerce.InternationalListing, error)
		})
		if !ok {
			writeError(w, http.StatusNotImplemented, "PRICE_RECOMMENDATION_UNAVAILABLE", "International price recommendations are unavailable.")
			return
		}
		listing, err := store.RecommendInternationalRetailPrice(r.Context(), session.UserID, productID, input)
		if err != nil {
			writeInternationalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": listing})
		return
	}
	if len(parts) == 2 && parts[1] == "review" && r.Method == http.MethodPost {
		if !h.validCSRF(r, session) {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "CSRF validation is required.")
			return
		}
		productID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || productID <= 0 {
			writeError(w, http.StatusUnprocessableEntity, "LISTING_INVALID", "A valid product ID is required.")
			return
		}
		var input struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		if err := h.international.ReviewInternationalListing(r.Context(), session.UserID, productID, input.Status, input.Reason); err != nil {
			writeInternationalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"product_id": productID, "status": strings.ToLower(strings.TrimSpace(input.Status))}})
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Unsupported international listing endpoint.")
}

func (h *Handler) InternationalHandover(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.international == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	var input struct {
		OrderNumber string `json:"order_number"`
		SellerID    int64  `json:"seller_id"`
		Reason      string `json:"reason"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.OrderNumber) == "" || input.SellerID <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "HANDOVER_INVALID", "Order number and seller ID are required.")
		return
	}
	if err := h.international.VerifyInternationalHandover(r.Context(), session.UserID, input.OrderNumber, input.SellerID, input.Reason); err != nil {
		writeInternationalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"order_number": input.OrderNumber, "seller_id": input.SellerID, "payout_status": "eligible"}})
}

func (h *Handler) InternationalFulfillment(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if r.Method != http.MethodPost || !ok || h.international == nil || !h.validCSRF(r, session) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Authentication and CSRF validation are required.")
		return
	}
	store, ok := h.international.(interface {
		UpdateInternationalFulfillment(context.Context, int64, domaincommerce.InternationalFulfillmentUpdate) error
	})
	if !ok {
		writeError(w, http.StatusNotImplemented, "INTERNATIONAL_FULFILLMENT_UNAVAILABLE", "International fulfilment operations are unavailable.")
		return
	}
	var input domaincommerce.InternationalFulfillmentUpdate
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := store.UpdateInternationalFulfillment(r.Context(), session.UserID, input); err != nil {
		writeInternationalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"order_number": input.OrderNumber, "seller_id": input.SellerID, "status": strings.ToLower(strings.TrimSpace(input.Status)), "tracking_number": input.TrackingNumber, "carrier": input.Carrier}})
}

func writeInternationalError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ports.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to manage international commerce.")
	case errors.Is(err, domaincommerce.ErrInternationalListingUnavailable):
		writeError(w, http.StatusConflict, "LISTING_UNAVAILABLE", "The product is not approved for US export.")
	case errors.Is(err, ports.ErrInvalidState), errors.Is(err, domaincommerce.ErrInvalidFulfillmentTransition):
		writeError(w, http.StatusUnprocessableEntity, "INTERNATIONAL_STATE_INVALID", "The international commerce state cannot be changed this way.")
	default:
		writeError(w, http.StatusInternalServerError, "INTERNATIONAL_UNAVAILABLE", "International commerce is temporarily unavailable.")
	}
}
