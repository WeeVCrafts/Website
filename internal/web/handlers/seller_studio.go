package handlers

import (
	"crypto/subtle"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/adapters/postgres"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func formatIndianRupees(cents int64) string {
	negative := cents < 0
	if negative {
		cents = -cents
	}
	whole := cents / 100
	paise := cents % 100
	s := strconv.FormatInt(whole, 10)
	if len(s) > 3 {
		last3 := s[len(s)-3:]
		rest := s[:len(s)-3]
		var chunks []string
		for len(rest) > 2 {
			chunks = append([]string{rest[len(rest)-2:]}, chunks...)
			rest = rest[:len(rest)-2]
		}
		if rest != "" {
			chunks = append([]string{rest}, chunks...)
		}
		s = strings.Join(chunks, ",") + "," + last3
	}
	prefix := "₹"
	if negative {
		prefix = "-₹"
	}
	if paise == 0 {
		return prefix + s
	}
	return fmt.Sprintf("%s%s.%02d", prefix, s, paise)
}

func formatDeltaPercent(current, previous int64) (string, bool) {
	if previous <= 0 {
		if current > 0 {
			return "New activity", true
		}
		return "No change vs prior", false
	}
	pct := (float64(current-previous) / float64(previous)) * 100
	if pct >= 0 {
		return fmt.Sprintf("+%.0f%%", pct), true
	}
	return fmt.Sprintf("%.0f%%", pct), false
}

func (h *LivePortalHandler) resolveOwnedSellerID(r *http.Request, userID int64) (int64, bool) {
	var sellerID int64
	if h.pool == nil || userID <= 0 {
		return 0, false
	}
	err := h.pool.QueryRow(r.Context(), `SELECT id FROM sellers WHERE owner_user_id=$1`, userID).Scan(&sellerID)
	return sellerID, err == nil && sellerID > 0
}

func (h *LivePortalHandler) handleSellerStudioGet(w http.ResponseWriter, r *http.Request, userID int64) bool {
	switch r.URL.Path {
	case "/seller-admin/earnings/export.csv":
		sellerID, ok := h.resolveOwnedSellerID(r, userID)
		if !ok {
			http.NotFound(w, r)
			return true
		}
		h.exportSellerEarningsCSV(w, r, sellerID)
		return true
	case "/seller-admin/analytics/export.csv":
		sellerID, ok := h.resolveOwnedSellerID(r, userID)
		if !ok {
			http.NotFound(w, r)
			return true
		}
		h.exportSellerAnalyticsCSV(w, r, sellerID)
		return true
	}
	return false
}

func (h *LivePortalHandler) exportSellerEarningsCSV(w http.ResponseWriter, r *http.Request, sellerID int64) {
	fromTime, toTime := earningsPeriodBounds(r)
	rows, err := h.pool.Query(r.Context(), `
		SELECT COALESCE(o.order_number, 'LEDGER-'||sl.id::text),
		       to_char(sl.created_at AT TIME ZONE 'Asia/Kolkata', 'YYYY-MM-DD HH24:MI'),
		       COALESCE((SELECT string_agg(oi.product_name, '; ' ORDER BY oi.id) FROM order_items oi WHERE oi.order_id=sl.order_id AND oi.seller_id=sl.seller_id), sl.entry_type),
		       sl.gross_cents, sl.commission_cents, COALESCE(sl.other_deductions_cents,0), sl.net_cents,
		       CASE
		         WHEN sl.status='settled' OR ss.status='paid' THEN 'Paid'
		         WHEN ss.status='approved' THEN 'Approved for Payment'
		         WHEN ss.status='failed' THEN 'Failed'
		         WHEN sl.status='open' AND (EXISTS(SELECT 1 FROM marketplace_cases mc WHERE mc.order_id=sl.order_id AND mc.status='open' AND (mc.seller_id IS NULL OR mc.seller_id=sl.seller_id)) OR EXISTS(SELECT 1 FROM marketplace_refunds mr WHERE mr.order_id=sl.order_id AND mr.seller_id=sl.seller_id AND mr.status NOT IN ('processed','rejected'))) THEN 'On Hold'
		         ELSE 'Pending'
		       END,
		       COALESCE(ss.reference, '')
		FROM seller_ledger sl
		LEFT JOIN orders o ON o.id = sl.order_id
		LEFT JOIN seller_settlements ss ON ss.id = sl.settlement_id
		WHERE sl.seller_id = $1
		  AND ($2::timestamptz IS NULL OR sl.created_at >= $2)
		  AND ($3::timestamptz IS NULL OR sl.created_at < $3)
		ORDER BY sl.id DESC`, sellerID, fromTime, toTime)
	if err != nil {
		http.Error(w, "Earnings export unavailable.", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="weevcrafts-seller-earnings.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"Order", "Date (IST)", "Product / Entry", "Gross (INR)", "Platform Fee 9% (INR)", "Other Deductions (INR)", "Net Earnings (INR)", "Status", "Payout Reference"})
	for rows.Next() {
		var orderNo, dateStr, productTitle, statusLabel, payoutRef string
		var gross, fee, other, net int64
		if rows.Scan(&orderNo, &dateStr, &productTitle, &gross, &fee, &other, &net, &statusLabel, &payoutRef) != nil {
			continue
		}
		_ = writer.Write([]string{
			csvSafe(orderNo),
			csvSafe(dateStr),
			csvSafe(productTitle),
			csvSafe(fmt.Sprintf("%.2f", float64(gross)/100)),
			csvSafe(fmt.Sprintf("%.2f", float64(fee)/100)),
			csvSafe(fmt.Sprintf("%.2f", float64(other)/100)),
			csvSafe(fmt.Sprintf("%.2f", float64(net)/100)),
			csvSafe(statusLabel),
			csvSafe(payoutRef),
		})
	}
	writer.Flush()
}

func (h *LivePortalHandler) exportSellerAnalyticsCSV(w http.ResponseWriter, r *http.Request, sellerID int64) {
	period := r.URL.Query().Get("period")
	studio := postgres.NewSellerStudioRepository(h.pool)
	report, err := studio.SellerAnalyticsReport(r.Context(), sellerID, period)
	if err != nil {
		http.Error(w, "Analytics export unavailable.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="weevcrafts-seller-analytics-`+report.Period+`.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"Period", "Bucket Date", "Label", "Orders", "Revenue (INR)"})
	for _, b := range report.Buckets {
		_ = writer.Write([]string{
			csvSafe(report.Period),
			csvSafe(b.DateISO),
			csvSafe(b.Label),
			csvSafe(strconv.Itoa(b.OrderCount)),
			csvSafe(fmt.Sprintf("%.2f", float64(b.RevenueCents)/100)),
		})
	}
	writer.Flush()
}

func earningsPeriodBounds(r *http.Request) (*time.Time, *time.Time) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		ist = time.FixedZone("IST", 5*3600+30*60)
	}
	now := time.Now().In(ist)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ist)
	period := r.URL.Query().Get("period")
	switch period {
	case "", "week":
		start := today.AddDate(0, 0, -6)
		return &start, nil
	case "month":
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, ist)
		return &start, nil
	case "2months":
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, ist).AddDate(0, -1, 0)
		return &start, nil
	case "custom":
		var fromPtr, toPtr *time.Time
		if rawFrom := strings.TrimSpace(r.URL.Query().Get("from")); rawFrom != "" {
			if t, pErr := time.ParseInLocation("2006-01-02", rawFrom, ist); pErr == nil {
				fromPtr = &t
			}
		}
		if rawTo := strings.TrimSpace(r.URL.Query().Get("to")); rawTo != "" {
			if t, pErr := time.ParseInLocation("2006-01-02", rawTo, ist); pErr == nil {
				end := t.AddDate(0, 0, 1)
				toPtr = &end
			}
		}
		return fromPtr, toPtr
	case "all":
		return nil, nil
	default:
		start := today.AddDate(0, 0, -6)
		return &start, nil
	}
}

