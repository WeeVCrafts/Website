package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

// SellerStudioRepository provides Seller Studio queries and operational mutations
// backed directly by PostgreSQL without touching domain/application dependencies.
type SellerStudioRepository struct {
	pool *pgxpool.Pool
}

// NewSellerStudioRepository constructs a SellerStudioRepository backed by pool.
func NewSellerStudioRepository(pool *pgxpool.Pool) *SellerStudioRepository {
	return &SellerStudioRepository{pool: pool}
}

func (r *SellerStudioRepository) resolveOwnedSellerID(ctx context.Context, ownerUserID int64) (int64, error) {
	if ownerUserID <= 0 {
		return 0, ports.ErrForbidden
	}
	var sellerID int64
	err := r.pool.QueryRow(ctx, `SELECT id FROM sellers WHERE owner_user_id=$1`, ownerUserID).Scan(&sellerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ports.ErrSellerNotFound
	}
	return sellerID, err
}

// ListCategorySchemas returns all active categories with their dynamic craft types and attribute templates.
func (r *SellerStudioRepository) ListCategorySchemas(ctx context.Context) ([]domain.CategoryAttributeSchema, error) {
	return r.queryCategorySchemas(ctx, "")
}

// GetCategorySchemaBySlug returns the dynamic schema for one category slug.
func (r *SellerStudioRepository) GetCategorySchemaBySlug(ctx context.Context, slug string) (domain.CategoryAttributeSchema, error) {
	schemas, err := r.queryCategorySchemas(ctx, strings.TrimSpace(slug))
	if err != nil {
		return domain.CategoryAttributeSchema{}, err
	}
	if len(schemas) == 0 {
		return domain.CategoryAttributeSchema{}, ports.ErrNotFound
	}
	return schemas[0], nil
}

