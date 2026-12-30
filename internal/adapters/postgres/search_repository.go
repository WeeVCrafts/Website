package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domaincatalog "github.com/wecratfs/commerce/internal/domain/catalog"
	"github.com/wecratfs/commerce/internal/ports"
)

type ProductSearchRepository struct {
	pool *pgxpool.Pool
}

func NewProductSearchRepository(pool *pgxpool.Pool) *ProductSearchRepository {
	return &ProductSearchRepository{pool: pool}
}

func (r *ProductSearchRepository) ApplyDestinationPricing(ctx context.Context, products []domaincatalog.Product, country string) error {
	for i := range products {
		products[i].Currency = "INR"
	}
	if !strings.EqualFold(strings.TrimSpace(country), "US") || len(products) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(products))
	for _, product := range products {
		ids = append(ids, product.ID)
	}
	rows, err := r.pool.Query(ctx, `SELECT product_id,retail_price_minor FROM international_product_listings WHERE country_code='US' AND status='approved' AND retail_price_minor>0 AND product_id=ANY($1::bigint[])`, ids)
	if err != nil {
		return fmt.Errorf("load destination prices: %w", err)
	}
	defer rows.Close()
	prices := make(map[int64]int64, len(ids))
	for rows.Next() {
		var id, price int64
		if err := rows.Scan(&id, &price); err != nil {
			return err
		}
		prices[id] = price
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range products {
		if price, ok := prices[products[i].ID]; ok {
			products[i].PriceCents = price
			products[i].CompareAtCents = 0
			products[i].HasCompareAt = false
			products[i].Currency = "USD"
		}
	}
	return nil
}

func (r *ProductSearchRepository) RefreshFeaturedPopularity(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `SELECT refresh_featured_popularity()`)
	return err
}

func (r *ProductSearchRepository) Search(ctx context.Context, query, categorySlug string, limit, offset int) ([]domaincatalog.Product, int, error) {
	return r.SearchWithOptions(ctx, ports.ProductSearchOptions{Query: query, CategorySlug: categorySlug, Limit: limit, Offset: offset})
}

