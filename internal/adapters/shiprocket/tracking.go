package shiprocket

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

func (g *Gateway) TrackAWB(ctx context.Context, awb string) (ports.TrackingHistory, error) {
	var history ports.TrackingHistory
	awb = strings.TrimSpace(awb)
	if len(awb) < 3 || len(awb) > 120 {
		return history, ports.ErrShippingInput
	}
	var payload struct {
		TrackingData struct {
			TrackStatus int `json:"track_status"`
			ETD         string `json:"etd"`
			ShipmentTrack []struct {
				CurrentStatus string `json:"current_status"`
				ETD           string `json:"edd"`
			} `json:"shipment_track"`
			Activities []struct {
				Date     string `json:"date"`
				Status   string `json:"status"`
				SRStatus string `json:"sr-status-label"`
				Activity string `json:"activity"`
				Location string `json:"location"`
			} `json:"shipment_track_activities"`
		} `json:"tracking_data"`
	}
	if err := g.call(ctx, http.MethodGet, "/courier/track/awb/"+url.PathEscape(awb), nil, &payload); err != nil {
		return history, err
	}
	etdRaw := strings.TrimSpace(payload.TrackingData.ETD)
	if etdRaw == "" && len(payload.TrackingData.ShipmentTrack) > 0 {
		etdRaw = strings.TrimSpace(payload.TrackingData.ShipmentTrack[0].ETD)
	}
	if etd := parseShiprocketTime(etdRaw); etd != nil {
		history.EstimatedDeliveryAt = etd
	}
	if len(payload.TrackingData.ShipmentTrack) > 0 {
		history.CurrentStatus = strings.TrimSpace(payload.TrackingData.ShipmentTrack[0].CurrentStatus)
	}
	for _, a := range payload.TrackingData.Activities {
		scanned := parseShiprocketTime(a.Date)
		if scanned == nil {
			continue
		}
		status := strings.TrimSpace(a.SRStatus)
		if status == "" {
			status = strings.TrimSpace(a.Status)
		}
		history.Scans = append(history.Scans, ports.TrackingScan{
			ScannedAt: *scanned,
			Location:  strings.TrimSpace(a.Location),
			Activity:  strings.TrimSpace(a.Activity),
			Status:    status,
		})
	}
	return history, nil
}

func parseShiprocketTime(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0000-00-00 00:00:00" {
		return nil
	}
	ist := time.FixedZone("IST", 19800)
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	} {
		if t, err := time.ParseInLocation(layout, raw, ist); err == nil {
			return &t
		}
	}
	return nil
}
