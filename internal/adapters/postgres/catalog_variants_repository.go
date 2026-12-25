package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *CommerceRepository) ListSellerProductVariants(ctx context.Context, ownerUserID, productID int64) ([]commerce.ProductVariant, error) {
	var allowed bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM products p JOIN sellers s ON s.id=p.seller_id
		JOIN users u ON u.id=$2 AND u.status='active'
		WHERE p.id=$1 AND p.status<>'archived' AND s.status='active'
		AND ((s.owner_user_id=$2) ))`, productID, ownerUserID).Scan(&allowed)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ports.ErrForbidden
	}
	return listProductVariants(ctx, r.pool, productID)
}

func (r *CommerceRepository) ListAdminProductVariants(ctx context.Context, actorID, productID int64) ([]commerce.ProductVariant, error) {
	var allowed bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$1 AND u.status='active' AND ur.role_slug IN ('super_admin', 'admin'))`, actorID).Scan(&allowed)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ports.ErrForbidden
	}
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE id=$1 AND status<>'archived')`, productID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ports.ErrNotFound
	}
	return listProductVariants(ctx, r.pool, productID)
}

func listProductVariants(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, productID int64) ([]commerce.ProductVariant, error) {
	rows, err := q.Query(ctx, `SELECT pv.id,pv.product_id,pv.name,pv.sku,pv.price_cents,pv.cost_price_cents,
		COALESCE(pv.compare_at_cents,0),pv.compare_at_cents IS NOT NULL,
		COALESCE(i.available_quantity,0),COALESCE(i.reserved_quantity,0),pv.status,
		pv.shipping_weight_g,pv.shipping_length_cm,pv.shipping_width_cm,pv.shipping_height_cm,
		COALESCE(pv.attributes,'{}'::jsonb),pv.media_id,COALESCE('/media/products/'||pm.id::text,''),pv.sort_order,
		pv.return_class,pv.return_class_request
		FROM product_variants pv LEFT JOIN inventory_stock i ON i.variant_id=pv.id
		LEFT JOIN product_media pm ON pm.id=pv.media_id AND pm.product_id=pv.product_id AND pm.status='ready'
		WHERE pv.product_id=$1 ORDER BY CASE WHEN pv.status='active' THEN 0 WHEN pv.status='pending_review' THEN 1 ELSE 2 END,pv.sort_order ASC,pv.id ASC`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	variants := make([]commerce.ProductVariant, 0)
	for rows.Next() {
		var v commerce.ProductVariant
		var rawAttrs []byte
		if err := rows.Scan(&v.ID, &v.ProductID, &v.Name, &v.SKU, &v.PriceCents, &v.CostPriceCents, &v.CompareAtCents, &v.HasCompareAt, &v.Available, &v.Reserved, &v.Status, &v.Parcel.WeightGrams, &v.Parcel.LengthCM, &v.Parcel.WidthCM, &v.Parcel.HeightCM, &rawAttrs, &v.MediaID, &v.ImageURL, &v.SortOrder, &v.ReturnClass, &v.ReturnClassRequest); err != nil {
			return nil, err
		}
		v.Attributes = unmarshalVariantAttributes(rawAttrs)
		variants = append(variants, v)
	}
	return variants, rows.Err()
}

func (r *CommerceRepository) CreateSellerProductVariant(ctx context.Context, ownerUserID, productID int64, input commerce.ProductVariantInput) (commerce.ProductVariant, error) {
	return r.createProductVariant(ctx, ownerUserID, productID, input, false)
}

func (r *CommerceRepository) CreateAdminProductVariant(ctx context.Context, actorID, productID int64, input commerce.ProductVariantInput) (commerce.ProductVariant, error) {
	return r.createProductVariant(ctx, actorID, productID, input, true)
}

func (r *CommerceRepository) createProductVariant(ctx context.Context, actorID, productID int64, input commerce.ProductVariantInput, admin bool) (commerce.ProductVariant, error) {
	var variant commerce.ProductVariant
	if input.Parcel != nil && !input.Parcel.Valid() {
		return variant, ports.ErrShippingInput
	}
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		var productStatus string
		var lockErr error
		if admin {
			if err := requireCompanyCatalogActor(txctx, tx, actorID); err != nil {
				return err
			}
			productStatus, lockErr = lockAdminVariantProduct(txctx, tx, productID)
		} else {
			productStatus, lockErr = lockSellerVariantProduct(txctx, tx, actorID, productID)
		}
		if lockErr != nil {
			return lockErr
		}
		mediaID, imageURL, err := resolveVariantMedia(txctx, tx, productID, input.MediaID)
		if err != nil {
			return err
		}
		sortOrder := 0
		if input.SortOrder != nil {
			sortOrder = *input.SortOrder
		} else {
			_ = tx.QueryRow(txctx, `SELECT COALESCE(MAX(sort_order)+1,0) FROM product_variants WHERE product_id=$1`, productID).Scan(&sortOrder)
		}
		const status = "active"
		attrsJSON := marshalVariantAttributes(input.Attributes)
		if err := tx.QueryRow(txctx, `INSERT INTO product_variants(product_id,name,sku,price_cents,compare_at_cents,cost_price_cents,attributes,media_id,sort_order,status)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, productID, input.Name, input.SKU, input.PriceCents, input.CompareAtCents, input.CostPriceCents, attrsJSON, mediaID, sortOrder, status).Scan(&variant.ID); err != nil {
			return mapCommerceError(err)
		}
		if _, err := tx.Exec(txctx, `INSERT INTO inventory_stock(variant_id,available_quantity) VALUES($1,$2)`, variant.ID, input.InitialStock); err != nil {
			return err
		}
		variant.ProductID, variant.Name, variant.SKU = productID, input.Name, input.SKU
		variant.PriceCents, variant.CostPriceCents, variant.Available, variant.Status = input.PriceCents, input.CostPriceCents, input.InitialStock, status
		variant.Attributes, variant.MediaID, variant.ImageURL, variant.SortOrder = input.Attributes, mediaID, imageURL, sortOrder
		if err := saveVariantParcel(txctx, tx, &variant, input.Parcel); err != nil {
			return err
		}
		if err := saveReturnClassRequest(txctx, tx, variant.ID, input.ReturnClassRequest); err != nil {
			return err
		}
		variant.HasCompareAt = input.CompareAtCents != nil
		if input.CompareAtCents != nil {
			variant.CompareAtCents = *input.CompareAtCents
		}
		if err := syncProductSummaryFromPrimaryVariant(txctx, tx, productID); err != nil {
			return err
		}
		if err := recordVariantChange(txctx, tx, actorID, variant, "catalog.product_variant_created", map[string]any{"source": variantSource(admin)}); err != nil {
			return err
		}
		return requestProductReindex(txctx, tx, productID, productStatus)
	})
	return variant, err
}