func (r *SellerStudioRepository) queryCategorySchemas(ctx context.Context, slug string) ([]domain.CategoryAttributeSchema, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.slug, c.name,
			COALESCE(
				(SELECT ARRAY(SELECT jsonb_array_elements_text(cas_pt.options_json))
				 FROM category_attribute_schemas cas_pt
				 WHERE cas_pt.category_slug = c.slug AND cas_pt.attribute_key = 'product_type'
				 ORDER BY cas_pt.sort_order ASC, cas_pt.id ASC LIMIT 1),
				ARRAY['Handmade Craft','Artisan Piece','Gift Edition']::text[]
			),
			COALESCE(
				(SELECT jsonb_agg(
					jsonb_build_object(
						'key', cas_f.attribute_key,
						'label', cas_f.label,
						'type', cas_f.field_type,
						'options', cas_f.options_json,
						'required', cas_f.required,
						'placeholder', cas_f.placeholder
					) ORDER BY cas_f.sort_order ASC, cas_f.id ASC
				)
				FROM category_attribute_schemas cas_f
				WHERE cas_f.category_slug = c.slug AND cas_f.attribute_key <> 'product_type'),
				'[]'::jsonb
			)
		FROM categories c
		WHERE ($1 = '' OR c.slug = $1)
		ORDER BY c.name ASC`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var schemas []domain.CategoryAttributeSchema
	for rows.Next() {
		var item domain.CategoryAttributeSchema
		var rawFields []byte
		if scanErr := rows.Scan(&item.CategorySlug, &item.CategoryName, &item.ProductTypes, &rawFields); scanErr != nil {
			return nil, scanErr
		}
		if len(rawFields) > 0 {
			_ = json.Unmarshal(rawFields, &item.Fields)
		}
		if len(item.Fields) == 0 {
			item.Fields = defaultCategoryFields()
		}
		schemas = append(schemas, item)
	}
	return schemas, rows.Err()
}

func defaultCategoryFields() []domain.CategoryAttributeField {
	return []domain.CategoryAttributeField{
		{Key: "materials", Label: "Primary Material", Type: "text", Placeholder: "e.g. Organic Cotton, Terracotta Clay, Solid Brass"},
		{Key: "technique", Label: "Craft Technique", Type: "text", Placeholder: "e.g. Handwoven, Wheel-thrown, Dhokra"},
		{Key: "dimensions", Label: "Dimensions", Type: "text", Placeholder: "e.g. 22 cm x 14 cm"},
		{Key: "origin", Label: "Craft Origin Region", Type: "text", Placeholder: "e.g. Varanasi, Kutch, Kondapalli"},
		{Key: "care", Label: "Care Instructions", Type: "text", Placeholder: "e.g. Dry clean or gentle wipe with dry cloth"},
	}
}

// DuplicateSellerProduct clones an existing owned product and all its active variants into a new draft product with unique slug & SKUs.
func (r *SellerStudioRepository) DuplicateSellerProduct(ctx context.Context, ownerUserID, productID int64) (int64, error) {
	var newID int64
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		var sellerID int64
		var slug, brandSlug, categorySlug, name, description, deliveryLabel, imageURL, productType string
		var priceCents int64
		var compareAt *int64
		var prepDays *int16
		var returnable bool
		var returnDays int16
		var craftAttrs []byte
		var searchTags []string
		err := tx.QueryRow(txctx, `
			SELECT p.seller_id, p.slug, p.brand_slug, p.category_slug, p.name, p.description,
			       p.price_cents, p.compare_at_cents, p.delivery_label, p.image_url,
			       COALESCE(p.product_type,''), COALESCE(p.craft_attributes,'{}'::jsonb), COALESCE(p.search_tags, '{}'::text[]),
			       p.preparation_days, COALESCE(p.returnable,false), COALESCE(p.return_window_days,0)
			FROM products p
			JOIN sellers s ON s.id = p.seller_id
			WHERE p.id = $1 AND s.owner_user_id = $2 AND p.listing_removed_at IS NULL
			FOR UPDATE OF p`, productID, ownerUserID).Scan(
			&sellerID, &slug, &brandSlug, &categorySlug, &name, &description,
			&priceCents, &compareAt, &deliveryLabel, &imageURL,
			&productType, &craftAttrs, &searchTags,
			&prepDays, &returnable, &returnDays,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrForbidden
		}
		if err != nil {
			return err
		}
		type sourceVariant struct {
			id, priceCents, available                         int64
			compareAt, costPrice                              *int64
			name, sku, returnClass, returnClassReq            string
			attrs                                             []byte
			sortOrder, weight, length, width, height          int
			useDefault                                        bool
		}
		vRows, err := tx.Query(txctx, `
			SELECT pv.id, pv.name, pv.sku, pv.price_cents, pv.compare_at_cents, pv.cost_price_cents,
			       COALESCE(pv.attributes,'{}'::jsonb), pv.sort_order, pv.use_seller_parcel_default,
			       pv.shipping_weight_g, pv.shipping_length_cm, pv.shipping_width_cm, pv.shipping_height_cm,
			       pv.return_class, pv.return_class_request, COALESCE(i.available_quantity, 0)
			FROM product_variants pv
			LEFT JOIN inventory_stock i ON i.variant_id = pv.id
			WHERE pv.product_id = $1 AND pv.status = 'active'
			ORDER BY pv.sort_order ASC, pv.id ASC`, productID)
		if err != nil {
			return err
		}
		var variants []sourceVariant
		for vRows.Next() {
			var sv sourceVariant
			if scanErr := vRows.Scan(&sv.id, &sv.name, &sv.sku, &sv.priceCents, &sv.compareAt, &sv.costPrice,
				&sv.attrs, &sv.sortOrder, &sv.useDefault, &sv.weight, &sv.length, &sv.width, &sv.height,
				&sv.returnClass, &sv.returnClassReq, &sv.available); scanErr != nil {
				vRows.Close()
				return scanErr
			}
			variants = append(variants, sv)
		}
		vRows.Close()
		if err := vRows.Err(); err != nil {
			return err
		}
		if len(variants) == 0 {
			return ports.ErrInvalidState
		}
		suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1000000)
		newSlug := strings.TrimSuffix(slug, "-") + "-copy-" + suffix
		if len(newSlug) > 100 {
			newSlug = newSlug[:85] + "-" + suffix
		}
		newName := strings.TrimSpace(name) + " (Copy)"
		if len(newName) > 160 {
			newName = newName[:153] + " (Copy)"
		}
		if err := tx.QueryRow(txctx, `
			INSERT INTO products(slug,brand_slug,category_slug,name,description,price_cents,compare_at_cents,delivery_label,image_url,seller_id,status,product_type,craft_attributes,search_tags,preparation_days,returnable,return_window_days)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'draft',$11,$12,$13,$14,$15,$16) RETURNING id`,
			newSlug, brandSlug, categorySlug, newName, description, variants[0].priceCents, variants[0].compareAt, deliveryLabel, imageURL, sellerID, productType, craftAttrs, searchTags, prepDays, returnable, returnDays,
		).Scan(&newID); err != nil {
			return mapCommerceError(err)
		}
		for idx, sv := range variants {
			newSKU := strings.ToUpper(sv.sku) + "-COPY-" + suffix
			if idx > 0 {
				newSKU = fmt.Sprintf("%s-COPY-%s-%d", strings.ToUpper(sv.sku), suffix, idx+1)
			}
			if len(newSKU) > 80 {
				newSKU = newSKU[:60] + "-" + suffix + fmt.Sprintf("-%d", idx+1)
			}
			var newVariantID int64
			if err := tx.QueryRow(txctx, `
				INSERT INTO product_variants(product_id,name,sku,price_cents,compare_at_cents,cost_price_cents,attributes,sort_order,use_seller_parcel_default,shipping_weight_g,shipping_length_cm,shipping_width_cm,shipping_height_cm,return_class,return_class_request)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
				newID, sv.name, newSKU, sv.priceCents, sv.compareAt, sv.costPrice, sv.attrs, sv.sortOrder, sv.useDefault, sv.weight, sv.length, sv.width, sv.height, sv.returnClass, sv.returnClassReq,
			).Scan(&newVariantID); err != nil {
				return mapCommerceError(err)
			}
			if _, err := tx.Exec(txctx, `INSERT INTO inventory_stock(variant_id,available_quantity) VALUES($1, $2)`, newVariantID, sv.available); err != nil {
				return err
			}
		}
		meta, _ := json.Marshal(map[string]any{"source_product_id": productID, "duplicated_product_id": newID, "variant_count": len(variants)})
		_, err = tx.Exec(txctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'catalog.product_duplicated','product',$2,$3,$4)`, fmt.Sprint(ownerUserID), fmt.Sprint(newID), ports.RequestID(txctx), meta)
		return err
	})
	return newID, err
}

// BulkUpdateProducts executes safe ownership-checked bulk actions ("submit", "archive", "restore") on owned products.
func (r *SellerStudioRepository) BulkUpdateProducts(ctx context.Context, ownerUserID int64, productIDs []int64, action string) (map[string]int, error) {
	if len(productIDs) == 0 {
		return nil, ports.ErrShippingInput
	}
	outcomes := make(map[string]int)
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		sellerID, err := r.resolveOwnedSellerID(txctx, ownerUserID)
		if err != nil {
			return err
		}
		var tagSql string
		switch action {
		case "submit":
			tagSql = `UPDATE products SET status='pending_review', updated_at=NOW() WHERE seller_id=$1 AND id = ANY($2) AND status IN ('draft','rejected') AND price_cents > 0`
		case "archive":
			tagSql = `UPDATE products SET seller_archived_live=(status='approved'),status='archived', updated_at=NOW() WHERE seller_id=$1 AND id = ANY($2) AND status <> 'archived'`
		case "restore":
			tagSql = `UPDATE products SET status=CASE WHEN seller_archived_live THEN 'approved' ELSE 'draft' END,seller_archived_live=false,updated_at=NOW() WHERE seller_id=$1 AND id = ANY($2) AND status = 'archived' AND listing_removed_at IS NULL`
		default:
			return ports.ErrShippingInput
		}
		rows, execErr := tx.Query(txctx, tagSql+" RETURNING id,status", sellerID, productIDs)
		if execErr != nil {
			return execErr
		}
		changed := make(map[int64]string)
		for rows.Next() {
			var id int64
			var status string
			if err := rows.Scan(&id, &status); err != nil {
				rows.Close()
				return err
			}
			changed[id] = status
			outcomes[status]++
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for id, status := range changed {
			if err := requestProductReindex(txctx, tx, id, status); err != nil {
				return err
			}
		}
		if len(changed) > 0 {
			meta, _ := json.Marshal(map[string]any{"action": action, "count": len(changed), "products": changed})
			_, err := tx.Exec(txctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'catalog.bulk_'||$2::text,'seller',$3,$4,$5)`, fmt.Sprint(ownerUserID), action, fmt.Sprint(sellerID), ports.RequestID(txctx), meta)
			return err
		}
		return nil
	})
	return outcomes, err
}

