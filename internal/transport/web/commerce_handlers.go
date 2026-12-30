package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	applicationpayment "github.com/wecratfs/commerce/internal/application/payment"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

func (h *Handler) cartPage(w http.ResponseWriter, r *http.Request) {
	if h.cartService == nil {
		h.notFound(w, r)
		return
	}
	userID, guestHash := h.cartOwner(w, r)
	cart, err := h.cartService.GetOrCreate(r.Context(), userID, guestHash)
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Cart unavailable", "We could not load your saved cart.")
		return
	}
	data := pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: "Your cart · " + identity.Name, Cart: cart, HasCart: true}
	h.decorateSession(r, &data)
	if data.CSRFToken == "" {
		data.CSRFToken = h.ensureCSRFCookie(w, r)
	}
	h.render(w, http.StatusOK, "cart", data)
}

func (h *Handler) cartAdd(w http.ResponseWriter, r *http.Request) {
	if h.cartService == nil || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, authenticated := h.sessionFromRequest(r)
	if !h.validMutationCSRF(w, r, session, authenticated) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	variantID, err := strconv.ParseInt(r.FormValue("variant_id"), 10, 64)
	quantity, quantityErr := strconv.ParseInt(r.FormValue("quantity"), 10, 64)
	if err != nil || quantityErr != nil {
		h.renderError(w, http.StatusUnprocessableEntity, "Cart update failed", "That product selection is invalid.")
		return
	}
	userID, guestHash := h.cartOwner(w, r)
	if authenticated {
		userID, guestHash = session.UserID, ""
	}
	cart, err := h.cartService.Add(r.Context(), userID, guestHash, variantID, quantity)
	if err != nil {
		h.renderCommerceError(w, r, err, "We could not add that product to your cart.")
		return
	}
	if isHTMXRequest(r) {
		h.render(w, http.StatusOK, "cart-add-response", pageData{
			Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
			Title: "Cart · " + identity.Name, Cart: cart, HasCart: true,
			CSRFToken: mutationCSRFToken(w, r, session, authenticated), Notice: "Added to your cart.",
		})
		return
	}
	h.redirect(w, r, "/cart")
}

func (h *Handler) cartUpdate(w http.ResponseWriter, r *http.Request) {
	h.cartMutation(w, r, "update")
}

func (h *Handler) cartRemove(w http.ResponseWriter, r *http.Request) {
	h.cartMutation(w, r, "remove")
}

func (h *Handler) cartMoveToWishlist(w http.ResponseWriter, r *http.Request) {
	if h.cartService == nil || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, authenticated := h.sessionFromRequest(r)
	if !authenticated {
		h.redirect(w, r, "/login")
		return
	}
	if !h.validMutationCSRF(w, r, session, true) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	variantID, variantErr := strconv.ParseInt(r.FormValue("variant_id"), 10, 64)
	productID, productErr := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if variantErr != nil || productErr != nil || variantID <= 0 || productID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Wishlist update failed", "That cart item is invalid.")
		return
	}
	cart, err := h.cartService.MoveToWishlist(r.Context(), session.UserID, variantID, productID)
	if err != nil {
		h.renderCommerceError(w, r, err, "We could not move that product to your wishlist.")
		return
	}
	if isHTMXRequest(r) {
		h.render(w, http.StatusOK, "cart-mutation", pageData{
			Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
			Title: "Cart · " + identity.Name, Cart: cart, HasCart: true,
			CSRFToken: session.CSRFToken, Notice: "Moved to your wishlist.",
		})
		return
	}
	h.redirect(w, r, "/cart")
}

func (h *Handler) cartMutation(w http.ResponseWriter, r *http.Request, action string) {
	if h.cartService == nil || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, authenticated := h.sessionFromRequest(r)
	if !h.validMutationCSRF(w, r, session, authenticated) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	variantID, err := strconv.ParseInt(r.FormValue("variant_id"), 10, 64)
	if err != nil {
		h.renderError(w, http.StatusUnprocessableEntity, "Cart update failed", "That product selection is invalid.")
		return
	}
	userID, guestHash := h.cartOwner(w, r)
	if authenticated {
		userID, guestHash = session.UserID, ""
	}
	var cart domaincommerce.Cart
	if action == "remove" {
		cart, err = h.cartService.Remove(r.Context(), userID, guestHash, variantID)
	} else {
		quantity, parseErr := strconv.ParseInt(r.FormValue("quantity"), 10, 64)
		if parseErr != nil {
			h.renderError(w, http.StatusUnprocessableEntity, "Cart update failed", "Quantity is invalid.")
			return
		}
		cart, err = h.cartService.Update(r.Context(), userID, guestHash, variantID, quantity)
	}
	if err != nil {
		h.renderCommerceError(w, r, err, "We could not update your cart.")
		return
	}
	if isHTMXRequest(r) {
		h.render(w, http.StatusOK, "cart-mutation", pageData{
			Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
			Title: "Cart · " + identity.Name, Cart: cart, HasCart: true,
			CSRFToken: mutationCSRFToken(w, r, session, authenticated),
			Notice:    map[string]string{"remove": "Removed from your cart.", "update": "Cart quantity updated."}[action],
		})
		return
	}
	h.redirect(w, r, "/cart")
}

func (h *Handler) wishlistPage(w http.ResponseWriter, r *http.Request) {
	if h.cartService == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	items, err := h.cartService.ListWishlist(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Wishlist unavailable", "We could not load your saved products.")
		return
	}
	h.render(w, http.StatusOK, "wishlist", pageData{
		Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
		Title: "Wishlist · " + identity.Name, Authenticated: true, AccountUserID: session.UserID,
		CSRFToken: session.CSRFToken, Wishlist: items,
	})
}

func (h *Handler) wishlistAdd(w http.ResponseWriter, r *http.Request) {
	if h.cartService == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Wishlist update failed", "That product identifier is invalid.")
		return
	}
	if err := h.cartService.AddWishlist(r.Context(), session.UserID, productID); err != nil {
		h.renderCommerceError(w, r, err, "We could not save that product to your wishlist.")
		return
	}
	if isHTMXRequest(r) {
		h.render(w, http.StatusOK, "wishlist-add-response", pageData{
			Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
			Title: "Wishlist · " + identity.Name, Authenticated: true, AccountUserID: session.UserID,
			CSRFToken: session.CSRFToken, Notice: "Saved to your wishlist.",
		})
		return
	}
	h.redirect(w, r, "/wishlist")
}

func (h *Handler) wishlistRemove(w http.ResponseWriter, r *http.Request) {
	if h.cartService == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Wishlist update failed", "That product identifier is invalid.")
		return
	}
	if err := h.cartService.RemoveWishlist(r.Context(), session.UserID, productID); err != nil {
		h.renderCommerceError(w, r, err, "We could not remove that product from your wishlist.")
		return
	}
	if isHTMXRequest(r) {
		items, err := h.cartService.ListWishlist(r.Context(), session.UserID)
		if err != nil {
			h.renderError(w, http.StatusServiceUnavailable, "Wishlist unavailable", "We could not reload your saved products.")
			return
		}
		h.render(w, http.StatusOK, "wishlist-mutation", pageData{
			Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
			Title: "Wishlist · " + identity.Name, Authenticated: true, AccountUserID: session.UserID,
			CSRFToken: session.CSRFToken, Wishlist: items, Notice: "Removed from your wishlist.",
		})
		return
	}
	h.redirect(w, r, "/wishlist")
}

func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	if h.orderService == nil || h.cartService == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	cart, err := h.cartService.GetOrCreate(r.Context(), session.UserID, "")
	if token := r.FormValue("checkout_intent_id"); token != "" {
		cart, err = h.cartService.GetCheckoutCart(r.Context(), session.UserID, token)
	}
	if err != nil {
		h.renderError(w, http.StatusNotFound, "Cart is empty", "Add a product before starting checkout.")
		return
	}
	if r.Method == http.MethodGet {
		h.render(w, http.StatusOK, "checkout", pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: "Checkout · " + identity.Name, Cart: cart, HasCart: true, Authenticated: true, AccountUserID: session.UserID, CSRFToken: session.CSRFToken, FormEmail: newIdempotencyKey()})
		return
	}
	if r.Method != http.MethodPost || !h.validSessionCSRF(r, session) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		key = r.FormValue("idempotency_key")
	}
	creditContext := domaincommerce.WithStoreCredit(r.Context(), r.FormValue("use_store_credit") == "on")
	order, err := h.orderService.Create(creditContext, session.UserID, cart.ID, key, domaincommerce.AddressInput{
		RecipientName: r.FormValue("recipient_name"),
		Phone:         r.FormValue("phone"),
		Line1:         r.FormValue("line1"),
		Line2:         r.FormValue("line2"),
		City:          r.FormValue("city"),
		State:         r.FormValue("state"),
		PostalCode:    r.FormValue("postal_code"),
		CountryCode:   r.FormValue("country_code"),
	})
	if err != nil {
		if errors.Is(err, ports.ErrIdempotencyConflict) {
			h.renderError(w, http.StatusConflict, "Checkout request already used", "Please refresh checkout and use a new request key for a different address or cart.")
			return
		}
		h.renderCommerceError(w, r, err, "We could not create this order. Please review your address and stock.")
		return
	}
	h.redirect(w, r, "/orders/"+order.OrderNumber)
}

