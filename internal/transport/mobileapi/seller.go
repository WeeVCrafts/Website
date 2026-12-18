package mobileapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
	webhandlers "github.com/wecratfs/commerce/internal/web/handlers"
)

func (h *Handler) serveSeller(w http.ResponseWriter, r *http.Request, path string) {
	session, _, ok := h.requireRole(w, r, string(domainidentity.RoleSeller))
	if !ok {
		return
	}
	switch {
	case r.Method == http.MethodGet && (path == "/seller/overview" || path == "/seller/fulfillment"):
		if h.deps.Marketplace == nil {
			writeError(w, http.StatusServiceUnavailable, "SELLER_UNAVAILABLE", "Seller fulfillment is temporarily unavailable.")
			return
		}
		view, err := h.deps.Marketplace.View(r.Context(), session.UserID, r.URL.Query().Get("order_number"))
		if err != nil {
			mapServiceError(w, err, "Seller fulfillment could not be loaded.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": view})

	case strings.HasPrefix(path, "/seller/fulfillment/"):
		h.sellerFulfillmentRoute(w, r, session, strings.TrimPrefix(path, "/seller/fulfillment/"))

	case r.Method == http.MethodGet && path == "/seller/packaging":
		if h.deps.Marketplace == nil {
			writeError(w, http.StatusServiceUnavailable, "SELLER_UNAVAILABLE", "Parcel profiles unavailable.")
			return
		}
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
		if h.deps.Marketplace == nil {
			writeError(w, http.StatusServiceUnavailable, "SELLER_UNAVAILABLE", "Parcel box fit unavailable.")
			return
		}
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

	case path == "/seller/profile":
		h.sellerProfileRoute(w, r, session)

	case path == "/seller/products":
		h.sellerProductsListCreate(w, r, session)

	case strings.HasPrefix(path, "/seller/products/"):
		h.sellerProductRoute(w, r, session, strings.TrimPrefix(path, "/seller/products/"))

	case path == "/seller/inventory":
		h.sellerInventoryList(w, r, session)

	case path == "/seller/inventory/adjust":
		h.sellerInventoryAdjust(w, r, session)

	case path == "/seller/confirmations":
		h.sellerConfirmationsList(w, r, session)

	case strings.HasPrefix(path, "/seller/confirmations/"):
		h.sellerConfirmationReply(w, r, session, strings.TrimPrefix(path, "/seller/confirmations/"))

	case path == "/seller/support/attachments/" || strings.HasPrefix(path, "/seller/support/attachments/"):
		h.customerSupportAttachmentDownload(w, r, session, strings.TrimPrefix(path, "/seller/support/attachments/"))

	case path == "/seller/support":
		h.sellerSupportListCreate(w, r, session)

	case strings.HasPrefix(path, "/seller/support/"):
		h.sellerSupportDetailAction(w, r, session, strings.TrimPrefix(path, "/seller/support/"))

	case path == "/seller/returns":
		h.sellerReturnsList(w, r, session)

	case path == "/seller/earnings":
		h.sellerEarnings(w, r, session)

	case path == "/seller/analytics":
		h.sellerAnalytics(w, r, session)

	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Seller API endpoint not found.")
	}
}

