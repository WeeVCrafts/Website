package ports

type CourierLaneMetric struct {
	Courier          string
	DestinationState string
	TotalShipments   int64
	DeliveredCount   int64
	NDRCount         int64
	RTOCount         int64
	AvgTransitHours  float64
	OnTimeCount      int64
	EDDTrackedCount  int64
}

type SellerSLAMetric struct {
	SellerID          int64
	SellerName        string
	TotalOrders       int64
	AcceptedCount     int64
	MedianAcceptHours float64
	MedianHandoverHrs float64
	Overdue24hCount   int64
	Escalated48hCount int64
}

type ShippingMarginMetric struct {
	SellerID         int64
	SellerName       string
	Courier          string
	PackageCount     int64
	TotalQuotedCents int64
	AvgQuotedCents   int64
	AvgWeightGrams   int64
}

type FulfillmentAnalytics struct {
	CourierLanes    []CourierLaneMetric
	SellerSLAs      []SellerSLAMetric
	ShippingMargins []ShippingMarginMetric
}
