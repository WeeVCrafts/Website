package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

type internationalActor struct {
	role   string
	seller int64
}

func (r *CommerceRepository) internationalActor(ctx context.Context, actorID int64) (internationalActor, error) {
	var actor internationalActor
	err := r.pool.QueryRow(ctx, `SELECT COALESCE((SELECT role_slug FROM user_roles WHERE user_id=$1 ORDER BY CASE role_slug WHEN 'super_admin' THEN 0 WHEN 'admin' THEN 1 WHEN 'seller' THEN 2 ELSE 3 END LIMIT 1),''),COALESCE((SELECT id FROM sellers WHERE owner_user_id=$1 AND status='active' LIMIT 1),0)`, actorID).Scan(&actor.role, &actor.seller)
	if err != nil {
		return actor, err
	}
	if actor.role == "" {
		return actor, ports.ErrForbidden
	}
	return actor, nil
}

func (r *CommerceRepository) ListInternationalListings(ctx context.Context, actorID int64, status string) ([]domaincommerce.InternationalListing, error) {
	return r.ListInternationalListingsForProduct(ctx, actorID, status, 0)
}
func (r *CommerceRepository) ListInternationalListingsForProduct(ctx context.Context, actorID int64, status string, productID int64) ([]domaincommerce.InternationalListing, error) {
	actor, err := r.internationalActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	status = strings.TrimSpace(strings.ToLower(status))
	if status != "" && status != "draft" && status != "pending_review" && status != "approved" && status != "rejected" && status != "archived" {
		return nil, ports.ErrInvalidState
	}
	query := `SELECT ipl.product_id,p.name,s.display_name,ipl.country_code,ipl.status,ipl.export_purchase_price_cents,ipl.export_currency,ipl.retail_price_minor,ipl.retail_currency,ipl.hs_code,ipl.origin_country,ipl.materials,ipl.customs_description,ipl.dimensions::text,ipl.restricted_item,ipl.restriction_reason,ipl.delivery_promise_days,ipl.rejection_reason,ipl.recommended_retail_price_minor,ipl.recommendation_components::text,ipl.recommendation_updated_at,ipl.updated_at FROM international_product_listings ipl JOIN products p ON p.id=ipl.product_id JOIN sellers s ON s.id=p.seller_id WHERE ($1 IN ('admin','super_admin') OR ($1='seller' AND s.id=$2)) AND ($3='' OR ipl.status=$3) AND ($4::bigint=0 OR ipl.product_id=$4) AND ipl.country_code='US' ORDER BY ipl.updated_at DESC,ipl.product_id LIMIT 500`
	rows, err := r.pool.Query(ctx, query, actor.role, actor.seller, status, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	listings := make([]domaincommerce.InternationalListing, 0)
	for rows.Next() {
		var listing domaincommerce.InternationalListing
		var dimensions, components string
		var recommendationUpdatedAt *time.Time
		if err := rows.Scan(&listing.ProductID, &listing.ProductName, &listing.SellerName, &listing.CountryCode, &listing.Status, &listing.ExportPurchaseMinor, &listing.ExportCurrency, &listing.RetailPriceMinor, &listing.RetailCurrency, &listing.HSCode, &listing.OriginCountry, &listing.Materials, &listing.CustomsDescription, &dimensions, &listing.RestrictedItem, &listing.RestrictionReason, &listing.DeliveryPromiseDays, &listing.RejectionReason, &listing.RecommendedRetailPriceMinor, &components, &recommendationUpdatedAt, &listing.UpdatedAt); err != nil {
			return nil, err
		}
		if recommendationUpdatedAt != nil {
			listing.RecommendationUpdatedAt = *recommendationUpdatedAt
		}
		if dimensions != "" {
			if err := json.Unmarshal([]byte(dimensions), &listing.Dimensions); err != nil {
				return nil, fmt.Errorf("decode international dimensions: %w", err)
			}
		}
		if components != "" {
			if err := json.Unmarshal([]byte(components), &listing.RecommendationComponents); err != nil {
				return nil, fmt.Errorf("decode international price recommendation: %w", err)
			}
		}
		listings = append(listings, listing)
	}
	return listings, rows.Err()
}

func (r *CommerceRepository) RecommendInternationalRetailPrice(ctx context.Context, actorID, productID int64, request domaincommerce.RetailPriceRecommendationRequest) (domaincommerce.InternationalListing, error) {
	actor, err := r.internationalActor(ctx, actorID)
	if err != nil {
		return domaincommerce.InternationalListing{}, err
	}
	if err := request.Validate(); err != nil || productID <= 0 {
		return domaincommerce.InternationalListing{}, ports.ErrInvalidState
	}
	if actor.role != string(domainidentity.RoleSeller) && actor.role != string(domainidentity.RoleAdmin) && actor.role != string(domainidentity.RoleSuperAdmin) {
		return domaincommerce.InternationalListing{}, ports.ErrForbidden
	}
	var listing domaincommerce.InternationalListing
	var settings domaincommerce.InternationalCommerceSettings
	err = WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		var sellerID int64
		var components, dimensions string
		var recommendationUpdatedAt *time.Time
		if err := tx.QueryRow(txCtx, `SELECT ipl.product_id,p.name,s.display_name,ipl.country_code,ipl.status,ipl.export_purchase_price_cents,ipl.export_currency,ipl.retail_price_minor,ipl.retail_currency,ipl.hs_code,ipl.origin_country,ipl.materials,ipl.customs_description,ipl.dimensions::text,ipl.restricted_item,ipl.restriction_reason,ipl.delivery_promise_days,ipl.rejection_reason,ipl.recommended_retail_price_minor,ipl.recommendation_components::text,ipl.recommendation_updated_at,s.id FROM international_product_listings ipl JOIN products p ON p.id=ipl.product_id JOIN sellers s ON s.id=p.seller_id WHERE ipl.product_id=$1 AND ipl.country_code='US' FOR UPDATE`, productID).Scan(&listing.ProductID, &listing.ProductName, &listing.SellerName, &listing.CountryCode, &listing.Status, &listing.ExportPurchaseMinor, &listing.ExportCurrency, &listing.RetailPriceMinor, &listing.RetailCurrency, &listing.HSCode, &listing.OriginCountry, &listing.Materials, &listing.CustomsDescription, &dimensions, &listing.RestrictedItem, &listing.RestrictionReason, &listing.DeliveryPromiseDays, &listing.RejectionReason, &listing.RecommendedRetailPriceMinor, &components, &recommendationUpdatedAt, &sellerID); err != nil {
			return err
		}
		if recommendationUpdatedAt != nil {
			listing.RecommendationUpdatedAt = *recommendationUpdatedAt
		}
		if dimensions != "" {
			_ = json.Unmarshal([]byte(dimensions), &listing.Dimensions)
		}
		if actor.role == string(domainidentity.RoleSeller) && sellerID != actor.seller {
			return ports.ErrForbidden
		}
		if components != "" {
			_ = json.Unmarshal([]byte(components), &listing.RecommendationComponents)
		}
		if err := tx.QueryRow(txCtx, `SELECT us_enabled,emergency_disabled,payment_provider,fx_source,fx_rate_micros,ddp_currency,ddp_provider,ddp_guaranteed,seller_settlement_currency,duty_minor,tax_minor,brokerage_minor,COALESCE(updated_by,0),updated_at FROM international_commerce_settings WHERE singleton`).Scan(&settings.USEnabled, &settings.EmergencyDisabled, &settings.PaymentProvider, &settings.FXSource, &settings.FXRateMicros, &settings.DDPCurrency, &settings.DDPProvider, &settings.DDPGuaranteed, &settings.SellerSettlementCurrency, &settings.DutyMinor, &settings.TaxMinor, &settings.BrokerageMinor, &settings.UpdatedBy, &settings.UpdatedAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				settings = domaincommerce.DefaultInternationalCommerceSettings()
			} else {
				return err
			}
		}
		if err := settings.Validate(); err != nil {
			return ports.ErrInvalidState
		}
		recommended, err := domaincommerce.RecommendRetailPrice(domaincommerce.RetailPriceInputs{
			ExportPurchaseMinor: listing.ExportPurchaseMinor, ExportCurrency: listing.ExportCurrency,
			FXRate: domaincommerce.ExchangeRate{Numerator: 1_000_000, Denominator: settings.FXRateMicros}, RetailCurrency: listing.RetailCurrency,
			PaymentFeeBPS: request.PaymentFeeBPS, ShippingMinor: request.ShippingMinor, DutyMinor: settings.DutyMinor,
			TaxMinor: settings.TaxMinor, BrokerageMinor: settings.BrokerageMinor, FulfillmentMinor: request.FulfillmentMinor, RiskReserveMinor: request.RiskReserveMinor,
		})
		if err != nil {
			return ports.ErrInvalidState
		}
		componentsMap := map[string]int64{"export_purchase_minor": listing.ExportPurchaseMinor, "shipping_minor": request.ShippingMinor, "duty_minor": settings.DutyMinor, "tax_minor": settings.TaxMinor, "brokerage_minor": settings.BrokerageMinor, "fulfillment_minor": request.FulfillmentMinor, "risk_reserve_minor": request.RiskReserveMinor, "payment_fee_bps": request.PaymentFeeBPS, "fx_rate_micros": settings.FXRateMicros, "recommended_retail_price_minor": recommended}
		encoded, _ := json.Marshal(componentsMap)
		if _, err := tx.Exec(txCtx, `UPDATE international_product_listings SET recommended_retail_price_minor=$1,recommendation_components=$2,recommendation_updated_at=NOW(),recommendation_updated_by=$3,updated_at=NOW() WHERE product_id=$4 AND country_code='US'`, recommended, encoded, actorID, productID); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]any{"product_id": productID, "recommended_retail_price_minor": recommended, "components": componentsMap})
		_, err = tx.Exec(txCtx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'international_price.recommended','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(productID), ports.RequestID(txCtx), metadata)
		listing.RecommendedRetailPriceMinor = recommended
		listing.RecommendationComponents = componentsMap
		return err
	})
	return listing, err
}

