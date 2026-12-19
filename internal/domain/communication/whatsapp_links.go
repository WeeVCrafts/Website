package communication

import (
	"net/url"
	"strconv"
	"strings"
)

// SanitizeTemplateText validates and normalizes a WhatsApp template variable
// string so Meta Cloud API never rejects newlines, tabs, empty values, or
// more than four consecutive spaces.
func SanitizeTemplateText(raw string, maxRunes int) (string, bool) {
	if maxRunes <= 0 {
		maxRunes = 160
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	collapsed := strings.Join(strings.Fields(raw), " ")
	if collapsed == "" {
		return "", false
	}
	runes := []rune(collapsed)
	if len(runes) > maxRunes {
		collapsed = strings.TrimSpace(string(runes[:maxRunes]))
	}
	return collapsed, collapsed != ""
}

func isSellerRecipient(templateKey, eventType string) bool {
	if strings.HasPrefix(templateKey, "seller") {
		return true
	}
	if strings.HasPrefix(templateKey, "customer") || eventType == "order.confirmed_by_seller" {
		return false
	}
	return strings.HasSuffix(eventType, "_seller") || strings.HasPrefix(eventType, "seller.")
}

// DefaultWhatsAppDetails returns a concise, PII-free summary string matched
// dynamically to the recipient role templateKey and normalized eventType.
func DefaultWhatsAppDetails(templateKey, eventType, reference string) string {
	isSeller := isSellerRecipient(templateKey, eventType)
	switch eventType {
	case "order.paid":
		return "Payment verified for your order. Waiting for the maker to confirm availability and start preparing your craft."
	case "order.paid_seller":
		return "New order booked and waiting for your confirmation. Accept the order and verify pickup address in Seller Studio."
	case "order.confirmed_by_seller":
		return "Great news! Your maker confirmed the order and has started preparing your handcrafted pieces."
	case "order.review_prompt":
		return "Your order has been delivered! Share your star rating and verified review on WeevCrafts."
	case "seller.acceptance_overdue":
		return "Action overdue (24h+): please accept or update this paid order immediately in Seller Studio."
	case "package.packed":
		return "Your parcel is packed with shipping label ready and awaiting courier pickup."
	case "package.booked_seller":
		return "Courier pickup booked and label generated. Print the shipping label and record your packing video before handover."
	case "package.shipped":
		return "Courier picked up your parcel. Live tracking updates are now available in your order."
	case "package.dispatched", "package.in_transit":
		return "Your parcel has been dispatched and is on its way. Open tracking for latest delivery updates."
	case "package.out_for_delivery":
		return "Your parcel is out for delivery today. Please keep your phone reachable for courier coordination."
	case "package.delivered":
		return "Your order has been delivered! Record an unboxing video within 48h if needed and leave a rating & review on WeevCrafts."
	case "package.delivered_seller":
		return "Order delivered to the buyer. The 7-day settlement hold window for this parcel has started."
	case "package.ndr":
		if isSeller {
			return "Courier reported a delivery exception (NDR). Monitor buyer reschedule or support instructions in Packages."
		}
		return "Delivery attempt missed or needs attention. Choose a new delivery date or add instructions in WeevCrafts."
	case "package.rto":
		if isSeller {
			return "Parcel is returning to your studio (RTO). Inspect condition upon return and coordinate in Seller Studio."
		}
		return "Parcel could not be delivered and is returning to the maker. Open WeevCrafts for resolution updates."
	case "cancellation.requested":
		if isSeller {
			return "Item cancellation requested. Do not hand over the affected parcel; check pickup status in Packages."
		}
		return "Cancellation request recorded for your order. Check Returns & refunds for status updates."
	case "cancellation.completed":
		if isSeller {
			return "Item cancellation confirmed. Hold the parcel and verify updated fulfillment items in Packages."
		}
		return "Item cancellation confirmed for your order. Any eligible refund will process automatically."
	case "cancellation.rejected":
		return "Cancellation could not proceed because courier already collected the parcel. Open your order for help."
	case "refund.pending":
		return "A refund request has been created and is awaiting finance verification and processing."
	case "refund.processed":
		if isSeller {
			return "Payment provider confirmed the buyer refund. Check Seller Order Returns for updated settlement details."
		}
		return "Payment provider confirmed your refund. Your bank or UPI app may take 3-5 business days to credit."
	case "claim.requested", "return.requested":
		if isSeller {
			return "Buyer submitted a return or replacement request. Review order status in Seller Studio."
		}
		return "Return request received and queued for review. Track approval and reverse pickup updates in WeevCrafts."
	case "claim.approved", "return.approved":
		if isSeller {
			return "Return claim approved. Reverse pickup will be arranged before inspection."
		}
		return "Your return claim is approved. Reverse pickup scheduling is in progress."
	case "claim.pickup_pending":
		return "Reverse pickup is scheduled. Please keep the unused item packed with original packaging."
	case "claim.received", "return.received":
		if isSeller {
			return "Returned parcel reached studio. Record inspection findings promptly in Seller Studio."
		}
		return "Returned parcel received for inspection. Final resolution will follow shortly."
	case "claim.inspected", "return.inspected":
		if isSeller {
			return "Claim inspection recorded. If replacement was approved, pack and ship replacement from Seller Studio."
		}
		return "Return inspection recorded. Your refund, credit, or replacement is being finalized."
	case "claim.completed", "return.completed":
		if isSeller {
			return "Return or replacement claim closed and settled in Seller Studio."
		}
		return "Return claim completed. Check your order for final credit, refund, or replacement details."
	case "claim.rejected", "return.rejected":
		return "Return claim review closed without approval. Open your order for the recorded summary."
	case "settlement.paid":
		return "Weekly settlement batch marked paid. Open Seller Earnings to review your payout statement."
	case "seller.application_approved":
		return "Your WeevCrafts seller studio application is approved! Sign in to Seller Studio to list your crafts."
	case "seller.setup_approved":
		return "Your seller studio setup submission has been approved and verified for marketplace orders."
	case "seller.setup_changes_requested":
		return "Super Admin requested updates on your seller setup submission. Open Seller Studio to review the notes."
	case "seller.coordination":
		return "WeevCrafts Ops sent an order coordination update. Open Seller Support to respond privately."
	case "support.reply":
		if isSeller {
			return "WeevCrafts Ops replied to your support conversation. Sign in to Seller Support to read securely."
		}
		return "WeevCrafts Support replied to your conversation. Sign in to your Support inbox to read securely."
	}

	switch templateKey {
	case "seller_order":
		return "Order fulfillment update recorded for " + fallbackRef(reference, "your order") + ". Open Seller Studio for details."
	case "customer_order":
		return "Order status updated for " + fallbackRef(reference, "your order") + ". Open WeevCrafts for verified details."
	case "seller_support":
		return "Seller Desk update available. Sign in to Seller Studio to view and respond."
	default:
		return "Support update available. Sign in to WeevCrafts to view and reply securely."
	}
}

func fallbackRef(ref, def string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return def
	}
	return ref
}

