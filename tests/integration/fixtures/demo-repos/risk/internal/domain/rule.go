package domain

// RiskRule 风控规则（表达式引擎）。
type RiskRule struct {
	ID      int64
	Name    string
	Expr    string
	Enabled bool
}