func (r *ProductSearchRepository) SearchWithOptions(ctx context.Context, options ports.ProductSearchOptions) ([]domaincatalog.Product, int, error) {
	options.DestinationCountry = normalizeCatalogCountry(options.DestinationCountry)
	if options.Featured {
		options.InStock = true
	}
	query := options.Query
	categories := append([]string(nil), options.CategorySlugs...)
	if options.CategorySlug != "" {
		categories = append(categories, options.CategorySlug)
	}
	limit := options.Limit
	offset := options.Offset
	if limit <= 0 || limit > 48 {
		limit = 24
	}
	if offset < 0 {
		offset = 0
	}
	priceExpr := "pv.price_cents"
	if options.DestinationCountry == "US" {
		// US filters and ordering must use the approved USD retail amount, not
		// the seller's INR variant price used by the India catalogue.
		priceExpr = "COALESCE((SELECT ipl.retail_price_minor FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code='US' AND ipl.status='approved' ORDER BY ipl.updated_at DESC LIMIT 1),0)"
	}
	orderBy := "p.featured_rank ASC, p.id ASC"
	if query != "" {
		orderBy = "catalog_search_score(sd,$1) DESC,p.id ASC"
	}
	if options.Featured {
		orderBy = "p.featured_pinned DESC,CASE WHEN p.featured_pinned THEN p.featured_rank ELSE 1000001 END,coalesce(fp.paid_units,0) DESC,p.created_at DESC,p.id ASC"
	}
	switch options.Sort {
	case "price_asc":
		orderBy = priceExpr + " ASC, p.id ASC"
	case "price_desc":
		orderBy = priceExpr + " DESC, p.id DESC"
	case "newest":
		orderBy = "p.created_at DESC, p.id DESC"
	}
	if options.SelectedOnly {
		orderBy = "array_position($11::bigint[],p.id),p.id"
	}
	var total int
	// Full-text and exact-SKU matches have positive scores by definition. Run
	// the more expensive fuzzy score predicate only for fuzzy candidates; keep
	// the identical predicate in rows, totals and facets below.
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT p.id)
		FROM products p
		JOIN product_search_documents sd ON sd.product_id=p.id
		LEFT JOIN featured_popularity fp ON fp.product_id=p.id
		JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
		JOIN LATERAL (
			SELECT candidate.id, candidate.sku, candidate.price_cents, candidate.compare_at_cents
			FROM product_variants candidate
			LEFT JOIN inventory_stock candidate_stock ON candidate_stock.variant_id = candidate.id
			WHERE candidate.product_id = p.id AND candidate.status = 'active'
			ORDER BY (COALESCE(candidate_stock.available_quantity, 0) > 0) DESC, candidate.id
			LIMIT 1
		) pv ON TRUE
		LEFT JOIN inventory_stock i ON i.variant_id = pv.id
		WHERE p.status = 'approved'
		  AND ($1 = '' OR (sd.document @@ plainto_tsquery('simple',$1) OR lower(btrim($1))=ANY(sd.skus) OR (p.id IN (SELECT product_id FROM catalog_search_candidates($1)) AND catalog_search_score(sd,$1)>0)))
		  AND (COALESCE(cardinality($2::text[]), 0) = 0 OR EXISTS(SELECT 1 FROM product_categories selected_category WHERE selected_category.product_id=p.id AND selected_category.category_slug=ANY($2::text[])))
		  AND (COALESCE(cardinality($3::text[]), 0) = 0 OR p.brand_slug = ANY($3::text[]))
		  AND ($4 = '' OR ($4 = 'under-1500' AND `+priceExpr+` < 150000) OR ($4 = 'under-1000' AND `+priceExpr+` < 100000)
		       OR ($4 = '1000-2500' AND `+priceExpr+` >= 100000 AND `+priceExpr+` < 250000)
		       OR ($4 = '2500-5000' AND `+priceExpr+` >= 250000 AND `+priceExpr+` < 500000)
		       OR ($4 = 'over-5000' AND `+priceExpr+` >= 500000))
		  AND (NOT $5::boolean OR COALESCE(i.available_quantity, 0) > 0)
		  AND (NOT $6::boolean OR pv.compare_at_cents > pv.price_cents) AND $7::int>0 AND $8::int>=0 AND `+priceExpr+` >= $9::bigint AND ($10::bigint=0 OR `+priceExpr+` <= $10) AND (NOT $12::boolean OR p.id=ANY($11::bigint[]))
		  AND ($13='IN' OR ($13='US' AND EXISTS (SELECT 1 FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code=$13 AND ipl.status='approved')))`,
		query, categories, options.BrandSlugs, options.PriceRange, options.InStock, options.OffersOnly, limit, offset, options.MinPriceCents, options.MaxPriceCents, options.ProductIDs, options.SelectedOnly, options.DestinationCountry).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count product search: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.slug, b.name, p.name, p.description, p.category_slug, c.name,
		       pv.price_cents, COALESCE(pv.compare_at_cents, 0), (pv.compare_at_cents IS NOT NULL),
		       p.rating::float8, p.review_count, p.delivery_label, COALESCE(NULLIF(NULLIF(p.image_url, ''), '/assets/images/product-unavailable.svg'), (SELECT pm.public_url FROM product_media pm WHERE pm.product_id = p.id AND pm.status = 'ready' AND pm.visibility = 'public' AND pm.content_type LIKE 'image/%' ORDER BY pm.id DESC LIMIT 1), ''), p.swatches,
		       pv.id, pv.sku, COALESCE(i.available_quantity, 0)
		FROM products p
		JOIN product_search_documents sd ON sd.product_id=p.id
		LEFT JOIN featured_popularity fp ON fp.product_id=p.id
		JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
		JOIN categories c ON c.slug = p.category_slug
		JOIN brands b ON b.slug = p.brand_slug
		JOIN LATERAL (
			SELECT candidate.id, candidate.sku, candidate.price_cents, candidate.compare_at_cents FROM product_variants candidate
			LEFT JOIN inventory_stock candidate_stock ON candidate_stock.variant_id = candidate.id
			WHERE candidate.product_id = p.id AND candidate.status = 'active'
			ORDER BY (COALESCE(candidate_stock.available_quantity, 0) > 0) DESC, candidate.id
			LIMIT 1
		) pv ON TRUE
		LEFT JOIN inventory_stock i ON i.variant_id = pv.id
		WHERE p.status = 'approved'
		  AND ($1 = '' OR (sd.document @@ plainto_tsquery('simple',$1) OR lower(btrim($1))=ANY(sd.skus) OR (p.id IN (SELECT product_id FROM catalog_search_candidates($1)) AND catalog_search_score(sd,$1)>0)))
		  AND (COALESCE(cardinality($2::text[]), 0) = 0 OR EXISTS(SELECT 1 FROM product_categories selected_category WHERE selected_category.product_id=p.id AND selected_category.category_slug=ANY($2::text[])))
		  AND (COALESCE(cardinality($3::text[]), 0) = 0 OR p.brand_slug = ANY($3::text[]))
		  AND ($4 = '' OR ($4 = 'under-1500' AND `+priceExpr+` < 150000) OR ($4 = 'under-1000' AND `+priceExpr+` < 100000)
		       OR ($4 = '1000-2500' AND `+priceExpr+` >= 100000 AND `+priceExpr+` < 250000)
		       OR ($4 = '2500-5000' AND `+priceExpr+` >= 250000 AND `+priceExpr+` < 500000)
		       OR ($4 = 'over-5000' AND `+priceExpr+` >= 500000))
		  AND (NOT $5::boolean OR COALESCE(i.available_quantity, 0) > 0)
		  AND (NOT $6::boolean OR pv.compare_at_cents > pv.price_cents) AND $7::int>0 AND $8::int>=0 AND `+priceExpr+` >= $9::bigint AND ($10::bigint=0 OR `+priceExpr+` <= $10) AND (NOT $12::boolean OR p.id=ANY($11::bigint[]))
		  AND ($13='IN' OR ($13='US' AND EXISTS (SELECT 1 FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code=$13 AND ipl.status='approved')))
		ORDER BY `+orderBy+`
		LIMIT $7 OFFSET $8`, query, categories, options.BrandSlugs, options.PriceRange, options.InStock, options.OffersOnly, limit, offset, options.MinPriceCents, options.MaxPriceCents, options.ProductIDs, options.SelectedOnly, options.DestinationCountry)
	if err != nil {
		return nil, 0, fmt.Errorf("search products: %w", err)
	}
	defer rows.Close()
	products := make([]domaincatalog.Product, 0)
	for rows.Next() {
		var product domaincatalog.Product
		if err := rows.Scan(&product.ID, &product.Slug, &product.Brand, &product.Name, &product.Description, &product.CategorySlug, &product.CategoryName, &product.PriceCents, &product.CompareAtCents, &product.HasCompareAt, &product.Rating, &product.ReviewCount, &product.DeliveryLabel, &product.ImageURL, &product.Swatches, &product.VariantID, &product.SKU, &product.Available); err != nil {
			return nil, 0, fmt.Errorf("scan product search: %w", err)
		}
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return products, total, nil
}