func (h *Handler) ordersPage(w http.ResponseWriter, r *http.Request) {
	if h.orderService == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	orders, err := h.orderService.List(r.Context(), session.UserID, 20)
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Orders unavailable", "We could not load your orders.")
		return
	}
	h.render(w, http.StatusOK, "orders", pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: "Your orders · " + identity.Name, Authenticated: true, AccountUserID: session.UserID, CSRFToken: session.CSRFToken, Orders: orders})
}

func (h *Handler) orderPage(w http.ResponseWriter, r *http.Request, orderNumber string) {
	if h.orderService == nil || strings.Contains(orderNumber, "/") || orderNumber == "" {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	detail, err := h.orderService.Get(r.Context(), session.UserID, orderNumber)
	if errors.Is(err, ports.ErrOrderNotFound) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Order unavailable", "We could not load this order.")
		return
	}
	data := pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: detail.OrderNumber + " · " + identity.Name, Authenticated: true, AccountUserID: session.UserID, CSRFToken: session.CSRFToken, OrderDetail: detail, HasOrderDetail: true, RefundKey: newIdempotencyKey(), ReturnEnabled: h.returnService != nil}
	if h.returnService != nil {
		if request, requestErr := h.returnService.Get(r.Context(), session.UserID, orderNumber); requestErr == nil {
			data.ReturnRequest = request
			data.HasReturnRequest = true
		}
	}
	h.render(w, http.StatusOK, "order", data)
}

func (h *Handler) orderRefund(w http.ResponseWriter, r *http.Request, orderNumber string) {
	if h.refundService == nil || h.orderService == nil || r.Method != http.MethodPost || orderNumber == "" || strings.Contains(orderNumber, "/") {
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
	if err := r.ParseForm(); err != nil {
		h.renderError(w, http.StatusBadRequest, "Refund request invalid", "We could not read the refund request.")
		return
	}
	requestKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if requestKey == "" {
		requestKey = strings.TrimSpace(r.FormValue("idempotency_key"))
	}
	refund, err := h.refundService.Refund(r.Context(), session.UserID, orderNumber, requestKey, r.FormValue("reason"))
	if err != nil {
		switch {
		case errors.Is(err, applicationpayment.ErrRefundInvalidRequest):
			h.renderError(w, http.StatusUnprocessableEntity, "Refund request invalid", "Please provide a valid refund request and try again.")
		case errors.Is(err, ports.ErrRefundNotFound):
			h.notFound(w, r)
		case errors.Is(err, ports.ErrRefundState):
			h.renderError(w, http.StatusConflict, "Refund unavailable", "This order is not currently refundable.")
		case errors.Is(err, applicationpayment.ErrRefundCreationFailed), errors.Is(err, applicationpayment.ErrRefundResponseMismatch):
			h.renderError(w, http.StatusBadGateway, "Refund provider unavailable", "The payment provider could not complete this refund.")
		default:
			h.renderError(w, http.StatusServiceUnavailable, "Refund unavailable", "We could not complete this refund.")
		}
		return
	}
	_ = refund
	h.redirect(w, r, "/orders/"+orderNumber)
}

func (h *Handler) orderPayment(w http.ResponseWriter, r *http.Request, orderNumber string) {
	if h.paymentService == nil || h.orderService == nil || r.Method != http.MethodPost || orderNumber == "" || strings.Contains(orderNumber, "/") {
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
	intent, err := h.paymentService.Create(r.Context(), session.UserID, orderNumber)
	if err != nil {
		switch {
		case errors.Is(err, ports.ErrPaymentNotFound):
			h.notFound(w, r)
		case errors.Is(err, ports.ErrPaymentCreationPending), errors.Is(err, ports.ErrPaymentCreationReview):
			h.redirect(w, r, "/orders/"+url.PathEscape(orderNumber)+"/confirmation?payment=recovery")
		case errors.Is(err, ports.ErrPaymentState):
			h.renderError(w, http.StatusConflict, "Payment unavailable", "This order is no longer available for payment.")
		case errors.Is(err, applicationpayment.ErrPaymentCreationFailed):
			h.renderError(w, http.StatusBadGateway, "Payment provider unavailable", "The payment provider could not prepare this order.")
		default:
			h.renderError(w, http.StatusServiceUnavailable, "Payment unavailable", "We could not prepare this payment order.")
		}
		return
	}
	detail, err := h.orderService.Get(r.Context(), session.UserID, orderNumber)
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Order unavailable", "We could not reload this order.")
		return
	}
	h.render(w, http.StatusOK, "order", pageData{
		Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
		Title: detail.OrderNumber + " · " + identity.Name, Authenticated: true,
		AccountUserID: session.UserID, CSRFToken: session.CSRFToken, OrderDetail: detail,
		HasOrderDetail: true, PaymentIntent: intent, HasPayment: true, PaymentPublicKey: h.paymentPublicKey,
	})
}

func (h *Handler) orderCancel(w http.ResponseWriter, r *http.Request, orderNumber string) {
	if h.orderService == nil || r.Method != http.MethodPost || orderNumber == "" || strings.Contains(orderNumber, "/") {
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
	if err := h.orderService.Cancel(r.Context(), session.UserID, orderNumber); err != nil {
		if errors.Is(err, ports.ErrOrderNotFound) {
			h.notFound(w, r)
			return
		}
		if errors.Is(err, ports.ErrInvalidState) {
			h.renderError(w, http.StatusConflict, "Order cannot be cancelled", "This order has already moved beyond pending payment.")
			return
		}
		h.renderError(w, http.StatusServiceUnavailable, "Order cancellation failed", "We could not release this order reservation.")
		return
	}
	h.redirect(w, r, "/orders/"+orderNumber)
}

func (h *Handler) sellerPage(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	profile, profileErr := h.commerceCatalog.SellerProfile(r.Context(), session.UserID)
	if profileErr != nil && !errors.Is(profileErr, ports.ErrSellerNotFound) {
		h.renderError(w, http.StatusServiceUnavailable, "Seller workspace unavailable", "We could not load your seller profile.")
		return
	}
	products, err := h.commerceCatalog.SellerProducts(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Seller workspace unavailable", "We could not load your seller records.")
		return
	}
	h.render(w, http.StatusOK, "seller", pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: "Seller workspace · " + identity.Name, Authenticated: true, AccountUserID: session.UserID, CSRFToken: session.CSRFToken, ManagedProducts: products, SellerProfile: profile, HasSellerProfile: profileErr == nil})
}

func (h *Handler) sellerOnboard(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	if _, err := h.commerceCatalog.EnsureSeller(r.Context(), session.UserID, r.FormValue("display_name")); err != nil {
		h.renderCommerceError(w, r, err, "We could not start your seller profile.")
		return
	}
	h.redirect(w, r, "/seller-admin/onboarding?notice=Seller+application+submitted")
}

func (h *Handler) sellerSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	if _, provided := r.Form["public_story"]; provided {
		portrait, err := productImageFromForm(r)
		if err != nil {
			h.renderError(w, 422, "Portrait not saved", "Choose a JPEG, PNG or WebP image up to 25 MB.")
			return
		}
		err = h.commerceCatalog.UpdateMakerStory(r.Context(), session.UserID, domaincommerce.MakerStoryInput{DisplayName: r.FormValue("display_name"), Location: r.FormValue("public_location"), Story: r.FormValue("public_story"), Technique: r.FormValue("public_technique"), PortraitURL: portrait, Reason: r.FormValue("reason"), CraftSpecialties: r.Form["craft_specialties"], HasCraftSpecialties: r.FormValue("craft_specialties_present") == "1"})
		if err != nil {
			h.renderCommerceError(w, r, err, "We could not save your public maker story.")
			return
		}
		h.redirect(w, r, "/seller-admin/settings?notice=Public+maker+story+saved")
		return
	}
	if err := h.commerceCatalog.UpdateSellerProfile(r.Context(), session.UserID, r.FormValue("display_name"), r.FormValue("reason")); err != nil {
		h.renderCommerceError(w, r, err, "We could not update your seller profile.")
		return
	}
	h.redirect(w, r, "/seller-admin/settings?notice=Seller+profile+updated")
}

