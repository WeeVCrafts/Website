package mobileapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/adapters/postgres"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/ports"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func (h *Handler) serveOps(w http.ResponseWriter, r *http.Request, path string) {
	// Support + delivery coordination routes: admin, shipping_support, super_admin
	switch {
	case path == "/ops/dashboard":
		s, role, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.opsDashboard(w, r, s, role)
		}
		return
	case path == "/ops/support":
		s, _, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.opsSupportList(w, r, s)
		}
		return
	case strings.HasPrefix(path, "/ops/support/attachments/"):
		s, _, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.customerSupportAttachmentDownload(w, r, s, strings.TrimPrefix(path, "/ops/support/attachments/"))
		}
		return
	case strings.HasPrefix(path, "/ops/support/"):
		s, _, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.opsSupportRoute(w, r, s, strings.TrimPrefix(path, "/ops/support/"))
		}
		return
	case path == "/ops/profile":
		s, _, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.customerProfile(w, r, s)
		}
		return
	case path == "/ops/profile/avatar":
		s, _, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.customerAvatar(w, r, s)
		}
		return
	case path == "/ops/confirmations":
		s, _, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.opsConfirmations(w, r, s)
		}
		return
	case strings.HasPrefix(path, "/ops/confirmations/"):
		s, _, ok := h.requireRole(w, r, "admin", "shipping_support", "super_admin")
		if ok {
			h.opsConfirmationClose(w, r, s, strings.TrimPrefix(path, "/ops/confirmations/"))
		}
		return
	}

	// Super-admin exclusive routes
	switch {
	case path == "/ops/international/settings":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.mobileInternationalSettings(w, r, s)
		}
		return
	case path == "/ops/international/listings":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.mobileInternationalListings(w, r, s, true)
		}
		return
	case path == "/ops/international/handover":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.mobileInternationalHandover(w, r, s)
		}
		return
	case path == "/ops/international/fulfillment":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.mobileInternationalFulfillment(w, r, s)
		}
		return
	case path == "/ops/users":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsUsers(w, r, s)
		}
		return
	case path == "/ops/users/export.csv":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsUsersExportCSV(w, r, s)
		}
		return
	case strings.HasPrefix(path, "/ops/users/"):
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsUserRoute(w, r, s, strings.TrimPrefix(path, "/ops/users/"))
		}
		return
	case path == "/ops/categories":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCategories(w, r, s)
		}
		return
	case strings.HasPrefix(path, "/ops/categories/"):
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCategoryRoute(w, r, s, strings.TrimPrefix(path, "/ops/categories/"))
		}
		return
	case path == "/ops/commissions":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCommissions(w, r, s)
		}
		return
	case strings.HasPrefix(path, "/ops/commissions/"):
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCommissionItem(w, r, s, strings.TrimPrefix(path, "/ops/commissions/"))
		}
		return
	case path == "/ops/commission-exceptions":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCommissionExceptions(w, r, s)
		}
		return
	case strings.HasPrefix(path, "/ops/commission-exceptions/"):
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCommissionExceptionItem(w, r, s, strings.TrimPrefix(path, "/ops/commission-exceptions/"))
		}
		return
	case path == "/ops/payout-controls":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsPayoutControls(w, r, s)
		}
		return
	case path == "/ops/settings":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsSettings(w, r, s)
		}
		return
	case path == "/ops/policy":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsPolicy(w, r, s)
		}
		return
	case path == "/ops/fulfillment-reviews":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsFulfillmentReviews(w, r, s)
		}
		return
	case path == "/ops/fulfillment-reviews/batch-tax":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsFulfillmentBatchTax(w, r, s)
		}
		return
	case strings.HasPrefix(path, "/ops/fulfillment-reviews/"):
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsFulfillmentReviewDetail(w, r, s, strings.TrimPrefix(path, "/ops/fulfillment-reviews/"))
		}
		return
	case strings.HasPrefix(path, "/ops/setup/"):
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsSetupWrite(w, r, s, strings.TrimPrefix(path, "/ops/setup/"))
		}
		return
	case path == "/ops/checkout-readiness":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCheckoutReadiness(w, r, s.UserID)
		}
		return
	case path == "/ops/checkout-readiness/check":
		_, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsCheckoutReadinessRun(w, r)
		}
		return
	case path == "/ops/audit":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsAudit(w, r, s)
		}
		return
	case path == "/ops/system-health":
		_, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsSystemHealth(w, r)
		}
		return
	case strings.HasPrefix(path, "/ops/system-health/jobs/"):
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsSystemHealthRetryJob(w, r, s, strings.TrimPrefix(path, "/ops/system-health/jobs/"))
		}
		return
	case path == "/ops/insights":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsInsights(w, r, s)
		}
		return
	case path == "/ops/emails":
		_, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsEmailHistory(w, r)
		}
		return
	case path == "/ops/shipping-readiness":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsShippingReadiness(w, r, s)
		}
		return
	case path == "/ops/inventory/adjust":
		s, _, ok := h.requireRole(w, r, "super_admin")
		if ok {
			h.opsInventoryAdjust(w, r, s)
		}
		return
	}

	// Admin & Super Admin shared operations (shipping_support explicitly excluded)
	s, role, ok := h.requireRole(w, r, "admin", "super_admin")
	if !ok {
		return
	}
	switch {
	case path == "/ops/sellers":
		h.opsSellers(w, r, s)
	case strings.HasPrefix(path, "/ops/sellers/"):
		h.opsSellerStatus(w, r, s, strings.TrimPrefix(path, "/ops/sellers/"))
	case path == "/ops/products":
		h.opsProducts(w, r, s, role)
	case strings.HasPrefix(path, "/ops/products/"):
		h.opsProductRoute(w, r, s, role, strings.TrimPrefix(path, "/ops/products/"))
	case path == "/ops/reviews":
		h.opsReviews(w, r)
	case strings.HasPrefix(path, "/ops/reviews/"):
		h.opsReviewModerate(w, r, s, strings.TrimPrefix(path, "/ops/reviews/"))
	case path == "/ops/inventory":
		h.opsInventory(w, r)
	case path == "/ops/orders":
		h.opsOrders(w, r, s)
	case strings.HasPrefix(path, "/ops/orders/"):
		h.opsOrderRoute(w, r, s, strings.TrimPrefix(path, "/ops/orders/"))
	case path == "/ops/delivery-exceptions":
		h.opsDeliveryExceptions(w, r, s)
	case path == "/ops/delivery-exceptions/action":
		h.opsDeliveryExceptionAction(w, r, s)
	case path == "/ops/returns":
		h.opsReturns(w, r, s)
	case strings.HasPrefix(path, "/ops/returns/"):
		h.opsReturnAction(w, r, s, strings.TrimPrefix(path, "/ops/returns/"))
	case path == "/ops/finance":
		h.opsFinance(w, r, s)
	case path == "/ops/finance/refund":
		h.opsFinanceRefund(w, r, s)
	case path == "/ops/finance/reconciliation":
		h.opsFinanceReconciliation(w, r)
	case path == "/ops/payment-reviews":
		h.opsPaymentReviews(w, r, s)
	case strings.HasPrefix(path, "/ops/payment-reviews/"):
		h.opsPaymentReviewAction(w, r, s, strings.TrimPrefix(path, "/ops/payment-reviews/"))
	case path == "/ops/settlements":
		h.opsSettlements(w, r)
	case path == "/ops/settlements/create":
		h.opsSettlementsCreate(w, r, s)
	case strings.HasPrefix(path, "/ops/settlements/"):
		h.opsSettlementRoute(w, r, s, strings.TrimPrefix(path, "/ops/settlements/"))
	case path == "/ops/brands":
		h.opsBrands(w, r, s)
	case strings.HasPrefix(path, "/ops/brands/"):
		h.opsBrandItem(w, r, s, strings.TrimPrefix(path, "/ops/brands/"))
	case path == "/ops/customers":
		h.opsCustomers(w, r, s)
	case path == "/ops/coupons":
		h.opsCoupons(w, r)
	case strings.HasPrefix(path, "/ops/coupons/"):
		h.opsCouponToggle(w, r, strings.TrimPrefix(path, "/ops/coupons/"))
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Operations endpoint not found.")
	}
}

