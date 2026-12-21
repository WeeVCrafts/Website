package postgres

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wecratfs/commerce/internal/ports"
)

// Observed on-time performance breaks price ties only. Never add a surcharge
// or extend promised transit to improve the score. Unknown data stays neutral.
type courierHistory struct {
	pool   *pgxpool.Pool
	mu     sync.Mutex
	next   time.Time
	scores map[string]int
}

func (h *courierHistory) snapshot(ctx context.Context) map[string]int {
	if h.pool == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Now().Before(h.next) {
		return h.scores
	}
	h.next = time.Now().Add(time.Minute)
	ctx, cancel := context.WithTimeout(ctx, 75*time.Millisecond)
	defer cancel()
	rows, err := h.pool.Query(ctx, `SELECT courier,floor(100*sum(on_time_count)/nullif(sum(edd_tracked_count),0))::int
 FROM mv_courier_lane_metrics WHERE courier<>'Unassigned' GROUP BY courier HAVING sum(edd_tracked_count)>=30`)
	if err != nil {
		return h.scores
	}
	defer rows.Close()
	scores := map[string]int{}
	for rows.Next() {
		var name string
		var score int
		if err = rows.Scan(&name, &score); err != nil {
			return h.scores
		}
		scores[name] = score
	}
	if rows.Err() == nil {
		h.scores = scores
		h.next = time.Now().Add(15 * time.Minute)
	}
	return h.scores
}

func preferCourier(a, b ports.CourierOption, scores map[string]int) bool {
	if a.RateCents == b.RateCents && transitDays(a) == transitDays(b) {
		left, knownLeft := scores[a.Name]
		right, knownRight := scores[b.Name]
		if knownLeft && knownRight && left != right {
			return left > right
		}
	}
	return checkoutCourierLess(a, b)
}
