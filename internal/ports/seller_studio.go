package ports

import (
	"context"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
)

// SellerStudioStore exposes Seller Studio read/write operations to API and web handlers
// without coupling transport packages directly to PostgreSQL drivers.
type SellerStudioStore interface {
	ListCategorySchemas(ctx context.Context) ([]domaincommerce.CategoryAttributeSchema, error)
	GetCategorySchemaBySlug(ctx context.Context, slug string) (domaincommerce.CategoryAttributeSchema, error)
}
