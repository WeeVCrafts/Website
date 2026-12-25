package ports

import (
	"context"
	"time"
)

type WhatsAppJob struct {
	ProductSummary, ProductImage                                          string
	ID, UserID                                                            int64
	TemplateKey, Phone, Reference, Update, ActionPath, EventType, Details string
}

type WhatsAppResult struct {
	RetryAfter                        time.Duration
	Outcome, ProviderID, ProviderName string
}

type WhatsAppDeliveryEvent struct {
	ProviderName                        string
	ProviderMessageID, State, ErrorCode string
	At                                  time.Time
}

type WhatsAppDeliveryStore interface {
	RecordWhatsAppDeliveryEvent(context.Context, WhatsAppDeliveryEvent) error
}

type MetaWhatsAppTemplate struct {
	Name             string `json:"name"`
	Language         string `json:"language"`
	IncludeURLButton bool   `json:"include_url_button"`
	URLButtonMode    string `json:"url_button_mode,omitempty"`
	BodyParams       int    `json:"body_params,omitempty"`
}

type WhatsAppSender interface {
	SendTransactionalWhatsApp(context.Context, WhatsAppJob) (WhatsAppResult, error)
}

type WhatsAppStore interface {
	ClaimWhatsApp(context.Context) (WhatsAppJob, bool, error)
	FinishWhatsApp(context.Context, int64, WhatsAppResult) error
	SkipDisabledWhatsApp(context.Context, int) (int64, error)
}

type OpsAlert struct {
	CaseID      int64
	OrderNumber string
	Kind        string
	Reason      string
	ActionURL   string
	CreatedAt   time.Time
}

type OpsAlertSender interface {
	SendOpsAlert(context.Context, OpsAlert) error
}

type OpsAlertStore interface {
	LoadOpsAlert(context.Context, int64) (OpsAlert, bool, error)
}

// JobWakeNotifier triggers immediate worker processing over a transport such as
// Redis Streams/PubSub without making that transport authoritative.
type JobWakeNotifier interface {
	NotifyJob(ctx context.Context, jobID int64, kind string)
}