func (r *CommerceRepository) UpdateSellerProductVariant(ctx context.Context, ownerUserID, productID, variantID int64, input commerce.ProductVariantInput) (commerce.ProductVariant, error) {
	return r.updateProductVariant(ctx, ownerUserID, productID, variantID, input, false)
}

func (r *CommerceRepository) UpdateAdminProductVariant(ctx context.Context, actorID, productID, variantID int64, input commerce.ProductVariantInput) (commerce.ProductVariant, error) {
	return r.updateProductVariant(ctx, actorID, productID, variantID, input, true)
}

func (r *CommerceRepository) updateProductVariant(ctx context.Context, actorID, productID, variantID int64, input commerce.ProductVariantInput, admin bool) (commerce.ProductVariant, error) {
	var variant commerce.ProductVariant
	if input.Parcel != nil && !input.Parcel.Valid() {
		return variant, ports.ErrShippingInput
	}
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		var productStatus string
		var lockErr error
		if admin {
			if err := requireCompanyCatalogActor(txctx, tx, actorID); err != nil {
				return err
			}
			productStatus, lockErr = lockAdminVariantProduct(txctx, tx, productID)
		} else {
			productStatus, lockErr = lockSellerVariantProduct(txctx, tx, actorID, productID)
		}
		if lockErr != nil {
			return lockErr
		}
		mediaID, imageURL, err := resolveVariantMedia(txctx, tx, productID, input.MediaID)
		if err != nil {
			return err
		}
		attrsJSON := marshalVariantAttributes(input.Attributes)
		variant = commerce.ProductVariant{ID: variantID, ProductID: productID, Name: input.Name, SKU: input.SKU, CostPriceCents: input.CostPriceCents, Attributes: input.Attributes, MediaID: mediaID, ImageURL: imageURL, Status: "active"}
		err = tx.QueryRow(txctx, `UPDATE product_variants SET name=$3,sku=$4,price_cents=$5,
			compare_at_cents=$6,cost_price_cents=$7,attributes=$8,media_id=$9,sort_order=COALESCE($10,sort_order),status='active',updated_at=now()
			WHERE id=$1 AND product_id=$2 AND status IN ('active','pending_review')
			RETURNING price_cents,COALESCE(compare_at_cents,0),compare_at_cents IS NOT NULL,sort_order`,
			variantID, productID, input.Name, input.SKU, input.PriceCents, input.CompareAtCents, input.CostPriceCents, attrsJSON, mediaID, input.SortOrder).
			Scan(&variant.PriceCents, &variant.CompareAtCents, &variant.HasCompareAt, &variant.SortOrder)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrInvalidState
		}
		if err != nil {
			return mapCommerceError(err)
		}
		if err := supersedeListingEdit(txctx, tx, productID, variantID, false); err != nil {
			return err
		}
		if err := saveVariantParcel(txctx, tx, &variant, input.Parcel); err != nil {
			return err
		}
		if err := saveReturnClassRequest(txctx, tx, variant.ID, input.ReturnClassRequest); err != nil {
			return err
		}
		if err := syncProductSummaryFromPrimaryVariant(txctx, tx, productID); err != nil {
			return err
		}
		if err := tx.QueryRow(txctx, `SELECT available_quantity,reserved_quantity FROM inventory_stock WHERE variant_id=$1 FOR UPDATE`, variantID).Scan(&variant.Available, &variant.Reserved); err != nil {
			return err
		}
		if err := recordVariantChange(txctx, tx, actorID, variant, "catalog.product_variant_updated", map[string]any{"source": variantSource(admin)}); err != nil {
			return err
		}
		return requestProductReindex(txctx, tx, productID, productStatus)
	})
	return variant, err
}