func (h *Handler) sellerNewProduct(w http.ResponseWriter, r *http.Request) {
	session, ok := h.sessionFromRequest(r)
	if h.commerceCatalog == nil || !ok {
		h.redirect(w, r, "/login")
		return
	}
	profile, err := h.commerceCatalog.SellerProfile(r.Context(), session.UserID)
	if err != nil || profile.Status != "active" {
		h.renderError(w, http.StatusForbidden, "Seller tools unavailable", "Your seller application must be approved before you can create products.")
		return
	}
	h.render(w, http.StatusOK, "seller-product", pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: "New product · " + identity.Name, Authenticated: true, AccountUserID: session.UserID, CSRFToken: session.CSRFToken})
}

func (h *Handler) sellerTeam(w http.ResponseWriter, r *http.Request) {
	if h.sellerStaff == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	staff, err := h.sellerStaff.List(r.Context(), session.UserID)
	if err != nil {
		h.renderCommerceError(w, r, err, "We could not load your seller team.")
		return
	}
	h.render(w, http.StatusOK, "seller-team", pageData{
		Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description,
		Title: "Seller team · " + identity.Name, Authenticated: true, AccountUserID: session.UserID,
		CSRFToken: session.CSRFToken, StaffMembers: staff,
	})
}

func (h *Handler) sellerTeamAdd(w http.ResponseWriter, r *http.Request) {
	if h.sellerStaff == nil || r.Method != http.MethodPost {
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
	if _, err := h.sellerStaff.Add(r.Context(), session.UserID, r.FormValue("email"), r.Form["permissions"]); err != nil {
		h.renderCommerceError(w, r, err, "We could not add that staff account.")
		return
	}
	h.redirect(w, r, "/seller-admin/team?notice=Staff+access+added")
}

func (h *Handler) sellerTeamUpdate(w http.ResponseWriter, r *http.Request) {
	if h.sellerStaff == nil || r.Method != http.MethodPost {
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
	staffUserID, err := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
	if err != nil || staffUserID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Staff request invalid", "Choose a valid staff account.")
		return
	}
	if _, err := h.sellerStaff.Update(r.Context(), session.UserID, staffUserID, r.Form["permissions"]); err != nil {
		h.renderCommerceError(w, r, err, "We could not update that staff member's permissions.")
		return
	}
	h.redirect(w, r, "/seller-admin/team?notice=Staff+permissions+updated")
}

func (h *Handler) sellerTeamRemove(w http.ResponseWriter, r *http.Request) {
	if h.sellerStaff == nil || r.Method != http.MethodPost {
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
	staffUserID, err := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
	if err != nil || staffUserID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Staff request invalid", "Choose a valid staff account.")
		return
	}
	if err := h.sellerStaff.Remove(r.Context(), session.UserID, staffUserID); err != nil {
		h.renderCommerceError(w, r, err, "We could not remove that staff account.")
		return
	}
	h.redirect(w, r, "/seller-admin/team?notice=Staff+access+removed")
}

func (h *Handler) sellerEditProduct(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	productID, err := sellerProductID(r.URL.Path)
	if err != nil {
		h.notFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		product, getErr := h.commerceCatalog.GetSellerProduct(r.Context(), session.UserID, productID)
		if errors.Is(getErr, ports.ErrForbidden) {
			h.notFound(w, r)
			return
		}
		if getErr != nil {
			h.renderError(w, http.StatusServiceUnavailable, "Seller product unavailable", "We could not load this draft.")
			return
		}
		if product.Status == "archived" {
			h.notFound(w, r)
			return
		}
		h.render(w, http.StatusOK, "seller-product", pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: "Edit product · " + identity.Name, Authenticated: true, AccountUserID: session.UserID, CSRFToken: session.CSRFToken, ManagedProduct: product, HasManagedProduct: true})
		return
	}
	if r.Method != http.MethodPost || !h.validSessionCSRF(r, session) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	preserveVariants := strings.TrimSpace(r.FormValue("preserve_variants")) == "1"
	var input domaincommerce.ProductDraftInput
	var inputErr error
	if preserveVariants {
		input, inputErr = productDraftMetadataFromForm(r)
		input.PreserveVariants = true
	} else {
		input, inputErr = productDraftFromForm(r, false)
	}
	if inputErr != nil {
		w.Header().Set("X-Seller-Product-Field", sellerProductInputErrorField(r))
		h.renderError(w, http.StatusUnprocessableEntity, "Product details invalid", "Check the product details and choose a JPEG, PNG or WebP image up to 25 MB.")
		return
	}
	if stockBefore := r.FormValue("initial_stock_before"); stockBefore != "" {
		before, beforeErr := strconv.Atoi(stockBefore)
		after, afterErr := strconv.Atoi(strings.TrimSpace(r.FormValue("initial_stock")))
		if beforeErr != nil || before < 0 || afterErr != nil || after < 0 || after > 100000 {
			w.Header().Set("X-Seller-Product-Field", "initial_stock")
			h.renderError(w, http.StatusUnprocessableEntity, "Stock quantity invalid", "Enter a stock quantity from zero to 100,000.")
			return
		}
		if before != after {
			variantID, variantErr := strconv.ParseInt(r.FormValue("initial_stock_variant"), 10, 64)
			if variantErr != nil || variantID <= 0 {
				w.Header().Set("X-Seller-Product-Field", "initial_stock")
				h.renderError(w, http.StatusConflict, "Stock changed", "Reload the product before setting its opening stock.")
				return
			}
			input.DraftStock = &domaincommerce.DraftStockChange{VariantID: variantID, Before: before, After: after}
		}
	}
	if !readSellerPreparation(w, r, &input.PreparationDays) {
		h.renderError(w, http.StatusUnprocessableEntity, "Preparation time invalid", "Choose a preparation time from same working day to 14 working days.")
		return
	}
	returnable, returnWindowDays, returnOK := readSellerReturnPolicy(w, r)
	if !returnOK {
		h.renderError(w, http.StatusUnprocessableEntity, "Return window invalid", "Choose a return window between 7 and 30 days for returnable items.")
		return
	}
	input.Returnable = returnable
	input.ReturnWindowDays = returnWindowDays
	input.CustomizationRequired = formCustomizationRequired(r)
	saved, updateErr := h.commerceCatalog.UpdateDraft(r.Context(), session.UserID, productID, input)
	if updateErr != nil {
		if errors.Is(updateErr, ports.ErrDraftStockConflict) {
			w.Header().Set("X-Seller-Product-Field", "initial_stock")
			h.renderError(w, http.StatusConflict, "Stock changed", "Reload this product to see the current stock. For products in review or live, use Inventory to adjust stock.")
			return
		}
		if errors.Is(updateErr, applicationcommerce.ErrInvalidProduct) && input.CompareAtCents != nil && *input.CompareAtCents < input.PriceCents {
			w.Header().Set("X-Seller-Product-Field", "compare_at_rupees")
		}
		h.renderCommerceError(w, r, updateErr, "We could not update that product draft.")
		return
	}
	if err := h.saveProductCover(r, session.UserID, productID); err != nil {
		h.redirect(w, r, "/seller-admin/products/"+strconv.FormatInt(productID, 10)+"/edit?step=photos&notice=Product+details+saved.+Image+upload+failed%3B+choose+the+image+again+to+retry.+Your+previous+cover+is+preserved.")
		return
	}
	if r.FormValue("product_intent") == "review" && (saved.Status == "draft" || saved.Status == "rejected") {
		h.finishSellerProductSubmission(w, r, session.UserID, productID)
		return
	}
	notice := "Product details saved."
	if saved.Status == "approved" {
		notice = "Changes are live."
	} else if saved.Status == "pending_review" {
		notice = "Changes saved. Your product is still in review."
	}
	h.redirect(w, r, "/seller-admin/products?notice="+url.QueryEscape(notice))
}

func sellerProductID(path string) (int64, error) {
	trimmed := strings.TrimSuffix(strings.TrimPrefix(path, "/seller/products/"), "/edit")
	return strconv.ParseInt(strings.Trim(trimmed, "/"), 10, 64)
}

