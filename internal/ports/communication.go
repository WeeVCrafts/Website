package ports

import (
	"context"
	"time"
)

type WhatsAppJob struct {
	ID, UserID                                        int64
	TemplateKey, Phone, Reference, Update, ActionPath string
}

type WhatsAppResult struct {
	Outcome, ProviderID string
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