func saveVariantParcel(ctx context.Context, tx pgx.Tx, variant *commerce.ProductVariant, parcel *commerce.ParcelDimensions) error {
	const dimensions = `shipping_weight_g,shipping_length_cm,shipping_width_cm,shipping_height_cm`
	var row pgx.Row
	if parcel != nil {
		row = tx.QueryRow(ctx, `UPDATE product_variants SET shipping_weight_g=$2,shipping_length_cm=$3,shipping_width_cm=$4,shipping_height_cm=$5 WHERE id=$1 RETURNING `+dimensions, variant.ID, parcel.WeightGrams, parcel.LengthCM, parcel.WidthCM, parcel.HeightCM)
	} else {
		row = tx.QueryRow(ctx, `SELECT `+dimensions+` FROM product_variants WHERE id=$1`, variant.ID)
	}
	return row.Scan(&variant.Parcel.WeightGrams, &variant.Parcel.LengthCM, &variant.Parcel.WidthCM, &variant.Parcel.HeightCM)
}

func saveReturnClassRequest(ctx context.Context, tx pgx.Tx, variant int64, class string) error {
	if class == "" {
		return nil
	}
	if class != "unclassified" && class != "textile_craft" && class != "fragile_art" {
		return ports.ErrInvalidState
	}
	_, err := tx.Exec(ctx, `UPDATE product_variants SET return_class_request=$2 WHERE id=$1`, variant, class)
	return err
}

func (r *CommerceRepository) ArchiveSellerProductVariant(ctx context.Context, ownerUserID, productID, variantID int64, reason string) error {
	return r.archiveProductVariant(ctx, ownerUserID, productID, variantID, reason, false)
}

func (r *CommerceRepository) ArchiveAdminProductVariant(ctx context.Context, actorID, productID, variantID int64, reason string) error {
	return r.archiveProductVariant(ctx, actorID, productID, variantID, reason, true)
}

