package catalog

import (
	"context"
	"errors"
	"strings"

	domain "github.com/wecratfs/commerce/internal/domain/catalog"
	"github.com/wecratfs/commerce/internal/ports"
)

var (
	ErrProductNotFound = errors.New("product not found")
	ErrInvalidLimit    = errors.New("product limit must be between 1 and 100")
)

type Service struct {
	repository ports.ProductRepository
}

func NewService(repository ports.ProductRepository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(ctx context.Context, categorySlug string, limit int) ([]domain.Product, error) {
	return s.ListForCountry(ctx, categorySlug, "IN", limit)
}

// ListForCountry applies destination pricing and hides products that have not
// received an approved destination listing. The domestic path keeps the
// existing repository limit; the US path reads a bounded candidate window so
// an unapproved India-only product cannot consume the whole related-products
// result set.
func (s *Service) ListForCountry(ctx context.Context, categorySlug, country string, limit int) ([]domain.Product, error) {
	if limit < 1 || limit > 100 {
		return nil, ErrInvalidLimit
	}
	country = strings.ToUpper(strings.TrimSpace(country))
	candidateLimit := limit
	if country == "US" {
		candidateLimit = 100
	}
	products, err := s.repository.ListApproved(ctx, strings.TrimSpace(categorySlug), candidateLimit)
	if err != nil {
		return nil, err
	}
	for i := range products {
		products[i].Currency = "INR"
	}
	if pricing, ok := s.repository.(ports.DestinationPricingRepository); ok {
		if err := pricing.ApplyDestinationPricing(ctx, products, country); err != nil {
			return nil, err
		}
	}
	if country != "US" {
		return products, nil
	}
	approved := make([]domain.Product, 0, limit)
	for _, product := range products {
		if product.Currency != "USD" || product.PriceCents <= 0 {
			continue
		}
		approved = append(approved, product)
		if len(approved) == limit {
			break
		}
	}
	return approved, nil
}

func (s *Service) Get(ctx context.Context, slug string) (domain.Product, error) {
	return s.GetForCountry(ctx, slug, "IN")
}

func (s *Service) GetForCountry(ctx context.Context, slug, country string) (domain.Product, error) {
	product, err := s.repository.GetApprovedBySlug(ctx, strings.TrimSpace(slug))
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return domain.Product{}, ErrProductNotFound
		}
		return domain.Product{}, err
	}
	product.Currency = "INR"
	if pricing, ok := s.repository.(ports.DestinationPricingRepository); ok {
		products := []domain.Product{product}
		if err := pricing.ApplyDestinationPricing(ctx, products, country); err != nil {
			return domain.Product{}, err
		}
		product = products[0]
	}
	if normalizeDestinationCountry(country) == "US" && (product.Currency != "USD" || product.PriceCents <= 0) {
		return domain.Product{}, ErrProductNotFound
	}
	return product, nil
}