func (h *LivePortalHandler) handleSellerStudioPost(w http.ResponseWriter, r *http.Request, userID int64, csrf string) bool {
	path := r.URL.Path
	switch path {
	case "/seller-admin/products/duplicate",
		"/seller-admin/products/bulk",
		"/seller-admin/products/delete",
		"/seller-admin/orders/decision",
		"/seller-admin/settings/business",
		"/seller-admin/settings/bank",
		"/seller-admin/settings/addresses",
		"/seller-admin/settings/addresses/delete",
		"/seller-admin/settings/notifications":
	default:
		return false
	}

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var err error
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		err = r.ParseMultipartForm(1 << 20)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		http.Error(w, "invalid form payload", http.StatusBadRequest)
		return true
	}
	tok := r.PostForm.Get("csrf_token")
	if tok == "" {
		tok = r.Header.Get("X-CSRF-Token")
	}
	if csrf == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(csrf)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return true
	}

	sellerID, hasSeller := h.resolveOwnedSellerID(r, userID)
	if !hasSeller {
		http.Redirect(w, r, "/seller-admin/onboarding", http.StatusSeeOther)
		return true
	}
	studio := postgres.NewSellerStudioRepository(h.pool)

	switch path {
	case "/seller-admin/products/delete":
		productID, _ := strconv.ParseInt(r.PostForm.Get("product_id"), 10, 64)
		if productID <= 0 || strings.TrimSpace(r.PostForm.Get("confirmation")) != "DELETE" {
			redirectWithError(w, r, "/seller-admin/products", "Enter DELETE to permanently remove the listing.")
			return true
		}
		if err := studio.DeleteListing(r.Context(), userID, productID); err != nil {
			redirectWithError(w, r, "/seller-admin/products", "Could not delete that listing.")
			return true
		}
		http.Redirect(w, r, "/seller-admin/products?notice="+url.QueryEscape("Listing permanently removed. Past orders remain available."), http.StatusSeeOther)
		return true
	case "/seller-admin/products/duplicate":
		productID, _ := strconv.ParseInt(r.PostForm.Get("product_id"), 10, 64)
		newID, err := studio.DuplicateSellerProduct(r.Context(), userID, productID)
		if err != nil {
			redirectWithError(w, r, "/seller-admin/products", "Could not duplicate that product listing.")
			return true
		}
		http.Redirect(w, r, fmt.Sprintf("/seller-admin/products/%d/edit?notice=%s", newID, url.QueryEscape("Product duplicated as draft. Edit details and submit when ready.")), http.StatusSeeOther)

	case "/seller-admin/products/bulk":
		action := strings.TrimSpace(r.PostForm.Get("action"))
		var ids []int64
		for _, raw := range r.PostForm["product_ids"] {
			for _, part := range strings.Split(raw, ",") {
				if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id > 0 {
					ids = append(ids, id)
				}
			}
		}
		outcomes, err := studio.BulkUpdateProducts(r.Context(), userID, ids, action)
		if err != nil || len(outcomes) == 0 {
			redirectWithError(w, r, "/seller-admin/products", "Select at least one eligible product for that bulk action.")
			return true
		}
		var msg string
		if action == "archive" {
			msg = fmt.Sprintf("Archived %d listing(s).", outcomes["archived"])
		} else if action == "submit" {
			msg = fmt.Sprintf("Submitted %d listing(s) for review.", outcomes["pending_review"])
		} else if action == "restore" {
			msg = fmt.Sprintf("Restored to shop: %d. Restored as drafts: %d.", outcomes["approved"], outcomes["draft"])
		}
		http.Redirect(w, r, "/seller-admin/products?notice="+url.QueryEscape(msg), http.StatusSeeOther)

	case "/seller-admin/orders/decision":
		number := strings.TrimSpace(r.PostForm.Get("order_number"))
		decision := strings.TrimSpace(r.PostForm.Get("decision"))
		revision, _ := strconv.ParseInt(r.PostForm.Get("revision"), 10, 64)
		returnTo := safeSellerReturnPath(r.PostForm.Get("return_to"), "/seller-admin/orders")
		if number == "" {
			redirectWithError(w, r, returnTo, "Order reference is missing.")
			return true
		}
		repo := postgres.NewMarketplaceRepository(h.pool)
		var cmd ports.MarketplaceCommand
		var successMsg string
		switch decision {
		case "accept_with_pickup":
			addrID, _ := strconv.ParseInt(r.PostForm.Get("pickup_address_id"), 10, 64)
			cmd = ports.MarketplaceCommand{
				Action:            "accept_with_pickup",
				Number:            number,
				SellerID:          sellerID,
				Revision:          revision,
				PickupAddressID:   addrID,
				PickupEdited:      r.PostForm.Get("pickup_edited") == "1" || r.PostForm.Get("pickup_edited") == "true",
				PickupLabel:       r.PostForm.Get("pickup_label"),
				PickupContactName: r.PostForm.Get("pickup_contact_name"),
				PickupPhone:       r.PostForm.Get("pickup_phone"),
				PickupLine1:       r.PostForm.Get("pickup_line1"),
				PickupLine2:       r.PostForm.Get("pickup_line2"),
				PickupCity:        r.PostForm.Get("pickup_city"),
				PickupState:       r.PostForm.Get("pickup_state"),
				PickupPostalCode:  r.PostForm.Get("pickup_postal_code"),
				SavePickupAddress: r.PostForm.Get("save_pickup_address") == "1" || r.PostForm.Get("save_pickup_address") == "on",
			}
			successMsg = "Order " + number + " accepted and pickup address locked."
		case "reject_order":
			cmd = ports.MarketplaceCommand{
				Action:   "reject_order",
				Number:   number,
				SellerID: sellerID,
				Revision: revision,
				Reason:   firstNonBlank(r.PostForm.Get("rejection_reason"), r.PostForm.Get("reason")),
			}
			successMsg = "Order " + number + " cancelled and customer refund queued."
		case "pack", "ready", "quick_pack":
			cmd = ports.MarketplaceCommand{
				Action:   decision,
				Number:   number,
				SellerID: sellerID,
				Revision: revision,
				Key:      fmt.Sprintf("%s-%s-%d", decision, number, time.Now().UnixNano()),
			}
			successMsg = "Order " + number + " stage updated."
		case "shiprocket_retry":
			pkgID, _ := strconv.ParseInt(r.PostForm.Get("package_id"), 10, 64)
			if pkgID <= 0 {
				redirectWithError(w, r, returnTo, "No failed shipment package found to retry.")
				return true
			}
			cmd = ports.MarketplaceCommand{
				Action:    "retry_package",
				Number:    number,
				SellerID:  sellerID,
				PackageID: pkgID,
				Key:       fmt.Sprintf("retry-%d-%d", pkgID, time.Now().UnixNano()),
			}
			successMsg = "Courier booking retry queued for " + number + "."
		default:
			redirectWithError(w, r, returnTo, "Unsupported order action.")
			return true
		}

		if err := repo.Act(r.Context(), userID, cmd); err != nil {
			if r.Header.Get("X-UI-Form") == "true" {
				code := http.StatusUnprocessableEntity
				if errors.Is(err, ports.ErrFulfillmentConflict) {
					code = http.StatusConflict
				}
				http.Error(w, sellerOrderActionErrorText(err, decision), code)
				return true
			}
			redirectWithError(w, r, returnTo, sellerOrderActionErrorText(err, decision))
			return true
		}
		if decision == "pack" {
			returnTo = canonicalCommerceURL("seller", number, "packages")
		}
		sep := "?"
		if strings.Contains(returnTo, "?") {
			sep = "&"
		}
		http.Redirect(w, r, returnTo+sep+"notice="+url.QueryEscape(successMsg), http.StatusSeeOther)

	case "/seller-admin/settings/business":
		err := studio.UpdateSellerBusinessProfile(
			r.Context(), userID,
			r.PostForm.Get("seller_type"),
			r.PostForm.Get("business_registered") == "yes" || r.PostForm.Get("business_registered") == "on" || r.PostForm.Get("business_registered") == "true",
			r.PostForm.Get("gst_registered") == "yes" || r.PostForm.Get("gst_registered") == "on" || r.PostForm.Get("gst_registered") == "true",
			r.PostForm.Get("legal_name"),
			r.PostForm.Get("gstin"),
			r.PostForm.Get("reason"),
		)
		if err != nil {
			message, status := "Could not save business details. Try again.", http.StatusServiceUnavailable
			if errors.Is(err, ports.ErrShippingInput) {
				message, status = "Enter a valid 15-character GSTIN.", http.StatusUnprocessableEntity
			}
			sellerPreferencesSaveError(w, r, "business", message, status)
			return true
		}
		http.Redirect(w, r, "/seller-admin/settings?tab=business&notice="+url.QueryEscape("Business and GST details saved."), http.StatusSeeOther)

	case "/seller-admin/settings/bank":
		_, err := studio.SaveSellerBankAccount(r.Context(), userID, domaincommerce.SellerBankAccountInput{
			AccountHolderName: r.PostForm.Get("account_holder_name"),
			AccountNumber:     r.PostForm.Get("account_number"),
			IFSCCode:          r.PostForm.Get("ifsc_code"),
			BankName:          r.PostForm.Get("bank_name"),
			BranchName:        r.PostForm.Get("branch_name"),
			AccountType:       r.PostForm.Get("account_type"),
			UPIID:             r.PostForm.Get("upi_id"),
		})
		if err != nil {
			redirectWithError(w, r, "/seller-admin/settings?tab=payments", "Enter a valid 9–18 digit bank account number and 11-character IFSC code (e.g. SBIN0001234).")
			return true
		}
		http.Redirect(w, r, "/seller-admin/settings?tab=payments&notice="+url.QueryEscape("Bank payout account saved and queued for verification."), http.StatusSeeOther)

	case "/seller-admin/settings/addresses":
		addrID, _ := strconv.ParseInt(r.PostForm.Get("address_id"), 10, 64)
		_, err := studio.SaveSellerAddress(r.Context(), userID, domaincommerce.SellerAddress{
			ID:          addrID,
			Label:       r.PostForm.Get("label"),
			Kind:        r.PostForm.Get("kind"),
			ContactName: r.PostForm.Get("contact_name"),
			Phone:       r.PostForm.Get("phone"),
			Line1:       r.PostForm.Get("line1"),
			Line2:       r.PostForm.Get("line2"),
			City:        r.PostForm.Get("city"),
			State:       r.PostForm.Get("state"),
			PostalCode:  r.PostForm.Get("postal_code"),
			IsDefault:   r.PostForm.Get("is_default") == "1" || r.PostForm.Get("is_default") == "on" || r.PostForm.Get("is_default") == "true",
		})
		if err != nil {
			redirectWithError(w, r, "/seller-admin/settings?tab=addresses", "Enter a valid studio/pickup address with a 6-digit Indian PIN code.")
			return true
		}
		http.Redirect(w, r, "/seller-admin/settings?tab=addresses&notice="+url.QueryEscape("Studio & pickup address saved."), http.StatusSeeOther)

	case "/seller-admin/settings/addresses/delete":
		addrID, _ := strconv.ParseInt(r.PostForm.Get("address_id"), 10, 64)
		if err := studio.DeleteSellerAddress(r.Context(), userID, addrID); err != nil {
			redirectWithError(w, r, "/seller-admin/settings?tab=addresses", "Could not remove that saved address.")
			return true
		}
		http.Redirect(w, r, "/seller-admin/settings?tab=addresses&notice="+url.QueryEscape("Address removed."), http.StatusSeeOther)

	case "/seller-admin/settings/notifications":
		err := studio.SaveSellerNotificationPrefs(r.Context(), userID, domaincommerce.SellerNotificationPrefs{
			OrderUpdates:  r.PostForm.Get("order_updates") == "on" || r.PostForm.Get("order_updates") == "1",
			MakerMessages: r.PostForm.Get("maker_messages") == "on" || r.PostForm.Get("maker_messages") == "1",
			MakerStories:  r.PostForm.Get("maker_stories") == "on" || r.PostForm.Get("maker_stories") == "1",
		})
		if err != nil {
			sellerPreferencesSaveError(w, r, "notifications", "Could not save notification preferences. Try again.", http.StatusServiceUnavailable)
			return true
		}
		http.Redirect(w, r, "/seller-admin/settings?tab=notifications&notice="+url.QueryEscape("Notification preferences saved."), http.StatusSeeOther)
	}
	return true
}

