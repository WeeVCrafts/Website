package commerce

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

var ErrInvalidAddress = errors.New("shipping address is invalid")
var ErrInvalidPhone = fmt.Errorf("%w: phone number must contain 7 to 15 digits", ErrInvalidAddress)

var indiaPostalCode = regexp.MustCompile(`^[1-9][0-9]{5}$`)
var unitedStatesPostalCode = regexp.MustCompile(`^[0-9]{5}(?:[0-9]{4})?$`)
var phoneNumber = regexp.MustCompile(`^\+?[0-9][0-9 ()-]{5,22}$`)
var couponCodePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{2,39}$`)

type OrderService struct {
	repository ports.OrderRepository
}

func (s *OrderService) PreviewDelivery(ctx context.Context, userID, cartID int64, pin string) (domaincommerce.CheckoutDelivery, error) {
	if repo, ok := s.repository.(interface {
		PreviewDelivery(context.Context, int64, int64, string) (domaincommerce.CheckoutDelivery, error)
	}); ok {
		return repo.PreviewDelivery(ctx, userID, cartID, pin)
	}
	if repo, ok := s.repository.(interface {
		CheckDelivery(context.Context, int64, int64, string) error
	}); ok {
		return domaincommerce.CheckoutDelivery{}, repo.CheckDelivery(ctx, userID, cartID, pin)
	}
	return domaincommerce.CheckoutDelivery{}, nil
}

func (s *OrderService) LiveDeliveryRates() bool {
	if s == nil {
		return false
	}
	repo, ok := s.repository.(interface{ LiveDeliveryRates() bool })
	return ok && repo.LiveDeliveryRates()
}

func (s *OrderService) Quote(ctx context.Context, userID, cartID int64, coupon, pin string) (domaincommerce.CheckoutQuote, error) {
	if userID <= 0 || cartID <= 0 {
		return domaincommerce.CheckoutQuote{}, ports.ErrForbidden
	}
	if repo, ok := s.repository.(interface {
		QuoteOrderForDelivery(context.Context, int64, int64, string, string) (domaincommerce.CheckoutQuote, error)
	}); ok {
		return repo.QuoteOrderForDelivery(ctx, userID, cartID, coupon, pin)
	}
	repo, ok := s.repository.(interface {
		QuoteOrder(context.Context, int64, int64, string) (domaincommerce.CheckoutQuote, error)
	})
	if !ok {
		return domaincommerce.CheckoutQuote{}, errors.New("checkout quote unavailable")
	}
	quote, err := repo.QuoteOrder(ctx, userID, cartID, coupon)
	if err == nil && pin != "" {
		quote.CheckoutDelivery, err = s.PreviewDelivery(ctx, userID, cartID, pin)
	}
	return quote, err
}

func NewOrderService(repository ports.OrderRepository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) CreateQuoted(ctx context.Context, userID, cartID int64, key string, address domaincommerce.AddressInput, coupon string, expected int64) (domaincommerce.Order, error) {
	if userID <= 0 || cartID <= 0 || len(strings.TrimSpace(key)) < 16 || len(key) > 200 || expected < 0 {
		return domaincommerce.Order{}, ports.ErrForbidden
	}
	address, err := NormalizeAddressInput(address)
	if err != nil {
		return domaincommerce.Order{}, err
	}
	ctx = domaincommerce.WithDeliveryCountry(ctx, address.CountryCode)
	coupon = strings.ToUpper(strings.TrimSpace(coupon))
	if coupon != "" && !couponCodePattern.MatchString(coupon) {
		return domaincommerce.Order{}, ports.ErrCouponInvalid
	}
	repo, ok := s.repository.(interface {
		CreateQuotedOrder(context.Context, int64, int64, string, domaincommerce.AddressInput, string, int64) (domaincommerce.Order, error)
	})
	if !ok {
		return domaincommerce.Order{}, errors.New("quoted checkout unavailable")
	}
	return repo.CreateQuotedOrder(ctx, userID, cartID, key, address, coupon, expected)
}

func NormalizeAddressInput(address domaincommerce.AddressInput) (domaincommerce.AddressInput, error) {
	address.RecipientName = strings.TrimSpace(address.RecipientName)
	address.Phone = strings.TrimSpace(address.Phone)
	address.Line1 = strings.TrimSpace(address.Line1)
	address.Line2 = strings.TrimSpace(address.Line2)
	address.City = strings.TrimSpace(address.City)
	address.State = strings.TrimSpace(address.State)
	address.PostalCode = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(address.PostalCode), " ", ""), "-", "")
	address.CountryCode = strings.ToUpper(strings.TrimSpace(address.CountryCode))
	if address.CountryCode == "" {
		address.CountryCode = "IN"
	}
	if address.CountryCode != "IN" && address.CountryCode != "US" {
		return domaincommerce.AddressInput{}, ErrInvalidAddress
	}
	if address.RecipientName == "" || address.Line1 == "" || address.City == "" || address.State == "" || address.PostalCode == "" {
		return domaincommerce.AddressInput{}, ErrInvalidAddress
	}
	if len([]rune(address.RecipientName)) > 100 || len([]rune(address.Line1)) > 250 || len([]rune(address.Line2)) > 250 || len([]rune(address.City)) > 100 || len([]rune(address.State)) > 100 {
		return domaincommerce.AddressInput{}, ErrInvalidAddress
	}
	digits := strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, address.Phone)
	if len(digits) < 7 || len(digits) > 15 {
		return domaincommerce.AddressInput{}, ErrInvalidPhone
	}
	postalValid := address.CountryCode == "IN" && indiaPostalCode.MatchString(address.PostalCode) || address.CountryCode == "US" && unitedStatesPostalCode.MatchString(address.PostalCode)
	if !postalValid {
		return domaincommerce.AddressInput{}, ErrInvalidAddress
	}
	return address, nil
}

func (s *OrderService) Create(ctx context.Context, userID, cartID int64, idempotencyKey string, address domaincommerce.AddressInput) (domaincommerce.Order, error) {
	return s.create(ctx, userID, cartID, idempotencyKey, address, "")
}

func (s *OrderService) CreateWithCoupon(ctx context.Context, userID, cartID int64, idempotencyKey string, address domaincommerce.AddressInput, couponCode string) (domaincommerce.Order, error) {
	code := strings.ToUpper(strings.TrimSpace(couponCode))
	if code != "" && !couponCodePattern.MatchString(code) {
		return domaincommerce.Order{}, ports.ErrCouponInvalid
	}
	return s.create(ctx, userID, cartID, idempotencyKey, address, code)
}

func (s *OrderService) create(ctx context.Context, userID, cartID int64, idempotencyKey string, address domaincommerce.AddressInput, couponCode string) (domaincommerce.Order, error) {
	if userID <= 0 || cartID <= 0 {
		return domaincommerce.Order{}, ports.ErrForbidden
	}
	if len(strings.TrimSpace(idempotencyKey)) < 16 {
		return domaincommerce.Order{}, ports.ErrForbidden
	}
	if len(idempotencyKey) > 200 {
		idempotencyKey = idempotencyKey[:200]
	}
	var err error
	address, err = NormalizeAddressInput(address)
	if err != nil {
		return domaincommerce.Order{}, err
	}
	ctx = domaincommerce.WithDeliveryCountry(ctx, address.CountryCode)
	if couponCode != "" {
		couponRepository, ok := s.repository.(ports.CouponOrderRepository)
		if !ok {
			return domaincommerce.Order{}, fmt.Errorf("coupon checkout is not available")
		}
		return couponRepository.CreateOrderWithCoupon(ctx, userID, cartID, idempotencyKey, address, couponCode)
	}
	return s.repository.CreateOrder(ctx, userID, cartID, idempotencyKey, address)
}

func (s *OrderService) List(ctx context.Context, userID int64, limit int) ([]domaincommerce.Order, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repository.ListOrders(ctx, userID, limit)
}

func (s *OrderService) Get(ctx context.Context, userID int64, orderNumber string) (domaincommerce.OrderDetail, error) {
	if userID <= 0 || strings.TrimSpace(orderNumber) == "" {
		return domaincommerce.OrderDetail{}, ports.ErrOrderNotFound
	}
	return s.repository.GetOrder(ctx, userID, orderNumber)
}

func (s *OrderService) Cancel(ctx context.Context, userID int64, orderNumber string) error {
	if userID <= 0 || strings.TrimSpace(orderNumber) == "" {
		return ports.ErrOrderNotFound
	}
	return s.repository.CancelOrder(ctx, userID, orderNumber)
}