func (r *CommerceRepository) SaveInternationalListing(ctx context.Context, actorID, productID int64, input domaincommerce.InternationalListingInput) (domaincommerce.InternationalListing, error) {
	actor, err := r.internationalActor(ctx, actorID)
	if err != nil {
		return domaincommerce.InternationalListing{}, err
	}
	input.ExportCurrency = strings.ToUpper(strings.TrimSpace(input.ExportCurrency))
	input.RetailCurrency = strings.ToUpper(strings.TrimSpace(input.RetailCurrency))
	input.OriginCountry = strings.ToUpper(strings.TrimSpace(input.OriginCountry))
	if productID <= 0 || domaincommerce.ValidateInternationalListingInput(input) != nil {
		return domaincommerce.InternationalListing{}, ports.ErrInvalidState
	}
	if actor.role != string(domainidentity.RoleAdmin) && actor.role != string(domainidentity.RoleSuperAdmin) && actor.role != string(domainidentity.RoleSeller) {
		return domaincommerce.InternationalListing{}, ports.ErrForbidden
	}
	dimensions, err := json.Marshal(input.Dimensions)
	if err != nil {
		return domaincommerce.InternationalListing{}, ports.ErrInvalidState
	}
	var listing domaincommerce.InternationalListing
	err = WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		var ownerSeller int64
		if err := tx.QueryRow(txCtx, `SELECT seller_id FROM products WHERE id=$1 AND status='approved' FOR UPDATE`, productID).Scan(&ownerSeller); errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrInvalidState
		} else if err != nil {
			return err
		}
		if actor.role == string(domainidentity.RoleSeller) && ownerSeller != actor.seller {
			return ports.ErrForbidden
		}
		var dimensionsText string
		if err := tx.QueryRow(txCtx, `INSERT INTO international_product_listings(product_id,country_code,status,export_purchase_price_cents,export_currency,retail_price_minor,retail_currency,hs_code,origin_country,materials,customs_description,dimensions,restricted_item,restriction_reason,delivery_promise_days) VALUES($1,'US','pending_review',$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT(product_id,country_code) DO UPDATE SET status='pending_review',export_purchase_price_cents=EXCLUDED.export_purchase_price_cents,export_currency=EXCLUDED.export_currency,retail_price_minor=EXCLUDED.retail_price_minor,retail_currency=EXCLUDED.retail_currency,hs_code=EXCLUDED.hs_code,origin_country=EXCLUDED.origin_country,materials=EXCLUDED.materials,customs_description=EXCLUDED.customs_description,dimensions=EXCLUDED.dimensions,restricted_item=EXCLUDED.restricted_item,restriction_reason=EXCLUDED.restriction_reason,delivery_promise_days=EXCLUDED.delivery_promise_days,approved_by=NULL,approved_at=NULL,rejection_reason='',recommended_retail_price_minor=0,recommendation_components='{}',recommendation_updated_at=NULL,updated_at=NOW() RETURNING product_id,country_code,status,export_purchase_price_cents,export_currency,retail_price_minor,retail_currency,hs_code,origin_country,materials,customs_description,dimensions::text,restricted_item,restriction_reason,delivery_promise_days,rejection_reason`, productID, input.ExportPurchaseMinor, input.ExportCurrency, input.RetailPriceMinor, input.RetailCurrency, input.HSCode, input.OriginCountry, input.Materials, input.CustomsDescription, dimensions, input.RestrictedItem, input.RestrictionReason, input.DeliveryPromiseDays).Scan(&listing.ProductID, &listing.CountryCode, &listing.Status, &listing.ExportPurchaseMinor, &listing.ExportCurrency, &listing.RetailPriceMinor, &listing.RetailCurrency, &listing.HSCode, &listing.OriginCountry, &listing.Materials, &listing.CustomsDescription, &dimensionsText, &listing.RestrictedItem, &listing.RestrictionReason, &listing.DeliveryPromiseDays, &listing.RejectionReason); err != nil {
			return err
		}
		if dimensionsText != "" {
			if err := json.Unmarshal([]byte(dimensionsText), &listing.Dimensions); err != nil {
				return err
			}
		}
		metadata, _ := json.Marshal(map[string]any{"country": "US", "status": listing.Status})
		_, err := tx.Exec(txCtx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'international_listing.saved','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(productID), ports.RequestID(txCtx), metadata)
		return err
	})
	return listing, err
}

