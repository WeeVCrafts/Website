package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/domain/storefront"
	"github.com/wecratfs/commerce/internal/ports"
)

type CommerceRepository struct {
	pool                         *pgxpool.Pool
	delivery                     *checkoutDelivery
	invoiceProfilesRequired      bool
	policyCheckoutRequired       bool
	internationalPaymentProvider string
	internationalCheckoutReady   bool
}

func (r *CommerceRepository) RequireInvoiceProfiles(required bool) {
	r.invoiceProfilesRequired = required
}

func (r *CommerceRepository) RequirePolicyCheckout(required bool) {
	r.policyCheckoutRequired = required
}

// SetInternationalPaymentProvider selects the provider recorded for future US
// orders. Existing orders retain their persisted provider and are never
// rewritten by this setting.
func (r *CommerceRepository) SetInternationalPaymentProvider(provider string) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return
	}
	r.internationalPaymentProvider = provider
}

// SetInternationalCheckoutReady is an explicit go-live switch for non-local
// US checkout. It must remain false until a real FX rate source and DDP
// duty/tax/brokerage provider are wired and verified. Local mode is allowed to
// exercise the workflow without making a production settlement claim.
func (r *CommerceRepository) SetInternationalCheckoutReady(ready bool) {
	r.internationalCheckoutReady = ready
}

func (r *CommerceRepository) internationalCheckoutAllowed(country string) bool {
	if country != "US" || strings.EqualFold(strings.TrimSpace(r.internationalPaymentProvider), "local") {
		return true
	}
	// A repository created directly in tests has no selected provider and keeps
	// the existing fixture behaviour. The application always selects a provider
	// at startup, so production cannot bypass this gate accidentally.
	return strings.TrimSpace(r.internationalPaymentProvider) == "" || r.internationalCheckoutReady
}

func NewCommerceRepository(pool *pgxpool.Pool) *CommerceRepository {
	return &CommerceRepository{pool: pool}
}

func marshalCraftAttributes(attrs map[string]string) []byte {
	clean := make(map[string]string, len(attrs))
	for k, v := range attrs {
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key != "" && val != "" {
			clean[key] = val
		}
	}
	if len(clean) == 0 {
		return []byte("{}")
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return []byte("{}")
	}
	return raw
}

func scanCraftAttributes(raw []byte) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil || len(out) == 0 {
		return nil
	}
	return out
}

func ensureCatalogName(ctx context.Context, tx pgx.Tx, table, slug, name string) error {
	var insert, selectName string
	switch table {
	case "brands":
		insert, selectName = `INSERT INTO brands(slug,name) VALUES($1,$2) ON CONFLICT(slug) DO NOTHING`, `SELECT name FROM brands WHERE slug=$1`
	case "categories":
		var existing string
		if err := tx.QueryRow(ctx, `SELECT slug FROM categories WHERE slug=$1`, slug).Scan(&existing); errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrCatalogConflict
		} else {
			return err
		}
	default:
		return errors.New("unsupported catalog name table")
	}
	if _, err := tx.Exec(ctx, insert, slug, name); err != nil {
		return err
	}
	var current string
	if err := tx.QueryRow(ctx, selectName, slug).Scan(&current); err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(current), strings.TrimSpace(name)) {
		return ports.ErrCatalogConflict
	}
	return nil
}

func (r *CommerceRepository) EnsureSeller(ctx context.Context, ownerUserID int64, displayName string) (domaincommerce.Seller, error) {
	var seller domaincommerce.Seller
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var allowed bool
		if err := tx.QueryRow(transactionContext, `SELECT status='active' AND EXISTS(SELECT 1 FROM user_roles WHERE user_id=$1 AND role_slug='seller') FROM users WHERE id=$1 FOR UPDATE`, ownerUserID).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ports.ErrForbidden
		}
		row := tx.QueryRow(transactionContext, `
			INSERT INTO sellers (owner_user_id, display_name, status)
			VALUES ($1, $2, 'pending')
			ON CONFLICT (owner_user_id) DO UPDATE SET display_name = EXCLUDED.display_name, updated_at = NOW()
			RETURNING id, owner_user_id, display_name, status`, ownerUserID, displayName)
		if err := row.Scan(&seller.ID, &seller.OwnerUserID, &seller.DisplayName, &seller.Status); err != nil {
			return err
		}
		return nil
	})
	return seller, err
}

func (r *CommerceRepository) GetSeller(ctx context.Context, userID int64) (domaincommerce.Seller, error) {
	var seller domaincommerce.Seller
	err := r.pool.QueryRow(ctx, `
		SELECT s.id, s.owner_user_id, s.display_name, s.status
		FROM sellers s
		WHERE s.owner_user_id = $1

		ORDER BY CASE WHEN s.owner_user_id = $1 THEN 0 ELSE 1 END, s.id
		LIMIT 1`, userID).Scan(&seller.ID, &seller.OwnerUserID, &seller.DisplayName, &seller.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domaincommerce.Seller{}, ports.ErrSellerNotFound
	}
	return seller, err
}

func (r *CommerceRepository) UpdateSellerProfile(ctx context.Context, ownerUserID int64, displayName, reason string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var sellerID int64
		err := tx.QueryRow(transactionContext, `SELECT s.id FROM sellers s JOIN users u ON u.id=s.owner_user_id AND u.status='active' WHERE s.owner_user_id=$1 AND s.status<>'closed' FOR UPDATE OF s`, ownerUserID).Scan(&sellerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrSellerNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(transactionContext, `UPDATE sellers SET display_name=$2,updated_at=NOW() WHERE id=$1`, sellerID, displayName); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]string{"display_name": displayName, "reason": reason})
		_, err = tx.Exec(transactionContext, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'seller.profile_updated','seller',$2,$3,$4)`, fmt.Sprint(ownerUserID), fmt.Sprint(sellerID), ports.RequestID(transactionContext), metadata)
		return err
	})
}

func (r *CommerceRepository) CreateDraft(ctx context.Context, ownerUserID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	var product domaincommerce.ManagedProduct
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var sellerID int64
		if err := tx.QueryRow(transactionContext, `SELECT id FROM sellers WHERE status = 'active' AND (owner_user_id = $1 )`, ownerUserID).Scan(&sellerID); err != nil {
			return ports.ErrForbidden
		}
		if input.UseSellerParcelDefault {
			var profileID int64
			if err := tx.QueryRow(transactionContext, `SELECT profile_id FROM seller_parcel_defaults WHERE seller_id=$1 FOR SHARE`, sellerID).Scan(&profileID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ports.ErrShippingInput
				}
				return err
			}
		}
		if input.BrandSlug == "" || input.BrandName == "" {
			if err := tx.QueryRow(transactionContext, `SELECT coalesce((SELECT p.brand_slug FROM products p WHERE p.seller_id=s.id ORDER BY p.id LIMIT 1),'seller-'||s.id::text),coalesce((SELECT b.name FROM products p JOIN brands b ON b.slug=p.brand_slug WHERE p.seller_id=s.id ORDER BY p.id LIMIT 1),s.display_name) FROM sellers s WHERE s.id=$1`, sellerID).Scan(&input.BrandSlug, &input.BrandName); err != nil {
				return err
			}
		}
		if err := ensureCatalogName(transactionContext, tx, "brands", input.BrandSlug, input.BrandName); err != nil {
			return err
		}
		if err := ensureCatalogName(transactionContext, tx, "categories", input.CategorySlug, input.CategoryName); err != nil {
			return err
		}
		if err := tx.QueryRow(transactionContext, `SELECT name FROM categories WHERE slug=$1`, input.CategorySlug).Scan(&input.CategoryName); err != nil {
			return err
		}

		imgURL := input.ImageURL

		var productID int64
		if err := tx.QueryRow(transactionContext, `
			INSERT INTO products (slug, brand_slug, category_slug, name, description, price_cents, compare_at_cents, delivery_label, image_url, seller_id, status, product_type, customization_required, craft_attributes, preparation_days, returnable, return_window_days)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'draft', $11, $12, $13, $14, $15, $16)
			RETURNING id`, input.Slug, input.BrandSlug, input.CategorySlug, input.Name, input.Description, input.PriceCents, input.CompareAtCents, input.DeliveryLabel, imgURL, sellerID, strings.TrimSpace(input.ProductType), input.CustomizationRequired, marshalCraftAttributes(input.CraftAttributes), input.PreparationDays, input.Returnable, input.ReturnWindowDays).Scan(&productID); err != nil {
			return mapCommerceError(err)
		}
		if len(input.Variants) > 0 {
			var totalStock int
			var minPrice, maxPrice int64
			for idx, v := range input.Variants {
				var variantID int64
				sortOrder := idx
				if v.SortOrder != nil {
					sortOrder = *v.SortOrder
				}
				if err := tx.QueryRow(transactionContext, `
					INSERT INTO product_variants (product_id, name, sku, price_cents, compare_at_cents, cost_price_cents, attributes, sort_order, use_seller_parcel_default)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
					RETURNING id`, productID, v.Name, v.SKU, v.PriceCents, v.CompareAtCents, v.CostPriceCents, marshalVariantAttributes(v.Attributes), sortOrder, input.UseSellerParcelDefault).Scan(&variantID); err != nil {
					return mapCommerceError(err)
				}
				if idx == 0 {
					product.VariantID = variantID
				}
				parcel := v.Parcel
				if parcel == nil {
					parcel = input.ShippingParcel
				}
				if parcel != nil {
					if err := saveVariantParcel(transactionContext, tx, &domaincommerce.ProductVariant{ID: variantID}, parcel); err != nil {
						return err
					}
				}
				if err := saveReturnClassRequest(transactionContext, tx, variantID, v.ReturnClassRequest); err != nil {
					return err
				}
				if _, err := tx.Exec(transactionContext, `INSERT INTO inventory_stock (variant_id, available_quantity) VALUES ($1, $2)`, variantID, v.InitialStock); err != nil {
					return err
				}
				totalStock += v.InitialStock
				if minPrice == 0 || v.PriceCents < minPrice {
					minPrice = v.PriceCents
				}
				if v.PriceCents > maxPrice {
					maxPrice = v.PriceCents
				}
			}
			input.InitialStock = totalStock
			product.VariantCount = len(input.Variants)
			product.PriceMinCents = minPrice
			product.PriceMaxCents = maxPrice
		} else {
			variantName := strings.TrimSpace(input.InitialVariantName)
			if variantName == "" {
				variantName = "Default variant"
			}
			if err := tx.QueryRow(transactionContext, `
				INSERT INTO product_variants (product_id, name, sku, price_cents, compare_at_cents, cost_price_cents, attributes, sort_order, use_seller_parcel_default)
				VALUES ($1, $2, $3, $4, $5, $6, $7, 0, $8)
				RETURNING id`, productID, variantName, input.SKU, input.PriceCents, input.CompareAtCents, input.CostPriceCents, marshalVariantAttributes(input.InitialVariantAttributes), input.UseSellerParcelDefault).Scan(&product.VariantID); err != nil {
				return mapCommerceError(err)
			}
			if input.ShippingParcel != nil {
				if err := saveVariantParcel(transactionContext, tx, &domaincommerce.ProductVariant{ID: product.VariantID}, input.ShippingParcel); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(transactionContext, `INSERT INTO inventory_stock (variant_id, available_quantity) VALUES ($1, $2)`, product.VariantID, input.InitialStock); err != nil {
				return err
			}
			product.VariantCount = 1
			product.PriceMinCents = input.PriceCents
			product.PriceMaxCents = input.PriceCents
		}
		if err := saveProductTags(transactionContext, tx, productID, input.SearchTags); err != nil {
			return err
		}
		product = domaincommerce.ManagedProduct{
			ID:               productID,
			VariantID:        product.VariantID,
			SellerID:         sellerID,
			Slug:             input.Slug,
			BrandSlug:        input.BrandSlug,
			BrandName:        input.BrandName,
			Name:             input.Name,
			Description:      input.Description,
			SKU:              input.SKU,
			PriceCents:       input.PriceCents,
			CompareAtCents:   0,
			HasCompareAt:     input.CompareAtCents != nil,
			Stock:            input.InitialStock,
			Status:           "draft",
			CategorySlug:     input.CategorySlug,
			CategoryName:     input.CategoryName,
			DeliveryLabel:    input.DeliveryLabel,
			ProductType:      strings.TrimSpace(input.ProductType),
			CraftAttributes:  input.CraftAttributes,
			Returnable:       input.Returnable,
			ReturnWindowDays: input.ReturnWindowDays,
		}
		if input.CompareAtCents != nil {
			product.CompareAtCents = *input.CompareAtCents
		}
		_, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata) VALUES ($1, 'catalog.product_created', 'product', $2, $3, $4)`, fmt.Sprint(ownerUserID), fmt.Sprint(productID), ports.RequestID(transactionContext), []byte(`{"source":"seller"}`))
		return err
	})
	if input.SearchTags != nil {
		product.SearchTags = input.SearchTags
	}
	if input.FeaturedPinned != nil {
		product.FeaturedPinned = *input.FeaturedPinned
	}
	return product, err
}

