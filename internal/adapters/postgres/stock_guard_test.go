package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

func TestStaleStockRejectedBeforeWrites(t *testing.T) {
	expected := 7
	change := commerce.InventoryAdjustment{ExpectedAvailable: &expected, Delta: 1}
	if err := writeInventoryAdjustment(context.Background(), nil, 1, 1, change, 5, 2); !errors.Is(err, ports.ErrDraftStockConflict) {
		t.Fatalf("stale adjustment returned %v", err)
	}
}
