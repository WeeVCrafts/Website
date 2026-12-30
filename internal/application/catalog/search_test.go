package catalog

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	domain "github.com/wecratfs/commerce/internal/domain/catalog"
	"github.com/wecratfs/commerce/internal/ports"
)

type searchRepository struct {
	searchProducts []domain.Product
	searchTotal    int
	hydrated       []domain.Product
	searchCalls    int
	hydrateCalls   int
	facets         []ports.SearchFacet
}

func (r *searchRepository) Search(context.Context, string, string, int, int) ([]domain.Product, int, error) {
	r.searchCalls++
	return r.searchProducts, r.searchTotal, nil
}

func (r *searchRepository) SearchBySlugs(_ context.Context, slugs []string) ([]domain.Product, error) {
	r.hydrateCalls++
	if len(slugs) == 0 {
		return []domain.Product{}, nil
	}
	return r.hydrated, nil
}

func (r *searchRepository) SearchFacets(context.Context, ports.ProductSearchOptions) ([]ports.SearchFacet, error) {
	return r.facets, nil
}

type searchObserver struct {
	observations []ports.SearchObservation
}

func (o *searchObserver) ObserveSearch(_ context.Context, observation ports.SearchObservation) {
	o.observations = append(o.observations, observation)
}

type searchEngine struct {
	result  ports.SearchResult
	err     error
	calls   int
	request ports.SearchRequest
}

func (e *searchEngine) Search(_ context.Context, request ports.SearchRequest) (ports.SearchResult, error) {
	e.calls++
	e.request = request
	return e.result, e.err
}

type searchCache struct {
	mu      sync.Mutex
	value   []byte
	getErr  error
	setCall int
}

func (c *searchCache) Get(context.Context, string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.value...), c.getErr
}
func (c *searchCache) Set(_ context.Context, _ string, value []byte, _ int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value = append([]byte(nil), value...)
	c.getErr = nil
	c.setCall++
	return nil
}
func (c *searchCache) Delete(context.Context, string) error { return nil }

