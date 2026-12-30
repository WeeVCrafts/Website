package catalog

import (
	"context"
	"errors"
	"testing"

	domain "github.com/wecratfs/commerce/internal/domain/catalog"
	"github.com/wecratfs/commerce/internal/ports"
)

type fakeRepository struct {
	products []domain.Product
	listErr  error
	getErr   error
	seenCtx  context.Context
}

type destinationPricingRepository struct {
	*fakeRepository
	seenCountry string
}

func (f *destinationPricingRepository) ApplyDestinationPricing(_ context.Context, products []domain.Product, country string) error {
	f.seenCountry = country
	for i := range products {
		products[i].PriceCents = 1299
		products[i].Currency = "USD"
	}
	return nil
}

func (f *fakeRepository) ListApproved(ctx context.Context, _ string, _ int) ([]domain.Product, error) {
	f.seenCtx = ctx
	return f.products, f.listErr
}

func (f *fakeRepository) GetApprovedBySlug(ctx context.Context, _ string) (domain.Product, error) {
	f.seenCtx = ctx
	if f.getErr != nil {
		return domain.Product{}, f.getErr
	}
	return f.products[0], nil
}

func TestListRejectsInvalidLimit(t *testing.T) {
	service := NewService(&fakeRepository{})

	if _, err := service.List(context.Background(), "", 0); !errors.Is(err, ErrInvalidLimit) {
		t.Fatalf("expected invalid limit error, got %v", err)
	}
	if _, err := service.List(context.Background(), "", 101); !errors.Is(err, ErrInvalidLimit) {
		t.Fatalf("expected invalid limit error, got %v", err)
	}
}

func TestListPropagatesContextAndRepositoryResult(t *testing.T) {
	repository := &fakeRepository{products: []domain.Product{{Slug: "real-product"}}}
	service := NewService(repository)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	products, err := service.List(ctx, "natural-care", 24)
	if err != nil {
		t.Fatalf("list products: %v", err)
	}
	if len(products) != 1 || products[0].Slug != "real-product" {
		t.Fatalf("unexpected products: %#v", products)
	}
	if repository.seenCtx != ctx {
		t.Fatal("application service did not propagate context")
	}
}

func TestGetPropagatesNotFound(t *testing.T) {
	service := NewService(&fakeRepository{getErr: ports.ErrNotFound})

	if _, err := service.Get(context.Background(), "missing"); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestGetForCountryAppliesApprovedDestinationPrice(t *testing.T) {
	repository := &destinationPricingRepository{fakeRepository: &fakeRepository{products: []domain.Product{{Slug: "real-product", PriceCents: 1900}}}}
	service := NewService(repository)

	product, err := service.GetForCountry(context.Background(), "real-product", "US")
	if err != nil {
		t.Fatalf("get US product: %v", err)
	}
	if product.PriceCents != 1299 || product.Currency != "USD" || repository.seenCountry != "US" {
		t.Fatalf("destination price was not applied: product=%+v country=%q", product, repository.seenCountry)
	}
}

type selectiveDestinationPricingRepository struct{ *fakeRepository }

func (f *selectiveDestinationPricingRepository) ApplyDestinationPricing(_ context.Context, products []domain.Product, country string) error {
	if country != "US" {
		return nil
	}
	for i := range products {
		if products[i].ID == 2 {
			products[i].PriceCents = 2499
			products[i].Currency = "USD"
		}
	}
	return nil
}

func TestListForCountryExcludesUnapprovedUSProducts(t *testing.T) {
	repository := &selectiveDestinationPricingRepository{fakeRepository: &fakeRepository{products: []domain.Product{
		{ID: 1, Slug: "india-only"}, {ID: 2, Slug: "approved-us"},
	}}}
	products, err := NewService(repository).ListForCountry(context.Background(), "gifts", "US", 8)
	if err != nil {
		t.Fatalf("list US products: %v", err)
	}
	if len(products) != 1 || products[0].Slug != "approved-us" || products[0].Currency != "USD" {
		t.Fatalf("US products = %#v, want only approved destination listing", products)
	}
}

func TestUSProductDetailDoesNotFallbackToDomesticPrice(t *testing.T) {
	repo := &fakeRepository{products: []domain.Product{{Slug: "local", PriceCents: 35000}}}
	if _, err := NewService(repo).GetForCountry(context.Background(), "local", "US"); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("expected unavailable, got %v", err)
	}
}