func (r *CommerceRepository) GetSellerProduct(ctx context.Context, ownerUserID, productID int64) (domaincommerce.ManagedProduct, error) {
	product, err := r.getSellerProduct(ctx, r.pool, ownerUserID, productID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domaincommerce.ManagedProduct{}, ports.ErrForbidden
	}
	return product, err
}

func (r *CommerceRepository) UpdateDraft(ctx context.Context, ownerUserID, productID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	var product domaincommerce.ManagedProduct
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if _, err := lockSellerVariantProduct(transactionContext, tx, ownerUserID, productID); err != nil {
			return err
		}
		current, err := r.getSellerProduct(transactionContext, tx, ownerUserID, productID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		if err != nil {
			return err
		}
		if current.Status == "archived" {
			return ports.ErrInvalidState
		}
		if stock := input.DraftStock; stock != nil {
			if err := setSellerDraftStock(transactionContext, tx, ownerUserID, current, *stock); err != nil {
				return err
			}
			current.Stock = stock.After
		}
		if err := ensureCatalogName(transactionContext, tx, "brands", input.BrandSlug, input.BrandName); err != nil {
			return err
		}
		if err := ensureCatalogName(transactionContext, tx, "categories", input.CategorySlug, input.CategoryName); err != nil {
			return err
		}
		if err := tx.QueryRow(transactionContext, `SELECT name FROM categories WHERE slug=$1`, input.CategorySlug).Scan(&input.CategoryName); err != nil {
			return err
		}

		if input.ImageURL != "" {
			if err := validateListingCover(transactionContext, tx, productID, input.ImageURL); err != nil {
				return err
			}
		}
		if input.PreserveVariants {
			if _, err := tx.Exec(transactionContext, `UPDATE products SET slug=$1,brand_slug=$2,category_slug=$3,name=$4,description=$5,
				delivery_label=$6,image_url=COALESCE(NULLIF($7,''),image_url),
				product_type=$8,customization_required=$9,craft_attributes=$10,status=CASE WHEN status='rejected' THEN 'draft' ELSE status END,
				preparation_days=COALESCE($12,preparation_days),returnable=$13,return_window_days=$14,updated_at=now()
				WHERE id=$11`, input.Slug, input.BrandSlug, input.CategorySlug, input.Name, input.Description,
				input.DeliveryLabel, input.ImageURL, strings.TrimSpace(input.ProductType), input.CustomizationRequired,
				marshalCraftAttributes(input.CraftAttributes), productID, input.PreparationDays, input.Returnable, input.ReturnWindowDays); err != nil {
				return mapCommerceError(err)
			}
		} else {
			if _, err := tx.Exec(transactionContext, `UPDATE products SET slug=$1,brand_slug=$2,category_slug=$3,name=$4,description=$5,
				price_cents=$6,compare_at_cents=$7,delivery_label=$8,image_url=COALESCE(NULLIF($9,''),image_url),
				product_type=$10,customization_required=$11,craft_attributes=$12,status=CASE WHEN status='rejected' THEN 'draft' ELSE status END,
				preparation_days=COALESCE($14,preparation_days),returnable=$15,return_window_days=$16,updated_at=now()
				WHERE id=$13`, input.Slug, input.BrandSlug, input.CategorySlug, input.Name, input.Description, input.PriceCents,
				input.CompareAtCents, input.DeliveryLabel, input.ImageURL, strings.TrimSpace(input.ProductType), input.CustomizationRequired,
				marshalCraftAttributes(input.CraftAttributes), productID, input.PreparationDays, input.Returnable, input.ReturnWindowDays); err != nil {
				return mapCommerceError(err)
			}
			if _, err := tx.Exec(transactionContext, `UPDATE product_variants SET sku=$1,price_cents=$2,compare_at_cents=$3,
				cost_price_cents=$4,updated_at=now() WHERE id=$5 AND product_id=$6 AND status='active'`,
				input.SKU, input.PriceCents, input.CompareAtCents, input.CostPriceCents, current.VariantID, productID); err != nil {
				return mapCommerceError(err)
			}
		}
		if err := supersedeListingEdit(transactionContext, tx, productID, current.VariantID, input.ImageURL != ""); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]string{"source": "seller", "previous_status": current.Status})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata) VALUES ($1, 'catalog.product_updated', 'product', $2, $3, $4)`, fmt.Sprint(ownerUserID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		if err := saveProductTags(transactionContext, tx, productID, input.SearchTags); err != nil {
			return err
		}
		if input.ShippingParcel != nil {
			if err := saveVariantParcel(transactionContext, tx, &domaincommerce.ProductVariant{ID: current.VariantID}, input.ShippingParcel); err != nil {
				return err
			}
		}
		if input.UseSellerParcelDefault {
			if _, err := tx.Exec(transactionContext, `UPDATE product_variants SET use_seller_parcel_default=true, parcel_profile_id=NULL WHERE id=$1`, current.VariantID); err != nil {
				return err
			}
		}
		product = current
		product.Slug = input.Slug
		product.BrandSlug = input.BrandSlug
		product.BrandName = input.BrandName
		product.Name = input.Name
		product.Description = input.Description
		product.SKU = input.SKU
		product.PriceCents = input.PriceCents
		product.CompareAtCents = 0
		product.HasCompareAt = input.CompareAtCents != nil
		if input.CompareAtCents != nil {
			product.CompareAtCents = *input.CompareAtCents
		}
		product.Status = current.Status
		if current.Status == "rejected" {
			product.Status = "draft"
		}
		product.CategorySlug = input.CategorySlug
		product.CategoryName = input.CategoryName
		product.DeliveryLabel = input.DeliveryLabel
		product.ProductType = strings.TrimSpace(input.ProductType)
		product.CraftAttributes = input.CraftAttributes
		product.Returnable = input.Returnable
		product.ReturnWindowDays = input.ReturnWindowDays
		payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": product.Status})
		if _, err := tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type, aggregate_type, aggregate_id, payload) VALUES ('ProductIndexRequested', 'Product', $1, $2)`, fmt.Sprint(productID), payload); err != nil {
			return err
		}
		return nil
	})
	if input.SearchTags != nil {
		product.SearchTags = input.SearchTags
	}
	if input.FeaturedPinned != nil {
		product.FeaturedPinned = *input.FeaturedPinned
	}
	return product, err
}

func (r *CommerceRepository) CreateAdminProduct(ctx context.Context, actorID, sellerID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	var product domaincommerce.ManagedProduct
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := requireCompanyCatalogActor(transactionContext, tx, actorID); err != nil {
			return err
		}
		var sellerName string
		if err := tx.QueryRow(transactionContext, `SELECT display_name FROM sellers WHERE id=$1 AND status != 'closed'`, sellerID).Scan(&sellerName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrSellerNotFound
			}
			return err
		}
		_, _ = tx.Exec(transactionContext, `UPDATE sellers SET status='active', updated_at=NOW() WHERE id=$1 AND status != 'closed'`, sellerID)
		if input.BrandSlug == "" || input.BrandName == "" {
			if err := tx.QueryRow(transactionContext, `SELECT coalesce((SELECT p.brand_slug FROM products p WHERE p.seller_id=s.id ORDER BY p.id LIMIT 1),'seller-'||s.id::text),coalesce((SELECT b.name FROM products p JOIN brands b ON b.slug=p.brand_slug WHERE p.seller_id=s.id ORDER BY p.id LIMIT 1),s.display_name) FROM sellers s WHERE s.id=$1`, sellerID).Scan(&input.BrandSlug, &input.BrandName); err != nil {
				return err
			}
		}
		if err := ensureCatalogName(transactionContext, tx, "brands", input.BrandSlug, input.BrandName); err != nil {
			return err
		}
		if err := ensureCatalogName(transactionContext, tx, "categories", input.CategorySlug, input.CategoryName); err != nil {
			return err
		}
		if err := tx.QueryRow(transactionContext, `SELECT name FROM categories WHERE slug=$1`, input.CategorySlug).Scan(&input.CategoryName); err != nil {
			return err
		}

		imgURL := input.ImageURL

		if err := tx.QueryRow(transactionContext, `INSERT INTO products (slug,brand_slug,category_slug,name,description,price_cents,compare_at_cents,delivery_label,image_url,seller_id,status) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'draft') RETURNING id`, input.Slug, input.BrandSlug, input.CategorySlug, input.Name, input.Description, input.PriceCents, input.CompareAtCents, input.DeliveryLabel, imgURL, sellerID).Scan(&product.ID); err != nil {
			return mapCommerceError(err)
		}
		if err := tx.QueryRow(transactionContext, `INSERT INTO product_variants (product_id,sku,price_cents,compare_at_cents,cost_price_cents) VALUES ($1,$2,$3,$4,$5) RETURNING id`, product.ID, input.SKU, input.PriceCents, input.CompareAtCents, input.CostPriceCents).Scan(&product.VariantID); err != nil {
			return mapCommerceError(err)
		}
		if _, err := tx.Exec(transactionContext, `INSERT INTO inventory_stock (variant_id,available_quantity) VALUES ($1,$2)`, product.VariantID, input.InitialStock); err != nil {
			return err
		}
		product.SellerID = sellerID
		product.SellerName = sellerName
		product.Slug = input.Slug
		product.BrandSlug = input.BrandSlug
		product.BrandName = input.BrandName
		product.Name = input.Name
		product.Description = input.Description
		product.SKU = input.SKU
		product.PriceCents = input.PriceCents
		product.Stock = input.InitialStock
		product.Status = "draft"
		product.CategorySlug = input.CategorySlug
		product.CategoryName = input.CategoryName
		product.DeliveryLabel = input.DeliveryLabel
		product.ProductType = strings.TrimSpace(input.ProductType)
		product.CraftAttributes = input.CraftAttributes
		product.Returnable = input.Returnable
		product.ReturnWindowDays = input.ReturnWindowDays
		product.HasCompareAt = input.CompareAtCents != nil
		if input.CompareAtCents != nil {
			product.CompareAtCents = *input.CompareAtCents
		}
		if err := applyAdminCategories(transactionContext, tx, product.ID, input); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]any{"source": "super_admin", "seller_id": sellerID})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id,action,resource_type,resource_id,request_id,metadata) VALUES ($1,'catalog.product_created','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(product.ID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"product_id": product.ID, "status": "draft"})
		_, err := tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type,aggregate_type,aggregate_id,payload) VALUES ('ProductIndexRequested','Product',$1,$2)`, fmt.Sprint(product.ID), payload)
		return err
	})
	if input.SearchTags != nil {
		product.SearchTags = input.SearchTags
	}
	if input.FeaturedPinned != nil {
		product.FeaturedPinned = *input.FeaturedPinned
	}
	return product, err
}

func (r *CommerceRepository) GetAdminProduct(ctx context.Context, actorID, productID int64) (domaincommerce.ManagedProduct, error) {
	var allowed bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$1 AND u.status='active' AND ur.role_slug IN ('super_admin', 'admin'))`, actorID).Scan(&allowed); err != nil {
		return domaincommerce.ManagedProduct{}, err
	}
	if !allowed {
		return domaincommerce.ManagedProduct{}, ports.ErrForbidden
	}
	product, err := r.getAdminProduct(ctx, r.pool, productID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domaincommerce.ManagedProduct{}, ports.ErrNotFound
	}
	return product, err
}

