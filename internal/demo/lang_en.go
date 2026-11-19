// lang_en.go: the English seed bundle — the default demo language. Same shape
// as lang_zhcn.go (same rows, emails, repo keys, schemas, statuses); every
// display string is English. The employee roster carries hardcoded real-person
// Western names, one per account, mirroring the zh bundle one-for-one.
package demo

var en = &seedContent{
	adminName:   "System Administrator",
	projectName: "Jiade Miniature Banking System",
	projectDesc: "A preloaded 7-service banking system demoing how Sentia perceives a company",
	sprintAName: "Sprint 1 · Payments & Ledger Baseline",
	sprintBName: "Sprint 2 · Wealth, Lending & Experience",

	users: []userSeed{
		{Email: "pm@jiade.demo", Name: "Emily Carter", Pass: "demo123", Group: "product"},
		{Email: "dev@jiade.demo", Name: "Daniel Reyes", Pass: "demo123", Group: "development"},
		{Email: "qa@jiade.demo", Name: "Grace Kim", Pass: "demo123", Group: "testing"},
		{Email: "ops@jiade.demo", Name: "Marcus Bell", Pass: "demo123", Group: "operations"},
		{Email: "arch@jiade.demo", Name: "Victor Hayes", Pass: "demo123", Group: "architect"},
		// sidebar IA §3/D4: project_admin holds material:write — the only non-admin
		// role that sees the materials group; e2e material-visibility specs ride this account.
		{Email: "padmin@jiade.demo", Name: "Nora Sullivan", Pass: "demo123", Group: "project_admin"},
		// Volume-pass taker accounts: new shards go to Ethan Walsh (not Daniel Reyes,
		// whose implementation-page / kanban mine=1 contract stays pinned to the showcase
		// trio); Chloe Bennett registers defects and comments.
		{Email: "dev2@jiade.demo", Name: "Ethan Walsh", Pass: "demo123", Group: "development"},
		{Email: "qa2@jiade.demo", Name: "Chloe Bennett", Pass: "demo123", Group: "testing"},
	},

	services: []serviceSeed{
		{"core-banking", "Core banking: demand & time deposits, double-entry ledger, balances, posting/reversal, funds holds (place/release/capture)"},
		{"customer", "Customer hub: profiles, account relations, KYC, gRPC read services"},
		{"payment", "Payments: transfers, merchants, consumption, durable payment workflow engine (saga forward + compensation)"},
		{"reward", "Rewards: points, coupons, campaigns"},
		{"risk", "Risk: rules, events, blacklist, payment authorization (authorize/void)"},
		{"loan", "Lending: loan notes, repayment, overdue, balance snapshots"},
		{"wealth", "Wealth: products, NAV, holdings, orders, returns"},
	},

	serviceCalls: []callSeed{
		{"customer", "core-banking", "grpc", "CustomerQueryService read-only queries"},
		{"payment", "core-banking", "grpc", "AccountQueryService balance/hold lookups"},
		{"payment", "customer", "grpc", "CustomerReader customer validation"},
		{"reward", "customer", "grpc", "CustomerReader"},
		{"risk", "customer", "grpc", "CustomerReader blacklist/scoring"},
		{"loan", "customer", "grpc", "CustomerReader"},
		{"wealth", "customer", "grpc", "CustomerReader"},
		{"payment", "risk", "mq", "bank.commands payment authorization (saga forward)"},
		{"payment", "core-banking", "mq", "bank.commands saga forward + reversal compensation"},
		{"core-banking", "payment", "mq", "bank.events core.* result events"},
		{"risk", "payment", "mq", "bank.events risk.* result events"},
		{"reward", "payment", "mq", "bank.events payment.completed consumption"},
	},

	serviceFiles: map[string][][2]string{
		"core-banking": {
			{"internal/domain/account.go", "package domain\n\n// Account is a demand-deposit account: balance snapshot + available = balance - holds.\ntype Account struct {\n\tID         int64\n\tCustomerID string\n\tCurrency   string\n\tBalance    int64\n}\n"},
			{"internal/domain/ledger.go", "package domain\n\n// LedgerEntry is a double-entry posting (debit/credit); reversals write mirrored entries.\ntype LedgerEntry struct {\n\tID        int64\n\tAccountID int64\n\tAmount    int64\n\tDirection string // DEBIT | CREDIT\n}\n"},
			{"internal/domain/hold.go", "package domain\n\n// Hold is a funds freeze: place → capture (charge) / release (unfreeze).\ntype Hold struct {\n\tID        int64\n\tAccountID int64\n\tAmount    int64\n\tStatus    string // placed | captured | released\n}\n"},
			{"internal/service/posting.go", "package service\n\n// PostingService posts entries: writes ledger_entries and updates account balances in one transaction; reversals post mirrored entries.\ntype PostingService struct{}\n"},
			{"internal/service/balance_query.go", "package service\n\n// BalanceQueryService aggregates available balance from accounts + holds, serving the gateway and payment.\ntype BalanceQueryService struct{}\n"},
		},
		"customer": {
			{"internal/domain/customer.go", "package domain\n\n// Customer is the customer master record: KYC status and identity documents.\ntype Customer struct {\n\tID         int64\n\tName       string\n\tIDCard     string\n\tKYCStatus  string // pending | approved | rejected\n}\n"},
			{"internal/service/kyc.go", "package service\n\n// KYCService handles material submission and verification flow.\ntype KYCService struct{}\n"},
			{"internal/service/customer_reader.go", "package service\n\n// CustomerReader is a read-only gRPC query service consumed by core-banking/payment/risk.\ntype CustomerReader struct{}\n"},
		},
		"payment": {
			{"internal/domain/payment.go", "package domain\n\n// Payment: saga forward (create → authorize → capture) + compensation (reversal).\ntype Payment struct {\n\tID          int64\n\tFromAccount int64\n\tToAccount   int64\n\tAmount      int64\n\tStatus      string // created | authorized | captured | failed | reversed\n\tIdemKey     string\n}\n"},
			{"internal/domain/merchant.go", "package domain\n\n// Merchant is an acquiring merchant (MCC category).\ntype Merchant struct {\n\tID   int64\n\tName string\n\tMCC  string\n}\n"},
			{"internal/service/saga.go", "package service\n\n// SagaEngine is the durable payment workflow: bank.commands forward, failures compensated via core reversal.\ntype SagaEngine struct{}\n"},
			{"internal/service/authorize.go", "package service\n\n// AuthorizeHandler consumes risk authorization results (bank.events risk.*) to advance payment status.\ntype AuthorizeHandler struct{}\n"},
			{"internal/service/reconciliation.go", "package service\n\n// ReconciliationService reconciles channel orders × ledger entries; flags diffs and raises make-up orders.\ntype ReconciliationService struct{}\n"},
		},
		"risk": {
			{"internal/domain/rule.go", "package domain\n\n// RiskRule is a risk rule (expression engine).\ntype RiskRule struct {\n\tID      int64\n\tName    string\n\tExpr    string\n\tEnabled bool\n}\n"},
			{"internal/service/scoring.go", "package service\n\n// ScoringService scores in real time: rule hits + blacklist, RPC-called by lending/payment, results land in authorizations.\ntype ScoringService struct{}\n"},
			{"internal/service/authorization.go", "package service\n\n// AuthorizationService authorizes payments: approve / void, events written back to payment.\ntype AuthorizationService struct{}\n"},
		},
		"loan": {
			{"internal/domain/loan.go", "package domain\n\n// Loan note: principal and state machine (disbursement → active → overdue/settled).\ntype Loan struct {\n\tID         int64\n\tCustomerID string\n\tPrincipal  int64\n\tStatus     string\n}\n"},
			{"internal/domain/repayment.go", "package domain\n\n// Repayment is a repayment schedule installment (due date and amount).\ntype Repayment struct {\n\tID     int64\n\tLoanID int64\n\tAmount int64\n\tDueAt  string\n}\n"},
			{"internal/service/approval.go", "package service\n\n// ApprovalService approves loans: calls risk scoring, then records the decision.\ntype ApprovalService struct{}\n"},
			{"internal/service/overdue.go", "package service\n\n// OverdueService is the overdue daily batch: scans notes by due date, M1/M3 tiering produces reminder commands.\ntype OverdueService struct{}\n"},
		},
		"reward": {
			{"internal/domain/points.go", "package domain\n\n// PointsAccount is a points balance (event-driven accrual).\ntype PointsAccount struct {\n\tCustomerID string\n\tBalance    int64\n}\n"},
			{"internal/service/earning.go", "package service\n\n// EarningService consumes bank.events payment.completed to grant points/coupons.\ntype EarningService struct{}\n"},
		},
		"wealth": {
			{"internal/domain/holding.go", "package domain\n\n// Holding is a position (product × units, revalued at end-of-day NAV).\ntype Holding struct {\n\tID         int64\n\tCustomerID string\n\tProductID  string\n\tUnits      float64\n}\n"},
			{"internal/service/order.go", "package service\n\n// OrderService handles subscription/redemption orders: T+1 confirmation, returns settled at day end.\ntype OrderService struct{}\n"},
			{"internal/service/pricing.go", "package service\n\n// PricingService prices NAV and aggregates returns: yesterday/week/month windows, cache refreshed after end-of-day revaluation.\ntype PricingService struct{}\n"},
		},
	},

	stubNote:      " (Jiade demo stub)",
	gitCommitNote: " demo stub",

	apis: []apiSeed{
		{"payment", "Gateway route forwarding", "ANY", "/api/v1/**", "Gateway", "Single entry point; routes to downstream services by path prefix.", `{"type":"object","properties":{"path":{"type":"string"}}}`, `{"type":"object"}`},
		{"core-banking", "Query balance", "GET", "/api/v1/accounts/{id}/balance", "Account", "Query account balance, multi-currency.", `{"type":"object","properties":{"currency":{"type":"string"}}}`, `{"type":"object","properties":{"balance":{"type":"string"},"currency":{"type":"string"}}}`},
		{"core-banking", "Open account", "POST", "/api/v1/accounts", "Account", "Open a corporate or personal account.", `{"type":"object","properties":{"customer_id":{"type":"string"},"type":{"type":"string"}}}`, `{"type":"object","properties":{"account_id":{"type":"string"}}}`},
		{"core-banking", "Freeze account", "POST", "/api/v1/accounts/{id}/freeze", "Account", "Freeze an account after a risk hit.", `{"type":"object","properties":{"reason":{"type":"string"}}}`, `{"type":"object"}`},
		{"payment", "Create payment", "POST", "/api/v1/payments", "Payment", "Main acquiring flow.", `{"type":"object","properties":{"account_id":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"payment_id":{"type":"string"}}}`},
		{"payment", "Payment callback", "POST", "/api/v1/payments/callback", "Payment/Callback", "Channel callback, idempotent handling.", `{"type":"object"}`, `{"type":"object"}`},
		{"loan", "Loan application", "POST", "/api/v1/loans", "Lending", "Loan application intake, TBD amount ceiling pending confirmation.", `{"type":"object","properties":{"customer_id":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"loan_id":{"type":"string"}}}`},
		{"loan", "Loan approval", "POST", "/api/v1/loans/{id}/approve", "Lending", "Approval flow, calls risk scoring.", `{"type":"object","properties":{"decision":{"type":"string"}}}`, `{"type":"object"}`},
		{"risk", "Risk score", "POST", "/api/v1/risk/score", "Risk", "Real-time scoring, RPC for lending/payment.", `{"type":"object","properties":{"customer_id":{"type":"string"}}}`, `{"type":"object","properties":{"score":{"type":"number"}}}`},
		{"risk", "Blacklist check", "POST", "/api/v1/risk/blacklist", "Risk", "Screening-list check.", `{"type":"object","properties":{"id_card":{"type":"string"}}}`, `{"type":"object","properties":{"hit":{"type":"boolean"}}}`},
		{"reward", "Send notification", "POST", "/api/v1/notifications", "Notification", "Async notification dispatch.", `{"type":"object","properties":{"channel":{"type":"string"},"content":{"type":"string"}}}`, `{"type":"object"}`},
		{"customer", "Customer detail", "GET", "/api/v1/customers/{id}", "Customer", "Customer 360 view.", `{"type":"object"}`, `{"type":"object","properties":{"name":{"type":"string"},"kyc_status":{"type":"string"}}}`},
		{"customer", "Submit KYC", "POST", "/api/v1/customers/{id}/kyc", "Customer", "KYC material submission and verification.", `{"type":"object","properties":{"materials":{"type":"array","items":{"type":"string"}}}}`, `{"type":"object"}`},
	},

	redisKeys: []redisSeed{
		{"core-banking", "core:balance:{account_id}", "300s", "string", "json", "Balance cache shared by payment and queries"},
		{"core-banking", "core:hold:{account_id}", "-1", "string", "json", "Freeze marker"},
		{"payment", "pay:idemp:{order_no}", "24h", "string", "json", "Payment idempotency key"},
		{"risk", "risk:score:{customer_id}", "600s", "hash", "json", "Score cache"},
		{"loan", "loan:limit:{customer_id}", "3600s", "string", "json", "Loan limit cache"},
	},

	enums: []enumSeed{
		{"core-banking", "account_status", "Account status", "Demand-account lifecycle", `{"ACTIVE": 1, "FROZEN": 2, "CLOSED": 3}`, true},
		{"core-banking", "currency", "Currency", "ISO 4217 numeric codes; PRD requires CNY/USD/HKD initially, extensible", `{"CNY": 156, "USD": 840, "HKD": 344}`, true},
		{"payment", "payment_status", "Payment status", "State machine for saga forward + compensation", `{"CREATED": 1, "AUTHORIZED": 2, "CAPTURED": 3, "FAILED": 4, "REVERSED": 5}`, true},
		{"customer", "kyc_status", "KYC status", "Verification flow after material submission", `{"PENDING": 0, "APPROVED": 1, "REJECTED": 2}`, true},
		{"risk", "risk_decision", "Risk decision", "Three-state authorization-engine outcome", `{"APPROVE": 1, "REVIEW": 2, "REJECT": 3}`, true},
		{"loan", "loan_status", "Loan note status", "State machine from disbursement to settlement (draft: overdue sub-states TBD)", `{"DISBURSING": 1, "ACTIVE": 2, "OVERDUE": 3, "SETTLED": 4, "WRITTEN_OFF": 5}`, false},
	},

	dbDesigns: []dbDesignSeed{
		{"core-banking", "core_db", "Core banking DB: accounts/entries/holds", `{"accounts": {"columns": ["id", "customer_id", "currency", "balance"], "primary_key": "id", "note": "Balance snapshot; available amount subtracts holds"}, "ledger_entries": {"columns": ["id", "account_id", "amount", "direction", "created_at"], "primary_key": "id", "note": "Double-entry; reversals write mirrored entries"}, "holds": {"columns": ["id", "account_id", "amount", "status"], "primary_key": "id", "note": "placed → captured/released"}}`, true},
		{"customer", "cust_db", "Customer DB: master records and account relations", `{"customers": {"columns": ["id", "name", "id_card", "kyc_status"], "primary_key": "id"}, "account_relations": {"columns": ["customer_id", "account_id"], "primary_key": "customer_id,account_id"}}`, true},
		{"payment", "pay_db", "Payment DB: payments/merchants/saga", `{"payments": {"columns": ["id", "from_account", "to_account", "amount", "status", "idem_key"], "primary_key": "id", "unique": ["idem_key"], "note": "Idempotency key prevents duplicates"}, "merchants": {"columns": ["id", "name", "mcc"], "primary_key": "id"}, "saga_states": {"columns": ["payment_id", "step", "state"], "primary_key": "payment_id,step", "note": "Durable workflow cursor"}}`, true},
		{"risk", "risk_db", "Risk DB: rules/blacklist/authorizations", `{"risk_rules": {"columns": ["id", "name", "expr", "enabled"], "primary_key": "id"}, "blacklist": {"columns": ["id_card", "level"], "primary_key": "id_card"}, "authorizations": {"columns": ["id", "payment_id", "decision"], "primary_key": "id"}}`, true},
		{"loan", "loan_db", "Lending DB: notes/repayments (draft: overdue table split pending review)", `{"loans": {"columns": ["id", "customer_id", "principal", "status"], "primary_key": "id"}, "repayments": {"columns": ["id", "loan_id", "amount", "due_date"], "primary_key": "id"}}`, false},
		{"reward", "reward_db", "Rewards DB: points accounts", `{"points_accounts": {"columns": ["customer_id", "balance"], "primary_key": "customer_id", "note": "Event-driven accrual"}}`, false},
		{"wealth", "wealth_db", "Wealth DB: holdings", `{"holdings": {"columns": ["id", "customer_id", "product_id", "units"], "primary_key": "id", "note": "Revalued at end-of-day NAV"}}`, true},
	},

	mainTitle: "Corporate Account Balance Inquiry",
	mainPRD: `# Corporate Account Balance Inquiry (sample PRD)

## Background
Corporate customers need real-time balance inquiry on web banking and at the counter. Balances come from core-banking today, with low cache hit rates.

## Functional requirements
1. An HTTP endpoint returning the balance by account ID, P99 < 200ms
2. Balance cached 300s; a successful payment must invalidate it immediately (payments run the payment-service saga; the final charge lands in core-banking) (TBD: binlog push or double delete, pending architecture review)
3. Multi-currency: CNY/USD/HKD; the currency set may grow — undecided for now

## Non-functional
- No degradation at 1000 QPS concurrent
- Every query audit-logged

## Acceptance criteria
- Cache hits agree with origin reads
- Balance refreshes within 1s after a payment`,
	mainSRTitle: "Balance inquiry and cache invalidation",
	mainSRDesc:  "core-banking serves the balance-inquiry endpoint by account ID; on successful posting it invalidates the core:balance cache.",
	mainShardSpec: `# core-banking shard: balance inquiry and cache invalidation

## Endpoint
- GET /api/v1/accounts/{id}/balance: returns balance/currency, P99 < 200ms.

## Cache
- Key: core:balance:{account_id}, TTL 300s, string+json.
- Deleted after successful posting (saga compensation order: post first, then delete the key).

## Data
- accounts: balance snapshot source; ledger_entries double-entry; holds subtract from available balance.`,
	mainRelNote:     "Feature: Corporate Account Balance Inquiry released v1.0.0. Balance endpoint live, 300s cache, immediate invalidation on payment.",
	mainRelRollback: "Restore the previous version; execute the release sheet in reverse.",

	showcaseTitle: "Intra-bank Transfer Limit Management",
	showcasePRD: `# Intra-bank Transfer Limit Management

## Background
Personal intra-bank transfers exceeding single/daily limits need risk review; limit checks are currently scattered across services with inconsistent rules.

## Requirements
- On transfer initiation, check single and daily cumulative limits; over-limit goes to manual review instead of outright rejection
- Limit parameters configured per customer tier, effective next day`,
	showcaseReasons: []string{"Transfer origination entry; hosts the limit-check aspect", "Over-limit goes to manual review; risk files the review order", "Customer-tier source; limit parameters configured per customer"},
	showcaseReqs: []reqSeed{
		{Title: "Transfer limit check", Desc: "Check single and daily cumulative limits at transfer initiation; over-limit goes to manual review rather than rejection."},
		{Title: "Limit parameter configuration", Desc: "Limits configured by customer tier (standard/gold/private banking), effective next day.", Ambiguity: "Whether the customer tier matches the core customer system's tier field is unconfirmed"},
	},
	showcaseShards: []shardSeed{
		{ReqIdx: 0, Repo: "payment", Title: "Transfer limit check", Desc: "payment checks single and daily cumulative limits before transfer initiation; over-limit goes to manual review.",
			Spec: "# payment shard: transfer limit check\n\n## Endpoints\n- POST /api/v1/transfers pre-checks single_limit / daily_limit.\n\n## Data\n- transfer_limits: customer tier × limit type; daily cumulative aggregated from transfers.",
			Plan: "# payment shard plan\n\n- Phase 1: limit table migration and seed data\n- Phase 2: check aspect + over-limit manual-review event\n- Phase 3: unit tests and regression"},
		{ReqIdx: 0, Repo: "risk", Title: "Over-limit manual review", Desc: "risk receives over-limit events, files review orders, writes decisions back to payment.",
			Spec: "# risk shard: over-limit manual review\n\n## Flow\n- Consume transfers.over_limit events → file review_orders\n- After approve/reject, call back payment to continue/terminate.\n\n## Data\n- review_orders, authorizations.",
			Plan: "# risk shard plan\n\n- Phase 1: event consumption and order persistence\n- Phase 2: approval callback\n- Phase 3: reconciliation cases"},
		{ReqIdx: 1, Repo: "customer", Title: "Limit parameter configuration", Desc: "customer serves tier and limit parameter configuration, effective next day.",
			Spec: "# customer shard: limit parameter configuration\n\n## Endpoints\n- GET /api/v1/customers/{id}/limits\n- PUT /api/v1/customers/{id}/limits (effective next day).\n\n## Data\n- customers.kyc_level; customer_limits snapshot table (effective date).",
			Plan: "# customer shard plan\n\n- Phase 1: parameter table and effective-date semantics\n- Phase 2: configuration endpoints + change audit\n- Phase 3: cache invalidation"},
	},
	showcaseCases: []caseSeed{
		{ReqIdx: 0, ShardIdx: 0, Title: "[P1][US1] Transfer limit check — single amount within limit passes", Pre: "Given customer single limit 500K", Steps: "When transferring 300K", Expected: "Then the transfer initiates normally", Result: "pass"},
		{ReqIdx: 0, ShardIdx: 0, Title: "[P2][US1] Transfer limit check — single amount over limit goes to review", Pre: "Given customer single limit 500K", Steps: "When transferring 600K", Expected: "Then a manual-review order is created and the payment parks", Result: "pass"},
		{ReqIdx: 0, ShardIdx: 1, Title: "[P1][US1] Over-limit manual review — rejection terminates the payment", Pre: "Given a pending over-limit review order", Steps: "When the reviewer rejects", Expected: "Then the payment terminates and the customer is notified", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P1][US2] Limit parameter configuration — changes effective next day", Pre: "Given gold-tier customer daily limit 1M", Steps: "When changed to 2M and transferring same day", Expected: "Then today still checks against 1M, tomorrow against 2M", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P2][US2] Limit parameter configuration — missing tier falls back to default", Pre: "Given the customer tier field is empty", Steps: "When querying limits", Expected: "Then fall back to standard-tier defaults and alert", Result: ""},
	},
	showcaseExploration: "# Exploration report: Intra-bank Transfer Limit Management\n\n- payment: transfers table already has amount/status; no limit table yet — needs a new one.\n- risk: review_orders lacks an event-consumption entry; authorizations is reusable.\n- customer: kyc_level exists; limit configuration needs a snapshot table for next-day effectivity.\n- API changes: payment +1 (internal check aspect), customer +2.",
	showcaseAcceptance:  "# Acceptance report: system requirement × case matrix\n\n## Service payment\n### Transfer limit check\n2/2 passed\n## Service risk\n### Over-limit manual review\n1/1 passed\n## Service customer\n### Limit parameter configuration\n1/2 (missing-tier fallback pending)\n\nUncovered system requirements: 0",
	showcaseRelNote:     "Feature: Intra-bank Transfer Limit Management released v1.1.0. Limit checks live, over-limit to manual review, parameters per customer tier effective next day.",
	showcaseRelRollback: "Roll back the aspect switch limit_check_enabled; review-order data retained.",

	volAPIs: []apiSeed{
		{"wealth", "Wealth product list", "GET", "/api/v1/wealth/products", "Wealth", "Paginated on-sale wealth products with risk level and term.", `{"type":"object","properties":{"risk_level":{"type":"string"}}}`, `{"type":"object","properties":{"items":{"type":"array"}}}`},
		{"wealth", "Holdings inquiry", "GET", "/api/v1/wealth/holdings/{customerId}", "Wealth", "Customer holdings with yesterday's returns aggregated.", `{"type":"object"}`, `{"type":"object","properties":{"total_units":{"type":"number"},"yesterday_profit":{"type":"string"}}}`},
		{"wealth", "Subscription/redemption order", "POST", "/api/v1/wealth/orders", "Wealth", "Place a subscription or redemption order, T+1 confirmation.", `{"type":"object","properties":{"product_id":{"type":"string"},"direction":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"order_id":{"type":"string"}}}`},
		{"wealth", "Latest NAV", "GET", "/api/v1/wealth/nav/{productId}", "Wealth", "Latest unit NAV and cumulative NAV.", `{"type":"object"}`, `{"type":"object","properties":{"nav":{"type":"string"},"cumulative_nav":{"type":"string"}}}`},
		{"loan", "Repayment schedule inquiry", "GET", "/api/v1/loans/{id}/repayment-schedule", "Lending", "Loan note repayment schedule (installment/due/remaining).", `{"type":"object"}`, `{"type":"object","properties":{"schedule":{"type":"array"}}}`},
		{"loan", "Early repayment", "POST", "/api/v1/loans/{id}/repay", "Lending", "Early repayment trial calculation and submission.", `{"type":"object","properties":{"amount":{"type":"string"}}}`, `{"type":"object","properties":{"fee":{"type":"string"}}}`},
		{"loan", "Settlement certificate issuance", "GET", "/api/v1/loans/{id}/settlement-certificate", "Lending", "Auto-issued PDF certificate after settlement (e-signed).", `{"type":"object"}`, `{"type":"object","properties":{"certificate_url":{"type":"string"}}}`},
		{"payment", "Intra-bank transfer", "POST", "/api/v1/transfers", "Transfer", "Initiate an intra-bank transfer, limit check up front.", `{"type":"object","properties":{"from_account":{"type":"string"},"to_account":{"type":"string"},"amount":{"type":"string"}}}`, `{"type":"object","properties":{"transfer_id":{"type":"string"}}}`},
		{"payment", "Payment status inquiry", "GET", "/api/v1/payments/{id}", "Payment", "Payment status and failure reason code.", `{"type":"object"}`, `{"type":"object","properties":{"status":{"type":"string"},"fail_code":{"type":"string"}}}`},
		{"payment", "Merchant statement download", "GET", "/api/v1/merchants/{id}/statements", "Reconciliation", "T+1 merchant statement file download.", `{"type":"object","properties":{"date":{"type":"string"}}}`, `{"type":"object","properties":{"file_url":{"type":"string"}}}`},
		{"customer", "Risk assessment submission", "PUT", "/api/v1/customers/{id}/risk-assessment", "Customer", "Questionnaire submission, versioned questionnaires.", `{"type":"object","properties":{"answers":{"type":"array"},"version":{"type":"string"}}}`, `{"type":"object","properties":{"level":{"type":"string"}}}`},
		{"customer", "Customer limits inquiry", "GET", "/api/v1/customers/{id}/limits", "Customer", "Customer tier × limit type inquiry.", `{"type":"object"}`, `{"type":"object","properties":{"single_limit":{"type":"string"},"daily_limit":{"type":"string"}}}`},
		{"risk", "Risk event reporting", "POST", "/api/v1/risk/events", "Risk", "Business-side risk event reporting (async review).", `{"type":"object","properties":{"kind":{"type":"string"},"payload":{"type":"object"}}}`, `{"type":"object"}`},
		{"risk", "Rules list", "GET", "/api/v1/risk/rules", "Risk", "Paginated risk rules list (enabled-state filter).", `{"type":"object","properties":{"enabled":{"type":"boolean"}}}`, `{"type":"object","properties":{"items":{"type":"array"}}}`},
		{"core-banking", "Account statements inquiry", "GET", "/api/v1/accounts/{id}/statements", "Account", "Monthly account statements, paginated (debit/credit).", `{"type":"object","properties":{"month":{"type":"string"}}}`, `{"type":"object","properties":{"entries":{"type":"array"}}}`},
		{"reward", "Points balance inquiry", "GET", "/api/v1/rewards/points/{customerId}", "Rewards", "Points balance and nearest expiring batch.", `{"type":"object"}`, `{"type":"object","properties":{"balance":{"type":"number"},"expiring":{"type":"number"}}}`},
	},

	volRedis: []redisSeed{
		{"wealth", "wealth:nav:{product_id}", "600s", "string", "json", "NAV cache, invalidated after end-of-day revaluation"},
		{"payment", "pay:daily_used:{customer_id}", "86400s", "string", "json", "Daily cumulative limit counter (calendar-day rolling)"},
		{"loan", "loan:overdue:{due_date}", "-1", "set", "json", "Overdue note set, daily batch scan"},
		{"customer", "cust:risk_assess:{customer_id}", "720h", "string", "json", "Risk assessment result (questionnaire version rides the value)"},
		{"reward", "reward:points:{customer_id}", "3600s", "string", "json", "Points balance read cache"},
	},

	volEnums: []enumSeed{
		{"wealth", "nav_frequency", "NAV disclosure frequency", "Product NAV disclosure cadence", `{"DAILY":1,"WEEKLY":2}`, true},
		{"payment", "transfer_channel", "Transfer channel", "Intra-bank transfer origination channel", `{"MOBILE":1,"COUNTER":2,"OPEN_API":3}`, true},
		{"loan", "overdue_level", "Overdue level", "Collections tiering (M3+ outsourced-collections rule TBD)", `{"M1":1,"M2":2,"M3":3,"M4":4,"M5":5,"M6":6}`, false},
	},

	volDBExt: map[string]map[string]tableSpec{
		"wealth_db": {
			"orders":      {Columns: []string{"id", "customer_id", "product_id", "direction", "status", "amount"}, PrimaryKey: "id", Note: "Subscription/redemption order state machine (TBD dividend-reinvest sub-state)"},
			"nav_history": {Columns: []string{"product_id", "nav_date", "nav", "cumulative_nav"}, PrimaryKey: "product_id,nav_date"},
		},
		"loan_db": {
			"settlement_certificates": {Columns: []string{"id", "loan_id", "pdf_url", "signed_at"}, PrimaryKey: "id", Note: "E-signed settlement certificate"},
			"overdue_batches":         {Columns: []string{"batch_date", "scanned_until", "status"}, PrimaryKey: "batch_date", Note: "Daily batch scan cursor"},
		},
	},

	volFeatures: []volFeatureSeed{
		// ---- Sprint A: closed, released, archived ----
		{
			Title: "Manual Review for Large Payments", Month: 10, Day: 28,
			PRD: `# Manual Review for Large Payments (PRD)

## Background
Payments of 500K and above currently pass straight through; regulators require large transactions to carry a review trail.

## Functional requirements
1. Payments ≥ 500K single enter a manual-review order on creation; the charge proceeds only after approval
2. Review-order SLA 30 minutes; timeouts escalate to the duty manager (TBD: escalation via phone or IM)

## Acceptance criteria
- Over-threshold payments generate an order and park the payment
- A rejection terminates the payment and notifies the customer`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v1.2.0",
			RelNote:          "Feature: Manual Review for Large Payments released v1.2.0. 500K threshold interception and review-order SLA live.",
			RelRollback:      "Turn off the big_payment_review_enabled switch to charge directly; review-order data retained.",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "Large payments to manual review", Desc: "Payments of 500K+ single create a review order on creation and park the charge.", Ambiguity: "Whether the threshold floats by customer tier or stays a flat 500K awaits the regulatory reading", Repos: []string{"payment"}},
				{Title: "Review-order SLA 30 minutes", Desc: "Orders unhandled for 30 minutes escalate to the duty manager.", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "Pre-payment manual-review interception", Desc: "payment intercepts the creation chain with an up-front review gate and park/resume callbacks.", Assignee: "dev2@jiade.demo",
					Spec: "# payment shard: large-payment review interception\n\n## Endpoints\n- POST /api/v1/payments with amount ≥ 500,000 lands in review status.\n- The review callback releases the saga to continue.\n\n## Data\n- review_orders (order no/SLA/status).",
					Plan: "# payment shard plan\n\n- Phase 1: interception aspect + order persistence\n- Phase 2: review callback resume\n- Phase 3: SLA timeout escalation event", Pipeline: "success"},
				{Repo: "risk", Title: "Review-order flow and callback", Desc: "risk takes the review orders and writes approval decisions back to payment.", Assignee: "dev2@jiade.demo",
					Spec: "# risk shard: review-order flow\n\n## Flow\n- Consume payment.review_requested → file review_orders\n- Decision (approve/reject) calls back payment.\n\n## Data\n- review_orders, authorizations.",
					Plan: "# risk shard plan\n\n- Phase 1: order consumption and persistence\n- Phase 2: approval callback + SLA escalation\n- Phase 3: reconciliation cases", Pipeline: "success"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Large-payment review — exactly 500K triggers an order", Pre: "Given customer has no review exemption", Steps: "When paying 500K", Expected: "Then a review order is created and the payment parks", Result: "pass"},
				{Title: "[P2][US1] Large-payment review — rejection terminates the payment", Pre: "Given a pending review order", Steps: "When the reviewer rejects", Expected: "Then the payment terminates and the customer is notified", Result: "pass"},
				{Title: "[P1][US1] Large-payment review — 499K passes directly", Pre: "Given customer at standard tier", Steps: "When paying 499K", Expected: "Then no order is created and the charge goes through", Result: "pass"},
			},
		},
		{
			Title: "Merchant Acquiring Statement Download", Month: 11, Day: 3,
			PRD: `# Merchant Acquiring Statement Download (PRD)

## Background
Merchants receive daily statements by email today — slow and easily lost.

## Functional requirements
1. Generate merchant statement files (CSV) at T+1; self-service download from the merchant portal
2. Auto-flag reconciliation diffs: rows where channel and ledger amounts disagree get tagged and a make-up order is raised

## Non-functional
- File generation completes by 07:00 daily

## Acceptance criteria
- 100% of diff rows flagged
- Files re-downloadable by date`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v1.3.0",
			RelNote:          "Feature: Merchant Acquiring Statement Download released v1.3.0. T+1 statement files + automatic diff flagging.",
			RelRollback:      "Disable the statement scheduled task; take the portal download entry offline.",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "T+1 statement file generation", Desc: "Generate per-merchant statement CSVs before 07:00 daily.", Repos: []string{"payment"}},
				{Title: "Auto-flag reconciliation diffs and make-up orders", Desc: "Channel/ledger amount mismatches auto-tagged and a make-up order raised.", Repos: []string{"payment", "core-banking"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "Statement file generation job", Desc: "payment-side statement file generation and portal download endpoints.", Assignee: "dev2@jiade.demo",
					Spec: "# payment shard: statement file generation\n\n## Task\n- Daily batch aggregates merchant transactions → CSV (with a diff-flag column).\n\n## Endpoints\n- GET /api/v1/merchants/{id}/statements?date=.",
					Plan: "# payment shard plan\n\n- Phase 1: daily aggregation job\n- Phase 2: file to object storage + download signing\n- Phase 3: re-download and reconciliation cases"},
				{Repo: "core-banking", Title: "Diff flagging and entry reconciliation", Desc: "core-banking reconciles ledger entries against channel orders; diffs become make-up orders.", Assignee: "dev2@jiade.demo",
					Spec: "# core-banking shard: diff reconciliation\n\n## Flow\n- Channel orders × ledger_entries reconciled row by row\n- Diff rows land in reconcile_diffs and raise make-up orders.\n\n## Data\n- reconcile_diffs (diff_type: amount_missing/amount_mismatch).",
					Plan: "# core-banking shard plan\n\n- Phase 1: reconciliation job + diff table\n- Phase 2: make-up order generation\n- Phase 3: monthly reconciliation backfill"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Merchant statement — T+1 file generated per day", Pre: "Given transactions yesterday", Steps: "When the daily batch runs", Expected: "Then a downloadable CSV exists before 07:00", Result: "pass"},
				{Title: "[P1][US1] Merchant statement — amount-mismatch rows flagged", Pre: "Given channel and ledger amounts differ by 1 cent", Steps: "When reconciliation runs", Expected: "Then the row is tagged amount_mismatch and a make-up order raised", Result: "pass"},
			},
		},
		// ---- Sprint B: in flight, the kanban matrix ----
		{
			Title: "Loan Overdue Reminder Notifications", Month: 11, Day: 16, SprintB: true,
			PRD: `# Loan Overdue Reminder Notifications (PRD)

## Background
Overdue notes only get a T+3 collections SMS today — poor experience and heavy M1 attrition.

## Functional requirements
1. M1/M3 tiered reminders: M1 via SMS + app push; M3 adds the amount breakdown and a repayment entry
2. Reminder channel preference: customers choose SMS/push/do-not-disturb

## Acceptance criteria
- M1 reminders delivered before 10:00 same day
- Do-not-disturb customers get an in-app message instead`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v2.0.0",
			RelNote:          "Feature: Loan Overdue Reminder Notifications released v2.0.0. M1/M3 tiered reminders and channel preferences.",
			RelRollback:      "Disable the tiered reminder job and fall back to the unified T+3 SMS.",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "M1/M3 tiered reminders", Desc: "Overdue level drives reminder content and channel mix.", Repos: []string{"loan"}},
				{Title: "Reminder channel preference", Desc: "Customer-level channel preference; do-not-disturb downgrades to in-app.", Repos: []string{"reward"}},
			},
			Shards: []shardSeed{
				{Repo: "loan", Title: "Tiered overdue reminder engine", Desc: "loan-side daily batch scans overdue notes and produces tiered reminder commands.", Assignee: "dev2@jiade.demo",
					Spec: "# loan shard: tiered overdue reminders\n\n## Task\n- Daily batch scans overdue notes → assembles reminder payloads per M1/M3.\n\n## Data\n- loan:overdue:{due_date} set cache; remind_logs.",
					Plan: "# loan shard plan\n\n- Phase 1: daily scan and tiering\n- Phase 2: reminder command queue\n- Phase 3: scan cursor and re-runs", Pipeline: "success"},
				{Repo: "reward", Title: "Reminder channel dispatch", Desc: "reward-side channel-preference resolution and multi-channel dispatch.", Assignee: "dev2@jiade.demo",
					Spec: "# reward shard: channel dispatch\n\n## Flow\n- Consume remind commands → resolve channel preference → dispatch via SMS/push/in-app.\n\n## Data\n- channel_prefs (customer_id × channel × enabled).",
					Plan: "# reward shard plan\n\n- Phase 1: preference resolution\n- Phase 2: multi-channel adapters\n- Phase 3: delivery receipts"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Overdue reminder — M1 dual channel SMS + push", Pre: "Given a note 5 days overdue with no preference set", Steps: "When the daily batch runs", Expected: "Then one SMS and one push", Result: "pass"},
				{Title: "[P1][US1] Overdue reminder — M3 includes amount breakdown", Pre: "Given a note 95 days overdue", Steps: "When the daily batch runs", Expected: "Then the reminder carries the breakdown and a repayment link", Result: "pass"},
				{Title: "[P2][US2] Overdue reminder — do-not-disturb downgrades to in-app", Pre: "Given the customer set do-not-disturb", Steps: "When the daily batch runs", Expected: "Then no SMS, in-app only", Result: ""},
			},
		},
		{
			Title: "Wealth Holdings Returns View", Month: 11, Day: 17, SprintB: true,
			PRD: `# Wealth Holdings Returns View (PRD)

## Background
The holdings page shows only yesterday's return figure, with no per-holding breakdown.

## Functional requirements
1. Returns aggregation: yesterday/this week/this month + per-product breakdown
2. NAV cache 600s, invalidated after end-of-day revaluation (TBD: whether today's return includes in-flight units)

## Acceptance criteria
- Holdings-page returns match the end-of-day ledger
- Page refreshes within 10 minutes of a NAV update`,
			EndState: "draft", RunMode: "waiting", RunNode: "B4",
			Reqs: []reqSeed{
				{Title: "Returns aggregation view", Desc: "Yesterday/week/month returns + per-product breakdown.", Ambiguity: "Whether today's return includes in-flight units awaits product", Repos: []string{"wealth"}},
				{Title: "NAV cache invalidation policy", Desc: "NAV cache 600s, actively invalidated after end-of-day revaluation.", Repos: []string{"wealth"}},
			},
			Shards: []shardSeed{
				{Repo: "wealth", Title: "Returns aggregation endpoint", Desc: "wealth returns-aggregation endpoint with product breakdown.", Assignee: "dev2@jiade.demo",
					Spec:     "# wealth shard: returns aggregation\n\n## Endpoints\n- GET /api/v1/wealth/holdings/{customerId} returns yesterday/week/month + product breakdown.\n\n## Data\n- holdings × nav_history aggregation.",
					Pipeline: "failed", PipelineErr: "2 unit tests failed: NAV rounding precision (4 vs 2 decimals)"},
				{Repo: "wealth", Title: "NAV cache invalidation", Desc: "NAV read cache 600s + active invalidation after end-of-day revaluation.", Assignee: "dev2@jiade.demo",
					Spec: "# wealth shard: NAV cache\n\n## Cache\n- wealth:nav:{product_id} TTL 600s.\n- After end-of-day revaluation completes, bulk-delete the day's keys.\n\n## Consistency\n- Origin reads take the latest nav_history snapshot."},
			},
		},
		{
			Title: "Loan Repayment Schedule Extension", Month: 11, Day: 17, SprintB: true,
			PRD: `# Loan Repayment Schedule Extension (PRD)

## Background
Customers with temporary cash strain can only repay in full early; there is no extension mechanism.

## Functional requirements
1. Extension rules: at most 2 extensions of 3 months each; the extension fee accrues on remaining principal
2. Debit date shifts after extension: moved to the first post-extension installment; the direct-debit agreement syncs

## Acceptance criteria
- Re-scheduled plan complete with no dropped installments
- Extension fee trial matches the actual charge`,
			EndState: "specified", RunMode: "running", RunNode: "B5",
			Reqs: []reqSeed{
				{Title: "Extension rules and fee calculation", Desc: "Count/term/rate rules and trial calculation.", Repos: []string{"loan"}},
				{Title: "Debit-date shift after extension", Desc: "Debit date deferred and the direct-debit agreement synced.", Repos: []string{"payment"}},
			},
			Shards: []shardSeed{
				{Repo: "loan", Title: "Extension rule engine", Desc: "loan extension-rule validation, fee calculation and schedule re-sequencing.", Assignee: "dev2@jiade.demo",
					Spec: "# loan shard: extension rule engine\n\n## Rules\n- At most 2 extensions × 3 months; fee = remaining principal × 0.3%.\n\n## Data\n- repayments re-sequenced (installment/amount/due date).",
					Plan: "# loan shard plan\n\n- Phase 1: rule validation and trial calculation\n- Phase 2: schedule re-sequencing transaction\n- Phase 3: extension ledger and reconciliation", Pipeline: "coding"},
				{Repo: "payment", Title: "Extension debit-date adjustment", Desc: "payment syncs the direct-debit agreement's debit date.", Assignee: "dev2@jiade.demo",
					Spec: "# payment shard: debit-date adjustment\n\n## Flow\n- Extension-success event → update the direct-debit agreement's debit date → notify the channel.\n\n## Data\n- deduction_agreements.next_due_date.",
					Plan: "# payment shard plan\n\n- Phase 1: event consumption\n- Phase 2: agreement update + channel sync\n- Phase 3: failure compensation", Pipeline: "waiting_review"},
			},
		},
		{
			Title: "Payment Failure Code Governance", Month: 11, Day: 16, SprintB: true,
			PRD: `# Payment Failure Code Governance (PRD)

## Background
Failure codes differ per channel; support and merchants cannot read them.

## Functional requirements
1. Unified failure-code dictionary: channel code → platform standard code → user-facing copy, a three-level mapping
2. Unmapped codes degrade to "Other" and raise a monitoring alert

## Acceptance criteria
- Dictionary covers ≥95% of channel codes
- Readable merchant-facing copy output 100%`,
			EndState: "planned", RunMode: "waiting", RunNode: "B6",
			Reqs: []reqSeed{
				{Title: "Unified failure-code dictionary", Desc: "Channel → standard → copy three-level mapping with degradation.", Repos: []string{"payment"}},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Failure-code governance — standard-code mapping lookup", Pre: "Given the dictionary configured", Steps: "When looking up channel code BAL_003", Expected: "Then standard code BALANCE_INSUFFICIENT with copy returns", Result: ""},
				{Title: "[P2][US1] Failure-code governance — unmapped code degrades", Pre: "Given a new unknown channel code", Steps: "When looking it up", Expected: "Then returns \"Other\" and raises an alert", Result: ""},
				{Title: "[P1][US2] Failure-code governance — merchant-facing copy output", Pre: "Given a merchant pulls payment results", Steps: "When the result carries a failure code", Expected: "Then the response includes a readable copy field", Result: ""},
			},
		},
		{
			Title: "Automated Loan Settlement Certificates", Month: 11, Day: 16, SprintB: true,
			PRD: `# Automated Loan Settlement Certificates (PRD)

## Background
Settlement certificates are issued manually today, delivered at T+2, drawing complaints.

## Functional requirements
1. Auto-generate a PDF certificate with e-signature after settlement
2. Amount in words and figures must match (tamper check)

## Acceptance criteria
- Downloadable within 5 minutes of settlement
- Words/figures amount check passes`,
			EndState: "accepted", RunMode: "waiting", RunNode: "B8",
			RelVersion:  "v2.1.0",
			RelNote:     "Feature: Automated Loan Settlement Certificates releasing v2.1.0 (being filled in). Auto PDF + e-signature.",
			RelRollback: "Turn off the auto-issue switch and fall back to manual orders.",
			Reqs: []reqSeed{
				{Title: "Settlement certificate PDF e-signature", Desc: "Settlement event drives PDF generation and e-signing.", Repos: []string{"loan"}},
			},
		},
		{
			Title: "Points Expiry Transparency", Month: 11, Day: 15, SprintB: true,
			PRD: `# Points Expiry Transparency (PRD)

## Background
Points expire in one year-end wipe; customers are surprised and complaints cluster.

## Functional requirements
1. Three reminder waves 30/7/1 days before expiry
2. Points detail page shows an earn/expire timeline

## Acceptance criteria
- Reminder delivery ≥99%
- Timeline consistent with the ledger view`,
			EndState: "in_test", RunMode: "running", RunNode: "B7",
			Reqs: []reqSeed{
				{Title: "30-days-before-expiry reminders", Desc: "Three waves per expiring batch (30/7/1 days).", Repos: []string{"reward"}},
			},
		},
		{
			Title: "Customer Risk Assessment Upgrade", Month: 11, Day: 16, SprintB: true,
			PRD: `# Customer Risk Assessment Upgrade (PRD)

## Background
The 2019 questionnaire has expired; regulators require the 2026 edition with suitability matching.

## Functional requirements
1. Versioned questionnaires; old results stay valid through a transition window
2. Suitability check: product risk level ≤ customer level

## Acceptance criteria
- During the window, old results may trade low-risk products
- New-questionnaire scores map to levels correctly`,
			EndState: "draft", RunMode: "running", RunNode: "B2",
			Reqs: []reqSeed{
				{Title: "Versioned questionnaires", Desc: "Questionnaire versioning and transition-window policy.", Repos: []string{"customer"}},
			},
		},
		{
			Title: "Credit Card Installment APR Transparency", Month: 11, Day: 16, SprintB: true,
			PRD: `# Credit Card Installment APR Transparency (PRD)

## Background
The installment fee basis (approximate APR) is not displayed; regulators require the annualized rate shown explicitly.

## Functional requirements
1. Installment page shows the approximate APR (IRR basis)
2. Fee trial table: installments × per-installment fee × total cost

## Acceptance criteria
- APR matches the regulatory basis (2 decimals)
- Trial table matches actual billed charges`,
			EndState: "draft", RunMode: "running", RunNode: "B3",
			Reqs: []reqSeed{
				{Title: "APR display basis", Desc: "IRR-basis approximate annualized rate display.", Repos: []string{"core-banking"}},
			},
		},
		{
			Title: "Cross-border Remittance KYC Hardening", Month: 11, Day: 15, SprintB: true,
			PRD: `# Cross-border Remittance KYC Hardening (PRD)

## Background
Beneficiary verification relies on manual spot checks; AML requires full verification.

## Functional requirements
1. Beneficiary list verification: whitelist + strong verification for first-time beneficiaries
2. Sanctions screening: full screening before remittance (TBD: list source and refresh cadence per compliance)

## Acceptance criteria
- 100% of sanctions-list hits blocked
- Whitelisted beneficiaries clear in seconds`,
			EndState: "draft", RunMode: "paused", RunNode: "B3",
			Reqs: []reqSeed{
				{Title: "Beneficiary list verification", Desc: "Whitelist + strong verification flow for first-time beneficiaries.", Repos: []string{"customer"}},
				{Title: "Sanctions screening", Desc: "Full sanctions-list screening before remittance.", Ambiguity: "List source (official/third-party) and refresh cadence await compliance", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "customer", Title: "Beneficiary list verification", Desc: "customer beneficiary profiles and whitelist verification.", Assignee: "dev2@jiade.demo"},
				{Repo: "risk", Title: "Sanctions screening integration", Desc: "risk sanctions-list service integration and hit interception.", Assignee: "dev2@jiade.demo"},
			},
		},
		{
			Title: "Precious Metals Auto-Invest Plans", Month: 11, Day: 15, SprintB: true,
			PRD: `# Precious Metals Auto-Invest Plans (PRD)

## Background
Customers want weekly/monthly gold accumulation to smooth price swings.

## Functional requirements
1. Auto-debit on the plan day; 2 retries on failure
2. Auto-invest units merged into holdings display

## Acceptance criteria
- Failed debits auto-retry without double charging
- Units land in holdings at T+1`,
			EndState: "draft", RunMode: "rejected", RunNode: "B2",
			Reqs: []reqSeed{
				{Title: "Auto-debit and failure retry", Desc: "Auto-debit on the plan day, 2 retries on failure.", Repos: []string{"wealth"}},
			},
		},
		{
			Title: "Wealth Product Detail Aggregation", Month: 11, Day: 18, SprintB: true,
			PRD: `# Wealth Product Detail Aggregation (PRD)

## Background
Product facts are spread across the product library, holdings and NAV pages; the detail page is incomplete.

## Functional requirements
1. Detail page aggregates product facts + current NAV + my holdings
2. NAV trend chart (last 30 days)

## Acceptance criteria
- The three sources agree
- Chart loads in <1s`,
			EndState: "draft", RunMode: "none",
			Reqs: []reqSeed{
				{Title: "Product facts and holdings merged view", Desc: "Detail-page aggregation of three sources.", Repos: []string{"wealth", "customer"}},
			},
		},
		{
			Title: "Points Redemption Mall", Month: 11, Day: 18, SprintB: true,
			PRD: `# Points Redemption Mall (PRD)

## Background
Points can only offset bills; redemption categories are thin.

## Functional requirements
1. Points + cash mixed-payment redemption
2. Inventory decrement with oversell protection

## Acceptance criteria
- Zero oversell
- Mixed-payment amounts computed correctly`,
			EndState: "draft", RunMode: "none",
			Reqs: []reqSeed{
				{Title: "Points offset and inventory decrement", Desc: "Mixed payment and oversell protection.", Repos: []string{"reward"}},
			},
		},
	},

	volDefects: []volDefectSeed{
		{Title: "Payment callback double-posts entries", Severity: "blocker", EndStatus: "open", FeatureKey: 5, Repo: "payment", Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo"},
		{Title: "Multi-currency balance decimals render inconsistently", Severity: "minor", EndStatus: "open", FeatureKey: featMain, Repo: "core-banking", Reporter: "qa2@jiade.demo"},
		{Title: "Limit check wrongly blocks transfers under daily cap", Severity: "major", EndStatus: "in_progress", FeatureKey: featShowcase, Repo: "payment", Transitions: []string{"in_progress"}, Reporter: "qa@jiade.demo", Assignee: "dev2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "Boundary issue on the daily-cumulative window resetting at midnight; fix in progress."}}},
		{Title: "Statement CSV amount columns misaligned", Severity: "major", EndStatus: "fixed", FeatureKey: 1, Repo: "payment", Transitions: []string{"in_progress", "fixed"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "Thousands-separator parsing error; fixed, awaiting verification."}}},
		{Title: "KYC duplicate submissions not idempotent", Severity: "minor", EndStatus: "verified", FeatureKey: 10, Repo: "customer", Transitions: []string{"in_progress", "fixed", "verified"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "Regression passed; closing."}}},
		{Title: "Holdings return amount jumps during overnight revaluation", Severity: "major", EndStatus: "rejected", FeatureKey: 3, Repo: "wealth", Reason: "Expected behavior: returns refresh continuously inside the end-of-day revaluation window, not a defect; suggest adding a timestamp note on the page.", Transitions: []string{"rejected"}, Reporter: "qa2@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "The 23:50-00:10 revaluation window is normal batch processing; returned to the reporter to confirm."}}},
		{Title: "Points-expiry reminder SMS sent twice", Severity: "minor", EndStatus: "wont_fix", FeatureKey: 7, Repo: "reward", Reason: "Caused by channel-side retries; the SMS platform has fixed its retry policy — no fix on our side.", Transitions: []string{"wont_fix"}, Reporter: "qa@jiade.demo",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "Confirmed with the SMS platform; fixed on the channel side."}}},
		{Title: "Settlement certificate words/figures mismatch", Severity: "major", EndStatus: "open", FeatureKey: 6, Repo: "loan", Reporter: "qa2@jiade.demo"},
	},

	volPipelines: []volPipelineSeed{
		{FeatureKey: 0, ShardIdx: 0, Status: "success"},
		{FeatureKey: 0, ShardIdx: 1, Status: "success"},
		{FeatureKey: 2, ShardIdx: 0, Status: "success"},
		{FeatureKey: 3, ShardIdx: 0, Status: "failed", ErrText: "2 unit tests failed: NAV rounding precision (4 vs 2 decimals)"},
		{FeatureKey: 4, ShardIdx: 0, Status: "coding", Stage: "coding"},
		{FeatureKey: 4, ShardIdx: 1, Status: "waiting_review", Stage: "reporting"},
	},

	volChat: []chatSessionSeed{
		{Title: "Limit configuration discussion", Summary: "Discussed transfer limits configured by customer tier and next-day effectivity.",
			Msgs: [][2]string{
				{"user", "Are transfer limits configured by customer tier? When do changes take effect?"},
				{"assistant", "Per platform materials: intra-bank transfer limits are configured by customer tier (standard/gold/private banking) via the customer service's limit-parameter endpoints, effective next day [1]."},
			}},
		{Title: "Balance cache policy",
			Msgs: [][2]string{
				{"user", "What is the balance-inquiry cache policy? Is it invalidated after a successful payment?"},
				{"assistant", "core-banking balance inquiry uses the core:balance:{account_id} cache, TTL 300s; after successful posting the key is deleted in saga-compensation order (post first, then delete the key) [1]."},
			}},
	},

	gatePassComment:  "demo preset: approved",
	rejectReason:     "Compliance review failed: auto-invest categories need compliance sign-off before initiation",
	reqRepoReasonFmt: "demo seed: requirement entry attached to %s",
	defectDescPrefix: "Demo-seeded defect: ",
	exploreTitleFmt:  "# Exploration report: %s\n\n",
	exploreLineFmt:   "- %s: %s — relevant modules located, change surface contained.\n",
	kbSpecFrozenFmt:  "[%s] spec frozen v%d",
	kbReleaseFmt:     "[%s] release %s",
	kbCaseSummaryFmt: "\n\n## Case execution\n- passed %d\n- failed 0\n",
	testEnv:          "staging",
	dbDescExtSuffix:  " (sprint 2 extension: see new tables)",
}