func (h *Handler) sellerProducts(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		_ = r.ParseMultipartForm(10 << 20)
	} else {
		_ = r.ParseForm()
	}
	price, err := moneyFromForm(r, "price_cents")
	stock, stockErr := strconv.Atoi(r.FormValue("initial_stock"))
	if err != nil || stockErr != nil {
		if err != nil {
			w.Header().Set("X-Seller-Product-Field", "price_rupees")
		} else {
			w.Header().Set("X-Seller-Product-Field", "initial_stock")
		}
		h.renderError(w, http.StatusUnprocessableEntity, "Product details invalid", "Price and stock must be numeric.")
		return
	}
	var compareAt *int64
	if raw := moneyFormRaw(r, "compare_at_cents"); raw != "" {
		value, parseErr := moneyFromForm(r, "compare_at_cents")
		if parseErr != nil {
			w.Header().Set("X-Seller-Product-Field", "compare_at_rupees")
			h.renderError(w, http.StatusUnprocessableEntity, "Product details invalid", "Compare-at price must be numeric.")
			return
		}
		if value > 0 {
			compareAt = &value
		}
	}
	var costPrice *int64
	if raw := moneyFormRaw(r, "cost_price_cents"); raw != "" {
		value, parseErr := moneyFromForm(r, "cost_price_cents")
		if parseErr != nil || value < 0 {
			w.Header().Set("X-Seller-Product-Field", "cost_price_rupees")
			h.renderError(w, http.StatusUnprocessableEntity, "Product details invalid", "Cost price must be a non-negative amount with up to two decimal places.")
			return
		}
		costPrice = &value
	}
	name := strings.TrimSpace(r.FormValue("name"))
	brandName := strings.TrimSpace(r.FormValue("brand_name"))
	brandSlug := strings.TrimSpace(r.FormValue("brand_slug"))
	if brandSlug == "" {
		brandSlug = productSlug(brandName)
	}
	productSlugValue := strings.TrimSpace(r.FormValue("slug"))
	if productSlugValue == "" {
		productSlugValue = ""
	}
	imageURL, _, _, err := readProductImage(r)
	if err != nil {
		w.Header().Set("X-Seller-Product-Field", "image_file")
		h.renderError(w, http.StatusUnprocessableEntity, "Product image not saved", "Upload a PNG, JPEG or WebP image up to 25 MB. If the problem continues, check image storage and try again.")
		return
	}
	parcelChoice := r.FormValue("listing_parcel")
	var parcel *domaincommerce.ParcelDimensions
	switch parcelChoice {
	case "", "later", "default":
	case "custom":
		parcel, err = productParcelFromForm(r)
		if err == nil && parcel != nil && parcel.WeightGrams >= 100 {
			break
		}
		w.Header().Set("X-Seller-Product-Field", "shipping_weight_g")
		h.renderError(w, http.StatusUnprocessableEntity, "Shipping measurements incomplete or invalid", "Enter a packed weight of at least 100 grams and all three dimensions in whole centimetres.")
		return
	default:
		w.Header().Set("X-Seller-Product-Field", "listing_parcel")
		h.renderError(w, http.StatusUnprocessableEntity, "Shipping choice invalid", "Choose how to set the packed measurements.")
		return
	}
	var preparationDays *int
	if !readSellerPreparation(w, r, &preparationDays) {
		h.renderError(w, http.StatusUnprocessableEntity, "Preparation time invalid", "Choose a preparation time from same working day to 14 working days.")
		return
	}
	returnable, returnWindowDays, returnOK := readSellerReturnPolicy(w, r)
	if !returnOK {
		h.renderError(w, http.StatusUnprocessableEntity, "Return window invalid", "Choose a return window between 7 and 30 days for returnable items.")
		return
	}
	productType, craftAttrs := craftAttributesFromForm(r)
	initialVariantName := strings.TrimSpace(r.FormValue("initial_variant_name"))
	initialVariantAttrs := variantAttributesFromValues(r.FormValue("initial_variant_color"), r.FormValue("initial_variant_size"), r.FormValue("initial_variant_material"))
	primaryInput := domaincommerce.ProductVariantInput{
		Name:               initialVariantName,
		SKU:                strings.TrimSpace(strings.ToUpper(r.FormValue("sku"))),
		PriceCents:         price,
		CompareAtCents:     compareAt,
		CostPriceCents:     costPrice,
		InitialStock:       stock,
		Attributes:         initialVariantAttrs,
		Parcel:             parcel,
		ReturnClassRequest: strings.TrimSpace(r.FormValue("return_class_request")),
	}
	if primaryInput.Name == "" && len(primaryInput.Attributes) == 0 {
		primaryInput.Name = "Default variant"
	}
	stagedVariants, stagedErr := stagedDraftVariantsFromForm(r, primaryInput)
	if stagedErr != nil {
		w.Header().Set("X-Seller-Product-Field", "variant_price")
		h.renderError(w, http.StatusUnprocessableEntity, "Product variant invalid", stagedErr.Error())
		return
	}
	product, err := h.commerceCatalog.CreateDraft(r.Context(), session.UserID, domaincommerce.ProductDraftInput{
		ShippingParcel: parcel, UseSellerParcelDefault: parcelChoice == "default", PreparationDays: preparationDays,
		Returnable: returnable, ReturnWindowDays: returnWindowDays, CustomizationRequired: formCustomizationRequired(r),
		SearchTags: strings.Split(r.FormValue("search_tags"), ","), Slug: productSlugValue, BrandSlug: brandSlug, BrandName: brandName, CategorySlug: r.FormValue("category_slug"), CategoryName: r.FormValue("category_name"), Name: name, Description: productDescriptionFromForm(r), PriceCents: price, CompareAtCents: compareAt, CostPriceCents: costPrice, SKU: r.FormValue("sku"), InitialStock: stock, DeliveryLabel: r.FormValue("delivery_label"), ImageURL: imageURL, ProductType: productType, CraftAttributes: craftAttrs,
		InitialVariantName: initialVariantName, InitialVariantAttributes: initialVariantAttrs, Variants: stagedVariants,
	})
	if err != nil {
		if errors.Is(err, ports.ErrDuplicateSKU) {
			w.Header().Set("X-Seller-Product-Field", "sku")
			h.renderCommerceError(w, r, err, "That SKU is already in use.")
			return
		}
		if errors.Is(err, applicationcommerce.ErrInvalidProductVariant) {
			w.Header().Set("X-Seller-Product-Field", "variant_price")
			h.renderError(w, http.StatusUnprocessableEntity, "Product variant invalid", "Check each variant's name, SKU, price, compare-at price, and stock.")
			return
		}
		if errors.Is(err, ports.ErrShippingInput) {
			w.Header().Set("X-Seller-Product-Field", "listing_parcel")
			h.renderError(w, http.StatusUnprocessableEntity, "Seller shipping default unavailable", "Choose a saved seller parcel default or enter this product’s packed measurements.")
			return
		}
		if errors.Is(err, applicationcommerce.ErrInvalidProduct) && compareAt != nil && *compareAt < price {
			w.Header().Set("X-Seller-Product-Field", "compare_at_rupees")
		}
		h.renderCommerceError(w, r, err, "We could not create that product draft.")
		return
	}
	if err := h.saveProductCover(r, session.UserID, product.ID); err != nil {
		h.redirect(w, r, "/seller-admin/products/"+strconv.FormatInt(product.ID, 10)+"/edit?step=photos&notice=Draft+saved.+Image+upload+failed%3B+choose+the+image+again+to+retry+on+this+saved+draft.")
		return
	}
	if r.FormValue("product_intent") == "review" {
		h.finishSellerProductSubmission(w, r, session.UserID, product.ID)
		return
	}
	h.redirect(w, r, "/seller-admin/products/"+strconv.FormatInt(product.ID, 10)+"/edit?step=review&notice=Draft+saved")
}