func sellerOrderActionErrorText(err error, decision string) string {
	switch {
	case errors.Is(err, ports.ErrFulfillmentConflict):
		return "Order was updated in another session. Reload to verify the current stage."
	case errors.Is(err, ports.ErrInvalidState):
		return "This order has already progressed past that stage."
	case errors.Is(err, ports.ErrShippingInput):
		if decision == "reject_order" {
			return "Enter a clear cancellation reason (at least 4 characters) before rejecting."
		}
		return "Confirm a valid 6-digit Indian pickup PIN code and studio address before accepting."
	default:
		return "Could not update order stage. Try again."
	}
}

func safeSellerReturnPath(raw, fallback string) string {
	clean := strings.TrimSpace(raw)
	if strings.HasPrefix(clean, "/seller-admin") {
		return clean
	}
	return fallback
}

func sellerPreferencesSaveError(w http.ResponseWriter, r *http.Request, tab, message string, status int) {
	if r.Header.Get("X-UI-Form") == "true" {
		http.Error(w, message, status)
		return
	}
	redirectWithError(w, r, "/seller-admin/settings?tab="+tab, message)
}

func redirectWithError(w http.ResponseWriter, r *http.Request, target, msg string) {
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	http.Redirect(w, r, target+sep+"error="+url.QueryEscape(msg), http.StatusSeeOther)
}

