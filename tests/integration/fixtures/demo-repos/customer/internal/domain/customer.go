package domain

// Customer 客户主档：KYC 状态与证件信息。
type Customer struct {
	ID         int64
	Name       string
	IDCard     string
	KYCStatus  string // pending | approved | rejected
}
