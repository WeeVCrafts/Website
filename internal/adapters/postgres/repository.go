package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/wecratfs/commerce/internal/adapters/postgres/generated"
	"github.com/wecratfs/commerce/internal/domain/catalog"
	"github.com/wecratfs/commerce/internal/ports"
)

type ProductRepository struct {
	queries *generated.Queries
	pool    *pgxpool.Pool
}

func NewProductRepository(pool *pgxpool.Pool) *ProductRepository {
	return &ProductRepository{queries: generated.New(pool), pool: pool}
}

func NewProductRepositoryFromQueries(queries *generated.Queries) *ProductRepository {
	return &ProductRepository{queries: queries}
}

func (r *ProductRepository) ListApproved(ctx context.Context, categorySlug string, limit int) ([]catalog.Product, error) {
	rows, err := r.queries.ListApprovedProducts(ctx, generated.ListApprovedProductsParams{
		CategorySlug: categorySlug,
		ResultLimit:  int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list approved products: %w", err)
	}

	products := make([]catalog.Product, 0, len(rows))
	for _, row := range rows {
		products = append(products, catalog.Product{
			ID:             row.ID,
			VariantID:      row.VariantID,
			Slug:           row.Slug,
			Brand:          row.Brand,
			Name:           row.Name,
			Description:    row.Description,
			CategorySlug:   row.CategorySlug,
			CategoryName:   row.CategoryName,
			PriceCents:     row.PriceCents,
			CompareAtCents: row.CompareAtCents,
			HasCompareAt:   row.HasCompareAt,
			Rating:         row.Rating,
			ReviewCount:    int(row.ReviewCount),
			DeliveryLabel:  row.DeliveryLabel,
			ImageURL:       row.ImageUrl,
			Swatches:       row.Swatches,
			Available:      int(row.AvailableQuantity),
			Currency:       "INR",
		})
	}
	return products, nil
}

func (r *ProductRepository) GetApprovedBySlug(ctx context.Context, slug string) (catalog.Product, error) {
	row, err := r.queries.GetApprovedProductBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return catalog.Product{}, fmt.Errorf("%w: %s", ports.ErrNotFound, slug)
	}
	if err != nil {
		return catalog.Product{}, fmt.Errorf("get approved product: %w", err)
	}
	return catalog.Product{
		ID:             row.ID,
		VariantID:      row.VariantID,
		Slug:           row.Slug,
		Brand:          row.Brand,
		Name:           row.Name,
		Description:    row.Description,
		CategorySlug:   row.CategorySlug,
		CategoryName:   row.CategoryName,
		PriceCents:     row.PriceCents,
		CompareAtCents: row.CompareAtCents,
		HasCompareAt:   row.HasCompareAt,
		Rating:         row.Rating,
		ReviewCount:    int(row.ReviewCount),
		DeliveryLabel:  row.DeliveryLabel,
		ImageURL:       row.ImageUrl,
		Swatches:       row.Swatches,
		Available:      int(row.AvailableQuantity),
		Currency:       "INR",
	}, nil
}

func (r *ProductRepository) ApplyDestinationPricing(ctx context.Context, products []catalog.Product, country string) error {
	for i := range products {
		products[i].Currency = "INR"
	}
	if r.pool == nil || !strings.EqualFold(strings.TrimSpace(country), "US") || len(products) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(products))
	for _, product := range products {
		ids = append(ids, product.ID)
	}
	rows, err := r.pool.Query(ctx, `SELECT ipl.product_id,ipl.retail_price_minor,ipl.delivery_promise_days FROM international_product_listings ipl
 JOIN products p ON p.id=ipl.product_id AND p.status='approved' JOIN sellers s ON s.id=p.seller_id AND s.status='active'
 WHERE ipl.country_code='US' AND ipl.status='approved' AND ipl.retail_currency='USD' AND ipl.retail_price_minor>0
 AND EXISTS(SELECT 1 FROM international_commerce_settings WHERE singleton AND us_enabled) AND ipl.product_id=ANY($1::bigint[])`, ids)
	if err != nil {
		return fmt.Errorf("load destination prices: %w", err)
	}
	defer rows.Close()
	type offer struct{ amount, days int64 }
	prices := make(map[int64]offer, len(ids))
	for rows.Next() {
		var id, price, days int64
		if err := rows.Scan(&id, &price, &days); err != nil {
			return err
		}
		prices[id] = offer{price, days}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range products {
		if price, ok := prices[products[i].ID]; ok {
			products[i].PriceCents = price.amount
			products[i].DeliveryLabel = fmt.Sprintf("US delivery in %d days", price.days)
			products[i].CompareAtCents = 0
			products[i].HasCompareAt = false
			products[i].Currency = "USD"
		}
	}
	return nil
}
