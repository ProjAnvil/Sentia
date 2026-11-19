package domain

// Hold 资金冻结：place → capture（扣账）/ release（解冻）。
type Hold struct {
	ID        int64
	AccountID int64
	Amount    int64
	Status    string // placed | captured | released
}
