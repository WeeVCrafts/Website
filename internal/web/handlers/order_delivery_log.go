package handlers

import (
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"net/http"
)

func (h *LivePortalHandler) orderDeliveryLog(r *http.Request, p *viewmodels.AdminPage) {
	p.WhatsAppLog = []viewmodels.OrderDeliveryRow{}
	rows, err := h.query(r, `
 SELECT to_char(updated_at AT TIME ZONE 'Asia/Kolkata','DD Mon YYYY HH24:MI'),reference,role_slug,update_label,
 CASE WHEN delivery_status<>'' THEN delivery_status WHEN status='queued' AND retry_at IS NOT NULL THEN 'Retry scheduled'
 WHEN status='accepted' THEN 'Awaiting receipt' ELSE status END,
 CASE WHEN delivery_status='failed' THEN CASE provider_error_code
 WHEN '131049' THEN '131049 · Meta delivery limit. Check email before contacting the recipient.'
 WHEN '132001' THEN '132001 · Check template approval and language.'
 ELSE 'Provider delivery failed. Check provider logs.' END
 WHEN status='uncertain' THEN 'Check provider logs before any resend.'
 WHEN status='rejected' THEN 'Provider rejected request.'
 WHEN status='skipped' THEN replace(outcome_reason,'_',' ') ELSE '' END
 FROM transactional_whatsapp WHERE category='order' ORDER BY updated_at DESC,id DESC LIMIT 50`)
	if err != nil {
		p.WhatsAppUnavailable = true
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item viewmodels.OrderDeliveryRow
		if rows.Scan(&item.Time, &item.Reference, &item.Recipient, &item.Event, &item.Status, &item.Reason) != nil {
			p.WhatsAppUnavailable = true
			return
		}
		p.WhatsAppLog = append(p.WhatsAppLog, item)
	}
	p.WhatsAppUnavailable = rows.Err() != nil
}