func (r *CommerceRepository) UpdateAdminProduct(ctx context.Context, actorID, productID int64, input domaincommerce.ProductDraftInput) (domaincommerce.ManagedProduct, error) {
	var product domaincommerce.ManagedProduct
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := requireCompanyCatalogActor(transactionContext, tx, actorID); err != nil {
			return err
		}
		var currentStatus string
		if err := tx.QueryRow(transactionContext, `SELECT status FROM products WHERE id=$1 FOR UPDATE`, productID).Scan(&currentStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNotFound
			}
			return err
		}
		if currentStatus == "archived" {
			return ports.ErrInvalidState
		}
		current, err := r.getAdminProduct(transactionContext, tx, productID)
		if err != nil {
			return err
		}
		if err := ensureCatalogName(transactionContext, tx, "brands", input.BrandSlug, input.BrandName); err != nil {
			return err
		}
		if err := ensureCatalogName(transactionContext, tx, "categories", input.CategorySlug, input.CategoryName); err != nil {
			return err
		}
		if err := tx.QueryRow(transactionContext, `SELECT name FROM categories WHERE slug=$1`, input.CategorySlug).Scan(&input.CategoryName); err != nil {
			return err
		}

		if input.ImageURL != "" {
			if _, err := tx.Exec(transactionContext, `UPDATE products SET slug=$1,brand_slug=$2,category_slug=$3,name=$4,description=$5,price_cents=$6,compare_at_cents=$7,delivery_label=$8,image_url=$9,updated_at=NOW() WHERE id=$10 AND status<>'archived'`, input.Slug, input.BrandSlug, input.CategorySlug, input.Name, input.Description, input.PriceCents, input.CompareAtCents, input.DeliveryLabel, input.ImageURL, productID); err != nil {
				return mapCommerceError(err)
			}
		} else {
			if _, err := tx.Exec(transactionContext, `UPDATE products SET slug=$1,brand_slug=$2,category_slug=$3,name=$4,description=$5,price_cents=$6,compare_at_cents=$7,delivery_label=$8,updated_at=NOW() WHERE id=$9 AND status<>'archived'`, input.Slug, input.BrandSlug, input.CategorySlug, input.Name, input.Description, input.PriceCents, input.CompareAtCents, input.DeliveryLabel, productID); err != nil {
				return mapCommerceError(err)
			}
		}
		if _, err := tx.Exec(transactionContext, `UPDATE product_variants SET sku=$1,price_cents=$2,compare_at_cents=$3,cost_price_cents=$4,updated_at=NOW() WHERE id=$5 AND product_id=$6 AND status='active'`, input.SKU, input.PriceCents, input.CompareAtCents, input.CostPriceCents, current.VariantID, productID); err != nil {
			return mapCommerceError(err)
		}
		if err := applyAdminCategories(transactionContext, tx, productID, input); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]any{"source": "super_admin", "previous_status": current.Status})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id,action,resource_type,resource_id,request_id,metadata) VALUES ($1,'catalog.product_updated','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		product = current
		product.Slug, product.BrandSlug, product.BrandName = input.Slug, input.BrandSlug, input.BrandName
		product.CategorySlug, product.CategoryName = input.CategorySlug, input.CategoryName
		product.Name, product.Description, product.SKU = input.Name, input.Description, input.SKU
		product.PriceCents, product.DeliveryLabel = input.PriceCents, input.DeliveryLabel
		product.CompareAtCents, product.HasCompareAt = 0, input.CompareAtCents != nil
		if input.CompareAtCents != nil {
			product.CompareAtCents = *input.CompareAtCents
		}
		payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": current.Status})
		_, err = tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type,aggregate_type,aggregate_id,payload) VALUES ('ProductIndexRequested','Product',$1,$2)`, fmt.Sprint(productID), payload)
		return err
	})
	if input.SearchTags != nil {
		product.SearchTags = input.SearchTags
	}
	if input.FeaturedPinned != nil {
		product.FeaturedPinned = *input.FeaturedPinned
	}
	return product, err
}

func (r *CommerceRepository) ArchiveSellerProduct(ctx context.Context, ownerUserID, productID int64, reason string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		current, err := r.getSellerProduct(transactionContext, tx, ownerUserID, productID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		if err != nil {
			return err
		}
		if current.Status == "archived" {
			return ports.ErrInvalidState
		}
		result, err := tx.Exec(transactionContext, `UPDATE products SET seller_archived_live=(status='approved'),status='archived',updated_at=NOW() WHERE id=$1 AND status<>'archived' AND seller_id=$2`, productID, current.SellerID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ports.ErrInvalidState
		}
		metadata, _ := json.Marshal(map[string]string{"source": "seller", "reason": reason})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id,action,resource_type,resource_id,request_id,metadata) VALUES ($1,'catalog.product_archived','product',$2,$3,$4)`, fmt.Sprint(ownerUserID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": "archived"})
		_, err = tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type,aggregate_type,aggregate_id,payload) VALUES ('ProductIndexRequested','Product',$1,$2)`, fmt.Sprint(productID), payload)
		return err
	})
}

func (r *CommerceRepository) RestoreSellerProduct(ctx context.Context, ownerUserID, productID int64, reason string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var sellerID int64
		err := tx.QueryRow(transactionContext, `SELECT s.id FROM products p JOIN sellers s ON s.id=p.seller_id WHERE p.id=$1 AND p.status='archived' AND p.listing_removed_at IS NULL AND s.status='active' AND ((s.owner_user_id=$2 AND EXISTS(SELECT 1 FROM users u WHERE u.id=$2 AND u.status='active')) ) FOR UPDATE OF p`, productID, ownerUserID).Scan(&sellerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		if err != nil {
			return err
		}
		var next string
		if err := tx.QueryRow(transactionContext, `UPDATE products SET status=CASE WHEN seller_archived_live THEN 'approved' ELSE 'draft' END,
			seller_archived_live=false,updated_at=NOW() WHERE id=$1 RETURNING status`, productID).Scan(&next); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]string{"source": "seller", "reason": reason, "restored_to": next})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'catalog.product_restored','product',$2,$3,$4)`, fmt.Sprint(ownerUserID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		return requestProductReindex(transactionContext, tx, productID, next)
	})
}

func (r *CommerceRepository) ArchiveAdminProduct(ctx context.Context, actorID, productID int64, reason string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := requireCompanyCatalogActor(transactionContext, tx, actorID); err != nil {
			return err
		}
		var status string
		if err := tx.QueryRow(transactionContext, `SELECT status FROM products WHERE id=$1 FOR UPDATE`, productID).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNotFound
			}
			return err
		}
		if status == "archived" {
			return ports.ErrInvalidState
		}
		if _, err := tx.Exec(transactionContext, `UPDATE products SET status='archived',updated_at=NOW() WHERE id=$1`, productID); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]string{"source": "super_admin", "reason": reason})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id,action,resource_type,resource_id,request_id,metadata) VALUES ($1,'catalog.product_archived','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": "archived"})
		_, err := tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type,aggregate_type,aggregate_id,payload) VALUES ('ProductIndexRequested','Product',$1,$2)`, fmt.Sprint(productID), payload)
		return err
	})
}

func (r *CommerceRepository) SubmitProduct(ctx context.Context, ownerUserID, productID int64) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var sellerID int64
		err := tx.QueryRow(transactionContext, `SELECT s.id FROM products p JOIN sellers s ON s.id=p.seller_id
			JOIN users u ON u.id=s.owner_user_id AND u.status='active'
			WHERE p.id=$1 AND s.owner_user_id=$2 AND s.status='active' FOR UPDATE OF s`, productID, ownerUserID).Scan(&sellerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		if err != nil {
			return err
		}
		var status string
		err = tx.QueryRow(transactionContext, `SELECT status FROM products WHERE id=$1 AND seller_id=$2 FOR UPDATE`, productID, sellerID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		if err != nil {
			return err
		}
		if status != "draft" && status != "rejected" {
			return ports.ErrInvalidState
		}
		const next = "pending_review"
		if _, err := tx.Exec(transactionContext, `UPDATE products SET status=$2,updated_at=NOW() WHERE id=$1`, productID, next); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]string{"source": "seller"})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'catalog.product_submitted','product',$2,$3,$4)`, fmt.Sprint(ownerUserID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		return requestProductReindex(transactionContext, tx, productID, next)
	})
}

func (r *CommerceRepository) SubmitAdminProduct(ctx context.Context, actorID, productID int64) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := requireCompanyCatalogActor(transactionContext, tx, actorID); err != nil {
			return err
		}
		var status string
		if err := tx.QueryRow(transactionContext, `SELECT status FROM products WHERE id=$1 FOR UPDATE`, productID).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNotFound
			}
			return err
		}
		if status != "draft" && status != "rejected" {
			return ports.ErrInvalidState
		}
		if _, err := tx.Exec(transactionContext, `UPDATE products SET status='pending_review',updated_at=NOW() WHERE id=$1`, productID); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]string{"source": "super_admin"})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'catalog.product_submitted','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": "pending_review"})
		_, err := tx.Exec(transactionContext, `INSERT INTO outbox_events(event_type,aggregate_type,aggregate_id,payload) VALUES('ProductIndexRequested','Product',$1,$2)`, fmt.Sprint(productID), payload)
		return err
	})
}

func (r *CommerceRepository) RestoreAdminProduct(ctx context.Context, actorID, productID int64, reason string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := requireCompanyCatalogActor(transactionContext, tx, actorID); err != nil {
			return err
		}
		result, err := tx.Exec(transactionContext, `UPDATE products SET status='draft',seller_archived_live=false,updated_at=NOW() WHERE id=$1 AND status='archived' AND listing_removed_at IS NULL`, productID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ports.ErrInvalidState
		}
		metadata, _ := json.Marshal(map[string]string{"source": "super_admin", "reason": reason, "restored_to": "draft"})
		if _, err := tx.Exec(transactionContext, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'catalog.product_restored','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(productID), ports.RequestID(transactionContext), metadata); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": "draft"})
		_, err = tx.Exec(transactionContext, `INSERT INTO outbox_events(event_type,aggregate_type,aggregate_id,payload) VALUES('ProductIndexRequested','Product',$1,$2)`, fmt.Sprint(productID), payload)
		return err
	})
}

