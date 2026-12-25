package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/ports"
)

func (r *MarketplaceRepository) SendNotificationEmail(ctx context.Context, id int64, sender ports.EmailSender, publicURL string) error {
	if sender == nil {
		return nil
	}
	var message ports.EmailMessage
	var path, eventType, courier, awb string
	err := r.pool.QueryRow(ctx, `
		SELECT u.email,u.display_name,n.title,n.body,n.link_url,n.created_at,n.event_type,
		       COALESCE(p.courier,''),COALESCE(p.awb,'')
		FROM notifications n
		JOIN users u ON u.id=n.user_id AND u.status='active'
		LEFT JOIN marketplace_packages p ON p.id=n.marketplace_package_id
		WHERE n.id=$1 AND marketplace_package_notice_current(n)
		AND (
			n.event_type IN (
				'fulfillment.shipped','fulfillment.delivered','fulfillment.delivered_seller','order.confirmed_by_seller','order.paid_seller','package.packed','package.shipped','package.in_transit',
				'package.out_for_delivery','package.delivered','package.delivered_seller',
				'package.ndr','package.rto','seller.acceptance_overdue','case.opened',
				'cancellation.requested','cancellation.completed','cancellation.rejected',
				'refund.pending','refund.processed',
				'seller.setup_submitted','seller.setup_approved','seller.setup_changes_requested','seller.application_approved',
				'package.booked_seller','order.delivered','fulfillment.daily_digest'
			)
			OR (n.kind='order' AND n.title IN (
				'New paid order','Package packed','Package shipped','Package in transit',
				'Package out for delivery','Package delivered','Delivery needs attention',
				'Package returning to seller','Order acceptance overdue',
				'Cancellation requested','Items cancelled','Cancellation needs review',
				'Refund pending','Refund processed'
			))
			OR (n.kind='account' AND n.title IN ('Seller details submitted','Seller details approved','Seller details changes requested'))
		)
		AND (n.event_type<>'package.booked_seller' OR (p.status<>'cancelled' AND p.pending_action<>'cancel'))
	`, id).Scan(&message.To, &message.DisplayName, &message.Subject, &message.Body, &path, &message.DeliveryQueuedAt, &eventType, &courier, &awb)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if (eventType == "fulfillment.daily_digest" && path == "/super-admin/fulfillment") ||
		(eventType == "seller.application_approved" && path == "/seller-admin") {
		message.DeliveryKind = message.Subject
		message.ActionURL = strings.TrimRight(publicURL, "/") + path
		message.IdempotencyKey = fmt.Sprintf("marketplace-notification-%d", id)
		return sender.Send(ctx, message)
	}
	if strings.HasPrefix(path, "/super-admin/fulfillment/reviews/") || strings.HasPrefix(path, "/seller-admin/setup?submission_id=") {
		message.WorkflowReference = path
		message.DeliveryKind = message.Subject
		message.ActionURL = strings.TrimRight(publicURL, "/") + path
		message.IdempotencyKey = fmt.Sprintf("marketplace-notification-%d", id)
		return sender.Send(ctx, message)
	}
	destination, err := url.ParseRequestURI(path)
	if err != nil || destination.Host != "" || destination.Fragment != "" {
		return ports.ErrInvalidState
	}
	for param := range destination.Query() {
		if param != "tab" && param != "case_id" {
			return ports.ErrInvalidState
		}
	}
	if tab := destination.Query().Get("tab"); tab != "" && tab != "returns" && tab != "packages" && tab != "support" {
		return ports.ErrInvalidState
	}
	orderPath := destination.Path
	for _, prefix := range []string{"/super-admin", "/seller-admin", "/admin"} {
		if trimmed, ok := strings.CutPrefix(orderPath, prefix); ok {
			orderPath = trimmed
			break
		}
	}
	orderPath, ok := strings.CutPrefix(orderPath, "/orders/")
	if !ok || strings.ContainsAny(orderPath, "?#\\") {
		return ports.ErrInvalidState
	}
	orderNumber, _, _ := strings.Cut(orderPath, "/")
	if orderNumber == "" {
		return ports.ErrInvalidState
	}
	if awb != "" && (eventType == "package.shipped" || eventType == "package.in_transit" || eventType == "package.out_for_delivery" || eventType == "package.ndr" || eventType == "package.rto" || eventType == "package.booked_seller") {
		if courier != "" {
			message.Body = fmt.Sprintf("%s\n\nCourier: %s\nTracking number (AWB): %s", message.Body, courier, awb)
		} else {
			message.Body = fmt.Sprintf("%s\n\nTracking number (AWB): %s", message.Body, awb)
		}
	}
	message.OrderNumber = orderNumber
	message.DeliveryKind = message.Subject
	message.ActionURL = strings.TrimRight(publicURL, "/") + path
	message.IdempotencyKey = fmt.Sprintf("marketplace-notification-%d", id)
	return sender.Send(ctx, message)
}