func (h *Handler) opsDashboard(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, role string) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "SERVICE_ERROR", "Dashboard unavailable.")
		return
	}
	var openTickets, inProgressTickets, openConfirmations int64
	unavailable := func() {
		writeError(w, http.StatusServiceUnavailable, "DASHBOARD_UNAVAILABLE", "Dashboard data could not be loaded. Try again.")
	}
	if err := h.deps.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FILTER(WHERE status='open'), COUNT(*) FILTER(WHERE status='in_progress'),
 (SELECT COUNT(*) FROM seller_confirmations WHERE status IN ('open','answered')) FROM support_tickets`).Scan(&openTickets, &inProgressTickets, &openConfirmations); err != nil {
		unavailable()
		return
	}

	data := map[string]any{
		"role":                role,
		"open_tickets":        openTickets,
		"in_progress_tickets": inProgressTickets,
		"open_confirmations":  openConfirmations,
	}
	if role == "admin" || role == "super_admin" {
		var pendingSellers, pendingProducts, pendingReviews, pendingReturns, openPayReviews, pendingSettlements int64
		if err := h.deps.Pool.QueryRow(r.Context(), `SELECT
 (SELECT COUNT(*) FROM sellers WHERE status='pending'),
 (SELECT COUNT(*) FROM products WHERE status='pending_review' AND listing_removed_at IS NULL),
 (SELECT COUNT(*) FROM product_reviews WHERE status='pending'),
 (SELECT COUNT(*) FROM return_requests WHERE status='requested'),
 (SELECT COUNT(*) FROM payment_review_cases WHERE status IN ('open','refund_failed','refund_uncertain')),
 (SELECT COUNT(*) FROM seller_settlements WHERE status IN ('pending','approved'))`).Scan(&pendingSellers, &pendingProducts, &pendingReviews, &pendingReturns, &openPayReviews, &pendingSettlements); err != nil {
			unavailable()
			return
		}
		data["pending_sellers"] = pendingSellers
		data["pending_products"] = pendingProducts
		data["pending_reviews"] = pendingReviews
		data["pending_returns"] = pendingReturns
		data["open_payment_reviews"] = openPayReviews
		data["pending_settlements"] = pendingSettlements
	}
	if role == "super_admin" {
		var usersCount, suspendedUsers, pendingFulfillment int64
		if err := h.deps.Pool.QueryRow(r.Context(), `SELECT COUNT(*), COUNT(*) FILTER(WHERE status='suspended'),
 (SELECT COUNT(*) FROM marketplace_setup_submissions WHERE status='submitted')
 FROM users WHERE status<>'deleted'`).Scan(&usersCount, &suspendedUsers, &pendingFulfillment); err != nil {
			unavailable()
			return
		}
		_, _, checkoutReady, err := h.checkoutSnapshot(r.Context())
		if err != nil {
			unavailable()
			return
		}
		data["users_count"] = usersCount
		data["suspended_users"] = suspendedUsers
		data["pending_fulfillment_reviews"] = pendingFulfillment
		if checkoutReady {
			data["checkout_ready"] = int64(1)
		} else {
			data["checkout_ready"] = int64(0)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handler) opsSupportList(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	if h.deps.Support == nil {
		writeError(w, http.StatusServiceUnavailable, "SERVICE_ERROR", "Support queue unavailable.")
		return
	}
	tickets, err := h.deps.Support.ListAgent(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Support queue unavailable.")
		return
	}
	if tickets == nil {
		tickets = []domaincommerce.SupportTicket{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(tickets)})
}

func (h *Handler) opsSupportRoute(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Ticket ID required.")
		return
	}
	ticketID, ok := parsePositiveID(parts[0])
	if !ok || h.deps.Support == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Support ticket not found.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		tickets, _ := h.deps.Support.ListAgent(r.Context(), s.UserID)
		var target *domaincommerce.SupportTicket
		for i := range tickets {
			if tickets[i].ID == ticketID {
				target = &tickets[i]
				break
			}
		}
		if target == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Support ticket not found.")
			return
		}
		var attachments []domaincommerce.SupportAttachment
		if h.deps.SupportAttach != nil {
			attachments, _ = h.deps.SupportAttach.List(r.Context(), ticketID)
		}
		var caseSellers []domaincommerce.CaseSeller
		if h.deps.CommerceRepo != nil {
			caseSellers, _ = h.deps.CommerceRepo.CaseSellers(r.Context(), s.UserID, ticketID)
		}
		var orderSummary map[string]any
		if target.OrderNumber != "" && h.deps.Pool != nil {
			var ordStatus, payStatus string
			var totalCents int64
			if h.deps.Pool.QueryRow(r.Context(), `SELECT status, payment_status, total_cents FROM orders WHERE order_number=$1`, target.OrderNumber).Scan(&ordStatus, &payStatus, &totalCents) == nil {
				orderSummary = map[string]any{
					"order_number": target.OrderNumber, "status": ordStatus, "payment_status": payStatus, "total_cents": totalCents,
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"ticket":        target,
				"messages":      h.loadSupportMessages(r, ticketID),
				"attachments":   attachments,
				"case_sellers":  caseSellers,
				"order_summary": orderSummary,
			},
		})
		return
	}
	if len(parts) == 2 && parts[1] == "status" && r.Method == http.MethodPost {
		var in struct {
			Status string `json:"status"`
			Note   string `json:"note"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Support.Update(r.Context(), s.UserID, ticketID, in.Status, in.Note); err != nil {
			mapServiceError(w, err, "Status update failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": in.Status}})
		return
	}
	if len(parts) == 2 && parts[1] == "reply" && r.Method == http.MethodPost {
		var in struct {
			Message string `json:"message"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		msgID, err := h.deps.Support.ReplyWithMessageID(r.Context(), s.UserID, ticketID, in.Message)
		if err != nil {
			mapServiceError(w, err, "Reply failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"message_id": msgID, "status": "replied"}})
		return
	}
	if len(parts) == 2 && parts[1] == "attachments" && r.Method == http.MethodPost {
		if h.deps.SupportAttach == nil {
			writeError(w, http.StatusServiceUnavailable, "ATTACHMENTS_UNAVAILABLE", "Attachments unavailable.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 25<<20)
		if err := r.ParseMultipartForm(25 << 20); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Attachments too large.")
			return
		}
		msgID, _ := strconv.ParseInt(r.FormValue("message_id"), 10, 64)
		files := r.MultipartForm.File["files"]
		if len(files) == 0 {
			files = r.MultipartForm.File["file"]
		}
		if err := h.deps.SupportAttach.Validate(files); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", err.Error())
			return
		}
		if err := h.deps.SupportAttach.Store(r.Context(), s.UserID, ticketID, msgID, files); err != nil {
			mapServiceError(w, err, "Attachment upload failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "uploaded"}})
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Support action not found.")
}

func (h *Handler) opsConfirmations(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.CommerceRepo == nil {
		writeError(w, http.StatusServiceUnavailable, "SUPPORT_UNAVAILABLE", "Confirmations unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		ticketID, _ := strconv.ParseInt(r.URL.Query().Get("ticket_id"), 10, 64)
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		list, err := h.deps.CommerceRepo.ListSellerConfirmations(r.Context(), s.UserID, ticketID, false, status, before)
		if err != nil {
			mapServiceError(w, err, "Confirmations unavailable.")
			return
		}
		if list == nil {
			list = []domaincommerce.SellerConfirmation{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			TicketID int64  `json:"ticket_id"`
			SellerID int64  `json:"seller_id"`
			Question string `json:"question"`
			Key      string `json:"request_key"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if strings.TrimSpace(in.Key) == "" {
			in.Key = fmt.Sprintf("ops-conf-%d-%d-%d", in.TicketID, in.SellerID, time.Now().UnixNano())
		}
		id, err := h.deps.CommerceRepo.CreateSellerConfirmation(r.Context(), s.UserID, in.TicketID, in.SellerID, in.Question, in.Key)
		if err != nil {
			mapServiceError(w, err, "Seller confirmation could not be created.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": id}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsConfirmationClose(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.CommerceRepo == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	id, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/close"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Confirmation ID required.")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSON(w, r, &in)
	if err := h.deps.CommerceRepo.CloseSellerConfirmation(r.Context(), s.UserID, id, in.Reason); err != nil {
		mapServiceError(w, err, "Confirmation could not be closed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "closed"}})
}

func (h *Handler) opsSellers(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	if h.deps.SellerAdmin == nil {
		writeError(w, http.StatusServiceUnavailable, "SERVICE_ERROR", "Sellers list unavailable.")
		return
	}
	list, err := h.deps.SellerAdmin.List(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Sellers list unavailable.")
		return
	}
	if list == nil {
		list = []domaincommerce.SellerAdminEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
}

func (h *Handler) opsSellerStatus(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.SellerAdmin == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	id, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/status"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Seller ID required.")
		return
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.deps.SellerAdmin.UpdateStatus(r.Context(), s.UserID, id, in.Status, in.Reason); err != nil {
		mapServiceError(w, err, "Seller status update failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": in.Status}})
}

func (h *Handler) opsProducts(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, role string) {
	if h.deps.CommerceCatalog == nil {
		writeError(w, http.StatusServiceUnavailable, "CATALOG_UNAVAILABLE", "Catalog unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if (status == "" || status == "pending_review") && q == "" {
			products, err := h.deps.CommerceCatalog.PendingProducts(r.Context(), s.UserID)
			if err != nil {
				mapServiceError(w, err, "Admin products unavailable.")
				return
			}
			if products == nil {
				products = []domaincommerce.ManagedProduct{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": opsList(products)})
			return
		}
		if h.deps.Pool == nil {
			writeError(w, http.StatusServiceUnavailable, "CATALOG_UNAVAILABLE", "Catalog unavailable.")
			return
		}
		if status == "all" {
			status = ""
		}
		rows, err := h.deps.Pool.Query(r.Context(), `
			SELECT p.id, COALESCE(s.id,0), COALESCE(s.display_name,''), p.slug, p.brand_slug, COALESCE(b.name,''),
			       p.name, p.description, COALESCE(pv.sku,''), COALESCE(pv.price_cents,0),
			       COALESCE(pv.compare_at_cents,0), pv.compare_at_cents IS NOT NULL,
			       COALESCE(i.available_quantity,0), p.status, p.category_slug, COALESCE(c.name,''),
			       p.delivery_label, COALESCE(pv.id,0)
			FROM products p
			LEFT JOIN sellers s ON s.id = p.seller_id
			LEFT JOIN brands b ON b.slug = p.brand_slug
			LEFT JOIN categories c ON c.slug = p.category_slug
			LEFT JOIN LATERAL (
				SELECT id, sku, price_cents, compare_at_cents
				FROM product_variants WHERE product_id=p.id AND status='active' ORDER BY id LIMIT 1
			) pv ON TRUE
			LEFT JOIN inventory_stock i ON i.variant_id = pv.id
			WHERE p.listing_removed_at IS NULL
			  AND ($1='' OR p.status=$1)
			  AND ($2='' OR concat_ws(' ', p.name, p.slug, COALESCE(s.display_name,''), COALESCE(pv.sku,''), p.status) ILIKE '%'||$2||'%')
			ORDER BY CASE WHEN p.status='pending_review' THEN 0 ELSE 1 END, p.updated_at DESC, p.id DESC
			LIMIT 100`, status, q)
		if err != nil {
			mapServiceError(w, err, "Admin products unavailable.")
			return
		}
		defer rows.Close()
		products := []domaincommerce.ManagedProduct{}
		for rows.Next() {
			var p domaincommerce.ManagedProduct
			if rows.Scan(&p.ID, &p.SellerID, &p.SellerName, &p.Slug, &p.BrandSlug, &p.BrandName,
				&p.Name, &p.Description, &p.SKU, &p.PriceCents, &p.CompareAtCents, &p.HasCompareAt,
				&p.Stock, &p.Status, &p.CategorySlug, &p.CategoryName, &p.DeliveryLabel, &p.VariantID) == nil {
				products = append(products, p)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": opsList(products)})
		return
	}
	if r.Method == http.MethodPost {
		if role != "super_admin" {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Only Super Admin can create catalog products directly.")
			return
		}
		var in struct {
			SellerID int64 `json:"seller_id"`
			domaincommerce.ProductDraftInput
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		prod, err := h.deps.CommerceCatalog.CreateAdminProduct(r.Context(), s.UserID, in.SellerID, in.ProductDraftInput)
		if err != nil {
			mapServiceError(w, err, "Product creation failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": prod})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsProductRoute(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, role, sub string) {
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product ID required.")
		return
	}
	prodID, ok := parsePositiveID(parts[0])
	if !ok || h.deps.CommerceCatalog == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		prod, err := h.deps.CommerceCatalog.GetAdminProduct(r.Context(), s.UserID, prodID)
		if err != nil {
			mapServiceError(w, err, "Product not found.")
			return
		}
		variants, _ := h.deps.CommerceCatalog.AdminProductVariants(r.Context(), s.UserID, prodID)
		var lc *domaincommerce.ListingChange
		if h.deps.CommerceRepo != nil {
			if c, cErr := h.deps.CommerceRepo.ListingChange(r.Context(), s.UserID, prodID); cErr == nil {
				lc = &c
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"product": prod, "variants": variants, "listing_change": lc}})
		return
	}
	if len(parts) == 2 && parts[1] == "approve" && r.Method == http.MethodPost {
		var in struct {
			Approved bool   `json:"approved"`
			Reason   string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.CommerceCatalog.ApproveProduct(r.Context(), s.UserID, prodID, in.Approved, in.Reason); err != nil {
			mapServiceError(w, err, "Product moderation failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	if len(parts) == 2 && parts[1] == "listing-review" && r.Method == http.MethodPost {
		if h.deps.CommerceRepo == nil {
			writeError(w, http.StatusServiceUnavailable, "CATALOG_UNAVAILABLE", "Listing review unavailable.")
			return
		}
		var in struct {
			Revision int64  `json:"revision"`
			Approve  bool   `json:"approve"`
			Reason   string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.CommerceRepo.ReviewListingChange(r.Context(), s.UserID, prodID, in.Revision, in.Approve, in.Reason); err != nil {
			mapServiceError(w, err, "Listing change review failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "reviewed"}})
		return
	}
	if role != "super_admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Super Admin role required for product authoring.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var in domaincommerce.ProductDraftInput
		if !decodeJSON(w, r, &in) {
			return
		}
		prod, err := h.deps.CommerceCatalog.UpdateAdminProduct(r.Context(), s.UserID, prodID, in)
		if err != nil {
			mapServiceError(w, err, "Admin product update failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": prod})
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPost {
		var in struct {
			Reason string `json:"reason"`
		}
		_ = decodeJSON(w, r, &in)
		switch parts[1] {
		case "submit":
			if err := h.deps.CommerceCatalog.SubmitAdminProduct(r.Context(), s.UserID, prodID); err != nil {
				mapServiceError(w, err, "Submit failed.")
				return
			}
		case "archive":
			if err := h.deps.CommerceCatalog.ArchiveAdminProduct(r.Context(), s.UserID, prodID, in.Reason); err != nil {
				mapServiceError(w, err, "Archive failed.")
				return
			}
		case "restore":
			if err := h.deps.CommerceCatalog.RestoreAdminProduct(r.Context(), s.UserID, prodID, in.Reason); err != nil {
				mapServiceError(w, err, "Restore failed.")
				return
			}
		case "variants":
			var vin domaincommerce.ProductVariantInput
			if !decodeJSON(w, r, &vin) {
				return
			}
			v, err := h.deps.CommerceCatalog.CreateAdminProductVariant(r.Context(), s.UserID, prodID, vin)
			if err != nil {
				mapServiceError(w, err, "Variant creation failed.")
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"data": v})
			return
		default:
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Action not found.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}})
		return
	}
	if len(parts) == 3 && parts[1] == "variants" {
		varID, ok := parsePositiveID(parts[2])
		if !ok {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Variant not found.")
			return
		}
		if r.Method == http.MethodPatch {
			var in domaincommerce.ProductVariantInput
			if !decodeJSON(w, r, &in) {
				return
			}
			v, err := h.deps.CommerceCatalog.UpdateAdminProductVariant(r.Context(), s.UserID, prodID, varID, in)
			if err != nil {
				mapServiceError(w, err, "Variant update failed.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": v})
			return
		}
		if r.Method == http.MethodDelete {
			if err := h.deps.CommerceCatalog.ArchiveAdminProductVariant(r.Context(), s.UserID, prodID, varID, "Archived by Super Admin"); err != nil {
				mapServiceError(w, err, "Variant archive failed.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "archived"}})
			return
		}
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Admin product action not found.")
}

func (h *Handler) opsReviews(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT pr.id, p.name, p.slug, u.display_name, pr.rating, pr.title, pr.body, pr.status,
		       COALESCE(pr.verified_purchase,false), COALESCE(s.display_name,''), pr.created_at
		FROM product_reviews pr
		JOIN products p ON p.id=pr.product_id
		JOIN users u ON u.id=pr.user_id
		LEFT JOIN sellers s ON s.id=p.seller_id
		WHERE ($1='' OR pr.status=$1)
		ORDER BY CASE WHEN pr.status='pending' THEN 0 ELSE 1 END, pr.created_at DESC LIMIT 100`, status)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "REVIEWS_UNAVAILABLE", "Reviews unavailable.")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var rating int
		var verified bool
		var pname, pslug, author, title, body, st, sellerName string
		var created time.Time
		if rows.Scan(&id, &pname, &pslug, &author, &rating, &title, &body, &st, &verified, &sellerName, &created) == nil {
			list = append(list, map[string]any{
				"id": id, "product_name": pname, "product_slug": pslug, "author": author,
				"rating": rating, "title": title, "body": body, "status": st,
				"verified_purchase": verified, "seller_name": sellerName,
				"created_at": created.UTC().Format(time.RFC3339),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
}

func (h *Handler) opsReviewModerate(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	id, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/moderate"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Review ID required.")
		return
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) || (in.Status != "published" && in.Status != "rejected" && in.Status != "hidden") {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Status must be published, rejected, or hidden.")
		return
	}
	var productID int64
	err := h.deps.Pool.QueryRow(r.Context(), `UPDATE product_reviews SET status=$1, updated_at=NOW() WHERE id=$2 RETURNING product_id`, in.Status, id).Scan(&productID)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Review not found.")
		return
	}
	_, _ = h.deps.Pool.Exec(r.Context(), `
		UPDATE products SET
			review_count = COALESCE((SELECT COUNT(*) FROM product_reviews WHERE product_id=$1 AND status='published'), 0),
			rating = COALESCE((SELECT ROUND(AVG(rating), 1)::numeric(2,1) FROM product_reviews WHERE product_id=$1 AND status='published'), 0),
			updated_at = NOW()
		WHERE id=$1`, productID)
	_, _ = h.deps.Pool.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,metadata) VALUES($1,'review.moderate','product_review',$2,jsonb_build_object('status',$3,'reason',$4))`, fmt.Sprint(s.UserID), fmt.Sprint(id), in.Status, strings.TrimSpace(in.Reason))
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": in.Status}})
}

func (h *Handler) opsInventory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT pv.id, p.id, p.name, pv.name, pv.sku, s.display_name, COALESCE(ist.available_quantity,0), COALESCE(ist.reserved_quantity,0), p.status
		FROM product_variants pv
		JOIN products p ON p.id=pv.product_id
		JOIN sellers s ON s.id=p.seller_id
		LEFT JOIN inventory_stock ist ON ist.variant_id=pv.id
		ORDER BY COALESCE(ist.available_quantity,0) ASC, pv.id DESC LIMIT 150`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "INVENTORY_UNAVAILABLE", "Inventory unavailable.")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var vid, pid int64
		var avail, res int
		var pname, vname, sku, seller, st string
		if rows.Scan(&vid, &pid, &pname, &vname, &sku, &seller, &avail, &res, &st) == nil {
			items = append(items, map[string]any{
				"variant_id": vid, "product_id": pid, "product_name": pname, "variant_name": vname,
				"sku": sku, "seller_name": seller, "available": avail, "reserved": res, "status": st,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(items)})
}

func (h *Handler) opsInventoryAdjust(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodPost || h.deps.Inventory == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	var in domaincommerce.InventoryAdjustment
	if !decodeJSON(w, r, &in) {
		return
	}
	if raw := r.Header.Get("X-Expected-Stock"); raw != "" {
		expected, err := strconv.Atoi(raw)
		if err != nil || expected < 0 {
			writeError(w, 400, "INVALID_STOCK", "Invalid available quantity.")
			return
		}
		in.ExpectedAvailable = &expected
	}
	if err := h.deps.Inventory.AdjustAdmin(r.Context(), s.UserID, in); err != nil {
		mapServiceError(w, err, "Inventory adjustment failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "adjusted"}})
}

func (h *Handler) opsOrders(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.AdminOps == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	orders, err := h.deps.AdminOps.ListOrders(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Orders unavailable.")
		return
	}
	if orders == nil {
		orders = []domaincommerce.AdminOrder{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(orders)})
}

func (h *Handler) opsOrderRoute(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Order number required.")
		return
	}
	number, err := url.PathUnescape(parts[0])
	if err != nil || number == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Order not found.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		if h.deps.Marketplace == nil {
			writeError(w, http.StatusServiceUnavailable, "FULFILLMENT_UNAVAILABLE", "Marketplace workspace unavailable.")
			return
		}
		summary, mv, reqs, err := h.deps.Marketplace.OrderWorkspace(r.Context(), s.UserID, number, ports.RequestQuery{})
		if err != nil {
			mapServiceError(w, err, "Order workspace unavailable.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"summary": summary, "view": mv, "requests": reqs}})
		return
	}
	if len(parts) == 2 && parts[1] == "v2-action" && r.Method == http.MethodPost {
		if h.deps.Marketplace == nil {
			writeError(w, http.StatusServiceUnavailable, "FULFILLMENT_UNAVAILABLE", "Marketplace unavailable.")
			return
		}
		var cmd ports.MarketplaceCommand
		if !decodeJSON(w, r, &cmd) {
			return
		}
		cmd.Number = number
		if strings.TrimSpace(cmd.Key) == "" {
			buf := make([]byte, 16)
			_, _ = rand.Read(buf)
			cmd.Key = hex.EncodeToString(buf)
		}
		if err := h.deps.Marketplace.Act(r.Context(), s.UserID, cmd); err != nil {
			mapServiceError(w, err, "Order action failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	if len(parts) == 3 && parts[1] == "packing-video" && r.Method == http.MethodGet {
		vidID, ok := parsePositiveID(parts[2])
		if !ok || h.deps.Marketplace == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Video not found.")
			return
		}
		key, name, kind, err := h.deps.Marketplace.PackingVideoObject(r.Context(), s.UserID, vidID)
		h.servePrivateObject(w, r, key, name, kind, err)
		return
	}
	if len(parts) == 3 && parts[1] == "evidence" && r.Method == http.MethodGet {
		evID, ok := parsePositiveID(parts[2])
		if !ok || h.deps.Marketplace == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Evidence not found.")
			return
		}
		key, name, kind, err := h.deps.Marketplace.ClaimEvidenceObject(r.Context(), s.UserID, evID)
		h.servePrivateObject(w, r, key, name, kind, err)
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Order route not found.")
}

func (h *Handler) opsDeliveryExceptions(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.CommerceRepo == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	env := "sandbox"
	if h.deps.Shipping != nil {
		env = h.deps.Shipping.Environment()
	}
	list, err := h.deps.CommerceRepo.ListDeliveryExceptions(r.Context(), s.UserID, env)
	if err != nil {
		mapServiceError(w, err, "Delivery exceptions unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
}

func (h *Handler) opsDeliveryExceptionAction(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodPost || h.deps.CommerceRepo == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	var in struct {
		OrderID  int64  `json:"order_id"`
		SellerID int64  `json:"seller_id"`
		Kind     string `json:"kind"`
		Action   string `json:"action"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Action == "cancel" {
		if h.deps.Shipping == nil {
			writeError(w, http.StatusServiceUnavailable, "SHIPPING_UNAVAILABLE", "Shipping cancellation unavailable.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		if err := h.deps.Shipping.Cancel(ctx, s.UserID, in.OrderID, in.SellerID); err != nil {
			mapServiceError(w, err, "Shipment cancellation failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "cancelled"}})
		return
	}
	env := "sandbox"
	if h.deps.Shipping != nil {
		env = h.deps.Shipping.Environment()
	}
	if err := h.deps.CommerceRepo.UpdateDeliveryException(r.Context(), s.UserID, in.OrderID, in.SellerID, env, in.Kind, in.Action, in.Reason); err != nil {
		mapServiceError(w, err, "Exception action failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
}

func (h *Handler) opsReturns(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Returns == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	list, err := h.deps.Returns.List(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Returns unavailable.")
		return
	}
	if list == nil {
		list = []domaincommerce.ReturnRequest{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
}

func (h *Handler) opsReturnAction(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.Returns == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	id, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/action"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Return ID required.")
		return
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.deps.Returns.Update(r.Context(), s.UserID, id, in.Status, in.Reason); err != nil {
		mapServiceError(w, err, "Return update failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": in.Status}})
}

func (h *Handler) opsFinance(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Finance == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	entries, err := h.deps.Finance.List(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Finance ledger unavailable.")
		return
	}
	failed := []map[string]any{}
	refunds := []map[string]any{}
	if h.deps.Pool != nil {
		rows, fErr := h.deps.Pool.Query(r.Context(), `
			SELECT pa.id, o.order_number, pa.provider, pa.status, pa.amount_cents, COALESCE(pa.failure_code,''), pa.created_at
			FROM payment_attempts pa JOIN orders o ON o.id=pa.order_id
			WHERE pa.status IN ('failed','created','pending') ORDER BY pa.id DESC LIMIT 60`)
		if fErr != nil {
			writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
			return
		}
		{
			defer rows.Close()
			for rows.Next() {
				var id, amt int64
				var num, prov, st, code string
				var created time.Time
				if rows.Scan(&id, &num, &prov, &st, &amt, &code, &created) != nil {
					writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
					return
				}
				{
					failed = append(failed, map[string]any{
						"id": id, "order_number": num, "provider": prov, "status": st, "amount_cents": amt, "failure_code": code, "created_at": created.UTC().Format(time.RFC3339),
					})
				}
			}
			if rows.Err() != nil {
				writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
				return
			}
		}
		rows, rErr := h.deps.Pool.Query(r.Context(), `
			SELECT pr.id, o.order_number, pr.amount_cents, pr.status, COALESCE(pr.provider_refund_id,''), pr.reason, pr.created_at
			FROM payment_refunds pr JOIN orders o ON o.id=pr.order_id
			ORDER BY pr.id DESC LIMIT 60`)
		if rErr != nil {
			writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
			return
		}
		{
			defer rows.Close()
			for rows.Next() {
				var id, amt int64
				var num, st, refID, reason string
				var created time.Time
				if rows.Scan(&id, &num, &amt, &st, &refID, &reason, &created) != nil {
					writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
					return
				}
				{
					refunds = append(refunds, map[string]any{
						"id": id, "order_number": num, "amount_cents": amt, "status": st, "provider_refund_id": refID, "reason": reason, "created_at": created.UTC().Format(time.RFC3339),
					})
				}
			}
			if rows.Err() != nil {
				writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
				return
			}
		}
	}
	if entries == nil {
		entries = []domaincommerce.FinanceEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"ledger":          entries,
			"failed_payments": failed,
			"refunds":         refunds,
		},
	})
}

func (h *Handler) opsFinanceRefund(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodPost || h.deps.Refunds == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	var in struct {
		OrderNumber string `json:"order_number"`
		Reason      string `json:"reason"`
		RequestKey  string `json:"request_key"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.RequestKey) == "" {
		in.RequestKey = fmt.Sprintf("ops-refund-%s-%d", in.OrderNumber, time.Now().UnixNano())
	}
	ref, err := h.deps.Refunds.Refund(r.Context(), s.UserID, in.OrderNumber, in.RequestKey, in.Reason)
	if err != nil {
		mapServiceError(w, err, "Refund failed.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": ref})
}

func (h *Handler) opsFinanceReconciliation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	ist := time.FixedZone("IST", 5*60*60+30*60)
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = time.Now().In(ist).Format(time.DateOnly)
	}
	start, err := time.ParseInLocation(time.DateOnly, dateStr, ist)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "INVALID_DATE", "Use YYYY-MM-DD date.")
		return
	}
	end := start.AddDate(0, 0, 1)
	var quoted, started, funded int64
	if err := h.deps.Pool.QueryRow(r.Context(), `
		SELECT count(*), count(cr.order_id), count(*) FILTER(WHERE EXISTS(SELECT 1 FROM orders o WHERE o.id=cr.order_id AND o.funding_status='funded'))
		FROM checkout_recovery cr WHERE cr.first_quoted_at >= $1 AND cr.first_quoted_at < $2`, start, end).Scan(&quoted, &started, &funded); err != nil {
		writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
		return
	}

	var captured, refunds, shipping, commission, reversals, payouts int64
	if err := h.deps.Pool.QueryRow(r.Context(), `
		SELECT
			COALESCE((SELECT SUM(p.amount_cents) FROM payment_attempts p WHERE p.status IN ('captured','refunded') AND p.created_at >= $1 AND p.created_at < $2), 0),
			COALESCE((SELECT SUM(amount_cents) FROM payment_refunds WHERE status='processed' AND updated_at >= $1 AND updated_at < $2), 0),
			COALESCE((SELECT SUM(shipping_cents) FROM orders WHERE status IN ('paid','shipped','delivered') AND created_at >= $1 AND created_at < $2), 0),
			COALESCE((SELECT SUM(commission_cents) FROM seller_ledger WHERE commission_cents>0 AND created_at >= $1 AND created_at < $2), 0),
			COALESCE((SELECT SUM(-commission_cents) FROM seller_ledger WHERE commission_cents<0 AND created_at >= $1 AND created_at < $2), 0),
			COALESCE((SELECT SUM(transfer_amount_cents) FROM seller_settlements WHERE status='paid' AND paid_at >= $1 AND paid_at < $2), 0)`,
		start, end).Scan(&captured, &refunds, &shipping, &commission, &reversals, &payouts); err != nil {
		writeError(w, http.StatusServiceUnavailable, "FINANCE_UNAVAILABLE", "Finance data unavailable. Refresh before acting.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"date":             dateStr,
			"quoted":           quoted,
			"payment_started":  started,
			"funded":           funded,
			"captured_cents":   captured,
			"refunds_cents":    refunds,
			"shipping_cents":   shipping,
			"commission_cents": commission,
			"reversals_cents":  reversals,
			"payouts_cents":    payouts,
		},
	})
}

func (h *Handler) opsPaymentReviews(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.PayReviews == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	cases, err := h.deps.PayReviews.List(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Payment reviews unavailable.")
		return
	}
	if cases == nil {
		cases = []ports.PaymentReviewCase{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": cases})
}

func (h *Handler) opsPaymentReviewAction(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.PayReviews == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	id, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/action"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Payment review ID required.")
		return
	}
	var in struct {
		Action           string `json:"action"` // approve | refund | retry_refund
		Reason           string `json:"reason"`
		ExpectedRefundID string `json:"expected_refund_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var err error
	switch in.Action {
	case "approve":
		err = h.deps.PayReviews.Approve(r.Context(), s.UserID, id, in.Reason)
	case "refund":
		err = h.deps.PayReviews.Refund(r.Context(), s.UserID, id, in.Reason)
	case "retry_refund":
		err = h.deps.PayReviews.RetryRefund(r.Context(), s.UserID, id, in.Reason, in.ExpectedRefundID)
	default:
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Action must be approve, refund, or retry_refund.")
		return
	}
	if err != nil {
		mapServiceError(w, err, "Payment review action failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": in.Action}})
}

func (h *Handler) opsSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT ss.id, ss.seller_id, s.display_name, ss.gross_cents, ss.commission_cents, ss.net_cents,
		       ss.status, ss.revision, ss.manual_controls_version, COALESCE(ss.prepared_by,0), COALESCE(ss.approved_by,0),
		       COALESCE(ss.bank_reference,''), COALESCE(ss.transfer_amount_cents,0),
		       COALESCE(pv.account_holder,''), COALESCE(pv.bank_name,''), COALESCE(pv.account_last4,''), COALESCE(pv.routing_code,''),
		       COALESCE(ss.transfer_evidence_key,'')<>'', ss.payee_version_id IS NOT NULL, ss.created_at
		FROM seller_settlements ss
		JOIN sellers s ON s.id=ss.seller_id
		LEFT JOIN seller_payout_payee_versions pv ON pv.id=ss.payee_version_id
		ORDER BY ss.id DESC LIMIT 100`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SETTLEMENTS_UNAVAILABLE", "Settlements unavailable.")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id, sid, gross, comm, net, rev, controls, prepBy, appBy, transferAmt int64
		var sName, st, bankRef, holder, bank, last4, routing string
		var hasTransferEv, hasPayeeEv bool
		var created time.Time
		if rows.Scan(&id, &sid, &sName, &gross, &comm, &net, &st, &rev, &controls, &prepBy, &appBy, &bankRef, &transferAmt, &holder, &bank, &last4, &routing, &hasTransferEv, &hasPayeeEv, &created) == nil {
			list = append(list, map[string]any{
				"id": id, "seller_id": sid, "seller_name": sName,
				"gross_cents": gross, "commission_cents": comm, "net_cents": net,
				"status": st, "revision": rev, "manual_controls_version": controls,
				"prepared_by": prepBy, "approved_by": appBy, "bank_reference": bankRef, "transfer_amount_cents": transferAmt,
				"payee_holder": holder, "payee_bank": bank, "payee_last4": last4, "payee_routing": routing,
				"has_payee_evidence": hasPayeeEv, "has_transfer_evidence": hasTransferEv,
				"created_at": created.UTC().Format(time.RFC3339),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
}

func (h *Handler) opsSettlementsCreate(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodPost || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	err := postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4856203)`); err != nil {
			return err
		}
		_, err := postgres.CreateSettlementBatchesInTx(ctx, tx, s.UserID, r.Header.Get("X-Request-ID"), time.Now())
		return err
	})
	if err != nil {
		writeError(w, http.StatusConflict, "SETTLEMENT_CREATE_FAILED", "No eligible open seller balances could be batched.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "created"}})
}

func (h *Handler) opsSettlementRoute(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) < 2 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Settlement route invalid.")
		return
	}
	id, ok := parsePositiveID(parts[0])
	if !ok || h.deps.Pool == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Settlement not found.")
		return
	}
	action := parts[1]
	if action == "evidence" && len(parts) == 3 && r.Method == http.MethodGet {
		kind := parts[2]
		var key, ctype string
		var size int64
		var err error
		if kind == "payee" {
			err = h.deps.Pool.QueryRow(r.Context(), `SELECT p.evidence_key, p.evidence_type, p.evidence_bytes FROM seller_settlements ss JOIN seller_payout_payee_versions p ON p.id=ss.payee_version_id WHERE ss.id=$1`, id).Scan(&key, &ctype, &size)
		} else {
			err = h.deps.Pool.QueryRow(r.Context(), `SELECT transfer_evidence_key, transfer_evidence_type, transfer_evidence_bytes FROM seller_settlements WHERE id=$1`, id).Scan(&key, &ctype, &size)
		}
		h.servePrivateObject(w, r, key, fmt.Sprintf("settlement-%d-%s", id, kind), ctype, err)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	switch action {
	case "prepare":
		writer, ok := h.deps.Storage.(ports.ObjectStorageWriter)
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Evidence storage unavailable.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
		if err := r.ParseMultipartForm(6 << 20); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Evidence up to 5 MiB required.")
			return
		}
		rev, _ := strconv.ParseInt(r.FormValue("revision"), 10, 64)
		holder := strings.TrimSpace(r.FormValue("account_holder"))
		bank := strings.TrimSpace(r.FormValue("bank_name"))
		last4 := strings.TrimSpace(r.FormValue("account_last4"))
		routing := strings.TrimSpace(r.FormValue("routing_code"))
		note := strings.TrimSpace(r.FormValue("note"))
		fh, hdr, err := r.FormFile("evidence")
		if err != nil || len(holder) < 2 || len(bank) < 2 || len(last4) != 4 || len(routing) < 4 {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Recipient fields and evidence file are required.")
			return
		}
		defer fh.Close()
		raw, _ := io.ReadAll(io.LimitReader(fh, (5<<20)+1))
		if len(raw) == 0 || len(raw) > 5<<20 {
			writeError(w, http.StatusUnprocessableEntity, "FILE_INVALID", "Select a PDF/PNG/JPEG up to 5 MiB.")
			return
		}
		ctype := http.DetectContentType(raw)
		if ctype != "application/pdf" && ctype != "image/png" && ctype != "image/jpeg" {
			writeError(w, http.StatusUnprocessableEntity, "FILE_INVALID", "Evidence must be PDF, PNG, or JPEG.")
			return
		}
		digest := sha256.Sum256(raw)
		tok := make([]byte, 12)
		_, _ = rand.Read(tok)
		key := fmt.Sprintf("private/settlements/%d/payee-%s", id, hex.EncodeToString(tok))
		if err := writer.PutObject(r.Context(), key, ctype, int64(len(raw)), bytes.NewReader(raw)); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UPLOAD_FAILED", "Evidence upload failed.")
			return
		}
		_ = hdr
		err = postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var sellerID, curRev int64
			var st string
			if err := tx.QueryRow(ctx, `SELECT seller_id, status, revision FROM seller_settlements WHERE id=$1 FOR UPDATE`, id).Scan(&sellerID, &st, &curRev); err != nil {
				return err
			}
			if curRev != rev || (st != "pending" && st != "approved") {
				return ports.ErrFulfillmentConflict
			}
			var payeeID int64
			if err := tx.QueryRow(ctx, `INSERT INTO seller_payout_payee_versions(seller_id,version,account_holder,bank_name,account_last4,routing_code,verification_note,evidence_key,evidence_type,evidence_bytes,evidence_sha256,prepared_by) SELECT $1,COALESCE(MAX(version),0)+1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11 FROM seller_payout_payee_versions WHERE seller_id=$1 RETURNING id`,
				sellerID, holder, bank, last4, routing, note, key, ctype, int64(len(raw)), hex.EncodeToString(digest[:]), s.UserID).Scan(&payeeID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE seller_settlements SET manual_controls_version=1,prepared_by=$2,payee_version_id=$3,status='pending',approved_by=NULL,approved_at=NULL,approved_ledger_hash=NULL,revision=revision+1,updated_at=NOW() WHERE id=$1`, id, s.UserID, payeeID)
			return err
		})
		if err != nil {
			mapServiceError(w, err, "Settlement prepare failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "prepared"}})

	case "transfer":
		writer, ok := h.deps.Storage.(ports.ObjectStorageWriter)
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Evidence storage unavailable.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
		if err := r.ParseMultipartForm(6 << 20); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Evidence up to 5 MiB required.")
			return
		}
		rev, _ := strconv.ParseInt(r.FormValue("revision"), 10, 64)
		amt, _ := strconv.ParseInt(r.FormValue("transfer_amount_cents"), 10, 64)
		ref := strings.TrimSpace(r.FormValue("bank_reference"))
		tDate, dErr := time.Parse(time.DateOnly, strings.TrimSpace(r.FormValue("transfer_date")))
		fh, _, err := r.FormFile("evidence")
		if err != nil || dErr != nil || len(ref) < 4 || amt <= 0 {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Transfer date, reference, amount, and evidence file are required.")
			return
		}
		defer fh.Close()
		raw, _ := io.ReadAll(io.LimitReader(fh, (5<<20)+1))
		ctype := http.DetectContentType(raw)
		if len(raw) == 0 || len(raw) > 5<<20 || (ctype != "application/pdf" && ctype != "image/png" && ctype != "image/jpeg") {
			writeError(w, http.StatusUnprocessableEntity, "FILE_INVALID", "Transfer proof must be PDF, PNG, or JPEG under 5 MiB.")
			return
		}
		digest := sha256.Sum256(raw)
		tok := make([]byte, 12)
		_, _ = rand.Read(tok)
		key := fmt.Sprintf("private/settlements/%d/transfer-%s", id, hex.EncodeToString(tok))
		if err := writer.PutObject(r.Context(), key, ctype, int64(len(raw)), bytes.NewReader(raw)); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UPLOAD_FAILED", "Transfer evidence upload failed.")
			return
		}
		err = postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var st, prevKey string
			var curRev, prepBy, appBy, net int64
			if err := tx.QueryRow(ctx, `SELECT status, revision, COALESCE(prepared_by,0), COALESCE(approved_by,0), net_cents, COALESCE(transfer_evidence_key,'') FROM seller_settlements WHERE id=$1 FOR UPDATE`, id).Scan(&st, &curRev, &prepBy, &appBy, &net, &prevKey); err != nil {
				return err
			}
			if curRev != rev || st != "approved" || prepBy != s.UserID || appBy == s.UserID || prevKey != "" || amt != net {
				return ports.ErrForbidden
			}
			_, err := tx.Exec(ctx, `UPDATE seller_settlements SET transfer_amount_cents=$2,transfer_date=$3,bank_reference=$4,transfer_evidence_key=$5,transfer_evidence_type=$6,transfer_evidence_bytes=$7,transfer_evidence_sha256=$8,transfer_submitted_by=$9,transfer_submitted_at=NOW(),revision=revision+1,updated_at=NOW() WHERE id=$1`,
				id, amt, tDate, ref, key, ctype, int64(len(raw)), hex.EncodeToString(digest[:]), s.UserID)
			return err
		})
		if err != nil {
			mapServiceError(w, err, "Only the original preparer can record the exact approved transfer once.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "transfer_recorded"}})

	case "status":
		var in struct {
			Status           string `json:"status"`
			Revision         int64  `json:"revision"`
			VerifiedPayee    bool   `json:"verified_payee"`
			VerifiedTransfer bool   `json:"verified_transfer"`
		}
		if !decodeJSON(w, r, &in) || (in.Status != "approved" && in.Status != "paid" && in.Status != "failed") {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Status must be approved, paid, or failed.")
			return
		}
		err := postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var sellerID, curRev, prepBy, appBy, payeeID, gross, comm, net, controls int64
			var st, ledgerHash, transKey string
			if err := tx.QueryRow(ctx, `SELECT seller_id, status, COALESCE(prepared_by,0), COALESCE(approved_by,0), COALESCE(payee_version_id,0), revision, manual_controls_version, gross_cents, commission_cents, net_cents, COALESCE(approved_ledger_hash,''), COALESCE(transfer_evidence_key,'') FROM seller_settlements WHERE id=$1 FOR UPDATE`, id).Scan(&sellerID, &st, &prepBy, &appBy, &payeeID, &curRev, &controls, &gross, &comm, &net, &ledgerHash, &transKey); err != nil {
				return err
			}
			if curRev != in.Revision || st == "paid" || st == "failed" {
				return ports.ErrFulfillmentConflict
			}
			if in.Status == "failed" {
				if transKey != "" {
					return ports.ErrInvalidState
				}
				if _, err := tx.Exec(ctx, `UPDATE seller_settlements SET status='failed',revision=revision+1,updated_at=NOW() WHERE id=$1`, id); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `UPDATE seller_ledger SET settlement_id=NULL WHERE settlement_id=$1 AND status='open'`, id)
				return err
			}
			if controls != 1 || prepBy == 0 || payeeID == 0 || prepBy == s.UserID {
				return ports.ErrForbidden
			}
			var count, lGross, lComm, lNet int64
			var contents string
			if err := tx.QueryRow(ctx, `SELECT COUNT(*),COALESCE(SUM(gross_cents),0),COALESCE(SUM(commission_cents),0),COALESCE(SUM(net_cents),0),COALESCE(string_agg(concat_ws(':',id,seller_id,COALESCE(order_id,0),entry_type,gross_cents,commission_cents,net_cents,status),'|' ORDER BY id),'') FROM seller_ledger WHERE settlement_id=$1`, id).Scan(&count, &lGross, &lComm, &lNet, &contents); err != nil {
				return err
			}
			sum := sha256.Sum256([]byte(contents))
			curHash := hex.EncodeToString(sum[:])
			if count == 0 || lGross != gross || lComm != comm || lNet != net {
				return ports.ErrInvalidState
			}
			if in.Status == "approved" {
				if st != "pending" || !in.VerifiedPayee {
					return ports.ErrInvalidState
				}
				_, _ = tx.Exec(ctx, `UPDATE seller_payout_payee_versions SET verified_by=$2,verified_at=NOW() WHERE id=$1 AND verified_by IS NULL`, payeeID, s.UserID)
				_, err := tx.Exec(ctx, `UPDATE seller_settlements SET status='approved',approved_by=$2,approved_at=NOW(),approved_ledger_hash=$3,revision=revision+1,updated_at=NOW() WHERE id=$1`, id, s.UserID, curHash)
				return err
			}
			if st != "approved" || appBy != s.UserID || transKey == "" || ledgerHash != curHash || !in.VerifiedTransfer {
				return ports.ErrForbidden
			}
			if _, err := tx.Exec(ctx, `UPDATE seller_settlements SET status='paid',paid_by=$2,paid_at=NOW(),revision=revision+1,updated_at=NOW() WHERE id=$1`, id, s.UserID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE seller_ledger SET status='settled' WHERE settlement_id=$1 AND status='open'`, id)
			return err
		})
		if err != nil {
			mapServiceError(w, err, "Settlement transition rejected; check 2-person approval & evidence.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": in.Status}})
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Unknown settlement action.")
	}
}

func (h *Handler) opsBrands(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "BRANDS_UNAVAILABLE", "Brands unavailable.")
		return
	}
	repo := postgres.NewManagementRepository(h.deps.Pool)
	if r.Method == http.MethodGet {
		res, err := repo.ListManagement(r.Context(), s.UserID, "brands", r.URL.Query().Get("q"), 100, 0)
		if err != nil {
			mapServiceError(w, err, "Brands unavailable.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": res})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			Slug   string `json:"slug"`
			Name   string `json:"name"`
			Reason string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) || !slugPattern.MatchString(in.Slug) || strings.TrimSpace(in.Name) == "" {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Valid slug and name required.")
			return
		}
		if err := repo.MutateManagement(r.Context(), s.UserID, ports.ManagementMutation{Section: "brands", Action: "create", ID: in.Slug, Name: strings.TrimSpace(in.Name), Reason: in.Reason}); err != nil {
			mapServiceError(w, err, "Brand creation failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"slug": in.Slug}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsBrandItem(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, slug string) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "BRANDS_UNAVAILABLE", "Brands unavailable.")
		return
	}
	repo := postgres.NewManagementRepository(h.deps.Pool)
	switch r.Method {
	case http.MethodPatch:
		var in struct {
			Name   string `json:"name"`
			Reason string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := repo.MutateManagement(r.Context(), s.UserID, ports.ManagementMutation{Section: "brands", Action: "update", ID: slug, Name: strings.TrimSpace(in.Name), Reason: in.Reason}); err != nil {
			mapServiceError(w, err, "Brand update failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
	case http.MethodDelete:
		if err := repo.MutateManagement(r.Context(), s.UserID, ports.ManagementMutation{Section: "brands", Action: "delete", ID: slug, Reason: "Deleted via mobile admin"}); err != nil {
			mapServiceError(w, err, "Brand cannot be deleted while used by products.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "deleted"}})
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "PATCH or DELETE required.")
	}
}

func (h *Handler) opsCustomers(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.CustomerDir == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	list, err := h.deps.CustomerDir.List(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Customers directory unavailable.")
		return
	}
	if list == nil {
		list = []domainidentity.AdminCustomer{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
}

func (h *Handler) opsCoupons(w http.ResponseWriter, r *http.Request) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "COUPONS_UNAVAILABLE", "Coupons unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		rows, err := h.deps.Pool.Query(r.Context(), `
			SELECT c.id, c.code, pr.name, pr.discount_type, pr.discount_value, c.usage_limit, c.usage_count, c.active, c.created_at
			FROM coupons c JOIN promotions pr ON pr.id=c.promotion_id
			ORDER BY c.id DESC LIMIT 100`)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "COUPONS_UNAVAILABLE", "Coupons unavailable.")
			return
		}
		defer rows.Close()
		list := []map[string]any{}
		for rows.Next() {
			var id, val int64
			var limit *int
			var count int
			var code, pname, dtype string
			var active bool
			var created time.Time
			if rows.Scan(&id, &code, &pname, &dtype, &val, &limit, &count, &active, &created) == nil {
				list = append(list, map[string]any{
					"id": id, "code": code, "name": pname, "discount_type": dtype,
					"discount_value": val, "usage_limit": limit, "usage_count": count,
					"active": active, "created_at": created.UTC().Format(time.RFC3339),
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			Code          string `json:"code"`
			Name          string `json:"name"`
			DiscountType  string `json:"discount_type"` // percentage | fixed | free_shipping
			DiscountValue int64  `json:"discount_value"`
			UsageLimit    *int   `json:"usage_limit"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		code := strings.ToUpper(strings.TrimSpace(in.Code))
		if len(code) < 3 || (in.DiscountType != "percentage" && in.DiscountType != "fixed" && in.DiscountType != "free_shipping") {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Valid code and discount_type required.")
			return
		}
		var cid int64
		err := postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var promoID int64
			slug := "promo-" + strings.ToLower(code) + "-" + strconv.FormatInt(time.Now().Unix(), 10)
			if err := tx.QueryRow(ctx, `INSERT INTO promotions(slug,name,discount_type,discount_value,status,usage_limit) VALUES($1,$2,$3,$4,'active',$5) RETURNING id`,
				slug, strings.TrimSpace(in.Name), in.DiscountType, in.DiscountValue, in.UsageLimit).Scan(&promoID); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `INSERT INTO coupons(promotion_id,code,usage_limit,active) VALUES($1,$2,$3,true) RETURNING id`, promoID, code, in.UsageLimit).Scan(&cid)
		})
		if err != nil {
			mapServiceError(w, err, "Coupon creation failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": cid, "code": code}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsCouponToggle(w http.ResponseWriter, r *http.Request, rawID string) {
	if r.Method != http.MethodPatch || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "PATCH required.")
		return
	}
	id, ok := parsePositiveID(rawID)
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Coupon not found.")
		return
	}
	var in struct {
		Active bool `json:"active"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tag, err := h.deps.Pool.Exec(r.Context(), `UPDATE coupons SET active=$1 WHERE id=$2`, in.Active, id)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Coupon not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]bool{"active": in.Active}})
}

// ---------- SUPER ADMIN EXCLUSIVE ----------

func (h *Handler) opsUsers(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.RoleAdmin == nil {
		writeError(w, http.StatusServiceUnavailable, "USERS_UNAVAILABLE", "User administration unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		users, err := h.deps.RoleAdmin.List(r.Context(), s.UserID, r.URL.Query().Get("q"))
		if err != nil {
			mapServiceError(w, err, "Users could not be loaded.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": users})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Password    string `json:"password"`
			Role        string `json:"role"`
			SellerID    int64  `json:"seller_id"`
			Reason      string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.RoleAdmin.CreateUser(r.Context(), s.UserID, in.Email, in.DisplayName, in.Password, in.Role, in.SellerID, in.Reason); err != nil {
			mapServiceError(w, err, "User creation failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "created"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsUsersExportCSV(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.RoleAdmin == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	users, err := h.deps.RoleAdmin.List(r.Context(), s.UserID, r.URL.Query().Get("q"))
	if err != nil {
		mapServiceError(w, err, "User export unavailable.")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=weevcrafts-users.csv")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"UserID", "Email", "DisplayName", "Status", "Roles"})
	for _, u := range users {
		roles := make([]string, len(u.Roles))
		for i, r := range u.Roles {
			roles[i] = string(r)
		}
		_ = cw.Write([]string{strconv.FormatInt(u.ID, 10), u.Email, u.DisplayName, u.Status, strings.Join(roles, "|")})
	}
	cw.Flush()
}

func (h *Handler) opsUserRoute(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if h.deps.RoleAdmin == nil {
		writeError(w, http.StatusServiceUnavailable, "USERS_UNAVAILABLE", "Role administration unavailable.")
		return
	}
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "User ID required.")
		return
	}
	userID, ok := parsePositiveID(parts[0])
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "User not found.")
		return
	}
	if len(parts) == 1 {
		if r.Method == http.MethodPatch {
			var in struct {
				Email       string `json:"email"`
				DisplayName string `json:"display_name"`
				Status      string `json:"status"`
				Password    string `json:"password"`
				Reason      string `json:"reason"`
			}
			if !decodeJSON(w, r, &in) {
				return
			}
			if err := h.deps.RoleAdmin.UpdateUser(r.Context(), s.UserID, userID, in.Email, in.DisplayName, in.Status, in.Password, in.Reason); err != nil {
				mapServiceError(w, err, "User update failed.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
			return
		}
		if r.Method == http.MethodDelete {
			var in struct {
				Reason string `json:"reason"`
			}
			_ = decodeJSON(w, r, &in)
			if err := h.deps.RoleAdmin.DeleteUser(r.Context(), s.UserID, userID, in.Reason); err != nil {
				mapServiceError(w, err, "User deletion failed.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "deleted"}})
			return
		}
	}
	if len(parts) == 2 && parts[1] == "roles" && r.Method == http.MethodPost {
		var in struct {
			Role     string `json:"role"`
			SellerID int64  `json:"seller_id"`
			Grant    bool   `json:"grant"`
			Reason   string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.RoleAdmin.Update(r.Context(), s.UserID, userID, in.SellerID, in.Role, in.Grant, in.Reason); err != nil {
			mapServiceError(w, err, "Role assignment failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
		return
	}
	if len(parts) == 2 && parts[1] == "repair-seller" && r.Method == http.MethodPost {
		if h.deps.CommerceCatalog == nil {
			writeError(w, http.StatusServiceUnavailable, "CATALOG_UNAVAILABLE", "Seller service unavailable.")
			return
		}
		var name string
		if h.deps.Pool != nil {
			_ = h.deps.Pool.QueryRow(r.Context(), `SELECT display_name FROM users WHERE id=$1`, userID).Scan(&name)
		}
		seller, err := h.deps.CommerceCatalog.EnsureSeller(r.Context(), userID, name)
		if err != nil {
			mapServiceError(w, err, "Seller repair failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": seller})
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "User action not found.")
}

func (h *Handler) opsCategories(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "CATEGORIES_UNAVAILABLE", "Categories unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		rev, _ := postgres.ReadPublishedStorefront(r.Context(), h.deps.Pool)
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"expected_release": rev.ID,
				"categories":       h.loadPublicCategories(r),
			},
		})
		return
	}
	if r.Method == http.MethodPost {
		var slug, name, reason string
		var order int
		var nav bool
		var expRel int64
		var img *postgres.CategoryImage
		ct := r.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/form-data") {
			r.Body = http.MaxBytesReader(w, r.Body, 9<<20)
			if err := r.ParseMultipartForm(9 << 20); err != nil {
				writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Image up to 8 MiB required.")
				return
			}
			slug = strings.TrimSpace(r.FormValue("slug"))
			name = strings.TrimSpace(r.FormValue("name"))
			reason = strings.TrimSpace(r.FormValue("reason"))
			order, _ = strconv.Atoi(r.FormValue("display_order"))
			nav = r.FormValue("show_in_navigation") == "true"
			expRel, _ = strconv.ParseInt(r.FormValue("expected_release"), 10, 64)
			if fh, _, fErr := r.FormFile("image_file"); fErr == nil {
				defer fh.Close()
				raw, _ := io.ReadAll(io.LimitReader(fh, (8<<20)+1))
				if norm, nErr := normalizeJPEGImage(raw, 1920, 8<<20); nErr == nil {
					if writer, wOK := h.deps.Storage.(ports.ObjectStorageWriter); wOK {
						tok := make([]byte, 8)
						_, _ = rand.Read(tok)
						cid := hex.EncodeToString(tok)
						key := "storefront/" + cid + ".jpg"
						if writer.PutObject(r.Context(), key, "image/jpeg", int64(len(norm)), bytes.NewReader(norm)) == nil {
							img = &postgres.CategoryImage{ID: cid, ObjectKey: key, ByteSize: int64(len(norm)), Variants: map[string]string{"1920": key}}
						}
					}
				}
			}
		} else {
			var in struct {
				Slug            string `json:"slug"`
				Name            string `json:"name"`
				DisplayOrder    int    `json:"display_order"`
				ShowInNav       bool   `json:"show_in_navigation"`
				ExpectedRelease int64  `json:"expected_release"`
				Reason          string `json:"reason"`
			}
			if !decodeJSON(w, r, &in) {
				return
			}
			slug, name, order, nav, expRel, reason = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name), in.DisplayOrder, in.ShowInNav, in.ExpectedRelease, strings.TrimSpace(in.Reason)
		}
		if expRel == 0 {
			if rev, err := postgres.ReadPublishedStorefront(r.Context(), h.deps.Pool); err == nil {
				expRel = rev.ID
			}
		}
		if err := postgres.NewStorefrontRepository(h.deps.Pool).PublishCategory(r.Context(), s.UserID, expRel, "create", storefront.Category{Slug: slug, Name: name, Order: order, Visible: nav}, img, reason); err != nil {
			mapServiceError(w, err, "Category creation failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"slug": slug}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsCategoryRoute(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "CATEGORIES_UNAVAILABLE", "Categories unavailable.")
		return
	}
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	slug := strings.TrimSpace(parts[0])
	if len(parts) == 2 && parts[1] == "products" {
		if r.Method == http.MethodGet {
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page < 1 {
				page = 1
			}
			prods, total, err := postgres.NewManagementRepository(h.deps.Pool).CategoryProducts(r.Context(), s.UserID, slug, r.URL.Query().Get("q"), page)
			if err != nil {
				mapServiceError(w, err, "Category products unavailable.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"products": prods, "total": total}})
			return
		}
		if r.Method == http.MethodPost {
			var in struct {
				ProductIDs []int64 `json:"product_ids"`
				Intent     string  `json:"intent"`
				Reason     string  `json:"reason"`
			}
			if !decodeJSON(w, r, &in) {
				return
			}
			if err := postgres.NewManagementRepository(h.deps.Pool).AssignCategoryProducts(r.Context(), s.UserID, slug, in.Intent, in.Reason, in.ProductIDs); err != nil {
				mapServiceError(w, err, "Product assignments failed.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "assigned"}})
			return
		}
	}
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var in struct {
			Name            string `json:"name"`
			DisplayOrder    int    `json:"display_order"`
			ShowInNav       bool   `json:"show_in_navigation"`
			ExpectedRelease int64  `json:"expected_release"`
			Reason          string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if in.ExpectedRelease == 0 {
			if rev, err := postgres.ReadPublishedStorefront(r.Context(), h.deps.Pool); err == nil {
				in.ExpectedRelease = rev.ID
			}
		}
		if err := postgres.NewStorefrontRepository(h.deps.Pool).PublishCategory(r.Context(), s.UserID, in.ExpectedRelease, "update", storefront.Category{Slug: slug, Name: in.Name, Order: in.DisplayOrder, Visible: in.ShowInNav}, nil, in.Reason); err != nil {
			mapServiceError(w, err, "Category update failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Category endpoint not found.")
}

func (h *Handler) opsCommissions(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "COMMISSIONS_UNAVAILABLE", "Commissions unavailable.")
		return
	}
	repo := postgres.NewManagementRepository(h.deps.Pool)
	if r.Method == http.MethodGet {
		res, err := repo.ListManagement(r.Context(), s.UserID, "commission-rules", r.URL.Query().Get("q"), 100, 0)
		if err != nil {
			mapServiceError(w, err, "Commission rules unavailable.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": res})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			Name        string `json:"name"`
			Category    string `json:"category_slug"`
			BasisPoints int    `json:"basis_points"`
			Active      bool   `json:"active"`
			Reason      string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := repo.MutateManagement(r.Context(), s.UserID, ports.ManagementMutation{
			Section: "commission-rules", Action: "create", Name: in.Name, Category: in.Category, BasisPoints: in.BasisPoints, Active: in.Active, Reason: in.Reason,
		}); err != nil {
			mapServiceError(w, err, "Commission rule creation failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "created"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsCommissionItem(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, rawID string) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "COMMISSIONS_UNAVAILABLE", "Commissions unavailable.")
		return
	}
	repo := postgres.NewManagementRepository(h.deps.Pool)
	switch r.Method {
	case http.MethodPatch:
		var in struct {
			Name        string `json:"name"`
			Category    string `json:"category_slug"`
			BasisPoints int    `json:"basis_points"`
			Active      bool   `json:"active"`
			Reason      string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := repo.MutateManagement(r.Context(), s.UserID, ports.ManagementMutation{
			Section: "commission-rules", Action: "update", ID: rawID, Name: in.Name, Category: in.Category, BasisPoints: in.BasisPoints, Active: in.Active, Reason: in.Reason,
		}); err != nil {
			mapServiceError(w, err, "Commission rule update failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
	case http.MethodDelete:
		if err := repo.MutateManagement(r.Context(), s.UserID, ports.ManagementMutation{
			Section: "commission-rules", Action: "delete", ID: rawID, Reason: "Deleted via mobile admin",
		}); err != nil {
			mapServiceError(w, err, "Commission rule deletion failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "deleted"}})
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "PATCH or DELETE required.")
	}
}

func (h *Handler) opsCommissionExceptions(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "COMMISSIONS_UNAVAILABLE", "Commission exceptions unavailable.")
		return
	}
	repo := postgres.NewManagementRepository(h.deps.Pool)
	switch r.Method {
	case http.MethodGet:
		items, err := repo.ListCommissionExceptions(r.Context(), s.UserID)
		if err != nil {
			mapServiceError(w, err, "Commission exceptions unavailable.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"records": items, "default_basis_points": 1500}})
	case http.MethodPost:
		var in postgres.CommissionException
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := repo.SaveCommissionException(r.Context(), s.UserID, in); err != nil {
			mapServiceError(w, err, "Commission exception could not be saved.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "saved"}})
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
	}
}

func (h *Handler) opsCommissionExceptionItem(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, rawID string) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "COMMISSIONS_UNAVAILABLE", "Commission exceptions unavailable.")
		return
	}
	parts := strings.Split(strings.Trim(rawID, "/"), "/")
	if len(parts) != 2 {
		writeError(w, http.StatusBadRequest, "INVALID_EXCEPTION", "Use /commission-exceptions/{product|seller}/{id}.")
		return
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_EXCEPTION", "The exception ID is invalid.")
		return
	}
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "DELETE required.")
		return
	}
	if err := postgres.NewManagementRepository(h.deps.Pool).DeleteCommissionException(r.Context(), s.UserID, parts[0], id); err != nil {
		mapServiceError(w, err, "Commission exception could not be deleted.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "deleted"}})
}

func (h *Handler) opsPayoutControls(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "PAYOUT_CONTROLS_UNAVAILABLE", "Payout controls unavailable.")
		return
	}
	repo := postgres.NewManagementRepository(h.deps.Pool)
	switch r.Method {
	case http.MethodGet:
		items, err := repo.ListPayoutControls(r.Context(), s.UserID)
		if err != nil {
			mapServiceError(w, err, "Payout controls unavailable.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"records": items, "default_weekly_limit_cents": int64(1000000), "window": "Wednesday-Tuesday (Asia/Kolkata)"}})
	case http.MethodPost:
		var in postgres.PayoutControl
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := repo.SavePayoutControl(r.Context(), s.UserID, in); err != nil {
			mapServiceError(w, err, "Payout control could not be saved.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "saved"}})
	default:
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
	}
}

func (h *Handler) opsSettings(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if h.deps.Pool == nil {
		writeError(w, http.StatusServiceUnavailable, "SETTINGS_UNAVAILABLE", "Settings unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		settings, err := postgres.NewManagementRepository(h.deps.Pool).StorefrontSettings(r.Context())
		if err != nil {
			mapServiceError(w, err, "Settings unavailable.")
			return
		}
		var policy map[string]any
		if h.deps.Marketplace != nil {
			if mv, err := h.deps.Marketplace.View(r.Context(), s.UserID, ""); err == nil {
				policy = map[string]any{"settings": mv.Policy}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"settings": settings, "policy": policy}})
		return
	}
	if r.Method == http.MethodPut || r.Method == http.MethodPost {
		var in ports.StorefrontSettings
		if !decodeJSON(w, r, &in) {
			return
		}
		err := postgres.WithinTransaction(r.Context(), h.deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			pairs := map[string]string{
				"support_email": in.SupportEmail, "shipping_information": in.ShippingInformation,
				"instagram_url": in.InstagramURL, "facebook_url": in.FacebookURL,
				"youtube_url": in.YouTubeURL, "x_url": in.XURL, "whatsapp_url": in.WhatsAppURL,
			}
			for k, v := range pairs {
				enc, _ := json.Marshal(strings.TrimSpace(v))
				if _, err := tx.Exec(ctx, `INSERT INTO system_settings(setting_key,setting_value,updated_by) VALUES($1,$2,$3) ON CONFLICT(setting_key) DO UPDATE SET setting_value=EXCLUDED.setting_value,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, k, enc, s.UserID); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,metadata) VALUES($1,'management.settings_saved','settings','storefront','{}')`, fmt.Sprint(s.UserID))
			return err
		})
		if err != nil {
			mapServiceError(w, err, "Settings save failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or PUT required.")
}

func (h *Handler) opsPolicy(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodPost || h.deps.Marketplace == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	var in struct {
		Mode         string `json:"mode"` // policy | live_catalog
		Action       string `json:"action"`
		Reason       string `json:"reason"`
		UserID       int64  `json:"user_id"`
		VariantID    int64  `json:"variant_id"`
		FirstSeller  int64  `json:"first_seller_id"`
		SecondSeller int64  `json:"second_seller_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var err error
	if in.Mode == "live_catalog" {
		err = h.deps.Marketplace.ConfigureLiveCatalog(r.Context(), s.UserID, in.FirstSeller, in.SecondSeller, in.Reason)
	} else {
		err = h.deps.Marketplace.ConfigurePolicy(r.Context(), s.UserID, in.Action, in.Reason, in.UserID, in.VariantID)
	}
	if err != nil {
		mapServiceError(w, err, "Policy configuration failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
}

func (h *Handler) opsFulfillmentReviews(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Marketplace == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	confirmed := r.URL.Query().Get("history") == "confirmed"
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	list, next, err := h.deps.Marketplace.SetupSubmissions(r.Context(), s.UserID, 0, before, confirmed)
	if err != nil {
		mapServiceError(w, err, "Setup reviews unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"items": list, "next_before": next}})
}

func (h *Handler) opsFulfillmentReviewDetail(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if h.deps.Marketplace == nil {
		writeError(w, http.StatusServiceUnavailable, "FULFILLMENT_UNAVAILABLE", "Marketplace unavailable.")
		return
	}
	id, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/review"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Submission ID required.")
		return
	}
	if r.Method == http.MethodGet {
		list, _, err := h.deps.Marketplace.SetupSubmissions(r.Context(), s.UserID, id, 0)
		if err != nil || len(list) != 1 {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Submission not found.")
			return
		}
		defaults, invoice, _ := h.deps.Marketplace.SetupDefaults(r.Context(), s.UserID, list[0].SellerID, list[0].VariantID, list[0].Kind)
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"submission": list[0], "defaults": defaults, "current_invoice": invoice}})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			Revision int64  `json:"revision"`
			Approve  bool   `json:"approve"`
			Note     string `json:"review_note"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Marketplace.ReviewSetupSubmission(r.Context(), s.UserID, id, in.Revision, in.Approve, in.Note); err != nil {
			mapServiceError(w, err, "Review submission failed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "reviewed"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) opsFulfillmentBatchTax(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodPost || h.deps.Marketplace == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	var in struct {
		Revisions map[int64]int64 `json:"revisions"`
		Note      string          `json:"review_note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.deps.Marketplace.ApproveMatchingTaxSubmissions(r.Context(), s.UserID, in.Revisions, in.Note); err != nil {
		mapServiceError(w, err, "Batch tax approval failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "approved"}})
}

func (h *Handler) opsSetupWrite(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.Marketplace == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	switch sub {
	case "save-invoice":
		var in struct {
			Profile ports.SellerInvoiceProfile `json:"profile"`
			Reason  string                     `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Marketplace.SaveInvoiceProfile(r.Context(), s.UserID, in.Profile, in.Reason); err != nil {
			mapServiceError(w, err, "Invoice profile save failed.")
			return
		}
	case "save-shipping":
		var in struct {
			SellerID       int64  `json:"seller_id"`
			PickupLocation string `json:"pickup_location"`
			PostalCode     string `json:"postal_code"`
			Reason         string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Marketplace.SaveShippingProfile(r.Context(), s.UserID, in.SellerID, in.PickupLocation, in.PostalCode, in.Reason); err != nil {
			mapServiceError(w, err, "Shipping profile save failed.")
			return
		}
	case "save-parcel":
		var in struct {
			SellerID  int64        `json:"seller_id"`
			VariantID int64        `json:"variant_id"`
			Parcel    ports.Parcel `json:"parcel"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Marketplace.SaveSetupParcel(r.Context(), s.UserID, in.SellerID, in.VariantID, in.Parcel); err != nil {
			mapServiceError(w, err, "Parcel save failed.")
			return
		}
	case "save-tax":
		var in struct {
			SellerID    int64  `json:"seller_id"`
			VariantID   int64  `json:"variant_id"`
			HSN         string `json:"hsn"`
			RateBP      int    `json:"rate_basis_points"`
			ReturnClass string `json:"return_class"`
			Reason      string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Marketplace.SaveSetupTaxAndClass(r.Context(), s.UserID, in.SellerID, in.VariantID, in.HSN, in.RateBP, in.ReturnClass, in.Reason); err != nil {
			mapServiceError(w, err, "Tax profile save failed.")
			return
		}
	case "configure-live-catalog":
		var in struct {
			VariantID       int64  `json:"variant_id"`
			SecondVariantID int64  `json:"second_variant_id"`
			Reason          string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.Marketplace.ConfigureLiveCatalog(r.Context(), s.UserID, in.VariantID, in.SecondVariantID, in.Reason); err != nil {
			mapServiceError(w, err, "Live catalog update failed.")
			return
		}
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Setup action not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
}

func (h *Handler) checkoutSnapshot(ctx context.Context) (postgres.CheckoutHealth, bool, bool, error) {
	if h.deps.Marketplace == nil {
		return postgres.CheckoutHealth{}, false, false, fmt.Errorf("marketplace unavailable")
	}
	health, err := h.deps.Marketplace.CheckoutHealth(ctx)
	if err != nil {
		return health, false, false, err
	}
	policy, err := h.deps.Marketplace.PolicySettings(ctx)
	if err != nil {
		return health, false, false, err
	}
	published := policy.PublishedAt != nil
	return health, published, checkoutReady(health, h.deps.CheckoutEnabled, published, time.Now()), nil
}

func checkoutReady(health postgres.CheckoutHealth, enabled, published bool, now time.Time) bool {
	return enabled && published && health.Enabled && !health.Paused && health.ValidUntil.After(now) && len(health.Blockers) == 0
}

func (h *Handler) opsCheckoutReadiness(w http.ResponseWriter, r *http.Request, ownerID int64) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	unavailable := func() {
		writeError(w, http.StatusServiceUnavailable, "READINESS_UNAVAILABLE", "Checkout checks are temporarily unavailable.")
	}
	health, policyPublished, ready, err := h.checkoutSnapshot(r.Context())
	if err != nil || h.deps.Pool == nil {
		unavailable()
		return
	}
	rows, err := h.deps.Pool.Query(r.Context(), `SELECT id,code FROM marketplace_checkout_issue WHERE owner_id=$1 ORDER BY id DESC LIMIT 40`, ownerID)
	if err != nil {
		unavailable()
		return
	}
	defer rows.Close()
	issues := []map[string]any{}
	for rows.Next() {
		var id int64
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			unavailable()
			return
		}
		issues = append(issues, map[string]any{"id": id, "code": code, "detail": "Review this item in the checkout checks or shipping settings."})
	}
	if rows.Err() != nil {
		unavailable()
		return
	}
	paused, checkedAt := health.Paused, health.CheckedAt
	fresh := health.Enabled && health.ValidUntil.After(time.Now())
	summary := "Review the checks below before accepting orders."
	if !fresh {
		summary = "Awaiting current integration checks."
	} else if ready {
		summary = "Checkout checks passed."
	}
	checks := []map[string]any{}
	blockerMap := map[string]bool{}
	for _, b := range health.Blockers {
		blockerMap[b] = true
	}
	addCheck := func(label, detail string, ok bool) {
		st := "Action needed"
		if ok {
			st = "Passed"
		}
		checks = append(checks, map[string]any{"label": label, "status": st, "detail": detail})
	}
	addCheck("New checkout switch", "Enable WECRATFS_CHECKOUT_ENABLED in runtime settings.", h.deps.CheckoutEnabled)
	addCheck("Published returns policy", "Publish the returns policy from Policy & Setup.", policyPublished)
	addCheck("Emergency pause", "Resume checkout after resolving blockers.", !paused)
	if fresh {
		addCheck("Public content approval", "Approve production storefront content.", !blockerMap["public_content"])
		addCheck("Razorpay API access", "Verify live Razorpay credentials.", !blockerMap["razorpay_config"] && !blockerMap["razorpay_access"])
		addCheck("Razorpay webhook", "Configure signing secret and callback delivery.", !blockerMap["razorpay_webhook"])
		addCheck("Shiprocket booking", "Verify Shiprocket credentials and bookings flag.", !blockerMap["shiprocket_config"] && !blockerMap["shiprocket_bookings"])
		addCheck("Shiprocket pickup access", "Verify seller pickup locations with Shiprocket.", !blockerMap["shiprocket_config"] && !blockerMap["shiprocket_pickups"])
		addCheck("Shiprocket wallet", "Confirm active wallet balance on Shiprocket.", !blockerMap["shiprocket_config"] && !blockerMap["shiprocket_wallet"] && !blockerMap["shiprocket_wallet_access"])
	} else {
		checks = append(checks, map[string]any{"label": "Integration results", "status": "Awaiting verification", "detail": "Request a new check."})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"ready":            ready,
			"paused":           paused,
			"checkout_enabled": h.deps.CheckoutEnabled,
			"policy_published": policyPublished,
			"checked_at":       formatTime(&checkedAt),
			"summary":          summary,
			"issues":           issues,
			"checks":           checks,
		},
	})
}

func (h *Handler) opsCheckoutReadinessRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.deps.RequestCheckoutChk == nil {
		writeError(w, http.StatusServiceUnavailable, "CHECK_UNAVAILABLE", "Checkout readiness trigger unavailable.")
		return
	}
	if err := h.deps.RequestCheckoutChk(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "CHECK_FAILED", "Readiness check could not be queued.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"data": map[string]string{"status": "queued"}})
}

func (h *Handler) opsAudit(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Audit == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	list, err := h.deps.Audit.List(r.Context(), s.UserID)
	if err != nil {
		mapServiceError(w, err, "Audit logs unavailable.")
		return
	}
	if list == nil {
		list = []domaincommerce.AuditEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": opsList(list)})
}

func (h *Handler) opsSystemHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	probes := map[string]string{}
	for name, fn := range h.deps.RuntimeProbes {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		if fn(ctx) != nil {
			probes[name] = "unhealthy"
		} else {
			probes[name] = "healthy"
		}
		cancel()
	}
	var dbStat map[string]any
	if h.deps.Pool != nil {
		st := h.deps.Pool.Stat()
		dbStat = map[string]any{
			"total_conns": st.TotalConns(), "idle_conns": st.IdleConns(), "acquired_conns": st.AcquiredConns(),
		}
	}
	jobs := []map[string]any{}
	if h.deps.Pool != nil {
		if rows, err := h.deps.Pool.Query(r.Context(), `SELECT id, kind, status, attempts, COALESCE(last_error,''), next_run_at FROM marketplace_jobs ORDER BY id DESC LIMIT 30`); err == nil {
			defer rows.Close()
			for rows.Next() {
				var id int64
				var attempts int
				var kind, status, lastErr string
				var nextRun time.Time
				if rows.Scan(&id, &kind, &status, &attempts, &lastErr, &nextRun) == nil {
					jobs = append(jobs, map[string]any{
						"id": id, "kind": kind, "status": status, "attempts": attempts,
						"last_error": lastErr, "next_run_at": nextRun.UTC().Format(time.RFC3339),
					})
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"probes":       probes,
			"db_pool":      dbStat,
			"payment_mode": h.deps.PaymentMode,
			"environment":  h.deps.Environment,
			"jobs":         jobs,
		},
	})
}

func (h *Handler) opsSystemHealthRetryJob(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	jobID, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/retry"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Job ID required.")
		return
	}
	tag, err := h.deps.Pool.Exec(r.Context(), `UPDATE marketplace_jobs SET status='queued', next_run_at=NOW(), last_error='', updated_at=NOW() WHERE id=$1`, jobID)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Background job not found.")
		return
	}
	_, _ = h.deps.Pool.Exec(r.Context(), `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,metadata) VALUES($1,'system.job_retry','marketplace_job',$2,'{}')`, fmt.Sprint(s.UserID), fmt.Sprint(jobID))
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "queued"}})
}

