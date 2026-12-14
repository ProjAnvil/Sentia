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
	mainShardSpecV1: `# System Requirement Spec: Balance Inquiry and Cache Invalidation (core-banking)

**Feature**: Corporate Account Balance Inquiry
**Source requirement**: PRD "Corporate Account Balance Inquiry" §Functional 1/2
**Microservice**: core-banking
**Document status**: Final (v1)

## 1. Background and Goals

Corporate customers query real-time balances on web banking and at the counter. The read path
currently goes straight to the ledger store, cache hit rates are low, and peak P99 drifts
toward 500ms. This system requirement converges balance inquiry into a standard core-banking
read endpoint with a short-TTL cache plus payment-posting-linked invalidation, keeping P99
under 200ms.

## 2. User Scenarios

- US-1 As a corporate customer, I want the balance on web banking to agree with the books within 1 second, so I can plan the day's cash position.
- US-2 As a teller, I want the inquiry result to carry currency and held amounts, so I never mis-convert by mouth.
- US-3 As the on-call operator, I want an independent monitor and kill-switch for the balance path so a cache failure degrades to origin reads, not an outage.

### Edge Cases

- EC-1 Between payment posting and cache deletion there is a window of at most 1s; reading a stale balance inside it is accepted semantics (per PRD acceptance).
- EC-2 Multi-currency accounts return the account's primary currency; no cross-currency conversion.
- EC-3 Fully held accounts (holds covering the balance) still return both balance and available; presentation is the caller's choice.

## 3. Requirements

- FR-001 MUST provide GET /api/v1/accounts/{id}/balance returning balance, currency, available_balance, held_amount, P99 < 200ms.
- FR-002 MUST cache reads at core:balance:{account_id}, TTL 300s, string+json.
- FR-003 MUST delete the cache key after a successful payment saga posting (compensation order: post first, then delete; the delete rides the same batch as the double-entry transaction).
- FR-004 MUST audit-log every query (account, channel, latency, hit flag), retained 180 days.
- FR-005 SHOULD degrade to direct ledger reads with an alert when the cache fabric fails; the endpoint never goes wholly dark.
- FR-006 MUST honor the currency enum (CNY/USD/HKD, extensible); unknown-currency accounts return ENUM_INVALID.

### Key Entities

- accounts: balance snapshot source (balance is the primary-book balance).
- ledger_entries: double-entry journal; reversals write counter-entries; the snapshot reconciles against the running journal total.
- holds: in-flight holds; available_balance = balance - Σ placed holds.

## 4. API Contract

### GET /api/v1/accounts/{id}/balance

| Param | In | Type | Required | Notes |
| --- | --- | --- | --- | --- |
| id | path | string | yes | account number |

Response (200):

~~~json
{
  "account_id": "622200001111",
  "currency": "CNY",
  "balance": "1000000.00",
  "available_balance": "940000.00",
  "held_amount": "60000.00",
  "as_of": "2026-11-20T10:00:00Z"
}
~~~

Errors: ACCOUNT_NOT_FOUND (404), ENUM_INVALID (422).

## 5. Data and Cache Design

| Cache key | TTL | Structure | Invalidation |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s | string(json) | deleted after successful posting |

- Origin path: accounts snapshot + holds aggregation; per-account QPS ceiling designed at 1000 (PRD non-functional).
- Failed deletes retry 3 times then land on a compensation queue; the saga main flow is never blocked.

## 6. Success Criteria

- SC-101 Cache hits agree with origin reads (including the available_balance semantics).
- SC-102 Balance refreshes within 1s after a payment (stale window <=1s).
- SC-103 Under 1000 QPS load P99 < 200ms with no degradation.
- SC-104 Every query is retrievable from the audit log.

## 7. Assumptions and Dependencies

- Depends on payment saga posting events (post-then-invalidate ordering constraint).
- Counter and web banking share this endpoint; channel differences ride gateway headers.
- TBD (inherited from PRD): binlog push vs double delete for invalidation, pending architecture review; currently synchronous delete + compensation.`,
	mainShardSpecV2: `# System Requirement Spec: Balance Inquiry and Cache Invalidation (core-banking)

**Feature**: Corporate Account Balance Inquiry
**Source requirement**: PRD "Corporate Account Balance Inquiry" §Functional 1/2
**Microservice**: core-banking
**Document status**: In review (v2 revision)

> Revision note (v2, in review): three changes from the finalized v1 after the pilot — batch
> balance inquiry added (FR-107), TTL jitter against cache stampedes (FR-102 adjusted), audit
> gains a channel passthrough field (FR-104 adjusted).

## 1. Background and Goals

Corporate customers query real-time balances on web banking and at the counter. The read path
currently goes straight to the ledger store, cache hit rates are low, and peak P99 drifts
toward 500ms. This system requirement converges balance inquiry into a standard core-banking
read endpoint with a short-TTL cache plus payment-posting-linked invalidation, keeping P99
under 200ms.

## 2. User Scenarios

- US-1 As a corporate customer, I want the balance on web banking to agree with the books within 1 second, so I can plan the day's cash position.
- US-2 As a teller, I want the inquiry result to carry currency and held amounts, so I never mis-convert by mouth.
- US-3 As the on-call operator, I want an independent monitor and kill-switch for the balance path so a cache failure degrades to origin reads, not an outage.
- US-4 As a relationship manager, I want to pull the balances of all accounts under one customer in one call before client reporting (added, v2).

### Edge Cases

- EC-1 Between payment posting and cache deletion there is a window of at most 1s; reading a stale balance inside it is accepted semantics (per PRD acceptance).
- EC-2 Multi-currency accounts return the account's primary currency; no cross-currency conversion.
- EC-3 Fully held accounts (holds covering the balance) still return both balance and available; presentation is the caller's choice.
- EC-4 Batch inquiry caps at 50 accounts per call; above that returns VALIDATION_INVALID_PARAM (added, v2).

## 3. Requirements

- FR-101 MUST provide GET /api/v1/accounts/{id}/balance returning balance, currency, available_balance, held_amount, P99 < 200ms.
- FR-102 MUST cache reads at core:balance:{account_id}, TTL 300s +/-30s random jitter (v2: defuses synchronized expiry), string+json.
- FR-103 MUST delete the cache key after a successful payment saga posting (compensation order: post first, then delete; the delete rides the same batch as the double-entry transaction).
- FR-104 MUST audit-log every query (account, channel, latency, hit flag, channel passthrough id), retained 180 days.
- FR-105 SHOULD degrade to direct ledger reads with an alert when the cache fabric fails; the endpoint never goes wholly dark.
- FR-106 MUST honor the currency enum (CNY/USD/HKD, extensible); unknown-currency accounts return ENUM_INVALID.
- FR-107 MUST provide POST /api/v1/accounts/balances:batch for batch balance inquiry, <=50 accounts per call (added, v2).

### Key Entities

- accounts: balance snapshot source (balance is the primary-book balance).
- ledger_entries: double-entry journal; reversals write counter-entries; the snapshot reconciles against the running journal total.
- holds: in-flight holds; available_balance = balance - Σ placed holds.

## 4. API Contract

### GET /api/v1/accounts/{id}/balance

| Param | In | Type | Required | Notes |
| --- | --- | --- | --- | --- |
| id | path | string | yes | account number |

Response (200):

~~~json
{
  "account_id": "622200001111",
  "currency": "CNY",
  "balance": "1000000.00",
  "available_balance": "940000.00",
  "held_amount": "60000.00",
  "as_of": "2026-11-20T10:00:00Z"
}
~~~

### POST /api/v1/accounts/balances:batch (added, v2)

Request: {"account_ids": ["622200001111", "622200001112"]}; the response is an array of the same shape; a failing account does not fail the batch (error items carry a code).

Errors: ACCOUNT_NOT_FOUND (404), ENUM_INVALID (422), VALIDATION_INVALID_PARAM (422).

## 5. Data and Cache Design

| Cache key | TTL | Structure | Invalidation |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s+/-30s | string(json) | deleted after successful posting |

- Origin path: accounts snapshot + holds aggregation; per-account QPS ceiling designed at 1000 (PRD non-functional).
- Failed deletes retry 3 times then land on a compensation queue; the saga main flow is never blocked.

## 6. Success Criteria

- SC-101 Cache hits agree with origin reads (including the available_balance semantics).
- SC-102 Balance refreshes within 1s after a payment (stale window <=1s).
- SC-103 Under 1000 QPS load P99 < 200ms with no degradation.
- SC-104 Every query is retrievable from the audit log.
- SC-105 Batch endpoint returns within one call for <=50 accounts, whole-batch P99 < 500ms (added, v2).

## 7. Assumptions and Dependencies

- Depends on payment saga posting events (post-then-invalidate ordering constraint).
- Counter and web banking share this endpoint; channel differences ride gateway headers.
- TBD (inherited from PRD): binlog push vs double delete for invalidation, pending architecture review; currently synchronous delete + compensation.`,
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
			Spec: `# System Requirement Spec: Transfer Limit Check (payment)

**Feature**: Intra-bank Transfer Limit Management
**Source requirement**: BR "Transfer limit check"
**Microservice**: payment
**Document status**: Final (v1)

## 1. Background and Goals

Personal intra-bank transfers must check single and daily cumulative limits; over-limit goes
to manual review rather than outright rejection. Checks are today scattered across services
with inconsistent rules; this system requirement converges them into a pre-origination aspect
on the payment transfer chain, with transfer_limits as the single source of truth.

## 2. User Scenarios

- US-1 As a retail customer, when my transfer exceeds a limit I want it routed to manual review instead of failing outright, completing once approved.
- US-2 As a risk reviewer, I want the over-limit event to arrive with tier, amount, and daily totals already assembled so I never stitch context by hand.

### Edge Cases

- EC-1 Daily cumulative resets on calendar-day boundaries (UTC+8; aggregates transfers that are settled or in flight today).
- EC-2 A missing customer tier falls back to standard-tier defaults with an alert (matching the customer-side contract).
- EC-3 A transfer parked for review terminates automatically after 24h and notifies the customer.

## 3. Requirements

- FR-001 MUST check single_limit / daily_limit in order before POST /api/v1/transfers proceeds; any breach routes to manual review.
- FR-002 MUST source limits solely from transfer_limits (customer tier x limit type); the daily total aggregates today's transfers (settled + in flight).
- FR-003 MUST emit a transfers.over_limit event (tier, single/daily amounts, overage) and park the payment in review status.
- FR-004 MUST let the review callback (approve/reject) drive the saga onward or terminate it.
- FR-005 SHOULD keep the aspect P99 < 15ms so it never becomes the transfer bottleneck.

### Key Entities

- transfer_limits: tier x limit type (single/daily) configuration table.
- transfers: transfer orders; daily aggregate over "settled + in flight today".
- pay:daily_used:{customer_id}: daily-used counter cache (rolling calendar day).

## 4. API Contract

### POST /api/v1/transfers (limit-relevant fields)

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| from_account / to_account / amount | string | yes | unchanged |

Limit-relevant response: on breach status=review with review_order_id; pre-existing error codes unchanged.

## 5. Data and Cache Design

- transfer_limits migration: tier, limit_type, limit_value, effective_date; seeds cover standard/gold/private x single/daily.
- Daily counter: Redis pay:daily_used:{customer_id}, TTL 86400s rolling day; reconciled daily against the transfers aggregate.

## 6. Success Criteria

- SC-101 Within-limit transfers originate normally; over-limit creates a review order and parks the payment.
- SC-102 Daily cumulative rolls on calendar days and resets across days.
- SC-103 Missing tier falls back to defaults with an alert.
- SC-104 Review rejection terminates the payment and notifies the customer.

## 7. Assumptions and Dependencies

- Depends on customer for kyc_level (tier source); depends on risk to consume over_limit events.
- Limit parameter changes take effect next day (per the customer-side snapshot contract).`,
			SpecV2: `# System Requirement Spec: Transfer Limit Check (payment)

**Feature**: Intra-bank Transfer Limit Management
**Source requirement**: BR "Transfer limit check"
**Microservice**: payment
**Document status**: In review (v2 revision)

> Revision note (v2, in review): pilot feedback on the finalized v1 — a green channel for
> whitelisted clients (FR-106, single limit +50%), review parking window tightened 24h -> 4h
> (FR-104 adjusted).

## 1. Background and Goals

Personal intra-bank transfers must check single and daily cumulative limits; over-limit goes
to manual review rather than outright rejection. Checks are today scattered across services
with inconsistent rules; this system requirement converges them into a pre-origination aspect
on the payment transfer chain, with transfer_limits as the single source of truth.

## 2. User Scenarios

- US-1 As a retail customer, when my transfer exceeds a limit I want it routed to manual review instead of failing outright, completing once approved.
- US-2 As a risk reviewer, I want the over-limit event to arrive with tier, amount, and daily totals already assembled so I never stitch context by hand.
- US-3 As a private-banking advisor, my whitelisted clients want a green channel for large transfers without per-transfer review (added, v2).

### Edge Cases

- EC-1 Daily cumulative resets on calendar-day boundaries (UTC+8; aggregates transfers that are settled or in flight today).
- EC-2 A missing customer tier falls back to standard-tier defaults with an alert (matching the customer-side contract).
- EC-3 A transfer parked for review terminates automatically after 4h and notifies the customer (v2: tightened from 24h).
- EC-4 The green channel lifts only the single limit; daily totals stay untouched (added, v2).

## 3. Requirements

- FR-101 MUST check single_limit / daily_limit in order before POST /api/v1/transfers proceeds; any breach routes to manual review.
- FR-102 MUST source limits solely from transfer_limits (customer tier x limit type); the daily total aggregates today's transfers (settled + in flight).
- FR-103 MUST emit a transfers.over_limit event (tier, single/daily amounts, overage) and park the payment in review status.
- FR-104 MUST let the review callback (approve/reject) drive the saga onward or terminate it; parking beyond 4h auto-terminates (v2 adjusted).
- FR-105 SHOULD keep the aspect P99 < 15ms so it never becomes the transfer bottleneck.
- FR-106 MUST lift the single limit by 50% for whitelisted clients; the risk side owns the whitelist with instant effect (added, v2).

### Key Entities

- transfer_limits: tier x limit type (single/daily) configuration table.
- transfers: transfer orders; daily aggregate over "settled + in flight today".
- pay:daily_used:{customer_id}: daily-used counter cache (rolling calendar day).

## 4. API Contract

### POST /api/v1/transfers (limit-relevant fields)

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| from_account / to_account / amount | string | yes | unchanged |

Limit-relevant response: on breach status=review with review_order_id; a green-channel hit responds green_channel=true (v2).

## 5. Data and Cache Design

- transfer_limits migration: tier, limit_type, limit_value, effective_date; seeds cover standard/gold/private x single/daily.
- Daily counter: Redis pay:daily_used:{customer_id}, TTL 86400s rolling day; reconciled daily against the transfers aggregate.

## 6. Success Criteria

- SC-101 Within-limit transfers originate normally; over-limit creates a review order and parks the payment.
- SC-102 Daily cumulative rolls on calendar days and resets across days.
- SC-103 Missing tier falls back to defaults with an alert.
- SC-104 Review rejection terminates the payment and notifies the customer; parking beyond 4h auto-terminates (v2).
- SC-105 Whitelisted large transfers pass without review while daily totals stay enforced (added, v2).

## 7. Assumptions and Dependencies

- Depends on customer for kyc_level (tier source); depends on risk to consume over_limit events and own the whitelist.
- Limit parameter changes take effect next day (per the customer-side snapshot contract).`,
			Plan: `# Implementation Plan: Transfer Limit Check (payment)

**Spec baseline**: System Requirement Spec "Transfer Limit Check" v1 (final)
**Microservice**: payment
**Document status**: Final (v1)

## 1. Summary

Land the transfer_limits configuration and daily counter first, then the check aspect with
the over-limit event and review callback resumption, closing with tests and regression.

## 2. Technical Context

- Language/framework: Go (gin); demo stub repo payment (cmd/payment + internal/{domain,service}).
- Key dependencies: transfer_limits table, transfers aggregate, Redis pay:daily_used:{customer_id}.
- Aspect form: standalone middleware behind the limit_check_enabled kill-switch.

## 3. Tasks

### Phase 1: table migration and seed data (3 pts)

- [T-101] P1 transfer_limits migration (tier/limit_type/limit_value/effective_date) + rollback script.
- [T-102] P2 Seeds: standard/gold/private x single/daily, six rows; daily-counter init job.

### Phase 2: check aspect + over-limit event (5 pts)

- [T-103] P1 Limit-check middleware (single then daily); on breach park in review and emit transfers.over_limit.
- [T-104] P1 Daily counter read/write (Redis INCR + daily reconciliation against the transfers aggregate).
- [T-105] P2 Review callback endpoints: approve resumes the saga / reject terminates and notifies.

### Phase 3: unit tests and regression (2 pts)

- [T-106] P1 Unit tests: limit boundaries (exact / one cent over), cross-day reset, missing-tier fallback.
- [T-107] P2 Regression: transfer chain P99 delta <5ms with the aspect on; full pass.

## 4. Dependencies

- T-103 depends on T-101 (schema first); T-104 depends on T-102.
- T-105 needs the risk-side callback contract (external integration; enter testing 2 days early).

## 5. Risks and Rollback

- Aspect failure: limit_check_enabled off falls through to the original chain (rollback plan).
- Counter drift: the transfers aggregate is authoritative; daily reconciliation alerts on divergence.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 5 |
| Phase 3 | 2 |
| Total | 10 |`},
		{ReqIdx: 0, Repo: "risk", Title: "Over-limit manual review", Desc: "risk receives over-limit events, files review orders, writes decisions back to payment.",
			Spec: `# System Requirement Spec: Over-limit Manual Review (risk)

**Feature**: Intra-bank Transfer Limit Management
**Source requirement**: BR "Transfer limit check"
**Microservice**: risk
**Document status**: Final (v1)

## 1. Background and Goals

Over-limit transfers land in risk for manual review: consume payment's over_limit events into
review orders, let reviewers decide, then call payment back to resume or terminate. Goals:
100% traceability of over-limit items and conclusions within SLA.

## 2. User Scenarios

- US-1 As a risk reviewer, I want tier, single/daily amounts, and overage on one screen so I can decide in one pass.
- US-2 As a compliance auditor, I want every order's decision, operator, and latency retrievable.

### Edge Cases

- EC-1 Duplicate event delivery: dedupe on (transfer_id, attempt).
- EC-2 Callback to payment fails: the order parks in callback_pending, retries 5 times, then escalates to a human.
- EC-3 Decision vs payment-state race: the order state machine is authoritative; late callbacks are dropped but logged.

## 3. Requirements

- FR-001 MUST consume transfers.over_limit into review_orders (with tier, amount, cumulative, overage snapshot).
- FR-002 MUST call payment back per decision (approve/reject) and record it in authorizations.
- FR-003 MUST run the order state machine open -> decided -> callback_done with full trail (operator, time, note).
- FR-004 MUST consume idempotently (transfer_id + attempt dedupe).
- FR-005 SHOULD sort the review queue by remaining SLA.

### Key Entities

- review_orders: review orders (order no, transfer_id, snapshot, status, SLA).
- authorizations: decision trail (decision, operator, time).

## 4. API Contract

### Callbacks into payment

approve -> POST payment internal endpoint /internal/transfers/{id}/resume; reject -> /internal/transfers/{id}/terminate.

### Review queue (existing endpoint extension)

List items gain: tier, single_limit, daily_used, over_amount, sla_deadline.

## 5. Data and Cache Design

- review_orders migration: order_no, transfer_id, snapshot(json), status, sla_deadline, decided_by, decided_at.
- authorizations reused, plus a transfer_id correlation column.

## 6. Success Criteria

- SC-101 100% of over-limit events become orders; duplicates never double-create.
- SC-102 Decisions correctly drive payment resumption/termination.
- SC-103 The full order lifecycle is auditable.

## 7. Assumptions and Dependencies

- Depends on payment's event contract and internal callback endpoints.
- Reviewers work within SLA; timeout escalation follows the existing on-call mechanism.`,
			SpecV2: `# System Requirement Spec: Over-limit Manual Review (risk)

**Feature**: Intra-bank Transfer Limit Management
**Source requirement**: BR "Transfer limit check"
**Microservice**: risk
**Document status**: In review (v2 revision)

> Revision note (v2, in review): aligned with payment v2 — parking window 24h -> 4h
> (FR-103 adjusted), whitelisted clients skip orders and leave an event trail only
> (FR-106 added).

## 1. Background and Goals

Over-limit transfers land in risk for manual review: consume payment's over_limit events into
review orders, let reviewers decide, then call payment back to resume or terminate. Goals:
100% traceability of over-limit items and conclusions within SLA.

## 2. User Scenarios

- US-1 As a risk reviewer, I want tier, single/daily amounts, and overage on one screen so I can decide in one pass.
- US-2 As a compliance auditor, I want every order's decision, operator, and latency retrievable.

### Edge Cases

- EC-1 Duplicate event delivery: dedupe on (transfer_id, attempt).
- EC-2 Callback to payment fails: the order parks in callback_pending, retries 5 times, then escalates to a human.
- EC-3 Decision vs payment-state race: the order state machine is authoritative; late callbacks are dropped but logged.
- EC-4 Green-channel (whitelisted) events create no order, only an event trail (added, v2).

## 3. Requirements

- FR-001 MUST consume transfers.over_limit into review_orders (with tier, amount, cumulative, overage snapshot).
- FR-002 MUST call payment back per decision (approve/reject) and record it in authorizations.
- FR-003 MUST run the order state machine open -> decided -> callback_done; undecided orders auto-terminate past 4h with notification (v2 adjusted).
- FR-004 MUST consume idempotently (transfer_id + attempt dedupe).
- FR-005 SHOULD sort the review queue by remaining SLA.
- FR-006 MUST leave whitelisted (green-channel) events as trail only, no order (added, v2).

### Key Entities

- review_orders: review orders (order no, transfer_id, snapshot, status, SLA).
- authorizations: decision trail (decision, operator, time).

## 4. API Contract

### Callbacks into payment

approve -> POST payment internal endpoint /internal/transfers/{id}/resume; reject -> /internal/transfers/{id}/terminate.

### Review queue (existing endpoint extension)

List items gain: tier, single_limit, daily_used, over_amount, sla_deadline, green_channel.

## 5. Data and Cache Design

- review_orders migration: order_no, transfer_id, snapshot(json), status, sla_deadline, decided_by, decided_at.
- authorizations reused, plus a transfer_id correlation column.

## 6. Success Criteria

- SC-101 100% of over-limit events become orders; duplicates never double-create.
- SC-102 Decisions correctly drive payment resumption/termination.
- SC-103 The full order lifecycle is auditable.
- SC-104 Whitelisted events produce no order but remain queryable in the trail (added, v2).

## 7. Assumptions and Dependencies

- Depends on payment's event contract and internal callback endpoints (including the green-channel flag).
- Reviewers work within SLA; timeout escalation follows the existing on-call mechanism.`,
			Plan: `# Implementation Plan: Over-limit Manual Review (risk)

**Spec baseline**: System Requirement Spec "Over-limit Manual Review" v1 (final)
**Microservice**: risk
**Document status**: Final (v1)

## 1. Summary

Three steps on the risk side: event consumption with order persistence, the decision
callback, then reconciliation and cases.

## 2. Technical Context

- Language/framework: Go (demo stub repo risk: cmd/risk + internal/{domain,service}).
- Key dependencies: transfers.over_limit events, review_orders/authorizations tables, payment internal callback endpoints.

## 3. Tasks

### Phase 1: event consumption and order persistence (3 pts)

- [T-111] P1 over_limit consumer (idempotent: transfer_id+attempt), order state machine open->decided->callback_done.
- [T-112] P2 Snapshot fields denormalized into the order (tier/limits/cumulative/overage) so the queue needs no second lookup.

### Phase 2: approval callback (3 pts)

- [T-113] P1 Decision endpoints: approve/reject -> call payment resume/terminate.
- [T-114] P2 Callback failure compensation (callback_pending + 5 retries + human escalation alert).

### Phase 3: reconciliation cases (2 pts)

- [T-115] P1 Consumption reconciliation job (events vs orders).
- [T-116] P2 Review regression cases: duplicate events, racing callbacks, SLA ordering.

## 4. Dependencies

- T-113 needs the payment internal endpoint integration (contract first).
- T-115 runs only after T-111/T-113 are fully live.

## 5. Risks and Rollback

- Consumer backlog: horizontal scaling; failed persists go to a dead-letter queue for manual replay.
- Callback races: the order state machine stays the single source of truth.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 8 |`},
		{ReqIdx: 1, Repo: "customer", Title: "Limit parameter configuration", Desc: "customer serves tier and limit parameter configuration, effective next day.",
			Spec: `# System Requirement Spec: Limit Parameter Configuration (customer)

**Feature**: Intra-bank Transfer Limit Management
**Source requirement**: BR "Limit parameter configuration"
**Microservice**: customer
**Document status**: Final (v1)

## 1. Background and Goals

Limit parameters are configured per customer tier and take effect the next day. customer owns
the tier (kyc_level) and the parameter surface: query and configuration endpoints, backed by
a snapshot table that carries the next-day semantics so configuration drift never splits the
rules.

## 2. User Scenarios

- US-1 As an operations staffer, after adjusting a tier's limits I want today's in-flight transfers checked against the old values and tomorrow's against the new ones.
- US-2 As a downstream service (payment), I want one call returning a customer's full effective limit set without stitching tier mappings myself.

### Edge Cases

- EC-1 Empty tier field: fall back to standard-tier defaults and return fallback=true.
- EC-2 Multiple changes on one day: only the last enters the next-day snapshot.
- EC-3 Tier change and limit change on the same day: snapshots merge by effective date; the tier's end-of-day value wins.

## 3. Requirements

- FR-001 MUST serve GET /api/v1/customers/{id}/limits returning the effective limit set (single/daily) and the tier source.
- FR-002 MUST accept PUT /api/v1/customers/{id}/limits, saving into the next-day snapshot (effective_date = change date + 1).
- FR-003 MUST version customer_limits snapshots by effective date; reads take the greatest effective_date <= today.
- FR-004 MUST audit every change (operator, old value, new value, effective date).
- FR-005 SHOULD cache reads 60s and invalidate eagerly on change.

### Key Entities

- customers.kyc_level: tier source.
- customer_limits: limit snapshots (tier, limit_type, limit_value, effective_date).

## 4. API Contract

### GET /api/v1/customers/{id}/limits

Response (200): {"tier": "gold", "fallback": false, "limits": {"single": "500000.00", "daily": "1000000.00"}, "effective_date": "2026-11-19"}

### PUT /api/v1/customers/{id}/limits

Request: {"limits": {"single": "800000.00", "daily": "2000000.00"}}; response 200 {"effective_date": "2026-11-21"}.

## 5. Data and Cache Design

- customer_limits unique on (tier, limit_type, effective_date); reads by (tier, greatest effective_date <= today).
- Read cache cust:limits:{tier}, TTL 60s, deleted eagerly after PUT.

## 6. Success Criteria

- SC-101 Changes take effect next day; today still uses the old values.
- SC-102 Missing tier falls back to defaults with the fallback flag.
- SC-103 Same-day repeated changes: only the last sticks.
- SC-104 Every change is auditable.

## 7. Assumptions and Dependencies

- payment is the primary consumer (its FR-102 reads this snapshot as truth).
- Tier master data lives in the core customer system; this service mirrors it read-only.`,
			SpecV2: `# System Requirement Spec: Limit Parameter Configuration (customer)

**Feature**: Intra-bank Transfer Limit Management
**Source requirement**: BR "Limit parameter configuration"
**Microservice**: customer
**Document status**: In review (v2 revision)

> Revision note (v2, in review): review feedback on the finalized v1 — staged rollout by
> account-number tail (FR-106), tier-change event push (FR-107); snapshot semantics unchanged.

## 1. Background and Goals

Limit parameters are configured per customer tier and take effect the next day. customer owns
the tier (kyc_level) and the parameter surface: query and configuration endpoints, backed by
a snapshot table that carries the next-day semantics so configuration drift never splits the
rules.

## 2. User Scenarios

- US-1 As an operations staffer, after adjusting a tier's limits I want today's in-flight transfers checked against the old values and tomorrow's against the new ones.
- US-2 As a downstream service (payment), I want one call returning a customer's full effective limit set without stitching tier mappings myself.
- US-3 As the operations lead, I want a bank-wide limit change rolled out by tail-number batches with per-batch rollback (added, v2).

### Edge Cases

- EC-1 Empty tier field: fall back to standard-tier defaults and return fallback=true.
- EC-2 Multiple changes on one day: only the last enters the next-day snapshot.
- EC-3 Tier change and limit change on the same day: snapshots merge by effective date; the tier's end-of-day value wins.
- EC-4 Gray batches take precedence over the full-scope configuration while both exist (added, v2).

## 3. Requirements

- FR-101 MUST serve GET /api/v1/customers/{id}/limits returning the effective limit set (single/daily) and the tier source.
- FR-102 MUST accept PUT /api/v1/customers/{id}/limits, saving into the next-day snapshot (effective_date = change date + 1).
- FR-103 MUST version customer_limits snapshots by effective date; reads take the greatest effective_date <= today.
- FR-104 MUST audit every change (operator, old value, new value, effective date).
- FR-105 SHOULD cache reads 60s and invalidate eagerly on change.
- FR-106 MUST support staged rollout by account-number tail (1/3, 2/3, full) with per-batch rollback (added, v2).
- FR-107 MUST push tier.changed events when kyc_level moves so downstream caches self-invalidate (added, v2).

### Key Entities

- customers.kyc_level: tier source.
- customer_limits: limit snapshots (tier, limit_type, limit_value, effective_date, gray_batch).

## 4. API Contract

### GET /api/v1/customers/{id}/limits

Response (200): {"tier": "gold", "fallback": false, "limits": {"single": "500000.00", "daily": "1000000.00"}, "effective_date": "2026-11-19", "gray_batch": "full"}

### PUT /api/v1/customers/{id}/limits

Request: {"limits": {"single": "800000.00", "daily": "2000000.00"}, "gray": "tail-3"}; response 200 {"effective_date": "2026-11-21", "gray_batch": "tail-3"}.

## 5. Data and Cache Design

- customer_limits unique on (tier, limit_type, effective_date, gray_batch); reads by (tier, greatest effective_date <= today, gray precedence).
- Read cache cust:limits:{tier}, TTL 60s, deleted eagerly after PUT.

## 6. Success Criteria

- SC-101 Changes take effect next day; today still uses the old values.
- SC-102 Missing tier falls back to defaults with the fallback flag.
- SC-103 Same-day repeated changes: only the last sticks.
- SC-104 Every change is auditable.
- SC-105 Gray batches roll back independently without touching the full scope (added, v2).
- SC-106 Tier-change events reach downstream within 5s and invalidate caches (added, v2).

## 7. Assumptions and Dependencies

- payment is the primary consumer (its FR-102 reads this snapshot as truth).
- Tier master data lives in the core customer system; this service mirrors it read-only.`,
			Plan: `# Implementation Plan: Limit Parameter Configuration (customer)

**Spec baseline**: System Requirement Spec "Limit Parameter Configuration" v1 (final)
**Microservice**: customer
**Document status**: Final (v1)

## 1. Summary

Stand up the snapshot table and effective-date semantics first, then the configuration
endpoints with change audit, closing with cache invalidation and regression.

## 2. Technical Context

- Language/framework: Go (demo stub repo customer: cmd/customer + internal/{domain,service}).
- Key dependencies: customers.kyc_level, customer_limits snapshot table, audit pipeline.

## 3. Tasks

### Phase 1: parameter table and effective-date semantics (3 pts)

- [T-121] P1 customer_limits migration (unique tier+limit_type+effective_date) and the "greatest effective_date <= today" DAO.
- [T-122] P2 Seeds: three tiers x single/daily baselines.

### Phase 2: configuration endpoints + change audit (3 pts)

- [T-123] P1 GET/PUT /api/v1/customers/{id}/limits (fallback semantics + audit).
- [T-124] P2 Same-day repeated changes collapse (only the last enters the next-day snapshot).

### Phase 3: cache invalidation (2 pts)

- [T-125] P1 cust:limits:{tier} read cache (TTL 60s) + eager delete after PUT.
- [T-126] P2 Regression: next-day effect, fallback, audit — three case groups.

## 4. Dependencies

- T-123 depends on T-121; T-125 depends on T-123.
- payment's check aspect (its Phase 2) consumes this endpoint; contract first.

## 5. Risks and Rollback

- Wrong effective date on read: DAO unit tests cover the boundary (no snapshot today falls back to the most recent one).
- Cache incoherence: a failed eager delete after PUT lands on the compensation queue.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 8 |`},
	},
	showcaseCases: []caseSeed{
		{Title: "[P1][US1] Transfer limit check — single amount within limit passes", Pre: "A funded gold account has a CNY 500K single cap and 1M daily cap with 200K already used.",
			Steps:    "1. Read today's limits and usage.\n2. Transfer CNY 300K to another account at the bank.\n3. Look up the transfer status, usage and review queue by transfer ID.",
			Expected: "The transfer succeeds, daily usage reaches CNY 500K and no review is opened.", Result: "pass"},
		{Title: "[P2][US1] Transfer limit check — single amount over limit goes to review", Pre: "The payer has CNY 800K, a 500K single cap, 1M daily headroom and no exemption.",
			Steps:    "1. Record the payer balance.\n2. Submit a CNY 600K intra-bank transfer.\n3. Check the review reason, linked transfer ID and debit journal.",
			Expected: "One single-cap review parks the transfer. No debit posts before approval.", Result: "pass"},
		{ShardIdx: 1, Title: "[P1][US1] Over-limit manual review — rejection terminates the payment", Pre: "A CNY 600K transfer awaits review, a reviewer has the task and the test customer can receive notifications.",
			Steps:    "1. Open the review by transfer ID.\n2. Submit a rejection with a reason and await the callback.\n3. Check the transfer state, debit journal and customer inbox.",
			Expected: "The review records the reason, the transfer terminates without debit and the customer receives one rejection notice.", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P1][US2] Limit parameter configuration — changes effective next day", Pre: "Gold limits are CNY 1M daily and 500K per transfer. A configuration operator and adjustable clock are available.",
			Steps:    "1. Save a new gold daily cap of CNY 2M.\n2. Simulate usage of 800K and check a 300K transfer today.\n3. Recreate that usage tomorrow and repeat the check.",
			Expected: "Today's 1M cap requires review. Tomorrow's 2M cap permits the transfer; the single cap is unchanged.", Result: "pass"},
		{ReqIdx: 1, ShardIdx: 2, Title: "[P2][US2] Limit parameter configuration — missing tier falls back to default", Pre: "The customer has no tier and enables do-not-disturb. Standard limits exist and the alert sink is empty.",
			Steps:    "1. Read both standard limits.\n2. Query limits for the customer without a tier.\n3. Compare values and inspect internal alerts and outbound notifications.",
			Expected: "Both limits match standard defaults. An internal missing-tier alert is raised without texting the customer."},
	},
	showcaseExploration: "# Exploration report: Intra-bank Transfer Limit Management\n\n- payment: transfers table already has amount/status; no limit table yet — needs a new one.\n- risk: review_orders lacks an event-consumption entry; authorizations is reusable.\n- customer: kyc_level exists; limit configuration needs a snapshot table for next-day effectivity.\n- API changes: payment +1 (internal check aspect), customer +2.",
	showcaseAcceptance:  "# Acceptance report: system requirement × case matrix\n\n## Service payment\n### Transfer limit check\n2/2 passed\n## Service risk\n### Over-limit manual review\n1/1 passed\n## Service customer\n### Limit parameter configuration\n1/2 (missing-tier fallback pending)\n\nUncovered system requirements: 0",
	showcaseRelNote:     "Feature: Intra-bank Transfer Limit Management released v1.1.0. Limit checks live, over-limit to manual review, parameters per customer tier effective next day.",
	showcaseRelRollback: "Roll back the aspect switch limit_check_enabled; review-order data retained.",

	docComments: []docCommentSeed{
		{Target: "feature-showcase", AuthorEmail: "pm@jiade.demo", Body: "Re-confirming acceptance: the green channel lifts only the single limit; daily totals stay untouched — noted in the PRD remarks."},
		{Target: "feature-showcase", AuthorEmail: "qa@jiade.demo", Body: "The missing-tier fallback case still needs a do-not-disturb notification assertion; rerunning tomorrow."},
		{Target: "spec-main", AuthorEmail: "arch@jiade.demo", Body: "v2's TTL jitter is agreed, but the batch endpoint needs a whole-batch-failure edge case added (EC-5)."},
		{Target: "plan-showcase0", AuthorEmail: "dev@jiade.demo", Body: "Phase 2's review-callback integration needs risk to enter testing two days early — synced with the owner."},
	},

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
2. Review-order SLA 30 minutes; on timeout the ticketing system alerts the duty manager by their configured phone or IM channel

