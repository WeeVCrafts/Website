package mobileapi

import (
	"github.com/wecratfs/commerce/internal/adapters/postgres"
	"testing"
	"time"
)

func TestCheckoutReadyRequiresFreshUnblockedSnapshot(t *testing.T) {
	now := time.Unix(100, 0)
	h := postgres.CheckoutHealth{Enabled: true, ValidUntil: now.Add(time.Minute)}
	if !checkoutReady(h, true, true, now) {
		t.Fatal("valid snapshot rejected")
	}
	if checkoutReady(h, false, true, now) || checkoutReady(h, true, false, now) || checkoutReady(h, true, true, h.ValidUntil) {
		t.Fatal("missing prerequisite allowed")
	}
	h.Paused = true
	if checkoutReady(h, true, true, now) {
		t.Fatal("pause ignored")
	}
	h.Paused = false
	h.Blockers = []string{"unchecked"}
	if checkoutReady(h, true, true, now) {
		t.Fatal("blocker ignored")
	}
}
