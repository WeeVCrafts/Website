package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

type MediaRepository struct {
	pool                      *pgxpool.Pool
	preferredDerivativePrefix string
}

func NewMediaRepository(pool *pgxpool.Pool) *MediaRepository { return &MediaRepository{pool: pool} }

// WithWebPPreferred causes background derivative scans to upgrade older v1 JPEG
// derivatives once when WebP encoding is available in the container runtime.
func (r *MediaRepository) WithWebPPreferred(enabled bool) *MediaRepository {
	if !enabled {
		return r
	}
	copyRepo := *r
	copyRepo.preferredDerivativePrefix = "products/derived/v2/%"
	return &copyRepo
}

const mediaManageCondition = `((s.owner_user_id=$2 AND s.status='active' AND EXISTS(SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$2 AND u.status='active' AND ur.role_slug='seller')) OR EXISTS(SELECT 1 FROM user_roles ur JOIN users admin ON admin.id=ur.user_id AND admin.status='active' WHERE ur.user_id=$2 AND ur.role_slug IN ('admin','super_admin')))`

func (r *MediaRepository) PrepareUpload(ctx context.Context, sellerOwnerID, productID int64, objectKey, contentType string, byteSize int64) (int64, error) {
	var mediaID int64
	err := r.pool.QueryRow(ctx, `INSERT INTO product_media (product_id, seller_id, object_key, content_type, byte_size, sort_order, is_primary)
		SELECT p.id, s.id, $3, $4, $5,
		       COALESCE((SELECT MAX(pm2.sort_order) + 1 FROM product_media pm2 WHERE pm2.product_id = p.id AND pm2.status <> 'deleted'), 0),
		       ($4 LIKE 'image/%' AND NOT EXISTS (SELECT 1 FROM product_media pm3 WHERE pm3.product_id = p.id AND pm3.status = 'ready' AND pm3.is_primary AND pm3.content_type LIKE 'image/%'))
		FROM products p JOIN sellers s ON s.id=p.seller_id WHERE p.id=$1 AND `+mediaManageCondition+` RETURNING product_media.id`, productID, sellerOwnerID, objectKey, contentType, byteSize).Scan(&mediaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ports.ErrForbidden
	}
	return mediaID, err
}

const mediaRecordSelect = `
	SELECT pm.id, pm.product_id, pm.seller_id, pm.object_key, pm.content_type,
	       pm.byte_size, pm.visibility, pm.status, pm.public_url, COALESCE(pm.sort_order, 0), COALESCE(pm.is_primary, false), pm.created_at
	FROM product_media pm
`

func scanMediaRecord(row pgx.Row) (domaincommerce.MediaRecord, error) {
	var record domaincommerce.MediaRecord
	err := row.Scan(&record.ID, &record.ProductID, &record.SellerID, &record.ObjectKey, &record.ContentType, &record.ByteSize, &record.Visibility, &record.Status, &record.PublicPath, &record.SortOrder, &record.IsPrimary, &record.CreatedAt)
	return record, err
}

func (r *MediaRepository) GetOwnedMedia(ctx context.Context, sellerOwnerID, mediaID int64) (domaincommerce.MediaRecord, error) {
	record, err := scanMediaRecord(r.pool.QueryRow(ctx, mediaRecordSelect+`JOIN sellers s ON s.id=pm.seller_id WHERE pm.id=$1 AND `+mediaManageCondition+` AND pm.status <> 'deleted'`, mediaID, sellerOwnerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domaincommerce.MediaRecord{}, ports.ErrForbidden
	}
	return record, err
}

func (r *MediaRepository) FinalizeMedia(ctx context.Context, sellerOwnerID, mediaID int64, publicPath, contentType string, byteSize int64) (domaincommerce.MediaRecord, error) {
	var record domaincommerce.MediaRecord
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		productStatus, err := lockMediaListing(transactionContext, tx, sellerOwnerID, mediaID)
		if err != nil {
			return err
		}
		row := tx.QueryRow(transactionContext, mediaRecordSelect+`JOIN sellers s ON s.id=pm.seller_id WHERE pm.id=$1 AND `+mediaManageCondition+` FOR UPDATE OF pm`, mediaID, sellerOwnerID)
		current, err := scanMediaRecord(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		if err != nil {
			return err
		}
		if current.Status == "ready" {
			record = current
			return nil
		}
		if current.Status != "pending" || publicPath == "" || contentType == "" || byteSize <= 0 {
			return ports.ErrInvalidState
		}
		row = tx.QueryRow(transactionContext, `
			UPDATE product_media
			SET content_type = $1, byte_size = $2, status = 'ready', public_url = $3,
			    is_primary = CASE WHEN $1 LIKE 'image/%' AND NOT EXISTS (SELECT 1 FROM product_media other WHERE other.product_id = product_media.product_id AND other.id <> product_media.id AND other.status = 'ready' AND other.is_primary) THEN true ELSE is_primary END,
			    updated_at = NOW()
			WHERE id = $4
			RETURNING id, product_id, seller_id, object_key, content_type, byte_size, visibility, status, public_url, COALESCE(sort_order, 0), COALESCE(is_primary, false), created_at`, contentType, byteSize, publicPath, mediaID)
		record, err = scanMediaRecord(row)
		if err != nil {
			return err
		}
		if strings.HasPrefix(contentType, "image/") {
			if _, err := tx.Exec(transactionContext, `UPDATE products SET image_url=$1,updated_at=NOW() WHERE id=$2`, publicPath, record.ProductID); err != nil {
				return err
			}
			if err := supersedeListingEdit(transactionContext, tx, record.ProductID, 0, true); err != nil {
				return err
			}
		}
		if err := requestProductReindex(transactionContext, tx, record.ProductID, productStatus); err != nil {
			return err
		}
		_, err = tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata) VALUES ($1, 'catalog.media_finalized', 'product_media', $2, $3, jsonb_build_object('product_id', $4::bigint, 'content_type', $5::text, 'byte_size', $6::bigint))`, fmt.Sprint(sellerOwnerID), fmt.Sprint(mediaID), ports.RequestID(transactionContext), record.ProductID, contentType, byteSize)
		return err
	})
	return record, err
}

func lockMediaListing(ctx context.Context, tx pgx.Tx, actorID, mediaID int64) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT p.status FROM product_media pm JOIN products p ON p.id=pm.product_id JOIN sellers s ON s.id=pm.seller_id
		WHERE pm.id=$1 AND `+mediaManageCondition+` FOR UPDATE OF p`, mediaID, actorID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ports.ErrForbidden
	}
	return status, err
}