## Acceptance criteria
- Over-threshold payments generate an order and park the payment
- A rejection terminates the payment and notifies the customer`,
			EndState: "released", RunMode: "done",
			RelVersion:       "v1.2.0",
			RelNote:          "Feature: Manual Review for Large Payments released v1.2.0. 500K threshold interception and review-order SLA live.",
			RelRollback:      "Turn off the big_payment_review_enabled switch to charge directly; review-order data retained.",
			ArchiveKnowledge: true,
			Reqs: []reqSeed{
				{Title: "Large payments to manual review", Desc: "For every tier, a payment of CNY 500K or more opens a review and holds the debit until approval. Rejection terminates the order.", Repos: []string{"payment"}},
				{Title: "Review-order SLA 30 minutes", Desc: "Orders unhandled for 30 minutes escalate to the duty manager.", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "Pre-payment manual-review interception", Desc: "payment intercepts the creation chain with an up-front review gate and park/resume callbacks.", Assignee: "dev2@jiade.demo",
					Spec: `# System Requirement Spec: Pre-payment Manual Review Interception (payment)

**Feature**: Large-payment Manual Review
**Microservice**: payment
**Document status**: Final (v1)

## 1. Background and Goals

Payments of 500K and above must leave a review trail per regulation. A pre-creation aspect
intercepts: at or above the threshold the payment lands a review order and parks the charge;
the review conclusion resumes or terminates the saga. The threshold is configurable
(big_payment_review_threshold), default 500,000.

