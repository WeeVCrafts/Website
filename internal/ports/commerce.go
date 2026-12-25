package ports

import (
	"context"
	"errors"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
)

var (
	ErrForbidden               = errors.New("forbidden")
	ErrInvalidState            = errors.New("invalid state transition")
	ErrSetupReviewRequired     = errors.New("seller setup has an unresolved review")
	ErrSetupBillingRequired    = errors.New("seller billing details are required before confirming product tax")
	ErrSetupTaxRegistration    = errors.New("the tax rate must match seller registration")
	ErrInsufficientStock       = errors.New("insufficient stock")
	ErrCartNotFound            = errors.New("cart not found")
	ErrOrderNotFound           = errors.New("order not found")
	ErrReturnNotFound          = errors.New("return request not found")
	ErrReturnState             = errors.New("return request state is invalid")
	ErrSupportNotFound         = errors.New("support ticket not found")
	ErrSupportState            = errors.New("support ticket state is invalid")
	ErrSellerNotFound          = errors.New("seller not found")
	ErrSellerState             = errors.New("seller state is invalid")
	ErrCatalogConflict         = errors.New("brand or category name conflicts with its existing slug")
	ErrDuplicateSKU            = errors.New("variant SKU is already in use")
	ErrDraftStockConflict      = errors.New("draft stock or listing status changed before saving")
	ErrFinalActiveVariant      = errors.New("cannot archive the final active product variant")
	ErrVariantReservedStock    = errors.New("cannot archive a variant with reserved stock")
	ErrCouponInvalid           = errors.New("coupon is invalid or unavailable")
	ErrDeliveryUnavailable     = errors.New("delivery is unavailable for this PIN code")
	ErrCheckoutEligibility     = errors.New("checkout is unavailable for the selected items")
	ErrDeliveryDateUnavailable = errors.New("delivery estimate cannot meet the requested date")
	ErrQuoteChanged            = errors.New("checkout total changed; review a fresh quote")
	ErrFulfillmentConflict     = errors.New("fulfilment changed; reload the latest order")
)

type CatalogManagementRepository interface {
	EnsureSeller(ctx context.Context, ownerUserID int64, displayName string) (domaincommerce.Seller, error)
	GetSeller(ctx context.Context, userID int64) (domaincommerce.Seller, error)
	UpdateSellerProfile(ctx context.Context, ownerUserID int64, displayName, reason string) error
	CreateDraft(ctx context.Context, ownerUserID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error)
	GetSellerProduct(ctx context.Context, ownerUserID, productID int64) (domaincommerce.ManagedProduct, error)
	UpdateDraft(ctx context.Context, ownerUserID, productID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error)
	CreateAdminProduct(ctx context.Context, actorID, sellerID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error)
	GetAdminProduct(ctx context.Context, actorID, productID int64) (domaincommerce.ManagedProduct, error)
	UpdateAdminProduct(ctx context.Context, actorID, productID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error)
	ListSellerProductVariants(ctx context.Context, ownerUserID, productID int64) ([]domaincommerce.ProductVariant, error)
	CreateSellerProductVariant(ctx context.Context, ownerUserID, productID int64, input domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error)
	UpdateSellerProductVariant(ctx context.Context, ownerUserID, productID, variantID int64, input domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error)
	ArchiveSellerProductVariant(ctx context.Context, ownerUserID, productID, variantID int64, reason string) error
	RestoreSellerProductVariant(ctx context.Context, ownerUserID, productID, variantID int64, reason string) error
	ListAdminProductVariants(ctx context.Context, actorID, productID int64) ([]domaincommerce.ProductVariant, error)
	CreateAdminProductVariant(ctx context.Context, actorID, productID int64, input domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error)
	UpdateAdminProductVariant(ctx context.Context, actorID, productID, variantID int64, input domaincommerce.ProductVariantInput) (domaincommerce.ProductVariant, error)
	ArchiveAdminProductVariant(ctx context.Context, actorID, productID, variantID int64, reason string) error
	RestoreAdminProductVariant(ctx context.Context, actorID, productID, variantID int64, reason string) error
	ArchiveSellerProduct(ctx context.Context, ownerUserID, productID int64, reason string) error
	RestoreSellerProduct(ctx context.Context, ownerUserID, productID int64, reason string) error
	ArchiveAdminProduct(ctx context.Context, actorID, productID int64, reason string) error
	SubmitProduct(ctx context.Context, ownerUserID, productID int64) error
	SubmitAdminProduct(ctx context.Context, actorID, productID int64) error
	RestoreAdminProduct(ctx context.Context, actorID, productID int64, reason string) error
	ApproveProduct(ctx context.Context, actorID, productID int64, approved bool, reason string) error
	ListSellerProducts(ctx context.Context, ownerUserID int64) ([]domaincommerce.ManagedProduct, error)
	ListPendingProducts(ctx context.Context, actorID int64) ([]domaincommerce.ManagedProduct, error)
}