func TestSearchServiceUsesEngineAndHydratesFromDatabase(t *testing.T) {
	repository := &searchRepository{
		hydrated:       []domain.Product{{Slug: "soap"}},
		searchProducts: []domain.Product{{Slug: "fallback"}},
		searchTotal:    1,
	}
	engine := &searchEngine{result: ports.SearchResult{ProductSlugs: []string{"soap", "soap", ""}, Total: 7}}
	service := NewSearchServiceWithEngine(repository, nil, engine)

	products, total, err := service.Search(context.Background(), "sope", "", 24, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if total != 7 || len(products) != 1 || products[0].Slug != "soap" {
		t.Fatalf("unexpected hydrated search result: total=%d products=%+v", total, products)
	}
	if engine.calls != 1 || repository.hydrateCalls != 1 || repository.searchCalls != 0 {
		t.Fatalf("expected Meilisearch + DB hydration path, engine=%d hydrate=%d postgres=%d", engine.calls, repository.hydrateCalls, repository.searchCalls)
	}
}

func TestSearchServiceExpandsRegionalCraftTermsBeforeIndexLookup(t *testing.T) {
	repository := &searchRepository{hydrated: []domain.Product{{Slug: "handloom-saree"}}}
	engine := &searchEngine{result: ports.SearchResult{ProductSlugs: []string{"handloom-saree"}, Total: 1}}
	service := NewSearchServiceWithEngine(repository, nil, engine)

	if _, _, err := service.Search(context.Background(), "చేనేత साड़ी", "", 24, 0); err != nil {
		t.Fatalf("regional search: %v", err)
	}
	if engine.calls != 1 || engine.request.Query != "handloom saree" {
		t.Fatalf("regional terms were not expanded: calls=%d query=%q", engine.calls, engine.request.Query)
	}
}

func TestSearchServiceUsesDatabaseForEmptyQueryOrDatabaseOnly(t *testing.T) {
	repository := &searchRepository{searchProducts: []domain.Product{{Slug: "soap"}}, searchTotal: 1}
	engine := &searchEngine{result: ports.SearchResult{ProductSlugs: []string{"soap"}, Total: 1}}
	service := NewSearchServiceWithEngine(repository, nil, engine)

	products, total, err := service.SearchWithOptions(context.Background(), "", "", SearchSortRelevance, 12, 0)
	if err != nil || total != 1 || len(products) != 1 {
		t.Fatalf("search options failed: total=%d products=%+v err=%v", total, products, err)
	}
	if engine.calls != 0 || repository.searchCalls != 1 {
		t.Fatal("empty query should browse directly from PostgreSQL")
	}

	_, _, _, err = service.SearchWithFilters(context.Background(), ports.ProductSearchOptions{Query: "soap", DatabaseOnly: true, Limit: 12})
	if err != nil || engine.calls != 0 || repository.searchCalls != 2 {
		t.Fatalf("DatabaseOnly search should skip engine: engine=%d postgres=%d err=%v", engine.calls, repository.searchCalls, err)
	}
}

func TestSearchServiceNormalizesAndForwardsListingFilters(t *testing.T) {
	repository := &listingSearchRepository{searchRepository: &searchRepository{searchProducts: []domain.Product{{Slug: "soap"}}, searchTotal: 1}}
	engine := &searchEngine{result: ports.SearchResult{ProductSlugs: []string{"soap"}, Total: 1}}
	service := NewSearchServiceWithEngine(repository, nil, engine)

	products, total, _, err := service.SearchWithFilters(context.Background(), ports.ProductSearchOptions{
		CategorySlugs: []string{" Crafts ", "crafts", "Textiles"}, BrandSlugs: []string{"HANDLOOM-HOUSE"},
		PriceRange: "2500-5000", InStock: true, OffersOnly: true, Sort: SearchSortNewest, Limit: 24,
	})
	if err != nil || total != 1 || len(products) != 1 {
		t.Fatalf("search filters: %v", err)
	}
	options := repository.options
	if engine.calls != 0 || len(options.CategorySlugs) != 2 || options.CategorySlugs[0] != "crafts" || options.CategorySlugs[1] != "textiles" ||
		len(options.BrandSlugs) != 1 || options.BrandSlugs[0] != "handloom-house" || options.PriceRange != "2500-5000" || !options.InStock || !options.OffersOnly || options.Sort != SearchSortNewest {
		t.Fatalf("listing filters were not normalized and sent to PostgreSQL: index=%d options=%+v", engine.calls, options)
	}
}

func TestSearchServiceRoutesUSCatalogueToPostgresApprovalFilter(t *testing.T) {
	repository := &listingSearchRepository{searchRepository: &searchRepository{searchProducts: []domain.Product{{Slug: "us-approved", Currency: "USD", PriceCents: 4999}, {Slug: "india-only", Currency: "INR", PriceCents: 12300}}, searchTotal: 2}}
	engine := &searchEngine{result: ports.SearchResult{ProductSlugs: []string{"stale"}, Total: 1}}
	service := NewSearchServiceWithEngine(repository, nil, engine)

	products, total, _, err := service.SearchWithFilters(context.Background(), ports.ProductSearchOptions{DestinationCountry: "us", Query: "craft", Limit: 24})
	if err != nil || total != 1 || len(products) != 1 || products[0].Slug != "us-approved" {
		t.Fatalf("US listing search: total=%d products=%+v err=%v", total, products, err)
	}
	if engine.calls != 0 || !repository.options.DatabaseOnly || repository.options.DestinationCountry != "US" {
		t.Fatalf("US listing was not forced through approval-aware PostgreSQL path: engine=%d options=%+v", engine.calls, repository.options)
	}
}

type listingSearchRepository struct {
	*searchRepository
	options ports.ProductSearchOptions
}

func (r *listingSearchRepository) SearchWithOptions(_ context.Context, options ports.ProductSearchOptions) ([]domain.Product, int, error) {
	r.options = options
	return r.searchProducts, r.searchTotal, nil
}

func TestSearchServiceUsesDatabaseForLiveListingFilters(t *testing.T) {
	repository := &listingSearchRepository{searchRepository: &searchRepository{
		searchProducts: []domain.Product{{Slug: "current"}}, searchTotal: 1,
	}}
	engine := &searchEngine{result: ports.SearchResult{ProductSlugs: []string{"stale"}, Total: 0}}
	service := NewSearchServiceWithEngine(repository, nil, engine)

	products, total, err := service.SearchWithOptions(context.Background(), "", "crafts", SearchSortPriceDesc, 24, 0)
	if err != nil || total != 1 || len(products) != 1 || products[0].Slug != "current" {
		t.Fatalf("listing did not use current database results: total=%d products=%+v err=%v", total, products, err)
	}
	if engine.calls != 0 || repository.options.CategorySlug != "crafts" || repository.options.Sort != SearchSortPriceDesc {
		t.Fatalf("filtered listing was not routed to PostgreSQL: engine=%d options=%+v", engine.calls, repository.options)
	}

	_, _, _, err = service.SearchWithFilters(context.Background(), ports.ProductSearchOptions{DatabaseOnly: true, Limit: 24})
	if err != nil || engine.calls != 0 || !repository.options.DatabaseOnly {
		t.Fatalf("unfiltered live listing did not use PostgreSQL: engine=%d options=%+v err=%v", engine.calls, repository.options, err)
	}
}

func TestSearchServiceReturnsFacetsAndObservesBackend(t *testing.T) {
	repository := &searchRepository{
		hydrated: []domain.Product{{Slug: "soap"}},
		facets:   []ports.SearchFacet{{Value: "natural-care", Label: "Natural care", Count: 3}},
	}
	observer := &searchObserver{}
	engine := &searchEngine{result: ports.SearchResult{ProductSlugs: []string{"soap"}, Total: 3, Facets: []ports.SearchFacet{{Value: "stale-primary", Label: "Old name", Count: 1}}}}
	service := NewSearchServiceWithEngineAndObserver(repository, nil, engine, observer)

	_, total, facets, err := service.SearchWithOptionsAndFacets(context.Background(), "soap", "", "", 24, 0)
	if err != nil || total != 3 || len(facets) != 1 || facets[0].Value != "natural-care" {
		t.Fatalf("unexpected search facets: total=%d facets=%+v err=%v", total, facets, err)
	}
	if len(observer.observations) != 1 || observer.observations[0].Backend != "meilisearch" || observer.observations[0].Error {
		t.Fatalf("unexpected search observation: %+v", observer.observations)
	}
}

func TestSearchServiceFallsBackToPostgresWhenIndexUnavailable(t *testing.T) {
	repository := &searchRepository{searchProducts: []domain.Product{{Slug: "fallback"}}, searchTotal: 1}
	engine := &searchEngine{err: errors.New("index unavailable")}
	service := NewSearchServiceWithEngine(repository, nil, engine)

	products, total, err := service.Search(context.Background(), "soap", "", 24, 0)
	if err != nil {
		t.Fatalf("fallback search: %v", err)
	}
	if total != 1 || len(products) != 1 || products[0].Slug != "fallback" || repository.searchCalls != 1 {
		t.Fatalf("unexpected fallback result: total=%d products=%+v postgres=%d", total, products, repository.searchCalls)
	}
}

func TestSearchServiceUsesDisposableCacheBeforeBackends(t *testing.T) {
	cache := &searchCache{value: []byte(`{"products":[{"slug":"cached"}],"total":1}`)}
	repository := &searchRepository{}
	engine := &searchEngine{err: errors.New("should not be called")}
	service := NewSearchServiceWithEngine(repository, cache, engine)

	products, total, err := service.Search(context.Background(), "soap", "", 24, 0)
	if err != nil {
		t.Fatalf("cached search: %v", err)
	}
	if total != 1 || len(products) != 1 || products[0].Slug != "cached" || repository.searchCalls != 0 || engine.calls != 0 || cache.setCall != 0 {
		t.Fatalf("unexpected cached result: total=%d products=%+v postgres=%d engine=%d sets=%d", total, products, repository.searchCalls, engine.calls, cache.setCall)
	}
}

func TestSearchServiceDeduplicatesConcurrentCacheMisses(t *testing.T) {
	repository := &blockingSearchRepository{started: make(chan struct{}), release: make(chan struct{})}
	service := NewSearchService(repository, &searchCache{getErr: ports.ErrCacheMiss})
	const callers = 12
	results := make(chan error, callers)
	var group sync.WaitGroup
	for i := 0; i < callers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := service.Search(context.Background(), "soap", "", 24, 0)
			results <- err
		}()
	}
	<-repository.started
	close(repository.release)
	group.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatalf("deduplicated search failed: %v", err)
		}
	}
	if calls := repository.calls.Load(); calls != 1 {
		t.Fatalf("expected one backend search on concurrent cache miss, got %d", calls)
	}
}