func (h *Handler) sellerFulfillmentRoute(w http.ResponseWriter, r *http.Request, session ports.SessionRecord, sub string) {
	if h.deps.Marketplace == nil {
		writeError(w, http.StatusServiceUnavailable, "SELLER_UNAVAILABLE", "Seller fulfillment is unavailable.")
		return
	}
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Fulfillment route invalid.")
		return
	}
	number, err := url.PathUnescape(parts[0])
	if err != nil || number == "" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Order number invalid.")
		return
	}
	if len(parts) == 2 && parts[1] == "action" && r.Method == http.MethodPost {
		var cmd ports.MarketplaceCommand
		if !decodeJSON(w, r, &cmd) {
			return
		}
		cmd.Number = number
		if cmd.SellerID == 0 && h.deps.CommerceCatalog != nil {
			if seller, sErr := h.deps.CommerceCatalog.SellerProfile(r.Context(), session.UserID); sErr == nil {
				cmd.SellerID = seller.ID
			}
		}
		if strings.TrimSpace(cmd.Key) == "" {
			buf := make([]byte, 16)
			_, _ = rand.Read(buf)
			cmd.Key = hex.EncodeToString(buf)
		}
		if err := h.deps.Marketplace.Act(r.Context(), session.UserID, cmd); err != nil {
			mapServiceError(w, err, "Fulfillment action could not be completed.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "saved"}})
		return
	}
	if len(parts) == 3 && parts[1] == "packing-slip" && r.Method == http.MethodGet {
		pkgID, ok := parsePositiveID(parts[2])
		if !ok || h.deps.PackingSlipRender == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Packing slip unavailable.")
			return
		}
		mv, err := h.deps.Marketplace.View(r.Context(), session.UserID, number)
		if err != nil {
			mapServiceError(w, err, "Order could not be loaded.")
			return
		}
		for _, pkg := range mv.Packages {
			if pkg.ID == pkgID {
				pdf, rErr := h.deps.PackingSlipRender(number, pkg)
				if rErr != nil || len(pdf) == 0 {
					writeError(w, http.StatusNotFound, "PDF_UNAVAILABLE", "Packing slip could not be rendered.")
					return
				}
				w.Header().Set("Content-Type", "application/pdf")
				w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s-pkg-%d.pdf", number, pkgID))
				_, _ = w.Write(pdf)
				return
			}
		}
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Package not found.")
		return
	}
	if len(parts) == 2 && parts[1] == "packing-video" && r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 200<<20+(1<<20))
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Packing video exceeds maximum size.")
			return
		}
		defer r.MultipartForm.RemoveAll()
		pkgID, _ := strconv.ParseInt(r.FormValue("package_id"), 10, 64)
		fh, fhMeta, err := r.FormFile("packing_video")
		if fh != nil {
			_ = fh.Close()
		}
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "packing_video file is required.")
			return
		}
		mv, vErr := h.deps.Marketplace.View(r.Context(), session.UserID, number)
		if vErr != nil || mv.OrderID == 0 || len(mv.Sellers) == 0 {
			mapServiceError(w, vErr, "Order could not be verified for packing video.")
			return
		}
		sellerID := mv.Sellers[0].SellerID
		if err := h.uploadPrivateMedia(r.Context(), fhMeta, false, "private/packing-videos/", func() error {
			return nil
		}, func(key, name, kind string, size int64) error {
			return h.deps.Marketplace.SavePackingVideo(r.Context(), session.UserID, mv.OrderID, sellerID, pkgID, key, name, kind, size)
		}); err != nil {
			mapServiceError(w, err, "Packing video upload failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "uploaded"}})
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Fulfillment endpoint not found.")
}

func (h *Handler) sellerProfileRoute(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if h.deps.CommerceCatalog == nil {
		writeError(w, http.StatusServiceUnavailable, "SELLER_UNAVAILABLE", "Seller profile unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		seller, err := h.deps.CommerceCatalog.SellerProfile(r.Context(), session.UserID)
		if err != nil {
			mapServiceError(w, err, "Seller profile unavailable.")
			return
		}
		var profile map[string]any
		if h.deps.Pool != nil {
			var loc, story, tech string
			_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COALESCE(public_location,''), COALESCE(public_story,''), COALESCE(public_technique,'') FROM sellers WHERE id=$1`, seller.ID).Scan(&loc, &story, &tech)
			profile = map[string]any{
				"id": seller.ID, "owner_user_id": seller.OwnerUserID, "display_name": seller.DisplayName,
				"status": seller.Status, "public_location": loc, "public_story": story, "public_technique": tech,
			}
		} else {
			profile = map[string]any{"id": seller.ID, "owner_user_id": seller.OwnerUserID, "display_name": seller.DisplayName, "status": seller.Status}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": profile})
		return
	}
	if r.Method == http.MethodPatch {
		var in struct {
			DisplayName     string `json:"display_name"`
			PublicLocation  string `json:"public_location"`
			PublicStory     string `json:"public_story"`
			PublicTechnique string `json:"public_technique"`
			Reason          string `json:"reason"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		if err := h.deps.CommerceCatalog.UpdateSellerProfile(r.Context(), session.UserID, in.DisplayName, in.Reason); err != nil {
			mapServiceError(w, err, "Seller profile update failed.")
			return
		}
		if h.deps.Pool != nil {
			_, _ = h.deps.Pool.Exec(r.Context(), `
				UPDATE sellers SET
					public_location = COALESCE(NULLIF($2, ''), public_location),
					public_story = COALESCE(NULLIF($3, ''), public_story),
					public_technique = COALESCE(NULLIF($4, ''), public_technique),
					updated_at = NOW()
				WHERE owner_user_id=$1 AND status<>'closed'`,
				session.UserID, strings.TrimSpace(in.PublicLocation), strings.TrimSpace(in.PublicStory), strings.TrimSpace(in.PublicTechnique),
			)
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "updated"}})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or PATCH required.")
}

func (h *Handler) sellerProductsListCreate(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if h.deps.CommerceCatalog == nil {
		writeError(w, http.StatusServiceUnavailable, "CATALOG_UNAVAILABLE", "Seller catalog unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		products, err := h.deps.CommerceCatalog.SellerProducts(r.Context(), session.UserID)
		if err != nil {
			mapServiceError(w, err, "Seller products could not be loaded.")
			return
		}
		if products == nil {
			products = []domaincommerce.ManagedProduct{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": products})
		return
	}
	if r.Method == http.MethodPost {
		var in domaincommerce.ProductDraftInput
		if !decodeJSON(w, r, &in) {
			return
		}
		prod, err := h.deps.CommerceCatalog.CreateDraft(r.Context(), session.UserID, in)
		if err != nil {
			mapServiceError(w, err, "Product draft could not be created.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": prod})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) sellerProductRoute(w http.ResponseWriter, r *http.Request, session ports.SessionRecord, sub string) {
	if h.deps.CommerceCatalog == nil {
		writeError(w, http.StatusServiceUnavailable, "CATALOG_UNAVAILABLE", "Seller catalog unavailable.")
		return
	}
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	if len(parts) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product ID required.")
		return
	}
	prodID, ok := parsePositiveID(parts[0])
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Product not found.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		prod, err := h.deps.CommerceCatalog.GetSellerProduct(r.Context(), session.UserID, prodID)
		if err != nil {
			mapServiceError(w, err, "Product could not be loaded.")
			return
		}
		variants, _ := h.deps.CommerceCatalog.SellerProductVariants(r.Context(), session.UserID, prodID)
		media := []map[string]any{}
		if h.deps.Pool != nil {
			if rows, mErr := h.deps.Pool.Query(r.Context(), `SELECT id, content_type, status, is_primary, display_order FROM product_media WHERE product_id=$1 ORDER BY is_primary DESC, display_order, id`, prodID); mErr == nil {
				defer rows.Close()
				for rows.Next() {
					var id int64
					var ctype, st string
					var primary bool
					var ord int
					if rows.Scan(&id, &ctype, &st, &primary, &ord) == nil {
						media = append(media, map[string]any{
							"id": id, "content_type": ctype, "status": st,
							"is_primary": primary, "display_order": ord,
							"url": fmt.Sprintf("/media/products/%d", id),
						})
					}
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"product": prod, "variants": variants, "media": media}})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var in domaincommerce.ProductDraftInput
		if !decodeJSON(w, r, &in) {
			return
		}
		prod, err := h.deps.CommerceCatalog.UpdateDraft(r.Context(), session.UserID, prodID, in)
		if err != nil {
			mapServiceError(w, err, "Product draft update failed.")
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
			if err := h.deps.CommerceCatalog.SubmitProduct(r.Context(), session.UserID, prodID); err != nil {
				mapServiceError(w, err, "Submit failed.")
				return
			}
		case "archive":
			if err := h.deps.CommerceCatalog.ArchiveSellerProduct(r.Context(), session.UserID, prodID, in.Reason); err != nil {
				mapServiceError(w, err, "Archive failed.")
				return
			}
		case "restore":
			if err := h.deps.CommerceCatalog.RestoreSellerProduct(r.Context(), session.UserID, prodID, in.Reason); err != nil {
				mapServiceError(w, err, "Restore failed.")
				return
			}
		case "variants":
			var vin domaincommerce.ProductVariantInput
			if !decodeJSON(w, r, &vin) {
				return
			}
			v, err := h.deps.CommerceCatalog.CreateSellerProductVariant(r.Context(), session.UserID, prodID, vin)
			if err != nil {
				mapServiceError(w, err, "Variant creation failed.")
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"data": v})
			return
		default:
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Unknown product action.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "ok"}})
		return
	}
	if len(parts) == 3 && parts[1] == "variants" {
		varID, vOK := parsePositiveID(parts[2])
		if !vOK {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Variant not found.")
			return
		}
		if r.Method == http.MethodPatch {
			var vin domaincommerce.ProductVariantInput
			if !decodeJSON(w, r, &vin) {
				return
			}
			v, err := h.deps.CommerceCatalog.UpdateSellerProductVariant(r.Context(), session.UserID, prodID, varID, vin)
			if err != nil {
				mapServiceError(w, err, "Variant update failed.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": v})
			return
		}
		if r.Method == http.MethodDelete {
			if err := h.deps.CommerceCatalog.ArchiveSellerProductVariant(r.Context(), session.UserID, prodID, varID, "Archived via seller mobile app"); err != nil {
				mapServiceError(w, err, "Variant archive failed.")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "archived"}})
			return
		}
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Seller product endpoint not found.")
}