type SellerAdministrationRepository interface {
	ListSellerApplications(ctx context.Context, actorID int64) ([]domaincommerce.SellerAdminEntry, error)
	UpdateSellerStatus(ctx context.Context, actorID, sellerID int64, status, reason string) error
}

type AuditRepository interface {
	ListAuditEntries(ctx context.Context, actorID int64, limit int) ([]domaincommerce.AuditEntry, error)
	ListSellerAuditEntries(ctx context.Context, ownerUserID int64, limit int) ([]domaincommerce.AuditEntry, error)
}

type AdminOperationsRepository interface {
	ListAdminOrders(ctx context.Context, actorID int64, limit int) ([]domaincommerce.AdminOrder, error)
}

type BrandDirectoryRepository interface {
	ListBrandDirectory(ctx context.Context, actorID int64) ([]domaincommerce.AdminBrand, error)
}

type SellerStaffRepository interface {
	ListStaff(ctx context.Context, ownerUserID int64) ([]domaincommerce.SellerStaffMember, error)
	AddStaff(ctx context.Context, ownerUserID int64, email string, permissions []string) (domaincommerce.SellerStaffMember, error)
	UpdateStaff(ctx context.Context, ownerUserID, staffUserID int64, permissions []string) (domaincommerce.SellerStaffMember, error)
	RemoveStaff(ctx context.Context, ownerUserID, staffUserID int64) error
}

// SellerPermissionChecker is deliberately separate from RoleChecker because
// a seller staff permission is scoped to one seller, not to the user globally.
type SellerPermissionChecker interface {
	HasSellerPermission(ctx context.Context, userID int64, permission string) (bool, error)
}

type InventoryRepository interface {
	ListSellerInventory(ctx context.Context, userID int64) ([]domaincommerce.InventoryItem, error)
	AdjustSellerInventory(ctx context.Context, userID int64, adjustment domaincommerce.InventoryAdjustment) error
}

type SellerOrderRepository interface {
	ListSellerOrders(ctx context.Context, userID int64) ([]domaincommerce.SellerOrder, error)
	UpdateSellerFulfillment(ctx context.Context, userID, sellerID int64, orderNumber, status, carrier, trackingNumber, note string) error
}

// SellerFulfillmentRevisionRepository is optional so older test doubles and
// adapters remain source-compatible while production uses stale-form guards.
type SellerFulfillmentRevisionRepository interface {
	UpdateSellerFulfillmentWithRevision(ctx context.Context, userID, sellerID int64, orderNumber, status, carrier, trackingNumber, note string, expectedRevision int64) error
}

type FinanceRepository interface {
	ListFinanceEntries(ctx context.Context, limit int) ([]domaincommerce.FinanceEntry, error)
}