type blockingSearchRepository struct {
	started     chan struct{}
	startedOnce sync.Once
	release     chan struct{}
	calls       atomic.Int32
}

func (r *blockingSearchRepository) Search(context.Context, string, string, int, int) ([]domain.Product, int, error) {
	r.calls.Add(1)
	r.startedOnce.Do(func() { close(r.started) })
	<-r.release
	return []domain.Product{{Slug: "deduplicated"}}, 1, nil
}

func (r *blockingSearchRepository) SearchBySlugs(context.Context, []string) ([]domain.Product, error) {
	return []domain.Product{}, nil
}

func TestWebSectionsSkipFacetsWithoutChangingAPIResults(t *testing.T) {
	repo := &searchRepository{searchProducts: []domain.Product{{Slug: "test"}}, searchTotal: 1, facets: []ports.SearchFacet{{Value: "craft", Count: 1}}}
	search := NewSearchService(repo, nil)
	for _, skip := range []bool{true, false} {
		products, total, facets, err := search.SearchWithFilters(context.Background(), ports.ProductSearchOptions{SkipFacets: skip, DatabaseOnly: true})
		if err != nil || total != 1 || len(products) != 1 || products[0].Slug != "test" || (len(facets) == 0) != skip {
			t.Fatalf("skip=%t total=%d facets=%v error=%v", skip, total, facets, err)
		}
	}
}