// WhatsAppGoSlug produces a Meta-compatible URL suffix containing only
// [A-Za-z0-9._-] for dynamic Call-To-Action URL buttons pointing to /go/{{1}}.
func WhatsAppGoSlug(templateKey, eventType, reference, actionPath string) string {
	isSeller := isSellerRecipient(templateKey, eventType) || strings.HasPrefix(actionPath, "/seller-admin")
	orderNum := extractOrderSlugID(actionPath, reference)
	ticketID := extractQueryInt(actionPath, "ticket_id")
	submissionID := extractQueryInt(actionPath, "submission_id")
	confirmationID := extractFragmentInt(actionPath, "confirmation-")

	if eventType == "settlement.paid" || strings.Contains(actionPath, "/earnings") {
		return "s-payouts"
	}
	if eventType == "seller.application_approved" || actionPath == "/seller-admin" {
		return "s-studio"
	}
	if eventType == "seller.setup_approved" || eventType == "seller.setup_changes_requested" || strings.Contains(actionPath, "/seller-admin/setup") {
		if submissionID != "" {
			return "ssetup-" + submissionID
		}
		return "s-setup"
	}
	if templateKey == "seller_support" || eventType == "seller.coordination" || strings.HasPrefix(actionPath, "/seller-admin/support") {
		if ticketID != "" && confirmationID != "" {
			return "sc-" + ticketID + "-" + confirmationID
		}
		if ticketID != "" {
			return "ss-" + ticketID
		}
		return "s-support"
	}
	if eventType == "order.review_prompt" || strings.HasPrefix(actionPath, "/account/reviews") {
		return "c-reviews"
	}
	if templateKey == "customer_support" || strings.HasPrefix(actionPath, "/account/support") {
		if ticketID != "" {
			return "cs-" + ticketID
		}
		return "c-support"
	}
	if isSeller {
		if orderNum != "" {
			switch {
			case eventType == "package.booked_seller" || eventType == "package.ndr" || eventType == "package.rto" || eventType == "package.delivered_seller" || strings.HasPrefix(eventType, "cancellation.") || strings.Contains(actionPath, "tab=packages"):
				return "sp-" + orderNum
			case strings.HasPrefix(eventType, "refund.") || strings.HasPrefix(eventType, "claim.") || strings.HasPrefix(eventType, "return.") || strings.Contains(actionPath, "tab=returns"):
				return "sr-" + orderNum
			default:
				return "so-" + orderNum
			}
		}
		return "s-orders"
	}
	if orderNum != "" {
		switch {
		case eventType == "package.delivered" || eventType == "order.delivered" || strings.Contains(actionPath, "task=new"):
			return "ot-" + orderNum
		case strings.HasPrefix(eventType, "refund.") || strings.HasPrefix(eventType, "cancellation.") || strings.HasPrefix(eventType, "claim.") || strings.HasPrefix(eventType, "return.") || strings.Contains(actionPath, "tab=returns"):
			return "or-" + orderNum
		case strings.HasPrefix(eventType, "package.") || strings.Contains(actionPath, "tab=packages"):
			return "op-" + orderNum
		default:
			return "o-" + orderNum
		}
	}
	return "c-orders"
}

