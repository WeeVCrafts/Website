package postgres

import "time"

var preparationLocation = time.FixedZone("IST", 5*60*60+30*60)

// applyCheckoutPreparation keeps preparation independent of courier transit.
// A seller's shipment is ready when the last item is ready. A missing value
// on any item means there is no estimate for that seller.
func applyCheckoutPreparation(lines []deliveryLine, now time.Time, options ...[]deliveryDecision) {
	longest := make(map[int64]int)
	incomplete := make(map[int64]bool)
	for _, line := range lines {
		if !line.preparationDays.Valid {
			incomplete[line.seller] = true
			continue
		}
		longest[line.seller] = max(longest[line.seller], int(line.preparationDays.Int64))
	}
	for _, decisions := range options {
		for i := range decisions {
			seller := decisions[i].seller
			if days, ok := longest[seller]; ok && !incomplete[seller] {
				decisions[i].readyToShipBy = preparationDate(now, days).Format(time.DateOnly)
			}
		}
	}
}

func preparationDate(now time.Time, days int) time.Time {
	today := now.In(preparationLocation)
	for days > 0 || today.Weekday() == time.Saturday || today.Weekday() == time.Sunday {
		today = today.AddDate(0, 0, 1)
		if today.Weekday() != time.Saturday && today.Weekday() != time.Sunday && days > 0 {
			days--
		}
	}
	return today
}
