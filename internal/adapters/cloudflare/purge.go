package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Purger issues best-effort Cloudflare cache-tag invalidations without blocking
// origin writes when external credentials are absent or Cloudflare is unreachable.
type Purger struct {
	zoneID   string
	apiToken string
	client   *http.Client
}

func NewPurger(zoneID, apiToken string) *Purger {
	zoneID = strings.TrimSpace(zoneID)
	apiToken = strings.TrimSpace(apiToken)
	if zoneID == "" || apiToken == "" {
		return nil
	}
	return &Purger{
		zoneID:   zoneID,
		apiToken: apiToken,
		client:   &http.Client{Timeout: 5 * time.Second},
	}
}

func (p *Purger) PurgeTagsAsync(tags ...string) {
	if p == nil || len(tags) == 0 {
		return
	}
	filtered := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" {
			filtered = append(filtered, tag)
		}
	}
	if len(filtered) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := p.PurgeTags(ctx, filtered...); err != nil {
			slog.Warn("cloudflare cache tag purge failed", "error", err)
		}
	}()
}

func (p *Purger) PurgeTags(ctx context.Context, tags ...string) error {
	if p == nil || len(tags) == 0 {
		return nil
	}
	payload, err := json.Marshal(struct {
		Tags []string `json:"tags"`
	}{Tags: tags})
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("https://api.cloudflare.com/client/v4/zones/%s/purge_cache", p.zoneID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("cloudflare purge status %d", resp.StatusCode)
	}
	return nil
}