func readSellerPreparation(w http.ResponseWriter, r *http.Request, value **int) bool {
	raw := strings.TrimSpace(r.FormValue("preparation_days"))
	if raw == "" {
		return true
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 0 || days > 14 {
		w.Header().Set("X-Seller-Product-Field", "preparation_days")
		return false
	}
	*value = &days
	return true
}

func readSellerReturnPolicy(w http.ResponseWriter, r *http.Request) (bool, int, bool) {
	rawReturnable := strings.ToLower(strings.TrimSpace(r.FormValue("returnable")))
	returnable := rawReturnable == "1" || rawReturnable == "true" || rawReturnable == "yes" || rawReturnable == "on"
	if !returnable {
		return false, 0, true
	}
	rawDays := strings.TrimSpace(r.FormValue("return_window_days"))
	if rawDays == "" {
		return true, 7, true
	}
	days, err := strconv.Atoi(rawDays)
	if err != nil || days < 7 || days > 30 {
		w.Header().Set("X-Seller-Product-Field", "return_window_days")
		return false, 0, false
	}
	return true, days, true
}

func formCustomizationRequired(r *http.Request) bool {
	raw := strings.ToLower(strings.TrimSpace(r.FormValue("customization_required")))
	return raw == "1" || raw == "true" || raw == "yes" || raw == "on"
}

func productSlug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	hyphen := false
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			hyphen = false
		} else if !hyphen && b.Len() > 0 {
			b.WriteByte('-')
			hyphen = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func (h *Handler) sellerSubmitProduct(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok || !h.validSessionCSRF(r, session) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil {
		h.renderError(w, http.StatusUnprocessableEntity, "Product submission invalid", "That product identifier is invalid.")
		return
	}
	h.finishSellerProductSubmission(w, r, session.UserID, productID)
}

func (h *Handler) finishSellerProductSubmission(w http.ResponseWriter, r *http.Request, userID, productID int64) {
	err := h.commerceCatalog.SubmitProduct(r.Context(), userID, productID)
	if err != nil {
		// A retried submission can land after the first submission or review.
		if !errors.Is(err, ports.ErrInvalidState) {
			h.renderCommerceError(w, r, err, "We could not submit this product for review.")
			return
		}
		product, loadErr := h.commerceCatalog.GetSellerProduct(r.Context(), userID, productID)
		if loadErr != nil || (product.Status != "pending_review" && product.Status != "approved") {
			h.renderCommerceError(w, r, err, "We could not submit this product for review.")
			return
		}
		if product.Status == "approved" {
			h.redirect(w, r, "/seller-admin/products?notice=This+product+is+already+live")
			return
		}
	}
	h.redirect(w, r, "/seller-admin/products?tab=review&notice=Product+submitted+for+review")
}

func (h *Handler) sellerArchiveProduct(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Product request invalid", "Choose a valid product.")
		return
	}
	if err := h.commerceCatalog.ArchiveSellerProduct(r.Context(), session.UserID, productID, r.FormValue("reason")); err != nil {
		h.renderCommerceError(w, r, err, "We could not archive that product.")
		return
	}
	h.redirect(w, r, "/seller-admin/products?notice=Product+archived+and+hidden+from+customers")
}

func (h *Handler) sellerRestoreProduct(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, 422, "Product request invalid", "Choose a valid product.")
		return
	}
	if err := h.commerceCatalog.RestoreSellerProduct(r.Context(), session.UserID, productID, r.FormValue("reason")); err != nil {
		h.renderCommerceError(w, r, err, "We could not restore that product draft.")
		return
	}
	notice := "Product restored as a draft."
	if product, err := h.commerceCatalog.GetSellerProduct(r.Context(), session.UserID, productID); err == nil && product.Status == "approved" {
		notice = "Product restored and visible to customers."
	}
	h.redirect(w, r, "/seller-admin/products?notice="+url.QueryEscape(notice))
}

func (h *Handler) sellerProductVariantCreate(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, false, "create")
}

func (h *Handler) sellerProductVariantUpdate(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, false, "update")
}

func (h *Handler) sellerProductVariantArchive(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, false, "archive")
}

func (h *Handler) sellerProductVariantRestore(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, false, "restore")
}

func (h *Handler) adminProductVariantCreate(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, true, "create")
}

func (h *Handler) adminProductVariantUpdate(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, true, "update")
}

func (h *Handler) adminProductVariantArchive(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, true, "archive")
}

func (h *Handler) adminProductVariantRestore(w http.ResponseWriter, r *http.Request) {
	h.mutateProductVariant(w, r, true, "restore")
}

func (h *Handler) mutateProductVariant(w http.ResponseWriter, r *http.Request, admin bool, action string) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("product_id")), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Product variant invalid", "Choose a valid product.")
		return
	}
	variantID := int64(0)
	if action != "create" {
		variantID, err = strconv.ParseInt(strings.TrimSpace(r.FormValue("variant_id")), 10, 64)
		if err != nil || variantID <= 0 {
			h.renderError(w, http.StatusUnprocessableEntity, "Product variant invalid", "Choose a valid variant.")
			return
		}
	}
	productInput := domaincommerce.ProductVariantInput{}
	if action == "create" || action == "update" {
		productInput, err = productVariantFromForm(r, action == "create")
		if err != nil {
			if errors.Is(err, ports.ErrShippingInput) {
				w.Header().Set("X-Seller-Variant-Field", "shipping_weight_g")
				h.renderError(w, http.StatusUnprocessableEntity, "Shipping measurements incomplete or invalid", "Enter the packed weight in grams and all three dimensions in whole centimetres.")
				return
			}
			w.Header().Set("X-Seller-Variant-Field", variantInputErrorField(r, action == "create"))
			h.renderError(w, http.StatusUnprocessableEntity, "Product variant invalid", "Check the option name, SKU, selling price, compare-at MRP, unit cost, and initial stock.")
			return
		}
	}
	if admin {
		switch action {
		case "create":
			_, err = h.commerceCatalog.CreateAdminProductVariant(r.Context(), session.UserID, productID, productInput)
		case "update":
			_, err = h.commerceCatalog.UpdateAdminProductVariant(r.Context(), session.UserID, productID, variantID, productInput)
		case "archive":
			err = h.commerceCatalog.ArchiveAdminProductVariant(r.Context(), session.UserID, productID, variantID, r.FormValue("reason"))
		case "restore":
			err = h.commerceCatalog.RestoreAdminProductVariant(r.Context(), session.UserID, productID, variantID, r.FormValue("reason"))
		}
	} else {
		switch action {
		case "create":
			_, err = h.commerceCatalog.CreateSellerProductVariant(r.Context(), session.UserID, productID, productInput)
		case "update":
			_, err = h.commerceCatalog.UpdateSellerProductVariant(r.Context(), session.UserID, productID, variantID, productInput)
		case "archive":
			err = h.commerceCatalog.ArchiveSellerProductVariant(r.Context(), session.UserID, productID, variantID, r.FormValue("reason"))
		case "restore":
			err = h.commerceCatalog.RestoreSellerProductVariant(r.Context(), session.UserID, productID, variantID, r.FormValue("reason"))
		}
	}
	if err != nil {
		if errors.Is(err, ports.ErrDuplicateSKU) {
			w.Header().Set("X-Seller-Variant-Field", "sku")
		}
		h.renderCommerceError(w, r, err, "We could not save that product variant.")
		return
	}
	prefix, destination := "/seller/products/", "?step=3&notice=Product+variant+saved"
	if action == "archive" {
		destination = "?step=3&notice=Variant+option+archived"
	} else if action == "restore" {
		destination = "?step=3&notice=Variant+option+restored"
	}
	if admin {
		prefix, destination = "/admin/products/", "?notice=Product+variant+saved"
	}
	h.redirect(w, r, prefix+strconv.FormatInt(productID, 10)+"/edit"+destination)
}

func productVariantFromForm(r *http.Request, includeStock bool) (domaincommerce.ProductVariantInput, error) {
	price, err := moneyFromForm(r, "price_cents")
	if err != nil || price <= 0 {
		return domaincommerce.ProductVariantInput{}, errors.New("invalid price")
	}
	stock := 0
	if includeStock {
		stock, err = strconv.Atoi(strings.TrimSpace(r.FormValue("initial_stock")))
		if err != nil || stock < 0 || stock > 100000 {
			return domaincommerce.ProductVariantInput{}, errors.New("invalid stock")
		}
	}
	var compareAt *int64
	if raw := moneyFormRaw(r, "compare_at_cents"); raw != "" {
		value, parseErr := moneyFromForm(r, "compare_at_cents")
		if parseErr != nil || (value > 0 && value < price) {
			return domaincommerce.ProductVariantInput{}, errors.New("invalid compare-at price")
		}
		if value > 0 {
			compareAt = &value
		}
	}
	var costPrice *int64
	if raw := moneyFormRaw(r, "cost_price_cents"); raw != "" {
		value, parseErr := moneyFromForm(r, "cost_price_cents")
		if parseErr != nil || value < 0 {
			return domaincommerce.ProductVariantInput{}, errors.New("invalid cost price")
		}
		costPrice = &value
	}
	attrs := variantAttributesFromValues(r.FormValue("attr_color"), r.FormValue("attr_size"), r.FormValue("attr_material"))
	var mediaID *int64
	if rawMedia := strings.TrimSpace(r.FormValue("media_id")); rawMedia != "" {
		parsedMedia, mErr := strconv.ParseInt(rawMedia, 10, 64)
		if mErr != nil || parsedMedia <= 0 {
			return domaincommerce.ProductVariantInput{}, errors.New("invalid variant photo")
		}
		mediaID = &parsedMedia
	}
	var sortOrder *int
	if rawOrder := strings.TrimSpace(r.FormValue("sort_order")); rawOrder != "" {
		parsedOrder, oErr := strconv.Atoi(rawOrder)
		if oErr != nil || parsedOrder < 0 {
			return domaincommerce.ProductVariantInput{}, errors.New("invalid sort order")
		}
		sortOrder = &parsedOrder
	}
	input := domaincommerce.ProductVariantInput{
		Name:       r.FormValue("name"),
		SKU:        r.FormValue("sku"),
		PriceCents: price, CompareAtCents: compareAt, CostPriceCents: costPrice, InitialStock: stock,
		Attributes: attrs, MediaID: mediaID, SortOrder: sortOrder,
	}
	input.ReturnClassRequest = strings.TrimSpace(r.FormValue("return_class_request"))
	input.Parcel, err = productParcelFromForm(r)
	return input, err
}

