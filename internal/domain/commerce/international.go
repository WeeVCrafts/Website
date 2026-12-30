package commerce

import (
	"errors"
	"math/big"
	"strings"
)

var (
	ErrInvalidCurrency      = errors.New("currency must be a three-letter ISO code")
	ErrInvalidExchangeRate  = errors.New("exchange rate must have positive numerator and denominator")
	ErrNegativeDDPComponent = errors.New("DDP components cannot be negative")
	// ErrInternationalCheckoutUnavailable is returned when the international
	// checkout foundation is present but its live FX/DDP settlement inputs have
	// not been enabled. It is deliberately separate from listing eligibility so
	// the storefront can explain that the destination is temporarily gated.
	ErrInternationalCheckoutUnavailable = errors.New("international checkout is not enabled")
)

// ExchangeRate expresses target minor units per source minor unit as a reduced
// or unreduced positive rational number. The quote stores the exact rate used
// so a later refund never depends on a newly fetched rate.
type ExchangeRate struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}

func (r ExchangeRate) valid() bool { return r.Numerator > 0 && r.Denominator > 0 }

// ConvertMinorUnits converts an amount using integer half-up rounding. It
// avoids floating point values, which keeps checkout and refunds deterministic.
func ConvertMinorUnits(amount int64, from, to string, rate ExchangeRate) (int64, error) {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if !validCurrency(from) || !validCurrency(to) {
		return 0, ErrInvalidCurrency
	}
	if amount < 0 {
		return 0, errors.New("amount cannot be negative")
	}
	if !rate.valid() {
		return 0, ErrInvalidExchangeRate
	}
	if from == to {
		return amount, nil
	}
	n := new(big.Int).Mul(big.NewInt(amount), big.NewInt(rate.Numerator))
	d := big.NewInt(rate.Denominator)
	// Half-up: (n + floor(d/2)) / d. This works for positive amounts only.
	n.Add(n, new(big.Int).Div(new(big.Int).Set(d), big.NewInt(2)))
	n.Quo(n, d)
	if !n.IsInt64() {
		return 0, errors.New("converted amount overflows int64")
	}
	return n.Int64(), nil
}

// ConvertINRMinorToUSDMinor converts an INR minor-unit amount using the
// administrator-reviewed INR-per-USD rate stored in micros (for example,
// 83_000_000 means INR 83.00 per USD). It is intentionally integer-only so
// local checkout, refunds and persisted DDP components remain deterministic.
func ConvertINRMinorToUSDMinor(amount, inrPerUSDWithMicros int64) (int64, error) {
	if inrPerUSDWithMicros <= 0 {
		return 0, ErrInvalidExchangeRate
	}
	return ConvertMinorUnits(amount, "INR", "USD", ExchangeRate{Numerator: 1_000_000, Denominator: inrPerUSDWithMicros})
}

func validCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for _, r := range currency {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

type DDPBreakdown struct {
	Currency       string `json:"currency"`
	ShippingMinor  int64  `json:"shipping_minor"`
	DutyMinor      int64  `json:"duty_minor"`
	TaxMinor       int64  `json:"tax_minor"`
	BrokerageMinor int64  `json:"brokerage_minor"`
	TotalMinor     int64  `json:"total_minor"`
}

func NewDDPBreakdown(currency string, shipping, duty, tax, brokerage int64) (DDPBreakdown, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !validCurrency(currency) {
		return DDPBreakdown{}, ErrInvalidCurrency
	}
	components := []int64{shipping, duty, tax, brokerage}
	var total int64
	for _, component := range components {
		if component < 0 {
			return DDPBreakdown{}, ErrNegativeDDPComponent
		}
		if component > 0 && total > int64(^uint64(0)>>1)-component {
			return DDPBreakdown{}, errors.New("DDP total overflows int64")
		}
		total += component
	}
	return DDPBreakdown{Currency: currency, ShippingMinor: shipping, DutyMinor: duty, TaxMinor: tax, BrokerageMinor: brokerage, TotalMinor: total}, nil
}