## 2. User Scenarios

- US-1 As a paying customer, when my large payment enters review I see an explicit "in review" status and ETA instead of a timeout error.
- US-2 As a reviewer, I want amount, channel, and payee summary on the order without digging through the payment.

### Edge Cases

- EC-1 Exactly at the threshold (500K flat) triggers review (inclusive).
- EC-2 A payment parked past the 30-minute SLA escalates; it never auto-terminates.
- EC-3 Duplicate callbacks are idempotent: a second approve/reject only logs, never replays the saga.

## 3. Requirements

- FR-001 MUST set status=review and create a review order when POST /api/v1/payments amount >= threshold.
- FR-002 MUST resume the saga from the breakpoint on approve; terminate and notify on reject.
- FR-003 MUST keep order-number idempotence; duplicate conclusions only log.
- FR-004 SHOULD keep the interception aspect P99 < 10ms.

### Key Entities and Data

- payments: state machine gains review.
- review_orders (co-owned cross-service): order no, SLA, status; payment writes only the parking and callback fields.

## 4. Success Criteria

- SC-101 500K flat triggers an order and parks; 499K passes straight through.
- SC-102 Review rejection terminates the payment and notifies.
- SC-103 Duplicate callbacks never double-charge.

## 5. Assumptions and Dependencies