func (h *Handler) opsInsights(w http.ResponseWriter, r *http.Request, _ ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	days := 30
	switch r.URL.Query().Get("range") {
	case "7":
		days = 7
	case "90":
		days = 90
	}
	var usersTotal, sellersActive, sellersPending, suspendedUsers int64
	_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COUNT(*), COUNT(*) FILTER(WHERE status='suspended') FROM users WHERE status<>'deleted'`).Scan(&usersTotal, &suspendedUsers)
	_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FILTER(WHERE status='active'), COUNT(*) FILTER(WHERE status='pending') FROM sellers`).Scan(&sellersActive, &sellersPending)

	var ordersCount, capturedCents, refundedCents, failedPayments int64
	_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM orders WHERE created_at >= NOW() - ($1::int * INTERVAL '1 day')`, days).Scan(&ordersCount)
	_ = h.deps.Pool.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(amount_cents) FILTER(WHERE status='captured'),0),
		       COALESCE(SUM(amount_cents) FILTER(WHERE status='refunded'),0),
		       COUNT(*) FILTER(WHERE status='failed')
		FROM payment_attempts
		WHERE created_at >= NOW() - ($1::int * INTERVAL '1 day')`, days).Scan(&capturedCents, &refundedCents, &failedPayments)

	roleDist := []map[string]any{}
	if rows, err := h.deps.Pool.Query(r.Context(), `SELECT COALESCE(ur.role_slug,'unassigned'), COUNT(*) FROM users u LEFT JOIN user_roles ur ON ur.user_id=u.id WHERE u.status<>'deleted' GROUP BY 1 ORDER BY 2 DESC`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var role string
			var cnt int64
			if rows.Scan(&role, &cnt) == nil {
				roleDist = append(roleDist, map[string]any{"label": role, "value": cnt})
			}
		}
	}

	trend := []map[string]any{}
	if rows, err := h.deps.Pool.Query(r.Context(), `
		WITH days AS (
			SELECT generate_series((NOW() AT TIME ZONE 'Asia/Kolkata')::date - ($1::int - 1), (NOW() AT TIME ZONE 'Asia/Kolkata')::date, INTERVAL '1 day')::date AS day
		),
		pts AS (
			SELECT (created_at AT TIME ZONE 'Asia/Kolkata')::date AS day, COALESCE(SUM(amount_cents),0) AS val
			FROM payment_attempts WHERE status='captured' GROUP BY 1
		)
		SELECT to_char(days.day, 'DD Mon'), COALESCE(pts.val, 0)
		FROM days LEFT JOIN pts ON pts.day = days.day ORDER BY days.day`, days); err == nil {
		defer rows.Close()
		for rows.Next() {
			var label string
			var val int64
			if rows.Scan(&label, &val) == nil {
				trend = append(trend, map[string]any{"label": label, "value": val})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"days":              days,
			"users_total":       usersTotal,
			"suspended_users":   suspendedUsers,
			"sellers_active":    sellersActive,
			"sellers_pending":   sellersPending,
			"orders_count":      ordersCount,
			"captured_cents":    capturedCents,
			"refunded_cents":    refundedCents,
			"failed_payments":   failedPayments,
			"role_distribution": roleDist,
			"revenue_trend":     trend,
		},
	})
}

