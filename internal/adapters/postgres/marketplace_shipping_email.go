package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func queueSellerBookingEmail(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, `WITH notice AS (
		INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key,marketplace_package_id)
		SELECT s.owner_user_id,'order','package.booked_seller','Courier pickup booked',
		       'Pickup '||p.pickup_reference||' is booked for order '||o.order_number||'. Open Packages to print the shipping label and prepare the parcel for handover.',
		       '/seller-admin/orders/'||o.order_number||'?tab=packages','seller-pkg:'||p.id||':booked',p.id
		FROM marketplace_packages p JOIN sellers s ON s.id=p.seller_id JOIN orders o ON o.id=p.order_id
		WHERE p.id=$1 AND p.awb<>'' AND p.label_url<>'' AND p.pickup_reference<>''
		AND NOT EXISTS(SELECT 1 FROM marketplace_package_items pi JOIN marketplace_cancellations mc ON mc.order_item_id=pi.order_item_id
			WHERE pi.package_id=p.id AND mc.status='requested')
		ON CONFLICT(user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING RETURNING id
	) SELECT marketplace_enqueue('transactional_email',id,'notification-email:'||id) FROM notice`, id)
	return err
}

func queueOrderDeliveredEmail(ctx context.Context, tx pgx.Tx, order int64) error {
	_, err := tx.Exec(ctx, `WITH notice AS (
		INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key)
		SELECT user_id,'order','order.delivered','Order delivered','All parcels for order '||order_number||' have been delivered.',
		       '/orders/'||order_number||'?tab=packages','order:'||id||':all-delivered'
		FROM orders WHERE id=$1 AND lifecycle_status='completed' AND status='delivered'
		AND EXISTS(SELECT 1 FROM marketplace_packages WHERE order_id=orders.id AND packing_plan_index IS NOT NULL)
		AND NOT EXISTS(SELECT 1 FROM marketplace_packages WHERE order_id=orders.id AND replacement_claim_id IS NULL AND status NOT IN ('delivered','cancelled'))
		ON CONFLICT(user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING RETURNING id
	) SELECT marketplace_enqueue('transactional_email',id,'notification-email:'||id) FROM notice`, order)
	return err
}

func queueShippingDigest(ctx context.Context, tx pgx.Tx) error {
	// Summarize the previous completed Indian business day. The source key
	// allows any maintenance worker to catch up without sending twice.
	_, err := tx.Exec(ctx, `WITH boundary AS (
		SELECT ((now() AT TIME ZONE 'Asia/Kolkata')::date-1) AS day
	), business_window AS (
		SELECT day, (day::timestamp AT TIME ZONE 'Asia/Kolkata') AS starts,
		       ((day+1)::timestamp AT TIME ZONE 'Asia/Kolkata') AS ends FROM boundary
	), quantities AS (
		SELECT day,
		       (SELECT count(*) FROM payment_attempts p WHERE p.status IN ('captured','funded') AND p.updated_at>=starts AND p.updated_at<ends) AS paid,
		       (SELECT count(*) FROM marketplace_history h WHERE h.system='shipment' AND h.to_status='picked_up' AND h.created_at>=starts AND h.created_at<ends) AS handovers,
		       (SELECT count(*) FROM marketplace_packages p WHERE p.delivered_at>=starts AND p.delivered_at<ends) AS delivered,
		       (SELECT count(*) FROM marketplace_cases c WHERE c.status='open') AS exceptions
		FROM business_window
	), notice AS (
		INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key)
		SELECT u.id,'system','fulfillment.daily_digest','Daily fulfillment summary',
		       'India business date '||q.day||'. Paid orders: '||q.paid||'. Parcels picked up: '||q.handovers||
		       '. Parcels delivered: '||q.delivered||'. Open fulfillment exceptions: '||q.exceptions||'.',
		       '/super-admin/fulfillment','fulfillment-digest:'||q.day
		FROM users u JOIN user_roles ur ON ur.user_id=u.id AND ur.role_slug='super_admin' CROSS JOIN quantities q
		WHERE u.status='active' AND (q.paid+q.handovers+q.delivered)>0
		ON CONFLICT(user_id,source_key) WHERE source_key IS NOT NULL DO NOTHING RETURNING id
	) SELECT marketplace_enqueue('transactional_email',id,'notification-email:'||id) FROM notice`)
	return err
}