func (r *CommerceRepository) archiveProductVariant(ctx context.Context, actorID, productID, variantID int64, reason string, admin bool) error {
	return WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		var productStatus string
		var lockErr error
		if admin {
			if err := requireCompanyCatalogActor(txctx, tx, actorID); err != nil {
				return err
			}
			productStatus, lockErr = lockAdminVariantProduct(txctx, tx, productID)
		} else {
			productStatus, lockErr = lockSellerVariantProduct(txctx, tx, actorID, productID)
		}
		if lockErr != nil {
			return lockErr
		}
		var status string
		var reserved int
		err := tx.QueryRow(txctx, `SELECT pv.status,i.reserved_quantity FROM product_variants pv JOIN inventory_stock i ON i.variant_id=pv.id
			WHERE pv.id=$1 AND pv.product_id=$2 FOR UPDATE OF pv,i`, variantID, productID).Scan(&status, &reserved)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "active" && status != "pending_review" {
			return ports.ErrInvalidState
		}
		if reserved > 0 {
			return ports.ErrVariantReservedStock
		}
		if status == "active" {
			var activeCount int
			if err := tx.QueryRow(txctx, `SELECT count(*) FROM product_variants WHERE product_id=$1 AND status='active'`, productID).Scan(&activeCount); err != nil {
				return err
			}
			if activeCount <= 1 {
				return ports.ErrFinalActiveVariant
			}
		}
		if _, err := tx.Exec(txctx, `UPDATE product_variants SET status='archived',updated_at=NOW() WHERE id=$1`, variantID); err != nil {
			return err
		}
		removed, err := tx.Exec(txctx, `DELETE FROM listing_price_changes WHERE product_id=$1 AND variant_id=$2`, productID, variantID)
		if err != nil {
			return err
		}
		if removed.RowsAffected() > 0 {
			_, err := tx.Exec(txctx, `UPDATE listing_change_reviews c SET revision=revision+1,updated_at=now(),
				status=CASE WHEN c.cover_proposed IS NOT NULL OR remaining.present THEN c.status ELSE 'changes_requested' END,
				review_note=CASE WHEN c.cover_proposed IS NOT NULL OR remaining.present THEN c.review_note ELSE 'The remaining proposed option or price was withdrawn.' END
				FROM (SELECT EXISTS(SELECT 1 FROM listing_price_changes WHERE product_id=$1)
					OR EXISTS(SELECT 1 FROM listing_media_changes WHERE product_id=$1) AS present) remaining
				WHERE c.product_id=$1`, productID)
			if err != nil {
				return err
			}
		}
		if err := syncProductSummaryFromPrimaryVariant(txctx, tx, productID); err != nil {
			return err
		}
		metadata := map[string]any{"source": variantSource(admin), "reason": reason}
		if err := recordVariantChange(txctx, tx, actorID, commerce.ProductVariant{ID: variantID, ProductID: productID, Status: "archived"}, "catalog.product_variant_archived", metadata); err != nil {
			return err
		}
		return requestProductReindex(txctx, tx, productID, productStatus)
	})
}

func (r *CommerceRepository) RestoreSellerProductVariant(ctx context.Context, ownerUserID, productID, variantID int64, reason string) error {
	return r.restoreProductVariant(ctx, ownerUserID, productID, variantID, reason, false)
}

func (r *CommerceRepository) RestoreAdminProductVariant(ctx context.Context, actorID, productID, variantID int64, reason string) error {
	return r.restoreProductVariant(ctx, actorID, productID, variantID, reason, true)
}