func (r *CommerceRepository) ReviewInternationalListing(ctx context.Context, actorID, productID int64, status, reason string) error {
	return r.ReviewInternationalPrice(ctx, actorID, productID, status, reason, 0, time.Time{})
}

// ReviewInternationalPrice atomically approves the displayed version and USD
// price. The seller-approved INR purchase price is never updated here.
func (r *CommerceRepository) ReviewInternationalPrice(ctx context.Context, actorID, productID int64, status, reason string, retail int64, version time.Time) error {
	if err := r.requireSuperAdmin(ctx, actorID); err != nil {
		return err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "approved" && status != "rejected" {
		return ports.ErrInvalidState
	}
	return WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		var versionArg any
		if !version.IsZero() {
			versionArg = version
		}
		result, err := tx.Exec(txCtx, `UPDATE international_product_listings SET retail_price_minor=CASE WHEN $1='approved' AND $5::bigint>0 THEN $5 ELSE retail_price_minor END,status=$1,approved_by=CASE WHEN $1='approved' THEN $2::bigint ELSE NULL END,approved_at=CASE WHEN $1='approved' THEN NOW() ELSE NULL END,rejection_reason=CASE WHEN $1='rejected' THEN $3::text ELSE '' END,updated_at=NOW() WHERE product_id=$4::bigint AND country_code='US' AND ($6::timestamptz IS NULL OR updated_at=$6) AND ($1='rejected' OR EXISTS(SELECT 1 FROM products p JOIN sellers s ON s.id=p.seller_id WHERE p.id=$4 AND p.status='approved' AND s.status='active'))`, status, actorID, strings.TrimSpace(reason), productID, retail, versionArg)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return domaincommerce.ErrInternationalListingUnavailable
		}
		metadata, _ := json.Marshal(map[string]any{"status": status, "reason": reason, "submitted_usd_minor": retail})
		_, err = tx.Exec(txCtx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'international_listing.reviewed','product',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(productID), ports.RequestID(txCtx), metadata)
		return err
	})
}