func sellerOrderPeriod(r *http.Request) string {
	switch strings.TrimSpace(r.URL.Query().Get("period")) {
	case "today", "7d", "30d":
		return strings.TrimSpace(r.URL.Query().Get("period"))
	default:
		return ""
	}
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (h *LivePortalHandler) enrichSellerStudioPage(r *http.Request, page *viewmodels.SellerAdminPage, sellerID, userID int64, isOwner bool) {
	if h.pool == nil {
		return
	}
	page.CommissionRateLabel = "9%"
	page.ViewMode = "list"
	if r.URL.Query().Get("view") == "grid" {
		page.ViewMode = "grid"
	}
	page.Period = strings.TrimSpace(r.URL.Query().Get("period"))
	page.EarningsTab = strings.TrimSpace(r.URL.Query().Get("tab"))
	page.SettingsTab = strings.TrimSpace(r.URL.Query().Get("tab"))
	if page.Notice == "" {
		page.Notice = strings.TrimSpace(r.URL.Query().Get("error"))
		if page.Notice != "" {
			page.ProfileError = page.Notice
			page.Notice = ""
		}
	}
	if page.ProfileError == "" {
		page.ProfileError = strings.TrimSpace(r.URL.Query().Get("error"))
	}

	if sellerID <= 0 {
		return
	}
	studio := postgres.NewSellerStudioRepository(h.pool)

	switch page.Active {
	case "", "dashboard":
		page.Title = "Control Center"
		page.Subtitle = "Run, grow and automate your craft business — all in one place."
		page.OwnContentHeading = true
		h.loadSellerProductCounts(r, page, sellerID)
		h.loadSellerOrderCounts(r, page, sellerID)
		h.loadSellerBankAccount(r, page, studio, sellerID)
		h.loadSellerControlMetrics(r, page, studio, sellerID)
		page.TodayOrders = h.sellerTodayOrders(r, sellerID)
		h.enrichOrdersMetadata(r, page.TodayOrders, sellerID)
	case "products":
		page.Title = "My Products"
		page.Subtitle = "Manage your product listings, craft attributes, drafts, and approvals."
	case "orders":
		page.Title = "Orders & Fulfilment"
		page.Subtitle = "Accept orders with verified pickup confirmation, pack, and ship."
		h.loadSellerOrderCounts(r, page, sellerID)
		h.enrichOrdersMetadata(r, page.Orders, sellerID)
		h.loadSellerAddresses(r, page, studio, sellerID)
	case "earnings":
		page.Title = "Earnings & Payouts"
		page.Subtitle = "Track sales, transparent 9% marketplace fees, and payout settlements."
		h.loadSellerBankAccount(r, page, studio, sellerID)
		h.loadSellerControlMetrics(r, page, studio, sellerID)
		h.enrichEarningsPage(r, page, sellerID)
	case "analytics":
		page.Title = "Analytics"
		page.Subtitle = "Understand your performance and grow your craft sales."
		h.enrichAnalyticsPage(r, page, studio, sellerID)
	case "storefront":
		page.Title = "My Storefront"
		page.Subtitle = "Preview, customize and manage your public artisan shop."
		h.enrichStorefrontPage(r, page, studio, sellerID)
	case "settings":
		page.Title = "Account"
		page.Subtitle = "Manage your shop and your personal account in one place."
		h.enrichSettingsPage(r, page, sellerID, userID, isOwner)
	}
}

func (h *LivePortalHandler) loadSellerProductCounts(r *http.Request, page *viewmodels.SellerAdminPage, sellerID int64) {
	_ = h.pool.QueryRow(r.Context(), `
		SELECT
			COUNT(*) FILTER (WHERE p.status <> 'archived'),
			COUNT(*) FILTER (WHERE p.status = 'approved'),
			COUNT(*) FILTER (WHERE p.status = 'draft'),
			COUNT(*) FILTER (WHERE p.status = 'pending_review'),
			COUNT(*) FILTER (WHERE p.status = 'archived'),
			COUNT(*) FILTER (WHERE p.status = 'approved' AND COALESCE((SELECT SUM(st.available_quantity) FROM product_variants pv JOIN inventory_stock st ON st.variant_id=pv.id WHERE pv.product_id=p.id AND pv.status='active'),0) <= 0),
			COUNT(*) FILTER (WHERE p.status = 'approved' AND COALESCE((SELECT SUM(st.available_quantity) FROM product_variants pv JOIN inventory_stock st ON st.variant_id=pv.id WHERE pv.product_id=p.id AND pv.status='active'),0) BETWEEN 1 AND 5)
		FROM products p WHERE p.seller_id = $1 AND p.listing_removed_at IS NULL`, sellerID).Scan(
		&page.ProductsAllCount, &page.ProductsActiveCount, &page.ProductsDraftCount, &page.ProductsReviewCount,
		&page.ProductsArchivedCount, &page.ProductsOutCount, &page.ProductsLowStockCount,
	)
}

func (h *LivePortalHandler) loadSellerOrderCounts(r *http.Request, page *viewmodels.SellerAdminPage, sellerID int64) {
	_ = h.pool.QueryRow(r.Context(), `
		SELECT
			COUNT(*) FILTER (WHERE sf.lifecycle_status = 'new'),
			COUNT(*) FILTER (WHERE sf.lifecycle_status = 'accepted'),
			COUNT(*) FILTER (WHERE sf.lifecycle_status = 'packing'),
			COUNT(*) FILTER (WHERE sf.lifecycle_status = 'ready_to_ship'),
			COUNT(*) FILTER (WHERE sf.lifecycle_status = 'shipped'),
			COUNT(*) FILTER (WHERE sf.lifecycle_status = 'delivered'),
			COUNT(*) FILTER (WHERE sf.lifecycle_status = 'cancelled')
		FROM seller_fulfillments sf
		JOIN orders o ON o.id = sf.order_id
		WHERE sf.seller_id = $1 AND o.status IN ('paid','confirmed','packed','shipped','delivered','cancelled','refunded','processing')`, sellerID).Scan(
		&page.OrdersNewCount, &page.OrdersAcceptedCount, &page.OrdersPackingCount,
		&page.OrdersReadyCount, &page.OrdersShippedCount, &page.OrdersDeliveredCount, &page.OrdersCancelledCount,
	)
	page.OrdersBadgeCount = page.OrdersNewCount + page.OrdersAcceptedCount + page.OrdersPackingCount + page.OrdersReadyCount
}

func (h *LivePortalHandler) loadSellerControlMetrics(r *http.Request, page *viewmodels.SellerAdminPage, studio *postgres.SellerStudioRepository, sellerID int64) {
	if metrics, err := studio.SellerControlMetrics(r.Context(), sellerID); err == nil {
		completed := 0
		for _, done := range []bool{metrics.ShopProfileDone, metrics.AddressesDone, metrics.BankDone, metrics.FirstProductDone, metrics.FirstOrderFulfilled} {
			if done {
				completed++
			}
		}
		page.Checklist = viewmodels.SellerStudioChecklist{
			ShopProfileDone:     metrics.ShopProfileDone,
			AddressesDone:       metrics.AddressesDone,
			BankDone:            metrics.BankDone,
			FirstProductDone:    metrics.FirstProductDone,
			FirstOrderFulfilled: metrics.FirstOrderFulfilled,
			CompletedSteps:      completed,
			TotalSteps:          5,
		}
		page.ActionConfirmCount = metrics.ConfirmCount
		page.ActionPackCount = metrics.PackCount
		page.ActionPickupCount = metrics.PickupCount
		page.OrdersTodayCount = metrics.OrdersTodayCount
		page.EligiblePayoutRupees = formatIndianRupees(metrics.EligiblePayoutCents)
		page.OnHoldPayoutRupees = formatIndianRupees(metrics.OnHoldPayoutCents)
		page.UnderReviewPayoutRupees = formatIndianRupees(metrics.UnderReviewPayoutCents)
		page.PendingBatchRupees = formatIndianRupees(metrics.PendingBatchCents)
		page.PendingPayoutRupees = formatIndianRupees(metrics.PendingPayoutCents)
		page.ApprovedPayoutRupees = formatIndianRupees(metrics.ApprovedPayoutCents)
		page.PaidPayoutRupees = formatIndianRupees(metrics.PaidPayoutCents)
		page.NextPayoutDate = metrics.NextPayoutDate
		if metrics.BankStatus != "" {
			page.BankStatus = metrics.BankStatus
		}
		if page.TotalSalesRupees == "" {
			page.TotalSalesRupees = formatIndianRupees(metrics.WeeklySalesCents)
		}
		page.SalesTrend = toSalesPoints(metrics.WeeklyPoints)
	}
}

func (h *LivePortalHandler) loadSellerAddresses(r *http.Request, page *viewmodels.SellerAdminPage, studio *postgres.SellerStudioRepository, sellerID int64) {
	if addrs, err := studio.ListSellerAddresses(r.Context(), sellerID); err == nil {
		page.SellerAddresses = make([]viewmodels.SellerAddressView, 0, len(addrs))
		for _, a := range addrs {
			summary := strings.Trim(strings.Join([]string{a.Line1, a.City, a.State + " " + a.PostalCode}, ", "), ", ")
			page.SellerAddresses = append(page.SellerAddresses, viewmodels.SellerAddressView{
				ID: a.ID, Label: a.Label, Kind: a.Kind, ContactName: a.ContactName, Phone: a.Phone,
				Line1: a.Line1, Line2: a.Line2, City: a.City, State: a.State, PostalCode: a.PostalCode,
				IsDefault: a.IsDefault, Summary: summary,
			})
		}
	}
}

func (h *LivePortalHandler) loadSellerBankAccount(r *http.Request, page *viewmodels.SellerAdminPage, studio *postgres.SellerStudioRepository, sellerID int64) {
	page.BankStatus = "missing"
	if bank, err := studio.GetSellerBankAccount(r.Context(), sellerID); err == nil && bank != nil {
		status := strings.TrimSpace(bank.VerificationStatus)
		if status == "" {
			status = "pending"
		}
		page.BankStatus = status
		page.BankAccount = &viewmodels.SellerBankView{
			ID: bank.ID, AccountHolderName: bank.AccountHolderName,
			AccountNumberMask: "•••• " + bank.AccountNumberLast4, IFSCCode: bank.IFSCCode,
			BankName: bank.BankName, BranchName: bank.BranchName, AccountType: bank.AccountType,
			UPIID: bank.UPIID, VerificationStatus: status,
			Verified: status == "verified",
		}
	}
}

func toSalesPoints(buckets []domaincommerce.SellerSalesBucket) []viewmodels.SellerSalesPoint {
	var maxCents int64
	for _, b := range buckets {
		if b.RevenueCents > maxCents {
			maxCents = b.RevenueCents
		}
	}
	points := make([]viewmodels.SellerSalesPoint, 0, len(buckets))
	for _, b := range buckets {
		pct := 0.0
		if maxCents > 0 {
			pct = (float64(b.RevenueCents) / float64(maxCents)) * 100
		}
		points = append(points, viewmodels.SellerSalesPoint{
			Label:         b.Label,
			DateISO:       b.DateISO,
			GrossRupees:   formatIndianRupees(b.RevenueCents),
			NetRupees:     formatIndianRupees((b.RevenueCents * 91) / 100),
			RevenueCents:  b.RevenueCents,
			OrderCount:    b.OrderCount,
			HeightPercent: pct,
		})
	}
	return points
}

func (h *LivePortalHandler) sellerTodayOrders(r *http.Request, sellerID int64) []viewmodels.SellerAdminOrder {
	rows, err := h.pool.Query(r.Context(), `
		SELECT o.order_number, to_char(o.created_at AT TIME ZONE 'Asia/Kolkata','DD Mon, HH12:MI AM'),
		       u.display_name, COUNT(oi.id), SUM(oi.line_total_cents - COALESCE(oi.allocated_discount_cents,0)),
		       COALESCE(sf.lifecycle_status,'new'), COALESCE(sf.revision,0)
		FROM orders o
		JOIN users u ON u.id = o.user_id
		JOIN order_items oi ON oi.order_id = o.id AND oi.seller_id = $1
		LEFT JOIN seller_fulfillments sf ON sf.order_id = o.id AND sf.seller_id = $1
		WHERE o.status IN ('paid','confirmed','packed','shipped','delivered')
		  AND (o.created_at AT TIME ZONE 'Asia/Kolkata')::date = (NOW() AT TIME ZONE 'Asia/Kolkata')::date
		GROUP BY o.id, o.order_number, o.created_at, u.display_name, sf.lifecycle_status, sf.revision
		ORDER BY o.created_at DESC LIMIT 8`, sellerID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []viewmodels.SellerAdminOrder
	for rows.Next() {
		var item viewmodels.SellerAdminOrder
		var count int
		var val, rev int64
		var rawStatus string
		if rows.Scan(&item.Number, &item.CreatedTime, &item.Customer, &count, &val, &rawStatus, &rev) == nil {
			item.SellerID = strconv.FormatInt(sellerID, 10)
			item.ItemCount = count
			item.Items = fmt.Sprintf("%d item(s)", count)
			item.Value = formatIndianRupees(val)
			item.RawStatus = rawStatus
			item.Status = strings.ReplaceAll(strings.Title(strings.ReplaceAll(rawStatus, "_", " ")), "To", "to")
			item.Revision = strconv.FormatInt(rev, 10)
			item.Date = item.CreatedTime
			item.CanConfirm = rawStatus == "new"
			item.CanPack = rawStatus == "accepted" || rawStatus == "packing"
			list = append(list, item)
		}
	}
	return list
}

func (h *LivePortalHandler) enrichOrdersMetadata(r *http.Request, orders []viewmodels.SellerAdminOrder, sellerID int64) {
	if len(orders) == 0 {
		return
	}
	numbers := make([]string, 0, len(orders))
	for _, o := range orders {
		numbers = append(numbers, o.Number)
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT o.order_number,
		       COALESCE((SELECT oi.product_name FROM order_items oi WHERE oi.order_id=o.id AND oi.seller_id=$1 ORDER BY oi.id LIMIT 1), ''),
		       COALESCE((SELECT p.image_url FROM order_items oi JOIN product_variants pv ON pv.id=oi.variant_id JOIN products p ON p.id=pv.product_id WHERE oi.order_id=o.id AND oi.seller_id=$1 ORDER BY oi.id LIMIT 1), ''),
		       COALESCE((SELECT COUNT(*) FROM order_items oi WHERE oi.order_id=o.id AND oi.seller_id=$1), 0),
		       COALESCE(sf.lifecycle_status, 'new'),
		       sf.pickup_confirmed_at IS NOT NULL,
		       COALESCE(sf.pickup_edited, false),
		       sf.pickup_address_snapshot,
		       CASE WHEN d.decision='shiprocket' THEN COALESCE(NULLIF(concat_ws(' · ',
		           COALESCE(NULLIF(d.estimate->>'pickup_location',''),sp.pickup_location),
		           COALESCE(NULLIF(d.estimate->>'pickup_postal_code',''),sp.postal_code)),''),'Pickup location unavailable') ELSE '' END,
		       COALESCE(mp.id, 0),
		       COALESCE(mp.courier, ''),
		       COALESCE(mp.awb, ''),
		       COALESCE(mp.status = 'failed' OR mp.provider_status ILIKE '%fail%' OR EXISTS(SELECT 1 FROM marketplace_jobs mj WHERE mj.kind='book_package' AND mj.resource_id=mp.id AND mj.status='failed'), false)
		FROM orders o
		LEFT JOIN seller_fulfillments sf ON sf.order_id=o.id AND sf.seller_id=$1
		LEFT JOIN order_delivery_decisions d ON d.order_id=o.id AND d.seller_id=$1
		LEFT JOIN marketplace_shipping_profiles sp ON sp.seller_id=$1 AND sp.verified
		LEFT JOIN LATERAL (SELECT id, courier, awb, status, provider_status FROM marketplace_packages WHERE order_id=o.id AND seller_id=$1 AND status<>'cancelled' ORDER BY id DESC LIMIT 1) mp ON TRUE
		WHERE o.order_number = ANY($2)`, sellerID, numbers)
	if err != nil {
		return
	}
	defer rows.Close()
	type metaRow struct {
		title, image, rawStatus, courier, awb, pickupSummary, shiprocketPickup string
		itemCount                                                              int
		pkgID                                                                  int64
		pickupConfirmed, pickupEdited, shipFailed                              bool
	}
	byOrder := make(map[string]metaRow, len(numbers))
	for rows.Next() {
		var num string
		var snapRaw []byte
		var m metaRow
		if rows.Scan(&num, &m.title, &m.image, &m.itemCount, &m.rawStatus, &m.pickupConfirmed, &m.pickupEdited, &snapRaw, &m.shiprocketPickup, &m.pkgID, &m.courier, &m.awb, &m.shipFailed) == nil {
			if len(snapRaw) > 0 {
				var snap map[string]string
				if json.Unmarshal(snapRaw, &snap) == nil {
					parts := []string{}
					for _, k := range []string{"label", "city", "postal_code"} {
						if v := strings.TrimSpace(snap[k]); v != "" {
							parts = append(parts, v)
						}
					}
					m.pickupSummary = strings.Join(parts, " · ")
				}
			}
			byOrder[num] = m
		}
	}
	for i := range orders {
		m, ok := byOrder[orders[i].Number]
		if !ok {
			continue
		}
		orders[i].ProductTitle = m.title
		if orders[i].Image == "" && m.image != "" {
			orders[i].Image = m.image
		}
		orders[i].ItemCount = m.itemCount
		orders[i].RawStatus = m.rawStatus
		orders[i].PickupConfirmed = m.pickupConfirmed
		orders[i].PickupEdited = m.pickupEdited
		orders[i].PickupAddressSummary = m.pickupSummary
		orders[i].ShiprocketPickup = m.shiprocketPickup
		orders[i].PackageID = m.pkgID
		orders[i].CourierName = m.courier
		orders[i].AWBCode = m.awb
		orders[i].TrackingNumber = m.awb
		orders[i].ShiprocketFailed = m.shipFailed
		orders[i].CanConfirm = m.rawStatus == "new"
		orders[i].CanPack = m.rawStatus == "accepted" || m.rawStatus == "packing"
		orders[i].CanShip = m.rawStatus == "ready_to_ship"
	}
}

func (h *LivePortalHandler) enrichEarningsPage(r *http.Request, page *viewmodels.SellerAdminPage, sellerID int64) {
	if page.EarningsTab == "" {
		page.EarningsTab = "transactions"
	}
	if page.Period == "" {
		page.Period = "week"
	}
	fromTime, toTime := earningsPeriodBounds(r)
	var periodGross, periodFee, approvedNet, lifetimeNet int64
	_ = h.pool.QueryRow(r.Context(), `
		SELECT
			COALESCE(SUM(CASE WHEN sl.entry_type='sale' AND ($2::timestamptz IS NULL OR sl.created_at >= $2) AND ($3::timestamptz IS NULL OR sl.created_at < $3) THEN sl.gross_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sl.entry_type='sale' AND ($2::timestamptz IS NULL OR sl.created_at >= $2) AND ($3::timestamptz IS NULL OR sl.created_at < $3) THEN sl.commission_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ss.status='approved' AND ss.paid_at IS NULL THEN sl.net_cents ELSE 0 END), 0),
			COALESCE(SUM(sl.net_cents), 0)
		FROM seller_ledger sl
		LEFT JOIN seller_settlements ss ON ss.id = sl.settlement_id
		WHERE sl.seller_id = $1`, sellerID, fromTime, toTime).Scan(&periodGross, &periodFee, &approvedNet, &lifetimeNet)
	page.TotalSalesRupees = formatIndianRupees(periodGross)
	page.PlatformFeeRupees = formatIndianRupees(periodFee)
	page.ApprovedPayoutRupees = formatIndianRupees(approvedNet)
	page.LifetimeEarningsRupees = formatIndianRupees(lifetimeNet)
	if ist, err := time.LoadLocation("Asia/Kolkata"); err == nil {
		local := time.Now().In(ist)
		ahead := (int(time.Wednesday) - int(local.Weekday()) + 7) % 7
		if ahead == 0 {
			ahead = 7
		}
		page.NextPayoutDate = local.AddDate(0, 0, ahead).Format("02 Jan")
	} else {
		page.NextPayoutDate = "Next Wed"
	}

	// Enrich Ledger rows with product name, fee breakdown, and clear Approved-for-Payment vs Paid badge.
	rows, err := h.pool.Query(r.Context(), `
		SELECT COALESCE(o.order_number, 'LEDGER-'||sl.id::text),
		       sl.created_at,
		       COALESCE((SELECT oi.product_name FROM order_items oi WHERE oi.order_id=sl.order_id AND oi.seller_id=sl.seller_id ORDER BY oi.id LIMIT 1), 'Order Entry'),
		       sl.gross_cents, sl.commission_cents, COALESCE(sl.other_deductions_cents, 0), COALESCE(sl.deduction_reason, ''), sl.net_cents,
		       sl.status, COALESCE(ss.status, ''), COALESCE(ss.reference, ''), COALESCE(to_char(ss.paid_at AT TIME ZONE 'Asia/Kolkata','DD Mon YYYY'), '')
		FROM seller_ledger sl
		LEFT JOIN orders o ON o.id = sl.order_id
		LEFT JOIN seller_settlements ss ON ss.id = sl.settlement_id
		WHERE sl.seller_id = $1
		  AND ($2::timestamptz IS NULL OR sl.created_at >= $2)
		  AND ($3::timestamptz IS NULL OR sl.created_at < $3)
		ORDER BY sl.id DESC LIMIT 100`, sellerID, fromTime, toTime)
	if err == nil {
		defer rows.Close()
		var enriched []viewmodels.SellerAdminLedger
		for rows.Next() {
			var orderNo, prodName, reason, lStatus, sStatus, ref, settledDate string
			var created time.Time
			var gross, fee, other, net int64
			if rows.Scan(&orderNo, &created, &prodName, &gross, &fee, &other, &reason, &net, &lStatus, &sStatus, &ref, &settledDate) == nil {
				raw := "pending"
				label := "Pending"
				switch {
				case lStatus == "settled" || sStatus == "paid":
					raw, label = "paid", "Paid"
				case sStatus == "approved":
					raw, label = "approved_for_payment", "Approved for Payment"
				case sStatus == "failed":
					raw, label = "failed", "Failed"
				case sStatus == "held" || sStatus == "on_hold":
					raw, label = "on_hold", "On Hold"
				}
				enriched = append(enriched, viewmodels.SellerAdminLedger{
					Number:                orderNo,
					OrderNumber:           orderNo,
					ProductTitle:          prodName,
					Date:                  created.Format("02 Jan"),
					Sale:                  formatIndianRupees(gross),
					Commission:            formatIndianRupees(fee),
					CommissionRupees:      formatIndianRupees(fee),
					OtherDeductionsRupees: formatIndianRupees(other),
					DeductionReason:       reason,
					Adjustments:           formatIndianRupees(other),
					Net:                   formatIndianRupees(net),
					Status:                label,
					RawStatus:             raw,
					PayoutRef:             ref,
					SettledDate:           settledDate,
					GrossCents:            gross,
					CommissionCents:       fee,
					OtherDeductionsCents:  other,
					NetCents:              net,
				})
			}
		}
		page.Ledger = enriched
	}
	for i := range page.Settlements {
		switch page.Settlements[i].Status {
		case "approved":
			page.Settlements[i].RawStatus = "approved_for_payment"
			page.Settlements[i].Status = "Approved for Payment"
		case "paid":
			page.Settlements[i].RawStatus = "paid"
			page.Settlements[i].Status = "Paid"
		case "failed":
			page.Settlements[i].RawStatus = "failed"
			page.Settlements[i].Status = "Failed"
		default:
			page.Settlements[i].RawStatus = page.Settlements[i].Status
		}
	}
}

func (h *LivePortalHandler) enrichAnalyticsPage(r *http.Request, page *viewmodels.SellerAdminPage, studio *postgres.SellerStudioRepository, sellerID int64) {
	if page.Period == "" {
		page.Period = "30d"
	}
	report, err := studio.SellerAnalyticsReport(r.Context(), sellerID, page.Period)
	if err != nil {
		return
	}
	page.SalesTrend = toSalesPoints(report.Buckets)
	page.AnalyticsMaxRupees = formatIndianRupees(report.MaxBucketCents)
	revDelta, revPos := formatDeltaPercent(report.RevenueCents, report.PrevRevenue)
	ordDelta, ordPos := formatDeltaPercent(int64(report.OrdersCount), int64(report.PrevOrders))
	ratingVal := "New"
	ratingSub := "No published reviews yet"
	if report.ReviewCount > 0 {
		ratingVal = fmt.Sprintf("%.1f ★", report.AvgRating)
		ratingSub = fmt.Sprintf("(%d reviews)", report.ReviewCount)
	}
	page.AnalyticsKPIs = []viewmodels.SellerAnalyticsKPI{
		{Label: "Revenue", Value: formatIndianRupees(report.RevenueCents), DeltaText: revDelta, DeltaPositive: revPos, Sublabel: "Paid & confirmed sales"},
		{Label: "Orders", Value: strconv.Itoa(report.OrdersCount), DeltaText: ordDelta, DeltaPositive: ordPos, Sublabel: "Seller fulfillments"},
		{Label: "Avg. Order Value", Value: formatIndianRupees(report.AvgOrderCents), DeltaText: "Per order", DeltaPositive: true, Sublabel: "Realized average"},
		{Label: "Avg. Rating", Value: ratingVal, DeltaText: ratingSub, DeltaPositive: report.AvgRating >= 4.0, Sublabel: "Customer reviews"},
	}
}

func (h *LivePortalHandler) enrichStorefrontPage(r *http.Request, page *viewmodels.SellerAdminPage, studio *postgres.SellerStudioRepository, sellerID int64) {
	if bp, err := studio.GetExtendedSellerProfile(r.Context(), sellerID); err == nil {
		page.SellerName = bp.DisplayName
		page.PublicLocation = bp.PublicLocation
		page.PublicStory = bp.PublicStory
		page.PublicTechnique = bp.PublicTechnique
		page.CraftSpecialties = bp.CraftSpecialties
	}
	var rating float64
	var reviews int
	_ = h.pool.QueryRow(r.Context(), `
		SELECT COALESCE(AVG(pr.rating), 0)::float8, COUNT(*)
		FROM product_reviews pr
		JOIN products p ON p.id = pr.product_id
		WHERE p.seller_id = $1 AND pr.status = 'published'`, sellerID).Scan(&rating, &reviews)
	if reviews > 0 {
		page.StorefrontRating = fmt.Sprintf("%.1f", rating)
	} else {
		page.StorefrontRating = "New"
	}
	page.StorefrontReviewCount = reviews

	colRows, err := h.pool.Query(r.Context(), `SELECT DISTINCT c.name FROM products p JOIN categories c ON c.slug=p.category_slug WHERE p.seller_id=$1 AND p.status='approved' ORDER BY c.name`, sellerID)
	if err == nil {
		defer colRows.Close()
		for colRows.Next() {
			var name string
			if colRows.Scan(&name) == nil {
				page.StorefrontCollections = append(page.StorefrontCollections, name)
			}
		}
	}
}

func (h *LivePortalHandler) enrichSettingsPage(r *http.Request, page *viewmodels.SellerAdminPage, sellerID, userID int64, isOwner bool) {
	if page.SettingsTab == "" {
		page.SettingsTab = "profile"
	}
	page.AllCraftOptions = []string{"Ceramics", "Pottery", "Handloom", "Sarees", "Block Print", "Brassware", "Woodcraft", "Terracotta", "Jewellery", "Home Decor", "Hand-painted", "Natural Dye"}
	if !isOwner {
		return
	}
	var orderUpdates, makerMessages, makerStories, hasPublished bool
	if err := h.pool.QueryRow(r.Context(), `
		SELECT COALESCE(s.public_location,''), COALESCE(s.public_story,''), COALESCE(s.public_technique,''), COALESCE(s.public_portrait,''),
		       COALESCE(s.seller_type,'individual'), s.business_registered, s.gst_registered, COALESCE(s.legal_name,''), COALESCE(s.gstin,''),
		       COALESCE(s.craft_specialties, '{}'::text[]), COALESCE(u.phone,''), u.phone_verified_at IS NOT NULL,
		       COALESCE(u.whatsapp_same_as_phone,true), COALESCE(u.whatsapp_phone,''),
		       COALESCE(np.order_updates,true), COALESCE(np.maker_messages,true), COALESCE(np.maker_stories,false),
		       EXISTS(SELECT 1 FROM products p WHERE p.seller_id=s.id AND p.status='approved')
		FROM sellers s
		JOIN users u ON u.id = s.owner_user_id
		LEFT JOIN notification_preferences np ON np.user_id = $2
		WHERE s.id = $1`, sellerID, userID).Scan(
		&page.PublicLocation, &page.PublicStory, &page.PublicTechnique, &page.PublicPortrait,
		&page.SellerType, &page.BusinessRegistered, &page.GSTRegistered, &page.LegalName, &page.GSTIN,
		&page.CraftSpecialties, &page.UserPhone, &page.PhoneVerified, &page.WhatsAppSameAsPhone, &page.WhatsAppPhone,
		&orderUpdates, &makerMessages, &makerStories, &hasPublished,
	); err == nil {
		page.NotifyNewOrderEmail = orderUpdates
		page.NotifyNewOrderWhatsApp = makerMessages
		page.NotifyLowStock = orderUpdates
		page.NotifyPayout = orderUpdates
		page.NotifyMarketing = makerStories
		if page.SellerStatus == "active" && hasPublished {
			page.StorefrontURL = "/makers/" + liveSlug(page.SellerName)
		}
	}

	var addrRaw, bankRaw []byte
	if err := h.pool.QueryRow(r.Context(), `
		SELECT
			COALESCE((SELECT json_agg(row_to_json(a) ORDER BY a.is_default DESC, a.id ASC)
				FROM (SELECT id, label, address_type AS kind, contact_name, phone, line1, line2, city, state, postal_code, is_default
				      FROM seller_addresses WHERE seller_id=$1 AND active=true) a), '[]'::json),
			COALESCE((SELECT row_to_json(b)
				FROM (SELECT id, account_holder AS account_holder_name, account_last4 AS account_number_last4, ifsc AS ifsc_code, bank_name, ''::text AS branch_name, 'savings'::text AS account_type, upi_id, verification_status
				      FROM seller_bank_accounts WHERE seller_id=$1 LIMIT 1) b), 'null'::json)`, sellerID).Scan(&addrRaw, &bankRaw); err == nil {
		var addrs []struct {
			ID          int64  `json:"id"`
			Label       string `json:"label"`
			Kind        string `json:"kind"`
			ContactName string `json:"contact_name"`
			Phone       string `json:"phone"`
			Line1       string `json:"line1"`
			Line2       string `json:"line2"`
			City        string `json:"city"`
			State       string `json:"state"`
			PostalCode  string `json:"postal_code"`
			IsDefault   bool   `json:"is_default"`
		}
		if len(addrRaw) > 0 && json.Unmarshal(addrRaw, &addrs) == nil {
			page.SellerAddresses = make([]viewmodels.SellerAddressView, 0, len(addrs))
			for _, a := range addrs {
				summary := strings.Trim(strings.Join([]string{a.Line1, a.City, a.State + " " + a.PostalCode}, ", "), ", ")
				page.SellerAddresses = append(page.SellerAddresses, viewmodels.SellerAddressView{
					ID: a.ID, Label: a.Label, Kind: a.Kind, ContactName: a.ContactName, Phone: a.Phone,
					Line1: a.Line1, Line2: a.Line2, City: a.City, State: a.State, PostalCode: a.PostalCode,
					IsDefault: a.IsDefault, Summary: summary,
				})
			}
		}
		var b struct {
			ID                 int64  `json:"id"`
			AccountHolderName  string `json:"account_holder_name"`
			AccountNumberLast4 string `json:"account_number_last4"`
			IFSCCode           string `json:"ifsc_code"`
			BankName           string `json:"bank_name"`
			BranchName         string `json:"branch_name"`
			AccountType        string `json:"account_type"`
			UPIID              string `json:"upi_id"`
			VerificationStatus string `json:"verification_status"`
		}
		page.BankStatus = "missing"
		if len(bankRaw) > 0 && string(bankRaw) != "null" && json.Unmarshal(bankRaw, &b) == nil && b.ID > 0 {
			status := strings.TrimSpace(b.VerificationStatus)
			if status == "" {
				status = "pending"
			}
			page.BankStatus = status
			page.BankAccount = &viewmodels.SellerBankView{
				ID: b.ID, AccountHolderName: b.AccountHolderName,
				AccountNumberMask: "•••• " + b.AccountNumberLast4, IFSCCode: b.IFSCCode,
				BankName: b.BankName, BranchName: b.BranchName, AccountType: b.AccountType,
				UPIID: b.UPIID, VerificationStatus: status,
				Verified: status == "verified",
			}
		}
	}
}

func (h *LivePortalHandler) enrichSellerProductForm(r *http.Request, form *viewmodels.SellerProductForm, productID int64) {
	if h.pool == nil || form == nil {
		return
	}
	studio := postgres.NewSellerStudioRepository(h.pool)
	if schemas, err := studio.ListCategorySchemas(r.Context()); err == nil {
		form.CategorySchemas = make([]viewmodels.CategoryAttributeOption, 0, len(schemas))
		for _, s := range schemas {
			fields := make([]viewmodels.CategoryAttributeField, 0, len(s.Fields))
			for _, f := range s.Fields {
				fields = append(fields, viewmodels.CategoryAttributeField{
					Key: f.Key, Label: f.Label, Type: f.Type,
					Options: f.Options, Required: f.Required, Placeholder: f.Placeholder,
				})
			}
			form.CategorySchemas = append(form.CategorySchemas, viewmodels.CategoryAttributeOption{
				Slug: s.CategorySlug, Label: s.CategoryName, ProductTypes: s.ProductTypes, Fields: fields,
			})
		}
	}
	form.AutoSaveEndpoint = "/api/v1/seller/products/autosave"
	form.ReorderEndpoint = "/api/v1/seller/products/media-reorder"
	form.PrimaryEndpoint = "/api/v1/seller/products/media-primary"
	if productID <= 0 && strings.TrimSpace(form.ID) != "" {
		productID, _ = strconv.ParseInt(strings.TrimSpace(form.ID), 10, 64)
	}
	if productID > 0 {
		var ptype string
		var raw []byte
		if err := h.pool.QueryRow(r.Context(), `SELECT COALESCE(product_type,''), COALESCE(craft_attributes,'{}'::jsonb) FROM products WHERE id=$1`, productID).Scan(&ptype, &raw); err == nil {
			form.ProductType = ptype
			if len(raw) > 0 {
				var attrs map[string]string
				if json.Unmarshal(raw, &attrs) == nil {
					form.CraftAttributes = attrs
				}
			}
		}
	}
}
