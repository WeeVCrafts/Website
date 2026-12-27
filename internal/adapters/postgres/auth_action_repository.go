package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/wecratfs/commerce/internal/ports"
)

type AuthActionRepository struct{ pool *pgxpool.Pool }

func NewAuthActionRepository(pool *pgxpool.Pool) *AuthActionRepository {
	return &AuthActionRepository{pool: pool}
}

func (r *AuthActionRepository) IssueEmailVerification(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) (ports.EmailRecipient, error) {
	var recipient ports.EmailRecipient
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(transactionContext, `
			SELECT id, email, display_name
			FROM users
			WHERE id = $1 AND status = 'active'`, userID).Scan(&recipient.UserID, &recipient.Email, &recipient.DisplayName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrAuthTokenInvalid
			}
			return err
		}
		if _, err := tx.Exec(transactionContext, `UPDATE auth_action_tokens SET consumed_at = NOW() WHERE user_id = $1 AND purpose = 'email_verification' AND consumed_at IS NULL`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(transactionContext, `INSERT INTO auth_action_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, 'email_verification', $2, $3)`, userID, tokenHash, expiresAt)
		return err
	})
	return recipient, err
}

func (r *AuthActionRepository) IssuePasswordReset(ctx context.Context, email, tokenHash string, expiresAt time.Time) (ports.EmailRecipient, bool, error) {
	var recipient ports.EmailRecipient
	found := false
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(transactionContext, `
			SELECT u.id, u.email, u.display_name
			FROM users u
			WHERE LOWER(u.email) = LOWER($1) AND u.status = 'active'
			FOR UPDATE`, email).Scan(&recipient.UserID, &recipient.Email, &recipient.DisplayName)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(transactionContext, `SELECT EXISTS(SELECT 1 FROM credentials WHERE user_id = $1)`, recipient.UserID).Scan(&found); err != nil || !found {
			return err
		}
		_, err = tx.Exec(transactionContext, `INSERT INTO auth_action_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, 'password_reset', $2, $3)`, recipient.UserID, tokenHash, expiresAt)
		return err
	})
	return recipient, found, err
}

func (r *AuthActionRepository) ConsumeEmailVerification(ctx context.Context, tokenHash string) (int64, error) {
	var userID int64
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(transactionContext, `
			SELECT user_id
			FROM auth_action_tokens
			WHERE purpose = 'email_verification' AND token_hash = $1
			  AND consumed_at IS NULL AND expires_at > NOW()
			FOR UPDATE`, tokenHash).Scan(&userID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrAuthTokenInvalid
			}
			return err
		}
		if _, err := tx.Exec(transactionContext, `UPDATE auth_action_tokens SET consumed_at = NOW() WHERE token_hash = $1`, tokenHash); err != nil {
			return err
		}
		if _, err := tx.Exec(transactionContext, `UPDATE users SET email_verified_at = NOW(), updated_at = NOW() WHERE id = $1`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata) VALUES ($1, 'auth.email_verified', 'user', $2, $3, '{}'::jsonb)`, fmt.Sprint(userID), fmt.Sprint(userID), ports.RequestID(transactionContext))
		return err
	})
	return userID, err
}

func (r *AuthActionRepository) IssuePasswordSetupByEmail(ctx context.Context, email, tokenHash string, expiresAt time.Time) (ports.EmailRecipient, bool, error) {
	var recipient ports.EmailRecipient
	found := false
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(transactionContext, `
			SELECT u.id, u.email, u.display_name
			FROM users u
			WHERE LOWER(u.email) = LOWER($1) AND u.status = 'active'
			FOR UPDATE`, email).Scan(&recipient.UserID, &recipient.Email, &recipient.DisplayName)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var eligible bool
		if err := tx.QueryRow(transactionContext, `
			SELECT NOT EXISTS(SELECT 1 FROM credentials WHERE user_id = $1)
			   AND EXISTS(SELECT 1 FROM firebase_identities WHERE user_id = $1)`, recipient.UserID).Scan(&eligible); err != nil {
			return err
		}
		if !eligible {
			return nil
		}
		found = true
		_, err = tx.Exec(transactionContext, `INSERT INTO auth_action_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, 'password_setup', $2, $3)`, recipient.UserID, tokenHash, expiresAt)
		return err
	})
	return recipient, found, err
}

func (r *AuthActionRepository) PasswordResetTokenActive(ctx context.Context, tokenHash string) (bool, error) {
	var active bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM auth_action_tokens t
		JOIN users u ON u.id = t.user_id AND u.status = 'active'
		WHERE t.token_hash = $1
		  AND t.consumed_at IS NULL
		  AND t.expires_at > NOW()
		  AND (
			(t.purpose = 'password_reset' AND EXISTS(SELECT 1 FROM credentials c WHERE c.user_id = t.user_id))
			OR t.purpose = 'password_setup'
		  )
	)`, tokenHash).Scan(&active)
	return active, err
}