func (r *ProductSearchRepository) SearchFacets(ctx context.Context, options ports.ProductSearchOptions) ([]ports.SearchFacet, error) {
	options.DestinationCountry = normalizeCatalogCountry(options.DestinationCountry)
	priceExpr := "pv.price_cents"
	if options.DestinationCountry == "US" {
		priceExpr = "COALESCE((SELECT ipl.retail_price_minor FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code='US' AND ipl.status='approved' ORDER BY ipl.updated_at DESC LIMIT 1),0)"
	}
	query := strings.TrimSpace(options.Query)
	categories := append([]string(nil), options.CategorySlugs...)
	if options.CategorySlug != "" {
		categories = append(categories, options.CategorySlug)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT membership.category_slug, c.name, COUNT(DISTINCT p.id)
		FROM products p
		JOIN product_search_documents sd ON sd.product_id=p.id
		LEFT JOIN featured_popularity fp ON fp.product_id=p.id
		JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
		JOIN product_categories membership ON membership.product_id=p.id
		JOIN categories c ON c.slug=membership.category_slug AND c.show_in_navigation
		JOIN LATERAL (
			SELECT candidate.id, candidate.sku, candidate.price_cents, candidate.compare_at_cents
			FROM product_variants candidate
			LEFT JOIN inventory_stock candidate_stock ON candidate_stock.variant_id = candidate.id
			WHERE candidate.product_id = p.id AND candidate.status = 'active'
			ORDER BY (COALESCE(candidate_stock.available_quantity, 0) > 0) DESC, candidate.id
			LIMIT 1
		) pv ON TRUE
		LEFT JOIN inventory_stock i ON i.variant_id = pv.id
		WHERE p.status = 'approved'
		  AND ($1 = '' OR (sd.document @@ plainto_tsquery('simple',$1) OR lower(btrim($1))=ANY(sd.skus) OR (p.id IN (SELECT product_id FROM catalog_search_candidates($1)) AND catalog_search_score(sd,$1)>0)))
		  AND (COALESCE(cardinality($2::text[]), 0) = 0 OR EXISTS(SELECT 1 FROM product_categories selected_category WHERE selected_category.product_id=p.id AND selected_category.category_slug=ANY($2::text[])))
		  AND (COALESCE(cardinality($3::text[]), 0) = 0 OR p.brand_slug = ANY($3::text[]))
		  AND ($4 = '' OR ($4 = 'under-1500' AND `+priceExpr+` < 150000) OR ($4 = 'under-1000' AND `+priceExpr+` < 100000)
		       OR ($4 = '1000-2500' AND `+priceExpr+` >= 100000 AND `+priceExpr+` < 250000)
		       OR ($4 = '2500-5000' AND `+priceExpr+` >= 250000 AND `+priceExpr+` < 500000)
		       OR ($4 = 'over-5000' AND `+priceExpr+` >= 500000))
		  AND (NOT $5::boolean OR COALESCE(i.available_quantity, 0) > 0)
		  AND (NOT $6::boolean OR pv.compare_at_cents > pv.price_cents) AND `+priceExpr+` >= $7::bigint AND ($8::bigint=0 OR `+priceExpr+` <= $8) AND (NOT $10::boolean OR p.id=ANY($9::bigint[]))
		  AND ($11='IN' OR ($11='US' AND EXISTS (SELECT 1 FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code=$11 AND ipl.status='approved')))
		GROUP BY membership.category_slug, c.name
		ORDER BY COUNT(DISTINCT p.id) DESC, membership.category_slug
		LIMIT 24`, query, categories, options.BrandSlugs, options.PriceRange, options.InStock, options.OffersOnly, options.MinPriceCents, options.MaxPriceCents, options.ProductIDs, options.SelectedOnly, options.DestinationCountry)
	if err != nil {
		return nil, fmt.Errorf("search product facets: %w", err)
	}
	defer rows.Close()
	facets := make([]ports.SearchFacet, 0)
	for rows.Next() {
		var facet ports.SearchFacet
		if err := rows.Scan(&facet.Value, &facet.Label, &facet.Count); err != nil {
			return nil, fmt.Errorf("scan product facet: %w", err)
		}
		facets = append(facets, facet)
	}
	return facets, rows.Err()
}

func normalizeCatalogCountry(country string) string {
	if strings.EqualFold(strings.TrimSpace(country), "US") {
		return "US"
	}
	return "IN"
}

func (r *ProductSearchRepository) SearchBySlugs(ctx context.Context, slugs []string) ([]domaincatalog.Product, error) {
	if len(slugs) == 0 {
		return []domaincatalog.Product{}, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.slug, b.name, p.name, p.description, p.category_slug, c.name,
		       pv.price_cents, COALESCE(pv.compare_at_cents, 0), (pv.compare_at_cents IS NOT NULL),
		       p.rating::float8, p.review_count, p.delivery_label, COALESCE(NULLIF(NULLIF(p.image_url, ''), '/assets/images/product-unavailable.svg'), (SELECT pm.public_url FROM product_media pm WHERE pm.product_id = p.id AND pm.status = 'ready' AND pm.visibility = 'public' AND pm.content_type LIKE 'image/%' ORDER BY pm.id DESC LIMIT 1), ''), p.swatches,
		       pv.id, pv.sku, COALESCE(i.available_quantity, 0)
		FROM products p
		JOIN product_search_documents sd ON sd.product_id=p.id
		LEFT JOIN featured_popularity fp ON fp.product_id=p.id
		JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
		JOIN categories c ON c.slug = p.category_slug
		JOIN brands b ON b.slug = p.brand_slug
		JOIN LATERAL (
			SELECT candidate.id, candidate.sku, candidate.price_cents, candidate.compare_at_cents FROM product_variants candidate
			LEFT JOIN inventory_stock candidate_stock ON candidate_stock.variant_id = candidate.id
			WHERE candidate.product_id = p.id AND candidate.status = 'active'
			ORDER BY (COALESCE(candidate_stock.available_quantity, 0) > 0) DESC, candidate.id
			LIMIT 1
		) pv ON TRUE
		LEFT JOIN inventory_stock i ON i.variant_id = pv.id
		WHERE p.status = 'approved' AND p.slug = ANY($1::text[])
		ORDER BY array_position($1::text[], p.slug), pv.id`, slugs)
	if err != nil {
		return nil, fmt.Errorf("hydrate search products: %w", err)
	}
	defer rows.Close()
	products := make([]domaincatalog.Product, 0, len(slugs))
	for rows.Next() {
		var product domaincatalog.Product
		if err := rows.Scan(&product.ID, &product.Slug, &product.Brand, &product.Name, &product.Description, &product.CategorySlug, &product.CategoryName, &product.PriceCents, &product.CompareAtCents, &product.HasCompareAt, &product.Rating, &product.ReviewCount, &product.DeliveryLabel, &product.ImageURL, &product.Swatches, &product.VariantID, &product.SKU, &product.Available); err != nil {
			return nil, fmt.Errorf("scan hydrated search product: %w", err)
		}
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return products, nil
}

func (r *ProductSearchRepository) ListApprovedForIndex(ctx context.Context) ([]ports.SearchDocument, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.slug, p.name, p.description, b.name, p.brand_slug, p.category_slug,
		       (SELECT ARRAY_AGG(search_variant.sku) FROM product_variants search_variant WHERE search_variant.product_id = p.id AND search_variant.status = 'active'),
		       pv.price_cents, COALESCE(pv.compare_at_cents, 0), COALESCE(pv.compare_at_cents > pv.price_cents, false), COALESCE(i.available_quantity, 0)
		FROM products p
		JOIN product_search_documents sd ON sd.product_id=p.id
		LEFT JOIN featured_popularity fp ON fp.product_id=p.id
		JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
		JOIN brands b ON b.slug = p.brand_slug
		LEFT JOIN LATERAL (
			SELECT candidate.id, candidate.sku, candidate.price_cents, candidate.compare_at_cents
			FROM product_variants candidate
			LEFT JOIN inventory_stock candidate_stock ON candidate_stock.variant_id = candidate.id
			WHERE candidate.product_id = p.id AND candidate.status = 'active'
			ORDER BY (COALESCE(candidate_stock.available_quantity, 0) > 0) DESC, candidate.id
			LIMIT 1
		) pv ON TRUE
		LEFT JOIN inventory_stock i ON i.variant_id = pv.id
		WHERE p.status = 'approved'
		ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	documents := make([]ports.SearchDocument, 0)
	for rows.Next() {
		var document ports.SearchDocument
		if err := rows.Scan(&document.ID, &document.Slug, &document.Name, &document.Description, &document.Brand, &document.BrandSlug, &document.CategorySlug, &document.SKUs, &document.PriceCents, &document.CompareAtCents, &document.HasOffer, &document.Available); err != nil {
			return nil, err
		}
		documents = append(documents, document)
	}
	return documents, rows.Err()
}

func (r *ProductSearchRepository) FindApprovedForIndex(ctx context.Context, productID int64) (*ports.SearchDocument, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT p.id, p.slug, p.name, p.description, b.name, p.brand_slug, p.category_slug,
		       (SELECT ARRAY_AGG(search_variant.sku) FROM product_variants search_variant WHERE search_variant.product_id = p.id AND search_variant.status = 'active'),
		       pv.price_cents, COALESCE(pv.compare_at_cents, 0), COALESCE(pv.compare_at_cents > pv.price_cents, false), COALESCE(i.available_quantity, 0)
		FROM products p
		JOIN product_search_documents sd ON sd.product_id=p.id
		JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
		JOIN brands b ON b.slug = p.brand_slug
		LEFT JOIN LATERAL (
			SELECT candidate.id, candidate.sku, candidate.price_cents, candidate.compare_at_cents
			FROM product_variants candidate
			LEFT JOIN inventory_stock candidate_stock ON candidate_stock.variant_id = candidate.id
			WHERE candidate.product_id = p.id AND candidate.status = 'active'
			ORDER BY (COALESCE(candidate_stock.available_quantity, 0) > 0) DESC, candidate.id
			LIMIT 1
		) pv ON TRUE
		LEFT JOIN inventory_stock i ON i.variant_id = pv.id
		WHERE p.status = 'approved' AND p.id = $1`, productID)

	var doc ports.SearchDocument
	var skus []string
	var brandName string
	err := row.Scan(&doc.ID, &doc.Slug, &doc.Name, &doc.Description, &brandName, &doc.BrandSlug, &doc.CategorySlug,
		&skus, &doc.PriceCents, &doc.CompareAtCents, &doc.HasOffer, &doc.Available)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	doc.Brand = brandName
	doc.SKUs = skus
	return &doc, nil
}