func (r *CommerceRepository) VerifyInternationalHandover(ctx context.Context, actorID int64, orderNumber string, sellerID int64, reason string) error {
	if err := r.requireMarketplaceAdmin(ctx, actorID); err != nil {
		return err
	}
	return WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		result, err := tx.Exec(txCtx, `UPDATE international_seller_fulfillments f SET status='handover_verified',handover_verified_at=NOW(),handover_verified_by=$1,payout_status='eligible',updated_at=NOW() FROM orders o WHERE o.id=f.order_id AND o.order_number=$2 AND f.seller_id=$3 AND f.status='awaiting_seller_handover'`, actorID, strings.TrimSpace(orderNumber), sellerID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ports.ErrInvalidState
		}
		metadata, _ := json.Marshal(map[string]any{"seller_id": sellerID, "reason": reason, "payout_status": "eligible"})
		_, err = tx.Exec(txCtx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) SELECT $1,'international_handover.verified','order',o.id,$3,$4 FROM orders o WHERE o.order_number=$2`, fmt.Sprint(actorID), strings.TrimSpace(orderNumber), ports.RequestID(txCtx), metadata)
		return err
	})
}

func (r *CommerceRepository) UpdateInternationalFulfillment(ctx context.Context, actorID int64, update domaincommerce.InternationalFulfillmentUpdate) error {
	if err := r.requireMarketplaceAdmin(ctx, actorID); err != nil {
		return err
	}
	if err := update.Validate(); err != nil {
		return ports.ErrInvalidState
	}
	target := domaincommerce.InternationalFulfillmentStatus(strings.ToLower(strings.TrimSpace(update.Status)))
	return WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		var fulfillmentID int64
		var current string
		if err := tx.QueryRow(txCtx, `SELECT f.id,f.status FROM international_seller_fulfillments f JOIN orders o ON o.id=f.order_id WHERE o.order_number=$1 AND f.seller_id=$2 FOR UPDATE`, strings.TrimSpace(update.OrderNumber), update.SellerID).Scan(&fulfillmentID, &current); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrInvalidState
			}
			return err
		}
		if err := domaincommerce.ValidateFulfillmentTransition(current, string(target)); err != nil {
			return err
		}
		if _, err := tx.Exec(txCtx, `UPDATE international_seller_fulfillments SET status=$1,carrier=CASE WHEN $2<>'' THEN $2 ELSE carrier END,tracking_number=CASE WHEN $3<>'' THEN $3 ELSE tracking_number END,exception_reason=CASE WHEN $4<>'' THEN $4 ELSE exception_reason END,updated_at=NOW() WHERE id=$5`, string(target), strings.TrimSpace(update.Carrier), strings.TrimSpace(update.TrackingNumber), strings.TrimSpace(update.ExceptionReason), fulfillmentID); err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]any{"order_number": update.OrderNumber, "seller_id": update.SellerID, "from": current, "to": target, "carrier": update.Carrier, "tracking_number": update.TrackingNumber, "exception_reason": update.ExceptionReason})
		_, err := tx.Exec(txCtx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'international_fulfillment.updated','international_seller_fulfillment',$2,$3,$4)`, fmt.Sprint(actorID), fmt.Sprint(fulfillmentID), ports.RequestID(txCtx), metadata)
		return err
	})
}

