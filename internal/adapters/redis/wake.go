package redis

import (
	"context"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

const MarketplaceJobStream = "weevcrafts:marketplace:jobs"

type JobWakeNotifier struct {
	client *redisclient.Client
}

func NewJobWakeNotifier(client *redisclient.Client) *JobWakeNotifier {
	return &JobWakeNotifier{client: client}
}

func (n *JobWakeNotifier) NotifyJob(ctx context.Context, jobID int64, _ string) {
	if n == nil || n.client == nil || jobID <= 0 {
		return
	}
	wakeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_ = n.client.XAdd(wakeCtx, &redisclient.XAddArgs{
		Stream: MarketplaceJobStream,
		MaxLen: 10000,
		Approx: true,
		Values: map[string]any{"job_id": jobID},
	}).Err()
}
