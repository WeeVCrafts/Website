package ports

import (
	"context"
	"time"

	"github.com/wecratfs/commerce/internal/domain/catalog"
	commerce "github.com/wecratfs/commerce/internal/domain/commerce"
)

type ProductRepository interface {
	ListApproved(ctx context.Context, categorySlug string, limit int) ([]catalog.Product, error)
	GetApprovedBySlug(ctx context.Context, slug string) (catalog.Product, error)
}

type ProductSearchRepository interface {
	Search(ctx context.Context, query, categorySlug string, limit, offset int) ([]catalog.Product, int, error)
	SearchBySlugs(ctx context.Context, slugs []string) ([]catalog.Product, error)
}

// ProductSearchOptionsRepository is an additive capability for callers that
// need stable, shareable search ordering. ProductSearchRepository remains the
// compatibility seam for simple catalogue fixtures.
type ProductSearchOptionsRepository interface {
	SearchWithOptions(ctx context.Context, options ProductSearchOptions) ([]catalog.Product, int, error)
}

// DestinationPricingRepository applies an already-approved country retail
// price after catalogue matching. It never creates or approves a listing.
type DestinationPricingRepository interface {
	ApplyDestinationPricing(context.Context, []catalog.Product, string) error
}

// ProductSearchFacetsRepository is an additive read capability. Facets are
// advisory navigation data and never replace PostgreSQL product hydration.
type ProductSearchFacetsRepository interface {
	SearchFacets(ctx context.Context, options ProductSearchOptions) ([]SearchFacet, error)
}

type ProductSearchOptions struct {
	SkipFacets bool // Server-rendered sections only consume products and totals.
	// DestinationCountry scopes public listings. India is the default and the
	// US path requires an individually approved international listing.
	DestinationCountry           string
	Featured                     bool
	MinPriceCents, MaxPriceCents int64
	ProductIDs                   []int64
	SelectedOnly                 bool
	Query                        string
	CategorySlug                 string
	CategorySlugs                []string
	BrandSlugs                   []string
	Sort                         string
	PriceRange                   string
	InStock                      bool
	OffersOnly                   bool
	DatabaseOnly                 bool
	Limit                        int
	Offset                       int
}

type SearchFacet struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type SearchObservation struct {
	Backend     string
	CacheHit    bool
	Error       bool
	Duration    time.Duration
	ResultCount int
}

type SearchObserver interface {
	ObserveSearch(ctx context.Context, observation SearchObservation)
}

type ApprovedIndexSource interface {
	ListApprovedForIndex(ctx context.Context) ([]SearchDocument, error)
	FindApprovedForIndex(ctx context.Context, productID int64) (*SearchDocument, error)
}

// InternationalCommerceStore owns seller export metadata and Super Admin
// approval. It is intentionally separate from public catalogue search so an
// unapproved product cannot leak into the US catalogue.
type InternationalCommerceStore interface {
	ListInternationalListings(context.Context, int64, string) ([]commerce.InternationalListing, error)
	SaveInternationalListing(context.Context, int64, int64, commerce.InternationalListingInput) (commerce.InternationalListing, error)
	RecommendInternationalRetailPrice(context.Context, int64, int64, commerce.RetailPriceRecommendationRequest) (commerce.InternationalListing, error)
	ReviewInternationalListing(context.Context, int64, int64, string, string) error
	VerifyInternationalHandover(context.Context, int64, string, int64, string) error
	UpdateInternationalFulfillment(context.Context, int64, commerce.InternationalFulfillmentUpdate) error
}

// InternationalCommerceControlsStore is intentionally additive so existing
// listing stores and test doubles remain compatible while Super Admin controls
// gain a dedicated, audited persistence seam.
type InternationalCommerceControlsStore interface {
	GetInternationalCommerceSettings(context.Context) (commerce.InternationalCommerceSettings, error)
	SaveInternationalCommerceSettings(context.Context, int64, commerce.InternationalCommerceSettings) error
}
