package selleradmin

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/wecratfs/commerce/internal/web/viewmodels"
)

func studioHasString(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func studioApprovedProductCount(products []viewmodels.SellerAdminProduct) int {
	n := 0
	for _, prod := range products {
		if prod.StatusKey == "approved" || prod.Status == "approved" {
			n++
		}
	}
	return n
}

func studioStepURL(target string, tab string, currentQuery string) string {
	url := target
	sep := "?"
	if tab != "" {
		url += "?tab=" + tab
		sep = "&"
	}
	if currentQuery != "" {
		url += sep + currentQuery
	}
	return url
}

func studioCategorySchemasJSON(schemas []viewmodels.CategoryAttributeOption) string {
	raw, err := json.Marshal(schemas)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func studioCraftAttrsJSON(attrs map[string]string) string {
	if len(attrs) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(attrs)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func studioPeriodOrDefault(period, fallback string) string {
	if strings.TrimSpace(period) == "" {
		return fallback
	}
	return strings.TrimSpace(period)
}

func studioSettingsTabOrDefault(tab string) string {
	switch strings.TrimSpace(tab) {
	case "business", "policies", "payments", "addresses", "notifications", "security":
		return strings.TrimSpace(tab)
	default:
		return "profile"
	}
}

func studioEarningsTabOrDefault(tab string) string {
	switch strings.TrimSpace(tab) {
	case "payouts", "invoices":
		return strings.TrimSpace(tab)
	default:
		return "transactions"
	}
}

type svgChartPoint struct {
	X, Y    float64
	Label   string
	DateISO string
	Gross   string
	Orders  int
}

func studioChartPoints(points []viewmodels.SellerSalesPoint, width, height float64) []svgChartPoint {
	n := len(points)
	if n == 0 {
		return nil
	}
	padX := 24.0
	padTop := 20.0
	padBottom := 24.0
	usableW := width - padX*2
	usableH := height - padTop - padBottom
	out := make([]svgChartPoint, 0, n)
	for i, pt := range points {
		x := padX
		if n > 1 {
			x = padX + (usableW * float64(i) / float64(n-1))
		} else {
			x = width / 2
		}
		pct := pt.HeightPercent
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		y := padTop + usableH*(1.0-(pct/100.0))
		out = append(out, svgChartPoint{
			X:       x,
			Y:       y,
			Label:   pt.Label,
			DateISO: pt.DateISO,
			Gross:   pt.GrossRupees,
			Orders:  pt.OrderCount,
		})
	}
	return out
}

func studioChartLinePath(pts []svgChartPoint) string {
	if len(pts) == 0 {
		return ""
	}
	var b strings.Builder
	for i, p := range pts {
		if i == 0 {
			fmt.Fprintf(&b, "M %.1f %.1f", p.X, p.Y)
		} else {
			fmt.Fprintf(&b, " L %.1f %.1f", p.X, p.Y)
		}
	}
	return b.String()
}

func studioChartAreaPath(pts []svgChartPoint, baselineY float64) string {
	if len(pts) == 0 {
		return ""
	}
	line := studioChartLinePath(pts)
	return fmt.Sprintf("%s L %.1f %.1f L %.1f %.1f Z", line, pts[len(pts)-1].X, baselineY, pts[0].X, baselineY)
}

func studioOrderRawStatusTone(raw string) string {
	switch raw {
	case "new":
		return "warning"
	case "accepted", "packing", "ready_to_ship":
		return "info"
	case "shipped", "delivered":
		return "success"
	case "cancelled":
		return "danger"
	default:
		return "neutral"
	}
}

func studioLedgerTone(raw string) string {
	switch raw {
	case "paid":
		return "success"
	case "approved_for_payment":
		return "info"
	case "pending":
		return "warning"
	case "on_hold", "failed":
		return "danger"
	default:
		return "neutral"
	}
}
