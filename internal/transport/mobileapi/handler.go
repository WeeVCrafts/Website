package mobileapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	localpayment "github.com/wecratfs/commerce/internal/adapters/localpayment"
	"github.com/wecratfs/commerce/internal/adapters/postgres"
	applicationauth "github.com/wecratfs/commerce/internal/application/auth"
	applicationcatalog "github.com/wecratfs/commerce/internal/application/catalog"
	applicationcommerce "github.com/wecratfs/commerce/internal/application/commerce"
	applicationpayment "github.com/wecratfs/commerce/internal/application/payment"
	applicationprivacy "github.com/wecratfs/commerce/internal/application/privacy"
	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/observability"
	"github.com/wecratfs/commerce/internal/ports"
)

// Dependencies wires all backend services into the mobile JSON transport.
type Dependencies struct {
	Pool               *pgxpool.Pool
	Catalog            *applicationcatalog.Service
	Search             *applicationcatalog.SearchService
	Auth               *applicationauth.Service
	PhoneOTP           *applicationauth.PhoneOTPService
	Sessions           *applicationauth.SessionService
	Firebase           *applicationauth.FirebaseService
	Recovery           *applicationauth.RecoveryService
	RoleAdmin          *applicationauth.RoleAdminService
	CustomerDir        *applicationauth.CustomerDirectoryService
	Cart               *applicationcommerce.CartService
	Orders             *applicationcommerce.OrderService
	CommerceCatalog    *applicationcommerce.CatalogService
	Inventory          *applicationcommerce.InventoryService
	SellerOrders       *applicationcommerce.SellerOrderService
	SellerReports      *applicationcommerce.SellerReportService
	SellerAdmin        *applicationcommerce.SellerAdminService
	Audit              *applicationcommerce.AuditService
	AdminOps           *applicationcommerce.AdminOperationsService
	Brands             *applicationcommerce.BrandDirectoryService
	Finance            *applicationcommerce.FinanceService
	Support            *applicationcommerce.SupportService
	SupportAttach      *applicationcommerce.SupportAttachmentService
	Returns            *applicationcommerce.ReturnService
	Shipping           *applicationcommerce.ShippingService
	CommerceRepo       *postgres.CommerceRepository
	SellerStudio       *postgres.SellerStudioRepository
	Marketplace        *postgres.MarketplaceRepository
	PaymentOrders      *applicationpayment.OrderService
	CheckoutPay        *applicationpayment.CheckoutVerificationService
	Refunds            *applicationpayment.RefundService
	PayReviews         *applicationpayment.ReviewService
	PaymentService     *applicationpayment.Service
	PaymentRepo        *postgres.PaymentRepository
	Privacy            *applicationprivacy.Service
	Media              *applicationcommerce.MediaService
	Storage            ports.ObjectStorage
	LocalGateway       *localpayment.Gateway
	DeliveryChecker    ports.ProductDeliveryReader
	InvoiceRenderer    func(ports.InvoiceDocument) ([]byte, error)
	PackingSlipRender  func(string, ports.MarketplacePackage) ([]byte, error)
	SecureCookies      bool
	NoPaymentDemo      bool
	PaymentMode        string
	RazorpayKeyID      string
	PublicURL          string
	CheckoutEnabled    bool
	FirebaseEnabled    bool
	LocalMode          bool
	Environment        string
	RuntimeProbes      map[string]func(context.Context) error
	RequestCheckoutChk func(context.Context) error
}

// Handler serves /api/v1/mobile/* endpoints across Guest, Customer, Seller, Admin, Shipping Support, and Super Admin.
type Handler struct {
	deps Dependencies
}

// NewHandler creates the mobile transport handler.
func NewHandler(deps Dependencies) *Handler {
	return &Handler{deps: deps}
}

// Capabilities describes UI permissions derived from the authoritative backend role.
type Capabilities struct {
	Role             string `json:"role"`
	Workspace        string `json:"workspace"`
	CanShop          bool   `json:"can_shop"`
	CanSell          bool   `json:"can_sell"`
	CanSupport       bool   `json:"can_support"`
	CanAdmin         bool   `json:"can_admin"`
	CanFinance       bool   `json:"can_finance"`
	CanCatalogManage bool   `json:"can_catalog_manage"`
	CanSecurity      bool   `json:"can_security"`
}

