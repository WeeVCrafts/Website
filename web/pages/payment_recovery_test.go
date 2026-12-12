package pages

import (
	"bytes"
	"github.com/wecratfs/commerce/internal/web/viewmodels"
	"strings"
	"testing"
)

func TestNoPaymentDemoDoesNotOfferProviderPaymentOrPoll(t *testing.T) {
	var out bytes.Buffer
	page := viewmodels.CustomerPage{NoPaymentDemo: true, PaymentReady: true, PaymentMode: "local", SelectedOrder: viewmodels.Order{Number: "QA-DEMO", State: "pending_payment", PaymentState: "created", CanPay: true}}
	if err := OrderConfirmationContent(page).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if strings.Contains(html, "data-retry-payment") || !strings.Contains(html, `data-payment-pending="false"`) || !strings.Contains(html, "No money has been charged") {
		t.Fatal("no-payment demo must remain an explicitly unpaid saved order")
	}
}

func TestLivePaymentStatusOmitsMockReferencesAndV2OrderLinksFulfillment(t *testing.T) {
	var livePay bytes.Buffer
	if err := PaymentStatus(viewmodels.CustomerPage{Mock: false, Route: "/payments/success"}, "success").Render(t.Context(), &livePay); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(livePay.String(), "#WC2504267819") || strings.Contains(livePay.String(), "#PAY25603421") {
		t.Fatal("live payment status page leaked mock order/payment references")
	}

	var mockPay bytes.Buffer
	if err := PaymentStatus(viewmodels.CustomerPage{Mock: true, Route: "/payments/success"}, "success").Render(t.Context(), &mockPay); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mockPay.String(), "#WC2504267819") {
		t.Fatal("mock preview payment status should still render sample order reference")
	}

	var v2Order bytes.Buffer
	v2Page := viewmodels.CustomerPage{
		SelectedOrder: viewmodels.Order{
			Number: "WC-LIVE-200", WorkflowVersion: 2, State: "delivered",
			PaymentState: "captured", CanRequestReturn: true,
		},
	}
	if err := OrderDetail(v2Page).Render(t.Context(), &v2Order); err != nil {
		t.Fatal(err)
	}
	v2HTML := v2Order.String()
	if strings.Contains(v2HTML, `class="order-return-form"`) || !strings.Contains(v2HTML, `/orders/WC-LIVE-200/fulfillment`) {
		t.Fatal("workflow v2 order detail should link to /fulfillment instead of duplicate legacy return/refund forms")
	}

	var prodRet bytes.Buffer
	if err := ProductDetail(viewmodels.CustomerPage{Product: viewmodels.Product{Slug: "handloom-shawl", Name: "Handloom Shawl", Returnable: true, ReturnWindowDays: 14, PreparationDays: 3}}).Render(t.Context(), &prodRet); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prodRet.String(), "14 days of delivery") || !strings.Contains(prodRet.String(), "3 working days") {
		t.Fatal("ProductDetail must reflect live product returnability and preparation days")
	}
}
