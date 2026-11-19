package domain

// Repayment 还款计划（到期日与金额）。
type Repayment struct {
	ID     int64
	LoanID int64
	Amount int64
	DueAt  string
}