func variantAttributesFromValues(color, size, material string) map[string]string {
	attrs := map[string]string{}
	if v := strings.TrimSpace(color); v != "" {
		attrs["color"] = v
	}
	if v := strings.TrimSpace(size); v != "" {
		attrs["size"] = v
	}
	if v := strings.TrimSpace(material); v != "" {
		attrs["material"] = v
	}
	if len(attrs) == 0 {
		return nil
	}
	return attrs
}

func variantInputErrorField(r *http.Request, includeStock bool) string {
	if strings.TrimSpace(r.FormValue("name")) == "" &&
		strings.TrimSpace(r.FormValue("attr_color")) == "" &&
		strings.TrimSpace(r.FormValue("attr_size")) == "" &&
		strings.TrimSpace(r.FormValue("attr_material")) == "" {
		return "name"
	}
	if strings.TrimSpace(r.FormValue("sku")) == "" {
		return "sku"
	}
	price, err := moneyFromForm(r, "price_cents")
	if err != nil || price <= 0 {
		return "price_rupees"
	}
	if raw := moneyFormRaw(r, "compare_at_cents"); raw != "" {
		v, pErr := moneyFromForm(r, "compare_at_cents")
		if pErr != nil || (v > 0 && v < price) {
			return "compare_at_rupees"
		}
	}
	if raw := moneyFormRaw(r, "cost_price_cents"); raw != "" {
		if v, pErr := moneyFromForm(r, "cost_price_cents"); pErr != nil || v < 0 {
			return "cost_price_rupees"
		}
	}
	if includeStock {
		if s, sErr := strconv.Atoi(strings.TrimSpace(r.FormValue("initial_stock"))); sErr != nil || s < 0 || s > 100000 {
			return "initial_stock"
		}
	}
	return ""
}

func stagedDraftVariantsFromForm(r *http.Request, primary domaincommerce.ProductVariantInput) ([]domaincommerce.ProductVariantInput, error) {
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
	for _, s := range [][]string{skus, prices, compares, costs, stocks, colors, sizes} {
		if len(s) > count {
			count = len(s)
		}
	}
	if count == 0 {
		return nil, nil
	}
	at := func(list []string, idx int) string {
		if idx < len(list) {
			return strings.TrimSpace(list[idx])
		}
		return ""
	}
	extras := make([]domaincommerce.ProductVariantInput, 0, count)
	for i := 0; i < count; i++ {
		name := at(names, i)
		sku := strings.ToUpper(at(skus, i))
		priceRaw := at(prices, i)
		compareRaw := at(compares, i)
		costRaw := at(costs, i)
		stockRaw := at(stocks, i)
		color := at(colors, i)
		size := at(sizes, i)
		if name == "" && sku == "" && priceRaw == "" && color == "" && size == "" {
			continue
		}
		var price int64
		if priceRaw == "" {
			price = primary.PriceCents
		} else {
			p, err := rupeesToPaise(priceRaw)
			if err != nil || p <= 0 {
				return nil, fmt.Errorf("Variant %d requires a valid positive selling price in INR.", i+2)
			}
			price = p
		}
		var compareAt *int64
		if compareRaw != "" {
			v, err := rupeesToPaise(compareRaw)
			if err != nil || (v > 0 && v < price) {
				return nil, fmt.Errorf("Variant %d compare-at MRP must be at least its selling price.", i+2)
			}
			if v > 0 {
				compareAt = &v
			}
		}
		var costPrice *int64
		if costRaw != "" {
			v, err := rupeesToPaise(costRaw)
			if err != nil || v < 0 {
				return nil, fmt.Errorf("Variant %d unit cost must be non-negative.", i+2)
			}
			costPrice = &v
		}
		stock := 0
		if stockRaw != "" {
			s, err := strconv.Atoi(stockRaw)
			if err != nil || s < 0 || s > 100000 {
				return nil, fmt.Errorf("Variant %d initial stock must be between 0 and 100,000.", i+2)
			}
			stock = s
		}
		var parcel *domaincommerce.ParcelDimensions
		if at(weights, i) != "" || at(lengths, i) != "" || at(widths, i) != "" || at(heights, i) != "" {
			wVal, wErr := strconv.Atoi(at(weights, i))
			lVal, lErr := strconv.Atoi(at(lengths, i))
			wiVal, wiErr := strconv.Atoi(at(widths, i))
			hVal, hErr := strconv.Atoi(at(heights, i))
			p := domaincommerce.ParcelDimensions{WeightGrams: wVal, LengthCM: lVal, WidthCM: wiVal, HeightCM: hVal}
			if wErr != nil || lErr != nil || wiErr != nil || hErr != nil || !p.Valid() || p.WeightGrams < 100 {
				return nil, fmt.Errorf("Variant %d parcel dimensions must include weight >= 100g and L/W/H in cm.", i+2)
			}
			parcel = &p
		}
		attrs := variantAttributesFromValues(color, size, "")
		if name == "" && len(attrs) == 0 {
			return nil, fmt.Errorf("Variant %d needs an option name or colour/size attribute.", i+2)
		}
		extras = append(extras, domaincommerce.ProductVariantInput{
			Name: name, SKU: sku, PriceCents: price, CompareAtCents: compareAt, CostPriceCents: costPrice,
			InitialStock: stock, Attributes: attrs, Parcel: parcel,
		})
	}
	if len(extras) == 0 {
		return nil, nil
	}
	return append([]domaincommerce.ProductVariantInput{primary}, extras...), nil
}

func productParcelFromForm(r *http.Request) (*domaincommerce.ParcelDimensions, error) {
	fields := []string{"shipping_weight_g", "shipping_length_cm", "shipping_width_cm", "shipping_height_cm"}
	var parcel domaincommerce.ParcelDimensions
	values := []*int{&parcel.WeightGrams, &parcel.LengthCM, &parcel.WidthCM, &parcel.HeightCM}
	var supplied bool
	for i, name := range fields {
		raw := strings.TrimSpace(r.FormValue(name))
		if raw == "" {
			continue
		}
		supplied = true
		value, err := strconv.Atoi(raw)
		if err != nil {
			return nil, ports.ErrShippingInput
		}
		*values[i] = value
	}
	if supplied {
		if !parcel.Valid() {
			return nil, ports.ErrShippingInput
		}
		return &parcel, nil
	}
	return nil, nil
}

func (h *Handler) adminProductSave(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	isCreate := r.URL.Path == "/admin/products/new" || r.URL.Path == "/super-admin/products/new"
	input, err := productDraftFromForm(r, isCreate)
	if err != nil {
		h.renderError(w, http.StatusUnprocessableEntity, "Product details invalid", "Check the product details and upload a PNG, JPEG or WebP image up to 25 MB. Image storage must be available.")
		return
	}
	if r.FormValue("manage_featured") == "1" {
		pinned := r.FormValue("featured_pinned") == "1"
		input.FeaturedPinned = &pinned
	}
	if raw := r.FormValue("featured_rank"); raw != "" {
		rank, err := strconv.Atoi(raw)
		if err != nil || rank < 0 || rank > 1000000 {
			h.renderError(w, 422, "Featured order invalid", "Enter an order number between 0 and 1,000,000.")
			return
		}
		input.FeaturedRank = &rank
	}
	if r.FormValue("manage_categories") == "1" {
		input.CategorySlugs = append([]string{input.CategorySlug}, r.Form["additional_category"]...)
	}
	if isCreate {
		sellerID, parseErr := strconv.ParseInt(r.FormValue("seller_id"), 10, 64)
		if parseErr != nil || sellerID <= 0 {
			h.renderError(w, http.StatusUnprocessableEntity, "Seller required", "Choose an active seller for this product.")
			return
		}
		product, err := h.commerceCatalog.CreateAdminProduct(r.Context(), session.UserID, sellerID, input)
		if err != nil {
			h.renderCommerceError(w, r, err, "We could not create that product.")
			return
		}
		if err := h.saveProductCover(r, session.UserID, product.ID); err != nil {
			h.renderError(w, http.StatusServiceUnavailable, "Draft created; image not saved", "The product draft was created, but persistent image storage could not save the cover. Open the draft from Products and retry the image upload rather than creating another product.")
			return
		}
		h.redirect(w, r, adminCatalogRoot(r.URL.Path)+"/products?notice=Product+created+as+a+draft")
		return
	}
	productID, err := adminProductID(r.URL.Path)
	if err != nil {
		h.renderError(w, http.StatusUnprocessableEntity, "Product request invalid", "Choose a valid product.")
		return
	}
	if _, err := h.commerceCatalog.UpdateAdminProduct(r.Context(), session.UserID, productID, input); err != nil {
		h.renderCommerceError(w, r, err, "We could not update that product.")
		return
	}
	if err := h.saveProductCover(r, session.UserID, productID); err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Product image not saved", "Product details were saved, but the image upload failed. Open this product's editor and retry the image upload. Your previous cover is preserved.")
		return
	}
	h.redirect(w, r, adminCatalogRoot(r.URL.Path)+"/products?notice=Product+details+saved")
}