func requireCompanyCatalogActor(ctx context.Context, tx pgx.Tx, actorID int64) error {
	var allowed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$1 AND u.status='active' AND ur.role_slug IN ('super_admin', 'admin'))`, actorID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return ports.ErrForbidden
	}
	return nil
}

func (r *CommerceRepository) ApproveProduct(ctx context.Context, actorID, productID int64, approved bool, reason string) error {
	status := "rejected"
	if approved {
		status = "approved"
	}
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var allowed bool
		if err := tx.QueryRow(transactionContext, `SELECT EXISTS (SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$1 AND u.status='active' AND ur.role_slug='super_admin')`, actorID).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ports.ErrForbidden
		}
		var sellerID int64
		err := tx.QueryRow(transactionContext, `SELECT s.id FROM products p JOIN sellers s ON s.id=p.seller_id
			WHERE p.id=$1 AND s.status='active' FOR UPDATE OF s`, productID).Scan(&sellerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrInvalidState
		}
		if err != nil {
			return err
		}
		result, err := tx.Exec(transactionContext, `UPDATE products SET status = $1, updated_at = NOW() WHERE id = $2 AND seller_id=$3 AND status = 'pending_review'`, status, productID, sellerID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ports.ErrInvalidState
		}
		if approved {
			if _, err := tx.Exec(transactionContext, `UPDATE sellers SET catalog_admitted=true WHERE id=$1 AND NOT catalog_admitted`, sellerID); err != nil {
				return err
			}
		}
		metadata, _ := json.Marshal(map[string]string{"reason": reason, "approved": fmt.Sprint(approved)})
		_, err = tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata) VALUES ($1, $2, 'product', $3, $4, $5)`, fmt.Sprint(actorID), "catalog.product_reviewed", fmt.Sprint(productID), ports.RequestID(transactionContext), metadata)
		if err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": status})
		_, err = tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type, aggregate_type, aggregate_id, payload) VALUES ('ProductIndexRequested', 'Product', $1, $2)`, fmt.Sprint(productID), payload)
		return err
	})
}

func (r *CommerceRepository) ListSellerProducts(ctx context.Context, ownerUserID int64) ([]domaincommerce.ManagedProduct, error) {
	return r.listManagedProducts(ctx, `WHERE s.owner_user_id = $1 `, ownerUserID)
}

func (r *CommerceRepository) ListPendingProducts(ctx context.Context, actorID int64) ([]domaincommerce.ManagedProduct, error) {
	var allowed bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$1 AND u.status='active' AND ur.role_slug IN ('admin', 'super_admin'))`, actorID).Scan(&allowed); err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ports.ErrForbidden
	}
	return r.listManagedProducts(ctx, `WHERE p.status = 'pending_review'`)
}

func (r *CommerceRepository) listManagedProducts(ctx context.Context, filter string, args ...any) ([]domaincommerce.ManagedProduct, error) {
	query := `SELECT p.id, s.id, s.display_name, p.slug, p.brand_slug, b.name, p.name, p.description, pv.sku, pv.price_cents, COALESCE(pv.compare_at_cents, 0), pv.compare_at_cents IS NOT NULL, COALESCE(agg.total_stock, 0), p.status, p.category_slug, c.name, p.delivery_label, pv.id, COALESCE(agg.variant_count, 0), COALESCE(agg.price_min, pv.price_cents), COALESCE(agg.price_max, pv.price_cents) FROM products p JOIN sellers s ON s.id = p.seller_id JOIN brands b ON b.slug = p.brand_slug JOIN categories c ON c.slug = p.category_slug JOIN LATERAL (SELECT id,sku,price_cents,compare_at_cents FROM product_variants WHERE product_id=p.id AND status='active' ORDER BY sort_order ASC, id ASC LIMIT 1) pv ON TRUE LEFT JOIN LATERAL (SELECT COUNT(*)::int AS variant_count, COALESCE(SUM(st.available_quantity),0)::int AS total_stock, MIN(av.price_cents) AS price_min, MAX(av.price_cents) AS price_max FROM product_variants av LEFT JOIN inventory_stock st ON st.variant_id=av.id WHERE av.product_id=p.id AND av.status='active') agg ON TRUE ` + filter + ` ORDER BY p.updated_at DESC, p.id DESC LIMIT 100`
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	products := make([]domaincommerce.ManagedProduct, 0)
	for rows.Next() {
		var product domaincommerce.ManagedProduct
		if err := rows.Scan(&product.ID, &product.SellerID, &product.SellerName, &product.Slug, &product.BrandSlug, &product.BrandName, &product.Name, &product.Description, &product.SKU, &product.PriceCents, &product.CompareAtCents, &product.HasCompareAt, &product.Stock, &product.Status, &product.CategorySlug, &product.CategoryName, &product.DeliveryLabel, &product.VariantID, &product.VariantCount, &product.PriceMinCents, &product.PriceMaxCents); err != nil {
			return nil, err
		}
		products = append(products, product)
	}
	return products, rows.Err()
}

type catalogProductQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *CommerceRepository) getSellerProduct(ctx context.Context, querier catalogProductQuerier, ownerUserID, productID int64) (domaincommerce.ManagedProduct, error) {
	var product domaincommerce.ManagedProduct
	var craftRaw []byte
	err := querier.QueryRow(ctx, `SELECT p.id, s.id, s.display_name, p.slug, p.brand_slug, b.name, p.name, p.description, pv.sku, pv.price_cents, COALESCE(pv.compare_at_cents, 0), pv.compare_at_cents IS NOT NULL, COALESCE(agg.total_stock, i.available_quantity, 0), p.status, p.category_slug, c.name, p.delivery_label, pv.id, COALESCE(p.product_type, ''), COALESCE(p.craft_attributes, '{}'::jsonb), COALESCE(agg.variant_count, 1), COALESCE(agg.price_min, pv.price_cents), COALESCE(agg.price_max, pv.price_cents) FROM products p JOIN sellers s ON s.id = p.seller_id AND s.status = 'active' JOIN brands b ON b.slug = p.brand_slug JOIN categories c ON c.slug = p.category_slug JOIN product_variants pv ON pv.product_id = p.id AND pv.status = 'active' LEFT JOIN inventory_stock i ON i.variant_id = pv.id LEFT JOIN LATERAL (SELECT COUNT(*)::int AS variant_count, COALESCE(SUM(st.available_quantity),0)::int AS total_stock, MIN(av.price_cents) AS price_min, MAX(av.price_cents) AS price_max FROM product_variants av LEFT JOIN inventory_stock st ON st.variant_id=av.id WHERE av.product_id=p.id AND av.status='active') agg ON TRUE WHERE (s.owner_user_id = $1 ) AND p.id = $2 AND p.listing_removed_at IS NULL ORDER BY pv.sort_order ASC, pv.id ASC LIMIT 1`, ownerUserID, productID).Scan(&product.ID, &product.SellerID, &product.SellerName, &product.Slug, &product.BrandSlug, &product.BrandName, &product.Name, &product.Description, &product.SKU, &product.PriceCents, &product.CompareAtCents, &product.HasCompareAt, &product.Stock, &product.Status, &product.CategorySlug, &product.CategoryName, &product.DeliveryLabel, &product.VariantID, &product.ProductType, &craftRaw, &product.VariantCount, &product.PriceMinCents, &product.PriceMaxCents)
	if err == nil {
		product.CraftAttributes = scanCraftAttributes(craftRaw)
		err = querier.QueryRow(ctx, `SELECT search_tags,featured_pinned,returnable,return_window_days,customization_required FROM products WHERE id=$1`, productID).Scan(&product.SearchTags, &product.FeaturedPinned, &product.Returnable, &product.ReturnWindowDays, &product.CustomizationRequired)
	}
	return product, err
}

func (r *CommerceRepository) getAdminProduct(ctx context.Context, querier catalogProductQuerier, productID int64) (domaincommerce.ManagedProduct, error) {
	var product domaincommerce.ManagedProduct
	err := querier.QueryRow(ctx, `SELECT p.id,s.id,s.display_name,p.slug,p.brand_slug,b.name,p.name,p.description,pv.sku,pv.price_cents,COALESCE(pv.compare_at_cents,0),pv.compare_at_cents IS NOT NULL,COALESCE(i.available_quantity,0),p.status,p.category_slug,c.name,p.delivery_label,pv.id FROM products p LEFT JOIN sellers s ON s.id=p.seller_id JOIN brands b ON b.slug=p.brand_slug JOIN categories c ON c.slug=p.category_slug LEFT JOIN LATERAL (SELECT id,sku,price_cents,compare_at_cents FROM product_variants WHERE product_id=p.id AND status='active' ORDER BY id LIMIT 1) pv ON TRUE LEFT JOIN inventory_stock i ON i.variant_id=pv.id WHERE p.id=$1 AND p.listing_removed_at IS NULL`, productID).Scan(&product.ID, &product.SellerID, &product.SellerName, &product.Slug, &product.BrandSlug, &product.BrandName, &product.Name, &product.Description, &product.SKU, &product.PriceCents, &product.CompareAtCents, &product.HasCompareAt, &product.Stock, &product.Status, &product.CategorySlug, &product.CategoryName, &product.DeliveryLabel, &product.VariantID)
	if err == nil {
		err = querier.QueryRow(ctx, `SELECT search_tags,featured_pinned,returnable,return_window_days,customization_required FROM products WHERE id=$1`, productID).Scan(&product.SearchTags, &product.FeaturedPinned, &product.Returnable, &product.ReturnWindowDays, &product.CustomizationRequired)
	}
	return product, err
}

func (r *CommerceRepository) GetOrCreateCart(ctx context.Context, userID int64, guestTokenHash string) (domaincommerce.Cart, error) {
	if userID > 0 {
		guestTokenHash = ""
	}
	if _, err := r.pool.Exec(ctx, `UPDATE carts SET status='expired',updated_at=NOW() WHERE purpose='shopping' AND status='active' AND expires_at<=NOW() AND (($1>0 AND user_id=$1) OR ($2<>'' AND guest_token_hash=$2))`, userID, guestTokenHash); err != nil {
		return domaincommerce.Cart{}, err
	}
	var cartID int64
	query := `SELECT id FROM carts WHERE purpose='shopping' AND status = 'active' AND expires_at > NOW() AND (($1 > 0 AND user_id = $1) OR ($2 <> '' AND guest_token_hash = $2)) LIMIT 1`
	err := r.pool.QueryRow(ctx, query, userID, guestTokenHash).Scan(&cartID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = r.pool.QueryRow(ctx, `INSERT INTO carts (user_id, guest_token_hash, expires_at) VALUES (NULLIF($1, 0), NULLIF($2, ''), NOW() + INTERVAL '30 days') ON CONFLICT DO NOTHING RETURNING id`, userID, guestTokenHash).Scan(&cartID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = r.pool.QueryRow(ctx, query, userID, guestTokenHash).Scan(&cartID)
		}
	}
	if err != nil {
		return domaincommerce.Cart{}, mapCommerceError(err)
	}
	return r.GetCart(ctx, cartID)
}

func (r *CommerceRepository) AddCartItem(ctx context.Context, cartID, variantID int64, quantity int) error {
	if err := r.assertAvailableVariant(ctx, variantID); err != nil {
		return err
	}
	result, err := r.pool.Exec(ctx, `INSERT INTO cart_items (cart_id, variant_id, quantity) VALUES ($1, $2, $3) ON CONFLICT (cart_id, variant_id) DO UPDATE SET quantity = LEAST(99, cart_items.quantity + EXCLUDED.quantity), updated_at = NOW() WHERE cart_items.cart_id IN (SELECT id FROM carts WHERE status = 'active' AND expires_at > NOW())`, cartID, variantID, quantity)
	if err != nil {
		return mapCommerceError(err)
	}
	if result.RowsAffected() != 1 {
		return ports.ErrCartNotFound
	}
	return nil
}