- Depends on risk owning the order flow (its "Review-order flow" system requirement).
- Threshold changes are rare; configuration release suffices.`,
					Plan: `# Implementation Plan: Pre-payment Manual Review Interception (payment)

**Spec baseline**: System Requirement Spec "Pre-payment Manual Review Interception" v1 (final)
**Document status**: Final (v1)

## 1. Summary

Three steps: interception aspect + order persistence, review callback resumption, SLA
timeout escalation event.

## 2. Technical Context

- Go (gin) middleware behind the big_payment_review_enabled kill-switch.
- Depends on the payments state machine and the review_orders table.

## 3. Tasks

### Phase 1: interception aspect + order persistence (3 pts)

- [T-201] P1 amount-threshold middleware (>=500,000 parks in review)
- [T-202] P2 order snapshot fields (amount/channel/payee summary)

### Phase 2: review callback resumption (3 pts)

- [T-203] P1 approve resumes the saga from the breakpoint
- [T-204] P1 reject terminates + customer notification

### Phase 3: SLA timeout escalation event (2 pts)

- [T-205] P1 30-minute undecided escalation event (duty manager)
- [T-206] P2 idempotence and regression cases

## 4. Dependencies

T-203 needs the risk callback contract; T-205 needs the on-call notification channel.

## 5. Risks and Rollback

Aspect failure: switch off falls through to direct charging; order data retained.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 10 |`, Pipeline: "success"},
				{ReqIdx: 1, Repo: "risk", Title: "Review-order flow and callback", Desc: "risk takes the review orders and writes approval decisions back to payment.", Assignee: "dev2@jiade.demo",
					Spec: `# System Requirement Spec: Review-order Flow (risk)

**Feature**: Large-payment Manual Review
**Microservice**: risk
**Document status**: Final (v1)

## 1. Background and Goals

risk owns large-payment review orders: consume payment.review_requested events into orders,
collect approve/reject conclusions, call payment back; SLA 30 minutes, timeout escalates to
the duty manager (channel per the existing ticketing mechanism, phone or IM).

## 2. User Scenarios

- US-1 As a reviewer, I work the queue ordered by remaining SLA with amount, channel, and payee summary in one glance.
- US-2 As the duty manager, timed-out orders escalate to me automatically instead of expiring silently.

### Edge Cases

- EC-1 Duplicate delivery dedupes on (payment_id, attempt).
- EC-2 Callback to payment fails: the order parks in callback_pending, retries 5 times, then escalates to a human.

## 3. Requirements

- FR-001 MUST consume payment.review_requested into review_orders (snapshots complete).
- FR-002 MUST call payment back per conclusion and record authorizations.
- FR-003 MUST escalate orders undecided after 30 minutes (event + queue pin).
- FR-004 MUST leave a full trail (operator, time, note) over consumption and conclusions.

### Key Entities and Data

- review_orders: state machine open -> decided -> callback_done.
- authorizations: conclusion trail (decision, operator, time, note).

## 4. Success Criteria

- SC-101 100% of events become orders; duplicates never double-create.
- SC-102 Conclusions correctly drive payment resumption/termination.
- SC-103 Timed-out orders escalate at the 30-minute mark, visibly.

## 5. Assumptions and Dependencies