type SupportRepository interface {
	CreateSupportTicket(ctx context.Context, userID int64, orderNumber, subject, message string) (domaincommerce.SupportTicket, error)
	ListCustomerSupportTickets(ctx context.Context, userID int64) ([]domaincommerce.SupportTicket, error)
	ListSellerSupportTickets(ctx context.Context, userID int64) ([]domaincommerce.SupportTicket, error)
	ListSupportTickets(ctx context.Context, limit int) ([]domaincommerce.SupportTicket, error)
	UpdateSupportTicket(ctx context.Context, actorID, ticketID int64, status, note string) error
	ReplySupportTicket(ctx context.Context, actorID, ticketID int64, reply string) error
}

type CustomerSupportReplyRepository interface {
	ReplyCustomerSupportTicket(ctx context.Context, userID, ticketID int64, reply string) error
}

type SupportReplyMessageRepository interface {
	ReplySupportTicketWithID(ctx context.Context, actorID, ticketID int64, reply string) (int64, error)
}

type CustomerSupportReplyMessageRepository interface {
	ReplyCustomerSupportTicketWithID(ctx context.Context, userID, ticketID int64, reply string) (int64, error)
}

type SupportAttachmentRepository interface {
	OwnsSupportTicket(ctx context.Context, userID, ticketID int64) (bool, error)
	CreateSupportAttachment(ctx context.Context, ticketID, messageID, userID int64, fileName, contentType string, byteSize int64, objectKey string) (domaincommerce.SupportAttachment, error)
	ListSupportAttachments(ctx context.Context, ticketID int64) ([]domaincommerce.SupportAttachment, error)
	GetSupportAttachment(ctx context.Context, attachmentID int64) (domaincommerce.SupportAttachment, error)
}

type ReturnRepository interface {
	CreateReturnRequest(ctx context.Context, userID int64, orderNumber, reason string) (domaincommerce.ReturnRequest, error)
	GetReturnRequest(ctx context.Context, userID int64, orderNumber string) (domaincommerce.ReturnRequest, error)
	ListReturnRequests(ctx context.Context, actorID int64) ([]domaincommerce.ReturnRequest, error)
	UpdateReturnRequest(ctx context.Context, actorID, requestID int64, status, reason string) error
}

type CartRepository interface {
	GetOrCreateCart(ctx context.Context, userID int64, guestTokenHash string) (domaincommerce.Cart, error)
	AddCartItem(ctx context.Context, cartID, variantID int64, quantity int) error
	UpdateCartItem(ctx context.Context, cartID, variantID int64, quantity int) error
	RemoveCartItem(ctx context.Context, cartID, variantID int64) error
	MoveCartItemToWishlist(ctx context.Context, cartID, userID, variantID, productID int64) error
	MergeGuestCart(ctx context.Context, userID int64, guestTokenHash string) error
	GetCart(ctx context.Context, cartID int64) (domaincommerce.Cart, error)
	AddWishlist(ctx context.Context, userID, productID int64) error
	RemoveWishlist(ctx context.Context, userID, productID int64) error
	ListWishlist(ctx context.Context, userID int64) ([]domaincommerce.WishlistItem, error)
}

type OrderRepository interface {
	CreateOrder(ctx context.Context, userID int64, cartID int64, idempotencyKey string, address domaincommerce.AddressInput) (domaincommerce.Order, error)
	ListOrders(ctx context.Context, userID int64, limit int) ([]domaincommerce.Order, error)
	GetOrder(ctx context.Context, userID int64, orderNumber string) (domaincommerce.OrderDetail, error)
	CancelOrder(ctx context.Context, userID int64, orderNumber string) error
}

// CouponOrderRepository is optional so existing order repository adapters can
// keep their backward-compatible checkout implementation.
type CouponOrderRepository interface {
	CreateOrderWithCoupon(ctx context.Context, userID int64, cartID int64, idempotencyKey string, address domaincommerce.AddressInput, couponCode string) (domaincommerce.Order, error)
}

type ReservationReaper interface {
	ReleaseExpiredReservations(ctx context.Context, limit int) (released int, err error)
}