func (r *CommerceRepository) UpdateCartItem(ctx context.Context, cartID, variantID int64, quantity int) error {
	result, err := r.pool.Exec(ctx, `UPDATE cart_items SET quantity = $3, updated_at = NOW() WHERE cart_id = $1 AND variant_id = $2 AND EXISTS (SELECT 1 FROM carts WHERE id = $1 AND status = 'active' AND expires_at > NOW())`, cartID, variantID, quantity)
	if err != nil {
		return mapCommerceError(err)
	}
	if result.RowsAffected() != 1 {
		return ports.ErrCartNotFound
	}
	return nil
}

func (r *CommerceRepository) RemoveCartItem(ctx context.Context, cartID, variantID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM cart_items WHERE cart_id = $1 AND variant_id = $2`, cartID, variantID)
	return err
}

func (r *CommerceRepository) MoveCartItemToWishlist(ctx context.Context, cartID, userID, variantID, productID int64) error {
	revision, e := ReadPublishedStorefront(ctx, r.pool)
	if e != nil {
		return e
	}
	if !revision.Config.Settings.Features.Wishlist {
		return ports.ErrForbidden
	}
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var cartProductID int64
		err := tx.QueryRow(transactionContext, `
			SELECT p.id
			FROM carts c
			JOIN cart_items ci ON ci.cart_id = c.id AND ci.variant_id = $3
			JOIN product_variants pv ON pv.id = ci.variant_id AND pv.status = 'active'
			JOIN products p ON p.id = pv.product_id AND p.status = 'approved'
			JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
			WHERE c.id = $1 AND c.user_id = $2 AND c.status = 'active' AND c.expires_at > NOW()
			FOR UPDATE OF c, ci`, cartID, userID, variantID).Scan(&cartProductID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrCartNotFound
			}
			return err
		}
		if cartProductID != productID {
			return ports.ErrCartNotFound
		}
		if _, err := tx.Exec(transactionContext, `INSERT INTO wishlist_items (user_id, product_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, productID); err != nil {
			return err
		}
		result, err := tx.Exec(transactionContext, `DELETE FROM cart_items WHERE cart_id = $1 AND variant_id = $2`, cartID, variantID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ports.ErrCartNotFound
		}
		return nil
	})
}

func (r *CommerceRepository) MergeGuestCart(ctx context.Context, userID int64, guestTokenHash string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var guestID, userCartID int64
		if err := tx.QueryRow(transactionContext, `SELECT id FROM carts WHERE purpose='shopping' AND guest_token_hash = $1 AND status = 'active' AND expires_at > NOW() FOR UPDATE`, guestTokenHash).Scan(&guestID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if err := tx.QueryRow(transactionContext, `SELECT id FROM carts WHERE purpose='shopping' AND user_id = $1 AND status = 'active' AND expires_at > NOW() FOR UPDATE`, userID).Scan(&userCartID); errors.Is(err, pgx.ErrNoRows) {
			if err := tx.QueryRow(transactionContext, `INSERT INTO carts (user_id, expires_at) VALUES ($1, NOW() + INTERVAL '30 days') RETURNING id`, userID).Scan(&userCartID); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(transactionContext, `INSERT INTO cart_items (cart_id, variant_id, quantity)
			SELECT $1, ci.variant_id, ci.quantity
			FROM cart_items ci
			JOIN product_variants pv ON pv.id = ci.variant_id AND pv.status = 'active'
			JOIN products p ON p.id = pv.product_id AND p.status = 'approved'
			JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
			JOIN inventory_stock i ON i.variant_id = pv.id
			WHERE ci.cart_id = $2
			ON CONFLICT (cart_id, variant_id) DO UPDATE SET quantity = LEAST(99, cart_items.quantity + EXCLUDED.quantity), updated_at = NOW()`, userCartID, guestID); err != nil {
			return err
		}
		_, err := tx.Exec(transactionContext, `UPDATE carts SET status = 'expired', updated_at = NOW() WHERE id = $1`, guestID)
		return err
	})
}

func (r *CommerceRepository) GetCart(ctx context.Context, cartID int64) (domaincommerce.Cart, error) {
	var cart domaincommerce.Cart
	if err := r.pool.QueryRow(ctx, `SELECT id, expires_at FROM carts WHERE id = $1 AND status = 'active' AND expires_at > NOW()`, cartID).Scan(&cart.ID, &cart.ExpiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domaincommerce.Cart{}, ports.ErrCartNotFound
		}
		return domaincommerce.Cart{}, err
	}
	rows, err := r.pool.Query(ctx, `SELECT ci.variant_id,p.id,p.slug,p.name,CASE WHEN p.status = 'approved' AND s.status = 'active' THEN COALESCE(p.image_url, '') ELSE '' END,pv.name,pv.sku,ci.quantity,pv.price_cents,COALESCE(i.available_quantity,0),
		$2 AND NOT marketplace_option_can_checkout(pv.id,c.user_id,ci.quantity),
		NOT COALESCE(pv.status='active' AND p.status='approved' AND s.status='active' AND i.variant_id IS NOT NULL,false)
		FROM cart_items ci JOIN carts c ON c.id=ci.cart_id
		JOIN product_variants pv ON pv.id=ci.variant_id
		JOIN products p ON p.id=pv.product_id
		LEFT JOIN sellers s ON s.id=p.seller_id
		LEFT JOIN inventory_stock i ON i.variant_id=pv.id
		WHERE ci.cart_id=$1 ORDER BY ci.created_at,ci.variant_id`, cartID, r.policyCheckoutRequired)
	if err != nil {
		return domaincommerce.Cart{}, err
	}
	defer rows.Close()
	cart.Items = make([]domaincommerce.CartItem, 0)
	for rows.Next() {
		var item domaincommerce.CartItem
		if err := rows.Scan(&item.VariantID, &item.ProductID, &item.ProductSlug, &item.ProductName, &item.ImageURL, &item.VariantName, &item.SKU, &item.Quantity, &item.UnitPriceCents, &item.Available, &item.CheckoutBlocked, &item.ListingUnavailable); err != nil {
			return domaincommerce.Cart{}, err
		}
		if item.ListingUnavailable {
			item.Available = 0
			item.CheckoutBlocked = true
		} else {
			item.LineTotalCents = item.UnitPriceCents * int64(item.Quantity)
			cart.SubtotalCents += item.LineTotalCents
		}
		cart.ItemCount += item.Quantity
		cart.Items = append(cart.Items, item)
	}
	return cart, rows.Err()
}

func (r *CommerceRepository) AddWishlist(ctx context.Context, userID, productID int64) error {
	revision, e := ReadPublishedStorefront(ctx, r.pool)
	if e != nil {
		return e
	}
	if !revision.Config.Settings.Features.Wishlist {
		return ports.ErrForbidden
	}
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products p JOIN sellers s ON s.id = p.seller_id AND s.status = 'active' WHERE p.id = $1 AND p.status = 'approved')`, productID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ports.ErrNotFound
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO wishlist_items (user_id, product_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, productID)
	if err != nil {
		return err
	}
	return nil
}

func (r *CommerceRepository) RemoveWishlist(ctx context.Context, userID, productID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM wishlist_items WHERE user_id = $1 AND product_id = $2`, userID, productID)
	return err
}