func capabilitiesForRole(role string) Capabilities {
	switch role {
	case string(domainidentity.RoleCustomer):
		return Capabilities{Role: role, Workspace: "shop", CanShop: true}
	case string(domainidentity.RoleSeller):
		return Capabilities{Role: role, Workspace: "seller", CanSell: true}
	case string(domainidentity.RoleShippingSupport):
		return Capabilities{Role: role, Workspace: "ops", CanSupport: true}
	case string(domainidentity.RoleAdmin):
		return Capabilities{
			Role: role, Workspace: "ops",
			CanSupport: true, CanAdmin: true, CanFinance: true, CanCatalogManage: true,
		}
	case string(domainidentity.RoleSuperAdmin):
		return Capabilities{
			Role: role, Workspace: "ops",
			CanSupport: true, CanAdmin: true, CanFinance: true, CanCatalogManage: true, CanSecurity: true,
		}
	default:
		return Capabilities{Role: "guest", Workspace: "shop", CanShop: true}
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/mobile")
	if path == "" {
		path = "/"
	}

	switch {
	case path == "/diagnostics/workspace-error":
		if r.Method != http.MethodPost {
			writeError(w, 405, "METHOD_NOT_ALLOWED", "POST required.")
			return
		}
		if _, _, ok := h.requireAuthenticated(w, r); !ok {
			return
		}
		observability.Observe(observability.MobileScreen, nil)
		writeJSON(w, 200, map[string]any{"data": map[string]bool{"recorded": true}})
	case strings.HasPrefix(path, "/public"):
		h.servePublic(w, r, path)
	case strings.HasPrefix(path, "/auth/") || path == "/notifications" || path == "/notifications/read":
		h.serveAuth(w, r, path)
	case path == "/cart" || strings.HasPrefix(path, "/cart/"):
		h.serveCart(w, r, path)
	case strings.HasPrefix(path, "/checkout"):
		h.serveCheckout(w, r, path)
	case strings.HasPrefix(path, "/customer"):
		h.serveCustomer(w, r, path)
	case strings.HasPrefix(path, "/seller"):
		h.serveSeller(w, r, path)
	case strings.HasPrefix(path, "/ops"):
		h.serveOps(w, r, path)
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Mobile API endpoint not found.")
	}
}

func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (h *Handler) session(r *http.Request) (record ports.SessionRecord, usedBearer bool, ok bool) {
	if h.deps.Sessions == nil {
		return ports.SessionRecord{}, false, false
	}
	var token string
	if b := bearerToken(r); b != "" {
		token = b
		usedBearer = true
	} else if cookie, err := r.Cookie("wecratfs_session"); err == nil && cookie.Value != "" {
		token = cookie.Value
	}
	if token == "" {
		return ports.SessionRecord{}, false, false
	}
	rec, err := h.deps.Sessions.Get(r.Context(), token)
	if err != nil {
		return ports.SessionRecord{}, false, false
	}
	if h.deps.Pool != nil {
		var active bool
		if err := h.deps.Pool.QueryRow(r.Context(), `SELECT status='active' FROM users WHERE id=$1`, rec.UserID).Scan(&active); err != nil || !active {
			return ports.SessionRecord{}, false, false
		}
	}
	return rec, usedBearer, true
}

func (h *Handler) validMutationAuth(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, usedBearer bool) bool {
	if usedBearer && bearerToken(r) == s.ID && s.ID != "" {
		return true
	}
	if s.CSRFToken == "" || subtle.ConstantTimeCompare([]byte(s.CSRFToken), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
		writeError(w, http.StatusForbidden, "CSRF_REQUIRED", "CSRF validation is required for cookie sessions.")
		return false
	}
	return true
}

func (h *Handler) requireAuthenticated(w http.ResponseWriter, r *http.Request) (ports.SessionRecord, string, bool) {
	s, usedBearer, ok := h.session(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to continue.")
		return ports.SessionRecord{}, "", false
	}
	role, ok := h.authenticateSessionRole(w, r, s, usedBearer)
	return s, role, ok
}

func (h *Handler) authenticateSessionRole(w http.ResponseWriter, r *http.Request, s ports.SessionRecord, usedBearer bool) (string, bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !h.validMutationAuth(w, r, s, usedBearer) {
		return "", false
	}
	if len(s.RoleSlugs) != 1 {
		writeError(w, http.StatusForbidden, "ROLE_ASSIGNMENT_REQUIRED", "Your account requires one assigned role.")
		return "", false
	}
	return s.RoleSlugs[0], true
}

func (h *Handler) requireRole(w http.ResponseWriter, r *http.Request, allowed ...string) (ports.SessionRecord, string, bool) {
	s, role, ok := h.requireAuthenticated(w, r)
	if !ok || !h.authorizeRole(w, r, s.UserID, role, allowed...) {
		return ports.SessionRecord{}, "", false
	}
	return s, role, true
}

func (h *Handler) authorizeRole(w http.ResponseWriter, r *http.Request, userID int64, role string, allowed ...string) bool {
	if h.deps.Pool != nil {
		var dbRole string
		if err := h.deps.Pool.QueryRow(r.Context(), `
			SELECT CASE WHEN COUNT(*) = 1 THEN MIN(ur.role_slug::text) ELSE '' END
			FROM user_roles ur WHERE ur.user_id=$1`, userID).Scan(&dbRole); err != nil {
			writeError(w, http.StatusServiceUnavailable, "ROLE_UNAVAILABLE", "Account permissions could not be verified.")
			return false
		}
		if dbRole != role {
			writeError(w, http.StatusForbidden, "ROLE_CHANGED", "Your role assignment changed; sign in again.")
			return false
		}
	}
	for _, a := range allowed {
		if role == a {
			return true
		}
	}
	writeError(w, http.StatusForbidden, "FORBIDDEN", "This action is not permitted for your account role.")
	return false
}

func (h *Handler) guestCartToken(r *http.Request) (raw string, hash string) {
	if c, err := r.Cookie("wecratfs_guest_cart"); err == nil && c.Value != "" {
		raw = c.Value
	} else if hdr := strings.TrimSpace(r.Header.Get("X-Weevcrafts-Guest-Cart")); hdr != "" {
		raw = hdr
	}
	if raw != "" {
		digest := sha256.Sum256([]byte(raw))
		hash = hex.EncodeToString(digest[:])
	}
	return raw, hash
}

func (h *Handler) mergeGuestCart(ctx context.Context, w http.ResponseWriter, r *http.Request, userID int64) {
	if h.deps.Cart == nil {
		return
	}
	_, hash := h.guestCartToken(r)
	if hash == "" {
		return
	}
	if err := h.deps.Cart.MergeGuest(ctx, userID, hash); err == nil {
		http.SetCookie(w, &http.Cookie{
			Name:     "wecratfs_guest_cart",
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			Secure:   h.deps.SecureCookies,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   -1,
		})
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "The request body contains invalid JSON.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	errBody := map[string]string{
		"code":    code,
		"message": message,
	}
	if reqID := w.Header().Get("X-Request-ID"); reqID != "" {
		errBody["request_id"] = reqID
	}
	writeJSON(w, status, map[string]any{"error": errBody})
}

func parsePositiveID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	return id, err == nil && id > 0
}