// DeleteListing removes the seller's listing while retaining the product and
// variant identities referenced by order, inventory and refund records.
func (r *SellerStudioRepository) DeleteListing(ctx context.Context, ownerUserID, productID int64) error {
	return WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE products p
			SET status='archived', seller_archived_live=false, listing_removed_at=now(), updated_at=now()
			FROM sellers s JOIN users u ON u.id=s.owner_user_id
			JOIN user_roles ur ON ur.user_id=u.id AND ur.role_slug='seller'
			WHERE p.id=$1 AND p.seller_id=s.id AND s.owner_user_id=$2
			  AND s.status='active' AND u.status='active' AND p.listing_removed_at IS NULL`, productID, ownerUserID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return ports.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM listing_change_reviews WHERE product_id=$1`, productID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata)
			VALUES($1,'catalog.listing_deleted','product',$2,$3,'{}')`, fmt.Sprint(ownerUserID), fmt.Sprint(productID), ports.RequestID(ctx)); err != nil {
			return err
		}
		return requestProductReindex(ctx, tx, productID, "archived")
	})
}

// ListSellerAddresses returns all studio, warehouse, and pickup addresses for a seller.
func (r *SellerStudioRepository) ListSellerAddresses(ctx context.Context, sellerID int64) ([]domain.SellerAddress, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, seller_id, label, address_type, contact_name, phone, line1, line2, city, state, postal_code, is_default, shiprocket_verified
		FROM seller_addresses
		WHERE seller_id = $1 AND active = true
		ORDER BY is_default DESC, (address_type IN ('pickup','both')) DESC, id ASC`, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SellerAddress
	for rows.Next() {
		var a domain.SellerAddress
		if scanErr := rows.Scan(&a.ID, &a.SellerID, &a.Label, &a.Kind, &a.ContactName, &a.Phone, &a.Line1, &a.Line2, &a.City, &a.State, &a.PostalCode, &a.IsDefault, &a.Verified); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func normalizeSellerAddressType(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "warehouse", "studio":
		return "warehouse"
	case "both", "return":
		return "both"
	default:
		return "pickup"
	}
}