func (r *MediaRepository) GetPublicMedia(ctx context.Context, mediaID int64) (domaincommerce.MediaRecord, error) {
	record, err := scanMediaRecord(r.pool.QueryRow(ctx, mediaRecordSelect+`WHERE pm.id = $1 AND pm.status = 'ready' AND pm.visibility = 'public' AND EXISTS (SELECT 1 FROM products p JOIN sellers s ON s.id=p.seller_id WHERE p.id = pm.product_id AND p.status = 'approved' AND s.status='active')`, mediaID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domaincommerce.MediaRecord{}, ports.ErrNotFound
	}
	return record, err
}

func (r *MediaRepository) ClaimOwnedMedia(ctx context.Context, sellerOwnerID, mediaID int64) (domaincommerce.MediaRecord, error) {
	var record domaincommerce.MediaRecord
	err := WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := lockMediaListing(ctx, tx, sellerOwnerID, mediaID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `WITH removed AS (
			DELETE FROM listing_media_changes WHERE media_id=$1 RETURNING product_id
		)
		UPDATE listing_change_reviews c SET revision=revision+1,updated_at=now(),
			cover_base=CASE WHEN cover_proposed=pm.public_url THEN NULL ELSE cover_base END,
			cover_proposed=CASE WHEN cover_proposed=pm.public_url THEN NULL ELSE cover_proposed END,
			status=CASE WHEN (c.cover_proposed IS NULL OR c.cover_proposed=pm.public_url)
				AND NOT EXISTS(SELECT 1 FROM listing_media_changes m WHERE m.product_id=c.product_id AND m.media_id<>$1)
				AND NOT EXISTS(SELECT 1 FROM listing_price_changes p WHERE p.product_id=c.product_id)
				THEN 'approved' ELSE c.status END
		FROM removed r JOIN product_media pm ON pm.id=$1 WHERE c.product_id=r.product_id`, mediaID); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
		WITH candidate AS (
			SELECT pm.id
			FROM product_media pm
			JOIN sellers s ON s.id = pm.seller_id
			WHERE pm.id = $1 AND `+mediaManageCondition+` AND pm.status IN ('pending', 'ready')
			FOR UPDATE
		)
		UPDATE product_media pm
		SET status = 'deleting', updated_at = NOW()
		FROM candidate c
		WHERE pm.id = c.id
		RETURNING pm.id, pm.product_id, pm.seller_id, pm.object_key, pm.content_type,
		          pm.byte_size, pm.visibility, pm.status, pm.public_url, COALESCE(pm.sort_order, 0), COALESCE(pm.is_primary, false), pm.created_at`, mediaID, sellerOwnerID)
		var err error
		record, err = scanMediaRecord(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		return err
	})
	return record, err
}

func (r *MediaRepository) MarkMediaDeleted(ctx context.Context, mediaID int64) error {
	return WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		var productID int64
		var publicPath, contentType string
		if err := tx.QueryRow(transactionContext, `SELECT product_id,public_url,content_type FROM product_media WHERE id=$1 AND status IN ('pending','deleting') FOR UPDATE`, mediaID).Scan(&productID, &publicPath, &contentType); err != nil {
			return err
		}
		if _, err := tx.Exec(transactionContext, `UPDATE product_media SET status = 'deleted', public_url = '', updated_at = NOW() WHERE id = $1 AND status IN ('pending', 'deleting')`, mediaID); err != nil {
			return err
		}
		if strings.HasPrefix(contentType, "image/") && publicPath != "" {
			_, err := tx.Exec(transactionContext, `UPDATE products p SET image_url=COALESCE((SELECT other.public_url FROM product_media other WHERE other.product_id=p.id AND other.id<>$2 AND other.status='ready' AND other.visibility='public' AND other.content_type LIKE 'image/%' ORDER BY other.created_at DESC,other.id DESC LIMIT 1),''),updated_at=NOW() WHERE p.id=$1 AND p.image_url=$3`, productID, mediaID, publicPath)
			return err
		}
		return nil
	})
}

func (r *MediaRepository) RestoreMedia(ctx context.Context, mediaID int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE product_media SET status = CASE WHEN public_url <> '' THEN 'ready' ELSE 'pending' END, updated_at = NOW() WHERE id = $1 AND status = 'deleting'`, mediaID)
	return err
}

