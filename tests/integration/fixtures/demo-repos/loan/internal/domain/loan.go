package domain

// Loan 借据：本金、状态机（放款→ active → overdue/settled）。
type Loan struct {
	ID         int64
	CustomerID string
	Principal  int64
	Status     string
}