// SaveSellerAddress inserts or updates a seller studio/warehouse/pickup address and validates its PIN code.
func (r *SellerStudioRepository) SaveSellerAddress(ctx context.Context, ownerUserID int64, input domain.SellerAddress) (domain.SellerAddress, error) {
	input.Label = strings.TrimSpace(input.Label)
	input.Kind = normalizeSellerAddressType(input.Kind)
	input.ContactName = strings.TrimSpace(input.ContactName)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Line1 = strings.TrimSpace(input.Line1)
	input.Line2 = strings.TrimSpace(input.Line2)
	input.City = strings.TrimSpace(input.City)
	input.State = domain.NormalizeIndianState(input.State)
	input.PostalCode = strings.TrimSpace(input.PostalCode)
	if input.Label == "" || input.Line1 == "" || input.City == "" || input.State == "" || !domain.IsValidIndianPostalCode(input.PostalCode) {
		return domain.SellerAddress{}, ports.ErrShippingInput
	}
	if input.Phone != "" {
		input.Phone = domain.NormalizePhoneForSeller(input.Phone)
	}
	var out domain.SellerAddress
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		sellerID, err := r.resolveOwnedSellerID(txctx, ownerUserID)
		if err != nil {
			return err
		}
		if input.IsDefault {
			if _, err := tx.Exec(txctx, `UPDATE seller_addresses SET is_default=false, updated_at=NOW() WHERE seller_id=$1`, sellerID); err != nil {
				return err
			}
		}
		if input.ID > 0 {
			err = tx.QueryRow(txctx, `
				UPDATE seller_addresses
				SET label=$1, address_type=$2, contact_name=$3, phone=$4, line1=$5, line2=$6, city=$7, state=$8, postal_code=$9, is_default=$10, updated_at=NOW()
				WHERE id=$11 AND seller_id=$12 AND active=true
				RETURNING id, seller_id, label, address_type, contact_name, phone, line1, line2, city, state, postal_code, is_default, shiprocket_verified`,
				input.Label, input.Kind, input.ContactName, input.Phone, input.Line1, input.Line2, input.City, input.State, input.PostalCode, input.IsDefault, input.ID, sellerID,
			).Scan(&out.ID, &out.SellerID, &out.Label, &out.Kind, &out.ContactName, &out.Phone, &out.Line1, &out.Line2, &out.City, &out.State, &out.PostalCode, &out.IsDefault, &out.Verified)
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrForbidden
			}
			return err
		}
		err = tx.QueryRow(txctx, `
			INSERT INTO seller_addresses(seller_id,label,address_type,contact_name,phone,line1,line2,city,state,postal_code,is_default)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			RETURNING id, seller_id, label, address_type, contact_name, phone, line1, line2, city, state, postal_code, is_default, shiprocket_verified`,
			sellerID, input.Label, input.Kind, input.ContactName, input.Phone, input.Line1, input.Line2, input.City, input.State, input.PostalCode, input.IsDefault,
		).Scan(&out.ID, &out.SellerID, &out.Label, &out.Kind, &out.ContactName, &out.Phone, &out.Line1, &out.Line2, &out.City, &out.State, &out.PostalCode, &out.IsDefault, &out.Verified)
		return err
	})
	return out, err
}

// DeleteSellerAddress removes a seller address when owned by the authenticated seller.
func (r *SellerStudioRepository) DeleteSellerAddress(ctx context.Context, ownerUserID, addressID int64) error {
	return WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		sellerID, err := r.resolveOwnedSellerID(txctx, ownerUserID)
		if err != nil {
			return err
		}
		res, err := tx.Exec(txctx, `DELETE FROM seller_addresses WHERE id=$1 AND seller_id=$2`, addressID, sellerID)
		if err != nil {
			return err
		}
		if res.RowsAffected() == 0 {
			return ports.ErrNotFound
		}
		return nil
	})
}