func (r *CommerceRepository) GetInternationalCommerceSettings(ctx context.Context) (domaincommerce.InternationalCommerceSettings, error) {
	var settings domaincommerce.InternationalCommerceSettings
	err := r.pool.QueryRow(ctx, `SELECT us_enabled,emergency_disabled,payment_provider,fx_source,fx_rate_micros,ddp_currency,ddp_provider,ddp_guaranteed,seller_settlement_currency,duty_minor,tax_minor,brokerage_minor,COALESCE(updated_by,0),updated_at FROM international_commerce_settings WHERE singleton`).Scan(
		&settings.USEnabled, &settings.EmergencyDisabled, &settings.PaymentProvider, &settings.FXSource, &settings.FXRateMicros, &settings.DDPCurrency, &settings.DDPProvider, &settings.DDPGuaranteed, &settings.SellerSettlementCurrency,
		&settings.DutyMinor, &settings.TaxMinor, &settings.BrokerageMinor, &settings.UpdatedBy, &settings.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domaincommerce.DefaultInternationalCommerceSettings(), nil
	}
	return settings, err
}

func (r *CommerceRepository) SaveInternationalCommerceSettings(ctx context.Context, actorID int64, settings domaincommerce.InternationalCommerceSettings) error {
	if err := r.requireSuperAdmin(ctx, actorID); err != nil {
		return err
	}
	settings.PaymentProvider = strings.ToLower(strings.TrimSpace(settings.PaymentProvider))
	settings.FXSource = strings.TrimSpace(settings.FXSource)
	settings.DDPCurrency = strings.ToUpper(strings.TrimSpace(settings.DDPCurrency))
	settings.DDPProvider = strings.ToLower(strings.TrimSpace(settings.DDPProvider))
	settings.SellerSettlementCurrency = strings.ToUpper(strings.TrimSpace(settings.SellerSettlementCurrency))
	if err := settings.Validate(); err != nil {
		return ports.ErrInvalidState
	}
	return WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(txCtx, `INSERT INTO international_commerce_settings(singleton,us_enabled,emergency_disabled,payment_provider,fx_source,fx_rate_micros,ddp_currency,ddp_provider,ddp_guaranteed,seller_settlement_currency,duty_minor,tax_minor,brokerage_minor,updated_by,updated_at) VALUES(TRUE,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NOW()) ON CONFLICT(singleton) DO UPDATE SET us_enabled=EXCLUDED.us_enabled,emergency_disabled=EXCLUDED.emergency_disabled,payment_provider=EXCLUDED.payment_provider,fx_source=EXCLUDED.fx_source,fx_rate_micros=EXCLUDED.fx_rate_micros,ddp_currency=EXCLUDED.ddp_currency,ddp_provider=EXCLUDED.ddp_provider,ddp_guaranteed=EXCLUDED.ddp_guaranteed,seller_settlement_currency=EXCLUDED.seller_settlement_currency,duty_minor=EXCLUDED.duty_minor,tax_minor=EXCLUDED.tax_minor,brokerage_minor=EXCLUDED.brokerage_minor,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, settings.USEnabled, settings.EmergencyDisabled, settings.PaymentProvider, settings.FXSource, settings.FXRateMicros, settings.DDPCurrency, settings.DDPProvider, settings.DDPGuaranteed, settings.SellerSettlementCurrency, settings.DutyMinor, settings.TaxMinor, settings.BrokerageMinor, actorID)
		if err != nil {
			return err
		}
		metadata, _ := json.Marshal(map[string]any{"us_enabled": settings.USEnabled, "emergency_disabled": settings.EmergencyDisabled, "payment_provider": settings.PaymentProvider, "fx_source": settings.FXSource, "fx_rate_micros": settings.FXRateMicros, "ddp_currency": settings.DDPCurrency, "ddp_provider": settings.DDPProvider, "ddp_guaranteed": settings.DDPGuaranteed, "seller_settlement_currency": settings.SellerSettlementCurrency, "duty_minor": settings.DutyMinor, "tax_minor": settings.TaxMinor, "brokerage_minor": settings.BrokerageMinor})
		_, err = tx.Exec(txCtx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'international_settings.updated','international_commerce_settings','1',$2,$3)`, fmt.Sprint(actorID), ports.RequestID(txCtx), metadata)
		return err
	})
}

func (r *CommerceRepository) requireSuperAdmin(ctx context.Context, actorID int64) error {
	var allowed bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id WHERE u.id=$1 AND u.status='active' AND ur.role_slug='super_admin')`, actorID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return ports.ErrForbidden
	}
	return nil
}