func (r *CommerceRepository) restoreProductVariant(ctx context.Context, actorID, productID, variantID int64, reason string, admin bool) error {
	return WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		var productStatus string
		var lockErr error
		if admin {
			if err := requireCompanyCatalogActor(txctx, tx, actorID); err != nil {
				return err
			}
			productStatus, lockErr = lockAdminVariantProduct(txctx, tx, productID)
		} else {
			productStatus, lockErr = lockSellerVariantProduct(txctx, tx, actorID, productID)
		}
		if lockErr != nil {
			return lockErr
		}
		var status string
		err := tx.QueryRow(txctx, `SELECT status FROM product_variants WHERE id=$1 AND product_id=$2 FOR UPDATE`, variantID, productID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "archived" {
			return ports.ErrInvalidState
		}
		if _, err := tx.Exec(txctx, `UPDATE product_variants SET status='active',updated_at=NOW() WHERE id=$1`, variantID); err != nil {
			return err
		}
		if err := syncProductSummaryFromPrimaryVariant(txctx, tx, productID); err != nil {
			return err
		}
		metadata := map[string]any{"source": variantSource(admin), "reason": reason}
		if err := recordVariantChange(txctx, tx, actorID, commerce.ProductVariant{ID: variantID, ProductID: productID, Status: "active"}, "catalog.product_variant_restored", metadata); err != nil {
			return err
		}
		return requestProductReindex(txctx, tx, productID, productStatus)
	})
}

func lockSellerVariantProduct(ctx context.Context, tx pgx.Tx, userID, productID int64) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT p.status FROM products p JOIN sellers s ON s.id=p.seller_id
		JOIN users u ON u.id=$2 AND u.status='active'
		WHERE p.id=$1 AND s.status='active' AND ((s.owner_user_id=$2) )
		FOR UPDATE OF p`, productID, userID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ports.ErrForbidden
	}
	if err != nil {
		return "", err
	}
	if status == "archived" {
		return "", ports.ErrInvalidState
	}
	return status, nil
}

func lockAdminVariantProduct(ctx context.Context, tx pgx.Tx, productID int64) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM products WHERE id=$1 FOR UPDATE`, productID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ports.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if status == "archived" {
		return "", ports.ErrInvalidState
	}
	return status, nil
}

func resolveVariantMedia(ctx context.Context, tx pgx.Tx, productID int64, mediaID *int64) (*int64, string, error) {
	if mediaID == nil || *mediaID <= 0 {
		return nil, "", nil
	}
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM product_media WHERE id=$1 AND product_id=$2 AND status='ready' AND content_type LIKE 'image/%'`, *mediaID, productID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ports.ErrInvalidState
	}
	if err != nil {
		return nil, "", err
	}
	return &id, fmt.Sprintf("/media/products/%d", id), nil
}

func syncProductSummaryFromPrimaryVariant(ctx context.Context, tx pgx.Tx, productID int64) error {
	_, err := tx.Exec(ctx, `UPDATE products p SET price_cents=v.price_cents,compare_at_cents=v.compare_at_cents,updated_at=now()
		FROM (SELECT price_cents,compare_at_cents FROM product_variants
			WHERE product_id=$1 AND status='active' ORDER BY sort_order ASC,id ASC LIMIT 1) v
		WHERE p.id=$1`, productID)
	return err
}

func marshalVariantAttributes(attrs map[string]string) []byte {
	if len(attrs) == 0 {
		return []byte("{}")
	}
	raw, err := json.Marshal(attrs)
	if err != nil {
		return []byte("{}")
	}
	return raw
}

func unmarshalVariantAttributes(raw []byte) map[string]string {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == "null" {
		return nil
	}
	var attrs map[string]string
	if err := json.Unmarshal(raw, &attrs); err != nil || len(attrs) == 0 {
		return nil
	}
	return attrs
}

func variantSource(admin bool) string {
	if admin {
		return "super_admin"
	}
	return "seller"
}

func recordVariantChange(ctx context.Context, tx pgx.Tx, actorID int64, variant commerce.ProductVariant, action string, metadata map[string]any) error {
	encoded, _ := json.Marshal(metadata)
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata)
		VALUES($1,$2,'product_variant',$3,$4,$5)`, fmt.Sprint(actorID), action, fmt.Sprint(variant.ID), ports.RequestID(ctx), encoded); err != nil {
		return err
	}
	return nil
}

func requestProductReindex(ctx context.Context, tx pgx.Tx, productID int64, status string) error {
	payload, _ := json.Marshal(map[string]any{"product_id": productID, "status": status})
	_, err := tx.Exec(ctx, `INSERT INTO outbox_events(event_type,aggregate_type,aggregate_id,payload)
		VALUES('ProductIndexRequested','Product',$1,$2)`, fmt.Sprint(productID), payload)
	return err
}
