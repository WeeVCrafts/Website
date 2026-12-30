package postgres

import "strings"

func isCheckoutPaymentProvider(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "razorpay", "paypal", "local":
		return true
	default:
		return false
	}
}
