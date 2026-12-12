package communication

import (
	"context"
	"errors"
	"time"

	"github.com/wecratfs/commerce/internal/ports"
)

type WhatsAppProcessor struct {
	Store  ports.WhatsAppStore
	Sender ports.WhatsAppSender
}

func (p *WhatsAppProcessor) Process(ctx context.Context, limit int) (int, error) {
	if p.Sender == nil {
		if p.Store == nil {
			return 0, nil
		}
		skipped, err := p.Store.SkipDisabledWhatsApp(ctx, 100)
		return int(skipped), err
	}
	if p.Store == nil {
		return 0, errors.New("WhatsApp delivery store unavailable")
	}
	if limit < 1 || limit > 20 {
		limit = 5
	}
	completed := 0
	var firstErr error
	for i := 0; i < limit; i++ {
		if ctx.Err() != nil {
			return completed, ctx.Err()
		}
		job, claimed, err := p.Store.ClaimWhatsApp(ctx)
		if err != nil {
			return completed, err
		}
		if !claimed {
			break
		}
		sendCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		result, sendErr := p.Sender.SendTransactionalWhatsApp(sendCtx, job)
		cancel()
		if result.Outcome != "accepted" && result.Outcome != "rejected" && result.Outcome != "skipped" {
			result.Outcome = "uncertain"
		}
		finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = p.Store.FinishWhatsApp(finishCtx, job.ID, result)
		finishCancel()
		if err != nil {
			return completed, errors.New("WhatsApp result persistence requires reconciliation")
		}
		if sendErr != nil && firstErr == nil {
			firstErr = errors.New("WhatsApp delivery requires operator review")
		}
		completed++
	}
	return completed, firstErr
}

type OpsAlertProcessor struct {
	Store  ports.OpsAlertStore
	Sender ports.OpsAlertSender
}

func (p *OpsAlertProcessor) ProcessCase(ctx context.Context, caseID int64) error {
	if p.Sender == nil || p.Store == nil || caseID <= 0 {
		return nil
	}
	alert, found, err := p.Store.LoadOpsAlert(ctx, caseID)
	if err != nil || !found {
		return err
	}
	return p.Sender.SendOpsAlert(ctx, alert)
}
