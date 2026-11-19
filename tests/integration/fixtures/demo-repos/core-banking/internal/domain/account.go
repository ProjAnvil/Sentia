package domain

// Account 活期账户：余额快照 + 可用额 = 余额 - 冻结。
type Account struct {
	ID         int64
	CustomerID string
	Currency   string
	Balance    int64
}