func (h *Handler) sellerInventoryList(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Inventory == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	items, err := h.deps.Inventory.List(r.Context(), session.UserID)
	if err != nil {
		mapServiceError(w, err, "Inventory could not be loaded.")
		return
	}
	if items == nil {
		items = []domaincommerce.InventoryItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) sellerInventoryAdjust(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if r.Method != http.MethodPost || h.deps.Inventory == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	var in domaincommerce.InventoryAdjustment
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.deps.Inventory.Adjust(r.Context(), session.UserID, in); err != nil {
		mapServiceError(w, err, "Inventory adjustment failed.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "adjusted"}})
}

func (h *Handler) sellerConfirmationsList(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.CommerceRepo == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	list, err := h.deps.CommerceRepo.ListSellerConfirmations(r.Context(), session.UserID, 0, true, status, before)
	if err != nil {
		mapServiceError(w, err, "Confirmations could not be loaded.")
		return
	}
	if list == nil {
		list = []domaincommerce.SellerConfirmation{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (h *Handler) sellerConfirmationReply(w http.ResponseWriter, r *http.Request, session ports.SessionRecord, sub string) {
	if r.Method != http.MethodPost || h.deps.CommerceRepo == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required.")
		return
	}
	id, ok := parsePositiveID(strings.TrimSuffix(strings.Trim(sub, "/"), "/reply"))
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Confirmation not found.")
		return
	}
	var in struct {
		Message string `json:"message"`
		Key     string `json:"request_key"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Key) == "" {
		in.Key = fmt.Sprintf("sel-conf-%d-%d", id, time.Now().UnixNano())
	}
	if err := h.deps.CommerceRepo.ReplySellerConfirmation(r.Context(), session.UserID, id, in.Message, in.Key); err != nil {
		mapServiceError(w, err, "Reply could not be sent.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{"status": "answered"}})
}

func (h *Handler) sellerSupportListCreate(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if h.deps.Support == nil {
		writeError(w, http.StatusServiceUnavailable, "SUPPORT_UNAVAILABLE", "Seller support unavailable.")
		return
	}
	if r.Method == http.MethodGet {
		tickets, err := h.deps.Support.ListSeller(r.Context(), session.UserID)
		if err != nil {
			mapServiceError(w, err, "Seller support cases unavailable.")
			return
		}
		if tickets == nil {
			tickets = []domaincommerce.SupportTicket{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": tickets})
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			OrderNumber string `json:"order_number"`
			Subject     string `json:"subject"`
			Message     string `json:"message"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		ticket, err := h.deps.Support.CreateSellerRequest(r.Context(), session.UserID, in.OrderNumber, in.Subject, in.Message)
		if err != nil {
			mapServiceError(w, err, "Support case could not be created.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": ticket})
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET or POST required.")
}

func (h *Handler) sellerSupportDetailAction(w http.ResponseWriter, r *http.Request, session ports.SessionRecord, sub string) {
	if h.deps.Support == nil {
		writeError(w, http.StatusServiceUnavailable, "SUPPORT_UNAVAILABLE", "Seller support unavailable.")
		return
	}
	parts := strings.Split(strings.Trim(sub, "/"), "/")
	ticketID, ok := parsePositiveID(parts[0])
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Support case not found.")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		tickets, err := h.deps.Support.ListSeller(r.Context(), session.UserID)
		if err != nil {
			mapServiceError(w, err, "Support case unavailable.")
			return
		}
		var target *domaincommerce.SupportTicket
		for i := range tickets {
			if tickets[i].ID == ticketID {
				target = &tickets[i]
				break
			}
		}
		if target == nil {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Support case not found.")
			return
		}
		var attachments []domaincommerce.SupportAttachment
		if h.deps.SupportAttach != nil {
			attachments, _ = h.deps.SupportAttach.List(r.Context(), ticketID)
		}
		if attachments == nil {
			attachments = []domaincommerce.SupportAttachment{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"ticket":      target,
			"messages":    h.loadSupportMessages(r, ticketID),
			"attachments": attachments,
		}})
		return
	}
	if len(parts) == 2 && parts[1] == "reply" && r.Method == http.MethodPost {
		var in struct {
			Message string `json:"message"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		msgID, err := h.deps.Support.ReplySellerWithMessageID(r.Context(), session.UserID, ticketID, in.Message)
		if err != nil {
			mapServiceError(w, err, "Reply could not be sent.")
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
			writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Attachments exceed maximum upload size.")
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
		if err := h.deps.SupportAttach.Store(r.Context(), session.UserID, ticketID, msgID, files); err != nil {
			mapServiceError(w, err, "Attachment upload failed.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]string{"status": "uploaded"}})
		return
	}
	writeError(w, http.StatusNotFound, "NOT_FOUND", "Seller support action not found.")
}

func (h *Handler) sellerReturnsList(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Marketplace == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	mv, err := h.deps.Marketplace.View(r.Context(), session.UserID, "")
	if err != nil {
		mapServiceError(w, err, "Seller returns unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"returns": mv.Returns, "claims": mv.Claims}})
}

func (h *Handler) sellerEarnings(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.SellerReports == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	summary, err := h.deps.SellerReports.Summary(r.Context(), session.UserID)
	if err != nil {
		mapServiceError(w, err, "Seller earnings unavailable.")
		return
	}
	settlements := []map[string]any{}
	var openNet int64
	if h.deps.Pool != nil && h.deps.CommerceCatalog != nil {
		if seller, sErr := h.deps.CommerceCatalog.SellerProfile(r.Context(), session.UserID); sErr == nil {
			_ = h.deps.Pool.QueryRow(r.Context(), `SELECT COALESCE(SUM(net_cents),0) FROM seller_ledger WHERE seller_id=$1 AND status='open'`, seller.ID).Scan(&openNet)
			if rows, qErr := h.deps.Pool.Query(r.Context(), `SELECT id, gross_cents, commission_cents, net_cents, status, COALESCE(bank_reference,''), created_at FROM seller_settlements WHERE seller_id=$1 ORDER BY id DESC LIMIT 40`, seller.ID); qErr == nil {
				defer rows.Close()
				for rows.Next() {
					var id, gross, comm, net int64
					var status, bankRef string
					var created time.Time
					if rows.Scan(&id, &gross, &comm, &net, &status, &bankRef, &created) == nil {
						settlements = append(settlements, map[string]any{
							"id": id, "gross_cents": gross, "commission_cents": comm, "net_cents": net,
							"status": status, "bank_reference": bankRef, "created_at": created.UTC().Format(time.RFC3339),
						})
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"summary":        summary,
			"open_net_cents": openNet,
			"settlements":    settlements,
		},
	})
}

func (h *Handler) sellerAnalytics(w http.ResponseWriter, r *http.Request, session ports.SessionRecord) {
	if r.Method != http.MethodGet || h.deps.Pool == nil || h.deps.CommerceCatalog == nil {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required.")
		return
	}
	seller, err := h.deps.CommerceCatalog.SellerProfile(r.Context(), session.UserID)
	if err != nil {
		mapServiceError(w, err, "Seller analytics unavailable.")
		return
	}
	days := 30
	switch r.URL.Query().Get("days") {
	case "7":
		days = 7
	case "90":
		days = 90
	case "365":
		days = 365
	}
	var grossCents, orderCount, unitsSold int64
	_ = h.deps.Pool.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(oi.line_total_cents), 0), COUNT(DISTINCT oi.order_id), COALESCE(SUM(oi.quantity), 0)
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		WHERE oi.seller_id = $1
		  AND o.status IN ('paid','processing','shipped','delivered')
		  AND o.created_at >= NOW() - ($2::int * INTERVAL '1 day')`, seller.ID, days).Scan(&grossCents, &orderCount, &unitsSold)

	topProducts := []map[string]any{}
	if rows, err := h.deps.Pool.Query(r.Context(), `
		SELECT p.name, COALESCE(SUM(oi.quantity),0) AS units, COALESCE(SUM(oi.line_total_cents),0) AS revenue
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN product_variants pv ON pv.id = oi.variant_id
		JOIN products p ON p.id = pv.product_id
		WHERE oi.seller_id = $1
		  AND o.status IN ('paid','processing','shipped','delivered')
		  AND o.created_at >= NOW() - ($2::int * INTERVAL '1 day')
		GROUP BY p.id, p.name
		ORDER BY revenue DESC LIMIT 8`, seller.ID, days); err == nil {
		defer rows.Close()
		for rows.Next() {
			var name string
			var units, rev int64
			if rows.Scan(&name, &units, &rev) == nil {
				topProducts = append(topProducts, map[string]any{"name": name, "units": units, "revenue_cents": rev})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"days":         days,
			"gross_cents":  grossCents,
			"orders_count": orderCount,
			"units_sold":   unitsSold,
			"top_products": topProducts,
		},
	})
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