// GetSellerBankAccount returns the masked bank/UPI payout configuration for sellerID.
func (r *SellerStudioRepository) GetSellerBankAccount(ctx context.Context, sellerID int64) (*domain.SellerBankAccount, error) {
	var b domain.SellerBankAccount
	err := r.pool.QueryRow(ctx, `
		SELECT id, seller_id, account_holder, account_last4, ifsc, bank_name, ''::text, 'savings'::text, upi_id, verification_status
		FROM seller_bank_accounts
		WHERE seller_id = $1`, sellerID).Scan(
		&b.ID, &b.SellerID, &b.AccountHolderName, &b.AccountNumberLast4, &b.IFSCCode, &b.BankName, &b.BranchName, &b.AccountType, &b.UPIID, &b.VerificationStatus,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// SaveSellerBankAccount validates IFSC and account digits, stores hashed reference + last 4 digits, and resets verification to pending.
func (r *SellerStudioRepository) SaveSellerBankAccount(ctx context.Context, ownerUserID int64, input domain.SellerBankAccountInput) (domain.SellerBankAccount, error) {
	holder := strings.TrimSpace(input.AccountHolderName)
	acct := strings.ReplaceAll(strings.TrimSpace(input.AccountNumber), " ", "")
	ifsc := strings.ToUpper(strings.TrimSpace(input.IFSCCode))
	bankName := strings.TrimSpace(input.BankName)
	acctType := strings.ToLower(strings.TrimSpace(input.AccountType))
	if acctType != "current" {
		acctType = "savings"
	}
	upi := strings.TrimSpace(input.UPIID)
	if len(holder) < 2 || len(bankName) < 2 || !domain.IsValidIFSC(ifsc) || len(acct) < 9 || len(acct) > 18 {
		return domain.SellerBankAccount{}, ports.ErrShippingInput
	}
	for _, rCh := range acct {
		if rCh < '0' || rCh > '9' {
			return domain.SellerBankAccount{}, ports.ErrShippingInput
		}
	}
	last4 := acct[len(acct)-4:]
	masked := "•••• " + last4
	sum := sha256.Sum256([]byte("weevcrafts-bank:" + acct))
	acctRef := "sha256:" + hex.EncodeToString(sum[:])

	var out domain.SellerBankAccount
	err := WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		sellerID, err := r.resolveOwnedSellerID(txctx, ownerUserID)
		if err != nil {
			return err
		}
		err = tx.QueryRow(txctx, `
			INSERT INTO seller_bank_accounts(seller_id,account_holder,bank_name,account_number_masked,account_last4,ifsc,upi_id,verification_status,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,'pending',NOW())
			ON CONFLICT (seller_id) DO UPDATE SET
				account_holder = EXCLUDED.account_holder,
				bank_name = EXCLUDED.bank_name,
				account_number_masked = EXCLUDED.account_number_masked,
				account_last4 = EXCLUDED.account_last4,
				ifsc = EXCLUDED.ifsc,
				upi_id = EXCLUDED.upi_id,
				verification_status = 'pending',
				updated_at = NOW()
			RETURNING id, seller_id, account_holder, account_last4, ifsc, bank_name, upi_id, verification_status`,
			sellerID, holder, bankName, masked, last4, ifsc, upi,
		).Scan(&out.ID, &out.SellerID, &out.AccountHolderName, &out.AccountNumberLast4, &out.IFSCCode, &out.BankName, &out.UPIID, &out.VerificationStatus)
		if err != nil {
			return err
		}
		out.AccountType = acctType
		meta, _ := json.Marshal(map[string]any{"last4": last4, "ifsc": ifsc, "bank": bankName, "acct_ref": acctRef})
		_, err = tx.Exec(txctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'seller.bank_account_saved','seller',$2,$3,$4)`, fmt.Sprint(ownerUserID), fmt.Sprint(sellerID), ports.RequestID(txctx), meta)
		return err
	})
	return out, err
}

// GetExtendedSellerProfile loads seller entity type, GST status, craft specialties, and phone verification flags.
func (r *SellerStudioRepository) GetExtendedSellerProfile(ctx context.Context, sellerID int64) (domain.SellerBusinessProfile, error) {
	var p domain.SellerBusinessProfile
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(s.seller_type,'individual'), s.business_registered, s.gst_registered,
		       COALESCE(s.legal_name,''), COALESCE(s.gstin,''), COALESCE(s.craft_specialties, '{}'::text[]),
		       s.display_name, COALESCE(s.public_location,''), COALESCE(s.public_story,''), COALESCE(s.public_technique,''),
		       COALESCE(u.phone,''), u.phone_verified_at IS NOT NULL, COALESCE(u.whatsapp_same_as_phone,true), COALESCE(u.whatsapp_phone,'')
		FROM sellers s
		JOIN users u ON u.id = s.owner_user_id
		WHERE s.id = $1`, sellerID).Scan(
		&p.SellerType, &p.BusinessRegistered, &p.GSTRegistered,
		&p.LegalName, &p.GSTIN, &p.CraftSpecialties,
		&p.DisplayName, &p.PublicLocation, &p.PublicStory, &p.PublicTechnique,
		&p.Phone, &p.PhoneVerified, &p.WhatsAppSameAs, &p.WhatsAppPhone,
	)
	return p, err
}

// UpdateSellerBusinessProfile updates seller entity type, business registration, GSTIN, and invoice profile.
func (r *SellerStudioRepository) UpdateSellerBusinessProfile(ctx context.Context, ownerUserID int64, sellerType string, businessRegistered, gstRegistered bool, legalName, gstin, reason string) error {
	st := strings.ToLower(strings.TrimSpace(sellerType))
	switch st {
	case "business", "studio", "cooperative":
		st = "business"
	default:
		st = "individual"
	}
	legal := strings.TrimSpace(legalName)
	gst := strings.ToUpper(strings.TrimSpace(gstin))
	if gstRegistered && !domain.IsValidGSTIN(gst) {
		return ports.ErrShippingInput
	}
	if !gstRegistered {
		gst = ""
	}
	return WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		sellerID, err := r.resolveOwnedSellerID(txctx, ownerUserID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(txctx, `
			UPDATE sellers
			SET seller_type=$1, business_registered=$2, gst_registered=$3, legal_name=$4, gstin=$5, updated_at=NOW()
			WHERE id=$6`, st, businessRegistered, gstRegistered, legal, gst, sellerID); err != nil {
			return err
		}
		meta, _ := json.Marshal(map[string]any{"seller_type": st, "gst_registered": gstRegistered, "reason": strings.TrimSpace(reason)})
		_, err = tx.Exec(txctx, `INSERT INTO audit_logs(actor_id,action,resource_type,resource_id,request_id,metadata) VALUES($1,'seller.business_profile_updated','seller',$2,$3,$4)`, fmt.Sprint(ownerUserID), fmt.Sprint(sellerID), ports.RequestID(txctx), meta)
		return err
	})
}

