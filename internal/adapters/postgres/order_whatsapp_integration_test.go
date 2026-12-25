package postgres

import (
	"fmt"
	"github.com/wecratfs/commerce/internal/ports"
	"strings"
	"testing"
	"time"
)

func TestWhatsAppOrderLifecycleAndSellerIsolation(t *testing.T) {
	x := newMarketplaceFixtureWithPool(t, isolatedRolePool(t, false))
	x.capture(t)
	ctx := t.Context()
	buyer, owner := x.f.userIDs[0], x.f.ownerID
	repo := NewWhatsAppRepository(x.pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := x.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE users SET phone='+919876500010' WHERE id=$1", buyer)
	exec("UPDATE users SET phone='+919876500020' WHERE id=$1", owner)
	exec("UPDATE products SET image_url='/media/products/111' WHERE seller_id=$1", x.seller)
	exec("UPDATE product_variants SET name='Indigo' WHERE id=$1", x.f.variantID)
	other := newCommerceFixture(t, x.pool, 1, 10)
	exec(`INSERT INTO order_items(order_id,variant_id,product_name,sku,unit_price_cents,quantity,line_total_cents,seller_id)
 SELECT $1,v.id,'Other store item',v.sku,1000,1,1000,p.seller_id FROM product_variants v JOIN products p ON p.id=v.product_id WHERE v.id=$2`, x.order.ID, other.variantID)
	items, err := readOrderItems(ctx, x.pool, x.order.ID, x.seller)
	if err != nil || len(items) != 1 || !strings.Contains(items[0].Name, "Indigo") || items[0].Image != "/media/products/111" {
		t.Fatalf("seller summary scope %v %v", items, err)
	}
	view, err := NewMarketplaceRepository(x.pool).View(ctx, owner, x.order.OrderNumber)
	if err != nil || len(view.Lines) != 1 || view.Lines[0].Image != items[0].Image || view.Lines[0].Name != items[0].Name {
		t.Fatalf("seller workspace scope %d %v", len(view.Lines), err)
	}
	next := func(event string, user int64) ports.WhatsAppJob {
		t.Helper()
		j, ok, err := repo.ClaimWhatsApp(ctx)
		if err != nil || !ok || j.EventType != event || j.UserID != user {
			t.Fatalf("expected %s for %d got %s %d %v", event, user, j.EventType, j.UserID, err)
		}
		if !strings.Contains(j.ProductSummary, "Indigo") || j.ProductImage != "/media/products/111" || strings.Contains(j.ProductSummary, "Other store item") != (event == "order.paid") {
			t.Fatalf("incorrect product scope %s: %q %q", event, j.ProductSummary, j.ProductImage)
		}
		return j
	}
	finish := func(j ports.WhatsAppJob) {
		t.Helper()
		if err := repo.FinishWhatsApp(ctx, j.ID, ports.WhatsAppResult{ProviderName: "msg91", ProviderID: fmt.Sprint(j.ID), Outcome: "accepted"}); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO notifications(user_id,kind,event_type,title,body,link_url)VALUES($1,'order','order.paid','Order confirmed','Payment confirmed',$2)`, buyer, "/orders/"+x.order.OrderNumber)
	finish(next("order.paid", buyer))
	if err := x.repo.NotifySellers(ctx, x.order.ID); err != nil {
		t.Fatal(err)
	}
	sellerJob := next("order.paid_seller", owner)
	if err := repo.FinishWhatsApp(ctx, sellerJob.ID, ports.WhatsAppResult{ProviderName: "msg91", Outcome: "rejected", RetryAfter: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := repo.ClaimWhatsApp(ctx); ok || err != nil {
		t.Fatal("early retry", err)
	}
	exec("UPDATE transactional_whatsapp SET retry_at=now()-interval '1 second' WHERE id=$1", sellerJob.ID)
	finish(next("order.paid_seller", owner))
	exec("UPDATE seller_fulfillments SET lifecycle_status='accepted' WHERE order_id=$1 AND seller_id=$2", x.order.ID, x.seller)
	accepted := next("order.confirmed_by_seller", buyer)
	finish(accepted)
	for range 2 {
		if err := repo.RecordWhatsAppDeliveryEvent(ctx, ports.WhatsAppDeliveryEvent{ProviderName: "msg91", ProviderMessageID: fmt.Sprint(accepted.ID), State: "failed", ErrorCode: "131049"}); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM marketplace_jobs j JOIN transactional_whatsapp w ON j.resource_id=w.notification_id WHERE w.id=$1 AND j.kind='transactional_email' AND w.delivery_status='failed' AND w.provider_error_code='131049'`, accepted.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("email count %d err %v", count, err)
	}
	exec(`INSERT INTO marketplace_cancellations(order_id,order_item_id,quantity,reason,request_key,requested_by)
 SELECT order_id,id,1,'QA cancellation','test-cancel',$3 FROM order_items WHERE order_id=$1 AND seller_id=$2`, x.order.ID, x.seller, buyer)
	exec("UPDATE marketplace_cancellations SET status='completed' WHERE request_key='test-cancel'")
	for _, u := range []int64{buyer, owner} {
		j := next("cancellation.completed", u)
		if !strings.HasPrefix(j.ProductSummary, "1 ×") {
			t.Fatal(j.ProductSummary)
		}
		finish(j)
	}
	var pkg int64
	if err := x.pool.QueryRow(ctx, `INSERT INTO marketplace_packages(order_id,seller_id,reference,pickup_location,weight_grams,length_cm,width_cm,height_cm,requested_by,delivery_method,status)
 VALUES($1,$2,'QA-SHIP','Studio',500,10,10,10,$3,'manual','pickup_scheduled') RETURNING id`, x.order.ID, x.seller, owner).Scan(&pkg); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO marketplace_package_items(package_id,order_item_id,quantity) SELECT $1,id,2 FROM order_items WHERE order_id=$2 AND seller_id=$3`, pkg, x.order.ID, x.seller)
	exec("UPDATE marketplace_packages SET status='picked_up' WHERE id=$1", pkg)
	shipped := next("package.shipped", buyer)
	if !strings.HasPrefix(shipped.ProductSummary, "2 ×") {
		t.Fatal(shipped.ProductSummary)
	}
	finish(shipped)
	exec("UPDATE marketplace_packages SET status='delivered' WHERE id=$1", pkg)
	finish(next("package.delivered", buyer))
	finish(next("package.delivered_seller", owner))
	exec(`INSERT INTO notifications(user_id,kind,event_type,title,body,link_url,source_key)VALUES($1,'order','fulfillment.shipped','Order shipped','Order shipped',$2,$3)`, buyer, "/orders/"+x.order.OrderNumber, fmt.Sprintf("fulfillment:%d:%d:4", x.order.ID, x.seller))
	finish(next("fulfillment.shipped", buyer))
	if _, ok, err := repo.ClaimWhatsApp(ctx); ok || err != nil {
		t.Fatal("unexpected extra notice", err)
	}
}

func TestWhatsAppFirstCourierScan(t *testing.T) {
	x := newMarketplaceFixtureWithPool(t, isolatedRolePool(t, false))
	x.capture(t)
	ctx := t.Context()
	for _, pickup := range []bool{false, true} {
		var pkg int64
		if err := x.pool.QueryRow(ctx, `INSERT INTO marketplace_packages(order_id,seller_id,reference,pickup_location,weight_grams,length_cm,width_cm,height_cm,requested_by,delivery_method,status)
 VALUES($1,$2,$3,'Studio',500,10,10,10,$4,'shiprocket','pickup_scheduled') RETURNING id`, x.order.ID, x.seller, fmt.Sprintf("QA-TRANSIT-%t", pickup), x.f.ownerID).Scan(&pkg); err != nil {
			t.Fatal(err)
		}
		scans := []string{"in_transit", "in_transit"}
		if pickup {
			scans = append([]string{"picked_up"}, scans...)
		}
		for _, state := range scans {
			if _, err := x.pool.Exec(ctx, "UPDATE marketplace_packages SET status=$2 WHERE id=$1", pkg, state); err != nil {
				t.Fatal(err)
			}
		}
		var count int
		if err := x.pool.QueryRow(ctx, `SELECT count(*) FROM transactional_whatsapp w JOIN notifications n ON w.notification_id=n.id WHERE n.marketplace_package_id=$1 AND w.user_id=$2 AND w.event_type IN ('package.shipped','package.dispatched')`, pkg, x.f.userIDs[0]).Scan(&count); err != nil || count != 1 {
			t.Fatalf("pickup=%t customer notices=%d %v", pickup, count, err)
		}
	}
}
