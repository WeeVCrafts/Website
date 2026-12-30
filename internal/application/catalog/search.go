package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	domaincatalog "github.com/wecratfs/commerce/internal/domain/catalog"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/ports"
)

type SearchService struct {
	repository ports.ProductSearchRepository
	cache      ports.Cache
	engine     ports.SearchEngine
	observer   ports.SearchObserver
	flight     searchFlight
}

const (
	SearchSortRelevance = ""
	SearchSortPriceAsc  = "price_asc"
	SearchSortPriceDesc = "price_desc"
	SearchSortNewest    = "newest"
)

// regionalSearchAliases keeps discovery useful when a catalog's authoritative
// product copy is currently English but a customer searches in Hindi or
// Telugu. The expansion is deliberately small and additive: it normalizes
// common craft/category terms to the existing indexed vocabulary, never writes
// translated text into product records, and leaves unknown words untouched.
var regionalSearchAliases = map[string]string{
	// Hindi
	"साबुन": "soap", "हस्तशिल्प": "handmade", "हस्तकला": "handmade",
	"शिल्प": "craft", "कपड़ा": "textiles", "कपड़े": "textiles", "कपड़े": "textiles",
	"साड़ी": "saree", "साडी": "saree", "चेन": "jewelry", "आभूषण": "jewelry",
	"पीतल": "brass", "मिट्टी": "pottery", "कुम्हार": "pottery", "घर": "home",
	"उपहार": "gift", "बैग": "bag", "मोमबत्ती": "candle", "लकड़ी": "wood",
	// Telugu
	"సబ్బు": "soap", "చేతిపని": "handmade", "చేనేత": "handloom", "హస్తకళ": "handmade", "శిల్పం": "craft",
	"వస్త్రం": "textiles", "చీర": "saree", "నగలు": "jewelry", "ఆభరణాలు": "jewelry",
	"ఇత్తడి": "brass", "మట్టి": "pottery", "కుండలు": "pottery", "ఇల్లు": "home",
	"బహుమతి": "gift", "బ్యాగ్": "bag", "కొవ్వొత్తి": "candle", "చెక్క": "wood",
}

func NewSearchService(repository ports.ProductSearchRepository, cache ports.Cache) *SearchService {
	return NewSearchServiceWithEngine(repository, cache, nil)
}

func NewSearchServiceWithEngine(repository ports.ProductSearchRepository, cache ports.Cache, engine ports.SearchEngine) *SearchService {
	return &SearchService{repository: repository, cache: cache, engine: engine}
}

func NewSearchServiceWithEngineAndObserver(repository ports.ProductSearchRepository, cache ports.Cache, engine ports.SearchEngine, observer ports.SearchObserver) *SearchService {
	return &SearchService{repository: repository, cache: cache, engine: engine, observer: observer}
}

func (s *SearchService) Search(ctx context.Context, query, category string, limit, offset int) ([]domaincatalog.Product, int, error) {
	return s.SearchWithOptions(ctx, query, category, SearchSortRelevance, limit, offset)
}

func (s *SearchService) SearchWithOptions(ctx context.Context, query, category, sort string, limit, offset int) ([]domaincatalog.Product, int, error) {
	products, total, _, err := s.SearchWithOptionsAndFacets(ctx, query, category, sort, limit, offset)
	return products, total, err
}

func (s *SearchService) SearchWithOptionsAndFacets(ctx context.Context, query, category, sort string, limit, offset int) ([]domaincatalog.Product, int, []ports.SearchFacet, error) {
	return s.SearchWithFilters(ctx, ports.ProductSearchOptions{Query: query, CategorySlug: category, Sort: sort, Limit: limit, Offset: offset})
}

