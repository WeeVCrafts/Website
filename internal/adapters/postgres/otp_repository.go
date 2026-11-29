package postgres

import (
	"context"
	"crypto/subtle"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/ports"
)

type OTPRepository struct {
	pool *pgxpool.Pool
}

func NewOTPRepository(pool *pgxpool.Pool) *OTPRepository {
	return &OTPRepository{pool: pool}
}

func (r *OTPRepository) IssuePhoneOTP(ctx context.Context, phone, purpose, codeHash string, resendAfter, expiresAt time.Time) (int, error) {
	retryAfter := 0
	err := WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		// Serialize OTP requests per (phone, purpose) to prevent race bypasses.
		if _, err := tx.Exec(txCtx, `SELECT pg_advisory_xact_lock(hashtext($1 || ':' || $2))`, phone, purpose); err != nil {
			return err
		}

		var nextResend time.Time
		err := tx.QueryRow(txCtx, `
			SELECT resend_after
			FROM phone_otp_challenges
			WHERE phone = $1 AND purpose = $2 AND consumed_at IS NULL
			ORDER BY id DESC
			LIMIT 1`, phone, purpose).Scan(&nextResend)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			remaining := time.Until(nextResend)
			if remaining > 0 {
				retryAfter = int(math.Ceil(remaining.Seconds()))
				if retryAfter < 1 {
					retryAfter = 1
				}
				return ports.ErrOTPRateLimited
			}
		}

		var recentCount int
		if err := tx.QueryRow(txCtx, `
			SELECT COUNT(*)
			FROM phone_otp_challenges
			WHERE phone = $1 AND purpose = $2 AND created_at > NOW() - INTERVAL '15 minutes'`, phone, purpose).Scan(&recentCount); err != nil {
			return err
		}
		if recentCount >= 5 {
			retryAfter = 300
			return ports.ErrOTPRateLimited
		}

		_, err = tx.Exec(txCtx, `
			INSERT INTO phone_otp_challenges (phone, purpose, code_hash, resend_after, expires_at)
			VALUES ($1, $2, $3, $4, $5)`, phone, purpose, codeHash, resendAfter, expiresAt)
		return err
	})
	return retryAfter, err
}

func (r *OTPRepository) VerifyPhoneOTP(ctx context.Context, phone, purpose, codeHash, tokenHash string) error {
	var verificationErr error
	err := WithinTransaction(ctx, r.pool, func(txCtx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(txCtx, `SELECT pg_advisory_xact_lock(hashtext($1 || ':' || $2))`, phone, purpose); err != nil {
			return err
		}
		var challengeID int64
		var storedHash string
		var attempts, maxAttempts int
		var expiresAt time.Time
		err := tx.QueryRow(txCtx, `
			SELECT id, code_hash, attempts, max_attempts, expires_at
			FROM phone_otp_challenges
			WHERE phone = $1 AND purpose = $2 AND consumed_at IS NULL
			ORDER BY id DESC
			LIMIT 1
			FOR UPDATE`, phone, purpose).Scan(&challengeID, &storedHash, &attempts, &maxAttempts, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrOTPExpired
		}
		if err != nil {
			return err
		}
		if !expiresAt.After(time.Now()) {
			return ports.ErrOTPExpired
		}
		if attempts >= maxAttempts {
			return ports.ErrOTPTooManyAttempts
		}
		if subtle.ConstantTimeCompare([]byte(storedHash), []byte(codeHash)) != 1 {
			if _, updErr := tx.Exec(txCtx, `UPDATE phone_otp_challenges SET attempts = attempts + 1 WHERE id = $1`, challengeID); updErr != nil {
				return updErr
			}
			verificationErr = ports.ErrOTPInvalid
			if attempts+1 >= maxAttempts {
				verificationErr = ports.ErrOTPTooManyAttempts
			}
			return nil
		}
		_, err = tx.Exec(txCtx, `
			UPDATE phone_otp_challenges
			SET verified_at = NOW(), token_hash = $2
			WHERE id = $1`, challengeID, tokenHash)
		return err
	})
	if err != nil {
		return err
	}
	return verificationErr
}

var _ ports.OTPRepository = (*OTPRepository)(nil)