func (h *Handler) opsEmailHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || h.deps.Pool == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	order := strings.TrimSpace(r.URL.Query().Get("order"))
	before := strings.TrimSpace(r.URL.Query().Get("before"))
	rows, err := postgres.NewEmailDeliveryRepository(h.deps.Pool).List(r.Context(), order, before)
	if err != nil {
		mapServiceError(w, err, "Email delivery history unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (h *Handler) opsShippingReadiness(w http.ResponseWriter, r *http.Request, s ports.SessionRecord) {
	if r.Method == http.MethodPost && h.deps.Marketplace != nil {
		var entry struct {
			Tracking, Key, Kind string
			Statement           *string
			Confirmed           bool
			FreightCents        int64
		}
		if !decodeJSON(w, r, &entry) {
			return
		}
		if entry.Statement != nil {
			if !entry.Confirmed || entry.Key != "" || entry.Tracking != "" || entry.Kind != "" || entry.FreightCents != 0 {
				writeError(w, 422, "INVALID_STATEMENT", "Confirm a single statement import.")
				return
			}
			count, row, err := h.deps.Marketplace.ImportFreightStatement(r.Context(), s.UserID, *entry.Statement)
			if err != nil {
				if row > 0 {
					writeError(w, 422, "INVALID_STATEMENT", fmt.Sprintf("Nothing saved. Check statement row %d.", row))
					return
				}
				mapServiceError(w, err, "Statement import unavailable.")
				return
			}
			writeJSON(w, 200, map[string]any{"data": map[string]any{"status": "saved", "lines": count}})
			return
		}
		err := h.deps.Marketplace.Act(r.Context(), s.UserID, ports.MarketplaceCommand{Action: "record_freight", Tracking: entry.Tracking, Key: entry.Key, Kind: entry.Kind, FreightCents: entry.FreightCents})
		if err != nil {
			mapServiceError(w, err, "Check the AWB, amount and unique statement reference.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	if r.Method != http.MethodGet || h.deps.Marketplace == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	sellerID, _ := strconv.ParseInt(r.URL.Query().Get("seller_id"), 10, 64)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, next, err := h.deps.Marketplace.ShippingReadinessFiltered(r.Context(), s.UserID, before, sellerID, q)
	if err != nil {
		mapServiceError(w, err, "Shipping readiness matrix unavailable.")
		return
	}
	result := map[string]any{"items": items, "next_before": next}
	if before == 0 && q == "" && sellerID == 0 {
		overview, err := h.deps.Marketplace.FreightOverview(r.Context(), s.UserID)
		if err != nil {
			mapServiceError(w, err, "Freight overview unavailable.")
			return
		}
		result["freight"] = overview
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

// Keep empty queues iterable for installed clients that predate nullable responses.
func opsList[T any](rows []T) []T {
	if rows == nil {
		return []T{}
	}
	return rows
}
