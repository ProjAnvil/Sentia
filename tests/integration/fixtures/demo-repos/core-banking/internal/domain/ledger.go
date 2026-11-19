package domain

// LedgerEntry 复式记账分录（借贷双向），冲正写反向分录。
type LedgerEntry struct {
	ID        int64
	AccountID int64
	Amount    int64
	Direction string // DEBIT | CREDIT
}
