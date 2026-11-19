package domain

// Merchant 收单商户（MCC 分类）。
type Merchant struct {
	ID   int64
	Name string
	MCC  string
}