// ResolveWhatsAppGoTarget maps a validated /go/{slug} token back to an internal
// relative WeevCrafts route. It never returns an absolute or external URL.
func ResolveWhatsAppGoTarget(slug string) (string, bool) {
	slug = strings.TrimSpace(slug)
	if !isSafeSlugToken(slug) {
		return "", false
	}
	switch slug {
	case "s-payouts":
		return "/seller-admin/earnings?tab=payouts", true
	case "s-setup":
		return "/seller-admin/setup", true
	case "s-studio":
		return "/seller-admin", true
	case "s-orders":
		return "/seller-admin/orders", true
	case "s-support":
		return "/seller-admin/support", true
	case "c-orders":
		return "/orders", true
	case "c-reviews":
		return "/account/reviews", true
	case "c-support":
		return "/account/support", true
	}

	switch {
	case strings.HasPrefix(slug, "o-"):
		id := strings.TrimPrefix(slug, "o-")
		if isSafeSlugToken(id) {
			return "/orders/" + url.PathEscape(id), true
		}
	case strings.HasPrefix(slug, "op-"):
		id := strings.TrimPrefix(slug, "op-")
		if isSafeSlugToken(id) {
			return "/orders/" + url.PathEscape(id) + "?tab=packages", true
		}
	case strings.HasPrefix(slug, "or-"):
		id := strings.TrimPrefix(slug, "or-")
		if isSafeSlugToken(id) {
			return "/orders/" + url.PathEscape(id) + "?tab=returns", true
		}
	case strings.HasPrefix(slug, "ot-"):
		id := strings.TrimPrefix(slug, "ot-")
		if isSafeSlugToken(id) {
			return "/orders/" + url.PathEscape(id) + "?tab=returns&task=new", true
		}
	case strings.HasPrefix(slug, "so-"):
		id := strings.TrimPrefix(slug, "so-")
		if isSafeSlugToken(id) {
			return "/seller-admin/orders/" + url.PathEscape(id) + "?tab=overview", true
		}
	case strings.HasPrefix(slug, "sp-"):
		id := strings.TrimPrefix(slug, "sp-")
		if isSafeSlugToken(id) {
			return "/seller-admin/orders/" + url.PathEscape(id) + "?tab=packages", true
		}
	case strings.HasPrefix(slug, "sr-"):
		id := strings.TrimPrefix(slug, "sr-")
		if isSafeSlugToken(id) {
			return "/seller-admin/orders/" + url.PathEscape(id) + "?tab=returns", true
		}
	case strings.HasPrefix(slug, "cs-"):
		if n, ok := parsePositiveIntString(strings.TrimPrefix(slug, "cs-")); ok {
			return "/account/support?ticket_id=" + n + "#ticket-" + n, true
		}
	case strings.HasPrefix(slug, "ss-"):
		if n, ok := parsePositiveIntString(strings.TrimPrefix(slug, "ss-")); ok {
			return "/seller-admin/support?ticket_id=" + n + "#ticket-" + n, true
		}
	case strings.HasPrefix(slug, "sc-"):
		rest := strings.TrimPrefix(slug, "sc-")
		tid, cid, found := strings.Cut(rest, "-")
		if found {
			tNum, tok := parsePositiveIntString(tid)
			cNum, cok := parsePositiveIntString(cid)
			if tok && cok {
				return "/seller-admin/support?ticket_id=" + tNum + "#confirmation-" + cNum, true
			}
		}
	case strings.HasPrefix(slug, "ssetup-"):
		if n, ok := parsePositiveIntString(strings.TrimPrefix(slug, "ssetup-")); ok {
			return "/seller-admin/setup?submission_id=" + n, true
		}
	}
	return "", false
}