func (s *SearchService) SearchWithFilters(ctx context.Context, options ports.ProductSearchOptions) ([]domaincatalog.Product, int, []ports.SearchFacet, error) {
	// Customer results always use the same authoritative matching and ordering.

	if options.Featured {
		options.InStock = true
		options.DatabaseOnly = true
	}
	started := time.Now()
	if options.Limit <= 0 || options.Limit > 48 {
		options.Limit = 24
	}
	if options.Offset < 0 || options.Offset > 10000 {
		options.Offset = 0
	}
	options.Query = normalizeSearchQuery(options.Query)
	if len([]rune(options.Query)) > 200 {
		return nil, 0, nil, fmt.Errorf("search query exceeds 200 characters")
	}
	options.Sort = normalizeSearchSort(options.Sort)
	options.PriceRange = normalizePriceRange(options.PriceRange)
	if options.CategorySlug != "" {
		options.CategorySlug = normalizeSlug(options.CategorySlug)
	}
	options.CategorySlugs = normalizeSlugs(options.CategorySlugs)
	options.BrandSlugs = normalizeSlugs(options.BrandSlugs)
	options.DestinationCountry = normalizeDestinationCountry(options.DestinationCountry)
	if options.DestinationCountry == "US" {
		// The disposable index is built from the India catalogue. US visibility
		// is a PostgreSQL-authoritative approval decision until the index carries
		// country-specific documents.
		options.DatabaseOnly = true
		// Domestic price bands and strike-through discounts do not apply to US retail.
		switch options.PriceRange {
		case "usd-under-25":
			options.MaxPriceCents = 2499
		case "usd-25-50":
			options.MinPriceCents, options.MaxPriceCents = 2500, 4999
		case "usd-50-100":
			options.MinPriceCents, options.MaxPriceCents = 5000, 9999
		case "usd-100-plus":
			options.MinPriceCents = 10000
		}
		options.PriceRange = ""
		if options.OffersOnly {
			return []domaincatalog.Product{}, 0, nil, nil
		}
	} else if strings.HasPrefix(options.PriceRange, "usd-") {
		options.PriceRange = ""
	}
	cacheKeyBytes, _ := json.Marshal(options)
	var revision int64
	if source, ok := s.repository.(interface {
		CatalogRevision(context.Context) (int64, error)
	}); ok {
		var err error
		revision, err = source.CatalogRevision(ctx)
		if err != nil {
			return nil, 0, nil, err
		}
	}
	rev, _ := storefront.Current(ctx)
	cacheKey := fmt.Sprintf("catalog:search:%d:%d:%x", rev.ID, revision, sha256.Sum256(cacheKeyBytes))
	if s.cache != nil && !options.DatabaseOnly && !options.InStock {
		if value, err := s.cache.Get(ctx, cacheKey); err == nil {
			var cached searchResult
			if json.Unmarshal(value, &cached) == nil {
				s.observe(ctx, ports.SearchObservation{Backend: "cache", CacheHit: true, Duration: time.Since(started), ResultCount: len(cached.Products)})
				return cached.Products, cached.Total, cached.Facets, nil
			}
		}
	}
	call, leader := s.flight.begin(cacheKey)
	if !leader {
		select {
		case <-call.done:
			return call.result.Products, call.result.Total, call.result.Facets, call.err
		case <-ctx.Done():
			return nil, 0, nil, ctx.Err()
		}
	}
	result, err := s.searchBackend(ctx, options, cacheKey)
	s.flight.finish(cacheKey, call, result, err)
	s.observe(ctx, ports.SearchObservation{Backend: result.Backend, Error: err != nil, Duration: time.Since(started), ResultCount: len(result.Products)})
	return result.Products, result.Total, result.Facets, err
}

func normalizeSearchQuery(query string) string {
	fields := strings.Fields(query)
	for i, field := range fields {
		trimmed := strings.Trim(field, ".,!?;:()[]{}\"'“”‘’")
		if trimmed == "" {
			continue
		}
		if alias, ok := regionalSearchAliases[strings.ToLower(trimmed)]; ok {
			fields[i] = strings.Replace(field, trimmed, alias, 1)
		}
	}
	return strings.Join(fields, " ")
}

func (s *SearchService) searchBackend(ctx context.Context, options ports.ProductSearchOptions, cacheKey string) (searchResult, error) {
	if s.canUseSearchEngine(options) {
		indexed, err := s.engine.Search(ctx, ports.SearchRequest{
			Query:         options.Query,
			CategorySlug:  options.CategorySlug,
			CategorySlugs: options.CategorySlugs,
			BrandSlugs:    options.BrandSlugs,
			Sort:          options.Sort,
			PriceRange:    options.PriceRange,
			InStock:       options.InStock,
			OffersOnly:    options.OffersOnly,
			Limit:         options.Limit,
			Offset:        options.Offset,
		})
		if err == nil {
			slugs := dedupeSlugs(indexed.ProductSlugs)
			if len(slugs) > 0 {
				products, hydrateErr := s.repository.SearchBySlugs(ctx, slugs)
				if hydrateErr == nil && len(products) > 0 {
					ensureProductCurrency(products)
					total := indexed.Total
					if total < len(products) {
						total = len(products)
					}
					result := searchResult{Products: products, Total: total, Facets: s.searchFacets(ctx, options), Backend: "meilisearch"}
					s.storeCachedResult(ctx, cacheKey, options, result)
					return result, nil
				}
			}
		}
	}
	var products []domaincatalog.Product
	var total int
	var err error
	if advanced, ok := s.repository.(ports.ProductSearchOptionsRepository); ok {
		products, total, err = advanced.SearchWithOptions(ctx, options)
	} else {
		products, total, err = s.repository.Search(ctx, options.Query, options.CategorySlug, options.Limit, options.Offset)
	}
	if err != nil {
		return searchResult{}, err
	}
	if pricing, ok := s.repository.(ports.DestinationPricingRepository); ok {
		if err := pricing.ApplyDestinationPricing(ctx, products, options.DestinationCountry); err != nil {
			return searchResult{}, err
		}
	}
	ensureProductCurrency(products)
	if options.DestinationCountry == "US" {
		visible := products[:0]
		for _, p := range products {
			if p.Currency == "USD" && p.PriceCents > 0 {
				visible = append(visible, p)
			}
		}
		total = max(0, total-(len(products)-len(visible)))
		products = visible
	}
	result := searchResult{Products: products, Total: total, Facets: s.searchFacets(ctx, options), Backend: "postgresql"}
	s.storeCachedResult(ctx, cacheKey, options, result)
	return result, nil
}