func (r *AuthActionRepository) ResetPassword(ctx context.Context, tokenHash, passwordHash string) (int64, error) {
	var userID int64
	var purpose string
	err := WithinTransaction(ctx, r.pool, func(transactionContext context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(transactionContext, `
			SELECT u.id, t.purpose
			FROM users u
			JOIN auth_action_tokens t ON t.user_id = u.id
			WHERE u.status = 'active' AND t.purpose IN ('password_reset', 'password_setup') AND t.token_hash = $1
			  AND t.consumed_at IS NULL AND t.expires_at > NOW()
			FOR UPDATE OF u`, tokenHash).Scan(&userID, &purpose); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrAuthTokenInvalid
			}
			return err
		}
		// Recheck after taking the account lock. A concurrent reset or account
		// link may have invalidated the token while this request was waiting.
		var tokenActive bool
		if err := tx.QueryRow(transactionContext, `SELECT EXISTS(
			SELECT 1 FROM auth_action_tokens WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > clock_timestamp()
		)`, tokenHash).Scan(&tokenActive); err != nil {
			return err
		}
		if !tokenActive {
			return ports.ErrAuthTokenInvalid
		}
		if purpose == "password_setup" {
			if _, err := tx.Exec(transactionContext, `
				INSERT INTO credentials (user_id, password_hash, password_changed_at, failed_attempts, locked_until, updated_at)
				VALUES ($1, $2, NOW(), 0, NULL, NOW())
				ON CONFLICT (user_id) DO UPDATE
				SET password_hash = EXCLUDED.password_hash,
				    password_changed_at = NOW(),
				    failed_attempts = 0,
				    locked_until = NULL,
				    updated_at = NOW()`, userID, passwordHash); err != nil {
				return err
			}
		} else {
			updated, err := tx.Exec(transactionContext, `UPDATE credentials SET password_hash = $2, password_changed_at = NOW(), failed_attempts = 0, locked_until = NULL, updated_at = NOW() WHERE user_id = $1`, userID, passwordHash)
			if err != nil {
				return err
			}
			if updated.RowsAffected() != 1 {
				return ports.ErrAuthTokenInvalid
			}
		}
		if _, err := tx.Exec(transactionContext, `UPDATE auth_action_tokens SET consumed_at = NOW() WHERE user_id = $1 AND purpose IN ('password_reset', 'password_setup') AND consumed_at IS NULL`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(transactionContext, `UPDATE users SET sessions_revoked_at = clock_timestamp(), updated_at = NOW() WHERE id = $1`, userID); err != nil {
			return err
		}
		auditAction := "auth.password_reset"
		if purpose == "password_setup" {
			auditAction = "auth.password_set"
		}
		_, err := tx.Exec(transactionContext, `INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, request_id, metadata) VALUES ($1, $4, 'user', $2, $3, '{}'::jsonb)`, fmt.Sprint(userID), fmt.Sprint(userID), ports.RequestID(transactionContext), auditAction)
		return err
	})
	return userID, err
}

func (r *AuthActionRepository) RevokeAuthToken(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `UPDATE auth_action_tokens SET consumed_at = NOW() WHERE token_hash = $1 AND consumed_at IS NULL`, tokenHash)
	return err
}
