package domain

// Payment 支付单：saga 前向（创建→授权→扣账）+ 补偿（冲正）。
type Payment struct {
	ID          int64
	FromAccount int64
	ToAccount   int64
	Amount      int64
	Status      string // created | authorized | captured | failed | reversed
	IdemKey     string
}
