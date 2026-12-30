package ports

import (
	"context"
	"errors"
)

var (
	ErrPaymentNotFound        = errors.New("payment order not found")
	ErrPaymentState           = errors.New("payment order is not payable")
	ErrPaymentMismatch        = errors.New("payment webhook does not match the order")
	ErrPaymentCreationPending = errors.New("payment order recovery is pending")
	ErrPaymentCreationReview  = errors.New("payment order creation requires review")
	ErrRefundNotFound         = errors.New("refund not found")
	ErrRefundState            = errors.New("refund is not in a refundable state")
)

// PaymentRefundGateway is intentionally separate from PaymentGateway: refund
// support was added after the original order/verification contract and should
// not force existing gateway fakes or adapters to change their interface.
type PaymentRefundGateway interface {
	CreateRefund(ctx context.Context, request PaymentRefundRequest) (PaymentRefund, error)
}

type PaymentRefundRequest struct {
	Provider          string
	ProviderPaymentID string
	AmountCents       int64
	Currency          string
	Receipt           string
}

type PaymentRefund struct {
	ProviderRefundID  string
	ProviderPaymentID string
	AmountCents       int64
	Currency          string
	Status            string
}

type PaymentRefundRecord struct {
	Receipt           string
	SubmissionState   string
	ID                int64
	OrderID           int64
	OrderNumber       string
	OrderStatus       string
	PaymentStatus     string
	ProviderPaymentID string
	ProviderRefundID  string
	Status            string
	AmountCents       int64
	Currency          string
	Reason            string
	RequestKey        string
}

// RefundRecoveryGateway resolves an existing provider refund without creating one.
type RefundRecoveryGateway interface {
	LookupRefund(context.Context, PaymentRefundRecord) (PaymentRefund, error)
}

type RefundRecoveryRepository interface {
	ClaimRefundSubmission(context.Context, int64) (bool, error)
	ClaimRefundReconciliation(context.Context, int) ([]PaymentRefundRecord, error)
}

type PaymentRefundRepository interface {
	// BeginRefund derives the refundable amount and currency from the locked
	// PostgreSQL order/payment rows. V1 intentionally supports one full refund
	// per order; callers cannot override the server-authoritative total.
	BeginRefund(ctx context.Context, userID int64, orderNumber, reason, requestKey string) (PaymentRefundRecord, error)
	CompleteRefund(ctx context.Context, refundID int64, refund PaymentRefund) (PaymentRefundRecord, error)
	FailRefund(ctx context.Context, refundID int64, reason string) error
}

type PaymentWebhookRepository interface {
	ProcessWebhook(ctx context.Context, webhook PaymentWebhook, payload []byte) (processed bool, err error)
}

// PaymentOrderRecord is the provider-neutral payment intent read model used
// while creating a gateway order. It contains only the server-authoritative
// amount, currency, ownership, and current provider reference.
type PaymentOrderRecord struct {
	OrderID         int64
	OrderNumber     string
	OrderStatus     string
	Provider        string
	ProviderOrderID string
	PaymentStatus   string
	AmountCents     int64
	Currency        string
}

// PaymentOrderRepository persists the provider reference after the gateway
// order is created. The adapter owns all SQL and locking details.
type PaymentOrderRepository interface {
	GetPaymentOrder(ctx context.Context, userID int64, orderNumber string) (PaymentOrderRecord, error)
	AttachProviderOrder(ctx context.Context, userID int64, orderNumber string, providerOrder PaymentOrder) (PaymentOrderRecord, error)
}

// PaymentOrderLookupGateway finds up to two exact receipt matches. Two matches
// are enough to establish that a receipt cannot safely identify one order.
type PaymentOrderLookupGateway interface {
	LookupOrdersByReceipt(ctx context.Context, receipt string) ([]PaymentOrder, error)
}

// PaymentCreationClaim authorizes a single provider POST for an attempt.
// Recovery claims only authorize a read, including after a process restart.
type PaymentCreationClaim struct {
	AttemptID int64
	UserID    int64
	Order     PaymentOrderRecord
	Submit    bool
}

type PaymentCreationRepository interface {
	ClaimPaymentCreation(ctx context.Context, userID int64, orderNumber string) (PaymentCreationClaim, error)
	ClaimExistingPaymentCreation(ctx context.Context, userID int64, orderNumber string) (PaymentCreationClaim, error)
	ClaimPaymentCreationRecovery(ctx context.Context, limit int) ([]PaymentCreationClaim, error)
	AttachClaimedProviderOrder(ctx context.Context, claim PaymentCreationClaim, order PaymentOrder) (PaymentOrderRecord, error)
	ReviewPaymentCreation(ctx context.Context, claim PaymentCreationClaim, reason string) error
}

// Read-only provider recovery. Implementations must never create or capture a
// payment while looking up the attempts attached to an existing provider order.
type PaymentStatusGateway interface {
	LookupPayments(context.Context, PaymentOrderRecord) ([]PaymentWebhook, error)
}
type PaymentRecoveryRepository interface {
	ClaimPaymentReconciliation(context.Context, int) ([]PaymentOrderRecord, error)
	ClaimOrderPaymentReconciliation(context.Context, int64, string) (bool, error)
}
type PaymentLookupResultRepository interface {
	RecordPaymentLookup(context.Context, int64, []PaymentWebhook) error
}

type PaymentPayabilityRepository interface {
	PaymentOrderPayable(context.Context, int64, string) (bool, error)
}

type PaymentReviewCase struct {
	ID, OrderID, AmountCents                                              int64
	OrderNumber, OrderStatus, ProviderPaymentID, Currency, Reason, Status string
	ResolutionReason, RefundSubmissionState, ProviderRefundID             string
	CanApprove                                                            bool
}
type PaymentReviewRepository interface {
	ListPaymentReviews(context.Context, int64, int) ([]PaymentReviewCase, error)
	ApprovePaymentReview(context.Context, int64, int64, string) error
	BeginReviewRefund(context.Context, int64, int64, string) (PaymentRefundRecord, error)
	AuthorizeReviewRefundRetry(context.Context, int64, int64, string, string) error
	ClaimReviewRefundSubmission(context.Context, int64) (bool, error)
	CompleteReviewRefund(context.Context, int64, PaymentRefund) error
	MarkReviewRefundUncertain(context.Context, int64) error
	ClaimReviewRefundReconciliation(context.Context, int) ([]PaymentRefundRecord, error)
}