- Depends on payment's event contract and callback endpoints; escalation rides the existing on-call mechanism.`,
					Plan: `# Implementation Plan: Review-order Flow (risk)

**Spec baseline**: System Requirement Spec "Review-order Flow" v1 (final)
**Document status**: Final (v1)

## 1. Summary

Event consumption and order persistence, the approval callback + SLA escalation, then
reconciliation cases.

## 2. Technical Context

- Go; depends on review_orders/authorizations and payment internal callback endpoints.

## 3. Tasks

### Phase 1: order consumption and persistence (2 pts)

- [T-211] P1 consumer (idempotent payment_id+attempt) and the state machine

### Phase 2: approval callback + SLA escalation (3 pts)

- [T-212] P1 approve/reject calls payment back
- [T-213] P2 30-minute timeout escalation (event + pin)

### Phase 3: reconciliation cases (2 pts)

- [T-214] P1 events/orders reconciliation job
- [T-215] P2 duplicate-event and callback-failure regression

## 4. Dependencies

T-212 needs the payment callback endpoint integration.

## 5. Risks and Rollback

Consumer backlog: scale out + dead-letter replay; callback failures go through compensation.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 2 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 7 |`, Pipeline: "success"},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Large-payment review — exactly 500K triggers an order", Pre: "Review starts at CNY 500K. The payer has 1.2M available, no exemption and a connected review callback.",
					Steps:    "1. Create a CNY 500K payment.\n2. Before approval inspect the queue, payment state and balance.\n3. Approve the review and reconcile the ledger.",
					Expected: "One review parks the payment without debit. A normal approval debits once, leaving CNY 700K.", Result: "pass"},
				{ShardIdx: 1, Title: "[P2][US1] Large-payment review — rejection terminates the payment", Pre: "A CNY 550K payment awaits review within its SLA. Notifications route to a test inbox.",
					Steps:    "1. Claim the review by payment ID.\n2. Submit a rejection with a reason.\n3. Inspect the callback result, ledger and inbox.",
					Expected: "Review closes, payment terminates without debit and one rejection notification arrives.", Result: "pass"},
				{Title: "[P1][US1] Large-payment review — 499K passes directly", Pre: "A standard customer has CNY 600K. The review threshold is 500K and the debit simulator is healthy.",
					Steps:    "1. Create a CNY 499K payment.\n2. Wait for the debit response and reload the payment.\n3. Check the review queue and balance.",
					Expected: "One debit completes without review, leaving CNY 101K. No task exists for this payment.", Result: "pass"},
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
					Spec: `# System Requirement Spec: Statement File Generation (payment)

**Feature**: Merchant Statement Download
**Microservice**: payment
**Document status**: Final (v1)

## 1. Background and Goals

Merchant daily statements move from email to self-service: a T+1 merchant-dimension CSV
(with a diff marker column) generated before 07:00 daily, downloadable and re-downloadable
by date; diff rows auto-flag and drive core-banking compensation orders.

## 2. User Scenarios

- US-1 As merchant finance, I download yesterday's CSV after 07:00 with diff rows obvious at a glance.
- US-2 As operations, generation failures alert automatically and support per-date reruns.

### Edge Cases

- EC-1 A day with no transactions still emits a header-only file (downloadable).
- EC-2 Re-downloads by date are idempotent: the same date returns the same file signature.

## 3. Requirements

- FR-001 MUST aggregate merchant transactions daily into a CSV, due 07:00.
- FR-002 MUST serve GET /api/v1/merchants/{id}/statements?date= with a signed download URL.
- FR-003 MUST carry the diff marker column (amount_missing / amount_mismatch).
- FR-004 MUST alert on generation failure and support idempotent per-date reruns.

### Key Entities and Data

- Merchant transaction aggregation (payments x merchants).
- Statement files in object storage; signed URLs valid 15 minutes.

## 4. Success Criteria

- SC-101 Files downloadable before 07:00; 100% of diff rows flagged.
- SC-102 Same-date re-downloads return identical content.
- SC-103 Empty trade days still yield a header-only file.

## 5. Assumptions and Dependencies

- Diff determination depends on core-banking's reconciliation conclusions flowing back.`,
					Plan: `# Implementation Plan: Statement File Generation (payment)

**Spec baseline**: System Requirement Spec "Statement File Generation" v1 (final)
**Document status**: Final (v1)

## 1. Summary

Daily aggregation job, file upload with signed downloads, then rerun and reconciliation
cases.

## 2. Technical Context

- Go scheduled job; object storage signed URLs; CSV template with the diff marker column.

## 3. Tasks

### Phase 1: daily aggregation job (3 pts)

- [T-221] P1 merchant aggregation and CSV rendering (header-only included)
- [T-222] P2 diff marker column (consuming core's reconciliation conclusions)

### Phase 2: object storage + download signing (3 pts)

- [T-223] P1 upload and 15-minute signed URLs
- [T-224] P1 portal download endpoint GET /statements?date=

### Phase 3: rerun and reconciliation cases (2 pts)

- [T-225] P1 per-date rerun (idempotent overwrite) + failure alert
- [T-226] P2 regression: empty days, rerun consistency

## 4. Dependencies

T-222 depends on the core-banking diff backflow contract.

## 5. Risks and Rollback

Batch failure: alert + manual rerun; files overwrite idempotently.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 8 |`},
				{ReqIdx: 1, Repo: "core-banking", Title: "Diff flagging and entry reconciliation", Desc: "core-banking reconciles ledger entries against channel orders; diffs become make-up orders.", Assignee: "dev2@jiade.demo",
					Spec: `# System Requirement Spec: Diff Reconciliation (core-banking)

**Feature**: Merchant Statement Download
**Microservice**: core-banking
**Document status**: Final (v1)

## 1. Background and Goals

Channel orders reconcile line-by-line against ledger postings: channel_orders x
ledger_entries, diff rows land in reconcile_diffs (amount_missing / amount_mismatch) with
compensation-order drafts; conclusions flow back to payment for the statement diff column.

## 2. User Scenarios

- US-1 As ledger operations, diffs arrive pre-classified (missing/mismatch) with compensation drafts; I only confirm.
- US-2 As merchant support, I can query diff detail and compensation status by date when handling complaints.

### Edge Cases

- EC-1 Cross-day channel orders: reconciled by channel completion day; T+1 night batch covers T+2 morning make-up.
- EC-2 One-cent mismatches: compared at the smallest bookkeeping unit, no tolerance rounding.

## 3. Requirements

- FR-001 MUST reconcile channel orders x ledger_entries line by line with diff classification.
- FR-002 MUST land diffs in reconcile_diffs and raise compensation-order drafts (human-confirmed).
- FR-003 MUST flow conclusions back to payment (the diff column's data source).
- FR-004 SHOULD finish within same-day 03:00 for a million rows.

### Key Entities and Data

- reconcile_diffs (diff_type, amount, both-side order numbers, compensation status).
- Compensation orders: draft -> confirmed -> posted; posting writes counter ledger_entries.

## 4. Success Criteria

- SC-101 One-cent mismatches 100% flagged amount_mismatch.
- SC-102 Missing rows raise confirmable compensation drafts.
- SC-103 Diff detail queryable by date.

## 5. Assumptions and Dependencies

- Depends on payment providing channel-order completion data; compensation posting rides the existing journal.`,
					Plan: `# Implementation Plan: Diff Reconciliation (core-banking)

**Spec baseline**: System Requirement Spec "Diff Reconciliation" v1 (final)
**Document status**: Final (v1)

## 1. Summary

Reconciliation job + diff table, compensation generation, then monthly lookback.

## 2. Technical Context

- Go; ledger_entries double-entry as the reconciliation baseline; T+1 night window.

## 3. Tasks

### Phase 1: reconciliation job + diff table (3 pts)

- [T-231] P1 line-by-line reconciliation and diff classification (missing/mismatch)
- [T-232] P2 reconcile_diffs migration and by-date query

### Phase 2: compensation generation (3 pts)

- [T-233] P1 compensation drafts and human-confirmed posting
- [T-234] P2 backflow into payment's diff column

### Phase 3: monthly lookback (2 pts)

- [T-235] P2 monthly summary report and rerun window

## 4. Dependencies

T-234 depends on payment's file-generation batch; reconciliation completes before it.

## 5. Risks and Rollback

Reconciliation overrun: alert and narrowed rerun; nothing posts before confirmation.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 8 |`},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Merchant statement — T+1 file generated per day", Pre: "Merchant M210 settled CNY 99 and 200 yesterday and 10 today. Statement download is enabled.",
					Steps:    "1. Run T+1 for yesterday's business date.\n2. Record completion time and download the CSV by merchant and date.\n3. Check header, row count and total, then compare a second download.",
					Expected: "Available before 07:00 with only yesterday's two rows totaling CNY 299. Both downloads agree.", Result: "pass"},
				{ShardIdx: 1, Title: "[P1][US1] Merchant statement — amount-mismatch rows flagged", Pre: "One channel order shows CNY 100.00 against a ledger entry of 99.99. A control order matches.",
					Steps:    "1. Import both channel rows.\n2. Run reconciliation and inspect the flags.\n3. Query the adjustment queue by order ID and verify the difference.",
					Expected: "Only the discrepant row carries amount_mismatch and produces one adjustment for one cent.", Result: "pass"},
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
					Spec: `# System Requirement Spec: Tiered Overdue Reminders (loan)

**Feature**: Loan Overdue Reminder Notifications
**Microservice**: loan
**Document status**: Final (v1)

## 1. Background and Goals

Overdue notes move from a T+3 blanket SMS to M1/M3 tiered reminders: a daily batch scans
overdue notes, assembles tiered reminder commands (M1 SMS + push; M3 adds the arrears
breakdown and a repayment entry), with M1 commands out before 10:00.

## 2. User Scenarios

- US-1 As an overdue customer, I get a gentle reminder (SMS + push) in M1, and one with arrears detail and a repayment link in M3.
- US-2 As collections operations, command output is traceable (who was touched, when, via which channels).

### Edge Cases

- EC-1 One reminder round per note per day; multiple notes merge into one digest.
- EC-2 A note settled today is excluded by today's scan.

## 3. Requirements

- FR-001 MUST scan overdue notes daily and assemble M1/M3 tiered reminder commands.
- FR-002 MUST produce M1 commands before 10:00; M3 carries arrears detail and a repayment link.
- FR-003 MUST persist command output in remind_logs (note, tier, channel mix, command id).
- FR-004 MUST keep the scan cursor rerunnable (overdue_batches semantics).

### Key Entities and Data

- loans/repayments: overdue-tier source (M1/M3 per the overdue_level enum).
- loan:overdue:{due_date}: scan set cache; remind_logs for the trail.

## 4. Success Criteria

- SC-101 M1 dual-channel commands out by 10:00; M3 with detail and link.
- SC-102 Do-not-disturb customers get no SMS commands (reward-side preference filtering).
- SC-103 Same-day multiple notes merge into one digest.

## 5. Assumptions and Dependencies

- Depends on reward's "Reminder channel dispatch" executing commands and preferences.`,
					Plan: `# Implementation Plan: Tiered Overdue Reminders (loan)

**Spec baseline**: System Requirement Spec "Tiered Overdue Reminders" v1 (final)
**Document status**: Final (v1)

## 1. Summary

Daily scan and tiering, the reminder command queue, then cursor and rerun.

## 2. Technical Context

- Go daily batch; tiers M1/M3; commands go through a queue to reward.

## 3. Tasks

### Phase 1: daily scan and tiering (3 pts)

- [T-241] P1 overdue scan (set cache) and M1/M3 tiering
- [T-242] P2 multi-note digest merging

### Phase 2: reminder command queue (3 pts)

- [T-243] P1 tiered payload assembly (M3 with detail + repayment link)
- [T-244] P2 remind_logs trail and the 10:00 cutoff control

### Phase 3: cursor and rerun (2 pts)

- [T-245] P1 cursor advancement and per-day rerun
- [T-246] P2 regression cases

## 4. Dependencies

T-243 depends on reward's command consumption contract.

## 5. Risks and Rollback

Scan failure: the cursor stalls, next-day make-up; duplicate commands deduped by the consumer.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 8 |`, Pipeline: "success"},
				{ReqIdx: 1, Repo: "reward", Title: "Reminder channel dispatch", Desc: "reward-side channel-preference resolution and multi-channel dispatch.", Assignee: "dev2@jiade.demo",
					Spec: `# System Requirement Spec: Reminder Channel Dispatch (reward)

**Feature**: Loan Overdue Reminder Notifications
**Microservice**: reward
**Document status**: Final (v1)

## 1. Background and Goals

reward executes reminder dispatch: resolve channel preferences (SMS/push/in-app/do-not-
disturb), send across the preferred mix, and collect delivery receipts; do-not-disturb
customers degrade to in-app only.

## 2. User Scenarios

- US-1 As a customer, my channel preference is respected — no SMS when do-not-disturb, but in-app stays visible.
- US-2 As operations, delivery receipts are statable to spot channel failure rates.

### Edge Cases

- EC-1 Channel send failure: retry twice on the same channel, then degrade to in-app with an alert.
- EC-2 Empty preference: the default mix (M1 SMS + push) applies.

## 3. Requirements

- FR-001 MUST consume reminder commands and resolve the channel mix via channel_prefs.
- FR-002 MUST send in-app only for do-not-disturb customers.
- FR-003 MUST unify delivery receipts across adapters (SMS/push/in-app).
- FR-004 SHOULD dispatch one command P99 < 3s.

### Key Entities and Data

- channel_prefs (customer_id x channel x enabled).
- Delivery receipts (command id, channel, status, time).

## 4. Success Criteria

- SC-101 M1 dual-channel delivery; do-not-disturb in-app only.
- SC-102 Channel failures retry twice then degrade, with alerts.
- SC-103 Receipts statable into daily failure rates.

## 5. Assumptions and Dependencies

- Depends on loan's "Tiered overdue reminders" producing commands; channel gateways are the existing third-party links.`,
					Plan: `# Implementation Plan: Reminder Channel Dispatch (reward)

**Spec baseline**: System Requirement Spec "Reminder Channel Dispatch" v1 (final)
**Document status**: Final (v1)

## 1. Summary

Preference resolution, multi-channel adapters, delivery receipts.

## 2. Technical Context

- Go; channel_prefs table; SMS/push/in-app adapters behind one interface.

## 3. Tasks

### Phase 1: preference resolution (2 pts)

- [T-251] P1 command consumption and channel_prefs resolution (default mix when empty)

### Phase 2: multi-channel adapters (3 pts)

- [T-252] P1 three adapters and do-not-disturb degradation
- [T-253] P2 retry-twice then degrade to in-app

### Phase 3: delivery receipts (2 pts)

- [T-254] P1 receipt persistence and daily stats
- [T-255] P2 regression cases

## 4. Dependencies

T-251 depends on loan's command contract.

## 5. Risks and Rollback

Gateway jitter: retry + degradation; missing receipts go through compensation reconciliation.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 2 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 7 |`},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Overdue reminder — M1 dual channel SMS + push", Pre: "A note is five days overdue and unpaid. No preference is set and both SMS and push devices are reachable.",
					Steps:    "1. Start the batch at 09:00.\n2. Inspect the tier command by loan ID.\n3. Compare SMS and push receipts and delivery times.",
					Expected: "The note is M1. One SMS and one push arrive before 10:00.", Result: "pass"},
				{Title: "[P1][US1] Overdue reminder — M3 includes amount breakdown", Pre: "An M3 note has CNY 1,000 principal and 30 interest outstanding. The customer can view repayments.",
					Steps:    "1. Run the batch and find the note's command.\n2. Open the message and verify principal and interest.\n3. Follow the repayment link and check the loan ID and total.",
					Expected: "The message itemizes CNY 1,000 and 30. The link opens the same loan with 1,030 due.", Result: "pass"},
				{ShardIdx: 1, Title: "[P2][US2] Overdue reminder — do-not-disturb downgrades to in-app", Pre: "An M1 reminder is due. The customer enables do-not-disturb and all three delivery logs are empty.",
					Steps:    "1. Run today's batch.\n2. Inspect channel selection for the customer.\n3. Compare in-app, SMS and push counts.",
					Expected: "One in-app reminder identifies the note. Neither SMS nor push is sent."},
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
					Spec: `# System Requirement Spec: Returns Aggregation Endpoint (wealth)

**Feature**: Wealth Holdings Returns Display
**Microservice**: wealth
**Document status**: In review (v1)

## 1. Background and Goals

The holdings page upgrades from a single yesterday-number to aggregated returns:
yesterday/week/month plus per-product breakdown, agreeing with the books at daily close.
NAV rounding unifies at 4 decimals (presentation takes 2), ending the 2/4-decimal mix.

## 2. User Scenarios

- US-1 As an investor, I see three-window returns and the product breakdown, matching the daily statement.
- US-2 As an advisor, I can walk clients through the breakdown item by item.

### Edge Cases

- EC-1 In-flight shares (subscribed today, unconfirmed) do not count toward today's return (TBD: inclusion pending product).
- EC-2 Customers without holdings get an empty aggregate, not an error.

## 3. Requirements

- FR-001 MUST serve GET /api/v1/wealth/holdings/{customerId} returning yesterday/week/month returns with product breakdown.
- FR-002 MUST compute over holdings x nav_history at 4-decimal NAV precision.
- FR-003 MUST align with the daily-close books (consistent after end-of-day revaluation).
- FR-004 SHOULD keep the aggregate P99 < 300ms on cache hits.

### Key Entities and Data

- holdings (customer_id, product_id, units).
- nav_history (product_id, nav_date, nav).

## 4. Success Criteria

- SC-101 Three-window returns agree with the daily close.
- SC-102 Breakdown sums equal the totals.
- SC-103 In-flight shares excluded from today's return.

## 5. Assumptions and Dependencies

- Depends on NAV cache invalidation (the sibling system requirement) for freshness.`,
					Pipeline: "failed", PipelineErr: "2 unit tests failed: NAV rounding precision (4 vs 2 decimals)"},
				{ReqIdx: 1, Repo: "wealth", Title: "NAV cache invalidation", Desc: "NAV read cache 600s + active invalidation after end-of-day revaluation.", Assignee: "dev2@jiade.demo",
					Spec: `# System Requirement Spec: NAV Cache Invalidation (wealth)

**Feature**: Wealth Holdings Returns Display
**Microservice**: wealth
**Document status**: In review (v1)

## 1. Background and Goals

NAV read cache wealth:nav:{product_id} with TTL 600s; after end-of-day revaluation the
day's keys are bulk-deleted, keeping "page refreshes within 10 minutes of a NAV update".
Origin reads take the latest nav_history snapshot.

## 2. User Scenarios

- US-1 As an investor, within 10 minutes after revaluation the holdings page shows the new NAV.
- US-2 As operations, cache-vs-database NAV reconciliation exists to catch long-term drift.

### Edge Cases

- EC-1 Partial bulk-delete failures: failed keys land on a compensation queue; TTL expiry bounds staleness at 10 minutes.
- EC-2 Concurrent origin reads during a miss: singleflight merges them.

## 3. Requirements

- FR-001 MUST cache NAV reads TTL 600s, origin-reading the latest nav_history snapshot.
- FR-002 MUST bulk-delete the day's touched keys after revaluation completes.
- FR-003 MUST compensate failed deletes (queue retry + TTL backstop).
- FR-004 SHOULD merge concurrent origin reads via singleflight.

### Key Entities and Data

- wealth:nav:{product_id} (string+json).
- nav_history as the single source of truth.

## 4. Success Criteria

- SC-101 New NAV readable within 10 minutes of revaluation.
- SC-102 Daily cache-vs-database reconciliation agrees.
- SC-103 Concurrent origin reads merged by singleflight.

## 5. Assumptions and Dependencies

- Depends on the revaluation job's completion event as the invalidation trigger.`},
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
					Spec: `# System Requirement Spec: Extension Rule Engine (loan)

**Feature**: Loan Repayment Schedule Extension
**Microservice**: loan
**Document status**: Final (v1)

## 1. Background and Goals

Notes support repayment-schedule extension: at most 2 times, 3 months each, extension fee =
remaining principal x 0.3%; after confirmation the schedule re-lays (installment/amount/due
date) with no installment lost.

## 2. User Scenarios

- US-1 As a borrower, when cash is tight I apply for an extension, seeing the fee and the new schedule on the trial page before confirming.
- US-2 As credit operations, the engine hard-validates counts and rates so over-extension is impossible.

### Edge Cases

- EC-1 A note already extended twice is rejected outright (RULE_EXCEEDED).
- EC-2 Extension alongside a current overdue: the overdue must be settled first.
- EC-3 Confirmation racing a debit: serialized by the note row lock.

## 3. Requirements

- FR-001 MUST validate the extension rules (<=2 times, 3 months each, 0.3% fee).
- FR-002 MUST keep the trial fee equal to the charged fee (2 decimals).
- FR-003 MUST re-lay repayments (installment/amount/due date) transactionally on confirmation.
- FR-004 MUST keep an extension ledger (count, rate, channel).

### Key Entities and Data

- loans: extension-count field.
- repayments: the re-laid target (installment, amount, due date).

## 4. Success Criteria

- SC-101 A third extension rejected; trial fee equals the charge.
- SC-102 Re-laid schedules lose no installment; due dates shift correctly.
- SC-103 Overdue notes must settle before extending.

## 5. Assumptions and Dependencies

- The extension-granted event drives payment's debit-date adjustment (its sibling requirement).`,
					SpecV2: `# System Requirement Spec: Extension Rule Engine (loan)

**Feature**: Loan Repayment Schedule Extension
**Microservice**: loan
**Document status**: In review (v2 revision)

> Revision note (v2, in review): review feedback on the finalized v1 — a self-service online
> entry added (FR-105, counter + App), re-laying gains a 3-day grace window (FR-103
> adjusted); rate and count rules unchanged.

## 1. Background and Goals

Notes support repayment-schedule extension: at most 2 times, 3 months each, extension fee =
remaining principal x 0.3%; after confirmation the schedule re-lays (installment/amount/due
date) with no installment lost.

## 2. User Scenarios

- US-1 As a borrower, when cash is tight I apply for an extension, seeing the fee and the new schedule on the trial page before confirming.
- US-2 As credit operations, the engine hard-validates counts and rates so over-extension is impossible.
- US-3 As an App user, I can apply for and confirm an extension online without visiting a counter (added, v2).

### Edge Cases

- EC-1 A note already extended twice is rejected outright (RULE_EXCEEDED).
- EC-2 Extension alongside a current overdue: the overdue must be settled first.
- EC-3 Confirmation racing a debit: serialized by the note row lock.
- EC-4 The online entry opens only for notes overdue within M1 (added, v2).

## 3. Requirements

- FR-101 MUST validate the extension rules (<=2 times, 3 months each, 0.3% fee).
- FR-102 MUST keep the trial fee equal to the charged fee (2 decimals).
- FR-103 MUST re-lay repayments (installment/amount/due date + 3-day grace) transactionally on confirmation (v2 adjusted).
- FR-104 MUST keep an extension ledger (count, rate, channel).
- FR-105 MUST offer the App online apply/trial/confirm entry under the same rules as the counter (added, v2).

### Key Entities and Data

- loans: extension-count field.
- repayments: the re-laid target (installment, amount, due date, grace flag).

## 4. Success Criteria

- SC-101 A third extension rejected; trial fee equals the charge.
- SC-102 Re-laid schedules lose no installment; due dates shift correctly; the 3-day grace applies (v2).
- SC-103 Overdue notes must settle before extending.
- SC-104 Online and counter extensions share rules and ledger (added, v2).

## 5. Assumptions and Dependencies

- The extension-granted event drives payment's debit-date adjustment (its sibling requirement).`,
					Plan: `# Implementation Plan: Extension Rule Engine (loan)

**Spec baseline**: System Requirement Spec "Extension Rule Engine" v1 (final)
**Document status**: In review (v1)

## 1. Summary

Rules and trial first, the transactional schedule re-lay, then the ledger and
reconciliation.

## 2. Technical Context

- Go; loans/repayments tables; re-laying transactional with the note row lock.
- The extension-granted event drives payment's debit-date adjustment over the bus.

## 3. Tasks

### Phase 1: rule validation and trial (3 pts)

- [T-261] P1 count/term/rate validation (RULE_EXCEEDED rejection path)
- [T-262] P2 fee trial (2-decimal, trial=charge consistency cases)

### Phase 2: transactional re-lay (4 pts)

- [T-263] P1 repayments re-lay (installment/amount/due date) transaction + row lock
- [T-264] P2 coexisting-overdue validation (settle first)

### Phase 3: ledger and reconciliation (2 pts)

- [T-265] P1 ledger trail (count/rate/channel)
- [T-266] P2 re-lay reconciliation (no-installment-lost scan)

## 4. Dependencies

T-263 depends on T-261; payment's debit-date adjustment consumes this side's event (contract first).

## 5. Risks and Rollback

Mid-re-lay failure: transaction rollback; the ledger records failed attempts.
Over-extension: engine hard validation + ledger reconciliation double-cover.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 4 |
| Phase 3 | 2 |
| Total | 9 |`, Pipeline: "coding"},
				{ReqIdx: 1, Repo: "payment", Title: "Extension debit-date adjustment", Desc: "payment syncs the direct-debit agreement's debit date.", Assignee: "dev2@jiade.demo",
					Spec: `# System Requirement Spec: Debit-date Adjustment (payment)

**Feature**: Loan Repayment Schedule Extension
**Microservice**: payment
**Document status**: Final (v1)

## 1. Background and Goals

After a successful extension the direct-debit agreement's date syncs: consume
loan.extension_granted, update deduction_agreements.next_due_date, notify the channel side,
so subsequent debits run on the new schedule date.

## 2. User Scenarios

- US-1 As a borrower, my debit date shifts automatically after extension; no re-signing at the channel.
- US-2 As channel-integration operations, failed syncs compensate and alert rather than drifting silently.

### Edge Cases

- EC-1 Channel sync failure: the agreement parks in pending_sync, retries 3 times, then goes manual.
- EC-2 Duplicate delivery: idempotent on (loan_id, extension_seq).

## 3. Requirements

- FR-001 MUST consume loan.extension_granted updating deduction_agreements.next_due_date.
- FR-002 MUST notify the channel of the new date; failures retry 3 times.
- FR-003 MUST consume idempotently (loan_id + extension_seq).
- FR-004 MUST trail every adjustment (old/new value, event id).

### Key Entities and Data

- deduction_agreements (next_due_date, sync status).
- Event stream: extension_seq reconciliation.

## 4. Success Criteria

- SC-101 The first debit after extension runs on the new date.
- SC-102 Channel sync failing 3 times goes manual with an alert.
- SC-103 Duplicate events never adjust twice.

## 5. Assumptions and Dependencies

- Depends on loan's "Extension rule engine" emitting extension_granted.`,
					SpecV2: `# System Requirement Spec: Debit-date Adjustment (payment)

**Feature**: Loan Repayment Schedule Extension
**Microservice**: payment
**Document status**: In review (v2 revision)

> Revision note (v2, in review): aligned with loan v2 — the 3-day grace semantics carry into
> debits (FR-103 adjusted); a channel-sync result query endpoint added (FR-105).

## 1. Background and Goals

After a successful extension the direct-debit agreement's date syncs: consume
loan.extension_granted, update deduction_agreements.next_due_date, notify the channel side,
so subsequent debits run on the new schedule date.

## 2. User Scenarios

- US-1 As a borrower, my debit date shifts automatically after extension; no re-signing at the channel.
- US-2 As channel-integration operations, failed syncs compensate and alert rather than drifting silently.

### Edge Cases

- EC-1 Channel sync failure: the agreement parks in pending_sync, retries 3 times, then goes manual.
- EC-2 Duplicate delivery: idempotent on (loan_id, extension_seq).
- EC-3 Debits landing inside the grace window are not treated as failed-default, only deferred (added, v2).

## 3. Requirements

- FR-101 MUST consume loan.extension_granted updating deduction_agreements.next_due_date.
- FR-102 MUST notify the channel of the new date; failures retry 3 times.
- FR-103 MUST treat in-grace (3-day) debit failures as deferrals, not defaults (v2 adjusted).
- FR-104 MUST consume idempotently and trail fully (old/new value, event id).
- FR-105 MUST expose the channel-sync result query by loan_id (status + retries, added v2).

### Key Entities and Data

- deduction_agreements (next_due_date, sync status, grace_flag).
- Event stream: extension_seq reconciliation.

## 4. Success Criteria

- SC-101 The first debit after extension runs on the new date.
- SC-102 Channel sync failing 3 times goes manual with an alert.
- SC-103 Duplicate events never adjust twice.
- SC-104 In-grace failures defer without default and are queryable (added, v2).

## 5. Assumptions and Dependencies

- Depends on loan's "Extension rule engine" emitting extension_granted (grace flag included).`,
					Plan: `# Implementation Plan: Debit-date Adjustment (payment)

**Spec baseline**: System Requirement Spec "Debit-date Adjustment" v1 (final)
**Document status**: In review (v1)

## 1. Summary

Event consumption and the agreement update first; channel sync and failure compensation
close it out.

## 2. Technical Context

- Go; deduction_agreements table; channel sync over the existing gateway.
- Idempotence key loan_id + extension_seq.

## 3. Tasks

### Phase 1: event consumption (2 pts)

- [T-271] P1 extension_granted consumer (idempotent) and the agreement-update transaction

### Phase 2: agreement update + channel sync (3 pts)

- [T-272] P1 next_due_date update and channel notification
- [T-273] P2 pending_sync compensation (3 retries) + manual handoff

### Phase 3: failure compensation (2 pts)

- [T-274] P1 compensation queue and alerting
- [T-275] P2 regression: duplicate events, channel failure, trail completeness

## 4. Dependencies

T-271 depends on loan's event contract; channel notification needs gateway integration.

## 5. Risks and Rollback

Long channel outages: the manual channel backstops; local data is authoritative.
Lost events: a reconciliation job rescans by extension_seq.

## 6. Points Summary

| Phase | Points |
| --- | --- |
| Phase 1 | 2 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| Total | 7 |`, Pipeline: "waiting_review"},
			},
		},
		{
			Title: "Payment Failure Code Governance", Month: 11, Day: 16, SprintB: true,
			PRD: `# Payment Failure Code Governance (PRD)

## Background
Corporate merchants resubmit payments after a generic failure. Support needs to distinguish insufficient funds, rejection and an uncertain outcome without revealing internal rules.

## Functional requirements
1. US1 Show a standard reason and next step only for failed orders. Check status before retrying an uncertain payment.
2. US2 Exclude held funds when checking available balance.
3. US3 Hide authorization details and never classify a timeout as a denial.
Deliver three independent Go service methods using fixed inputs; no live channels, posting or automatic retries.

## Acceptance criteria
- Replay 20 failures (12 BAL_003, 7 RISK_DENIED, one unknown): 95% recognized, 100% with copy.
- Flag unknown codes without echoing channel text. Roll back the display change if advice leads to duplicate submissions.`,
			EndState: "planned", RunMode: "waiting", RunNode: "B6",
			Reqs: []reqSeed{
				{Title: "Unified failure-code dictionary", Desc: "Channel → standard → copy three-level mapping with degradation.", Repos: []string{"payment"}},
				{Title: "Available funds check", Desc: "Exclude held funds and return a stable shortfall code.", Repos: []string{"core-banking"}},
				{Title: "Public authorization outcome", Desc: "Separate denial from uncertainty without exposing rules or scores.", Repos: []string{"risk"}},
			},
			Shards: []shardSeed{
				{Repo: "payment", Title: "Merchant failure advice", Desc: "Translate ledger and authorization outcomes into safe guidance.", Assignee: "dev@jiade.demo",
					Spec: `# US1 · payment result contract
SagaEngine.FailureAdvice(status, code string) returns a struct with string Code and Message and bool Alert. Return its zero value unless status is failed.
## Mapping
- BAL_003 → BALANCE_INSUFFICIENT / Insufficient funds; top up before retrying
- RISK_DENIED → DECLINED / Payment declined; contact your bank
- Anything else including empty → OTHER / Other; check order status first. Only this case sets Alert.
Never echo input, update an order, post or retry.`,
					Plan: `# payment · delivery
1. Table-test known codes, sensitive unknown text and captured orders in internal/service/saga_test.go.
2. Add a read-only mapping to internal/service/saga.go. Leave alert delivery to the caller.
3. Run go test ./...; replay the 12/7/1 mix, expecting one alert and no blank messages. Revert the new method and tests to roll back.`},
				{ReqIdx: 1, Repo: "core-banking", Title: "Pre-debit funds check", Desc: "Derive BAL_003 from a snapshot and active holds.", Assignee: "dev@jiade.demo",
					Spec: `# US2 · core-banking funds check
BalanceQueryService.CheckFunds(account domain.Account, holds []domain.Hold, amount int64) (string, error). Use integer minor units in one currency.
Subtract only placed holds for this account, flooring at zero per deduction. Equality passes (empty code); shortfalls return BAL_003.
Reject nonpositive requests, negative balances and negative applicable holds. Never mutate input or write entries.`,
					Plan: `# core-banking · preflight
1. Read internal/domain/account.go and hold.go. Fix balance 10000 and hold 2500 in internal/service/balance_query_test.go.
2. Implement in internal/service/balance_query.go; exclude foreign and released holds, avoid sum overflow.
3. Run go test ./... for excess holds, invalid amounts and repeat calls. Roll back the check without touching posting.`},
				{ReqIdx: 2, Repo: "risk", Title: "Public authorization codes", Desc: "Collapse denials to RISK_DENIED without exposing decisions.", Assignee: "dev@jiade.demo",
					Spec: `# US3 · risk authorization boundary
AuthorizationService.PublicCode(decision string) string maps approve to empty, deny to RISK_DENIED, timeout, empty or anything else to UNKNOWN.
UNKNOWN tells payment to check status. Never return raw input, log a score or initiate authorization.`,
					Plan: `# risk · public projection
1. Cover approve, deny, timeout and unknown text containing rule IDs in internal/service/authorization_test.go.
2. Add an allowlist in internal/service/authorization.go without network calls or ScoringService changes.
3. Run go test ./...; verify only three outputs and no unknown approvals. Roll back by removing the projection.`},
			},
			Cases: []caseSeed{
				{Title: "[P1][US1] Failure-code governance — standard-code mapping lookup", Pre: "Prepare 19 failed orders: 12 BAL_003 and seven RISK_DENIED. The alert counter starts at zero.",
					Steps:    "1. Call FailureAdvice for each order.\n2. Group by standard code and inspect merchant messages.\n3. Count Alert flags and compare order states with the originals.",
					Expected: "12 BALANCE_INSUFFICIENT messages advise topping up and seven DECLINED advise contacting the bank. No alerts or state changes."},
				{Title: "[P2][US1] Failure-code governance — unmapped code degrades", Pre: "A failed order has an unknown channel response CHANNEL_X42. Prepare an empty code as a control.",
					Steps:    "1. Call FailureAdvice with the unknown code.\n2. Repeat with the empty code.\n3. Inspect Code, Message, Alert and automatic retry records.",
					Expected: "Both return OTHER with advice to check status first and Alert=true. No raw text or payment retry."},
				{Title: "[P1][US1] No failure on success", Pre: "The order is captured with historical code BAL_003. Record its successful debit.",
					Steps:    "1. Read the current order state.\n2. Call FailureAdvice twice with the historical code.\n3. Inspect advice, alerts and the original journal.",
					Expected: "Both results have empty Code and Message and Alert=false. Order and debit remain unchanged."},
				{ShardIdx: 1, Title: "[P1][US2] Hold boundary", Pre: "Account A has 10000 cents, 2500 placed and 500 released. Account B has an 800-cent placed hold.",
					Steps:    "1. Save account and hold snapshots.\n2. Call CheckFunds with 7500 and 7501 cents on the same snapshots.\n3. Repeat the first check and compare snapshots.",
					Expected: "7500 passes twice and 7501 returns BAL_003. Neither inputs nor journal change."},
				{ShardIdx: 2, Title: "[P1][US3] Authorization timeout", Pre: "Prepare approve, deny, timeout, empty and unknown RULE_42 samples. Record the authorization call count.",
					Steps:    "1. Call PublicCode for approval and denial.\n2. Pass timeout, empty and unknown decisions in turn.\n3. Compare codes and check authorization call count.",
					Expected: "Approval yields an empty code, denial RISK_DENIED and all others UNKNOWN. No raw rule text or new authorizations."},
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
			RelNote:     "Loan certificates v2.1.0 candidate: generate and sign one PDF per settlement version. Keep manual issuance until amounts with a zero tenths digit pass the words/figures retest.",
			RelRollback: "Turn off the auto-issue switch and fall back to manual orders.",
			Reqs: []reqSeed{
				{Title: "Settlement certificate PDF e-signature", Desc: "Settlement event drives PDF generation and e-signing.", Repos: []string{"loan"}},
			},
			Shards: []shardSeed{{Repo: "loan", Title: "Idempotent certificate issuance", Desc: "Issue once per loan and settlement version.", Assignee: "dev2@jiade.demo",
				Spec: "# Settlement certificate\nOnly settled loans with zero outstanding principal qualify. Reuse a certificate for the same loan and settlement version. Reject inconsistent amounts before signing.",
				Plan: "# Issuance\nValidate repayment snapshots in internal/service and deduplicate by version before signing. Run go test ./... for replays and amount mismatches. Route timeouts to manual processing."}},
			Cases: []caseSeed{{Title: "Duplicate settlement", Pre: "L207 settled for CNY 1200.50 with zero principal outstanding. The signing simulator has no calls.",
				Steps:    "1. Emit settlement v1 and record signing time and certificate number.\n2. Replay the same version and download the PDF.\n3. Compare numbers, amounts in words and figures, and signature count.",
				Expected: "Available within five minutes with one number and one signature. 1200.50 matches one thousand two hundred yuan and five jiao.", Result: "pass"}},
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
			EndState: "in_test", RunMode: "waiting", RunNode: "B7",
			Reqs: []reqSeed{
				{Title: "30-days-before-expiry reminders", Desc: "Three waves per expiring batch (30/7/1 days).", Repos: []string{"reward"}},
			},
			Shards: []shardSeed{{Repo: "reward", Title: "Deduplicate expiry reminders", Desc: "Compute unused points and schedule reminders per batch.", Assignee: "dev2@jiade.demo",
				Spec: "# Expiry reminders\nNotify once per customer, batch and wave at 30, 7 and 1 Shanghai calendar days remaining if points are positive. Display earn and expiry dates.",
				Plan: "# Daily batch\nAggregate available points by batch in internal/service. Key by customer, batch and wave. Run go test ./... for year boundaries, replays and exhausted batches."}},
			Cases: []caseSeed{{Title: "Year boundary replay", Pre: "Batch E7 earned 100 points and spent 40. It expires January 1 next year. The SMS channel acknowledges normally.",
				Steps:    "1. Set the Shanghai business date to December 25.\n2. Run the expiry batch twice.\n3. Compare the outbox, inbox and points timeline by customer and batch.",
				Expected: "One seven-day reminder arrives. Message and timeline both show 60 points expiring January 1 next year.", Result: "pass"}},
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
				{Title: "Versioned questionnaires", Desc: "Record version, score and risk level. During transition, legacy results permit only low-risk products within the customer's grade. Require reassessment after expiry.", Repos: []string{"customer"}},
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
				{Title: "APR display basis", Desc: "Compute IRR from principal, repayment dates and fee-inclusive cash flows. Show annualized rates to two decimals and reconcile installment fees to billed charges.", Repos: []string{"core-banking"}},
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
				{ReqIdx: 1, Repo: "risk", Title: "Sanctions screening integration", Desc: "risk sanctions-list service integration and hit interception.", Assignee: "dev2@jiade.demo"},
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
				{Title: "Auto-debit and failure retry", Desc: "After compliance approval, run weekly or monthly and deduplicate by plan and debit date. Retry confirmed failures at most twice and merge purchased units at T+1.", Repos: []string{"wealth"}},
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
				{Title: "Product facts and holdings merged view", Desc: "Join term, risk grade and latest NAV by product ID. Show the customer's confirmed units and a 30-day trend even without holdings.", Repos: []string{"wealth", "customer"}},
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
				{Title: "Points offset and inventory decrement", Desc: "Show points and cash due before submission. Reserve stock by order and release it on payment failure. Only one concurrent order may claim the last item.", Repos: []string{"reward"}},
			},
		},
		{
			Title: "Points Preview for Fund Subscription Fees", Month: 11, Day: 20, SprintB: true,
			PRD: `# Points preview for fund subscription fees
## Customer journey
Customers cancel orders because the confirmation screen hides the final fee. Pilot a CNY preview only; do not redeem points or place orders.
## Rules
US1 Quote 100 points per yuan in whole blocks. US2 Cap the discount at half the fee rounded down to whole yuan. Never discount principal. Exchange integer cents.
## Acceptance and rollback
399 points against a 599-cent fee saves 200 cents and leaves 399 due. Missing quotes show the full fee as not estimated without blocking checkout. Disable preview if quoted and posted fees diverge.`,
			EndState: "planned", RunMode: "waiting", RunNode: "B6",
			Reqs: []reqSeed{
				{Title: "Redeemable value", Desc: "Read a snapshot and preserve partial blocks.", Repos: []string{"reward"}},
				{Title: "Subscription fee preview", Desc: "Show savings, amount due and fallback status.", Repos: []string{"wealth"}},
			},
			Shards: []shardSeed{
				{Repo: "reward", Title: "Whole-block points quote", Desc: "Quote cents without reserving points.", Assignee: "dev@jiade.demo",
					Spec: `# US1 · reward quote
EarningService.QuoteCents(a domain.PointsAccount) (int64, error) returns Balance/100*100 cents. Reject missing customer IDs or negative balances; below 100 is a valid zero. No mutations, ledger writes or events.`,
					Plan: `# reward · quote implementation
1. Use internal/domain/points.go to test 99, 100, 399 and negative balances in internal/service/earning_test.go.
2. Validate snapshots in internal/service/earning.go, dividing before multiplying. No wealth dependency.
3. Run go test ./...; verify repeat calls leave balances unchanged. Remove the method to roll back.`},
				{ReqIdx: 1, Repo: "wealth", Title: "Half-fee discount cap", Desc: "Calculate the amount due from fees alone.", Assignee: "dev@jiade.demo",
					Spec: `# US2 · wealth breakdown
OrderService.PreviewFee(fee int64, quote *int64) returns Discount, Due (integer cents), Estimated and an error. A nil quote means full fee, zero discount, Estimated=false. Otherwise Discount=min(quote value, fee/200*100), Due=fee-Discount, Estimated=true. Reject negatives and non-block quotes. Do not alter orders.`,
					Plan: `# wealth · fee preview
1. In internal/service/order_test.go cover fees of 599 and 600 with a local 300-cent quote and a nil quote.
2. Add pure arithmetic in internal/service/order.go without calling reward or placing orders.
3. Run go test ./...; assert savings plus due equals the fee. Remove preview to roll back without changing ordering.`},
			},
			Cases: []caseSeed{
				{Title: "Keep partial blocks", Pre: "A valid customer has 399 points with no pending redemption. Record the initial journal count.",
					Steps:    "1. Read the points snapshot.\n2. Call QuoteCents twice on the same snapshot.\n3. Compare quotes, balance and journal count.",
					Expected: "Both quotes are 300 cents, excluding the remaining 99 points. Balance stays 399 with no new entries."},
				{Title: "Redemption floor", Pre: "Prepare independent snapshots for the same valid customer with 99, 100 and -1 points.",
					Steps:    "1. Call QuoteCents with 99 points.\n2. Switch to the 100-point snapshot.\n3. Pass the negative balance and inspect errors and balances.",
					Expected: "The first two return 0 and 100 cents without error. A negative balance fails. All snapshots remain unchanged."},
				{ShardIdx: 1, Title: "Round half down", Pre: "An unsubmitted CNY subscription has a local quote of 300 cents. The fee can be set to 599 or 600 cents.",
					Steps:    "1. Call PreviewFee with 599 cents.\n2. Keep the quote and change the fee to 600 cents.\n3. Reconcile discount plus due and inspect estimation and order status.",
					Expected: "Discounts are 200 and 300 cents, leaving 399 and 300 due. Both are estimated without changing principal or submitting an order."},
				{ShardIdx: 1, Title: "Quote unavailable", Pre: "The subscription fee is 600 cents. Prepare a missing quote and a valid zero-cent quote.",
					Steps:    "1. Call PreviewFee with nil.\n2. Repeat with an explicit zero quote.\n3. Compare Estimated, amount due and errors.",
					Expected: "Both return zero discount and 600 cents due without error. Only the explicit zero quote is marked estimated."},
			},
		},
	},

	volDefects: []volDefectSeed{
		{Title: "Payment callback double-posts entries", Severity: "blocker", EndStatus: "open", FeatureKey: 0, Repo: "payment", Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			CaseNo: 1, Description: "When acknowledgement of a large-payment approval times out, a duplicate decision causes a second debit.",
			Pre:      "The payer has CNY 1,200,000 available. P501 for CNY 500,000 awaits review. The callback simulator supports delayed acknowledgements.",
			Steps:    "1. Approve P501 and record decision R501.\n2. Delay acknowledgement after posting so the simulator redelivers R501.\n3. Reconcile debits for P501 against available funds.",
			Expected: "Resume once, post one debit of CNY 500,000 and leave CNY 700,000 available.",
			Actual:   "Two distinct journals each debit CNY 500,000 for P501, leaving only CNY 200,000.", Env: "Staging · payment v1.2.0 · risk callback simulator / ledger sandbox"},
		{Title: "Multi-currency balance decimals render inconsistently", Severity: "minor", EndStatus: "open", FeatureKey: featMain, Repo: "core-banking", Reporter: "qa2@jiade.demo",
			Description: "Cached foreign currency responses drop trailing zeros, changing the precision visible on refresh in corporate banking.",
			Pre:         "CNY, USD and HKD accounts each hold 120.50 with no holds and empty balance caches.",
			Steps:       "1. Query each account and save the responses.\n2. Repeat within 300 seconds and confirm cache hits.\n3. Compare the balance and available_balance strings across reads.",
			Expected:    "Both fields retain two decimals and read 120.50 for all three currencies on both reads.",
			Actual:      "On cache hits USD and HKD available balances read 120.5 while CNY still reads 120.50.", Env: "Integration · core-banking v1.0.0 · Redis balance cache"},
		{Title: "Limit check wrongly blocks transfers under daily cap", Severity: "major", EndStatus: "in_progress", FeatureKey: featShowcase, Repo: "payment", Transitions: []string{"in_progress"}, Reporter: "qa@jiade.demo", Assignee: "dev2@jiade.demo",
			CaseNo: 1, Description: "Yesterday's usage carries into the first transfer after Shanghai midnight and sends an eligible payment to review.",
			Pre:      "A funded gold account has no activity today, a CNY 500,000 single cap and a CNY 1,000,000 daily cap.",
			Steps:    "1. Complete two CNY 400,000 transfers before 23:55.\n2. Initiate CNY 300,000 at 00:01 the next day.\n3. Inspect the business date, cumulative amount and review queue.",
			Expected: "The new day starts at CNY 300,000. Neither cap is exceeded and the transfer proceeds.",
			Actual:   "The check includes yesterday's CNY 800,000, reports CNY 1,100,000 and parks the transfer.", Env: "Staging · payment v1.1.0 · controlled Asia/Shanghai clock",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "Boundary issue on the daily-cumulative window resetting at midnight; fix in progress."}}},
		{Title: "Statement CSV amount columns misaligned", Severity: "major", EndStatus: "fixed", FeatureKey: 1, Repo: "payment", Transitions: []string{"in_progress", "fixed"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			CaseNo: 1, Description: "A thousands separator splits a statement amount across columns, breaking the merchant's import of reconciliation flags.",
			Pre:      "Merchant M210 settled CNY 99.00 and 1,234.56 yesterday. Channel and ledger amounts agree.",
			Steps:    "1. Run the T+1 export.\n2. Download yesterday's raw CSV from the merchant portal.\n3. Parse with a comma delimiter and compare row widths and the flag after each amount.",
			Expected: "Both rows match the header width. The second amount parses as 1234.56 with no discrepancy flag.",
			Actual:   "Before the fix the second row had an extra field: 1 and 234.56 were separate, shifting the flag right.", Env: "Staging · payment v1.3.0 · UTF-8 CSV export",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "Thousands-separator parsing error; fixed, awaiting verification."}}},
		{Title: "KYC duplicate submissions not idempotent", Severity: "minor", EndStatus: "verified", FeatureKey: 10, Repo: "customer", Transitions: []string{"in_progress", "fixed", "verified"}, Reporter: "qa2@jiade.demo", Assignee: "dev2@jiade.demo",
			Description: "Resubmitting first-time beneficiary documents during a slow response creates a second manual verification task.",
			Pre:         "B17 is unverified. Prepare one synthetic document set with application K17 and an empty review queue.",
			Steps:       "1. Submit K17 and delay its first response.\n2. Resubmit the same application before that response arrives.\n3. Search the queue by beneficiary and application number.",
			Expected:    "Both responses identify the same review and only one task is pending.",
			Actual:      "The original build queued two tasks. Replaying K17 after the fix retained one task and passed regression.", Env: "Integration · existing customer beneficiary endpoint · synthetic document store",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "Regression passed; closing."}}},
		{Title: "Holdings return amount jumps during overnight revaluation", Severity: "major", EndStatus: "rejected", FeatureKey: 3, Repo: "wealth", Reason: "Expected behavior: returns refresh continuously inside the end-of-day revaluation window, not a defect; suggest adding a timestamp note on the page.", Transitions: []string{"rejected"}, Reporter: "qa2@jiade.demo",
			Description: "Portfolio returns update twice while units stay constant. The holdings view does not show batch progress.",
			Pre:         "The portfolio holds two products with no trades today. Their NAV updates publish in separate batches.",
			Steps:       "1. Record total returns at 23:49.\n2. Refresh after the first batch at 23:55.\n3. At 00:10 compare the total with both product rows.",
			Expected:    "The reporter expected a single update after both products had been revalued.",
			Actual:      "The total moved from CNY 120 to 135 and then 142. Each value matched the product rows at that time.", Env: "Integration · wealth holdings view · 23:50–00:10 revaluation window",
			Comments: []commentSeed{{AuthorEmail: "dev2@jiade.demo", Body: "The 23:50-00:10 revaluation window is normal batch processing; returned to the reporter to confirm."}}},
		{Title: "Points-expiry reminder SMS sent twice", Severity: "minor", EndStatus: "wont_fix", FeatureKey: 7, Repo: "reward", Reason: "Caused by channel-side retries; the SMS platform has fixed its retry policy — no fix on our side.", Transitions: []string{"wont_fix"}, Reporter: "qa@jiade.demo",
			CaseNo: 1, Description: "Two identical seven-day reminders reached the customer. Compare batch replays with gateway retries to locate the duplicate.",
			Pre:      "Batch E7 has 60 points expiring January 1. SMS is enabled for the test handset and the gateway uses its old retry policy.",
			Steps:    "1. Run the reminder batch on December 25.\n2. Delay the first delivery receipt until the gateway retries.\n3. Compare the reward outbox, gateway deliveries and handset inbox.",
			Expected: "Deliver a single reminder for 60 points for this customer, batch and wave.",
			Actual:   "One outbound record led to two deliveries with the same gateway message ID and two texts on the handset.", Env: "Staging · reward batch · SMS integration channel",
			Comments: []commentSeed{{AuthorEmail: "qa2@jiade.demo", Body: "Confirmed with the SMS platform; fixed on the channel side."}}},
		{Title: "Settlement certificate words/figures mismatch", Severity: "major", EndStatus: "open", FeatureKey: 6, Repo: "loan", Reporter: "qa2@jiade.demo",
			CaseNo: 1, Description: "A zero in the first decimal place drops the cents in words. The consistency check still permits signing.",
			Pre:      "L208 is settled with zero outstanding principal, a settlement amount of CNY 1002.05 and no certificate.",
			Steps:    "1. Publish settlement v1 for L208.\n2. Replay that version and download the returned certificate.\n3. Compare both PDF amounts with the repayment snapshot and inspect the signature.",
			Expected: "Show one thousand two yuan and five fen alongside 1002.05. Block signing and refer inconsistent amounts for review.",
			Actual:   "Both requests return the same signed PDF showing 1002.05 but only one thousand two yuan in words.", Env: "Staging · loan v2.1.0 release candidate · PDF template / signing simulator"},
	},

	volPipelines: []volPipelineSeed{
		{FeatureKey: 0, ShardIdx: 0, Status: "success", ServiceFile: "saga"},
		{FeatureKey: 0, ShardIdx: 1, Status: "success", ServiceFile: "authorization"},
		{FeatureKey: 2, ShardIdx: 0, Status: "success", ServiceFile: "overdue"},
		{FeatureKey: 3, ShardIdx: 0, Status: "failed", ServiceFile: "pricing", ErrText: "2 unit tests failed: NAV rounding precision (4 vs 2 decimals)"},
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

	gatePassComment:  "Reviewed deliverables and downstream dependencies. Approved to proceed.",
	rejectReason:     "Compliance review failed: auto-invest categories need compliance sign-off before initiation",
	reqRepoReasonFmt: "%s owns this scope: %s",
	defectDescFmt:    "%s\n\nActual: %s\n\nEnvironment: %s",
	exploreTitleFmt:  "# Exploration report: %s\n\n",
	exploreLineFmt:   "- %s/internal/service · %s: %s\n",
	kbSpecFinalFmt:   "[%s] spec final v%d",
	kbReleaseFmt:     "[%s] release %s",
	kbCaseSummaryFmt: "\n\n## Case execution\n- passed %d\n- pending %d\n- failed 0\n",
	casePass:         "Passed",
	casePending:      "Pending",
	acceptanceFmt:    "# Acceptance record: %s\n\n",
	testEnv:          "staging",
	dbDescExtSuffix:  " (sprint 2 extension: see new tables)",
}
