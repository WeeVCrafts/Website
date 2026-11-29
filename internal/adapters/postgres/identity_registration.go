package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/wecratfs/commerce/internal/adapters/postgres/generated"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *UserRepository) CreateRegisteredAccount(ctx context.Context, params ports.AccountRegistrationParams) (domainidentity.User, error) {
	var created generated.InsertUserRow
	var assignedRole domainidentity.Role
	var phoneVerified bool

	err := WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		otpPhone := params.OTPPhone
		if otpPhone == "" {
			otpPhone = params.Phone
		}
		if params.OTPTokenHash != "" {
			var otpID int64
			err := tx.QueryRow(txCtx, `
				SELECT id
				FROM phone_otp_challenges
				WHERE token_hash = $1
				  AND phone = $2
				  AND purpose = 'register'
				  AND verified_at IS NOT NULL
				  AND consumed_at IS NULL
				  AND verified_at > NOW() - INTERVAL '30 minutes'
				FOR UPDATE`, params.OTPTokenHash, otpPhone).Scan(&otpID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrOTPRequired
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(txCtx, `UPDATE phone_otp_challenges SET consumed_at = NOW() WHERE id = $1`, otpID); err != nil {
				return err
			}
			phoneVerified = true
		} else if params.AccountRole == "seller" {
			return ports.ErrOTPRequired
		}

		queries := generated.New(tx)
		var err error
		created, err = queries.InsertUser(txCtx, generated.InsertUserParams{
			Email:       params.Email,
			DisplayName: params.DisplayName,
			Status:      "active",
		})
		if err != nil {
			return err
		}

		if _, err := tx.Exec(txCtx, `
			UPDATE users
			SET phone = $1,
			    username = $2,
			    whatsapp_phone = $3,
			    whatsapp_same_as_phone = $4,
			    phone_verified_at = CASE WHEN $5 THEN NOW() ELSE phone_verified_at END,
			    updated_at = NOW()
			WHERE id = $6`,
			params.Phone, params.Username, params.WhatsAppPhone, params.WhatsAppSameAsPhone, phoneVerified, created.ID); err != nil {
			return err
		}

		if err := queries.InsertCredential(txCtx, generated.InsertCredentialParams{
			UserID:       created.ID,
			PasswordHash: params.PasswordHash,
		}); err != nil {
			return err
		}

		role := domainidentity.RoleCustomer
		if params.AccountRole == "seller" {
			role = domainidentity.RoleSeller
		}
		assignedRole = role
		if err := queries.AssignUserRole(txCtx, generated.AssignUserRoleParams{
			UserID:   created.ID,
			RoleSlug: string(role),
		}); err != nil {
			return err
		}

		if _, err := tx.Exec(txCtx, `INSERT INTO consent_records (user_id, purpose, policy_version, granted, source) VALUES ($1, 'necessary', 'privacy-2026-09', TRUE, 'registration')`, created.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(txCtx, `INSERT INTO consent_records (user_id, purpose, policy_version, granted, source) VALUES ($1, 'terms', 'privacy-2026-09', TRUE, 'registration')`, created.ID); err != nil {
			return err
		}

		if role == domainidentity.RoleSeller && params.SellerProfile != nil {
			sp := params.SellerProfile
			var sellerID int64
			err := tx.QueryRow(txCtx, `
				INSERT INTO sellers (
					owner_user_id, display_name, status, seller_type,
					business_registered, gst_registered, legal_name, gstin, public_location
				)
				VALUES ($1, $2, 'pending', $3, $4, $5, $6, $7, $8)
				RETURNING id`,
				created.ID, sp.StoreName, sp.SellerType, sp.BusinessRegistered, sp.GSTRegistered,
				sp.LegalName, sp.GSTIN, stringsJoinLocation(sp.WarehouseAddress.City, sp.WarehouseAddress.State)).Scan(&sellerID)
			if err != nil {
				return err
			}

			wAddr := sp.WarehouseAddress
			wType := wAddr.AddressType
			if wType == "" {
				wType = "both"
			}
			if _, err := tx.Exec(txCtx, `
				INSERT INTO seller_addresses (
					seller_id, label, address_type, contact_name, phone,
					line1, line2, city, state, postal_code, is_default
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
				sellerID, wAddr.Label, wType, wAddr.ContactName, wAddr.Phone,
				wAddr.Line1, wAddr.Line2, wAddr.City, wAddr.State, wAddr.PostalCode, wAddr.IsDefault); err != nil {
				return err
			}

			if sp.PickupAddress != nil {
				pAddr := *sp.PickupAddress
				if _, err := tx.Exec(txCtx, `
					INSERT INTO seller_addresses (
						seller_id, label, address_type, contact_name, phone,
						line1, line2, city, state, postal_code, is_default
					)
					VALUES ($1, $2, 'pickup', $3, $4, $5, $6, $7, $8, $9, TRUE)`,
					sellerID, pAddr.Label, pAddr.ContactName, pAddr.Phone,
					pAddr.Line1, pAddr.Line2, pAddr.City, pAddr.State, pAddr.PostalCode); err != nil {
					return err
				}
			}

			if _, err := tx.Exec(txCtx, `
				INSERT INTO notifications (user_id, kind, title, body, link_url, source_key)
				VALUES ($1, 'account', 'Seller application received',
				        'Your seller studio application is under review. Complete your storefront and bank details while verification is in progress.',
				        '/seller-admin/settings', $2)`,
				created.ID, fmt.Sprintf("seller-welcome:%d", sellerID)); err != nil {
				return err
			}
		}

		_, err = tx.Exec(txCtx, `
			INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata)
			VALUES ($1, 'auth.account_registered', 'user', $1, $2, jsonb_build_object('role', $3::text, 'phone_verified', $4::boolean))`,
			fmt.Sprint(created.ID), ports.RequestID(txCtx), string(assignedRole), phoneVerified)
		return err
	})
	if err != nil {
		if errors.Is(err, ports.ErrOTPRequired) {
			return domainidentity.User{}, err
		}
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" {
			if pgError.ConstraintName == "users_username_unique" {
				return domainidentity.User{}, ports.ErrUsernameTaken
			}
			return domainidentity.User{}, ports.ErrUserAlreadyExists
		}
		return domainidentity.User{}, fmt.Errorf("create registered account: %w", err)
	}

	user := mapCreatedUser(created)
	user.Roles = []domainidentity.Role{assignedRole}
	user.Phone = params.Phone
	user.WhatsAppPhone = params.WhatsAppPhone
	user.WhatsAppSameAsPhone = params.WhatsAppSameAsPhone
	user.PhoneVerified = phoneVerified
	return user, nil
}

func stringsJoinLocation(city, state string) string {
	if city == "" {
		return state
	}
	if state == "" {
		return city
	}
	return city + ", " + state
}

var _ ports.AccountRegistrationRepository = (*UserRepository)(nil)