func safeString(s string) string {
	return strings.TrimSpace(s)
}

func mapServiceError(w http.ResponseWriter, err error, fallbackMessage string) {
	switch {
	case err == nil:
		return
	case errors.Is(err, ports.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission for this action.")
	case errors.Is(err, ports.ErrNotFound), errors.Is(err, ports.ErrOrderNotFound), errors.Is(err, ports.ErrCartNotFound), errors.Is(err, ports.ErrSellerNotFound), errors.Is(err, ports.ErrReturnNotFound), errors.Is(err, ports.ErrSupportNotFound), errors.Is(err, ports.ErrCredentialsNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Requested record could not be found.")
	case errors.Is(err, ports.ErrFulfillmentConflict), errors.Is(err, ports.ErrQuoteChanged), errors.Is(err, ports.ErrIdempotencyConflict), errors.Is(err, ports.ErrCatalogConflict), errors.Is(err, ports.ErrDuplicateSKU), errors.Is(err, ports.ErrManagementConflict), errors.Is(err, ports.ErrFinalActiveVariant), errors.Is(err, ports.ErrVariantReservedStock), errors.Is(err, ports.ErrSellerPendingWork):
		writeError(w, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, ports.ErrDraftStockConflict):
		writeError(w, http.StatusConflict, "STOCK_CHANGED", "Available stock changed. Refresh inventory before saving.")
	case errors.Is(err, ports.ErrInsufficientStock):
		writeError(w, http.StatusConflict, "OUT_OF_STOCK", "Available stock is insufficient for this request.")
	case errors.Is(err, ports.ErrCheckoutEligibility):
		if errors.Is(err, domaincommerce.ErrInternationalCheckoutUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "INTERNATIONAL_CHECKOUT_UNAVAILABLE", "US checkout is temporarily unavailable while international payment, FX, and import-charge providers are being verified.")
		} else {
			writeError(w, http.StatusUnprocessableEntity, "ITEMS_UNAVAILABLE", "Review the unavailable items in your cart.")
		}
	case errors.Is(err, ports.ErrPackingLimit):
		writeError(w, http.StatusUnprocessableEntity, "PACKING_LIMIT", "Split this purchase into orders of up to 32 units per maker for automatic packing. Your cart is saved.")
	case errors.Is(err, ports.ErrShippingParcelMissing):
		writeError(w, 422, "PARCEL_UNAVAILABLE", "Parcel measurements are unavailable. Your cart is saved.")
	case errors.Is(err, ports.ErrShippingUnavailable), errors.Is(err, ports.ErrShippingPending):
		writeError(w, 503, "SHIPPING_QUOTE_UNAVAILABLE", "Delivery prices are unavailable. Your cart is saved. Please retry.")
	case errors.Is(err, ports.ErrDeliveryUnavailable):
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_UNAVAILABLE", "Delivery is unavailable for the selected PIN code.")
	case errors.Is(err, ports.ErrDeliveryDateUnavailable):
		writeError(w, http.StatusUnprocessableEntity, "DELIVERY_DATE_UNAVAILABLE", "We couldn’t find delivery for all items by that date. Try a later date or see regular options.")
	case errors.Is(err, ports.ErrCouponInvalid):
		writeError(w, http.StatusUnprocessableEntity, "COUPON_INVALID", "This coupon code is not valid for your cart.")
	case errors.Is(err, ports.ErrInvalidState), errors.Is(err, ports.ErrSellerState), errors.Is(err, ports.ErrReturnState), errors.Is(err, ports.ErrSupportState), errors.Is(err, ports.ErrManagementValidation), errors.Is(err, ports.ErrShippingInput), errors.Is(err, ports.ErrSetupReviewRequired), errors.Is(err, ports.ErrSetupBillingRequired), errors.Is(err, ports.ErrSetupTaxRegistration), errors.Is(err, ports.ErrRoleState):
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", err.Error())
	case errors.Is(err, ports.ErrOTPRequired), errors.Is(err, ports.ErrOTPInvalid), errors.Is(err, ports.ErrOTPExpired), errors.Is(err, ports.ErrOTPTooManyAttempts), errors.Is(err, ports.ErrOTPRateLimited):
		status := http.StatusUnprocessableEntity
		if errors.Is(err, ports.ErrOTPRateLimited) {
			status = http.StatusTooManyRequests
		}
		writeError(w, status, "OTP_ERROR", err.Error())
	case errors.Is(err, ports.ErrUserAlreadyExists), errors.Is(err, ports.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", err.Error())
	default:
		if fallbackMessage == "" {
			fallbackMessage = "Request could not be completed right now."
		}
		writeError(w, http.StatusServiceUnavailable, "SERVICE_ERROR", fallbackMessage)
	}
}

func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