// UpdateSellerCraftSpecialties saves the selected craft specialty chips alongside shop story updates.
func (r *SellerStudioRepository) UpdateSellerCraftSpecialties(ctx context.Context, ownerUserID int64, specialties []string) error {
	clean := make([]string, 0, len(specialties))
	seen := make(map[string]struct{}, len(specialties))
	for _, s := range specialties {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || len(trimmed) > 48 {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, trimmed)
		if len(clean) >= 12 {
			break
		}
	}
	return WithinTransaction(ctx, r.pool, func(txctx context.Context, tx pgx.Tx) error {
		sellerID, err := r.resolveOwnedSellerID(txctx, ownerUserID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(txctx, `UPDATE sellers SET craft_specialties=$1, updated_at=NOW() WHERE id=$2`, clean, sellerID)
		return err
	})
}

// GetSellerNotificationPrefs loads notification preferences for ownerUserID.
func (r *SellerStudioRepository) GetSellerNotificationPrefs(ctx context.Context, ownerUserID int64) (domain.SellerNotificationPrefs, error) {
	var p domain.SellerNotificationPrefs
	err := r.pool.QueryRow(ctx, `SELECT order_updates, maker_messages, maker_stories FROM notification_preferences WHERE user_id=$1`, ownerUserID).Scan(&p.OrderUpdates, &p.MakerMessages, &p.MakerStories)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SellerNotificationPrefs{OrderUpdates: true, MakerMessages: true}, nil
	}
	return p, err
}

