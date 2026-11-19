package domain

// PointsAccount 积分账户（事件驱动累加）。
type PointsAccount struct {
	CustomerID string
	Balance    int64
}
