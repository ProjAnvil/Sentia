package demo

import (
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

// The demo documents real change scopes; blank entries represent deliberate
// decisions for that release, not defaults for newly generated drafts.
func createBankRelease(st *store.Store, rel *model.Release, b *seedContent, day time.Time) error {
	text := func(zh, enText string) model.ReleaseItem {
		if b == zhCN {
			return model.ReleaseItem{Text: zh}
		}
		return model.ReleaseItem{Text: enText}
	}
	owner := b.nameByEmail()["ops@jiade.demo"]
	start := day.Add(2 * time.Hour)
	end := start.Add(45 * time.Minute)
	c := model.ReleaseChecklist{
		"version": {Text: rel.Version}, "scope": {Text: rel.ReleaseNote},
		"owner": {Text: owner}, "window": {Text: start.Format(time.RFC3339) + " / " + end.Format(time.RFC3339)},
		"network": {Blank: true}, "middleware": {Blank: true}, "cache_access": {Blank: true},
		"database_access": {Blank: true}, "tables": {Blank: true}, "cache_data": {Blank: true},
		"pre_scripts": {Blank: true}, "post_scripts": {Blank: true},
		"deploy":   text("先在试点分行灰度 5%，观察 10 分钟；健康检查通过后逐步切至 50%、100%。", "Canary at the pilot branch (5%) for 10 minutes. Ramp to 50% then 100% after each health gate."),
		"observe":  text("全量后观察 30 分钟。连续 5 分钟错误率超过 0.5% 或 P95 较基线上升 20% 时暂停并回滚。", "Monitor for 30 minutes after rollout. Stop and roll back on five minutes above 0.5% errors or a 20% p95 increase over baseline."),
		"rollback": {Text: rel.RollbackNote},
	}
	switch rel.Version {
	case "v1.0.0":
		c["config"] = model.ReleaseItem{Text: "balance.cache_ttl=300s"}
		c["cache_access"] = text("核心账务服务申请余额命名空间的读写与失效权限。", "Grant core banking read, write and invalidation on the balance namespace.")
		c["cache_data"] = text("创建企业余额缓存前缀，按租户隔离，首次查询回填。", "Provision tenant-scoped corporate balance prefixes; populate on first read.")
		c["verify"] = text("比较账本余额和缓存结果，支付后立即复查缓存失效。", "Compare ledger and cached balances; verify invalidation after payment.")
	case "v1.1.0":
		c["config"] = model.ReleaseItem{Text: "limit_check_enabled=true"}
		c["tables"] = text("按客户等级导入限额版本，核对生效日期为次日。", "Load tier limits and verify next-day effective dates.")
		c["pre_scripts"] = text("执行限额版本预检，确认同等级无重叠生效区间。", "Run the tier limit preflight and check for overlapping intervals.")
		c["verify"] = text("50 万限额下，30 万放行、60 万挂起，复核工单唯一。", "At a 500k cap, allow 300k and hold 600k with one review ticket.")
	case "v1.2.0":
		c["config"] = model.ReleaseItem{Text: "big_payment_review_enabled=true"}
		c["middleware"] = text("复核队列：支付服务写入，风控服务消费。", "Review queue: payment publishes, risk consumes.")
		c["verify"] = text("恰好 50 万触发复核，拒绝后无扣账流水。", "Exactly 500k triggers review; rejection posts no debit.")
	case "v1.3.0":
		c["config"] = model.ReleaseItem{Text: "statement.schedule=06:00 Asia/Shanghai"}
		c["database_access"] = text("对账批处理只读昨日清算明细，写入差错表。", "Grant the batch read access to yesterday’s settlements and write access to discrepancies.")
		c["tables"] = text("创建差错表及商户、账期、交易号联合唯一索引。", "Create the discrepancy table with a unique merchant, period and transaction index.")
		c["post_scripts"] = text("重算试点商户昨日账单并比对笔数与金额。", "Recalculate yesterday’s pilot statements and reconcile totals and counts.")
		c["verify"] = text("07:00 前可下载 CSV，差一分的记录进入差错表。", "CSV available before 07:00; a one-cent difference appears in discrepancies.")
	case "v2.0.0":
		c["config"] = model.ReleaseItem{Text: "overdue.reminder.bands=M1,M3"}
		c["network"] = text("提醒服务申请通过 HTTPS 访问通知网关。", "Allow the reminder service to reach the notification gateway over HTTPS.")
		c["verify"] = text("重跑日批无重复短信，免打扰账户只收站内信。", "Rerun without duplicate SMS; quiet accounts receive only in-app notices.")
	case "v2.1.0":
		c["config"] = model.ReleaseItem{Text: "settlement.certificate.auto_issue=true"}
		c["network"] = text("贷款服务申请访问电子签章服务，核验生产证书链。", "Request loan service access to the signing service and validate the production certificate chain.")
		c["database_access"] = text("签发服务仅可读结清记录、读写证明登记表。", "Grant the issuer read-only access to settlements and read/write access to the certificate registry.")
		c["tables"] = text("新建证明登记表，以借据号和结清版本建立唯一约束。", "Create a certificate registry unique by loan and settlement version.")
		c["verify"] = text("重放同一结清事件，证明编号不变且只签章一次。", "Replay the settlement event; expect the same certificate ID and exactly one signature.")
	}
	rel.Checklist = c
	if rel.Status == "archived" {
		rel.ProductionStatus = "released"
		rel.StartedBy, rel.ReleasedBy = owner, owner
		rel.StartedAt, rel.ReleasedAt = &start, &end
	}
	if err := st.CreateRelease(rel); err != nil {
		return err
	}
	return st.DB().Model(rel).Update("created_at", day).Error
}