// SaveSellerNotificationPrefs persists seller notification preferences cleanly.
func (r *SellerStudioRepository) SaveSellerNotificationPrefs(ctx context.Context, ownerUserID int64, prefs domain.SellerNotificationPrefs) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO notification_preferences(user_id,order_updates,maker_messages,maker_stories,updated_at)
		VALUES($1,$2,$3,$4,NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			order_updates = EXCLUDED.order_updates,
			maker_messages = EXCLUDED.maker_messages,
			maker_stories = EXCLUDED.maker_stories,
			updated_at = NOW()`,
		ownerUserID, prefs.OrderUpdates, prefs.MakerMessages, prefs.MakerStories)
	return err
}

// SellerControlMetrics computes checklist booleans, action counts, payout summary, and 7-day sales graph for Control Center.
func (r *SellerStudioRepository) SellerControlMetrics(ctx context.Context, sellerID int64) (domain.SellerControlMetrics, error) {
	var m domain.SellerControlMetrics
	if err := r.pool.QueryRow(ctx, `
		SELECT
			(length(trim(COALESCE(s.display_name,''))) > 0 AND length(trim(COALESCE(s.public_location,''))) > 0 AND length(trim(COALESCE(s.public_story,''))) > 0),
			EXISTS(SELECT 1 FROM seller_addresses sa WHERE sa.seller_id = s.id),
			EXISTS(SELECT 1 FROM seller_bank_accounts sb WHERE sb.seller_id = s.id AND sb.verification_status <> 'rejected'),
			COALESCE((SELECT sb.verification_status FROM seller_bank_accounts sb WHERE sb.seller_id = s.id), 'missing'),
			EXISTS(SELECT 1 FROM products p WHERE p.seller_id = s.id AND p.status <> 'archived'),
			EXISTS(SELECT 1 FROM seller_fulfillments sf WHERE sf.seller_id = s.id AND sf.lifecycle_status IN ('ready_to_ship','shipped','delivered')),
			(SELECT COUNT(*) FROM seller_fulfillments sf JOIN orders o ON o.id=sf.order_id WHERE sf.seller_id = s.id AND sf.lifecycle_status = 'new' AND o.status IN ('paid','confirmed','packed','shipped','delivered')),
			(SELECT COUNT(*) FROM seller_fulfillments sf JOIN orders o ON o.id=sf.order_id WHERE sf.seller_id = s.id AND sf.lifecycle_status IN ('accepted','packing') AND o.status IN ('paid','confirmed','packed','shipped','delivered')),
			(SELECT COUNT(*) FROM seller_fulfillments sf JOIN orders o ON o.id=sf.order_id WHERE sf.seller_id = s.id AND sf.lifecycle_status = 'ready_to_ship' AND o.status IN ('paid','confirmed','packed','shipped','delivered')),
			(SELECT COUNT(*) FROM seller_fulfillments sf JOIN orders o ON o.id=sf.order_id WHERE sf.seller_id = s.id AND o.status IN ('paid','confirmed','packed','shipped','delivered') AND (o.created_at AT TIME ZONE 'Asia/Kolkata')::date = (NOW() AT TIME ZONE 'Asia/Kolkata')::date),
			(SELECT COUNT(*) FROM products p WHERE p.seller_id = s.id AND p.status = 'approved')
		FROM sellers s WHERE s.id = $1`, sellerID).Scan(
		&m.ShopProfileDone, &m.AddressesDone, &m.BankDone, &m.BankStatus, &m.FirstProductDone, &m.FirstOrderFulfilled,
		&m.ConfirmCount, &m.PackCount, &m.PickupCount, &m.OrdersTodayCount, &m.ActiveProductsCount,
	); err != nil {
		return m, err
	}

	_ = r.pool.QueryRow(ctx, `
		WITH ledger_classified AS (
			SELECT
				sl.net_cents,
				sl.status,
				ss.id AS settlement_row_id,
				ss.status AS settlement_status,
				ss.paid_at AS settlement_paid_at,
				(
					sl.status='open' AND ss.id IS NULL
					AND (
						sl.order_id IS NULL
						OR (sl.net_cents<=0 AND EXISTS(SELECT 1 FROM seller_ledger orig WHERE orig.order_id=sl.order_id AND orig.seller_id=sl.seller_id AND orig.entry_type='sale' AND orig.status='settled'))
						OR marketplace_payout_eligible(sl.order_id, sl.seller_id)
					)
					AND NOT EXISTS(SELECT 1 FROM orders o WHERE o.id=sl.order_id AND o.payment_review_required)
				) AS is_eligible,
				(
					sl.status='open' AND ss.id IS NULL AND sl.order_id IS NOT NULL
					AND (
						EXISTS(SELECT 1 FROM orders o WHERE o.id=sl.order_id AND o.payment_review_required)
						OR EXISTS(SELECT 1 FROM marketplace_cases c WHERE c.order_id=sl.order_id AND (c.seller_id IS NULL OR c.seller_id=sl.seller_id) AND c.status='open')
						OR EXISTS(SELECT 1 FROM return_requests rr WHERE rr.order_id=sl.order_id AND rr.status NOT IN ('rejected','completed'))
						OR EXISTS(SELECT 1 FROM support_tickets st WHERE st.order_id=sl.order_id AND st.status NOT IN ('resolved','closed'))
						OR EXISTS(SELECT 1 FROM payment_refunds pr WHERE pr.order_id=sl.order_id AND pr.status='pending')
						OR EXISTS(SELECT 1 FROM marketplace_refunds mr WHERE mr.order_id=sl.order_id AND mr.seller_id=sl.seller_id AND mr.status NOT IN ('processed','rejected'))
						OR EXISTS(SELECT 1 FROM marketplace_returns mr WHERE mr.order_id=sl.order_id AND mr.seller_id=sl.seller_id AND mr.status NOT IN ('completed','rejected'))
						OR EXISTS(SELECT 1 FROM marketplace_claims mc WHERE mc.order_id=sl.order_id AND mc.seller_id=sl.seller_id AND mc.status NOT IN ('completed','rejected'))
					)
				) AS has_blocker
			FROM seller_ledger sl
			LEFT JOIN seller_settlements ss ON ss.id = sl.settlement_id
			WHERE sl.seller_id = $1
		)
		SELECT
			COALESCE(SUM(CASE WHEN status='open' AND (settlement_row_id IS NULL OR settlement_status IN ('pending','held')) THEN net_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN is_eligible THEN net_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status='open' AND settlement_row_id IS NULL AND NOT is_eligible AND NOT has_blocker THEN net_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status='open' AND settlement_row_id IS NULL AND NOT is_eligible AND has_blocker THEN net_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status='open' AND settlement_row_id IS NOT NULL AND settlement_status IN ('pending','held') THEN net_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN settlement_status='approved' AND settlement_paid_at IS NULL THEN net_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status='settled' OR settlement_status='paid' THEN net_cents ELSE 0 END), 0)
		FROM ledger_classified`, sellerID).Scan(
		&m.PendingPayoutCents,
		&m.EligiblePayoutCents,
		&m.OnHoldPayoutCents,
		&m.UnderReviewPayoutCents,
		&m.PendingBatchCents,
		&m.ApprovedPayoutCents,
		&m.PaidPayoutCents,
	)

	m.NextPayoutDate = nextWednesdayIST(time.Now())

	analytics, aErr := r.SellerAnalyticsReport(ctx, sellerID, "7d")
	if aErr == nil {
		m.WeeklySalesCents = analytics.RevenueCents
		m.WeeklyPoints = analytics.Buckets
	}
	return m, nil
}

func nextWednesdayIST(now time.Time) string {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		ist = time.FixedZone("IST", 5*3600+30*60)
	}
	local := now.In(ist)
	daysAhead := (int(time.Wednesday) - int(local.Weekday()) + 7) % 7
	if daysAhead == 0 {
		daysAhead = 7
	}
	return local.AddDate(0, 0, daysAhead).Format("02 Jan")
}

// SellerAnalyticsReport builds real SQL sales series and KPI metrics for 7d, 30d, 90d, or 365d windows.
func (r *SellerStudioRepository) SellerAnalyticsReport(ctx context.Context, sellerID int64, period string) (domain.SellerAnalyticsSummary, error) {
	days := 7
	switch period {
	case "30d", "month":
		days = 30
		period = "30d"
	case "90d", "quarter":
		days = 90
		period = "90d"
	case "365d", "year":
		days = 365
		period = "365d"
	default:
		period = "7d"
	}
	out := domain.SellerAnalyticsSummary{Period: period}

	_ = r.pool.QueryRow(ctx, `
		WITH win AS (
			SELECT
				oi.order_id,
				oi.line_total_cents - COALESCE(oi.allocated_discount_cents,0) AS net_line_cents,
				o.created_at
			FROM order_items oi
			JOIN orders o ON o.id = oi.order_id
			WHERE oi.seller_id = $1
			  AND o.status IN ('paid','confirmed','packed','shipped','delivered')
			  AND o.created_at >= (date_trunc('day', NOW() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata') - ($2::int * INTERVAL '2 days')
		)
		SELECT
			COALESCE(SUM(CASE WHEN created_at >= (date_trunc('day', NOW() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata') - (($2::int - 1) * INTERVAL '1 day') THEN net_line_cents ELSE 0 END), 0),
			COUNT(DISTINCT CASE WHEN created_at >= (date_trunc('day', NOW() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata') - (($2::int - 1) * INTERVAL '1 day') THEN order_id END),
			COALESCE(SUM(CASE WHEN created_at < (date_trunc('day', NOW() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata') - (($2::int - 1) * INTERVAL '1 day') THEN net_line_cents ELSE 0 END), 0),
			COUNT(DISTINCT CASE WHEN created_at < (date_trunc('day', NOW() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata') - (($2::int - 1) * INTERVAL '1 day') THEN order_id END)
		FROM win`, sellerID, days).Scan(&out.RevenueCents, &out.OrdersCount, &out.PrevRevenue, &out.PrevOrders)

	if out.OrdersCount > 0 {
		out.AvgOrderCents = out.RevenueCents / int64(out.OrdersCount)
	}

	_ = r.pool.QueryRow(ctx, `
		SELECT COALESCE(AVG(pr.rating), 0)::float8, COUNT(*)
		FROM product_reviews pr
		JOIN products p ON p.id = pr.product_id
		WHERE p.seller_id = $1 AND pr.status = 'published'`, sellerID).Scan(&out.AvgRating, &out.ReviewCount)

	bucketDays := 1
	labelFormat := "02 Jan"
	if days == 90 {
		bucketDays = 7
	} else if days == 365 {
		bucketDays = 30
		labelFormat = "Jan 06"
	} else if days == 30 {
		bucketDays = 5
	}

	rows, err := r.pool.Query(ctx, `
		WITH bounds AS (
			SELECT (date_trunc('day', NOW() AT TIME ZONE 'Asia/Kolkata'))::date - ($2::int - 1) AS start_day,
			       (date_trunc('day', NOW() AT TIME ZONE 'Asia/Kolkata'))::date AS end_day
		),
		series AS (
			SELECT gs::date AS bucket_start
			FROM bounds b,
			     generate_series(b.start_day, b.end_day, ($3::int || ' days')::interval) gs
		),
		sales AS (
			SELECT
				(o.created_at AT TIME ZONE 'Asia/Kolkata')::date AS day_ist,
				oi.order_id,
				oi.line_total_cents - COALESCE(oi.allocated_discount_cents,0) AS net_line_cents
			FROM order_items oi
			JOIN orders o ON o.id = oi.order_id
			JOIN bounds b ON TRUE
			WHERE oi.seller_id = $1
			  AND o.status IN ('paid','confirmed','packed','shipped','delivered')
			  AND (o.created_at AT TIME ZONE 'Asia/Kolkata')::date >= b.start_day
		)
		SELECT
			s.bucket_start,
			COALESCE(SUM(sa.net_line_cents), 0)::bigint,
			COUNT(DISTINCT sa.order_id)
		FROM series s
		LEFT JOIN sales sa ON sa.day_ist >= s.bucket_start AND sa.day_ist < s.bucket_start + $3::int
		GROUP BY s.bucket_start
		ORDER BY s.bucket_start ASC`, sellerID, days, bucketDays)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		var b domain.SellerSalesBucket
		if scanErr := rows.Scan(&d, &b.RevenueCents, &b.OrderCount); scanErr != nil {
			return out, scanErr
		}
		b.DateISO = d.Format("2006-01-02")
		if days == 7 {
			b.Label = d.Format("Mon")
		} else {
			b.Label = d.Format(labelFormat)
		}
		if b.RevenueCents > out.MaxBucketCents {
			out.MaxBucketCents = b.RevenueCents
		}
		out.Buckets = append(out.Buckets, b)
	}
	return out, rows.Err()
}
