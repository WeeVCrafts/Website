package metrics

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
)

// Only hosted project endpoints are supported. Never fall back to ambient SENTRY_DSN.
var ingestDSN = regexp.MustCompile(`^https://[a-zA-Z0-9]+@o[0-9]+\.ingest(\.[a-z]{2})?\.sentry\.io/[0-9]+$`)
var releaseID = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// EnableErrors is called once during startup, before requests are accepted.
// The error hook receives no request, body, recovered value or account information.
func (m *HTTPMetrics) EnableErrors(dsn, environment, release string) (func(), error) {
	noop := func() {}
	if dsn == "" {
		return noop, nil
	}
	if !ingestDSN.MatchString(dsn) {
		return noop, fmt.Errorf("invalid backend monitoring destination")
	}
	switch environment {
	case "production", "staging", "development", "test":
	default:
		return noop, fmt.Errorf("unknown monitoring environment")
	}
	if !releaseID.MatchString(release) {
		release = "unknown"
	}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn: dsn, Environment: environment, Release: release, Integrations: func(_ []sentry.Integration) []sentry.Integration { return nil },
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			// Reconstruct the envelope to exclude SDK enrichment, including server name.
			return &sentry.Event{EventID: event.EventID, Timestamp: event.Timestamp, Level: sentry.LevelError, Platform: "go", Environment: environment, Release: release, Tags: event.Tags, Exception: event.Exception, Fingerprint: event.Fingerprint}
		},
	})
	if err != nil {
		return noop, fmt.Errorf("backend monitoring unavailable")
	}
	send := func(e *sentry.Event) { client.CaptureEvent(e, nil, nil) }
	m.report = errorReporter(send)
	m.reportWorker = reconciliationReporter(send)
	m.reportWhatsApp = whatsAppReporter(send)
	return func() { client.Flush(1500 * time.Millisecond) }, nil
}

func errorReporter(send func(*sentry.Event)) func(int, int, bool) {
	var mu sync.Mutex
	var last [len(httpGroups)][2]time.Time
	return func(group, status int, panicked bool) {
		// Monitoring failure must never replace the application's response or panic.
		defer func() { _ = recover() }()
		kind, index := "ServerError", 0
		if panicked {
			kind, index = "HandlerPanic", 1
		}
		mu.Lock()
		if time.Since(last[group][index]) < time.Minute {
			mu.Unlock()
			return
		}
		last[group][index] = time.Now()
		mu.Unlock()
		name := httpGroups[group]
		exception := sentry.Exception{Type: kind, Value: name}
		if panicked {
			stack := sentry.NewStacktrace()
			if stack != nil {
				for i, f := range stack.Frames {
					stack.Frames[i] = sentry.Frame{Function: f.Function, Module: f.Module, Filename: filepath.Base(f.Filename), Lineno: f.Lineno, InApp: f.InApp}
				}
				exception.Stacktrace = stack
			}
		}
		send(&sentry.Event{Tags: map[string]string{"route": name, "service": "backend", "status": fmt.Sprint(status)}, Fingerprint: []string{name, kind}, Exception: []sentry.Exception{exception}})
	}
}

// ReportReconciliationFailure has no argument for provider errors or payment identifiers.
func (m *HTTPMetrics) ReportReconciliationFailure(refund bool) {
	if m.reportWorker != nil {
		m.reportWorker(refund)
	}
}

func reconciliationReporter(send func(*sentry.Event)) func(bool) {
	var mu sync.Mutex
	last := map[bool]time.Time{}
	return func(refund bool) {
		defer func() { _ = recover() }()
		mu.Lock()
		if time.Since(last[refund]) < 5*time.Minute {
			mu.Unlock()
			return
		}
		last[refund] = time.Now()
		mu.Unlock()
		job := "payment-reconciliation"
		if refund {
			job = "refund-reconciliation"
		}
		send(&sentry.Event{Tags: map[string]string{"service": "worker", "job": job}, Fingerprint: []string{job}, Exception: []sentry.Exception{{Type: "ReconciliationFailure", Value: job}}})
	}
}

// ReportWhatsAppFailure deliberately accepts no message or provider data.
func (m *HTTPMetrics) ReportWhatsAppFailure() {
	if m.reportWhatsApp != nil {
		m.reportWhatsApp()
	}
}

func whatsAppReporter(send func(*sentry.Event)) func() {
	var mu sync.Mutex
	var last time.Time
	return func() {
		defer func() { _ = recover() }()
		mu.Lock()
		if time.Since(last) < 5*time.Minute {
			mu.Unlock()
			return
		}
		last = time.Now()
		mu.Unlock()
		const job = "whatsapp-notifications"
		send(&sentry.Event{Tags: map[string]string{"service": "worker", "job": job}, Fingerprint: []string{job}, Exception: []sentry.Exception{{Type: "WhatsAppDeliveryFailure", Value: "Check delivery queue"}}})
	}
}