func (r *CommerceRepository) ListWishlist(ctx context.Context, userID int64) ([]domaincommerce.WishlistItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT wi.product_id,
		       COALESCE(pv.id, 0),
		       p.slug,
		       p.name,
		       b.name,
		       COALESCE(
		         NULLIF(NULLIF(trim(p.image_url), ''), '/assets/images/product-unavailable.svg'),
		         (SELECT NULLIF(pm.public_url, '')
		          FROM product_media pm
		          WHERE pm.product_id = p.id
		            AND pm.status = 'ready'
		            AND pm.visibility = 'public'
		            AND pm.content_type LIKE 'image/%'
		          ORDER BY pm.is_primary DESC, pm.sort_order ASC, pm.id ASC
		          LIMIT 1),
		         '/assets/images/product-unavailable.svg'
		       ),
		       COALESCE(NULLIF(pv.price_cents, 0), p.price_cents),
		       COALESCE(pv.compare_at_cents, p.compare_at_cents, 0),
		       COALESCE(pv.compare_at_cents, p.compare_at_cents, 0) > COALESCE(NULLIF(pv.price_cents, 0), p.price_cents),
		       'INR',
		       COALESCE(i.available_quantity, 0)
		FROM wishlist_items wi
		JOIN products p ON p.id = wi.product_id AND p.status = 'approved'
		JOIN sellers s ON s.id = p.seller_id AND s.status = 'active'
		JOIN brands b ON b.slug = p.brand_slug
		LEFT JOIN LATERAL (
			SELECT pv.id, pv.price_cents, pv.compare_at_cents
			FROM product_variants pv
			WHERE pv.product_id = p.id AND pv.status = 'active'
			ORDER BY pv.id
			LIMIT 1
		) pv ON TRUE
		LEFT JOIN inventory_stock i ON i.variant_id = pv.id
		WHERE wi.user_id = $1
		ORDER BY wi.created_at DESC, wi.product_id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domaincommerce.WishlistItem, 0)
	for rows.Next() {
		var item domaincommerce.WishlistItem
		if err := rows.Scan(
			&item.ProductID,
			&item.VariantID,
			&item.Slug,
			&item.Name,
			&item.Brand,
			&item.ImageURL,
			&item.PriceCents,
			&item.CompareAtCents,
			&item.HasCompareAt,
			&item.Currency,
			&item.Available,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *CommerceRepository) CreateOrder(ctx context.Context, userID, cartID int64, idempotencyKey string, address domaincommerce.AddressInput) (domaincommerce.Order, error) {
	return r.createOrder(ctx, userID, cartID, idempotencyKey, address, "", nil)
}

func (r *CommerceRepository) CreateOrderWithCoupon(ctx context.Context, userID, cartID int64, idempotencyKey string, address domaincommerce.AddressInput, couponCode string) (domaincommerce.Order, error) {
	return r.createOrder(ctx, userID, cartID, idempotencyKey, address, strings.ToUpper(strings.TrimSpace(couponCode)), nil)
}

func (r *CommerceRepository) CreateQuotedOrder(ctx context.Context, userID, cartID int64, key string, address domaincommerce.AddressInput, coupon string, expected int64) (domaincommerce.Order, error) {
	return r.createOrder(ctx, userID, cartID, key, address, strings.ToUpper(strings.TrimSpace(coupon)), &expected)
}

func (r *CommerceRepository) createOrder(ctx context.Context, userID, cartID int64, idempotencyKey string, address domaincommerce.AddressInput, couponCode string, expected *int64) (domaincommerce.Order, error) {
	var order domaincommerce.Order
	addressJSON, err := json.Marshal(address)
	if err != nil {
		return order, err
	}
	requestHash := checkoutRequestHash(cartID, addressJSON, couponCode)
	if domaincommerce.UsesStoreCredit(ctx) {
		requestHash += ":credit"
	}
	if domaincommerce.DeliverySpeed(ctx) == "faster" {
		requestHash += ":faster"
	}
	if makers := domaincommerce.ExpeditedMakers(ctx); makers != "" {
		if !r.LiveDeliveryRates() || len(makers) > 504 || domaincommerce.ExpectedDeliveryPlan(ctx) == "" {
			return order, ports.ErrQuoteChanged
		}
		requestHash += ":makers:" + makers
	}
	deliveryBy := domaincommerce.DeliveryBy(ctx)
	deliveryCountry := domaincommerce.DeliveryCountry(ctx)
	domesticLiveRates := deliveryCountry == "IN" && r.LiveDeliveryRates()
	orderCurrency := "INR"
	var internationalSettings domaincommerce.InternationalCommerceSettings
	if deliveryBy != "" {
		requestHash += ":by:" + deliveryBy
	}
	var deliveryLines []deliveryLine
	var deliveryDecisions []deliveryDecision
	var deliveryErr error
	if r.delivery != nil && domesticLiveRates {
		var saved bool
		if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE idempotency_scope=$1 AND idempotency_key=$2)`, fmt.Sprintf("checkout:%d", userID), idempotencyKey).Scan(&saved); err != nil {
			return order, err
		}
		if !saved {
			deliveryLines, deliveryDecisions, deliveryErr = r.planCheckoutDelivery(ctx, userID, cartID, address.PostalCode)
		}
	}
	err = WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var existingHash *string
		if err := tx.QueryRow(transactionContext, `SELECT id, order_number, status, currency, subtotal_cents, shipping_cents, discount_cents, total_cents, created_at, idempotency_request_hash FROM orders WHERE idempotency_scope = $1 AND idempotency_key = $2`, fmt.Sprintf("checkout:%d", userID), idempotencyKey).Scan(&order.ID, &order.OrderNumber, &order.Status, &order.Currency, &order.SubtotalCents, &order.ShippingCents, &order.DiscountCents, &order.TotalCents, &order.CreatedAt, &existingHash); err == nil {
			if existingHash != nil && *existingHash != requestHash {
				return ports.ErrIdempotencyConflict
			}
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !r.internationalCheckoutAllowed(deliveryCountry) {
			return errors.Join(ports.ErrCheckoutEligibility, domaincommerce.ErrInternationalCheckoutUnavailable)
		}
		if deliveryCountry == "US" {
			if err := tx.QueryRow(transactionContext, `SELECT us_enabled,emergency_disabled,payment_provider,fx_source,fx_rate_micros,ddp_currency,ddp_provider,ddp_guaranteed,seller_settlement_currency,duty_minor,tax_minor,brokerage_minor FROM international_commerce_settings WHERE singleton`).Scan(&internationalSettings.USEnabled, &internationalSettings.EmergencyDisabled, &internationalSettings.PaymentProvider, &internationalSettings.FXSource, &internationalSettings.FXRateMicros, &internationalSettings.DDPCurrency, &internationalSettings.DDPProvider, &internationalSettings.DDPGuaranteed, &internationalSettings.SellerSettlementCurrency, &internationalSettings.DutyMinor, &internationalSettings.TaxMinor, &internationalSettings.BrokerageMinor); err != nil {
				return err
			}
			if !internationalSettings.USEnabled || internationalSettings.EmergencyDisabled {
				return errors.Join(ports.ErrCheckoutEligibility, domaincommerce.ErrInternationalCheckoutUnavailable)
			}
			if err := internationalSettings.Validate(); err != nil {
				return err
			}
			orderCurrency = internationalSettings.DDPCurrency
		}
		var cartOwner int64
		cartErr := tx.QueryRow(transactionContext, `SELECT COALESCE(user_id,0) FROM carts WHERE id = $1 AND status = 'active' AND expires_at > NOW() FOR UPDATE`, cartID).Scan(&cartOwner)
		if cartErr != nil && !errors.Is(cartErr, pgx.ErrNoRows) {
			return cartErr
		}
		if cartErr != nil || cartOwner != userID {
			// A concurrent identical checkout may have completed while this
			// request waited on the cart lock. Return its durable result only.
			var existingHash *string
			if err := tx.QueryRow(transactionContext, `SELECT id, order_number, status, currency, subtotal_cents, shipping_cents, discount_cents, total_cents, created_at, idempotency_request_hash FROM orders WHERE idempotency_scope = $1 AND idempotency_key = $2`, fmt.Sprintf("checkout:%d", userID), idempotencyKey).Scan(&order.ID, &order.OrderNumber, &order.Status, &order.Currency, &order.SubtotalCents, &order.ShippingCents, &order.DiscountCents, &order.TotalCents, &order.CreatedAt, &existingHash); err == nil {
				if existingHash != nil && *existingHash != requestHash {
					return ports.ErrIdempotencyConflict
				}
				return nil
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			return ports.ErrCartNotFound
		}
		if r.policyCheckoutRequired {
			if err := checkPolicyCheckout(transactionContext, tx, userID, cartID, true); err != nil {
				return err
			}
		}
		if r.invoiceProfilesRequired {
			var missing bool
			if err := tx.QueryRow(transactionContext, `SELECT EXISTS(SELECT 1 FROM cart_items ci JOIN product_variants v ON v.id=ci.variant_id JOIN products p ON p.id=v.product_id LEFT JOIN seller_invoice_profiles ip ON ip.seller_id=p.seller_id LEFT JOIN variant_tax_profiles tp ON tp.variant_id=v.id WHERE ci.cart_id=$1 AND (ip.seller_id IS NULL OR ip.checkout_review_hold OR (tp.variant_id IS NOT NULL AND tp.checkout_review_hold) OR (ip.registration='unregistered' AND tp.variant_id IS NOT NULL AND tp.rate_basis_points<>0)))`, cartID).Scan(&missing); err != nil {
				return err
			}
			if missing {
				return ports.ErrInvalidState
			}
		}
		// Serialize checkout with seller role replacement before availability is read.
		sellerLocks, lockErr := tx.Query(transactionContext, `SELECT s.id FROM sellers s WHERE s.id IN (SELECT p.seller_id FROM cart_items ci JOIN product_variants v ON v.id=ci.variant_id JOIN products p ON p.id=v.product_id WHERE ci.cart_id=$1) ORDER BY s.id FOR UPDATE`, cartID)
		if lockErr != nil {
			return lockErr
		}
		for sellerLocks.Next() {
			var id int64
			if err := sellerLocks.Scan(&id); err != nil {
				sellerLocks.Close()
				return err
			}
		}
		lockErr = sellerLocks.Err()
		sellerLocks.Close()
		if lockErr != nil {
			return lockErr
		}
		var cartItemCount int
		if err := tx.QueryRow(transactionContext, `SELECT COUNT(*) FROM cart_items WHERE cart_id=$1`, cartID).Scan(&cartItemCount); err != nil {
			return err
		}
		priceExpr := "pv.price_cents"
		availabilityExpr := "p.status, pv.status, COALESCE(s.status, 'unavailable')"
		if deliveryCountry == "US" {
			priceExpr = "COALESCE((SELECT ipl.retail_price_minor FROM international_product_listings ipl WHERE ipl.product_id=p.id AND ipl.country_code='US' AND ipl.status='approved' AND ipl.retail_price_minor>0 ORDER BY ipl.updated_at DESC LIMIT 1),0)"
			availabilityExpr += ", EXISTS(SELECT 1 FROM international_product_listings approved_ipl WHERE approved_ipl.product_id=p.id AND approved_ipl.country_code='US' AND approved_ipl.status='approved' AND approved_ipl.retail_price_minor>0)"
		}
		rows, err := tx.Query(transactionContext, `SELECT ci.variant_id, p.id, p.seller_id, p.name, pv.sku, `+priceExpr+`, ci.quantity, COALESCE(i.available_quantity, 0), `+availabilityExpr+` FROM cart_items ci JOIN product_variants pv ON pv.id = ci.variant_id JOIN products p ON p.id = pv.product_id LEFT JOIN sellers s ON s.id = p.seller_id LEFT JOIN inventory_stock i ON i.variant_id = pv.id WHERE ci.cart_id = $1 ORDER BY ci.variant_id FOR UPDATE OF ci`, cartID)
		if err != nil {
			return err
		}
		defer rows.Close()
		type line struct {
			variantID                                  int64
			productID, sellerID                        int64
			name, sku                                  string
			price                                      int64
			quantity, available                        int
			productStatus, variantStatus, sellerStatus string
			internationalApproved                      bool
		}
		lines := make([]line, 0)
		var subtotal int64
		for rows.Next() {
			var item line
			if deliveryCountry == "US" {
				if err := rows.Scan(&item.variantID, &item.productID, &item.sellerID, &item.name, &item.sku, &item.price, &item.quantity, &item.available, &item.productStatus, &item.variantStatus, &item.sellerStatus, &item.internationalApproved); err != nil {
					return err
				}
			} else if err := rows.Scan(&item.variantID, &item.productID, &item.sellerID, &item.name, &item.sku, &item.price, &item.quantity, &item.available, &item.productStatus, &item.variantStatus, &item.sellerStatus); err != nil {
				return err
			}
			if item.productStatus != "approved" {
				return ports.ErrInvalidState
			}
			if item.variantStatus != "active" {
				return ports.ErrInvalidState
			}
			if item.sellerStatus != "active" {
				return ports.ErrInvalidState
			}
			if deliveryCountry == "US" && (!item.internationalApproved || item.price <= 0) {
				return domaincommerce.ErrInternationalListingUnavailable
			}
			if item.quantity > item.available {
				return ports.ErrInsufficientStock
			}
			subtotal += item.price * int64(item.quantity)
			lines = append(lines, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(lines) == 0 {
			return ports.ErrCartNotFound
		}
		if len(lines) != cartItemCount {
			return ports.ErrInvalidState
		}
		if expectedItems := domaincommerce.ExpectedCartItems(transactionContext); expectedItems != "" {
			var actual strings.Builder
			for i, item := range lines {
				if i > 0 {
					actual.WriteByte(',')
				}
				fmt.Fprintf(&actual, "%d:%d:%d", item.variantID, item.quantity, item.price)
			}
			if actual.String() != expectedItems {
				return ports.ErrQuoteChanged
			}
		}
		orderNumber := newOrderNumber(userID)
		revision, policyErr := readPlacementPolicy(transactionContext, tx)
		if policyErr != nil {
			return policyErr
		}
		if wanted, ok := storefront.ExpectedPolicy(transactionContext); ok && wanted != revision.ID {
			return ports.ErrQuoteChanged
		}
		if deliveryCountry == "IN" && !revision.Config.Settings.Policy.Serves(address.PostalCode) {
			return fmt.Errorf("%w: %w", ports.ErrInvalidState, ports.ErrDeliveryUnavailable)
		}
		if deliveryBy != "" && !domesticLiveRates {
			return ports.ErrDeliveryDateUnavailable
		}
		if r.delivery != nil && domesticLiveRates {
			if deliveryErr != nil {
				return deliveryErr
			}
			current, err := checkoutDeliveryLines(transactionContext, tx, userID, cartID, true)
			if err != nil {
				return err
			}
			if !slices.Equal(current, deliveryLines) {
				return ports.ErrQuoteChanged
			}
		}
		if couponCode != "" && !revision.Config.Settings.Features.Coupons {
			return ports.ErrCouponInvalid
		}
		shipping, shippingAvailable := revision.Config.Settings.Policy.ShippingForCountry(deliveryCountry, subtotal)
		if !shippingAvailable {
			return ports.ErrDeliveryUnavailable
		}
		var ddp *domaincommerce.DDPBreakdown
		if deliveryCountry == "US" {
			shipping, err = domaincommerce.ConvertINRMinorToUSDMinor(shipping, internationalSettings.FXRateMicros)
			if err != nil {
				return err
			}
			breakdown, breakdownErr := domaincommerce.NewDDPBreakdown(internationalSettings.DDPCurrency, shipping, internationalSettings.DutyMinor, internationalSettings.TaxMinor, internationalSettings.BrokerageMinor)
			if breakdownErr != nil {
				return breakdownErr
			}
			ddp = &breakdown
		}
		if domesticLiveRates {
			if expected == nil {
				return ports.ErrQuoteChanged
			}
			shipping, err = checkoutDeliveryCharge(deliveryDecisions)
			if err != nil {
				return err
			}
			if quoted, ok := domaincommerce.ExpectedShipping(transactionContext); ok && quoted != shipping {
				return ports.ErrQuoteChanged
			}
			plan := domaincommerce.ExpectedDeliveryPlan(transactionContext)
			if (plan != "" || deliveryBy != "" || domaincommerce.DeliverySpeed(transactionContext) == "faster") && plan != checkoutPlanFingerprint(deliveryDecisions) {
				return ports.ErrQuoteChanged
			}
		}
		couponID, promotionID, discount, freeShipping, err := checkoutDiscount(transactionContext, tx, userID, cartID, shipping, couponCode, deliveryCountry, true)
		if err != nil {
			return err
		}
		var support int64
		if domesticLiveRates {
			support = shippingSupport(subtotal, discount, freeShipping, deliveryDecisions)
		}
		shippingTotal := shipping
		if ddp != nil {
			shippingTotal = ddp.TotalMinor
		}
		total := subtotal + shippingTotal - discount - support
		if expected != nil && *expected != total {
			return ports.ErrQuoteChanged
		}

		var fxNumerator, fxDenominator any
		if deliveryCountry == "US" {
			fxNumerator = int64(1_000_000)
			fxDenominator = internationalSettings.FXRateMicros
		}
		err = tx.QueryRow(transactionContext, `INSERT INTO orders (order_number, user_id, status, currency, subtotal_cents, shipping_cents, discount_cents, total_cents, address_snapshot, idempotency_scope, idempotency_key, idempotency_request_hash, shipping_support_cents, display_currency, payment_currency, fx_rate_numerator, fx_rate_denominator, fx_locked_at, ddp_confirmed) VALUES ($1, $2, 'pending_payment', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13, $14, $15, CASE WHEN $13='USD' THEN NOW() ELSE NULL END, $16) ON CONFLICT (idempotency_scope, idempotency_key) DO NOTHING RETURNING id, order_number, status, currency, subtotal_cents, shipping_cents, discount_cents, total_cents, created_at`, orderNumber, userID, orderCurrency, subtotal, shipping, discount+support, total, addressJSON, fmt.Sprintf("checkout:%d", userID), idempotencyKey, requestHash, support, orderCurrency, fxNumerator, fxDenominator, deliveryCountry == "US").Scan(&order.ID, &order.OrderNumber, &order.Status, &order.Currency, &order.SubtotalCents, &order.ShippingCents, &order.DiscountCents, &order.TotalCents, &order.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			var existingHash *string
			if selectErr := tx.QueryRow(transactionContext, `SELECT id, order_number, status, currency, subtotal_cents, shipping_cents, discount_cents, total_cents, created_at, idempotency_request_hash FROM orders WHERE idempotency_scope = $1 AND idempotency_key = $2`, fmt.Sprintf("checkout:%d", userID), idempotencyKey).Scan(&order.ID, &order.OrderNumber, &order.Status, &order.Currency, &order.SubtotalCents, &order.ShippingCents, &order.DiscountCents, &order.TotalCents, &order.CreatedAt, &existingHash); selectErr != nil {
				return selectErr
			} else if existingHash != nil && *existingHash != requestHash {
				return ports.ErrIdempotencyConflict
			}
			return nil
		}
		if err != nil {
			return mapCommerceError(err)
		}
		if deliveryCountry == "US" {
			if ddp == nil {
				return domaincommerce.ErrInternationalCheckoutUnavailable
			}
			if _, err = tx.Exec(transactionContext, `INSERT INTO order_pricing_components(order_id,component_type,currency,amount_minor,source,metadata) VALUES($1,'shipping',$2,$3,'international_settings',jsonb_build_object('ddp_confirmed',true)),($1,'duty',$2,$4,'international_settings','{}'::jsonb),($1,'tax',$2,$5,'international_settings','{}'::jsonb),($1,'brokerage',$2,$6,'international_settings','{}'::jsonb) ON CONFLICT (order_id,component_type) DO NOTHING`, order.ID, ddp.Currency, ddp.ShippingMinor, ddp.DutyMinor, ddp.TaxMinor, ddp.BrokerageMinor); err != nil {
				return err
			}
		}
		if r.delivery != nil && domesticLiveRates {
			if err := r.delivery.saveDecisions(transactionContext, tx, order.ID, deliveryDecisions); err != nil {
				return err
			}
		}
		policyJSON, _ := json.Marshal(revision.Config.Settings.Policy)
		if _, err = tx.Exec(transactionContext, `UPDATE orders SET policy_revision=NULLIF($2,0),policy_snapshot=$3 WHERE id=$1 AND policy_snapshot IS NULL`, order.ID, revision.ID, policyJSON); err != nil {
			return err
		}
		if couponID != 0 {
			if _, err := tx.Exec(transactionContext, `INSERT INTO promotion_usages (promotion_id,coupon_id,user_id,order_id,amount_cents) VALUES ($1,$2,$3,$4,$5)`, promotionID, couponID, userID, order.ID, discount); err != nil {
				return err
			}
			if _, err := tx.Exec(transactionContext, `UPDATE coupons SET usage_count=usage_count+1 WHERE id=$1`, couponID); err != nil {
				return err
			}
			if _, err := tx.Exec(transactionContext, `UPDATE promotions SET usage_count=usage_count+1,updated_at=NOW() WHERE id=$1`, promotionID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(transactionContext, `
			INSERT INTO addresses (user_id, recipient_name, phone, line1, line2, city, state, postal_code, country_code)
			SELECT $1::bigint, $2::text, $3::text, $4::text, $5::text, $6::text, $7::text, $8::text, $9::text
			WHERE NOT EXISTS (
				SELECT 1 FROM addresses
				WHERE user_id = $1::bigint AND recipient_name = $2::text AND phone = $3::text AND line1 = $4::text AND line2 = $5::text
				  AND city = $6::text AND state = $7::text AND postal_code = $8::text AND country_code = $9::text
			)`, userID, address.RecipientName, address.Phone, address.Line1, address.Line2, address.City, address.State, address.PostalCode, address.CountryCode); err != nil {
			return err
		}
		var reservationID int64
		if err := tx.QueryRow(transactionContext, `INSERT INTO inventory_reservations (order_id, expires_at) VALUES ($1, NOW() + INTERVAL '30 minutes') RETURNING id`, order.ID).Scan(&reservationID); err != nil {
			return err
		}
		for _, item := range lines {
			if deliveryCountry == "US" {
				var exportPrice int64
				var exportCurrency string
				var listingStatus string
				if err := tx.QueryRow(transactionContext, `SELECT status,export_purchase_price_cents,export_currency FROM international_product_listings WHERE product_id=$1 AND country_code='US' FOR SHARE`, item.productID).Scan(&listingStatus, &exportPrice, &exportCurrency); err != nil || listingStatus != "approved" || exportPrice <= 0 {
					return domaincommerce.ErrInternationalListingUnavailable
				}
				if _, err := tx.Exec(transactionContext, `INSERT INTO international_seller_fulfillments(order_id,seller_id,mode,status,purchase_price_minor,purchase_currency) VALUES($1,$2,'weevcrafts_consolidated','awaiting_seller_handover',$3,$4) ON CONFLICT (order_id,seller_id) DO UPDATE SET purchase_price_minor=international_seller_fulfillments.purchase_price_minor+EXCLUDED.purchase_price_minor,updated_at=NOW()`, order.ID, item.sellerID, exportPrice*int64(item.quantity), strings.ToUpper(exportCurrency)); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(transactionContext, `INSERT INTO order_items (order_id, variant_id, product_name, sku, unit_price_cents, quantity, line_total_cents) VALUES ($1, $2, $3, $4, $5, $6, $7)`, order.ID, item.variantID, item.name, item.sku, item.price, item.quantity, item.price*int64(item.quantity)); err != nil {
				return err
			}
			if _, err := tx.Exec(transactionContext, `INSERT INTO inventory_reservation_items (reservation_id, variant_id, quantity) VALUES ($1, $2, $3)`, reservationID, item.variantID, item.quantity); err != nil {
				return err
			}
			result, err := tx.Exec(transactionContext, `UPDATE inventory_stock
				SET available_quantity = available_quantity - $2,
				reserved_quantity = reserved_quantity + $2, updated_at = NOW()
				WHERE variant_id = $1 AND available_quantity >= $2`, item.variantID, item.quantity)
			if err != nil {
				return err
			}
			if result.RowsAffected() != 1 {
				return ports.ErrInsufficientStock
			}
		}
		if err := snapshotOrderDiscounts(transactionContext, tx, order.ID, promotionID); err != nil {
			return err
		}
		credit, creditErr := reserveOrderCredit(transactionContext, tx, userID, order.ID, order.TotalCents, domaincommerce.UsesStoreCredit(ctx))
		if creditErr != nil {
			return creditErr
		}
		order.CreditCents = credit
		if wanted, ok := domaincommerce.ExpectedCredit(ctx); ok && wanted != credit {
			return ports.ErrQuoteChanged
		}
		provider, paymentStatus := "razorpay", "created"
		if deliveryCountry == "US" && strings.TrimSpace(r.internationalPaymentProvider) != "" {
			provider = r.internationalPaymentProvider
		}
		if credit == order.TotalCents && credit > 0 {
			provider, paymentStatus = "store_credit", "funded"
		}
		if _, err := tx.Exec(transactionContext, `INSERT INTO payment_attempts (order_id, provider, status, amount_cents, currency) VALUES ($1, $2, $3, $4, $5)`, order.ID, provider, paymentStatus, order.TotalCents-credit, orderCurrency); err != nil {
			return err
		}
		if r.policyCheckoutRequired {
			if _, err := tx.Exec(transactionContext, `UPDATE marketplace_policy_settings SET pilot_order_id=$1 WHERE id AND shipping_mode='pilot'
				AND NOT EXISTS(SELECT 1 FROM marketplace_checkout_health WHERE id)`, order.ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(transactionContext, `UPDATE checkout_recovery SET order_id=$2 WHERE cart_id=$1`, cartID, order.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(transactionContext, `INSERT INTO order_status_history (order_id, to_status, actor_id, reason) VALUES ($1, 'pending_payment', $2, 'checkout created')`, order.ID, userID); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"order_id": order.ID, "order_number": order.OrderNumber, "status": order.Status})
		_, err = tx.Exec(transactionContext, `INSERT INTO outbox_events (event_type, aggregate_type, aggregate_id, payload) VALUES ('OrderCreated', 'Order', $1, $2)`, order.OrderNumber, payload)
		if err != nil {
			return err
		}
		_, err = tx.Exec(transactionContext, `UPDATE carts SET status = 'checked_out', checkout_order_id=$2, updated_at = NOW() WHERE id = $1`, cartID, order.ID)
		if err == nil && provider == "store_credit" {
			err = commitCapturedOrder(transactionContext, tx, order.ID, reservationID, "pending_payment")
			if err == nil {
				order.Status = "paid"
			}
		}
		return err
	})
	if err == nil && order.ID > 0 {
		err = r.pool.QueryRow(ctx, `SELECT credit_cents FROM orders WHERE id=$1`, order.ID).Scan(&order.CreditCents)
	}
	if r.policyCheckoutRequired && errors.Is(err, ports.ErrDeliveryUnavailable) {
		r.rememberCheckoutWait(ctx, userID, cartID)
	}
	return order, err
}

func (r *CommerceRepository) ListOrders(ctx context.Context, userID int64, limit int) ([]domaincommerce.Order, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, order_number, status, currency, subtotal_cents, shipping_cents, discount_cents, total_cents, created_at FROM orders WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orders := make([]domaincommerce.Order, 0)
	for rows.Next() {
		var order domaincommerce.Order
		if err := rows.Scan(&order.ID, &order.OrderNumber, &order.Status, &order.Currency, &order.SubtotalCents, &order.ShippingCents, &order.DiscountCents, &order.TotalCents, &order.CreatedAt); err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	return orders, rows.Err()
}

func (r *CommerceRepository) GetOrder(ctx context.Context, userID int64, orderNumber string) (domaincommerce.OrderDetail, error) {
	var detail domaincommerce.OrderDetail
	var addressData []byte
	if err := r.pool.QueryRow(ctx, `
		SELECT o.id, o.order_number, o.status, o.currency, o.subtotal_cents,
		       o.shipping_cents, o.discount_cents, o.total_cents, o.created_at,
		       COALESCE(CASE WHEN pa.status='pending' AND last_payment.status='failed' THEN 'failed' ELSE pa.status END, ''),o.payment_review_required,o.address_snapshot,
		       EXISTS(SELECT 1 FROM inventory_reservations ir WHERE ir.order_id=o.id AND (ir.status='expired' OR (ir.status='active' AND ir.expires_at<=NOW()))),
		       COALESCE(pa.status='authorized' OR last_payment.status='pending',false),
		       `+paymentOrderPayableSQL+` AND NOT COALESCE(pa.creation_started_at IS NOT NULL AND pa.provider_order_id IS NULL,false),
		       COALESCE(pa.creation_started_at IS NOT NULL AND pa.provider_order_id IS NULL AND pa.creation_review_reason='',false),
		       COALESCE(pa.creation_review_reason<>'',false)
		FROM orders o
		LEFT JOIN LATERAL (SELECT id,status,provider_order_id,creation_started_at,creation_review_reason FROM payment_attempts WHERE order_id=o.id ORDER BY id DESC LIMIT 1) pa ON true
		LEFT JOIN LATERAL (SELECT status FROM provider_payment_attempts WHERE payment_attempt_id=pa.id
		 ORDER BY (status='pending') DESC,updated_at DESC,provider_payment_id DESC LIMIT 1) last_payment ON true
		WHERE o.user_id = $1 AND o.order_number = $2`, userID, orderNumber).Scan(&detail.ID, &detail.OrderNumber, &detail.Status, &detail.Currency, &detail.SubtotalCents, &detail.ShippingCents, &detail.DiscountCents, &detail.TotalCents, &detail.CreatedAt, &detail.PaymentStatus, &detail.PaymentReview, &addressData, &detail.PaymentExpired, &detail.PaymentInProgress, &detail.CanPay, &detail.PaymentCreationPending, &detail.PaymentCreationReview); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domaincommerce.OrderDetail{}, ports.ErrOrderNotFound
		}
		return domaincommerce.OrderDetail{}, err
	}
	if err := r.pool.QueryRow(ctx, `SELECT credit_cents FROM orders WHERE id=$1`, detail.ID).Scan(&detail.CreditCents); err != nil {
		return detail, err
	}
	if err := json.Unmarshal(addressData, &detail.Contact); err != nil {
		return domaincommerce.OrderDetail{}, err
	}
	// The mobile customer order detail may use the destination country to
	// explain country-specific policy. Keep the full address customer-scoped;
	// never expose it through seller or company projections here.
	detail.ShippingAddress = detail.Contact
	progress, err := readOrderItems(ctx, r.pool, detail.ID, 0)
	if err != nil {
		return detail, err
	}
	detail.ItemProgress = progress
	for _, x := range progress {
		detail.Items = append(detail.Items, domaincommerce.OrderItem{ID: x.ID, ProductName: x.Name, SKU: x.SKU, Quantity: x.Ordered, UnitPriceCents: x.UnitPriceCents, LineTotalCents: x.OriginalCents})
	}
	fulfillmentRows, err := r.pool.Query(ctx, `
		SELECT s.display_name, COALESCE(sf.status, 'pending'), COALESCE(sf.carrier, ''), COALESCE(sf.tracking_number, ''),
		       COALESCE(sf.last_note, ''), COALESCE(sf.updated_at, o.created_at), COALESCE(sf.revision, 0),
     CASE WHEN EXISTS (SELECT 1 FROM delivery_exceptions e JOIN shiprocket_shipments sr
       ON sr.order_id=e.order_id AND sr.seller_id=e.seller_id AND sr.environment='live'
       WHERE e.order_id=o.id AND e.seller_id=s.id AND e.environment='live' AND e.resolved_at IS NULL AND e.kind IN ('provider_exception','cancelled_parcel'))
       THEN 'under_review' ELSE '' END
  FROM order_items oi
		JOIN product_variants v ON v.id = oi.variant_id
		JOIN products p ON p.id = v.product_id
		JOIN sellers s ON s.id = p.seller_id
		JOIN orders o ON o.id = oi.order_id
		LEFT JOIN seller_fulfillments sf ON sf.order_id = oi.order_id AND sf.seller_id = s.id
		WHERE oi.order_id = $1
		GROUP BY s.id, s.display_name, sf.status, sf.carrier, sf.tracking_number, sf.last_note, sf.updated_at, sf.revision, o.id, o.created_at
		ORDER BY COALESCE(sf.updated_at, o.created_at) DESC, s.id DESC`, detail.ID)
	if err != nil {
		return domaincommerce.OrderDetail{}, err
	}
	defer fulfillmentRows.Close()
	detail.Fulfillments = make([]domaincommerce.OrderFulfillment, 0)
	for fulfillmentRows.Next() {
		var fulfillment domaincommerce.OrderFulfillment
		if err := fulfillmentRows.Scan(&fulfillment.SellerName, &fulfillment.Status, &fulfillment.Carrier, &fulfillment.TrackingNumber, &fulfillment.LastNote, &fulfillment.UpdatedAt, &fulfillment.Revision, &fulfillment.DeliveryUpdate); err != nil {
			return domaincommerce.OrderDetail{}, err
		}
		detail.Fulfillments = append(detail.Fulfillments, fulfillment)
	}
	if err := fulfillmentRows.Err(); err != nil {
		return detail, err
	}
	fulfillmentRows.Close()
	financial, err := readOrderFinancial(ctx, r.pool, detail.ID, 0)
	if err != nil {
		return detail, err
	}
	detail.PaymentSummary = &financial
	if err = r.pool.QueryRow(ctx, `SELECT CASE WHEN workflow_version=2 THEN lifecycle_status ELSE '' END, workflow_version FROM orders WHERE id=$1`, detail.ID).Scan(&detail.ProcessingStatus, &detail.WorkflowVersion); err != nil {
		return detail, err
	}
	if ports.OrderWorkspaceMetadataRequested(ctx) {
		if err = r.loadOrderWorkspaceMetadata(ctx, userID, &detail); err != nil {
			return detail, err
		}
	}
	return detail, nil
}

func (r *CommerceRepository) CancelOrder(ctx context.Context, userID int64, orderNumber string) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var orderID, reservationID int64
		var status string
		var review bool
		if err := tx.QueryRow(transactionContext, `SELECT id, status, payment_review_required FROM orders WHERE user_id = $1 AND order_number = $2 FOR UPDATE`, userID, orderNumber).Scan(&orderID, &status, &review); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrOrderNotFound
			}
			return err
		}
		if status != "pending_payment" || review {
			return ports.ErrInvalidState
		}
		var reconciled bool
		if err := tx.QueryRow(transactionContext, `SELECT marketplace_payment_resolved_for_release($1)`, orderID).Scan(&reconciled); err != nil {
			return err
		}
		if !reconciled {
			return ports.ErrInvalidState
		}
		if err := tx.QueryRow(transactionContext, `SELECT id FROM inventory_reservations WHERE order_id = $1 AND status = 'active' FOR UPDATE`, orderID).Scan(&reservationID); err != nil {
			return err
		}
		if _, err := releaseReservationWithStatus(transactionContext, tx, reservationID, "released"); err != nil {
			return err
		}
		if _, err := tx.Exec(transactionContext, `UPDATE orders SET status = 'cancelled', updated_at = NOW() WHERE id = $1`, orderID); err != nil {
			return err
		}
		_, err := tx.Exec(transactionContext, `INSERT INTO order_status_history (order_id, from_status, to_status, actor_id, reason) VALUES ($1, 'pending_payment', 'cancelled', $2, 'customer cancelled before payment')`, orderID, userID)
		return err
	})
}

func (r *CommerceRepository) ReleaseExpiredReservations(ctx context.Context, limit int) (released int, err error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	err = WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		rows, queryErr := tx.Query(transactionContext, `
			SELECT ir.id, ir.order_id
			FROM orders o JOIN inventory_reservations ir ON ir.order_id=o.id
			WHERE o.status='pending_payment' AND ir.status = 'active' AND ir.expires_at <= NOW() AND marketplace_payment_resolved_for_release(o.id)
			ORDER BY ir.id
			FOR UPDATE OF o SKIP LOCKED
			LIMIT $1`, limit)
		if queryErr != nil {
			return queryErr
		}
		type expiredReservation struct {
			id      int64
			orderID int64
		}
		reservations := make([]expiredReservation, 0, limit)
		for rows.Next() {
			var reservationID, orderID int64
			if scanErr := rows.Scan(&reservationID, &orderID); scanErr != nil {
				rows.Close()
				return scanErr
			}
			reservations = append(reservations, expiredReservation{id: reservationID, orderID: orderID})
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			rows.Close()
			return rowsErr
		}
		rows.Close()
		for _, reservation := range reservations {
			if _, releaseErr := releaseReservationWithStatus(transactionContext, tx, reservation.id, "expired"); releaseErr != nil {
				return releaseErr
			}
			if _, updateErr := tx.Exec(transactionContext, `UPDATE orders SET status = 'payment_failed', updated_at = NOW() WHERE id = $1 AND status = 'pending_payment'`, reservation.orderID); updateErr != nil {
				return updateErr
			}
			if _, historyErr := tx.Exec(transactionContext, `INSERT INTO order_status_history (order_id, from_status, to_status, reason) VALUES ($1, 'pending_payment', 'payment_failed', 'payment reservation expired')`, reservation.orderID); historyErr != nil {
				return historyErr
			}
			if _, paymentErr := tx.Exec(transactionContext, `UPDATE payment_attempts SET status = 'failed', failure_code = 'reservation_expired', updated_at = NOW() WHERE order_id = $1 AND status IN ('created', 'pending')`, reservation.orderID); paymentErr != nil {
				return paymentErr
			}
			released++
		}
		return nil
	})
	return released, err
}

func (r *CommerceRepository) assertAvailableVariant(ctx context.Context, variantID int64) error {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_variants pv JOIN products p ON p.id = pv.product_id AND p.status = 'approved' JOIN sellers s ON s.id = p.seller_id AND s.status = 'active' JOIN inventory_stock i ON i.variant_id = pv.id WHERE pv.id = $1 AND pv.status = 'active')`, variantID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ports.ErrNotFound
	}
	return nil
}

func mapCommerceError(err error) error {
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		if strings.Contains(pgError.ConstraintName, "sku") || strings.Contains(pgError.Detail, "(sku)") {
			return ports.ErrDuplicateSKU
		}
		return fmt.Errorf("duplicate commerce record: %w", err)
	}
	return err
}

func hashGuestToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func checkoutRequestHash(cartID int64, addressJSON []byte, couponCode string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%s:", cartID, strings.ToUpper(strings.TrimSpace(couponCode))) + string(addressJSON)))
	return hex.EncodeToString(digest[:])
}

func newOrderNumber(userID int64) string {
	return fmt.Sprintf("WC-%s-%d", time.Now().UTC().Format("20060102-150405.000000000"), userID)
}

func normalizeGuestToken(token string) string {
	return strings.TrimSpace(token)
}
