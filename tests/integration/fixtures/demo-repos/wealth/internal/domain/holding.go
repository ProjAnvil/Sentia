package domain

// Holding 持仓（产品 × 份额，净值日终重估）。
type Holding struct {
	ID         int64
	CustomerID string
	ProductID  string
	Units      float64
}
