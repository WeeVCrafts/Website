package mobileapi

import (
	"net/http"
	"strconv"
	"strings"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) mobileInternationalListings(w http.ResponseWriter, r *http.Request, session ports.SessionRecord, admin bool) {
	if h.deps.CommerceRepo == nil {
		writeError(w, http.StatusServiceUnavailable, "INTERNATIONAL_UNAVAILABLE", "International commerce is temporarily unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		listings, err := h.deps.CommerceRepo.ListInternationalListings(r.Context(), session.UserID, r.URL.Query().Get("status"))
		if err != nil {
			mapServiceError(w, err, "International listings could not be loaded.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": listings})
		return
	}
	if !admin {
		var input struct {
			ProductID int64 `json:"product_id"`
			domaincommerce.InternationalListingInput
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		listing, err := h.deps.CommerceRepo.SaveInternationalListing(r.Context(), session.UserID, input.ProductID, input.InternationalListingInput)
		if err != nil {
			mapServiceError(w, err, "The international listing could not be saved.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": listing})
		return
	}
	var input struct {
		ProductID int64  `json:"product_id"`
		Status    string `json:"status"`
		Reason    string `json:"reason"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := h.deps.CommerceRepo.ReviewInternationalListing(r.Context(), session.UserID, input.ProductID, input.Status, input.Reason); err != nil {
		mapServiceError(w, err, "The international listing decision could not be saved.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": strings.ToLower(strings.TrimSpace(input.Status))}})
}

func (h *Handler) mobileInternationalHandover(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if h.deps.CommerceRepo == nil {
		writeError(w, http.StatusServiceUnavailable, "INTERNATIONAL_UNAVAILABLE", "International fulfilment is temporarily unavailable.")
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
		writeError(w, http.StatusUnprocessableEntity, "INVALID_HANDOVER", "Order number and seller ID are required.")
		return
	}
	if err := h.deps.CommerceRepo.VerifyInternationalHandover(r.Context(), session.UserID, input.OrderNumber, input.SellerID, input.Reason); err != nil {
		mapServiceError(w, err, "The Indian handover could not be verified.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"status": "handover_verified", "seller_id": input.SellerID, "order_number": input.OrderNumber}})
}

func (h *Handler) mobileInternationalFulfillment(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if h.deps.CommerceRepo == nil || r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST is required.")
		return
	}
	var input domaincommerce.InternationalFulfillmentUpdate
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := h.deps.CommerceRepo.UpdateInternationalFulfillment(r.Context(), session.UserID, input); err != nil {
		mapServiceError(w, err, "The international fulfilment update could not be saved.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"order_number": input.OrderNumber, "seller_id": input.SellerID, "status": strings.ToLower(strings.TrimSpace(input.Status)), "carrier": input.Carrier, "tracking_number": input.TrackingNumber}})
}

func (h *Handler) mobileInternationalSettings(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	controls, ok := any(h.deps.CommerceRepo).(ports.InternationalCommerceControlsStore)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "INTERNATIONAL_UNAVAILABLE", "International commerce controls are temporarily unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		settings, err := controls.GetInternationalCommerceSettings(r.Context())
		if err != nil {
			mapServiceError(w, err, "International commerce controls could not be loaded.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": settings})
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST is required.")
		return
	}
	var settings domaincommerce.InternationalCommerceSettings
	if !decodeJSON(w, r, &settings) {
		return
	}
	if err := controls.SaveInternationalCommerceSettings(r.Context(), session.UserID, settings); err != nil {
		mapServiceError(w, err, "International commerce controls could not be saved.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": settings})
}

func parseInternationalProductID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	return id, err == nil && id > 0
}
