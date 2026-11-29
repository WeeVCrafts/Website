package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

func TestPhoneOTPSavesFailedAttempt(t *testing.T) {
	pool := openIntegrationPool(t)
	repo := NewOTPRepository(pool)
	ctx := t.Context()
	phone := fmt.Sprintf("audit-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM phone_otp_challenges WHERE phone=$1", phone)
	})
	now := time.Now()
	if _, err := repo.IssuePhoneOTP(ctx, phone, "register", "test-code-hash", now.Add(time.Minute), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if err := repo.VerifyPhoneOTP(ctx, phone, "register", "different-code-hash", "test-token-hash"); !errors.Is(err, ports.ErrOTPInvalid) {
		t.Fatalf("expected invalid OTP, got %v", err)
	}
	var attempts int
	if err := pool.QueryRow(ctx, "SELECT attempts FROM phone_otp_challenges WHERE phone=$1", phone).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 {
		t.Fatalf("failed attempts stored = %d, want 1", attempts)
	}
}
