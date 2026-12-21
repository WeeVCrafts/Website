// Package observability records aggregate operational signals only. No customer,
// shipment, payment, address, raw error or request fields enter the counters.
package observability

import (
	"errors"
	"log/slog"

	"github.com/wecratfs/commerce/internal/ports"
	"sync/atomic"
	"time"
)

type Event uint8

const (
	WebQuote Event = iota
	MobileQuote
	MobileScreen
	FreightImport
	BookingAttempt
	PackingSave
)

var labels = [...]string{"Web quotes", "Mobile quotes", "Mobile workspace errors", "Freight imports", "Booking attempts", "Packing updates"}
var counters [len(labels)]struct {
	attempts, failures, lastLog atomic.Int64
	last                        atomic.Pointer[issue]
}
var started = time.Now().UTC().Format(time.RFC3339)

type issue struct{ reason, at string }

// Only these fixed descriptions can appear in the dashboard or logs.
func classify(event Event, err error) string {
	switch {
	case event == MobileScreen:
		return "Workspace failed to render"
	case errors.Is(err, ports.ErrShippingParcelMissing):
		return "Missing or oversized parcel"
	case errors.Is(err, ports.ErrPackingLimit):
		return "Packing quantity limit"
	case errors.Is(err, ports.ErrShippingUnavailable):
		return "Provider unavailable"
	case errors.Is(err, ports.ErrShippingRejected):
		return "Provider rejected request"
	case errors.Is(err, ports.ErrShippingPending):
		return "Awaiting provider confirmation"
	case errors.Is(err, ports.ErrCheckoutCourierChanged):
		return "Courier rate or transit changed"
	case errors.Is(err, ports.ErrQuoteChanged):
		return "Quote changed"
	case errors.Is(err, ports.ErrDeliveryUnavailable):
		return "Destination unavailable"
	case errors.Is(err, ports.ErrShippingInput) && event == FreightImport:
		return "Statement validation or matching failed"
	case errors.Is(err, ports.ErrShippingInput):
		return "Invalid measurements or pickup"
	case errors.Is(err, ports.ErrForbidden):
		return "Permission denied"
	default:
		return "Other request failure"
	}
}

func Observe(event Event, err error) {
	if int(event) >= len(labels) {
		return
	}
	c := &counters[event]
	c.attempts.Add(1)
	if err == nil && event != MobileScreen {
		return
	}
	count := c.failures.Add(1)
	// Cap log volume independently per event. Do not stringify application errors.
	stamp := time.Now().UTC()
	reason := classify(event, err)
	c.last.Store(&issue{reason, stamp.Format(time.RFC3339)})
	now := stamp.Unix()
	last := c.lastLog.Load()
	if now-last >= 60 && c.lastLog.CompareAndSwap(last, now) {
		slog.Warn("shipping_activity", "operation", labels[event], "reason", reason, "failures_since_start", count)
	}
}

func Snapshot() (string, []ports.ShippingSignal) {
	rows := make([]ports.ShippingSignal, 0, len(labels))
	for i, label := range labels {
		c := &counters[i]
		failures := c.failures.Load()
		row := ports.ShippingSignal{Name: label, Attempts: c.attempts.Load(), Failures: failures}
		if last := c.last.Load(); last != nil {
			row.LastIssue = last.reason
			row.LastIssueAt = last.at
		}
		rows = append(rows, row)
	}
	return started, rows
}