func (h *Handler) adminProductArchive(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, http.StatusUnprocessableEntity, "Product request invalid", "Choose a valid product.")
		return
	}
	if err := h.commerceCatalog.ArchiveAdminProduct(r.Context(), session.UserID, productID, r.FormValue("reason")); err != nil {
		h.renderCommerceError(w, r, err, "We could not archive that product.")
		return
	}
	h.redirect(w, r, adminCatalogRoot(r.URL.Path)+"/products?notice=Product+archived+and+hidden+from+customers")
}

func toSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastHyphen := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastHyphen = false
		} else if !lastHyphen && b.Len() > 0 {
			b.WriteRune('-')
			lastHyphen = true
		}
	}
	res := strings.Trim(b.String(), "-")
	if len(res) < 2 {
		res = "product-" + strconv.FormatInt(time.Now().UnixNano()%10000, 10)
	}
	if len(res) > 120 {
		res = res[:120]
	}
	return res
}

func parsePriceCents(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, errors.New("price required")
	}
	if val, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if val > 0 {
			return val, nil
		}
	}
	if fval, err := strconv.ParseFloat(raw, 64); err == nil && fval > 0 {
		return int64(fval * 100), nil
	}
	return 0, errors.New("invalid price")
}

func craftAttributesFromForm(r *http.Request) (string, map[string]string) {
	productType := strings.TrimSpace(r.FormValue("product_type"))
	attrs := make(map[string]string)
	for k, vals := range r.Form {
		if !strings.HasPrefix(k, "craft_attr_") || len(vals) == 0 {
			continue
		}
		key := strings.TrimSpace(strings.TrimPrefix(k, "craft_attr_"))
		val := strings.TrimSpace(vals[0])
		if key != "" && val != "" {
			attrs[key] = val
		}
	}
	if len(attrs) == 0 {
		return productType, nil
	}
	return productType, attrs
}

func productDraftMetadataFromForm(r *http.Request) (domaincommerce.ProductDraftInput, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		_ = r.ParseMultipartForm(10 << 20)
	} else {
		_ = r.ParseForm()
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = "Handcrafted Item"
	}
	brandName := strings.TrimSpace(r.FormValue("brand_name"))
	brandSlug := toSlug(r.FormValue("brand_slug"))
	if brandSlug == "" || len(brandSlug) < 2 {
		brandSlug = toSlug(brandName)
	}
	categoryName := strings.TrimSpace(r.FormValue("category_name"))
	if categoryName == "" {
		categoryName = "Crafts"
	}
	categorySlug := toSlug(r.FormValue("category_slug"))
	if categorySlug == "" || len(categorySlug) < 2 {
		categorySlug = toSlug(categoryName)
	}
	slug := toSlug(r.FormValue("slug"))
	if slug == "" || len(slug) < 2 {
		slug = toSlug(name)
	}
	description := strings.TrimSpace(productDescriptionFromForm(r))
	if description == "" {
		description = "Beautiful handcrafted item made with traditional techniques."
	}
	deliveryLabel := strings.TrimSpace(r.FormValue("delivery_label"))
	if deliveryLabel == "" {
		deliveryLabel = "Delivery to serviceable PIN codes in India"
	}
	imageURL, _, _, err := readProductImage(r)
	if err != nil {
		return domaincommerce.ProductDraftInput{}, err
	}
	productType, craftAttrs := craftAttributesFromForm(r)
	customizationRequired := formCustomizationRequired(r)
	returnable := strings.EqualFold(strings.TrimSpace(r.FormValue("returnable")), "1") || strings.EqualFold(strings.TrimSpace(r.FormValue("returnable")), "true")
	returnWindowDays, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("return_window_days")))
	if !returnable {
		returnWindowDays = 0
	} else if returnWindowDays < 7 || returnWindowDays > 30 {
		returnWindowDays = 7
	}
	return domaincommerce.ProductDraftInput{
		Returnable:            returnable,
		ReturnWindowDays:      returnWindowDays,
		CustomizationRequired: customizationRequired,
		SearchTags:            strings.Split(r.FormValue("search_tags"), ","),
		Slug:                  slug, BrandSlug: brandSlug, BrandName: brandName,
		CategorySlug: categorySlug, CategoryName: categoryName, Name: name,
		Description: description, DeliveryLabel: deliveryLabel, ImageURL: imageURL,
		ProductType: productType, CraftAttributes: craftAttrs,
	}, nil
}

func productDraftFromForm(r *http.Request, includeStock bool) (domaincommerce.ProductDraftInput, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		_ = r.ParseMultipartForm(10 << 20)
	} else {
		_ = r.ParseForm()
	}
	price, err := moneyFromForm(r, "price_cents")
	if err != nil || price <= 0 {
		return domaincommerce.ProductDraftInput{}, errors.New("enter a price greater than zero, with up to two decimal places")
	}
	stock := 0
	if includeStock {
		parsedStock, sErr := strconv.Atoi(strings.TrimSpace(r.FormValue("initial_stock")))
		if sErr != nil || parsedStock < 0 || parsedStock > 100000 {
			return domaincommerce.ProductDraftInput{}, errors.New("enter a stock quantity from zero to 100,000")
		}
		stock = parsedStock
	}
	var compareAt *int64
	if raw := moneyFormRaw(r, "compare_at_cents"); raw != "" {
		value, parseErr := moneyFromForm(r, "compare_at_cents")
		if parseErr != nil || value < 0 || value > 0 && value < price {
			return domaincommerce.ProductDraftInput{}, errors.New("compare-at price must be at least the selling price")
		}
		if value > 0 {
			compareAt = &value
		}
	}
	var costPrice *int64
	if raw := moneyFormRaw(r, "cost_price_cents"); raw != "" {
		value, parseErr := moneyFromForm(r, "cost_price_cents")
		if parseErr != nil || value < 0 {
			return domaincommerce.ProductDraftInput{}, errors.New("enter a non-negative cost with up to two decimal places")
		}
		costPrice = &value
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = "Handcrafted Item"
	}
	brandName := strings.TrimSpace(r.FormValue("brand_name"))
	if brandName == "" {
		brandName = ""
	}
	brandSlug := toSlug(r.FormValue("brand_slug"))
	if brandSlug == "" || len(brandSlug) < 2 {
		brandSlug = toSlug(brandName)
	}
	categoryName := strings.TrimSpace(r.FormValue("category_name"))
	if categoryName == "" {
		categoryName = "Crafts"
	}
	categorySlug := toSlug(r.FormValue("category_slug"))
	if categorySlug == "" || len(categorySlug) < 2 {
		categorySlug = toSlug(categoryName)
	}
	slug := toSlug(r.FormValue("slug"))
	if slug == "" || len(slug) < 2 {
		if includeStock {
			slug = ""
		} else {
			slug = toSlug(name)
		}
	}
	sku := strings.TrimSpace(strings.ToUpper(r.FormValue("sku")))
	if sku == "" {
		sku = ""
	}
	description := strings.TrimSpace(productDescriptionFromForm(r))
	if description == "" {
		description = "Beautiful handcrafted item made with traditional techniques."
	}
	deliveryLabel := strings.TrimSpace(r.FormValue("delivery_label"))
	if deliveryLabel == "" {
		deliveryLabel = "Delivery to serviceable PIN codes in India"
	}
	imageURL, _, _, err := readProductImage(r)
	if err != nil {
		return domaincommerce.ProductDraftInput{}, err
	}
	var parcel *domaincommerce.ParcelDimensions
	if r.FormValue("shipping_weight_g") != "" || r.FormValue("shipping_length_cm") != "" || r.FormValue("shipping_width_cm") != "" || r.FormValue("shipping_height_cm") != "" {
		if p, pErr := productParcelFromForm(r); pErr == nil {
			parcel = p
		}
	}
	useDefault := r.FormValue("listing_parcel") == "default"
	productType, craftAttrs := craftAttributesFromForm(r)
	customizationRequired := formCustomizationRequired(r)
	returnable := strings.EqualFold(strings.TrimSpace(r.FormValue("returnable")), "1") || strings.EqualFold(strings.TrimSpace(r.FormValue("returnable")), "true")
	returnWindowDays, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("return_window_days")))
	if !returnable {
		returnWindowDays = 0
	} else if returnWindowDays < 7 || returnWindowDays > 30 {
		returnWindowDays = 7
	}
	return domaincommerce.ProductDraftInput{
		ShippingParcel:         parcel,
		UseSellerParcelDefault: useDefault,
		Returnable:             returnable,
		ReturnWindowDays:       returnWindowDays,
		CustomizationRequired:  customizationRequired,
		SearchTags:             strings.Split(r.FormValue("search_tags"), ","),
		Slug:                   slug, BrandSlug: brandSlug, BrandName: brandName,
		CategorySlug: categorySlug, CategoryName: categoryName, Name: name,
		Description: description, PriceCents: price, CompareAtCents: compareAt, CostPriceCents: costPrice, SKU: sku,
		InitialStock: stock, DeliveryLabel: deliveryLabel, ImageURL: imageURL,
		ProductType: productType, CraftAttributes: craftAttrs,
	}, nil
}