func (r *MediaRepository) ClaimExpiredMedia(ctx context.Context, olderThan time.Time, limit int) ([]domaincommerce.MediaRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := r.pool.Query(ctx, `
		WITH candidates AS (
			SELECT id FROM product_media
			WHERE status = 'pending' AND created_at < $1
			ORDER BY created_at, id
			FOR UPDATE SKIP LOCKED
			LIMIT $2
		)
		UPDATE product_media pm
		SET status = 'deleting', updated_at = NOW()
		FROM candidates c
		WHERE pm.id = c.id
		RETURNING pm.id, pm.product_id, pm.seller_id, pm.object_key, pm.content_type,
		          pm.byte_size, pm.visibility, pm.status, pm.public_url, COALESCE(pm.sort_order, 0), COALESCE(pm.is_primary, false), pm.created_at`, olderThan, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	media := make([]domaincommerce.MediaRecord, 0, limit)
	for rows.Next() {
		record, scanErr := scanMediaRecord(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		media = append(media, record)
	}
	return media, rows.Err()
}

func (r *MediaRepository) ListExpiredMedia(ctx context.Context, olderThan time.Time, limit int) ([]domaincommerce.MediaRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := r.pool.Query(ctx, mediaRecordSelect+`WHERE pm.status = 'pending' AND pm.created_at < $1 ORDER BY pm.created_at, pm.id LIMIT $2`, olderThan, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	media := make([]domaincommerce.MediaRecord, 0, limit)
	for rows.Next() {
		record, scanErr := scanMediaRecord(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		media = append(media, record)
	}
	return media, rows.Err()
}

func (r *MediaRepository) ReorderProductMedia(ctx context.Context, sellerOwnerID, productID int64, mediaIDs []int64) error {
	return WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		var owned bool
		if err := tx.QueryRow(txctx, `SELECT EXISTS (SELECT 1 FROM products p JOIN sellers s ON s.id=p.seller_id WHERE p.id=$1 AND `+mediaManageCondition+`)`, productID, sellerOwnerID).Scan(&owned); err != nil {
			return err
		}
		if !owned {
			return ports.ErrForbidden
		}
		for idx, mediaID := range mediaIDs {
			if _, err := tx.Exec(txctx, `UPDATE product_media SET sort_order=$1, updated_at=NOW() WHERE id=$2 AND product_id=$3 AND status <> 'deleted'`, idx, mediaID, productID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *MediaRepository) SetPrimaryProductMedia(ctx context.Context, sellerOwnerID, productID, mediaID int64) (domaincommerce.MediaRecord, error) {
	var record domaincommerce.MediaRecord
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		productStatus, err := lockMediaListing(txctx, tx, sellerOwnerID, mediaID)
		if err != nil {
			return err
		}
		record, err = scanMediaRecord(tx.QueryRow(txctx, mediaRecordSelect+`WHERE pm.id=$1 AND pm.product_id=$2
			AND pm.status='ready' AND pm.visibility='public' AND pm.content_type LIKE 'image/%' FOR UPDATE`, mediaID, productID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(txctx, `UPDATE product_media SET is_primary=(id=$1),
			sort_order=CASE WHEN id=$1 THEN 0 ELSE GREATEST(sort_order,1) END,updated_at=NOW()
			WHERE product_id=$2 AND status<>'deleted'`, mediaID, productID); err != nil {
			return err
		}
		if _, err := tx.Exec(txctx, `UPDATE products SET image_url=$1,updated_at=NOW() WHERE id=$2`, record.PublicPath, productID); err != nil {
			return err
		}
		if err := supersedeListingEdit(txctx, tx, productID, 0, true); err != nil {
			return err
		}
		if err := requestProductReindex(txctx, tx, productID, productStatus); err != nil {
			return err
		}
		record, err = scanMediaRecord(tx.QueryRow(txctx, mediaRecordSelect+`WHERE pm.id=$1`, mediaID))
		return err
	})
	return record, err
}