func extractOrderSlugID(actionPath, reference string) string {
	for _, prefix := range []string{"/seller-admin/orders/", "/orders/"} {
		if idx := strings.Index(actionPath, prefix); idx >= 0 {
			rest := actionPath[idx+len(prefix):]
			if cut := strings.IndexAny(rest, "/?#"); cut >= 0 {
				rest = rest[:cut]
			}
			if isSafeSlugToken(rest) {
				return rest
			}
		}
	}
	ref := strings.TrimSpace(reference)
	if strings.HasPrefix(ref, "WC-") && isSafeSlugToken(ref) {
		return ref
	}
	return ""
}

func extractQueryInt(rawPath, key string) string {
	u, err := url.Parse(rawPath)
	if err != nil {
		return ""
	}
	v, ok := parsePositiveIntString(u.Query().Get(key))
	if !ok {
		return ""
	}
	return v
}

func extractFragmentInt(rawPath, prefix string) string {
	u, err := url.Parse(rawPath)
	if err != nil || !strings.HasPrefix(u.Fragment, prefix) {
		return ""
	}
	v, ok := parsePositiveIntString(strings.TrimPrefix(u.Fragment, prefix))
	if !ok {
		return ""
	}
	return v
}

func parsePositiveIntString(raw string) (string, bool) {
	if raw == "" || len(raw) > 19 {
		return "", false
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return "", false
	}
	return strconv.FormatInt(n, 10), true
}

func isSafeSlugToken(s string) bool {
	if s == "" || len(s) > 80 || s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}