func adminProductID(path string) (int64, error) {
	trimmed := strings.TrimPrefix(path, "/super-admin/products/")
	trimmed = strings.TrimPrefix(trimmed, "/admin/products/")
	trimmed = strings.TrimSuffix(trimmed, "/edit")
	return strconv.ParseInt(strings.Trim(trimmed, "/"), 10, 64)
}

func (h *Handler) adminProducts(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil {
		h.notFound(w, r)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok {
		h.redirect(w, r, "/login")
		return
	}
	products, err := h.commerceCatalog.PendingProducts(r.Context(), session.UserID)
	if errors.Is(err, ports.ErrForbidden) {
		w.WriteHeader(http.StatusForbidden)
		h.renderError(w, http.StatusForbidden, "Access denied", "This workspace is restricted to marketplace administrators.")
		return
	}
	if err != nil {
		h.renderError(w, http.StatusServiceUnavailable, "Admin workspace unavailable", "We could not load moderation records.")
		return
	}
	h.render(w, http.StatusOK, "admin-products", pageData{Brand: identity.Name, Tagline: identity.Tagline, Description: identity.Description, Title: "Catalog moderation · " + identity.Name, Authenticated: true, AccountUserID: session.UserID, CSRFToken: session.CSRFToken, PendingProducts: products})
}

func (h *Handler) adminProductSubmit(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, 422, "Product request invalid", "Choose a valid product.")
		return
	}
	if err := h.commerceCatalog.SubmitAdminProduct(r.Context(), session.UserID, productID); err != nil {
		h.renderCommerceError(w, r, err, "We could not submit this product for review.")
		return
	}
	h.redirect(w, r, adminCatalogRoot(r.URL.Path)+"/products?notice=Product+submitted+for+review")
}

func (h *Handler) adminProductRestore(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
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
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		h.renderError(w, 422, "Product request invalid", "Choose a valid product.")
		return
	}
	if err := h.commerceCatalog.RestoreAdminProduct(r.Context(), session.UserID, productID, r.FormValue("reason")); err != nil {
		h.renderCommerceError(w, r, err, "We could not restore that product.")
		return
	}
	h.redirect(w, r, adminCatalogRoot(r.URL.Path)+"/products?notice=Product+restored+as+a+private+draft")
}

func (h *Handler) adminReviewProduct(w http.ResponseWriter, r *http.Request) {
	if h.commerceCatalog == nil || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, ok := h.sessionFromRequest(r)
	if !ok || !h.validSessionCSRF(r, session) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	approved := r.FormValue("decision") == "approve"
	if err != nil {
		h.renderError(w, http.StatusUnprocessableEntity, "Review invalid", "That product identifier is invalid.")
		return
	}
	if err := h.commerceCatalog.ApproveProduct(r.Context(), session.UserID, productID, approved, r.FormValue("reason")); err != nil {
		h.renderCommerceError(w, r, err, "We could not save the moderation decision.")
		return
	}
	h.redirect(w, r, "/admin/products")
}

func (h *Handler) validMutationCSRF(w http.ResponseWriter, r *http.Request, session ports.SessionRecord, authenticated bool) bool {
	if authenticated {
		return h.validSessionCSRF(r, session)
	}
	return h.validAnonymousCSRF(w, r)
}

func (h *Handler) cartOwner(w http.ResponseWriter, r *http.Request) (int64, string) {
	if session, ok := h.sessionFromRequest(r); ok {
		return session.UserID, ""
	}
	cookie, err := r.Cookie("wecratfs_guest_cart")
	if err != nil || cookie.Value == "" {
		token, tokenErr := randomCSRFToken()
		if tokenErr != nil {
			return 0, ""
		}
		http.SetCookie(w, &http.Cookie{Name: "wecratfs_guest_cart", Value: token, Path: "/", HttpOnly: true, Secure: h.secureCookies, SameSite: http.SameSiteLaxMode, MaxAge: int((30 * 24 * time.Hour).Seconds())})
		return 0, hashGuestToken(token)
	}
	return 0, hashGuestToken(cookie.Value)
}

func (h *Handler) mergeGuestCart(ctx context.Context, userID int64, r *http.Request) {
	if h.cartService == nil {
		return
	}
	cookie, err := r.Cookie("wecratfs_guest_cart")
	if err != nil || cookie.Value == "" {
		return
	}
	_ = h.cartService.MergeGuest(ctx, userID, hashGuestToken(cookie.Value))
}

func (h *Handler) renderCommerceError(w http.ResponseWriter, r *http.Request, err error, fallback string) {
	status := http.StatusUnprocessableEntity
	message := fallback
	switch {
	case errors.Is(err, ports.ErrForbidden):
		status = http.StatusForbidden
		message = "You do not have permission to perform that action."
	case errors.Is(err, ports.ErrDraftStockConflict):
		status = http.StatusConflict
		message = "Available stock changed. Refresh inventory before saving."
	case errors.Is(err, ports.ErrCatalogConflict):
		status = http.StatusConflict
		message = "That brand or category slug already has a different name. Choose its existing name or a new slug."
	case errors.Is(err, ports.ErrDuplicateSKU):
		status = http.StatusConflict
		message = "That SKU is already in use. Choose a unique SKU for each variant."
	case errors.Is(err, ports.ErrFinalActiveVariant):
		message = "Keep at least one active variant so customers can still order this product."
	case errors.Is(err, ports.ErrVariantReservedStock):
		message = "This variant has units reserved for customer orders. Resolve those reservations before archiving it."
	case errors.Is(err, ports.ErrInsufficientStock):
		message = "Some items do not have enough available stock."
	case errors.Is(err, applicationcommerce.ErrInvalidQuantity), errors.Is(err, applicationcommerce.ErrInvalidAddress):
		message = "Please check the submitted details."
		if errors.Is(err, applicationcommerce.ErrInvalidPhone) {
			message = "Enter a phone number with 7 to 15 digits."
		}
	case errors.Is(err, applicationcommerce.ErrInvalidInventoryAdjustment):
		message = "Enter a non-zero stock adjustment and a reason between 3 and 500 characters."
	case errors.Is(err, applicationcommerce.ErrInvalidSellerFulfillment):
		message = "Choose the next fulfilment status and provide valid tracking details before shipping."
	}
	h.renderError(w, status, "Request could not be completed", message)
}

func hashGuestToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func newIdempotencyKey() string {
	token, err := randomCSRFToken()
	if err != nil {
		return "checkout-key-fallback-000000"
	}
	return token
}

func isHTMXRequest(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("HX-Request")), "true")
}

func mutationCSRFToken(w http.ResponseWriter, r *http.Request, session ports.SessionRecord, authenticated bool) string {
	if authenticated {
		return session.CSRFToken
	}
	return htmxAnonymousCSRFToken(w, r)
}

func htmxAnonymousCSRFToken(w http.ResponseWriter, r *http.Request) string {
	// validAnonymousCSRF has already ensured this cookie exists for the
	// mutation. Reading it here keeps the fragment forms usable for the next
	// guest mutation without introducing a second token source.
	if cookie, err := r.Cookie("wecratfs_csrf"); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	return ""
}

// Keep catalog edits in the company workspace the actor opened.
func adminCatalogRoot(path string) string {
	if strings.HasPrefix(path, "/admin/") {
		return "/admin"
	}
	return "/super-admin"
}
