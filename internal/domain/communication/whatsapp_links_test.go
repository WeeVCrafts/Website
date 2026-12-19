package communication

import "testing"

func TestSanitizeTemplateText(t *testing.T) {
	got, ok := SanitizeTemplateText("  Courier:   Delhivery     AWB 12345  ", 80)
	if !ok || got != "Courier: Delhivery AWB 12345" {
		t.Fatalf("unexpected sanitized string: %q ok=%v", got, ok)
	}
	for _, bad := range []string{"", "   ", "hello\nworld", "hello\tworld", "hello\x00world", "a\rb"} {
		if _, ok := SanitizeTemplateText(bad, 80); ok {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}
	utf8Got, ok := SanitizeTemplateText("Refund ₹1,450.00 confirmed", 10)
	if !ok || utf8Got != "Refund ₹1," {
		t.Fatalf("expected rune-safe truncation, got %q ok=%v", utf8Got, ok)
	}
}

func TestWhatsAppGoSlugAndResolveRoundTrip(t *testing.T) {
	cases := []struct {
		name, key, event, ref, action, wantSlug, wantTarget string
	}{
		{"buyer paid", "customer_order", "order.paid", "WC-101", "/orders/WC-101", "o-WC-101", "/orders/WC-101"},
		{"buyer seller confirmed", "customer_order", "order.confirmed_by_seller", "WC-101", "/orders/WC-101", "o-WC-101", "/orders/WC-101"},
		{"buyer shipped", "customer_order", "package.shipped", "WC-101", "/orders/WC-101?tab=packages", "op-WC-101", "/orders/WC-101?tab=packages"},
		{"buyer delivered", "customer_order", "package.delivered", "WC-101", "/orders/WC-101/fulfillment", "ot-WC-101", "/orders/WC-101?tab=returns&task=new"},
		{"buyer review prompt", "customer_order", "order.review_prompt", "WC-101", "/account/reviews", "c-reviews", "/account/reviews"},
		{"buyer refund", "customer_order", "refund.processed", "WC-101", "/orders/WC-101?tab=returns", "or-WC-101", "/orders/WC-101?tab=returns"},
		{"buyer claim", "customer_order", "claim.approved", "WC-101", "/orders/WC-101/fulfillment", "or-WC-101", "/orders/WC-101?tab=returns"},
		{"buyer support", "customer_support", "support.reply", "42", "/account/support?ticket_id=42#ticket-42", "cs-42", "/account/support?ticket_id=42#ticket-42"},
		{"seller paid order", "seller_order", "order.paid_seller", "WC-101", "/seller-admin/orders/WC-101/fulfillment", "so-WC-101", "/seller-admin/orders/WC-101?tab=overview"},
		{"seller pickup booked", "seller_order", "package.booked_seller", "WC-101", "/seller-admin/orders/WC-101?tab=packages", "sp-WC-101", "/seller-admin/orders/WC-101?tab=packages"},
		{"seller settlement paid", "seller_order", "settlement.paid", "SETTLE-1", "/seller-admin/earnings?tab=payouts", "s-payouts", "/seller-admin/earnings?tab=payouts"},
		{"seller app approved", "seller_support", "seller.application_approved", "Seller Studio", "/seller-admin", "s-studio", "/seller-admin"},
		{"seller setup review", "seller_support", "seller.setup_changes_requested", "Setup #7", "/seller-admin/setup?submission_id=7", "ssetup-7", "/seller-admin/setup?submission_id=7"},
		{"seller coordination", "seller_support", "seller.coordination", "42", "/seller-admin/support?ticket_id=42#confirmation-9", "sc-42-9", "/seller-admin/support?ticket_id=42#confirmation-9"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			slug := WhatsAppGoSlug(tc.key, tc.event, tc.ref, tc.action)
			if slug != tc.wantSlug {
				t.Fatalf("slug=%q want %q", slug, tc.wantSlug)
			}
			if !isSafeSlugToken(slug) {
				t.Fatalf("slug %q contains unsafe characters for Meta URL suffix", slug)
			}
			target, ok := ResolveWhatsAppGoTarget(slug)
			if !ok || target != tc.wantTarget {
				t.Fatalf("target=(%q, %v) want %q", target, ok, tc.wantTarget)
			}
		})
	}

	for _, bad := range []string{"", "..", "o-..", "o-a/b", "o-foo?bar", "cs-abc", "sc-1-abc", "https://evil.com"} {
		if target, ok := ResolveWhatsAppGoTarget(bad); ok {
			t.Fatalf("unsafe slug %q resolved to %q", bad, target)
		}
	}
}