func ensureProductCurrency(products []domaincatalog.Product) {
	for i := range products {
		if products[i].Currency == "" {
			products[i].Currency = "INR"
		}
	}
}

func (s *SearchService) canUseSearchEngine(options ports.ProductSearchOptions) bool {
	return s.engine != nil && !options.DatabaseOnly && !options.Featured && !options.SelectedOnly &&
		options.MinPriceCents == 0 && options.MaxPriceCents == 0 && options.PriceRange != "under-1500" &&
		strings.TrimSpace(options.Query) != ""
}

func normalizeDestinationCountry(country string) string {
	switch strings.ToUpper(strings.TrimSpace(country)) {
	case "US":
		return "US"
	case "IN", "":
		return "IN"
	default:
		return "IN"
	}
}

func (s *SearchService) storeCachedResult(ctx context.Context, cacheKey string, options ports.ProductSearchOptions, result searchResult) {
	if s.cache != nil && !options.DatabaseOnly && !options.InStock {
		if value, marshalErr := json.Marshal(result); marshalErr == nil {
			_ = s.cache.Set(ctx, cacheKey, value, 30)
		}
	}
}

func dedupeSlugs(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	slugs := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		slugs = append(slugs, value)
	}
	return slugs
}

func requiresDatabaseSearch(options ports.ProductSearchOptions) bool {
	return options.CategorySlug != "" || len(options.CategorySlugs) > 0 || len(options.BrandSlugs) > 0 ||
		options.SelectedOnly || options.MinPriceCents > 0 || options.MaxPriceCents > 0 || options.PriceRange != "" || options.InStock || options.OffersOnly || options.DatabaseOnly || options.Sort != "" || options.Offset > 0
}

func (s *SearchService) searchFacets(ctx context.Context, options ports.ProductSearchOptions) []ports.SearchFacet {
	if options.SkipFacets {
		return nil
	}
	provider, ok := s.repository.(ports.ProductSearchFacetsRepository)
	if !ok {
		return nil
	}
	facets, err := provider.SearchFacets(ctx, options)
	if err != nil {
		return nil
	}
	return facets
}

func normalizePriceRange(value string) string {
	switch value {
	case "usd-under-25", "usd-25-50", "usd-50-100", "usd-100-plus", "under-1500", "under-1000", "1000-2500", "2500-5000", "over-5000":
		return value
	default:
		return ""
	}
}

func normalizeSlugs(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || len(value) > 120 {
			continue
		}
		valid := true
		for _, char := range value {
			if !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-') {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func normalizeSlug(value string) string {
	values := normalizeSlugs([]string{value})
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (s *SearchService) observe(ctx context.Context, observation ports.SearchObservation) {
	if s.observer != nil {
		s.observer.ObserveSearch(ctx, observation)
	}
}

func normalizeSearchSort(sort string) string {
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case SearchSortPriceAsc:
		return SearchSortPriceAsc
	case SearchSortPriceDesc:
		return SearchSortPriceDesc
	case SearchSortNewest:
		return SearchSortNewest
	default:
		return SearchSortRelevance
	}
}

type searchCall struct {
	done   chan struct{}
	result searchResult
	err    error
}

type searchFlight struct {
	mu    sync.Mutex
	calls map[string]*searchCall
}

func (f *searchFlight) begin(key string) (*searchCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = make(map[string]*searchCall)
	}
	if call, exists := f.calls[key]; exists {
		return call, false
	}
	call := &searchCall{done: make(chan struct{})}
	f.calls[key] = call
	return call, true
}

func (f *searchFlight) finish(key string, call *searchCall, result searchResult, err error) {
	f.mu.Lock()
	call.result = result
	call.err = err
	delete(f.calls, key)
	close(call.done)
	f.mu.Unlock()
}

func normalizeSearchSlugs(slugs []string) []string {
	result := make([]string, 0, len(slugs))
	seen := make(map[string]struct{}, len(slugs))
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if _, exists := seen[slug]; exists {
			continue
		}
		seen[slug] = struct{}{}
		result = append(result, slug)
	}
	return result
}

type searchResult struct {
	Products []domaincatalog.Product `json:"products"`
	Total    int                     `json:"total"`
	Facets   []ports.SearchFacet     `json:"facets,omitempty"`
	Backend  string                  `json:"-"`
}
