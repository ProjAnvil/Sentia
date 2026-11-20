-- Sentia integration fixture (generated; do not hand-edit)
-- source: `sentia demo` snapshot, vec0 tables excluded (5 tables)
-- regen: cd tests/integration && uv run gen_fixture.py
BEGIN TRANSACTION;
CREATE TABLE `app_agent_pipeline_events` (`id` integer PRIMARY KEY AUTOINCREMENT,`pipeline_id` integer,`seq` integer,`channel` text,`payload` text,`created_at` datetime);
CREATE TABLE `app_agent_pipeline_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`pipeline_id` integer,`repo_id` integer,`system_requirement_id` integer,`branch_name` text,`dispatch_status` text);
INSERT INTO "app_agent_pipeline_tasks" VALUES(1,1,3,5,'sentia/feature-3-demo','done');
INSERT INTO "app_agent_pipeline_tasks" VALUES(2,2,5,6,'sentia/feature-3-demo','done');
INSERT INTO "app_agent_pipeline_tasks" VALUES(3,3,6,9,'sentia/feature-5-demo','done');
INSERT INTO "app_agent_pipeline_tasks" VALUES(4,4,7,11,'sentia/feature-6-demo','done');
INSERT INTO "app_agent_pipeline_tasks" VALUES(5,5,6,13,'sentia/feature-7-demo','done');
INSERT INTO "app_agent_pipeline_tasks" VALUES(6,6,3,14,'sentia/feature-7-demo','done');
CREATE TABLE `app_agent_pipelines` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`repo_id` integer,`system_requirement_id` integer,`spec_version` integer,`spec_snapshot` text,`plan_snapshot` text,`plugin_snapshot` text,`base_branch` text,`branch_name` text,`executor` text,`repo_head` text,`session_id` text,`status` text,`stage` text,`error` text,`review_comment` text,`review_by` text,`test_report` text,`diff_stat` text,`pushed` numeric,`budget_usd` real,`created_by` text,`heartbeat_at` datetime,`created_at` datetime,`started_at` datetime,`finished_at` datetime);
INSERT INTO "app_agent_pipelines" VALUES(1,'PL0001',3,3,5,1,'payment 支付创建链路前置复核拦截，挂起与放行回调。','payment 支付创建链路前置复核拦截，挂起与放行回调。','[]','main','sentia/feature-3-demo','claude','','','success','','','','','{"passed":6,"failed":0,"skipped":0}','[{"path":"internal/service/x.go","add":42,"del":3},{"path":"internal/service/x_test.go","add":88,"del":0}]',0,0.0,'demo','2026-11-21T14:22:11.222519Z','2026-11-20T14:22:11.222519Z','2026-11-20T12:22:11.222519Z','2026-11-20T13:52:11.222519Z');
INSERT INTO "app_agent_pipelines" VALUES(2,'PL0002',3,5,6,1,'risk 承接复核工单，审批结论回写 payment。','risk 承接复核工单，审批结论回写 payment。','[]','main','sentia/feature-3-demo','claude','','','success','','','','','{"passed":6,"failed":0,"skipped":0}','[{"path":"internal/service/x.go","add":42,"del":3},{"path":"internal/service/x_test.go","add":88,"del":0}]',0,0.0,'demo','2026-11-21T14:22:11.222701Z','2026-11-20T14:22:11.222701Z','2026-11-20T12:22:11.222701Z','2026-11-20T13:52:11.222701Z');
INSERT INTO "app_agent_pipelines" VALUES(3,'PL0003',5,6,9,1,'loan 侧日批扫描逾期借据，产出分级提醒指令。','loan 侧日批扫描逾期借据，产出分级提醒指令。','[]','main','sentia/feature-5-demo','claude','','','success','','','','','{"passed":6,"failed":0,"skipped":0}','[{"path":"internal/service/x.go","add":42,"del":3},{"path":"internal/service/x_test.go","add":88,"del":0}]',0,0.0,'demo','2026-11-21T14:22:11.222841Z','2026-11-20T14:22:11.222841Z','2026-11-20T12:22:11.222841Z','2026-11-20T13:52:11.222841Z');
INSERT INTO "app_agent_pipelines" VALUES(4,'PL0004',6,7,11,1,'wealth 收益聚合接口与产品拆解。','wealth 收益聚合接口与产品拆解。','[]','main','sentia/feature-6-demo','claude','','','failed','','单测 2 失败：净值舍入精度（4 位 vs 2 位）','','','','[{"path":"internal/service/x.go","add":42,"del":3},{"path":"internal/service/x_test.go","add":88,"del":0}]',0,0.0,'demo','2026-11-21T14:22:11.222974Z','2026-11-20T14:22:11.222974Z','2026-11-20T12:22:11.222974Z','2026-11-20T13:52:11.222974Z');
INSERT INTO "app_agent_pipelines" VALUES(5,'PL0005',7,6,13,1,'loan 展期规则校验、费用计算与计划重排。','loan 展期规则校验、费用计算与计划重排。','[]','main','sentia/feature-7-demo','claude','','','coding','coding','','','','','',0,0.0,'demo','2026-11-21T14:22:11.223112Z','2026-11-20T14:22:11.223112Z','2026-11-20T14:02:11.223112Z','0001-01-01T00:00:00Z');
INSERT INTO "app_agent_pipelines" VALUES(6,'PL0006',7,3,14,1,'payment 代扣协议扣款日同步更新。','payment 代扣协议扣款日同步更新。','[]','main','sentia/feature-7-demo','claude','','','waiting_review','reporting','','','','','',0,0.0,'demo','2026-11-21T14:22:11.223245Z','2026-11-20T14:22:11.223245Z','2026-11-20T14:02:11.223245Z','0001-01-01T00:00:00Z');
CREATE TABLE `app_agent_plugin_registries` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`git_url` text,`added_by` text,`created_at` datetime);
CREATE TABLE `app_agent_plugins` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`registry_id` integer,`source_type` text,`version` text,`rev` text,`enabled` numeric,`installed_by` text,`origin_run_id` integer,`created_at` datetime,`updated_at` datetime);
CREATE TABLE `app_chat_messages` (`id` integer PRIMARY KEY AUTOINCREMENT,`session_id` integer,`role` text,`content` text,`created_at` datetime);
INSERT INTO "app_chat_messages" VALUES(1,1,'user','转账限额是按客户等级配置吗？变更后什么时候生效？','2026-11-17T10:00:00Z');
INSERT INTO "app_chat_messages" VALUES(2,1,'assistant','根据平台内物料：行内转账限额按客户等级（普通/金卡/私行）配置，通过 customer 服务的限额参数接口管理，变更次日生效 [1]。','2026-11-17T10:01:00Z');
INSERT INTO "app_chat_messages" VALUES(3,2,'user','余额查询的缓存策略是什么？支付成功后会失效吗？','2026-11-18T10:00:00Z');
INSERT INTO "app_chat_messages" VALUES(4,2,'assistant','core-banking 余额查询使用 core:balance:{account_id} 缓存，TTL 300s；支付落账成功后按 saga 补偿顺序删除该 key（先落账后删 key）[1]。','2026-11-18T10:01:00Z');
CREATE TABLE `app_chat_sessions` (`id` integer PRIMARY KEY AUTOINCREMENT,`user_id` integer,`title` text,`last_message_id` integer,`summary` text,`created_at` datetime);
INSERT INTO "app_chat_sessions" VALUES(1,2,'限额配置讨论',2,'讨论了转账限额按客户等级配置与次日生效的口径。','2026-11-17T10:00:00Z');
INSERT INTO "app_chat_sessions" VALUES(2,2,'余额缓存策略',4,'','2026-11-18T10:00:00Z');
CREATE TABLE `app_chat_vec_chunks` (`id` integer PRIMARY KEY AUTOINCREMENT,`entity_type` text,`entity_id` integer,`title` text,`chunk_text` text,`allowed_roles` text,`embedder_ver` text,`created_at` datetime);
INSERT INTO "app_chat_vec_chunks" VALUES(1,'kb',930983628630916606,'KB SUMMARY: core-banking','# core-banking 结构摘要

## 目录概览

- `internal/domain`：3 个文件
- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/core-banking`：1 个文件
','[]','local-v1','2026-11-20T14:22:11.137982Z');
INSERT INTO "app_chat_vec_chunks" VALUES(2,'kb',371446753894646205,'KB ARCHITECTURE: core-banking','# core-banking 架构推断

## 入口推断

- `cmd/core-banking/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','[]','local-v1','2026-11-20T14:22:11.143881Z');
INSERT INTO "app_chat_vec_chunks" VALUES(3,'kb',4146261024140239207,'KB FILE_INDEX: core-banking','# 文件索引

- `README.md`（132 bytes）
- `cmd/core-banking/main.go`（193 bytes）
- `go.mod`（35 bytes）
- `internal/domain/account.go`（186 bytes）
- `internal/domain/hold.go`（215 bytes）
- `internal/domain/ledger.go`（210 bytes）
- `internal/service/balance_query.go`（158 bytes）
- `internal/service/posting.go`（154 bytes）
','[]','local-v1','2026-11-20T14:22:11.144198Z');
INSERT INTO "app_chat_vec_chunks" VALUES(4,'kb',4539141551326179312,'KB README: core-banking','# core-banking

核心账务：活期/定存、复式记账、余额、过账/冲正、资金冻结（hold/place/release/capture）

- 文件总数：8
- 总体积：1.3 KB
- 默认分支：main

## 语言构成

- Go：6 个文件
- Markdown：1 个文件
- 其他：1 个文件
','[]','local-v1','2026-11-20T14:22:11.144422Z');
INSERT INTO "app_chat_vec_chunks" VALUES(5,'kb',3919065042348988111,'KB README: customer','# customer

客户中心：客户信息、账户关系、KYC、gRPC 查询服务

- 文件总数：6
- 总体积：0.7 KB
- 默认分支：main

## 语言构成

- Go：4 个文件
- Markdown：1 个文件
- 其他：1 个文件
','[]','local-v1','2026-11-20T14:22:11.145114Z');
INSERT INTO "app_chat_vec_chunks" VALUES(6,'kb',1292581213925421611,'KB SUMMARY: customer','# customer 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/customer`：1 个文件
- `internal/domain`：1 个文件
','[]','local-v1','2026-11-20T14:22:11.145291Z');
INSERT INTO "app_chat_vec_chunks" VALUES(7,'kb',4089641520391970554,'KB ARCHITECTURE: customer','# customer 架构推断

## 入口推断

- `cmd/customer/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','[]','local-v1','2026-11-20T14:22:11.145462Z');
INSERT INTO "app_chat_vec_chunks" VALUES(8,'kb',4156505493637390792,'KB FILE_INDEX: customer','# 文件索引

- `README.md`（81 bytes）
- `cmd/customer/main.go`（142 bytes）
- `go.mod`（31 bytes）
- `internal/domain/customer.go`（205 bytes）
- `internal/service/customer_reader.go`（133 bytes）
- `internal/service/kyc.go`（87 bytes）
','[]','local-v1','2026-11-20T14:22:11.145632Z');
INSERT INTO "app_chat_vec_chunks" VALUES(9,'kb',689020263275325699,'KB ARCHITECTURE: payment','# payment 架构推断

## 入口推断

- `cmd/payment/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','[]','local-v1','2026-11-20T14:22:11.146306Z');
INSERT INTO "app_chat_vec_chunks" VALUES(10,'kb',2983287486819420873,'KB FILE_INDEX: payment','# 文件索引

- `README.md`（101 bytes）
- `cmd/payment/main.go`（162 bytes）
- `go.mod`（30 bytes）
- `internal/domain/merchant.go`（123 bytes）
- `internal/domain/payment.go`（299 bytes）
- `internal/service/authorize.go`（138 bytes）
- `internal/service/reconciliation.go`（149 bytes）
- `internal/service/saga.go`（136 bytes）
','[]','local-v1','2026-11-20T14:22:11.146484Z');
INSERT INTO "app_chat_vec_chunks" VALUES(11,'kb',1097895898886180498,'KB README: payment','# payment

支付：转账、商户、消费、durable 支付工作流引擎（saga 前向+补偿）

- 文件总数：8
- 总体积：1.1 KB
- 默认分支：main

## 语言构成

- Go：6 个文件
- Markdown：1 个文件
- 其他：1 个文件
','[]','local-v1','2026-11-20T14:22:11.14665Z');
INSERT INTO "app_chat_vec_chunks" VALUES(12,'kb',2961118935461321344,'KB SUMMARY: payment','# payment 结构摘要

## 目录概览

- `internal/service`：3 个文件
- `(根目录)`：2 个文件
- `internal/domain`：2 个文件
- `cmd/payment`：1 个文件
','[]','local-v1','2026-11-20T14:22:11.146815Z');
INSERT INTO "app_chat_vec_chunks" VALUES(13,'kb',4389849899928146137,'KB README: reward','# reward

权益：积分、优惠券、活动

- 文件总数：5
- 总体积：0.4 KB
- 默认分支：main

## 语言构成

- Go：3 个文件
- Markdown：1 个文件
- 其他：1 个文件
','[]','local-v1','2026-11-20T14:22:11.147321Z');
INSERT INTO "app_chat_vec_chunks" VALUES(14,'kb',2066393679764181109,'KB SUMMARY: reward','# reward 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `cmd/reward`：1 个文件
- `internal/domain`：1 个文件
- `internal/service`：1 个文件
','[]','local-v1','2026-11-20T14:22:11.147528Z');
INSERT INTO "app_chat_vec_chunks" VALUES(15,'kb',4089564524817447656,'KB ARCHITECTURE: reward','# reward 架构推断

## 入口推断

- `cmd/reward/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','[]','local-v1','2026-11-20T14:22:11.147828Z');
INSERT INTO "app_chat_vec_chunks" VALUES(16,'kb',2231698796523364450,'KB FILE_INDEX: reward','# 文件索引

- `README.md`（47 bytes）
- `cmd/reward/main.go`（108 bytes）
- `go.mod`（29 bytes）
- `internal/domain/points.go`（140 bytes）
- `internal/service/earning.go`（121 bytes）
','[]','local-v1','2026-11-20T14:22:11.148081Z');
INSERT INTO "app_chat_vec_chunks" VALUES(17,'kb',97298581981906444,'KB README: risk','# risk

风控：规则、事件、黑名单、支付授权（authorize/void）

- 文件总数：6
- 总体积：0.7 KB
- 默认分支：main

## 语言构成

- Go：4 个文件
- Markdown：1 个文件
- 其他：1 个文件
','[]','local-v1','2026-11-20T14:22:11.148773Z');
INSERT INTO "app_chat_vec_chunks" VALUES(18,'kb',3209320716240433274,'KB SUMMARY: risk','# risk 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/risk`：1 个文件
- `internal/domain`：1 个文件
','[]','local-v1','2026-11-20T14:22:11.148973Z');
INSERT INTO "app_chat_vec_chunks" VALUES(19,'kb',1927473017430768657,'KB ARCHITECTURE: risk','# risk 架构推断

## 入口推断

- `cmd/risk/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','[]','local-v1','2026-11-20T14:22:11.149152Z');
INSERT INTO "app_chat_vec_chunks" VALUES(20,'kb',607750876343825803,'KB FILE_INDEX: risk','# 文件索引

- `README.md`（80 bytes）
- `cmd/risk/main.go`（141 bytes）
- `go.mod`（27 bytes）
- `internal/domain/rule.go`（151 bytes）
- `internal/service/authorization.go`（132 bytes）
- `internal/service/scoring.go`（164 bytes）
','[]','local-v1','2026-11-20T14:22:11.149332Z');
INSERT INTO "app_chat_vec_chunks" VALUES(21,'kb',2003355189053664779,'KB README: loan','# loan

信贷：借据、还款、逾期、余额快照

- 文件总数：7
- 总体积：0.8 KB
- 默认分支：main

## 语言构成

- Go：5 个文件
- Markdown：1 个文件
- 其他：1 个文件
','[]','local-v1','2026-11-20T14:22:11.149924Z');
INSERT INTO "app_chat_vec_chunks" VALUES(22,'kb',3811588729322013063,'KB SUMMARY: loan','# loan 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/domain`：2 个文件
- `internal/service`：2 个文件
- `cmd/loan`：1 个文件
','[]','local-v1','2026-11-20T14:22:11.150097Z');
INSERT INTO "app_chat_vec_chunks" VALUES(23,'kb',3971146795839017054,'KB ARCHITECTURE: loan','# loan 架构推断

## 入口推断

- `cmd/loan/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','[]','local-v1','2026-11-20T14:22:11.150263Z');
INSERT INTO "app_chat_vec_chunks" VALUES(24,'kb',4153774464920287884,'KB FILE_INDEX: loan','# 文件索引

- `README.md`（57 bytes）
- `cmd/loan/main.go`（118 bytes）
- `go.mod`（27 bytes）
- `internal/domain/loan.go`（192 bytes）
- `internal/domain/repayment.go`（152 bytes）
- `internal/service/approval.go`（121 bytes）
- `internal/service/overdue.go`（140 bytes）
','[]','local-v1','2026-11-20T14:22:11.150432Z');
INSERT INTO "app_chat_vec_chunks" VALUES(25,'kb',1662430075686476382,'KB README: wealth','# wealth

财富：产品、净值、持仓、订单、收益

- 文件总数：6
- 总体积：0.6 KB
- 默认分支：main

## 语言构成

- Go：4 个文件
- Markdown：1 个文件
- 其他：1 个文件
','[]','local-v1','2026-11-20T14:22:11.1509Z');
INSERT INTO "app_chat_vec_chunks" VALUES(26,'kb',3563885535007420076,'KB SUMMARY: wealth','# wealth 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/wealth`：1 个文件
- `internal/domain`：1 个文件
','[]','local-v1','2026-11-20T14:22:11.151145Z');
INSERT INTO "app_chat_vec_chunks" VALUES(27,'kb',2207809186042246311,'KB ARCHITECTURE: wealth','# wealth 架构推断

## 入口推断

- `cmd/wealth/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','[]','local-v1','2026-11-20T14:22:11.151391Z');
INSERT INTO "app_chat_vec_chunks" VALUES(28,'kb',733657503484327485,'KB FILE_INDEX: wealth','# 文件索引

- `README.md`（62 bytes）
- `cmd/wealth/main.go`（123 bytes）
- `go.mod`（29 bytes）
- `internal/domain/holding.go`（180 bytes）
- `internal/service/order.go`（110 bytes）
- `internal/service/pricing.go`（154 bytes）
','[]','local-v1','2026-11-20T14:22:11.151579Z');
INSERT INTO "app_chat_vec_chunks" VALUES(29,'api',1,'接口 网关路由转发','HTTP ANY /api/v1/**
统一入口，按路径前缀路由到下游服务。','[]','local-v1','2026-11-20T14:22:11.152058Z');
INSERT INTO "app_chat_vec_chunks" VALUES(30,'api',2,'接口 查询余额','HTTP GET /api/v1/accounts/{id}/balance
查询账户余额，支持多币种。','[]','local-v1','2026-11-20T14:22:11.152557Z');
INSERT INTO "app_chat_vec_chunks" VALUES(31,'api',3,'接口 账户开户','HTTP POST /api/v1/accounts
对公/对私账户开户。','[]','local-v1','2026-11-20T14:22:11.152998Z');
INSERT INTO "app_chat_vec_chunks" VALUES(32,'api',4,'接口 冻结账户','HTTP POST /api/v1/accounts/{id}/freeze
风控命中后冻结账户。','[]','local-v1','2026-11-20T14:22:11.153338Z');
INSERT INTO "app_chat_vec_chunks" VALUES(33,'api',5,'接口 创建支付单','HTTP POST /api/v1/payments
收单主流程。','[]','local-v1','2026-11-20T14:22:11.153751Z');
INSERT INTO "app_chat_vec_chunks" VALUES(34,'api',6,'接口 支付回调','HTTP POST /api/v1/payments/callback
渠道回调，幂等处理。','[]','local-v1','2026-11-20T14:22:11.154014Z');
INSERT INTO "app_chat_vec_chunks" VALUES(35,'api',7,'接口 贷款申请','HTTP POST /api/v1/loans
贷款申请受理，TBD 额度上限待确认。','[]','local-v1','2026-11-20T14:22:11.154464Z');
INSERT INTO "app_chat_vec_chunks" VALUES(36,'api',8,'接口 贷款审批','HTTP POST /api/v1/loans/{id}/approve
审批流，调用风控评分。','[]','local-v1','2026-11-20T14:22:11.154781Z');
INSERT INTO "app_chat_vec_chunks" VALUES(37,'api',9,'接口 风控评分','HTTP POST /api/v1/risk/score
实时评分，RPC 供贷款/支付调用。','[]','local-v1','2026-11-20T14:22:11.155201Z');
INSERT INTO "app_chat_vec_chunks" VALUES(38,'api',10,'接口 黑名单检查','HTTP POST /api/v1/risk/blacklist
名单筛查。','[]','local-v1','2026-11-20T14:22:11.155589Z');
INSERT INTO "app_chat_vec_chunks" VALUES(39,'api',11,'接口 积分发放','HTTP POST /api/v1/notifications
异步通知下发。','[]','local-v1','2026-11-20T14:22:11.156291Z');
INSERT INTO "app_chat_vec_chunks" VALUES(40,'api',12,'接口 客户详情','HTTP GET /api/v1/customers/{id}
客户 360 视图。','[]','local-v1','2026-11-20T14:22:11.156861Z');
INSERT INTO "app_chat_vec_chunks" VALUES(41,'api',13,'接口 KYC 提交','HTTP POST /api/v1/customers/{id}/kyc
KYC 材料提交与核验。','[]','local-v1','2026-11-20T14:22:11.157307Z');
INSERT INTO "app_chat_vec_chunks" VALUES(42,'redis_key',1,'Redis key core:balance:{account_id}','key=core:balance:{account_id} ttl=300s value=string 序列化=json 场景=余额缓存，支付/查询共用','[]','local-v1','2026-11-20T14:22:11.166073Z');
INSERT INTO "app_chat_vec_chunks" VALUES(43,'redis_key',2,'Redis key core:hold:{account_id}','key=core:hold:{account_id} ttl=-1 value=string 序列化=json 场景=冻结标记','[]','local-v1','2026-11-20T14:22:11.166273Z');
INSERT INTO "app_chat_vec_chunks" VALUES(44,'redis_key',3,'Redis key pay:idemp:{order_no}','key=pay:idemp:{order_no} ttl=24h value=string 序列化=json 场景=支付幂等键','[]','local-v1','2026-11-20T14:22:11.166437Z');
INSERT INTO "app_chat_vec_chunks" VALUES(45,'redis_key',4,'Redis key risk:score:{customer_id}','key=risk:score:{customer_id} ttl=600s value=hash 序列化=json 场景=评分缓存','[]','local-v1','2026-11-20T14:22:11.166607Z');
INSERT INTO "app_chat_vec_chunks" VALUES(46,'redis_key',5,'Redis key loan:limit:{customer_id}','key=loan:limit:{customer_id} ttl=3600s value=string 序列化=json 场景=贷款额度缓存','[]','local-v1','2026-11-20T14:22:11.166761Z');
INSERT INTO "app_chat_vec_chunks" VALUES(47,'feature',1,'Feature: 对公账户余额查询','对公账户余额查询
# 对公账户余额查询（PRD 示例）

## 背景
对公客户需要在网银与柜面查询实时余额。当前余额来自 core-banking，缓存命中率低。

## 功能要求
1. 提供按账户 ID 查询余额的 HTTP 接口，P99 < 200ms
2. 余额缓存 300s，支付成功必须即时失效（支付走 payment 的 saga，最终扣账在 core-banking）（TBD：是否采用 binlog 推送或双删，待架构评审）
3. 多币种支持：CNY/USD/HKD，币种范围可能扩展，暂不确定

## 非功能
- 并发 1000 QPS 不降级
- 审计日志记录每次查询

## 验收标准
- 缓存命中与回源结果一致
- 支付后 1s 内余额刷新','[]','local-v1','2026-11-20T14:22:11.166984Z');
INSERT INTO "app_chat_vec_chunks" VALUES(48,'requirement',1,'需求条目 #1: 对公账户余额查询','对公账户余额查询

歧义: ','[]','local-v1','2026-11-20T14:22:11.169874Z');
INSERT INTO "app_chat_vec_chunks" VALUES(49,'requirement',2,'需求条目 #2: 对公账户余额查询（PRD 示例）','对公账户余额查询（PRD 示例）

歧义: ','[]','local-v1','2026-11-20T14:22:11.170097Z');
INSERT INTO "app_chat_vec_chunks" VALUES(50,'requirement',3,'需求条目 #3: 背景','背景
对公客户需要在网银与柜面查询实时余额。当前余额来自 core-banking，缓存命中率低。

歧义: ','[]','local-v1','2026-11-20T14:22:11.17033Z');
INSERT INTO "app_chat_vec_chunks" VALUES(51,'requirement',4,'需求条目 #4: 功能要求','功能要求
1. 提供按账户 ID 查询余额的 HTTP 接口，P99 < 200ms
2. 余额缓存 300s，支付成功必须即时失效（支付走 payment 的 saga，最终扣账在 core-banking）（TBD：是否采用 binlog 推送或双删，待架构评审）
3. 多币种支持：CNY/USD/HKD，币种范围可能扩展，暂不确定

歧义: 含歧义词「TBD」; 含歧义词「可能」; 含歧义词「暂不确定」','[]','local-v1','2026-11-20T14:22:11.170512Z');
INSERT INTO "app_chat_vec_chunks" VALUES(52,'requirement',5,'需求条目 #5: 非功能','非功能
- 并发 1000 QPS 不降级
- 审计日志记录每次查询

歧义: ','[]','local-v1','2026-11-20T14:22:11.170661Z');
INSERT INTO "app_chat_vec_chunks" VALUES(53,'requirement',6,'需求条目 #6: 验收标准','验收标准
- 缓存命中与回源结果一致
- 支付后 1s 内余额刷新

歧义: ','[]','local-v1','2026-11-20T14:22:11.17078Z');
INSERT INTO "app_chat_vec_chunks" VALUES(54,'archive',1,'[对公账户余额查询] spec 定稿 v1','# 系统需求规格：余额查询与缓存失效（core-banking）
**所属功能**：对公账户余额查询
**来源需求**：PRD「对公账户余额查询」§功能要求 1/2
**微服务**：core-banking
**文档状态**：定稿（v1）','[]','local-v1','2026-11-20T14:22:11.17168Z');
INSERT INTO "app_chat_vec_chunks" VALUES(55,'archive',1,'[对公账户余额查询] spec 定稿 v1','## 1. 背景与目标
对公客户在网银与柜面查询实时余额，当前余额读路径直连账务库，缓存命中率低，
高峰期 P99 已接近 500ms。本系统需求将余额查询收敛为 core-banking 的标准读接口，
并引入短 TTL 缓存与支付落账联动失效，使 P99 稳定在 200ms 以内。','[]','local-v1','2026-11-20T14:22:11.171747Z');
INSERT INTO "app_chat_vec_chunks" VALUES(56,'archive',1,'[对公账户余额查询] spec 定稿 v1','## 2. 用户场景
- US-1 作为对公客户，我在网银查看账户余额时，希望 1 秒内看到与账务一致的数字，以便安排当日资金头寸。
- US-2 作为柜员，我在为客户办理业务时查询余额，希望结果标注币种与冻结金额，避免口头换算出错。
- US-3 作为运维值班，我希望余额接口有独立监控与降级开关，缓存故障时能一键回源直查。','[]','local-v1','2026-11-20T14:22:11.17179Z');
INSERT INTO "app_chat_vec_chunks" VALUES(57,'archive',1,'[对公账户余额查询] spec 定稿 v1','### 边界场景
- EC-1 支付落账与缓存删除之间存在至多 1s 窗口，期间读到旧余额属可接受语义（与 PRD 验收一致）。
- EC-2 多币种账户按账户主币种返回，不做跨币种折算。
- EC-3 账户被全额冻结（holds 覆盖余额）时仍返回余额与可用额两个字段，由调用方决定展示。','[]','local-v1','2026-11-20T14:22:11.17183Z');
INSERT INTO "app_chat_vec_chunks" VALUES(58,'archive',1,'[对公账户余额查询] spec 定稿 v1','## 3. 功能需求
- FR-001 MUST 提供 GET /api/v1/accounts/{id}/balance，返回 balance、currency、available_balance、held_amount，P99 < 200ms。
- FR-002 MUST 余额读缓存 key 为 core:balance:{account_id}，TTL 300s，string+json 序列化。
- FR-003 MUST 支付 saga 落账成功后删除对应缓存 key（补偿顺序：先落账、后删 key，与复式记账事务同批提交删除指令）。
- FR-004 MUST 每次查询写审计日志（账户、渠道、耗时、命中标记），保留 180 天。
- FR-005 SHOULD 缓存组件故障时自动降级为直查账务库并告警，接口不整体不可用。
- FR-006 MUST 币种集合遵循 currency 枚举（CNY/USD/HKD 起步可扩展），未知币种账户返回 ENUM_INVALID。','[]','local-v1','2026-11-20T14:22:11.17188Z');
INSERT INTO "app_chat_vec_chunks" VALUES(59,'archive',1,'[对公账户余额查询] spec 定稿 v1','### 关键实体
- accounts：余额快照来源（balance 为主账余额）。
- ledger_entries：复式记账流水，冲正写反向分录；余额以流水累计值与快照对账。
- holds：在途冻结，available_balance = balance - Σ placed 冻结额。','[]','local-v1','2026-11-20T14:22:11.171916Z');
INSERT INTO "app_chat_vec_chunks" VALUES(60,'archive',1,'[对公账户余额查询] spec 定稿 v1','### GET /api/v1/accounts/{id}/balance
| 参数 | 位置 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- | --- |
| id | path | string | 是 | 账户号 |响应（200）：~~~json
{
  "account_id": "622200001111",
  "currency": "CNY",
  "balance": "1000000.00",
  "available_balance": "940000.00",
  "held_amount": "60000.00",
  "as_of": "2026-11-20T10:00:00Z"
}
~~~错误码：ACCOUNT_NOT_FOUND（404）、ENUM_INVALID（422）。','[]','local-v1','2026-11-20T14:22:11.171962Z');
INSERT INTO "app_chat_vec_chunks" VALUES(61,'archive',1,'[对公账户余额查询] spec 定稿 v1','## 5. 数据与缓存设计
| 缓存 key | TTL | 结构 | 失效触发 |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s | string(json) | 支付落账成功后主动删除 |- 回源路径：accounts 快照 + holds 聚合，单账户 QPS 上限按 1000 设计（PRD 非功能）。
- 缓存删除失败时重试 3 次并落补偿队列，不阻塞 saga 主流程。','[]','local-v1','2026-11-20T14:22:11.172007Z');
INSERT INTO "app_chat_vec_chunks" VALUES(62,'archive',1,'[对公账户余额查询] spec 定稿 v1','## 6. 验收标准
- SC-101 缓存命中与回源直查结果一致（含 available_balance 口径）。
- SC-102 支付成功后 1s 内余额刷新（旧值窗口 ≤1s）。
- SC-103 1000 QPS 压测下 P99 < 200ms，无降级。
- SC-104 每次查询可在审计日志检索到对应记录。','[]','local-v1','2026-11-20T14:22:11.172044Z');
INSERT INTO "app_chat_vec_chunks" VALUES(63,'archive',1,'[对公账户余额查询] spec 定稿 v1','## 7. 假设与依赖
- 依赖 payment 的 saga 落账事件（先落账后失效的顺序约束）。
- 假设柜面与网银共用本接口，渠道差异由网关层补充请求头。
- TBD（沿自 PRD）：失效通道采用 binlog 推送还是双删，待架构评审；当前按同步删除+补偿实现。','[]','local-v1','2026-11-20T14:22:11.172081Z');
INSERT INTO "app_chat_vec_chunks" VALUES(65,'feature',2,'Feature: 行内转账限额管理','行内转账限额管理
# 行内转账限额管理

## 背景
个人客户行内转账单笔/日累计超限时需风控复核；当前限额校验逻辑散落在各服务，口径不一致。

## 需求
- 转账发起时校验单笔与日累计限额，超限自动转人工审核
- 限额参数按客户等级配置，变更次日生效','[]','local-v1','2026-11-20T14:22:11.179033Z');
INSERT INTO "app_chat_vec_chunks" VALUES(66,'feature',3,'Feature: 大额支付人工复核','大额支付人工复核
# 大额支付人工复核（PRD）

## 背景
单笔 50 万以上的支付目前直接放行，监管要求大额交易必须留痕复核。

## 功能要求
1. 单笔 ≥50 万的支付创建后进入人工复核工单，复核通过才继续扣账
2. 复核工单 SLA 30 分钟，超时升级值班经理（TBD：升级渠道用电话还是 IM）

## 验收标准
- 超额支付生成工单且支付挂起
- 复核拒绝后支付终止并通知客户','[]','local-v1','2026-11-20T14:22:11.179944Z');
INSERT INTO "app_chat_vec_chunks" VALUES(67,'archive',3,'[大额支付人工复核] spec 定稿 v1','# 系统需求规格：支付前置人工复核拦截（payment）
**所属功能**：大额支付人工复核
**微服务**：payment
**文档状态**：定稿（v1）','[]','local-v1','2026-11-20T14:22:11.184527Z');
INSERT INTO "app_chat_vec_chunks" VALUES(68,'archive',3,'[大额支付人工复核] spec 定稿 v1','## 1. 背景与目标
单笔 50 万以上的支付按监管要求必须留痕复核。支付创建链路前置拦截：金额达标即落
复核工单并挂起扣账，复核结论回调后续跑或终止 saga。门槛可配置（big_payment_review_threshold），
默认 500,000。','[]','local-v1','2026-11-20T14:22:11.184618Z');
INSERT INTO "app_chat_vec_chunks" VALUES(69,'archive',3,'[大额支付人工复核] spec 定稿 v1','## 2. 用户场景
- US-1 作为支付客户，我的大额支付进入人工复核时希望明确看到「复核中」状态与预计时限，而不是超时报错。
- US-2 作为复核员，我希望工单自动携带金额、渠道、收款方摘要，免去人工翻查支付单。','[]','local-v1','2026-11-20T14:22:11.184662Z');
INSERT INTO "app_chat_vec_chunks" VALUES(70,'archive',3,'[大额支付人工复核] spec 定稿 v1','### 边界场景
- EC-1 恰好等于门槛金额（50 万整）触发复核（含等值）。
- EC-2 复核期间支付单挂起超 30 分钟（SLA）自动升级，不自动终止。
- EC-3 重复回调幂等：同一工单第二次 approve/reject 只留痕不重放 saga。','[]','local-v1','2026-11-20T14:22:11.184701Z');
INSERT INTO "app_chat_vec_chunks" VALUES(71,'archive',3,'[大额支付人工复核] spec 定稿 v1','## 3. 功能需求
- FR-001 MUST POST /api/v1/payments 金额 ≥ 门槛值时置 status=review 并生成复核工单。
- FR-002 MUST 复核回调 approve 后从断点续跑 saga；reject 终止并通知客户。
- FR-003 MUST 工单号幂等，重复结论只留痕。
- FR-004 SHOULD 拦截切面 P99 < 10ms。','[]','local-v1','2026-11-20T14:22:11.184748Z');
INSERT INTO "app_chat_vec_chunks" VALUES(72,'archive',3,'[大额支付人工复核] spec 定稿 v1','### 关键实体与数据
- payments：支付单状态机新增 review 态。
- review_orders（跨服务共管）：工单号、SLA、状态；payment 侧只写挂起与回调字段。','[]','local-v1','2026-11-20T14:22:11.184786Z');
INSERT INTO "app_chat_vec_chunks" VALUES(73,'archive',3,'[大额支付人工复核] spec 定稿 v1','## 4. 验收标准
- SC-101 50 万整额触发工单且支付挂起；49.9 万直接放行。
- SC-102 复核拒绝后支付终止并通知。
- SC-103 重复回调不产生二次扣账。','[]','local-v1','2026-11-20T14:22:11.184823Z');
INSERT INTO "app_chat_vec_chunks" VALUES(74,'archive',3,'[大额支付人工复核] spec 定稿 v1','## 5. 假设与依赖
- 依赖 risk 承接工单流转（其「复核工单流转」系统需求）。
- 假设门槛调整低频，走配置发布即可。','[]','local-v1','2026-11-20T14:22:11.18486Z');
INSERT INTO "app_chat_vec_chunks" VALUES(75,'archive',4,'[大额支付人工复核] spec 定稿 v1','# 系统需求规格：复核工单流转（risk）
**所属功能**：大额支付人工复核
**微服务**：risk
**文档状态**：定稿（v1）','[]','local-v1','2026-11-20T14:22:11.18513Z');
INSERT INTO "app_chat_vec_chunks" VALUES(76,'archive',4,'[大额支付人工复核] spec 定稿 v1','## 1. 背景与目标
risk 承接大额支付复核工单：消费 payment.review_requested 事件落单，复核员给出
approve/reject 结论回调 payment；SLA 30 分钟，超时升级值班经理（升级渠道沿用工单
系统既有机制，电话或 IM 由值班侧自选）。','[]','local-v1','2026-11-20T14:22:11.185195Z');
INSERT INTO "app_chat_vec_chunks" VALUES(77,'archive',4,'[大额支付人工复核] spec 定稿 v1','## 2. 用户场景
- US-1 作为复核员，我在复核队列按剩余 SLA 排序处理工单，一次看到金额、渠道、收款方摘要。
- US-2 作为值班经理，我希望超时工单自动升级到我，而不是静默过期。','[]','local-v1','2026-11-20T14:22:11.185233Z');
INSERT INTO "app_chat_vec_chunks" VALUES(78,'archive',4,'[大额支付人工复核] spec 定稿 v1','### 边界场景
- EC-1 事件重复投递按 (payment_id, attempt) 幂等。
- EC-2 结论回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。','[]','local-v1','2026-11-20T14:22:11.185273Z');
INSERT INTO "app_chat_vec_chunks" VALUES(79,'archive',4,'[大额支付人工复核] spec 定稿 v1','## 3. 功能需求
- FR-001 MUST 消费 payment.review_requested 落 review_orders（快照齐备）。
- FR-002 MUST 结论 approve/reject 回调 payment 并落 authorizations。
- FR-003 MUST 工单 30 分钟未决自动升级（事件 + 队列置顶标记）。
- FR-004 MUST 消费与结论全链路留痕（操作人、时间、备注）。','[]','local-v1','2026-11-20T14:22:11.185314Z');
INSERT INTO "app_chat_vec_chunks" VALUES(80,'archive',4,'[大额支付人工复核] spec 定稿 v1','### 关键实体与数据
- review_orders：状态机 open → decided → callback_done。
- authorizations：结论留痕（decision、操作人、时间、备注）。','[]','local-v1','2026-11-20T14:22:11.185352Z');
INSERT INTO "app_chat_vec_chunks" VALUES(81,'archive',4,'[大额支付人工复核] spec 定稿 v1','## 4. 验收标准
- SC-101 事件 100% 落单，重复事件不重复建单。
- SC-102 结论正确驱动支付续跑/终止。
- SC-103 超时工单 30 分钟整点升级且可见。','[]','local-v1','2026-11-20T14:22:11.185388Z');
INSERT INTO "app_chat_vec_chunks" VALUES(82,'archive',4,'[大额支付人工复核] spec 定稿 v1','## 5. 假设与依赖
- 依赖 payment 的事件契约与回调端点；升级通道沿用工单系统值班机制。','[]','local-v1','2026-11-20T14:22:11.185422Z');
INSERT INTO "app_chat_vec_chunks" VALUES(83,'archive',5,'[大额支付人工复核] 发布 v1.2.0','Feature: 大额支付人工复核 发布 v1.2.0。50 万门槛拦截、复核工单 SLA 上线。

关闭 big_payment_review_enabled 开关直连扣账；工单数据保留。

## 用例执行
- 通过 3
- 失败 0
','[]','local-v1','2026-11-20T14:22:11.185671Z');
INSERT INTO "app_chat_vec_chunks" VALUES(84,'feature',4,'Feature: 商户收单对账单下载','商户收单对账单下载
# 商户收单对账单下载（PRD）

## 背景
商户目前通过邮件接收日对账单，时效差且易丢失。

## 功能要求
1. T+1 生成商户对账文件（CSV），商户门户自助下载
2. 对账差异自动标记：渠道金额与账务金额不一致的行打标并生成补单单据

## 非功能
- 文件生成截止每日 07:00

## 验收标准
- 差异行 100% 打标
- 文件可按日期重拉','[]','local-v1','2026-11-20T14:22:11.185936Z');
INSERT INTO "app_chat_vec_chunks" VALUES(85,'archive',6,'[商户收单对账单下载] spec 定稿 v1','# 系统需求规格：对账文件生成（payment）
**所属功能**：商户收单对账单下载
**微服务**：payment
**文档状态**：定稿（v1）','[]','local-v1','2026-11-20T14:22:11.18978Z');
INSERT INTO "app_chat_vec_chunks" VALUES(86,'archive',6,'[商户收单对账单下载] spec 定稿 v1','## 1. 背景与目标
商户日对账文件由邮件改自助下载：每日 07:00 前生成 T+1 商户维度 CSV（含差异标记
列），商户门户按日期拉取与重拉；差异行自动打标并联动 core-banking 补单。','[]','local-v1','2026-11-20T14:22:11.189912Z');
INSERT INTO "app_chat_vec_chunks" VALUES(87,'archive',6,'[商户收单对账单下载] spec 定稿 v1','## 2. 用户场景
- US-1 作为商户财务，我每天 07:00 后在门户下载昨日对账 CSV，差异行一眼可辨。
- US-2 作为运营，我希望文件生成失败自动告警并支持按日期重跑。','[]','local-v1','2026-11-20T14:22:11.19Z');
INSERT INTO "app_chat_vec_chunks" VALUES(88,'archive',6,'[商户收单对账单下载] spec 定稿 v1','### 边界场景
- EC-1 当日无交易：仍生成仅含表头的空文件（可下载）。
- EC-2 重拉按日期幂等：同日期重复下载返回同一文件签名。','[]','local-v1','2026-11-20T14:22:11.190059Z');
INSERT INTO "app_chat_vec_chunks" VALUES(89,'archive',6,'[商户收单对账单下载] spec 定稿 v1','## 3. 功能需求
- FR-001 MUST 日批聚合商户交易生成 CSV，截止每日 07:00。
- FR-002 MUST GET /api/v1/merchants/{id}/statements?date= 返回下载签名 URL。
- FR-003 MUST 差异行携带 diff 标记列（amount_missing / amount_mismatch）。
- FR-004 MUST 生成失败告警并支持按日期重跑（幂等覆盖）。','[]','local-v1','2026-11-20T14:22:11.190111Z');
INSERT INTO "app_chat_vec_chunks" VALUES(90,'archive',6,'[商户收单对账单下载] spec 定稿 v1','### 关键实体与数据
- 商户交易聚合（payments × merchants）。
- 对账文件落对象存储，签名 URL 有效期 15 分钟。','[]','local-v1','2026-11-20T14:22:11.190165Z');
INSERT INTO "app_chat_vec_chunks" VALUES(91,'archive',6,'[商户收单对账单下载] spec 定稿 v1','## 4. 验收标准
- SC-101 07:00 前文件可下载；差异行 100% 打标。
- SC-102 同日期重拉内容一致。
- SC-103 空交易日仍有表头文件。','[]','local-v1','2026-11-20T14:22:11.190204Z');
INSERT INTO "app_chat_vec_chunks" VALUES(92,'archive',6,'[商户收单对账单下载] spec 定稿 v1','## 5. 假设与依赖
- 差异判定依赖 core-banking「对账差异标记与流水核对」的核对结论回流。','[]','local-v1','2026-11-20T14:22:11.190241Z');
INSERT INTO "app_chat_vec_chunks" VALUES(93,'archive',7,'[商户收单对账单下载] spec 定稿 v1','# 系统需求规格：对账差异标记与流水核对（core-banking）
**所属功能**：商户收单对账单下载
**微服务**：core-banking
**文档状态**：定稿（v1）','[]','local-v1','2026-11-20T14:22:11.190677Z');
INSERT INTO "app_chat_vec_chunks" VALUES(94,'archive',7,'[商户收单对账单下载] spec 定稿 v1','## 1. 背景与目标
渠道订单与账务流水逐笔核对：channel_orders × ledger_entries 对账，差异行落
reconcile_diffs（amount_missing / amount_mismatch）并生成补单单据，结论回流 payment
写入对账文件差异列。','[]','local-v1','2026-11-20T14:22:11.190752Z');
INSERT INTO "app_chat_vec_chunks" VALUES(95,'archive',7,'[商户收单对账单下载] spec 定稿 v1','## 2. 用户场景
- US-1 作为账务运营，我希望差异自动分类（缺账/金额不符）并生成补单草稿，我只做确认。
- US-2 作为商户客服，处理投诉时我能按日期查到差异明细与补单状态。','[]','local-v1','2026-11-20T14:22:11.190793Z');
INSERT INTO "app_chat_vec_chunks" VALUES(96,'archive',7,'[商户收单对账单下载] spec 定稿 v1','### 边界场景
- EC-1 跨日到账的渠道订单：归属按渠道完成日核对，T+1 夜批覆盖 T+2 上午补核。
- EC-2 差一分钱的金额不符：按最小记账单位比较，不做容差抹零。','[]','local-v1','2026-11-20T14:22:11.190834Z');
INSERT INTO "app_chat_vec_chunks" VALUES(97,'archive',7,'[商户收单对账单下载] spec 定稿 v1','## 3. 功能需求
- FR-001 MUST 渠道订单 × ledger_entries 逐笔核对，输出差异分类。
- FR-002 MUST 差异落 reconcile_diffs 并生成补单草据（待人工确认）。
- FR-003 MUST 差异结论回流 payment（差异列数据源）。
- FR-004 SHOULD 单日百万笔内 03:00 前完成核对。','[]','local-v1','2026-11-20T14:22:11.190878Z');
INSERT INTO "app_chat_vec_chunks" VALUES(98,'archive',7,'[商户收单对账单下载] spec 定稿 v1','### 关键实体与数据
- reconcile_diffs（diff_type、金额、两侧单号、补单状态）。
- 补单单据：草据 → 确认 → 入账，确认后写 ledger_entries 反向/正向分录。','[]','local-v1','2026-11-20T14:22:11.190919Z');
INSERT INTO "app_chat_vec_chunks" VALUES(99,'archive',7,'[商户收单对账单下载] spec 定稿 v1','## 4. 验收标准
- SC-101 差一分钱的金额不符 100% 打标 amount_mismatch。
- SC-102 缺账行生成补单草据并可确认入账。
- SC-103 差异明细按日期可查。','[]','local-v1','2026-11-20T14:22:11.190956Z');
INSERT INTO "app_chat_vec_chunks" VALUES(100,'archive',7,'[商户收单对账单下载] spec 定稿 v1','## 5. 假设与依赖
- 依赖 payment 提供渠道订单完成数据；补单入账走既有分录通道。','[]','local-v1','2026-11-20T14:22:11.19099Z');
INSERT INTO "app_chat_vec_chunks" VALUES(101,'archive',8,'[商户收单对账单下载] 发布 v1.3.0','Feature: 商户收单对账单下载 发布 v1.3.0。T+1 对账文件 + 差异自动标记。

停用对账文件定时任务；门户下载入口下线。

## 用例执行
- 通过 2
- 失败 0
','[]','local-v1','2026-11-20T14:22:11.191238Z');
INSERT INTO "app_chat_vec_chunks" VALUES(102,'feature',5,'Feature: 借据逾期提醒通知','借据逾期提醒通知
# 借据逾期提醒通知（PRD）

## 背景
逾期借据目前仅 T+3 催收短信，客户体验差、M1 期流失高。

## 功能要求
1. M1/M3 分级提醒：M1 短信 + App 推送，M3 增加欠费明细与还款入口
2. 提醒渠道偏好：客户可设置短信/推送/免打扰

## 验收标准
- M1 提醒当日 10:00 前送达
- 免打扰客户不发送但留站内信','[]','local-v1','2026-11-20T14:22:11.191518Z');
INSERT INTO "app_chat_vec_chunks" VALUES(103,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','# 系统需求规格：逾期分级提醒引擎（loan）
**所属功能**：借据逾期提醒通知
**微服务**：loan
**文档状态**：定稿（v1）','[]','local-v1','2026-11-20T14:22:11.195881Z');
INSERT INTO "app_chat_vec_chunks" VALUES(104,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','## 1. 背景与目标
逾期借据从 T+3 统一短信升级为 M1/M3 分级提醒：日批扫描 overdue 借据，按等级组装
提醒指令（M1 短信+推送、M3 加欠费明细与还款入口），M1 当日 10:00 前送达。','[]','local-v1','2026-11-20T14:22:11.195959Z');
INSERT INTO "app_chat_vec_chunks" VALUES(105,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','## 2. 用户场景
- US-1 作为逾期客户，我在 M1 期收到温和提醒（短信+推送），M3 期收到含欠费明细与还款入口的提醒。
- US-2 作为催收运营，我希望提醒指令产出可回溯（谁在何时被什么渠道触达）。','[]','local-v1','2026-11-20T14:22:11.196008Z');
INSERT INTO "app_chat_vec_chunks" VALUES(106,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','### 边界场景
- EC-1 同一借据同日只发一轮提醒，多借据合并为一条汇总。
- EC-2 借据当日结清：当日批扫描排除，不产生提醒。','[]','local-v1','2026-11-20T14:22:11.196043Z');
INSERT INTO "app_chat_vec_chunks" VALUES(107,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','## 3. 功能需求
- FR-001 MUST 日批扫描 overdue 借据并按 M1/M3 组装分级提醒指令。
- FR-002 MUST M1 提醒当日 10:00 前产出指令；M3 附欠费明细与还款链接。
- FR-003 MUST 提醒产出落 remind_logs（借据、等级、渠道组合、指令号）。
- FR-004 MUST 扫描游标可重跑（overdue_batches 语义）。','[]','local-v1','2026-11-20T14:22:11.196086Z');
INSERT INTO "app_chat_vec_chunks" VALUES(108,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','### 关键实体与数据
- loans/repayments：逾期等级判定来源（M1/M3 口径沿 overdue_level 枚举）。
- loan:overdue:{due_date}：扫描集合缓存；remind_logs 留痕。','[]','local-v1','2026-11-20T14:22:11.196126Z');
INSERT INTO "app_chat_vec_chunks" VALUES(109,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','## 4. 验收标准
- SC-101 M1 双渠道指令 10:00 前产出；M3 含明细与链接。
- SC-102 免打扰客户不产短信指令（由 reward 侧偏好过滤）。
- SC-103 同日多借据合并一条汇总提醒。','[]','local-v1','2026-11-20T14:22:11.196162Z');
INSERT INTO "app_chat_vec_chunks" VALUES(110,'archive',9,'[借据逾期提醒通知] spec 定稿 v1','## 5. 假设与依赖
- 依赖 reward「提醒渠道分发」执行指令与偏好过滤。','[]','local-v1','2026-11-20T14:22:11.196198Z');
INSERT INTO "app_chat_vec_chunks" VALUES(111,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','# 系统需求规格：提醒渠道分发（reward）
**所属功能**：借据逾期提醒通知
**微服务**：reward
**文档状态**：定稿（v1）','[]','local-v1','2026-11-20T14:22:11.196493Z');
INSERT INTO "app_chat_vec_chunks" VALUES(112,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','## 1. 背景与目标
reward 承接提醒指令的渠道分发：解析客户渠道偏好（短信/推送/站内信/免打扰），
按偏好组合多渠道发送并回收送达回执；免打扰客户降级站内信。','[]','local-v1','2026-11-20T14:22:11.196572Z');
INSERT INTO "app_chat_vec_chunks" VALUES(113,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','## 2. 用户场景
- US-1 作为客户，我设置的渠道偏好被尊重——免打扰时不被短信打扰，但站内信可见。
- US-2 作为运营，我希望送达回执可统计，识别渠道失败率。','[]','local-v1','2026-11-20T14:22:11.196656Z');
INSERT INTO "app_chat_vec_chunks" VALUES(114,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','### 边界场景
- EC-1 渠道发送失败：同渠道重试 2 次后降级站内信并告警。
- EC-2 偏好为空：按渠道默认组合（M1 短信+推送）发送。','[]','local-v1','2026-11-20T14:22:11.196696Z');
INSERT INTO "app_chat_vec_chunks" VALUES(115,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','## 3. 功能需求
- FR-001 MUST 消费提醒指令并按 channel_prefs 解析渠道组合。
- FR-002 MUST 免打扰客户仅发站内信。
- FR-003 MUST 多渠道适配器（短信/推送/站内信）统一送达回执落库。
- FR-004 SHOULD 单指令分发 P99 < 3s。','[]','local-v1','2026-11-20T14:22:11.196894Z');
INSERT INTO "app_chat_vec_chunks" VALUES(116,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','### 关键实体与数据
- channel_prefs（customer_id × channel × enabled）。
- 送达回执表（指令号、渠道、状态、时间）。','[]','local-v1','2026-11-20T14:22:11.197008Z');
INSERT INTO "app_chat_vec_chunks" VALUES(117,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','## 4. 验收标准
- SC-101 M1 双渠道送达；免打扰仅站内信。
- SC-102 渠道失败重试 2 次后降级且告警。
- SC-103 送达回执可按日统计失败率。','[]','local-v1','2026-11-20T14:22:11.19707Z');
INSERT INTO "app_chat_vec_chunks" VALUES(118,'archive',10,'[借据逾期提醒通知] spec 定稿 v1','## 5. 假设与依赖
- 依赖 loan「逾期分级提醒引擎」产出指令；渠道网关由既有三方通道承接。','[]','local-v1','2026-11-20T14:22:11.197167Z');
INSERT INTO "app_chat_vec_chunks" VALUES(119,'archive',11,'[借据逾期提醒通知] 发布 v2.0.0','Feature: 借据逾期提醒通知 发布 v2.0.0。M1/M3 分级提醒、渠道偏好。

关闭分级提醒任务，回退 T+3 统一短信。

## 用例执行
- 通过 3
- 失败 0
','[]','local-v1','2026-11-20T14:22:11.197744Z');
INSERT INTO "app_chat_vec_chunks" VALUES(120,'feature',6,'Feature: 理财持仓收益展示','理财持仓收益展示
# 理财持仓收益展示（PRD）

## 背景
客户在持仓页只能看到昨日收益数字，缺少持仓维度拆解。

## 功能要求
1. 持仓收益聚合展示：昨日/本周/本月收益 + 按产品拆解
2. 净值缓存 600s，日终重估后失效（TBD：当日收益是否含在途份额）

## 验收标准
- 持仓页收益与账务日结一致
- 净值更新后 10 分钟内页面刷新','[]','local-v1','2026-11-20T14:22:11.19825Z');
INSERT INTO "app_chat_vec_chunks" VALUES(121,'feature',7,'Feature: 信贷还款计划展期','信贷还款计划展期
# 信贷还款计划展期（PRD）

## 背景
客户临时资金紧张时只能整笔提前还款，缺少展期手段。

## 功能要求
1. 展期规则：最多展期 2 次、每次 3 个月，展期费率按剩余本金计
2. 展期后扣款日调整：顺延至展期后首期，代扣协议同步更新

## 验收标准
- 展期后还款计划重排无遗漏期次
- 展期费试算与实收一致','[]','local-v1','2026-11-20T14:22:11.20215Z');
INSERT INTO "app_chat_vec_chunks" VALUES(122,'feature',8,'Feature: 支付失败原因码治理','支付失败原因码治理
# 支付失败原因码治理（PRD）

## 背景
支付失败原因码各渠道各说各话，客服与商户都看不懂。

## 功能要求
1. 失败码字典统一：渠道码 → 平台标准码 → 用户文案 三级映射
2. 未映射码降级为「其他」并落监控告警

## 验收标准
- 字典覆盖 ≥95% 渠道码
- 商户侧可读文案 100% 输出','[]','local-v1','2026-11-20T14:22:11.207139Z');
INSERT INTO "app_chat_vec_chunks" VALUES(123,'feature',9,'Feature: 贷款结清证明自动开具','贷款结清证明自动开具
# 贷款结清证明自动开具（PRD）

## 背景
结清证明目前人工开具，T+2 送达，客户投诉多。

## 功能要求
1. 结清后自动生成 PDF 证明并电子签
2. 金额大小写必须一致（防篡改校验）

## 验收标准
- 结清后 5 分钟内可下载
- 大小写金额校验通过','[]','local-v1','2026-11-20T14:22:11.209694Z');
INSERT INTO "app_chat_vec_chunks" VALUES(124,'feature',10,'Feature: 积分清零规则透明化','积分清零规则透明化
# 积分清零规则透明化（PRD）

## 背景
积分年底一次性清零，客户感知差、投诉集中。

## 功能要求
1. 清零前 30/7/1 天三档提醒
2. 积分明细页展示获取与过期时间轴

## 验收标准
- 提醒送达率 ≥99%
- 时间轴与账务口径一致','[]','local-v1','2026-11-20T14:22:11.21313Z');
INSERT INTO "app_chat_vec_chunks" VALUES(125,'feature',11,'Feature: 客户风险测评升级','客户风险测评升级
# 客户风险测评升级（PRD）

## 背景
测评问卷 2019 版已过期，监管要求 2026 新版问卷与适当性匹配。

## 功能要求
1. 测评问卷版本化，旧版结果过渡期内有效
2. 适当性校验：产品风险等级 ≤ 客户等级

## 验收标准
- 过渡期内旧结果可交易低风险产品
- 新问卷分数与等级映射正确','[]','local-v1','2026-11-20T14:22:11.215748Z');
INSERT INTO "app_chat_vec_chunks" VALUES(126,'feature',12,'Feature: 信用卡账单分期费率透明化','信用卡账单分期费率透明化
# 信用卡账单分期费率透明化（PRD）

## 背景
分期手续费口径（近似折算 APR）展示缺失，监管要求明示年化利率。

## 功能要求
1. 分期页展示近似折算 APR（IRR 口径）
2. 手续费试算表：期数 × 每期手续费 × 总成本

## 验收标准
- APR 计算与监管口径一致（保留 2 位小数）
- 试算表与账单实收一致','[]','local-v1','2026-11-20T14:22:11.21701Z');
INSERT INTO "app_chat_vec_chunks" VALUES(127,'feature',13,'Feature: 跨境汇款 KYC 强化','跨境汇款 KYC 强化
# 跨境汇款 KYC 强化（PRD）

## 背景
跨境汇款收款方核验依赖人工抽查，反洗钱要求全量核验。

## 功能要求
1. 收款人名单核验：白名单 + 首次收款人强核验
2. 制裁名单筛查：汇款前全量筛查（TBD：名单源与更新频率待合规定）

## 验收标准
- 制裁名单命中拦截率 100%
- 白名单收款人秒级放行','[]','local-v1','2026-11-20T14:22:11.218729Z');
INSERT INTO "app_chat_vec_chunks" VALUES(128,'feature',14,'Feature: 贵金属定投计划','贵金属定投计划
# 贵金属定投计划（PRD）

## 背景
客户希望按周/月定投黄金积存，平滑价格波动。

## 功能要求
1. 定投扣款按计划日自动执行，失败重试 2 次
2. 定投份额与持仓合并展示

## 验收标准
- 扣款失败自动重试且不重复扣款
- 份额 T+1 入持仓','[]','local-v1','2026-11-20T14:22:11.220593Z');
INSERT INTO "app_chat_vec_chunks" VALUES(129,'feature',15,'Feature: 财富产品详情页聚合','财富产品详情页聚合
# 财富产品详情页聚合（PRD）

## 背景
产品要素在产品库、持仓、净值三处分散展示，详情页信息不全。

## 功能要求
1. 详情页聚合产品要素 + 当前净值 + 我的持仓
2. 净值走势图（近 30 天）

## 验收标准
- 三数据源一致
- 走势图加载 <1s','[]','local-v1','2026-11-20T14:22:11.221777Z');
INSERT INTO "app_chat_vec_chunks" VALUES(130,'feature',16,'Feature: 积分兑换商城','积分兑换商城
# 积分兑换商城（PRD）

## 背景
积分只能抵扣账单，兑换品类单一。

## 功能要求
1. 积分 + 现金混合支付兑换商品
2. 兑换库存扣减与超卖防护

## 验收标准
- 库存零超卖
- 混合支付金额计算正确','[]','local-v1','2026-11-20T14:22:11.222217Z');
INSERT INTO "app_chat_vec_chunks" VALUES(131,'api',14,'接口 理财产品列表','HTTP GET /api/v1/wealth/products
在售理财产品分页列表，含风险等级与期限。','[]','local-v1','2026-11-20T14:22:11.226533Z');
INSERT INTO "app_chat_vec_chunks" VALUES(132,'api',15,'接口 持仓查询','HTTP GET /api/v1/wealth/holdings/{customerId}
客户持仓与昨日收益聚合。','[]','local-v1','2026-11-20T14:22:11.226996Z');
INSERT INTO "app_chat_vec_chunks" VALUES(133,'api',16,'接口 申赎下单','HTTP POST /api/v1/wealth/orders
申购/赎回下单，T+1 确认。','[]','local-v1','2026-11-20T14:22:11.227504Z');
INSERT INTO "app_chat_vec_chunks" VALUES(134,'api',17,'接口 最新净值','HTTP GET /api/v1/wealth/nav/{productId}
产品最新单位净值与累计净值。','[]','local-v1','2026-11-20T14:22:11.227904Z');
INSERT INTO "app_chat_vec_chunks" VALUES(135,'api',18,'接口 还款计划查询','HTTP GET /api/v1/loans/{id}/repayment-schedule
借据还款计划（期次/应还/剩余）。','[]','local-v1','2026-11-20T14:22:11.228264Z');
INSERT INTO "app_chat_vec_chunks" VALUES(136,'api',19,'接口 提前还款','HTTP POST /api/v1/loans/{id}/repay
提前还款试算与提交。','[]','local-v1','2026-11-20T14:22:11.228643Z');
INSERT INTO "app_chat_vec_chunks" VALUES(137,'api',20,'接口 结清证明开具','HTTP GET /api/v1/loans/{id}/settlement-certificate
结清后自动开具 PDF 证明（电子签）。','[]','local-v1','2026-11-20T14:22:11.228974Z');
INSERT INTO "app_chat_vec_chunks" VALUES(138,'api',21,'接口 行内转账','HTTP POST /api/v1/transfers
行内转账发起，限额校验前置。','[]','local-v1','2026-11-20T14:22:11.229589Z');
INSERT INTO "app_chat_vec_chunks" VALUES(139,'api',22,'接口 支付单状态查询','HTTP GET /api/v1/payments/{id}
支付单状态与失败原因码。','[]','local-v1','2026-11-20T14:22:11.230012Z');
INSERT INTO "app_chat_vec_chunks" VALUES(140,'api',23,'接口 商户对账单下载','HTTP GET /api/v1/merchants/{id}/statements
T+1 商户对账单文件下载。','[]','local-v1','2026-11-20T14:22:11.23049Z');
INSERT INTO "app_chat_vec_chunks" VALUES(141,'api',24,'接口 风险测评提交','HTTP PUT /api/v1/customers/{id}/risk-assessment
测评问卷提交，问卷版本化。','[]','local-v1','2026-11-20T14:22:11.231833Z');
INSERT INTO "app_chat_vec_chunks" VALUES(142,'api',25,'接口 客户限额查询','HTTP GET /api/v1/customers/{id}/limits
客户等级 × 限额类型查询。','[]','local-v1','2026-11-20T14:22:11.232573Z');
INSERT INTO "app_chat_vec_chunks" VALUES(143,'api',26,'接口 风控事件上报','HTTP POST /api/v1/risk/events
业务侧风控事件上报（异步评审）。','[]','local-v1','2026-11-20T14:22:11.233043Z');
INSERT INTO "app_chat_vec_chunks" VALUES(144,'api',27,'接口 规则列表','HTTP GET /api/v1/risk/rules
风控规则分页列表（启用态过滤）。','[]','local-v1','2026-11-20T14:22:11.233501Z');
INSERT INTO "app_chat_vec_chunks" VALUES(145,'api',28,'接口 账户流水查询','HTTP GET /api/v1/accounts/{id}/statements
月度账户流水分页（借贷方向）。','[]','local-v1','2026-11-20T14:22:11.23394Z');
INSERT INTO "app_chat_vec_chunks" VALUES(146,'api',29,'接口 积分余额查询','HTTP GET /api/v1/rewards/points/{customerId}
积分余额与最近过期批次。','[]','local-v1','2026-11-20T14:22:11.234343Z');
INSERT INTO "app_chat_vec_chunks" VALUES(147,'redis_key',6,'Redis key wealth:nav:{product_id}','key=wealth:nav:{product_id} ttl=600s value=string 序列化=json 场景=净值缓存，日终重估后失效','[]','local-v1','2026-11-20T14:22:11.234528Z');
INSERT INTO "app_chat_vec_chunks" VALUES(148,'redis_key',7,'Redis key pay:daily_used:{customer_id}','key=pay:daily_used:{customer_id} ttl=86400s value=string 序列化=json 场景=日累计限额计数（自然日滚动）','[]','local-v1','2026-11-20T14:22:11.234696Z');
INSERT INTO "app_chat_vec_chunks" VALUES(149,'redis_key',8,'Redis key loan:overdue:{due_date}','key=loan:overdue:{due_date} ttl=-1 value=set 序列化=json 场景=逾期借据集合，日批扫描','[]','local-v1','2026-11-20T14:22:11.23487Z');
INSERT INTO "app_chat_vec_chunks" VALUES(150,'redis_key',9,'Redis key cust:risk_assess:{customer_id}','key=cust:risk_assess:{customer_id} ttl=720h value=string 序列化=json 场景=风险测评结果（问卷版本号随值）','[]','local-v1','2026-11-20T14:22:11.235025Z');
INSERT INTO "app_chat_vec_chunks" VALUES(151,'redis_key',10,'Redis key reward:points:{customer_id}','key=reward:points:{customer_id} ttl=3600s value=string 序列化=json 场景=积分余额读缓存','[]','local-v1','2026-11-20T14:22:11.235187Z');
CREATE TABLE `app_design_enums` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`project_id` integer,`name` text,`code` text,`description` text,`values_json` text,`status` text,`source` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_design_enums" VALUES(1,1,1,'账户状态','account_status','活期账户生命周期','{"ACTIVE": 1, "FROZEN": 2, "CLOSED": 3}','confirmed','ai','2026-11-20T14:22:11.165199Z','2026-11-20T14:22:11.165199Z');
INSERT INTO "app_design_enums" VALUES(2,1,1,'币种','currency','ISO 4217 数字代码，PRD 要求 CNY/USD/HKD 起步可扩展','{"CNY": 156, "USD": 840, "HKD": 344}','confirmed','ai','2026-11-20T14:22:11.165259Z','2026-11-20T14:22:11.165259Z');
INSERT INTO "app_design_enums" VALUES(3,3,1,'支付状态','payment_status','saga 前向 + 补偿的状态机','{"CREATED": 1, "AUTHORIZED": 2, "CAPTURED": 3, "FAILED": 4, "REVERSED": 5}','confirmed','ai','2026-11-20T14:22:11.165309Z','2026-11-20T14:22:11.165309Z');
INSERT INTO "app_design_enums" VALUES(4,2,1,'KYC 状态','kyc_status','材料提交后的核验流转','{"PENDING": 0, "APPROVED": 1, "REJECTED": 2}','confirmed','ai','2026-11-20T14:22:11.165353Z','2026-11-20T14:22:11.165353Z');
INSERT INTO "app_design_enums" VALUES(5,5,1,'风控决策','risk_decision','授权引擎三态结论','{"APPROVE": 1, "REVIEW": 2, "REJECT": 3}','confirmed','ai','2026-11-20T14:22:11.165394Z','2026-11-20T14:22:11.165394Z');
INSERT INTO "app_design_enums" VALUES(6,6,1,'借据状态','loan_status','放款到结清的状态机（草稿：逾期细分子状态待定）','{"DISBURSING": 1, "ACTIVE": 2, "OVERDUE": 3, "SETTLED": 4, "WRITTEN_OFF": 5}','draft','ai','2026-11-20T14:22:11.16549Z','2026-11-20T14:22:11.16549Z');
INSERT INTO "app_design_enums" VALUES(7,7,1,'净值披露频率','nav_frequency','产品净值披露节奏','{"DAILY":1,"WEEKLY":2}','confirmed','ai','2026-11-20T14:22:11.235268Z','2026-11-20T14:22:11.235268Z');
INSERT INTO "app_design_enums" VALUES(8,3,1,'转账渠道','transfer_channel','行内转账发起渠道','{"MOBILE":1,"COUNTER":2,"OPEN_API":3}','confirmed','ai','2026-11-20T14:22:11.235332Z','2026-11-20T14:22:11.235332Z');
INSERT INTO "app_design_enums" VALUES(9,6,1,'逾期等级','overdue_level','催收分级口径（M3 以上委外催收口径待定）','{"M1":1,"M2":2,"M3":3,"M4":4,"M5":5,"M6":6}','draft','ai','2026-11-20T14:22:11.235424Z','2026-11-20T14:22:11.235424Z');
CREATE TABLE `app_design_redis_keys` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`feature_id` integer,`key_pattern` text,`ttl` text,`value_struct` text,`serialization` text,`scenario` text,`status` text,`source` text,`created_at` datetime);
INSERT INTO "app_design_redis_keys" VALUES(1,1,0,'core:balance:{account_id}','300s','string','json','余额缓存，支付/查询共用','confirmed','manual','2026-11-20T14:22:11.165966Z');
INSERT INTO "app_design_redis_keys" VALUES(2,1,0,'core:hold:{account_id}','-1','string','json','冻结标记','confirmed','manual','2026-11-20T14:22:11.166187Z');
INSERT INTO "app_design_redis_keys" VALUES(3,3,0,'pay:idemp:{order_no}','24h','string','json','支付幂等键','confirmed','manual','2026-11-20T14:22:11.166354Z');
INSERT INTO "app_design_redis_keys" VALUES(4,5,0,'risk:score:{customer_id}','600s','hash','json','评分缓存','confirmed','manual','2026-11-20T14:22:11.166523Z');
INSERT INTO "app_design_redis_keys" VALUES(5,6,0,'loan:limit:{customer_id}','3600s','string','json','贷款额度缓存','confirmed','manual','2026-11-20T14:22:11.166685Z');
INSERT INTO "app_design_redis_keys" VALUES(6,7,0,'wealth:nav:{product_id}','600s','string','json','净值缓存，日终重估后失效','confirmed','manual','2026-11-20T14:22:11.234434Z');
INSERT INTO "app_design_redis_keys" VALUES(7,3,0,'pay:daily_used:{customer_id}','86400s','string','json','日累计限额计数（自然日滚动）','confirmed','manual','2026-11-20T14:22:11.234609Z');
INSERT INTO "app_design_redis_keys" VALUES(8,6,0,'loan:overdue:{due_date}','-1','set','json','逾期借据集合，日批扫描','confirmed','manual','2026-11-20T14:22:11.234788Z');
INSERT INTO "app_design_redis_keys" VALUES(9,2,0,'cust:risk_assess:{customer_id}','720h','string','json','风险测评结果（问卷版本号随值）','confirmed','manual','2026-11-20T14:22:11.23495Z');
INSERT INTO "app_design_redis_keys" VALUES(10,4,0,'reward:points:{customer_id}','3600s','string','json','积分余额读缓存','confirmed','manual','2026-11-20T14:22:11.235105Z');
CREATE TABLE `app_design_tables` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`database_id` integer,`name` text,`description` text,`tables_json` text,`status` text,`source` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_design_tables" VALUES(1,1,1,'core_db','核心账务库：账户/分录/冻结','{"accounts": {"columns": ["id", "customer_id", "currency", "balance"], "primary_key": "id", "note": "余额快照，可用额需减 holds"}, "ledger_entries": {"columns": ["id", "account_id", "amount", "direction", "created_at"], "primary_key": "id", "note": "复式记账，冲正写反向分录"}, "holds": {"columns": ["id", "account_id", "amount", "status"], "primary_key": "id", "note": "placed → captured/released"}}','confirmed','ai','2026-11-20T14:22:11.165533Z','2026-11-20T14:22:11.165533Z');
INSERT INTO "app_design_tables" VALUES(2,2,2,'cust_db','客户中心库：主档与账户关系','{"customers": {"columns": ["id", "name", "id_card", "kyc_status"], "primary_key": "id"}, "account_relations": {"columns": ["customer_id", "account_id"], "primary_key": "customer_id,account_id"}}','confirmed','ai','2026-11-20T14:22:11.165581Z','2026-11-20T14:22:11.165581Z');
INSERT INTO "app_design_tables" VALUES(3,3,3,'pay_db','支付库：支付单/商户/saga','{"payments": {"columns": ["id", "from_account", "to_account", "amount", "status", "idem_key"], "primary_key": "id", "unique": ["idem_key"], "note": "幂等键防重"}, "merchants": {"columns": ["id", "name", "mcc"], "primary_key": "id"}, "saga_states": {"columns": ["payment_id", "step", "state"], "primary_key": "payment_id,step", "note": "durable 工作流游标"}}','confirmed','ai','2026-11-20T14:22:11.165621Z','2026-11-20T14:22:11.165621Z');
INSERT INTO "app_design_tables" VALUES(4,5,4,'risk_db','风控库：规则/黑名单/授权','{"risk_rules": {"columns": ["id", "name", "expr", "enabled"], "primary_key": "id"}, "blacklist": {"columns": ["id_card", "level"], "primary_key": "id_card"}, "authorizations": {"columns": ["id", "payment_id", "decision"], "primary_key": "id"}}','confirmed','ai','2026-11-20T14:22:11.165677Z','2026-11-20T14:22:11.165677Z');
INSERT INTO "app_design_tables" VALUES(5,6,5,'loan_db','信贷库：借据/还款（草稿：逾期表拆分待评审）（迭代 2 扩展：见新增表）','{"loans":{"columns":["id","customer_id","principal","status"],"primary_key":"id"},"overdue_batches":{"columns":["batch_date","scanned_until","status"],"note":"日批扫描游标","primary_key":"batch_date"},"repayments":{"columns":["id","loan_id","amount","due_date"],"primary_key":"id"},"settlement_certificates":{"columns":["id","loan_id","pdf_url","signed_at"],"note":"电子签结清证明","primary_key":"id"}}','draft','ai','2026-11-20T14:22:11.165793Z','2026-11-20T22:22:11.235545+08:00');
INSERT INTO "app_design_tables" VALUES(6,4,6,'reward_db','权益库：积分账户','{"points_accounts": {"columns": ["customer_id", "balance"], "primary_key": "customer_id", "note": "事件驱动累加"}}','draft','ai','2026-11-20T14:22:11.165866Z','2026-11-20T14:22:11.165866Z');
INSERT INTO "app_design_tables" VALUES(7,7,7,'wealth_db','财富库：持仓（迭代 2 扩展：见新增表）','{"holdings":{"columns":["id","customer_id","product_id","units"],"note":"净值日终重估","primary_key":"id"},"nav_history":{"columns":["product_id","nav_date","nav","cumulative_nav"],"primary_key":"product_id,nav_date"},"orders":{"columns":["id","customer_id","product_id","direction","status","amount"],"note":"申赎订单状态机（TBD 分红再投子状态）","primary_key":"id"}}','confirmed','ai','2026-11-20T14:22:11.165912Z','2026-11-20T22:22:11.235613+08:00');
CREATE TABLE app_flow_acceptance_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL);
INSERT INTO "app_flow_acceptance_reports" VALUES(1,2,'# 验收报告：系统需求 × 用例矩阵

## 微服务 payment
### 转账限额校验
2/2 通过
## 微服务 risk
### 超限人工审核
1/1 通过
## 微服务 customer
### 限额参数配置
1/2（等级缺失回退待执行）

未覆盖系统需求数：0','2026-11-20T14:22:11.175131Z');
CREATE TABLE app_flow_artifacts (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  key TEXT NOT NULL,
		  content TEXT NOT NULL,
		  updated_at TEXT NOT NULL,
		  UNIQUE(feature_id, key));
CREATE TABLE `app_flow_comments` (`id` integer PRIMARY KEY AUTOINCREMENT,`entity_type` text,`entity_id` integer,`author_id` integer,`author` text,`body` text,`attachments` text,`edited` numeric,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_flow_comments" VALUES(1,'feature',2,2,'林晓岚','验收口径再确认一下：绿色通道只上浮单笔限额，日累计口径不变，我把这条补进了 PRD 备注。','[]',0,'2026-11-20T14:22:11.179275Z','2026-11-20T14:22:11.179275Z');
INSERT INTO "app_flow_comments" VALUES(2,'feature',2,4,'吴倩文','等级缺失回退默认限额的用例还差一个免打扰客户的通知断言，明天补跑。','[]',0,'2026-11-20T14:22:11.179357Z','2026-11-20T14:22:11.179357Z');
INSERT INTO "app_flow_comments" VALUES(3,'spec',1,6,'沈立群','v2 修订稿的 TTL 抖动方案同意，但批量接口要补一个整批失败回滚的边界场景（EC-5）。','[]',0,'2026-11-20T14:22:11.179421Z','2026-11-20T14:22:11.179421Z');
INSERT INTO "app_flow_comments" VALUES(4,'plan',2,3,'周明远','Phase 2 的审核回调联调需要 risk 侧提前两天提测，已同步给对应同学。','[]',0,'2026-11-20T14:22:11.179484Z','2026-11-20T14:22:11.179484Z');
CREATE TABLE app_flow_exploration_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL);
INSERT INTO "app_flow_exploration_reports" VALUES(1,2,'# 探索报告：行内转账限额管理

- payment：transfers 表已有 amount/status；无限额表，需新增。
- risk：review_orders 缺事件消费入口；authorizations 可复用。
- customer：kyc_level 已有；限额配置需快照表支持次日生效。
- 接口变更：payment +1（校验切面内部）、customer +2。','2026-11-20T14:22:11.173086Z');
INSERT INTO "app_flow_exploration_reports" VALUES(2,3,'# 探索报告：大额支付人工复核

- payment：支付前置人工复核拦截 相关模块已定位，改动面收敛。
- risk：复核工单流转与回调 相关模块已定位，改动面收敛。
','2026-11-20T14:22:11.180932Z');
INSERT INTO "app_flow_exploration_reports" VALUES(3,4,'# 探索报告：商户收单对账单下载

- payment：对账文件生成任务 相关模块已定位，改动面收敛。
- core-banking：对账差异标记与流水核对 相关模块已定位，改动面收敛。
','2026-11-20T14:22:11.186837Z');
INSERT INTO "app_flow_exploration_reports" VALUES(4,5,'# 探索报告：借据逾期提醒通知

- loan：逾期分级提醒引擎 相关模块已定位，改动面收敛。
- reward：提醒渠道分发 相关模块已定位，改动面收敛。
','2026-11-20T14:22:11.192421Z');
INSERT INTO "app_flow_exploration_reports" VALUES(5,6,'# 探索报告：理财持仓收益展示

- wealth：持仓收益聚合接口 相关模块已定位，改动面收敛。
- wealth：净值缓存失效 相关模块已定位，改动面收敛。
','2026-11-20T14:22:11.19993Z');
INSERT INTO "app_flow_exploration_reports" VALUES(6,7,'# 探索报告：信贷还款计划展期

- loan：展期规则引擎 相关模块已定位，改动面收敛。
- payment：展期扣款日调整 相关模块已定位，改动面收敛。
','2026-11-20T14:22:11.203383Z');
INSERT INTO "app_flow_exploration_reports" VALUES(7,8,'# 探索报告：支付失败原因码治理

','2026-11-20T14:22:11.20759Z');
INSERT INTO "app_flow_exploration_reports" VALUES(8,9,'# 探索报告：贷款结清证明自动开具

','2026-11-20T14:22:11.210058Z');
INSERT INTO "app_flow_exploration_reports" VALUES(9,10,'# 探索报告：积分清零规则透明化

','2026-11-20T14:22:11.213477Z');
INSERT INTO "app_flow_exploration_reports" VALUES(10,12,'# 探索报告：信用卡账单分期费率透明化

','2026-11-20T14:22:11.217298Z');
INSERT INTO "app_flow_exploration_reports" VALUES(11,13,'# 探索报告：跨境汇款 KYC 强化

- customer：收款人名单核验 相关模块已定位，改动面收敛。
- risk：制裁名单筛查接入 相关模块已定位，改动面收敛。
','2026-11-20T14:22:11.219495Z');
CREATE TABLE `app_flow_feature_repos` (`feature_id` integer,`repo_id` integer,PRIMARY KEY (`feature_id`,`repo_id`));
INSERT INTO "app_flow_feature_repos" VALUES(2,3);
INSERT INTO "app_flow_feature_repos" VALUES(2,5);
INSERT INTO "app_flow_feature_repos" VALUES(2,2);
INSERT INTO "app_flow_feature_repos" VALUES(3,3);
INSERT INTO "app_flow_feature_repos" VALUES(3,5);
INSERT INTO "app_flow_feature_repos" VALUES(4,3);
INSERT INTO "app_flow_feature_repos" VALUES(4,1);
INSERT INTO "app_flow_feature_repos" VALUES(5,6);
INSERT INTO "app_flow_feature_repos" VALUES(5,4);
INSERT INTO "app_flow_feature_repos" VALUES(6,7);
INSERT INTO "app_flow_feature_repos" VALUES(7,6);
INSERT INTO "app_flow_feature_repos" VALUES(7,3);
INSERT INTO "app_flow_feature_repos" VALUES(8,3);
INSERT INTO "app_flow_feature_repos" VALUES(9,6);
INSERT INTO "app_flow_feature_repos" VALUES(10,4);
INSERT INTO "app_flow_feature_repos" VALUES(11,2);
INSERT INTO "app_flow_feature_repos" VALUES(12,1);
INSERT INTO "app_flow_feature_repos" VALUES(13,2);
INSERT INTO "app_flow_feature_repos" VALUES(13,5);
INSERT INTO "app_flow_feature_repos" VALUES(14,7);
INSERT INTO "app_flow_feature_repos" VALUES(15,7);
INSERT INTO "app_flow_feature_repos" VALUES(15,2);
INSERT INTO "app_flow_feature_repos" VALUES(16,4);
CREATE TABLE `app_flow_features` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`project_id` integer,`title` text,`description` text,`state` text DEFAULT "draft",`iteration_id` integer,`created_by` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_flow_features" VALUES(1,'F0001',1,'对公账户余额查询','# 对公账户余额查询（PRD 示例）

## 背景
对公客户需要在网银与柜面查询实时余额。当前余额来自 core-banking，缓存命中率低。

## 功能要求
1. 提供按账户 ID 查询余额的 HTTP 接口，P99 < 200ms
2. 余额缓存 300s，支付成功必须即时失效（支付走 payment 的 saga，最终扣账在 core-banking）（TBD：是否采用 binlog 推送或双删，待架构评审）
3. 多币种支持：CNY/USD/HKD，币种范围可能扩展，暂不确定

## 非功能
- 并发 1000 QPS 不降级
- 审计日志记录每次查询

## 验收标准
- 缓存命中与回源结果一致
- 支付后 1s 内余额刷新','draft',2,'demo','2026-11-20T14:22:11.166839Z','2026-11-20T22:22:11.179533+08:00');
INSERT INTO "app_flow_features" VALUES(2,'F0002',1,'行内转账限额管理','# 行内转账限额管理

## 背景
个人客户行内转账单笔/日累计超限时需风控复核；当前限额校验逻辑散落在各服务，口径不一致。

## 需求
- 转账发起时校验单笔与日累计限额，超限自动转人工审核
- 限额参数按客户等级配置，变更次日生效','released',1,'demo','2026-11-20T14:22:11.172272Z','2026-11-20T14:22:11.178648Z');
INSERT INTO "app_flow_features" VALUES(3,'F0003',1,'大额支付人工复核','# 大额支付人工复核（PRD）

## 背景
单笔 50 万以上的支付目前直接放行，监管要求大额交易必须留痕复核。

## 功能要求
1. 单笔 ≥50 万的支付创建后进入人工复核工单，复核通过才继续扣账
2. 复核工单 SLA 30 分钟，超时升级值班经理（TBD：升级渠道用电话还是 IM）

## 验收标准
- 超额支付生成工单且支付挂起
- 复核拒绝后支付终止并通知客户','released',1,'林晓岚','2026-10-28T10:00:00Z','2026-11-20T14:22:11.183883Z');
INSERT INTO "app_flow_features" VALUES(4,'F0004',1,'商户收单对账单下载','# 商户收单对账单下载（PRD）

## 背景
商户目前通过邮件接收日对账单，时效差且易丢失。

## 功能要求
1. T+1 生成商户对账文件（CSV），商户门户自助下载
2. 对账差异自动标记：渠道金额与账务金额不一致的行打标并生成补单单据

## 非功能
- 文件生成截止每日 07:00

## 验收标准
- 差异行 100% 打标
- 文件可按日期重拉','released',1,'林晓岚','2026-11-03T10:00:00Z','2026-11-20T14:22:11.189323Z');
INSERT INTO "app_flow_features" VALUES(5,'F0005',1,'借据逾期提醒通知','# 借据逾期提醒通知（PRD）

## 背景
逾期借据目前仅 T+3 催收短信，客户体验差、M1 期流失高。

## 功能要求
1. M1/M3 分级提醒：M1 短信 + App 推送，M3 增加欠费明细与还款入口
2. 提醒渠道偏好：客户可设置短信/推送/免打扰

## 验收标准
- M1 提醒当日 10:00 前送达
- 免打扰客户不发送但留站内信','released',2,'林晓岚','2026-11-16T10:00:00Z','2026-11-20T14:22:11.195407Z');
INSERT INTO "app_flow_features" VALUES(6,'F0006',1,'理财持仓收益展示','# 理财持仓收益展示（PRD）

## 背景
客户在持仓页只能看到昨日收益数字，缺少持仓维度拆解。

## 功能要求
1. 持仓收益聚合展示：昨日/本周/本月收益 + 按产品拆解
2. 净值缓存 600s，日终重估后失效（TBD：当日收益是否含在途份额）

## 验收标准
- 持仓页收益与账务日结一致
- 净值更新后 10 分钟内页面刷新','draft',2,'林晓岚','2026-11-17T10:00:00Z','2026-11-17T10:00:00Z');
INSERT INTO "app_flow_features" VALUES(7,'F0007',1,'信贷还款计划展期','# 信贷还款计划展期（PRD）

## 背景
客户临时资金紧张时只能整笔提前还款，缺少展期手段。

## 功能要求
1. 展期规则：最多展期 2 次、每次 3 个月，展期费率按剩余本金计
2. 展期后扣款日调整：顺延至展期后首期，代扣协议同步更新

## 验收标准
- 展期后还款计划重排无遗漏期次
- 展期费试算与实收一致','planned',2,'林晓岚','2026-11-17T10:00:00Z','2026-11-20T14:22:11.205759Z');
INSERT INTO "app_flow_features" VALUES(8,'F0008',1,'支付失败原因码治理','# 支付失败原因码治理（PRD）

## 背景
支付失败原因码各渠道各说各话，客服与商户都看不懂。

## 功能要求
1. 失败码字典统一：渠道码 → 平台标准码 → 用户文案 三级映射
2. 未映射码降级为「其他」并落监控告警

## 验收标准
- 字典覆盖 ≥95% 渠道码
- 商户侧可读文案 100% 输出','planned',2,'林晓岚','2026-11-16T10:00:00Z','2026-11-20T14:22:11.209406Z');
INSERT INTO "app_flow_features" VALUES(9,'F0009',1,'贷款结清证明自动开具','# 贷款结清证明自动开具（PRD）

## 背景
结清证明目前人工开具，T+2 送达，客户投诉多。

## 功能要求
1. 结清后自动生成 PDF 证明并电子签
2. 金额大小写必须一致（防篡改校验）

## 验收标准
- 结清后 5 分钟内可下载
- 大小写金额校验通过','accepted',2,'林晓岚','2026-11-16T10:00:00Z','2026-11-20T14:22:11.212747Z');
INSERT INTO "app_flow_features" VALUES(10,'F0010',1,'积分清零规则透明化','# 积分清零规则透明化（PRD）

## 背景
积分年底一次性清零，客户感知差、投诉集中。

## 功能要求
1. 清零前 30/7/1 天三档提醒
2. 积分明细页展示获取与过期时间轴

## 验收标准
- 提醒送达率 ≥99%
- 时间轴与账务口径一致','accepted',2,'林晓岚','2026-11-15T10:00:00Z','2026-11-20T14:22:11.215501Z');
INSERT INTO "app_flow_features" VALUES(11,'F0011',1,'客户风险测评升级','# 客户风险测评升级（PRD）

## 背景
测评问卷 2019 版已过期，监管要求 2026 新版问卷与适当性匹配。

## 功能要求
1. 测评问卷版本化，旧版结果过渡期内有效
2. 适当性校验：产品风险等级 ≤ 客户等级

## 验收标准
- 过渡期内旧结果可交易低风险产品
- 新问卷分数与等级映射正确','draft',2,'林晓岚','2026-11-16T10:00:00Z','2026-11-16T10:00:00Z');
INSERT INTO "app_flow_features" VALUES(12,'F0012',1,'信用卡账单分期费率透明化','# 信用卡账单分期费率透明化（PRD）

## 背景
分期手续费口径（近似折算 APR）展示缺失，监管要求明示年化利率。

## 功能要求
1. 分期页展示近似折算 APR（IRR 口径）
2. 手续费试算表：期数 × 每期手续费 × 总成本

## 验收标准
- APR 计算与监管口径一致（保留 2 位小数）
- 试算表与账单实收一致','draft',2,'林晓岚','2026-11-16T10:00:00Z','2026-11-16T10:00:00Z');
INSERT INTO "app_flow_features" VALUES(13,'F0013',1,'跨境汇款 KYC 强化','# 跨境汇款 KYC 强化（PRD）

## 背景
跨境汇款收款方核验依赖人工抽查，反洗钱要求全量核验。

## 功能要求
1. 收款人名单核验：白名单 + 首次收款人强核验
2. 制裁名单筛查：汇款前全量筛查（TBD：名单源与更新频率待合规定）

## 验收标准
- 制裁名单命中拦截率 100%
- 白名单收款人秒级放行','draft',2,'林晓岚','2026-11-15T10:00:00Z','2026-11-15T10:00:00Z');
INSERT INTO "app_flow_features" VALUES(14,'F0014',1,'贵金属定投计划','# 贵金属定投计划（PRD）

## 背景
客户希望按周/月定投黄金积存，平滑价格波动。

## 功能要求
1. 定投扣款按计划日自动执行，失败重试 2 次
2. 定投份额与持仓合并展示

## 验收标准
- 扣款失败自动重试且不重复扣款
- 份额 T+1 入持仓','draft',2,'林晓岚','2026-11-15T10:00:00Z','2026-11-15T10:00:00Z');
INSERT INTO "app_flow_features" VALUES(15,'F0015',1,'财富产品详情页聚合','# 财富产品详情页聚合（PRD）

## 背景
产品要素在产品库、持仓、净值三处分散展示，详情页信息不全。

## 功能要求
1. 详情页聚合产品要素 + 当前净值 + 我的持仓
2. 净值走势图（近 30 天）

## 验收标准
- 三数据源一致
- 走势图加载 <1s','draft',2,'林晓岚','2026-11-18T10:00:00Z','2026-11-18T10:00:00Z');
INSERT INTO "app_flow_features" VALUES(16,'F0016',1,'积分兑换商城','# 积分兑换商城（PRD）

## 背景
积分只能抵扣账单，兑换品类单一。

## 功能要求
1. 积分 + 现金混合支付兑换商品
2. 兑换库存扣减与超卖防护

## 验收标准
- 库存零超卖
- 混合支付金额计算正确','draft',2,'林晓岚','2026-11-18T10:00:00Z','2026-11-18T10:00:00Z');
CREATE TABLE `app_flow_nodes` (`run_id` integer,`node_id` text,`step` integer,`title` text,`status` text DEFAULT "pending",`input_json` text,`output_json` text,`snapshot_version` integer,`gate_role` text,`gate_comment` text,`reject_target` text,`error` text,`assignee_id` integer,`updated_at` datetime,PRIMARY KEY (`run_id`,`node_id`));
INSERT INTO "app_flow_nodes" VALUES(1,'B1',1,'需求分析','waiting_gate','{"count":6,"requirement_ids":[1,2,3,4,5,6]}','{}',2,'product','','','',0,'2026-11-20T14:22:11.170912Z');
INSERT INTO "app_flow_nodes" VALUES(1,'B2',2,'系统解析','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.168226Z');
INSERT INTO "app_flow_nodes" VALUES(1,'B3',3,'代码探查','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.16827Z');
INSERT INTO "app_flow_nodes" VALUES(1,'B4',4,'生成 spec','pending','','',0,'architect','','','',0,'2026-11-20T14:22:11.168309Z');
INSERT INTO "app_flow_nodes" VALUES(1,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.168345Z');
INSERT INTO "app_flow_nodes" VALUES(1,'B6',6,'生成测试用例','pending','','',0,'testing','','','',0,'2026-11-20T14:22:11.168382Z');
INSERT INTO "app_flow_nodes" VALUES(1,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.168431Z');
INSERT INTO "app_flow_nodes" VALUES(1,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.168466Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B1',1,'需求分析','done','','{"requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.176486Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B2',2,'系统解析','done','','{"requirement_count":2}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.176752Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B3',3,'代码探查','done','','{"report_chars":340}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.176949Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[{"system_requirement_id":2,"repo_id":3,"spec_version":2},{"system_requirement_id":3,"repo_id":5,"spec_version":2},{"system_requirement_id":4,"repo_id":2,"spec_version":2}],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.177263Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B5',5,'生成 plan','done','','{"sharded":true,"plans":[{"system_requirement_id":2,"repo_id":3,"plan_version":1},{"system_requirement_id":3,"repo_id":5,"plan_version":1},{"system_requirement_id":4,"repo_id":2,"plan_version":1}],"template":"Plan Default","template_version":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.177485Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B6',6,'生成测试用例','done','','{"case_count":5,"sharded":true,"template":"Testcase Default","template_version":1}',2,'testing','demo 预置：通过','','',0,'2026-11-20T14:22:11.177681Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B7',7,'验收','done','','{"uncovered":0,"system_requirement_count":3}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.177867Z');
INSERT INTO "app_flow_nodes" VALUES(2,'B8',8,'发布文档填写','done','','{"release_version":"v1.1.0","release_id":2}',2,'operations','demo 预置：通过','','',0,'2026-11-20T14:22:11.178046Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B1',1,'需求分析','done','','{"requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.181989Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B2',2,'系统解析','done','','{"requirement_count":2}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.182193Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B3',3,'代码探查','done','','{"report_chars":120}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.18237Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[{"system_requirement_id":5,"repo_id":3,"spec_version":1},{"system_requirement_id":6,"repo_id":5,"spec_version":1}],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.182556Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B5',5,'生成 plan','done','','{"sharded":true,"plans":[{"system_requirement_id":5,"repo_id":3,"plan_version":1},{"system_requirement_id":6,"repo_id":5,"plan_version":1}],"template":"Plan Default","template_version":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.182734Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B6',6,'生成测试用例','done','','{"case_count":3,"sharded":true,"template":"Testcase Default","template_version":1}',2,'testing','demo 预置：通过','','',0,'2026-11-20T14:22:11.182916Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B7',7,'验收','done','','{"uncovered":0,"system_requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.183118Z');
INSERT INTO "app_flow_nodes" VALUES(3,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.181704Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B1',1,'需求分析','done','','{"requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.187773Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B2',2,'系统解析','done','','{"requirement_count":2}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.187978Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B3',3,'代码探查','done','','{"report_chars":120}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.18815Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[{"system_requirement_id":7,"repo_id":3,"spec_version":1},{"system_requirement_id":8,"repo_id":1,"spec_version":1}],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.188323Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B5',5,'生成 plan','done','','{"sharded":true,"plans":[{"system_requirement_id":7,"repo_id":3,"plan_version":1},{"system_requirement_id":8,"repo_id":1,"plan_version":1}],"template":"Plan Default","template_version":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.188497Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B6',6,'生成测试用例','done','','{"case_count":2,"sharded":true,"template":"Testcase Default","template_version":1}',2,'testing','demo 预置：通过','','',0,'2026-11-20T14:22:11.188672Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B7',7,'验收','done','','{"uncovered":0,"system_requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.188848Z');
INSERT INTO "app_flow_nodes" VALUES(4,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.187513Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B1',1,'需求分析','done','','{"requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.193657Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B2',2,'系统解析','done','','{"requirement_count":2}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.193905Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B3',3,'代码探查','done','','{"report_chars":120}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.194139Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[{"system_requirement_id":9,"repo_id":6,"spec_version":1},{"system_requirement_id":10,"repo_id":4,"spec_version":1}],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.194333Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B5',5,'生成 plan','done','','{"sharded":true,"plans":[{"system_requirement_id":9,"repo_id":6,"plan_version":1},{"system_requirement_id":10,"repo_id":4,"plan_version":1}],"template":"Plan Default","template_version":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.194517Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B6',6,'生成测试用例','done','','{"case_count":3,"sharded":true,"template":"Testcase Default","template_version":1}',2,'testing','demo 预置：通过','','',0,'2026-11-20T14:22:11.1947Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B7',7,'验收','done','','{"uncovered":0,"system_requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.1949Z');
INSERT INTO "app_flow_nodes" VALUES(5,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.193393Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B1',1,'需求分析','done','','{"requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.201472Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B2',2,'系统解析','done','','{"requirement_count":2}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.201813Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B3',3,'代码探查','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.200464Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B4',4,'生成 spec','waiting_gate','','{"sharded":true,"specs":[{"system_requirement_id":11,"repo_id":7,"spec_version":1},{"system_requirement_id":12,"repo_id":7,"spec_version":1}],"template":"Spec Default","template_version":1}',1,'architect','','','',6,'2026-11-20T14:22:11.201882Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.200541Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B6',6,'生成测试用例','pending','','',0,'testing','','','',0,'2026-11-20T14:22:11.200599Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.200711Z');
INSERT INTO "app_flow_nodes" VALUES(6,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.200771Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B1',1,'需求分析','done','','{"requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.204266Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B2',2,'系统解析','done','','{"requirement_count":2}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.20473Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B3',3,'代码探查','done','','{"report_chars":120}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.204993Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[{"system_requirement_id":13,"repo_id":6,"spec_version":1},{"system_requirement_id":14,"repo_id":3,"spec_version":1}],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.205477Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.203872Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B6',6,'生成测试用例','pending','','',0,'testing','','','',0,'2026-11-20T14:22:11.203917Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.203952Z');
INSERT INTO "app_flow_nodes" VALUES(7,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.203991Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B1',1,'需求分析','done','','{"requirement_count":1}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.208616Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B2',2,'系统解析','done','','{"requirement_count":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.208789Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B3',3,'代码探查','done','','{"report_chars":120}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.208968Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.209148Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.208267Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B6',6,'生成测试用例','waiting_gate','','{"case_count":3,"sharded":true,"template":"Testcase Default","template_version":1}',1,'testing','','','',4,'2026-11-20T14:22:11.209199Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.208334Z');
INSERT INTO "app_flow_nodes" VALUES(8,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.20837Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B1',1,'需求分析','done','','{"requirement_count":1}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.211206Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B2',2,'系统解析','done','','{"requirement_count":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.211431Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B3',3,'代码探查','done','','{"report_chars":120}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.211625Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.21181Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B5',5,'生成 plan','done','','{"sharded":true,"plans":[],"template":"Plan Default","template_version":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.212057Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B6',6,'生成测试用例','done','','{"case_count":0,"sharded":true,"template":"Testcase Default","template_version":1}',2,'testing','demo 预置：通过','','',0,'2026-11-20T14:22:11.212242Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.210669Z');
INSERT INTO "app_flow_nodes" VALUES(9,'B8',8,'发布文档填写','waiting_gate','','{"release_version":"v2.1.0","release_id":0}',1,'operations','','','',5,'2026-11-20T14:22:11.212311Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B1',1,'需求分析','done','','{"requirement_count":1}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.214258Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B2',2,'系统解析','done','','{"requirement_count":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.214441Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B3',3,'代码探查','done','','{"report_chars":120}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.21461Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B4',4,'生成 spec','done','','{"sharded":true,"specs":[],"template":"Spec Default","template_version":1}',2,'architect','demo 预置：通过','','',0,'2026-11-20T14:22:11.214781Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B5',5,'生成 plan','done','','{"sharded":true,"plans":[],"template":"Plan Default","template_version":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.214947Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B6',6,'生成测试用例','done','','{"case_count":0,"sharded":true,"template":"Testcase Default","template_version":1}',2,'testing','demo 预置：通过','','',0,'2026-11-20T14:22:11.21512Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.213986Z');
INSERT INTO "app_flow_nodes" VALUES(10,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.214019Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B1',1,'需求分析','done','','{"requirement_count":1}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.216796Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B2',2,'系统解析','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.216353Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B3',3,'代码探查','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.216393Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B4',4,'生成 spec','pending','','',0,'architect','','','',0,'2026-11-20T14:22:11.216428Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.216462Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B6',6,'生成测试用例','pending','','',0,'testing','','','',0,'2026-11-20T14:22:11.216497Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.216528Z');
INSERT INTO "app_flow_nodes" VALUES(11,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.216565Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B1',1,'需求分析','done','','{"requirement_count":1}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.218023Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B2',2,'系统解析','done','','{"requirement_count":1}',2,'development','demo 预置：通过','','',0,'2026-11-20T14:22:11.218464Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B3',3,'代码探查','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.217621Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B4',4,'生成 spec','pending','','',0,'architect','','','',0,'2026-11-20T14:22:11.217657Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.217688Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B6',6,'生成测试用例','pending','','',0,'testing','','','',0,'2026-11-20T14:22:11.217722Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.217755Z');
INSERT INTO "app_flow_nodes" VALUES(12,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.217789Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B1',1,'需求分析','done','','{"requirement_count":2}',2,'product','demo 预置：通过','','',0,'2026-11-20T14:22:11.22033Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B2',2,'系统解析','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.219859Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B3',3,'代码探查','running','','{}',1,'development','','','',0,'2026-11-20T14:22:11.220365Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B4',4,'生成 spec','pending','','',0,'architect','','','',0,'2026-11-20T14:22:11.219935Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.21997Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B6',6,'生成测试用例','pending','','',0,'testing','','','',0,'2026-11-20T14:22:11.220004Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.220038Z');
INSERT INTO "app_flow_nodes" VALUES(13,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.220071Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B1',1,'需求分析','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.221155Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B2',2,'系统解析','rejected','','{"requirement_count":1}',1,'development','合规评估未通过：定投类目需先完成合规评审再立项','B1','',0,'2026-11-20T14:22:11.221517Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B3',3,'代码探查','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.22123Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B4',4,'生成 spec','pending','','',0,'architect','','','',0,'2026-11-20T14:22:11.221264Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B5',5,'生成 plan','pending','','',0,'development','','','',0,'2026-11-20T14:22:11.2213Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B6',6,'生成测试用例','pending','','',0,'testing','','','',0,'2026-11-20T14:22:11.221331Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B7',7,'验收','pending','','',0,'product','','','',0,'2026-11-20T14:22:11.221364Z');
INSERT INTO "app_flow_nodes" VALUES(14,'B8',8,'发布文档填写','pending','','',0,'operations','','','',0,'2026-11-20T14:22:11.221397Z');
CREATE TABLE app_flow_plans (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  status TEXT NOT NULL DEFAULT 'reviewing',
		  created_at TEXT NOT NULL);
INSERT INTO "app_flow_plans" VALUES(1,2,2,'# 实施方案：转账限额校验（payment）

**规格基线**：系统需求规格「转账限额校验」v1（定稿）
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 概要

在 POST /api/v1/transfers 链路前置限额校验切面：先落 transfer_limits 配置与
日累计计数，再实现超限转人工事件与审核回调续跑，最后补齐单测与回归。

## 2. 技术上下文

- 语言/框架：Go（gin），演示桩仓库 payment（cmd/payment + internal/{domain,service}）。
- 关键依赖：transfer_limits 表、transfers 聚合、Redis pay:daily_used:{customer_id}。
- 切面形态：独立 middleware，开关 limit_check_enabled 一键降级。

## 3. 任务分解

### Phase 1：数据迁移与种子数据（估 3 点）

- [T-101] P1 transfer_limits 迁移脚本（tier/limit_type/limit_value/effective_date）+ 回滚脚本。
- [T-102] P2 种子数据：普通/金卡/私行 × single/daily 六行；日累计计数初始化任务。

### Phase 2：校验切面 + 超限转人工事件（估 5 点）

- [T-103] P1 限额校验 middleware（single → daily 顺序），超限置 review 并发 transfers.over_limit 事件。
- [T-104] P1 日累计计数读写（Redis INCR + 当日 transfers 聚合对账任务）。
- [T-105] P2 审核回调端点：approve 续跑 saga / reject 终止并通知。

### Phase 3：测试与回归（估 2 点）

- [T-106] P1 单测：限额边界（等额/超 1 分）、跨日清零、等级缺失回退。
- [T-107] P2 回归：转账主链路加切面后 P99 变化 <5ms；全量回归通过。

## 4. 依赖关系

- T-103 依赖 T-101（表结构先行）；T-104 依赖 T-102。
- T-105 依赖 risk 侧工单回调契约（外部联调，提前 2 天提测）。

## 5. 风险与回退

- 切面故障：limit_check_enabled 关闭直连原链路（回退预案）。
- 计数漂移：以 transfers 聚合为准每日对账，差异告警人工核对。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 5 |
| Phase 3 | 2 |
| 合计 | 10 |',1,'final','2026-11-20T14:22:11.173291Z');
INSERT INTO "app_flow_plans" VALUES(2,2,3,'# 实施方案：超限人工审核（risk）

**规格基线**：系统需求规格「超限人工审核」v1（定稿）
**微服务**：risk
**文档状态**：定稿（v1）

## 1. 概要

risk 侧三步走：事件消费与工单落库 → 审批结论回调 → 对账与用例收尾。

## 2. 技术上下文

- 语言/框架：Go（演示桩仓库 risk：cmd/risk + internal/{domain,service}）。
- 关键依赖：transfers.over_limit 事件、review_orders/authorizations 表、payment 内部回调端点。

## 3. 任务分解

### Phase 1：事件消费与工单落库（估 3 点）

- [T-111] P1 over_limit 消费者（幂等：transfer_id+attempt）、工单状态机 open→decided→callback_done。
- [T-112] P2 快照字段冗余落库（tier/限额/累计/差额），审核台免二次查询。

### Phase 2：审批回调（估 3 点）

- [T-113] P1 审核结论端点：approve/reject → 回调 payment resume/terminate。
- [T-114] P2 回调失败补偿（callback_pending + 重试 5 次 + 人工介入告警）。

### Phase 3：对账用例（估 2 点）

- [T-115] P1 消费对账任务（事件数 vs 工单数）。
- [T-116] P2 审核回归用例：重复事件、竞态回调、SLA 排序。

## 4. 依赖关系

- T-113 依赖 payment 内部端点联调（契约先行）。
- T-115 依赖 T-111/T-113 全量上线后取数。

## 5. 风险与回退

- 消费积压：消费者水平扩容；工单落库失败进死信人工重放。
- 回调竞态：以工单状态机为唯一事实源。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| 合计 | 8 |',1,'final','2026-11-20T14:22:11.173507Z');
INSERT INTO "app_flow_plans" VALUES(3,2,4,'# 实施方案：限额参数配置（customer）

**规格基线**：系统需求规格「限额参数配置」v1（定稿）
**微服务**：customer
**文档状态**：定稿（v1）

## 1. 概要

先立快照表与生效日语义，再落配置接口与变更审计，最后补缓存失效与回归。

## 2. 技术上下文

- 语言/框架：Go（演示桩仓库 customer：cmd/customer + internal/{domain,service}）。
- 关键依赖：customers.kyc_level、customer_limits 快照表、审计日志管道。

## 3. 任务分解

### Phase 1：参数表与生效日期语义（估 3 点）

- [T-121] P1 customer_limits 迁移（唯一约束 tier+limit_type+effective_date）与查询「≤当日最大生效日」DAO。
- [T-122] P2 种子数据：三等级 × single/daily 基线配置。

### Phase 2：配置接口 + 变更审计（估 3 点）

- [T-123] P1 GET/PUT /api/v1/customers/{id}/limits（含 fallback 语义与审计）。
- [T-124] P2 同日多次变更合并（仅最后一次进次日快照）。

### Phase 3：缓存失效（估 2 点）

- [T-125] P1 cust:limits:{tier} 读缓存（TTL 60s）+ PUT 后主动删除。
- [T-126] P2 回归：次日生效、fallback、审计三组用例。

## 4. 依赖关系

- T-123 依赖 T-121；T-125 依赖 T-123。
- payment 侧限额校验（其 Phase 2）消费本接口，契约先行。

## 5. 风险与回退

- 快照查询走错生效日：DAO 单测覆盖边界（当日无快照回退最近历史快照）。
- 缓存不一致：PUT 成功后删缓存失败进补偿队列。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| 合计 | 8 |',1,'final','2026-11-20T14:22:11.173711Z');
INSERT INTO "app_flow_plans" VALUES(4,3,5,'# 实施方案：支付前置人工复核拦截（payment）

**规格基线**：系统需求规格「支付前置人工复核拦截（payment）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

三步：拦截切面 + 工单落库 → 复核回调续跑 → SLA 超时升级事件。

## 2. 技术上下文

- Go（gin）middleware 拦截，开关 big_payment_review_enabled 一键直连扣账。
- 依赖 payments 状态机与 review_orders 工单表。

## 3. 任务分解

### Phase 1：拦截切面 + 工单落库（估 3 点）
- [T-201] P1 金额门槛 middleware（≥500,000 落 review）
- [T-202] P2 工单快照字段（金额/渠道/收款方摘要）
### Phase 2：复核回调续跑（估 3 点）
- [T-203] P1 approve 从断点续跑 saga
- [T-204] P1 reject 终止 + 客户通知
### Phase 3：SLA 超时升级事件（估 2 点）
- [T-205] P1 30 分钟未决升级事件（值班经理）
- [T-206] P2 幂等与回归用例

## 4. 依赖关系

T-203 依赖 risk 回调契约；T-205 依赖值班通知通道。

## 5. 风险与回退

切面故障：开关关闭直连扣账；工单数据保留。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：拦截切面 + 工单落库 | 3 |
| Phase 2：复核回调续跑 | 3 |
| Phase 3：SLA 超时升级事件 | 2 |',1,'final','2026-11-20T14:22:11.18062Z');
INSERT INTO "app_flow_plans" VALUES(5,3,6,'# 实施方案：复核工单流转（risk）

**规格基线**：系统需求规格「复核工单流转（risk）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

事件消费与工单落库 → 审批回调 + SLA 升级 → 对账用例。

## 2. 技术上下文

- Go；依赖 review_orders/authorizations 表与 payment 内部回调端点。

## 3. 任务分解

### Phase 1：工单消费与落库（估 2 点）
- [T-211] P1 消费者（幂等 payment_id+attempt）与状态机
### Phase 2：审批回调 + SLA 升级（估 3 点）
- [T-212] P1 approve/reject 回调 payment
- [T-213] P2 30 分钟超时升级（事件 + 置顶）
### Phase 3：对账用例（估 2 点）
- [T-214] P1 事件/工单对账任务
- [T-215] P2 重复事件与回调失败回归

## 4. 依赖关系

T-212 依赖 payment 回调端点联调。

## 5. 风险与回退

消费积压：水平扩容 + 死信重放；回调失败走补偿。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：工单消费与落库 | 2 |
| Phase 2：审批回调 + SLA 升级 | 3 |
| Phase 3：对账用例 | 2 |',1,'final','2026-11-20T14:22:11.18087Z');
INSERT INTO "app_flow_plans" VALUES(6,4,7,'# 实施方案：对账文件生成（payment）

**规格基线**：系统需求规格「对账文件生成（payment）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

日批聚合任务 → 文件落对象存储 + 下载签名 → 重拉与对账用例。

## 2. 技术上下文

- Go 定时任务；对象存储签名 URL；CSV 模板含差异标记列。

## 3. 任务分解

### Phase 1：日批聚合任务（估 3 点）
- [T-221] P1 商户维度聚合与 CSV 渲染（含表头空文件）
- [T-222] P2 差异标记列写入（对接 core 核对结论）
### Phase 2：文件落对象存储 + 下载签名（估 3 点）
- [T-223] P1 上传与 15 分钟签名 URL
- [T-224] P1 门户下载端点 GET /statements?date=
### Phase 3：重拉与对账用例（估 2 点）
- [T-225] P1 按日期重跑（幂等覆盖）+ 失败告警
- [T-226] P2 回归：空日、重拉一致性

## 4. 依赖关系

T-222 依赖 core-banking 差异回流契约。

## 5. 风险与回退

批任务失败：告警 + 手动重跑；文件幂等覆盖。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：日批聚合任务 | 3 |
| Phase 2：文件落对象存储 + 下载签名 | 3 |
| Phase 3：重拉与对账用例 | 2 |',1,'final','2026-11-20T14:22:11.186561Z');
INSERT INTO "app_flow_plans" VALUES(7,4,8,'# 实施方案：对账差异标记与流水核对（core-banking）

**规格基线**：系统需求规格「对账差异标记与流水核对（core-banking）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

核对任务 + 差异表 → 补单生成 → 月度对账回溯。

## 2. 技术上下文

- Go；ledger_entries 复式记账为核对基准；核对窗口 T+1 夜批。

## 3. 任务分解

### Phase 1：核对任务 + 差异表（估 3 点）
- [T-231] P1 逐笔核对与 diff 分类（missing/mismatch）
- [T-232] P2 reconcile_diffs 迁移与按日期查询
### Phase 2：补单生成（估 3 点）
- [T-233] P1 补单草据生成与人工确认入账
- [T-234] P2 回流 payment 差异列
### Phase 3：月度对账回溯（估 2 点）
- [T-235] P2 月度汇总报表与重跑窗口

## 4. 依赖关系

T-234 依赖 payment 文件生成批次；核对先于文件生成完成。

## 5. 风险与回退

核对超时：告警并缩窗重跑；补单确认前不入账。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：核对任务 + 差异表 | 3 |
| Phase 2：补单生成 | 3 |
| Phase 3：月度对账回溯 | 2 |',1,'final','2026-11-20T14:22:11.186787Z');
INSERT INTO "app_flow_plans" VALUES(8,5,9,'# 实施方案：逾期分级提醒引擎（loan）

**规格基线**：系统需求规格「逾期分级提醒引擎（loan）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

日批扫描与分级 → 提醒指令队列 → 扫描游标与重跑。

## 2. 技术上下文

- Go 日批；逾期等级 M1/M3；指令经队列交 reward 分发。

## 3. 任务分解

### Phase 1：日批扫描与分级（估 3 点）
- [T-241] P1 overdue 扫描（集合缓存）与 M1/M3 分级
- [T-242] P2 多借据合并汇总
### Phase 2：提醒指令队列（估 3 点）
- [T-243] P1 分级 payload 组装（M3 含明细+还款链接）
- [T-244] P2 remind_logs 留痕与 10:00 截止控制
### Phase 3：扫描游标与重跑（估 2 点）
- [T-245] P1 游标推进与按日重跑
- [T-246] P2 回归用例

## 4. 依赖关系

T-243 依赖 reward 指令消费契约。

## 5. 风险与回退

扫描失败：游标不推进，次日补扫；指令重复由消费侧幂等。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：日批扫描与分级 | 3 |
| Phase 2：提醒指令队列 | 3 |
| Phase 3：扫描游标与重跑 | 2 |',1,'final','2026-11-20T14:22:11.192139Z');
INSERT INTO "app_flow_plans" VALUES(9,5,10,'# 实施方案：提醒渠道分发（reward）

**规格基线**：系统需求规格「提醒渠道分发（reward）」v1（定稿）
**文档状态**：定稿（v1）

## 1. 概要

偏好解析 → 多渠道适配器 → 送达回执。

## 2. 技术上下文

- Go；channel_prefs 表；短信/推送/站内信三适配器统一接口。

## 3. 任务分解

### Phase 1：偏好解析（估 2 点）
- [T-251] P1 指令消费与 channel_prefs 解析（空偏好默认组合）
### Phase 2：多渠道适配器（估 3 点）
- [T-252] P1 三渠道适配器与免打扰降级
- [T-253] P2 失败重试 2 次后降级站内信
### Phase 3：送达回执（估 2 点）
- [T-254] P1 回执落库与按日统计
- [T-255] P2 回归用例

## 4. 依赖关系

T-251 依赖 loan 指令契约。

## 5. 风险与回退

渠道网关抖动：重试+降级兜底；回执缺失走补偿对账。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1：偏好解析 | 2 |
| Phase 2：多渠道适配器 | 3 |
| Phase 3：送达回执 | 2 |',1,'final','2026-11-20T14:22:11.19237Z');
INSERT INTO "app_flow_plans" VALUES(10,7,13,'# 实施方案：展期规则引擎（loan）

**规格基线**：系统需求规格「展期规则引擎」v1（定稿）
**文档状态**：评审中（v1）

## 1. 概要

规则校验与试算先行，计划重排事务收口，展期台账与对账收尾。

## 2. 技术上下文

- Go；loans/repayments 表；重排走事务 + 借据行锁。
- 展期成功事件经事件总线驱动 payment 扣款日调整。

## 3. 任务分解

### Phase 1：规则校验与试算（估 3 点）

- [T-261] P1 次数/期限/费率校验（RULE_EXCEEDED 拒绝路径）。
- [T-262] P2 展期费试算（2 位精度，与实收一致性用例）。

### Phase 2：计划重排事务（估 4 点）

- [T-263] P1 repayments 重排（期次/金额/到期日）事务 + 行锁串行化。
- [T-264] P2 逾期并存校验（先结清再展期）。

### Phase 3：展期台账与对账（估 2 点）

- [T-265] P1 台账留痕（次数/费率/渠道）。
- [T-266] P2 重排结果对账（期次无遗漏扫描）。

## 4. 依赖关系

- T-263 依赖 T-261；payment 侧扣款日调整消费本侧事件（契约先行）。

## 5. 风险与回退

- 重排半途失败：事务回滚；台账记录失败尝试。
- 超限展期：引擎硬校验 + 台账对账双保险。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 3 |
| Phase 2 | 4 |
| Phase 3 | 2 |
| 合计 | 9 |',1,'final','2026-11-20T14:22:11.203014Z');
INSERT INTO "app_flow_plans" VALUES(11,7,14,'# 实施方案：展期扣款日调整（payment）

**规格基线**：系统需求规格「展期扣款日调整」v1（定稿）
**文档状态**：评审中（v1）

## 1. 概要

事件消费与协议更新先行，渠道同步与失败补偿收口。

## 2. 技术上下文

- Go；deduction_agreements 表；渠道方同步走既有网关。
- 事件幂等键 loan_id + extension_seq。

## 3. 任务分解

### Phase 1：事件消费（估 2 点）

- [T-271] P1 extension_granted 消费者（幂等）与协议更新事务。

### Phase 2：协议更新 + 渠道同步（估 3 点）

- [T-272] P1 next_due_date 更新与渠道通知。
- [T-273] P2 pending_sync 补偿重试 3 次 + 人工转办。

### Phase 3：失败补偿（估 2 点）

- [T-274] P1 补偿队列与告警。
- [T-275] P2 回归：重复事件、渠道失败、留痕完整性。

## 4. 依赖关系

- T-271 依赖 loan 侧事件契约；渠道通知依赖网关联调。

## 5. 风险与回退

- 渠道长时间不同步：人工通道兜底；协议数据以本地为准。
- 事件丢失：对账任务按 extension_seq 扫描补发。

## 6. 估点汇总

| Phase | 估点 |
| --- | --- |
| Phase 1 | 2 |
| Phase 2 | 3 |
| Phase 3 | 2 |
| 合计 | 7 |',1,'final','2026-11-20T14:22:11.203317Z');
CREATE TABLE `app_flow_prds` (`id` integer PRIMARY KEY AUTOINCREMENT,`feature_id` integer NOT NULL,`original_name` text NOT NULL,`ext` text NOT NULL,`mime_type` text NOT NULL,`size` integer,`sha256` text NOT NULL,`source` text NOT NULL,`status` text NOT NULL DEFAULT "parsing",`parsed_markdown` text,`chars` integer,`tables` integer,`images` integer,`images_done` integer,`degraded` text,`created_by` text,`created_at` datetime,`updated_at` datetime);
CREATE TABLE `app_flow_releases` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`version` text,`release_note` text,`rollback_note` text,`status` text DEFAULT "draft",`webhook_status` text,`payload_json` text,`created_at` datetime);
INSERT INTO "app_flow_releases" VALUES(1,'RL0001',1,'v1.0.0','Feature: 对公账户余额查询 发布 v1.0.0。余额查询接口上线，缓存 300s，支付成功即时失效。','恢复上一版本；按发布单反向执行。','archived','','','2026-11-20T14:22:11.171297Z');
INSERT INTO "app_flow_releases" VALUES(2,'RL0002',2,'v1.1.0','Feature: 行内转账限额管理 发布 v1.1.0。限额校验上线，超限转人工，参数按客户等级配置次日生效。','回滚切面开关 limit_check_enabled；工单数据保留。','archived','','','2026-11-20T14:22:11.175158Z');
INSERT INTO "app_flow_releases" VALUES(3,'RL0003',3,'v1.2.0','Feature: 大额支付人工复核 发布 v1.2.0。50 万门槛拦截、复核工单 SLA 上线。','关闭 big_payment_review_enabled 开关直连扣账；工单数据保留。','archived','','','2026-10-30T10:00:00Z');
INSERT INTO "app_flow_releases" VALUES(4,'RL0004',4,'v1.3.0','Feature: 商户收单对账单下载 发布 v1.3.0。T+1 对账文件 + 差异自动标记。','停用对账文件定时任务；门户下载入口下线。','archived','','','2026-11-05T10:00:00Z');
INSERT INTO "app_flow_releases" VALUES(5,'RL0005',5,'v2.0.0','Feature: 借据逾期提醒通知 发布 v2.0.0。M1/M3 分级提醒、渠道偏好。','关闭分级提醒任务，回退 T+3 统一短信。','archived','','','2026-11-18T10:00:00Z');
INSERT INTO "app_flow_releases" VALUES(6,'RL0006',9,'v2.1.0','Feature: 贷款结清证明自动开具 发布 v2.1.0（填写中）。自动 PDF + 电子签。','关闭自动开具开关，回退人工工单。','draft','','','2026-11-18T10:00:00Z');
CREATE TABLE `app_flow_requirement_repos` (`requirement_id` integer,`repo_id` integer,`reason` text,PRIMARY KEY (`requirement_id`,`repo_id`));
INSERT INTO "app_flow_requirement_repos" VALUES(7,3,'转账发起入口，落限额校验切面');
INSERT INTO "app_flow_requirement_repos" VALUES(7,5,'超限转人工审核，风控工单落库');
INSERT INTO "app_flow_requirement_repos" VALUES(8,2,'客户等级来源；限额参数挂客户维度配置');
INSERT INTO "app_flow_requirement_repos" VALUES(9,3,'演示种子：需求条目挂靠 payment');
INSERT INTO "app_flow_requirement_repos" VALUES(10,5,'演示种子：需求条目挂靠 risk');
INSERT INTO "app_flow_requirement_repos" VALUES(11,3,'演示种子：需求条目挂靠 payment');
INSERT INTO "app_flow_requirement_repos" VALUES(12,3,'演示种子：需求条目挂靠 payment');
INSERT INTO "app_flow_requirement_repos" VALUES(12,1,'演示种子：需求条目挂靠 core-banking');
INSERT INTO "app_flow_requirement_repos" VALUES(13,6,'演示种子：需求条目挂靠 loan');
INSERT INTO "app_flow_requirement_repos" VALUES(14,4,'演示种子：需求条目挂靠 reward');
INSERT INTO "app_flow_requirement_repos" VALUES(15,7,'演示种子：需求条目挂靠 wealth');
INSERT INTO "app_flow_requirement_repos" VALUES(16,7,'演示种子：需求条目挂靠 wealth');
INSERT INTO "app_flow_requirement_repos" VALUES(17,6,'演示种子：需求条目挂靠 loan');
INSERT INTO "app_flow_requirement_repos" VALUES(18,3,'演示种子：需求条目挂靠 payment');
INSERT INTO "app_flow_requirement_repos" VALUES(19,3,'演示种子：需求条目挂靠 payment');
INSERT INTO "app_flow_requirement_repos" VALUES(20,6,'演示种子：需求条目挂靠 loan');
INSERT INTO "app_flow_requirement_repos" VALUES(21,4,'演示种子：需求条目挂靠 reward');
INSERT INTO "app_flow_requirement_repos" VALUES(22,2,'演示种子：需求条目挂靠 customer');
INSERT INTO "app_flow_requirement_repos" VALUES(23,1,'演示种子：需求条目挂靠 core-banking');
INSERT INTO "app_flow_requirement_repos" VALUES(24,2,'演示种子：需求条目挂靠 customer');
INSERT INTO "app_flow_requirement_repos" VALUES(25,5,'演示种子：需求条目挂靠 risk');
INSERT INTO "app_flow_requirement_repos" VALUES(26,7,'演示种子：需求条目挂靠 wealth');
INSERT INTO "app_flow_requirement_repos" VALUES(27,7,'演示种子：需求条目挂靠 wealth');
INSERT INTO "app_flow_requirement_repos" VALUES(27,2,'演示种子：需求条目挂靠 customer');
INSERT INTO "app_flow_requirement_repos" VALUES(28,4,'演示种子：需求条目挂靠 reward');
CREATE TABLE `app_flow_requirements` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`title` text,`description` text,`ambiguity` text,`created_at` datetime);
INSERT INTO "app_flow_requirements" VALUES(1,'BR0001',1,'对公账户余额查询','','','2026-11-20T14:22:11.169239Z');
INSERT INTO "app_flow_requirements" VALUES(2,'BR0002',1,'对公账户余额查询（PRD 示例）','','','2026-11-20T14:22:11.169341Z');
INSERT INTO "app_flow_requirements" VALUES(3,'BR0003',1,'背景','对公客户需要在网银与柜面查询实时余额。当前余额来自 core-banking，缓存命中率低。
','','2026-11-20T14:22:11.169401Z');
INSERT INTO "app_flow_requirements" VALUES(4,'BR0004',1,'功能要求','1. 提供按账户 ID 查询余额的 HTTP 接口，P99 < 200ms
2. 余额缓存 300s，支付成功必须即时失效（支付走 payment 的 saga，最终扣账在 core-banking）（TBD：是否采用 binlog 推送或双删，待架构评审）
3. 多币种支持：CNY/USD/HKD，币种范围可能扩展，暂不确定
','含歧义词「TBD」; 含歧义词「可能」; 含歧义词「暂不确定」','2026-11-20T14:22:11.169452Z');
INSERT INTO "app_flow_requirements" VALUES(5,'BR0005',1,'非功能','- 并发 1000 QPS 不降级
- 审计日志记录每次查询
','','2026-11-20T14:22:11.169496Z');
INSERT INTO "app_flow_requirements" VALUES(6,'BR0006',1,'验收标准','- 缓存命中与回源结果一致
- 支付后 1s 内余额刷新
','','2026-11-20T14:22:11.16954Z');
INSERT INTO "app_flow_requirements" VALUES(7,'BR0007',2,'转账限额校验','转账发起时校验单笔与日累计限额；超限不直接拒绝，转人工审核。','','2026-11-20T14:22:11.172526Z');
INSERT INTO "app_flow_requirements" VALUES(8,'BR0008',2,'限额参数配置','限额按客户等级（普通/金卡/私行）配置，变更次日生效。','客户等级与核心客户系统的等级字段是否同源待确认','2026-11-20T14:22:11.17257Z');
INSERT INTO "app_flow_requirements" VALUES(9,'BR0009',3,'大额支付转人工复核','单笔 50 万以上支付创建后生成复核工单，挂起扣账。','金额门槛按客户等级浮动还是统一 50 万，待监管口径确认','2026-11-20T14:22:11.180096Z');
INSERT INTO "app_flow_requirements" VALUES(10,'BR0010',3,'复核工单 SLA 30 分钟','工单 30 分钟未处理升级值班经理。','','2026-11-20T14:22:11.180145Z');
INSERT INTO "app_flow_requirements" VALUES(11,'BR0011',4,'T+1 对账文件生成','每日 07:00 前生成商户维度对账 CSV。','','2026-11-20T14:22:11.186059Z');
INSERT INTO "app_flow_requirements" VALUES(12,'BR0012',4,'对账差异自动标记与补单','渠道/账务金额不一致自动打标并生成补单单据。','','2026-11-20T14:22:11.186108Z');
INSERT INTO "app_flow_requirements" VALUES(13,'BR0013',5,'M1/M3 分级提醒','逾期等级驱动提醒内容与渠道组合。','','2026-11-20T14:22:11.191635Z');
INSERT INTO "app_flow_requirements" VALUES(14,'BR0014',5,'提醒渠道偏好','客户级渠道偏好设置，免打扰降级站内信。','','2026-11-20T14:22:11.19168Z');
INSERT INTO "app_flow_requirements" VALUES(15,'BR0015',6,'持仓收益聚合展示','昨日/本周/本月收益 + 产品维度拆解。','当日收益是否含在途份额待产品定','2026-11-20T14:22:11.198622Z');
INSERT INTO "app_flow_requirements" VALUES(16,'BR0016',6,'净值缓存失效策略','净值缓存 600s，日终重估后主动失效。','','2026-11-20T14:22:11.198862Z');
INSERT INTO "app_flow_requirements" VALUES(17,'BR0017',7,'展期规则与费用计算','展期次数/期限/费率规则与试算。','','2026-11-20T14:22:11.202305Z');
INSERT INTO "app_flow_requirements" VALUES(18,'BR0018',7,'展期后扣款日调整','扣款日顺延与代扣协议同步。','','2026-11-20T14:22:11.202389Z');
INSERT INTO "app_flow_requirements" VALUES(19,'BR0019',8,'失败码字典统一','渠道码→标准码→文案三级映射与降级。','','2026-11-20T14:22:11.207374Z');
INSERT INTO "app_flow_requirements" VALUES(20,'BR0020',9,'结清证明 PDF 电子签','结清事件驱动 PDF 生成与电子签章。','','2026-11-20T14:22:11.209853Z');
INSERT INTO "app_flow_requirements" VALUES(21,'BR0021',10,'清零前 30 天提醒','按过期批次三档提醒（30/7/1 天）。','','2026-11-20T14:22:11.213292Z');
INSERT INTO "app_flow_requirements" VALUES(22,'BR0022',11,'测评问卷版本化','问卷版本管理与过渡期策略。','','2026-11-20T14:22:11.215902Z');
INSERT INTO "app_flow_requirements" VALUES(23,'BR0023',12,'APR 展示口径','IRR 口径近似折算年化利率展示。','','2026-11-20T14:22:11.217134Z');
INSERT INTO "app_flow_requirements" VALUES(24,'BR0024',13,'收款人名单核验','白名单 + 首次收款人强核验流程。','','2026-11-20T14:22:11.218918Z');
INSERT INTO "app_flow_requirements" VALUES(25,'BR0025',13,'制裁名单筛查','汇款前全量制裁名单筛查。','名单源（官方/第三方）与更新频率待合规确认','2026-11-20T14:22:11.21897Z');
INSERT INTO "app_flow_requirements" VALUES(26,'BR0026',14,'定投扣款与失败重试','计划日自动扣款，失败重试 2 次。','','2026-11-20T14:22:11.220752Z');
INSERT INTO "app_flow_requirements" VALUES(27,'BR0027',15,'产品要素与持仓合并展示','详情页三数据源聚合。','','2026-11-20T14:22:11.221899Z');
INSERT INTO "app_flow_requirements" VALUES(28,'BR0028',16,'积分抵扣与库存扣减','混合支付与库存超卖防护。','','2026-11-20T14:22:11.222337Z');
CREATE TABLE `app_flow_runs` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`status` text DEFAULT "running",`current_node` text DEFAULT "B1",`branch_of` integer,`created_by` text,`created_at` datetime,`updated_at` datetime,`template_versions` text,`engines` text);
INSERT INTO "app_flow_runs" VALUES(1,'WR0001',1,'waiting_gate','B1',0,'demo','2026-11-20T14:22:11.167067Z','2026-11-20T14:22:11.170934Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(2,'WR0002',2,'done','',0,'demo','2026-11-20T14:22:11.175243Z','2026-11-20T14:22:11.178068Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(3,'WR0003',3,'done','',0,'demo','2026-10-28T16:00:00Z','2026-10-28T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(4,'WR0004',4,'done','',0,'demo','2026-11-03T16:00:00Z','2026-11-03T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(5,'WR0005',5,'done','',0,'demo','2026-11-16T16:00:00Z','2026-11-16T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(6,'WR0006',6,'waiting_gate','B4',0,'demo','2026-11-17T16:00:00Z','2026-11-17T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(7,'WR0007',7,'running','B5',0,'demo','2026-11-17T16:00:00Z','2026-11-17T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(8,'WR0008',8,'waiting_gate','B6',0,'demo','2026-11-16T16:00:00Z','2026-11-16T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(9,'WR0009',9,'waiting_gate','B8',0,'demo','2026-11-16T16:00:00Z','2026-11-16T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(10,'WR0010',10,'running','B7',0,'demo','2026-11-15T16:00:00Z','2026-11-15T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(11,'WR0011',11,'running','B2',0,'demo','2026-11-16T16:00:00Z','2026-11-16T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(12,'WR0012',12,'running','B3',0,'demo','2026-11-16T16:00:00Z','2026-11-16T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(13,'WR0013',13,'paused','B3',0,'demo','2026-11-15T16:00:00Z','2026-11-15T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
INSERT INTO "app_flow_runs" VALUES(14,'WR0014',14,'rejected','B2',0,'demo','2026-11-15T16:00:00Z','2026-11-15T16:00:00Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"requirement":{"name":"Requirement Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}','{"plan":"superpowers","spec":"superpowers"}');
CREATE TABLE app_flow_specs (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  status TEXT NOT NULL DEFAULT 'reviewing',
		  created_at TEXT NOT NULL);
INSERT INTO "app_flow_specs" VALUES(1,1,1,'# 系统需求规格：余额查询与缓存失效（core-banking）

**所属功能**：对公账户余额查询
**来源需求**：PRD「对公账户余额查询」§功能要求 1/2
**微服务**：core-banking
**文档状态**：定稿（v1）

## 1. 背景与目标

对公客户在网银与柜面查询实时余额，当前余额读路径直连账务库，缓存命中率低，
高峰期 P99 已接近 500ms。本系统需求将余额查询收敛为 core-banking 的标准读接口，
并引入短 TTL 缓存与支付落账联动失效，使 P99 稳定在 200ms 以内。

## 2. 用户场景

- US-1 作为对公客户，我在网银查看账户余额时，希望 1 秒内看到与账务一致的数字，以便安排当日资金头寸。
- US-2 作为柜员，我在为客户办理业务时查询余额，希望结果标注币种与冻结金额，避免口头换算出错。
- US-3 作为运维值班，我希望余额接口有独立监控与降级开关，缓存故障时能一键回源直查。

### 边界场景

- EC-1 支付落账与缓存删除之间存在至多 1s 窗口，期间读到旧余额属可接受语义（与 PRD 验收一致）。
- EC-2 多币种账户按账户主币种返回，不做跨币种折算。
- EC-3 账户被全额冻结（holds 覆盖余额）时仍返回余额与可用额两个字段，由调用方决定展示。

## 3. 功能需求

- FR-001 MUST 提供 GET /api/v1/accounts/{id}/balance，返回 balance、currency、available_balance、held_amount，P99 < 200ms。
- FR-002 MUST 余额读缓存 key 为 core:balance:{account_id}，TTL 300s，string+json 序列化。
- FR-003 MUST 支付 saga 落账成功后删除对应缓存 key（补偿顺序：先落账、后删 key，与复式记账事务同批提交删除指令）。
- FR-004 MUST 每次查询写审计日志（账户、渠道、耗时、命中标记），保留 180 天。
- FR-005 SHOULD 缓存组件故障时自动降级为直查账务库并告警，接口不整体不可用。
- FR-006 MUST 币种集合遵循 currency 枚举（CNY/USD/HKD 起步可扩展），未知币种账户返回 ENUM_INVALID。

### 关键实体

- accounts：余额快照来源（balance 为主账余额）。
- ledger_entries：复式记账流水，冲正写反向分录；余额以流水累计值与快照对账。
- holds：在途冻结，available_balance = balance - Σ placed 冻结额。

## 4. 接口契约

### GET /api/v1/accounts/{id}/balance

| 参数 | 位置 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- | --- |
| id | path | string | 是 | 账户号 |

响应（200）：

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

错误码：ACCOUNT_NOT_FOUND（404）、ENUM_INVALID（422）。

## 5. 数据与缓存设计

| 缓存 key | TTL | 结构 | 失效触发 |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s | string(json) | 支付落账成功后主动删除 |

- 回源路径：accounts 快照 + holds 聚合，单账户 QPS 上限按 1000 设计（PRD 非功能）。
- 缓存删除失败时重试 3 次并落补偿队列，不阻塞 saga 主流程。

## 6. 验收标准

- SC-101 缓存命中与回源直查结果一致（含 available_balance 口径）。
- SC-102 支付成功后 1s 内余额刷新（旧值窗口 ≤1s）。
- SC-103 1000 QPS 压测下 P99 < 200ms，无降级。
- SC-104 每次查询可在审计日志检索到对应记录。

## 7. 假设与依赖

- 依赖 payment 的 saga 落账事件（先落账后失效的顺序约束）。
- 假设柜面与网银共用本接口，渠道差异由网关层补充请求头。
- TBD（沿自 PRD）：失效通道采用 binlog 推送还是双删，待架构评审；当前按同步删除+补偿实现。',1,'final','2026-11-20T14:22:11.171133Z');
INSERT INTO "app_flow_specs" VALUES(2,1,1,'# 系统需求规格：余额查询与缓存失效（core-banking）

**所属功能**：对公账户余额查询
**来源需求**：PRD「对公账户余额查询」§功能要求 1/2
**微服务**：core-banking
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后试点反馈三项修订——新增批量余额查询（FR-107）、
> TTL 引入随机抖动防雪崩（FR-102 调整）、审计日志增加渠道透传字段（FR-104 调整）。

## 1. 背景与目标

对公客户在网银与柜面查询实时余额，当前余额读路径直连账务库，缓存命中率低，
高峰期 P99 已接近 500ms。本系统需求将余额查询收敛为 core-banking 的标准读接口，
并引入短 TTL 缓存与支付落账联动失效，使 P99 稳定在 200ms 以内。

## 2. 用户场景

- US-1 作为对公客户，我在网银查看账户余额时，希望 1 秒内看到与账务一致的数字，以便安排当日资金头寸。
- US-2 作为柜员，我在为客户办理业务时查询余额，希望结果标注币种与冻结金额，避免口头换算出错。
- US-3 作为运维值班，我希望余额接口有独立监控与降级开关，缓存故障时能一键回源直查。
- US-4 作为财资客户经理，我在客户汇报前需要一次拉取客户名下多账户余额（新增，v2）。

### 边界场景

- EC-1 支付落账与缓存删除之间存在至多 1s 窗口，期间读到旧余额属可接受语义（与 PRD 验收一致）。
- EC-2 多币种账户按账户主币种返回，不做跨币种折算。
- EC-3 账户被全额冻结（holds 覆盖余额）时仍返回余额与可用额两个字段，由调用方决定展示。
- EC-4 批量查询单次上限 50 个账户，超限返回 VALIDATION_INVALID_PARAM（新增，v2）。

## 3. 功能需求

- FR-101 MUST 提供 GET /api/v1/accounts/{id}/balance，返回 balance、currency、available_balance、held_amount，P99 < 200ms。
- FR-102 MUST 余额读缓存 key 为 core:balance:{account_id}，TTL 300s±30s 随机抖动（v2：防集中过期雪崩），string+json 序列化。
- FR-103 MUST 支付 saga 落账成功后删除对应缓存 key（补偿顺序：先落账、后删 key，与复式记账事务同批提交删除指令）。
- FR-104 MUST 每次查询写审计日志（账户、渠道、耗时、命中标记、渠道透传号），保留 180 天。
- FR-105 SHOULD 缓存组件故障时自动降级为直查账务库并告警，接口不整体不可用。
- FR-106 MUST 币种集合遵循 currency 枚举（CNY/USD/HKD 起步可扩展），未知币种账户返回 ENUM_INVALID。
- FR-107 MUST 提供 POST /api/v1/accounts/balances:batch 批量余额查询，单次 ≤50 账户（新增，v2）。

### 关键实体

- accounts：余额快照来源（balance 为主账余额）。
- ledger_entries：复式记账流水，冲正写反向分录；余额以流水累计值与快照对账。
- holds：在途冻结，available_balance = balance - Σ placed 冻结额。

## 4. 接口契约

### GET /api/v1/accounts/{id}/balance

| 参数 | 位置 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- | --- |
| id | path | string | 是 | 账户号 |

响应（200）：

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

### POST /api/v1/accounts/balances:batch（v2 新增）

请求：{"account_ids": ["622200001111", "622200001112"]}；响应为同结构数组，单账户失败不阻塞整批（错误项带 code）。

错误码：ACCOUNT_NOT_FOUND（404）、ENUM_INVALID（422）、VALIDATION_INVALID_PARAM（422）。

## 5. 数据与缓存设计

| 缓存 key | TTL | 结构 | 失效触发 |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s±30s | string(json) | 支付落账成功后主动删除 |

- 回源路径：accounts 快照 + holds 聚合，单账户 QPS 上限按 1000 设计（PRD 非功能）。
- 缓存删除失败时重试 3 次并落补偿队列，不阻塞 saga 主流程。

## 6. 验收标准

- SC-101 缓存命中与回源直查结果一致（含 available_balance 口径）。
- SC-102 支付成功后 1s 内余额刷新（旧值窗口 ≤1s）。
- SC-103 1000 QPS 压测下 P99 < 200ms，无降级。
- SC-104 每次查询可在审计日志检索到对应记录。
- SC-105 批量接口 50 账户内一次返回，整批 P99 < 500ms（新增，v2）。

## 7. 假设与依赖

- 依赖 payment 的 saga 落账事件（先落账后失效的顺序约束）。
- 假设柜面与网银共用本接口，渠道差异由网关层补充请求头。
- TBD（沿自 PRD）：失效通道采用 binlog 推送还是双删，待架构评审；当前按同步删除+补偿实现。',2,'reviewing','2026-11-20T14:22:11.171237Z');
INSERT INTO "app_flow_specs" VALUES(3,2,2,'# 系统需求规格：转账限额校验（payment）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

个人客户行内转账需校验单笔与日累计限额，超限不直接拒绝而是转人工审核。限额校验
逻辑当前散落在各服务、口径不一；本系统需求将校验收敛到 payment 转账发起链路的
前置切面，统一以 transfer_limits 为唯一口径来源。

## 2. 用户场景

- US-1 作为个人客户，我发起转账时希望超限后被转入人工审核而非直接失败，审核通过后继续完成转账。
- US-2 作为风控审核员，我希望超限事件自动带全客户等级、金额、日累计等上下文，避免审核时手工拼信息。

### 边界场景

- EC-1 日累计跨自然日清零（以 transfers 当日成功+在途聚合，UTC+8 自然日）。
- EC-2 客户等级缺失时回退普通客户默认限额并告警（与 customer 侧契约一致）。
- EC-3 审核期间转账单挂起超过 24h 自动终止并通知客户。

## 3. 功能需求

- FR-001 MUST POST /api/v1/transfers 发起前依次校验 single_limit / daily_limit，任一超限即转入人工审核流程。
- FR-002 MUST 限额口径唯一来自 transfer_limits（客户等级 × 限额类型），当日累计从 transfers 聚合（成功+在途）。
- FR-003 MUST 超限时发出 transfers.over_limit 事件（携带客户等级、单笔/日累计、差额），并置支付单为 review 状态。
- FR-004 MUST 审核回调（approve/reject）驱动 saga 续跑或终止。
- FR-005 SHOULD 校验切面耗时 P99 < 15ms，不成为转账链路瓶颈。

### 关键实体

- transfer_limits：客户等级 × 限额类型（single/daily）配置表。
- transfers：转账单；日累计聚合口径「当日成功+在途」。
- pay:daily_used:{customer_id}：日累计计数缓存（自然日滚动）。

## 4. 接口契约

### POST /api/v1/transfers（限额相关字段）

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| from_account / to_account / amount | string | 是 | 原有字段不变 |

限额相关响应：超限时 status=review，附 review_order_id；余额不足等原错误码不变。

## 5. 数据与缓存设计

- transfer_limits 迁移：tier、limit_type、limit_value、effective_date；种子数据覆盖普通/金卡/私行 × single/daily。
- 日累计计数：Redis pay:daily_used:{customer_id}，TTL 86400s，自然日滚动；与 transfers 聚合每日对账。

## 6. 验收标准

- SC-101 单笔未超限转账正常发起；超限生成审核工单且支付挂起。
- SC-102 日累计按自然日滚动，跨日清零。
- SC-103 等级缺失回退默认限额并告警。
- SC-104 审核拒绝后支付终止并通知客户。

## 7. 假设与依赖

- 依赖 customer 提供 kyc_level（等级来源）；依赖 risk 承接 over_limit 事件。
- 假设限额参数变更次日生效（与 customer 侧快照表契约一致）。',1,'final','2026-11-20T14:22:11.173136Z');
INSERT INTO "app_flow_specs" VALUES(4,2,2,'# 系统需求规格：转账限额校验（payment）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：payment
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后试运行反馈——新增大额绿色通道（FR-106，
> 白名单客户单笔上限上浮 50%）、审核挂起时限从 24h 收敛到 4h（FR-104 调整）。

## 1. 背景与目标

个人客户行内转账需校验单笔与日累计限额，超限不直接拒绝而是转人工审核。限额校验
逻辑当前散落在各服务、口径不一；本系统需求将校验收敛到 payment 转账发起链路的
前置切面，统一以 transfer_limits 为唯一口径来源。

## 2. 用户场景

- US-1 作为个人客户，我发起转账时希望超限后被转入人工审核而非直接失败，审核通过后继续完成转账。
- US-2 作为风控审核员，我希望超限事件自动带全客户等级、金额、日累计等上下文，避免审核时手工拼信息。
- US-3 作为私行客户经理，我服务的白名单客户希望大额转账有绿色通道，不必每次人工审核（新增，v2）。

### 边界场景

- EC-1 日累计跨自然日清零（以 transfers 当日成功+在途聚合，UTC+8 自然日）。
- EC-2 客户等级缺失时回退普通客户默认限额并告警（与 customer 侧契约一致）。
- EC-3 审核期间转账单挂起超过 4h 自动终止并通知客户（v2：由 24h 收敛）。
- EC-4 绿色通道仅上浮单笔限额，日累计口径不变（新增，v2）。

## 3. 功能需求

- FR-101 MUST POST /api/v1/transfers 发起前依次校验 single_limit / daily_limit，任一超限即转入人工审核流程。
- FR-102 MUST 限额口径唯一来自 transfer_limits（客户等级 × 限额类型），当日累计从 transfers 聚合（成功+在途）。
- FR-103 MUST 超限时发出 transfers.over_limit 事件（携带客户等级、单笔/日累计、差额），并置支付单为 review 状态。
- FR-104 MUST 审核回调（approve/reject）驱动 saga 续跑或终止；挂起超 4h 自动终止（v2 调整）。
- FR-105 SHOULD 校验切面耗时 P99 < 15ms，不成为转账链路瓶颈。
- FR-106 MUST 白名单客户单笔限额上浮 50%，白名单由风控侧维护、变更实时生效（新增，v2）。

### 关键实体

- transfer_limits：客户等级 × 限额类型（single/daily）配置表。
- transfers：转账单；日累计聚合口径「当日成功+在途」。
- pay:daily_used:{customer_id}：日累计计数缓存（自然日滚动）。

## 4. 接口契约

### POST /api/v1/transfers（限额相关字段）

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| from_account / to_account / amount | string | 是 | 原有字段不变 |

限额相关响应：超限时 status=review，附 review_order_id；绿色通道命中时响应附 green_channel=true（v2）。

## 5. 数据与缓存设计

- transfer_limits 迁移：tier、limit_type、limit_value、effective_date；种子数据覆盖普通/金卡/私行 × single/daily。
- 日累计计数：Redis pay:daily_used:{customer_id}，TTL 86400s，自然日滚动；与 transfers 聚合每日对账。

## 6. 验收标准

- SC-101 单笔未超限转账正常发起；超限生成审核工单且支付挂起。
- SC-102 日累计按自然日滚动，跨日清零。
- SC-103 等级缺失回退默认限额并告警。
- SC-104 审核拒绝后支付终止并通知客户；挂起 4h 自动终止（v2）。
- SC-105 白名单客户大额转账免审直通，日累计仍受控（新增，v2）。

## 7. 假设与依赖

- 依赖 customer 提供 kyc_level（等级来源）；依赖 risk 承接 over_limit 事件与白名单维护。
- 假设限额参数变更次日生效（与 customer 侧快照表契约一致）。',2,'reviewing','2026-11-20T14:22:11.173234Z');
INSERT INTO "app_flow_specs" VALUES(5,2,3,'# 系统需求规格：超限人工审核（risk）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：risk
**文档状态**：定稿（v1）

## 1. 背景与目标

超限转账由 risk 承接人工审核：消费 payment 的 over_limit 事件落审核工单，
审核员给出结论后回调 payment 续跑或终止。目标是超限件 100% 留痕、SLA 内出结论。

## 2. 用户场景

- US-1 作为风控审核员，我在审核台看到超限工单时，希望一次看到客户等级、单笔/日累计与差额，直接给结论。
- US-2 作为合规审计，我希望每张工单的结论、操作人、耗时可回溯。

### 边界场景

- EC-1 事件重复投递：以 (transfer_id, attempt) 幂等去重。
- EC-2 回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。
- EC-3 审核结论与支付单状态竞态：以工单状态机为准，迟到回调丢弃并留痕。

## 3. 功能需求

- FR-001 MUST 消费 transfers.over_limit 事件落 review_orders 工单（含客户等级、金额、累计、差额快照）。
- FR-002 MUST 审核结论 approve/reject 回调 payment 对应转账单，结论落 authorizations。
- FR-003 MUST 工单状态机 open → decided → callback_done；全程留痕（操作人、时间、备注）。
- FR-004 MUST 事件消费幂等（transfer_id + attempt 去重）。
- FR-005 SHOULD 审核台列表按 SLA 剩余时间排序。

### 关键实体

- review_orders：审核工单（工单号、transfer_id、快照、状态、SLA）。
- authorizations：审核结论留痕（decision、操作人、时间）。

## 4. 接口契约

### 内部回调 payment

approve → POST payment 内部端点 /internal/transfers/{id}/resume；reject → /internal/transfers/{id}/terminate。

### 审核台列表（既有端点扩展）

列表项新增：tier、single_limit、daily_used、over_amount、sla_deadline。

## 5. 数据与缓存设计

- review_orders 迁移：order_no、transfer_id、snapshot(json)、status、sla_deadline、decided_by、decided_at。
- authorizations 复用既有表，新增 transfer_id 关联列。

## 6. 验收标准

- SC-101 超限事件 100% 落工单，重复事件不重复建单。
- SC-102 审核结论正确驱动支付续跑/终止。
- SC-103 工单全生命周期可审计回溯。

## 7. 假设与依赖

- 依赖 payment 的事件契约与内部回调端点。
- 假设审核员在 SLA 内处理；超时升级策略沿用工单系统既有值班机制。',1,'final','2026-11-20T14:22:11.173361Z');
INSERT INTO "app_flow_specs" VALUES(6,2,3,'# 系统需求规格：超限人工审核（risk）

**所属功能**：行内转账限额管理
**来源需求**：BR「转账限额校验」
**微服务**：risk
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：与 payment v2 联动——挂起时限 24h→4h 对齐（FR-103 调整）、
> 白名单客户不落工单只留事件流水（FR-106 新增）。

## 1. 背景与目标

超限转账由 risk 承接人工审核：消费 payment 的 over_limit 事件落审核工单，
审核员给出结论后回调 payment 续跑或终止。目标是超限件 100% 留痕、SLA 内出结论。

## 2. 用户场景

- US-1 作为风控审核员，我在审核台看到超限工单时，希望一次看到客户等级、单笔/日累计与差额，直接给结论。
- US-2 作为合规审计，我希望每张工单的结论、操作人、耗时可回溯。

### 边界场景

- EC-1 事件重复投递：以 (transfer_id, attempt) 幂等去重。
- EC-2 回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。
- EC-3 审核结论与支付单状态竞态：以工单状态机为准，迟到回调丢弃并留痕。
- EC-4 白名单客户命中绿色通道：不建工单，仅落事件流水（新增，v2）。

## 3. 功能需求

- FR-001 MUST 消费 transfers.over_limit 事件落 review_orders 工单（含客户等级、金额、累计、差额快照）。
- FR-002 MUST 审核结论 approve/reject 回调 payment 对应转账单，结论落 authorizations。
- FR-003 MUST 工单状态机 open → decided → callback_done；挂起超 4h 未决自动终止并通知（v2 调整）。
- FR-004 MUST 事件消费幂等（transfer_id + attempt 去重）。
- FR-005 SHOULD 审核台列表按 SLA 剩余时间排序。
- FR-006 MUST 白名单客户（payment v2 绿色通道）事件仅落流水不建工单（新增，v2）。

### 关键实体

- review_orders：审核工单（工单号、transfer_id、快照、状态、SLA）。
- authorizations：审核结论留痕（decision、操作人、时间）。

## 4. 接口契约

### 内部回调 payment

approve → POST payment 内部端点 /internal/transfers/{id}/resume；reject → /internal/transfers/{id}/terminate。

### 审核台列表（既有端点扩展）

列表项新增：tier、single_limit、daily_used、over_amount、sla_deadline、green_channel。

## 5. 数据与缓存设计

- review_orders 迁移：order_no、transfer_id、snapshot(json)、status、sla_deadline、decided_by、decided_at。
- authorizations 复用既有表，新增 transfer_id 关联列。

## 6. 验收标准

- SC-101 超限事件 100% 落工单，重复事件不重复建单。
- SC-102 审核结论正确驱动支付续跑/终止。
- SC-103 工单全生命周期可审计回溯。
- SC-104 白名单客户不产生工单但事件流水可查（新增，v2）。

## 7. 假设与依赖

- 依赖 payment 的事件契约与内部回调端点（含绿色通道标记）。
- 假设审核员在 SLA 内处理；超时升级策略沿用工单系统既有值班机制。',2,'reviewing','2026-11-20T14:22:11.173456Z');
INSERT INTO "app_flow_specs" VALUES(7,2,4,'# 系统需求规格：限额参数配置（customer）

**所属功能**：行内转账限额管理
**来源需求**：BR「限额参数配置」
**微服务**：customer
**文档状态**：定稿（v1）

## 1. 背景与目标

限额参数按客户等级配置、变更次日生效。customer 是客户等级（kyc_level）与
限额参数的管理方：提供查询与配置接口，并以快照表支撑「次日生效」语义，
避免配置漂移导致的口径不一致。

## 2. 用户场景

- US-1 作为运营人员，我调整某等级限额后希望当日存量转账仍按旧限额校验、次日自动切新口径。
- US-2 作为下游服务（payment），我希望一次查询拿到某客户当前生效的完整限额集，不需要自己拼等级映射。

### 边界场景

- EC-1 客户等级字段为空：查询回退普通客户默认限额并返回 fallback=true 标记。
- EC-2 同日多次变更：仅最后一次进入次日快照。
- EC-3 等级调整与限额变更同日发生：按生效日快照合并，等级以当日终值为准。

## 3. 功能需求

- FR-001 MUST GET /api/v1/customers/{id}/limits 返回该客户当前生效限额集（single/daily）与等级来源。
- FR-002 MUST PUT /api/v1/customers/{id}/limits 保存变更并进入次日快照（effective_date = 变更日+1）。
- FR-003 MUST customer_limits 快照表按生效日期版本化，查询按「≤当日的最大生效日」取值。
- FR-004 MUST 配置变更写审计（操作人、旧值、新值、生效日）。
- FR-005 SHOULD 配置读路径提供 60s 短缓存，变更后主动失效。

### 关键实体

- customers.kyc_level：客户等级来源。
- customer_limits：限额快照表（tier、limit_type、limit_value、effective_date）。

## 4. 接口契约

### GET /api/v1/customers/{id}/limits

响应（200）：{"tier": "gold", "fallback": false, "limits": {"single": "500000.00", "daily": "1000000.00"}, "effective_date": "2026-11-19"}

### PUT /api/v1/customers/{id}/limits

请求：{"limits": {"single": "800000.00", "daily": "2000000.00"}}；响应 200 {"effective_date": "2026-11-21"}。

## 5. 数据与缓存设计

- customer_limits 唯一约束 (tier, limit_type, effective_date)；查询走 (tier, ≤today 最大 effective_date)。
- 读缓存 cust:limits:{tier}，TTL 60s，PUT 后主动删除。

## 6. 验收标准

- SC-101 变更次日生效，当日仍按旧值。
- SC-102 等级缺失回退默认并带 fallback 标记。
- SC-103 同日多次变更仅最后一次生效。
- SC-104 全部配置变更有审计记录。

## 7. 假设与依赖

- payment 为限额查询的主要消费方（其 FR-102 口径以本快照为准）。
- 假设等级主数据在核心客户系统，本服务只做镜像读取。',1,'final','2026-11-20T14:22:11.173582Z');
INSERT INTO "app_flow_specs" VALUES(8,2,4,'# 系统需求规格：限额参数配置（customer）

**所属功能**：行内转账限额管理
**来源需求**：BR「限额参数配置」
**微服务**：customer
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后评审意见——新增配置灰度（按客户尾号分批生效，
> FR-106）、等级变更事件推送（FR-107）；快照语义不变。

## 1. 背景与目标

限额参数按客户等级配置、变更次日生效。customer 是客户等级（kyc_level）与
限额参数的管理方：提供查询与配置接口，并以快照表支撑「次日生效」语义，
避免配置漂移导致的口径不一致。

## 2. 用户场景

- US-1 作为运营人员，我调整某等级限额后希望当日存量转账仍按旧限额校验、次日自动切新口径。
- US-2 作为下游服务（payment），我希望一次查询拿到某客户当前生效的完整限额集，不需要自己拼等级映射。
- US-3 作为运营负责人，我希望大范围调限额能按尾号灰度分批生效，出问题可只回滚灰度批次（新增，v2）。

### 边界场景

- EC-1 客户等级字段为空：查询回退普通客户默认限额并返回 fallback=true 标记。
- EC-2 同日多次变更：仅最后一次进入次日快照。
- EC-3 等级调整与限额变更同日发生：按生效日快照合并，等级以当日终值为准。
- EC-4 灰度批次与全量配置并存时，灰度口径优先（新增，v2）。

## 3. 功能需求

- FR-101 MUST GET /api/v1/customers/{id}/limits 返回该客户当前生效限额集（single/daily）与等级来源。
- FR-102 MUST PUT /api/v1/customers/{id}/limits 保存变更并进入次日快照（effective_date = 变更日+1）。
- FR-103 MUST customer_limits 快照表按生效日期版本化，查询按「≤当日的最大生效日」取值。
- FR-104 MUST 配置变更写审计（操作人、旧值、新值、生效日）。
- FR-105 SHOULD 配置读路径提供 60s 短缓存，变更后主动失效。
- FR-106 MUST 支持按客户尾号灰度分批生效（1/3、2/3、全量三档），灰度批次独立回滚（新增，v2）。
- FR-107 MUST 等级变更（kyc_level 变化）推送 tier.changed 事件，下游缓存自失效（新增，v2）。

### 关键实体

- customers.kyc_level：客户等级来源。
- customer_limits：限额快照表（tier、limit_type、limit_value、effective_date、gray_batch）。

## 4. 接口契约

### GET /api/v1/customers/{id}/limits

响应（200）：{"tier": "gold", "fallback": false, "limits": {"single": "500000.00", "daily": "1000000.00"}, "effective_date": "2026-11-19", "gray_batch": "full"}

### PUT /api/v1/customers/{id}/limits

请求：{"limits": {"single": "800000.00", "daily": "2000000.00"}, "gray": "tail-3"}；响应 200 {"effective_date": "2026-11-21", "gray_batch": "tail-3"}。

## 5. 数据与缓存设计

- customer_limits 唯一约束 (tier, limit_type, effective_date, gray_batch)；查询走 (tier, ≤today 最大 effective_date, 灰度优先)。
- 读缓存 cust:limits:{tier}，TTL 60s，PUT 后主动删除。

## 6. 验收标准

- SC-101 变更次日生效，当日仍按旧值。
- SC-102 等级缺失回退默认并带 fallback 标记。
- SC-103 同日多次变更仅最后一次生效。
- SC-104 全部配置变更有审计记录。
- SC-105 灰度批次可独立回滚，不影响全量口径（新增，v2）。
- SC-106 等级变更事件 5s 内触达下游并失效缓存（新增，v2）。

## 7. 假设与依赖

- payment 为限额查询的主要消费方（其 FR-102 口径以本快照为准）。
- 假设等级主数据在核心客户系统，本服务只做镜像读取。',2,'reviewing','2026-11-20T14:22:11.173663Z');
INSERT INTO "app_flow_specs" VALUES(9,3,5,'# 系统需求规格：支付前置人工复核拦截（payment）

**所属功能**：大额支付人工复核
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

单笔 50 万以上的支付按监管要求必须留痕复核。支付创建链路前置拦截：金额达标即落
复核工单并挂起扣账，复核结论回调后续跑或终止 saga。门槛可配置（big_payment_review_threshold），
默认 500,000。

## 2. 用户场景

- US-1 作为支付客户，我的大额支付进入人工复核时希望明确看到「复核中」状态与预计时限，而不是超时报错。
- US-2 作为复核员，我希望工单自动携带金额、渠道、收款方摘要，免去人工翻查支付单。

### 边界场景

- EC-1 恰好等于门槛金额（50 万整）触发复核（含等值）。
- EC-2 复核期间支付单挂起超 30 分钟（SLA）自动升级，不自动终止。
- EC-3 重复回调幂等：同一工单第二次 approve/reject 只留痕不重放 saga。

## 3. 功能需求

- FR-001 MUST POST /api/v1/payments 金额 ≥ 门槛值时置 status=review 并生成复核工单。
- FR-002 MUST 复核回调 approve 后从断点续跑 saga；reject 终止并通知客户。
- FR-003 MUST 工单号幂等，重复结论只留痕。
- FR-004 SHOULD 拦截切面 P99 < 10ms。

### 关键实体与数据

- payments：支付单状态机新增 review 态。
- review_orders（跨服务共管）：工单号、SLA、状态；payment 侧只写挂起与回调字段。

## 4. 验收标准

- SC-101 50 万整额触发工单且支付挂起；49.9 万直接放行。
- SC-102 复核拒绝后支付终止并通知。
- SC-103 重复回调不产生二次扣账。

## 5. 假设与依赖

- 依赖 risk 承接工单流转（其「复核工单流转」系统需求）。
- 假设门槛调整低频，走配置发布即可。',1,'final','2026-11-20T14:22:11.180517Z');
INSERT INTO "app_flow_specs" VALUES(10,3,6,'# 系统需求规格：复核工单流转（risk）

**所属功能**：大额支付人工复核
**微服务**：risk
**文档状态**：定稿（v1）

## 1. 背景与目标

risk 承接大额支付复核工单：消费 payment.review_requested 事件落单，复核员给出
approve/reject 结论回调 payment；SLA 30 分钟，超时升级值班经理（升级渠道沿用工单
系统既有机制，电话或 IM 由值班侧自选）。

## 2. 用户场景

- US-1 作为复核员，我在复核队列按剩余 SLA 排序处理工单，一次看到金额、渠道、收款方摘要。
- US-2 作为值班经理，我希望超时工单自动升级到我，而不是静默过期。

### 边界场景

- EC-1 事件重复投递按 (payment_id, attempt) 幂等。
- EC-2 结论回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。

## 3. 功能需求

- FR-001 MUST 消费 payment.review_requested 落 review_orders（快照齐备）。
- FR-002 MUST 结论 approve/reject 回调 payment 并落 authorizations。
- FR-003 MUST 工单 30 分钟未决自动升级（事件 + 队列置顶标记）。
- FR-004 MUST 消费与结论全链路留痕（操作人、时间、备注）。

### 关键实体与数据

- review_orders：状态机 open → decided → callback_done。
- authorizations：结论留痕（decision、操作人、时间、备注）。

## 4. 验收标准

- SC-101 事件 100% 落单，重复事件不重复建单。
- SC-102 结论正确驱动支付续跑/终止。
- SC-103 超时工单 30 分钟整点升级且可见。

## 5. 假设与依赖

- 依赖 payment 的事件契约与回调端点；升级通道沿用工单系统值班机制。',1,'final','2026-11-20T14:22:11.180777Z');
INSERT INTO "app_flow_specs" VALUES(11,4,7,'# 系统需求规格：对账文件生成（payment）

**所属功能**：商户收单对账单下载
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

商户日对账文件由邮件改自助下载：每日 07:00 前生成 T+1 商户维度 CSV（含差异标记
列），商户门户按日期拉取与重拉；差异行自动打标并联动 core-banking 补单。

## 2. 用户场景

- US-1 作为商户财务，我每天 07:00 后在门户下载昨日对账 CSV，差异行一眼可辨。
- US-2 作为运营，我希望文件生成失败自动告警并支持按日期重跑。

### 边界场景

- EC-1 当日无交易：仍生成仅含表头的空文件（可下载）。
- EC-2 重拉按日期幂等：同日期重复下载返回同一文件签名。

## 3. 功能需求

- FR-001 MUST 日批聚合商户交易生成 CSV，截止每日 07:00。
- FR-002 MUST GET /api/v1/merchants/{id}/statements?date= 返回下载签名 URL。
- FR-003 MUST 差异行携带 diff 标记列（amount_missing / amount_mismatch）。
- FR-004 MUST 生成失败告警并支持按日期重跑（幂等覆盖）。

### 关键实体与数据

- 商户交易聚合（payments × merchants）。
- 对账文件落对象存储，签名 URL 有效期 15 分钟。

## 4. 验收标准

- SC-101 07:00 前文件可下载；差异行 100% 打标。
- SC-102 同日期重拉内容一致。
- SC-103 空交易日仍有表头文件。

## 5. 假设与依赖

- 差异判定依赖 core-banking「对账差异标记与流水核对」的核对结论回流。',1,'final','2026-11-20T14:22:11.186466Z');
INSERT INTO "app_flow_specs" VALUES(12,4,8,'# 系统需求规格：对账差异标记与流水核对（core-banking）

**所属功能**：商户收单对账单下载
**微服务**：core-banking
**文档状态**：定稿（v1）

## 1. 背景与目标

渠道订单与账务流水逐笔核对：channel_orders × ledger_entries 对账，差异行落
reconcile_diffs（amount_missing / amount_mismatch）并生成补单单据，结论回流 payment
写入对账文件差异列。

## 2. 用户场景

- US-1 作为账务运营，我希望差异自动分类（缺账/金额不符）并生成补单草稿，我只做确认。
- US-2 作为商户客服，处理投诉时我能按日期查到差异明细与补单状态。

### 边界场景

- EC-1 跨日到账的渠道订单：归属按渠道完成日核对，T+1 夜批覆盖 T+2 上午补核。
- EC-2 差一分钱的金额不符：按最小记账单位比较，不做容差抹零。

## 3. 功能需求

- FR-001 MUST 渠道订单 × ledger_entries 逐笔核对，输出差异分类。
- FR-002 MUST 差异落 reconcile_diffs 并生成补单草据（待人工确认）。
- FR-003 MUST 差异结论回流 payment（差异列数据源）。
- FR-004 SHOULD 单日百万笔内 03:00 前完成核对。

### 关键实体与数据

- reconcile_diffs（diff_type、金额、两侧单号、补单状态）。
- 补单单据：草据 → 确认 → 入账，确认后写 ledger_entries 反向/正向分录。

## 4. 验收标准

- SC-101 差一分钱的金额不符 100% 打标 amount_mismatch。
- SC-102 缺账行生成补单草据并可确认入账。
- SC-103 差异明细按日期可查。

## 5. 假设与依赖

- 依赖 payment 提供渠道订单完成数据；补单入账走既有分录通道。',1,'final','2026-11-20T14:22:11.186711Z');
INSERT INTO "app_flow_specs" VALUES(13,5,9,'# 系统需求规格：逾期分级提醒引擎（loan）

**所属功能**：借据逾期提醒通知
**微服务**：loan
**文档状态**：定稿（v1）

## 1. 背景与目标

逾期借据从 T+3 统一短信升级为 M1/M3 分级提醒：日批扫描 overdue 借据，按等级组装
提醒指令（M1 短信+推送、M3 加欠费明细与还款入口），M1 当日 10:00 前送达。

## 2. 用户场景

- US-1 作为逾期客户，我在 M1 期收到温和提醒（短信+推送），M3 期收到含欠费明细与还款入口的提醒。
- US-2 作为催收运营，我希望提醒指令产出可回溯（谁在何时被什么渠道触达）。

### 边界场景

- EC-1 同一借据同日只发一轮提醒，多借据合并为一条汇总。
- EC-2 借据当日结清：当日批扫描排除，不产生提醒。

## 3. 功能需求

- FR-001 MUST 日批扫描 overdue 借据并按 M1/M3 组装分级提醒指令。
- FR-002 MUST M1 提醒当日 10:00 前产出指令；M3 附欠费明细与还款链接。
- FR-003 MUST 提醒产出落 remind_logs（借据、等级、渠道组合、指令号）。
- FR-004 MUST 扫描游标可重跑（overdue_batches 语义）。

### 关键实体与数据

- loans/repayments：逾期等级判定来源（M1/M3 口径沿 overdue_level 枚举）。
- loan:overdue:{due_date}：扫描集合缓存；remind_logs 留痕。

## 4. 验收标准

- SC-101 M1 双渠道指令 10:00 前产出；M3 含明细与链接。
- SC-102 免打扰客户不产短信指令（由 reward 侧偏好过滤）。
- SC-103 同日多借据合并一条汇总提醒。

## 5. 假设与依赖

- 依赖 reward「提醒渠道分发」执行指令与偏好过滤。',1,'final','2026-11-20T14:22:11.192043Z');
INSERT INTO "app_flow_specs" VALUES(14,5,10,'# 系统需求规格：提醒渠道分发（reward）

**所属功能**：借据逾期提醒通知
**微服务**：reward
**文档状态**：定稿（v1）

## 1. 背景与目标

reward 承接提醒指令的渠道分发：解析客户渠道偏好（短信/推送/站内信/免打扰），
按偏好组合多渠道发送并回收送达回执；免打扰客户降级站内信。

## 2. 用户场景

- US-1 作为客户，我设置的渠道偏好被尊重——免打扰时不被短信打扰，但站内信可见。
- US-2 作为运营，我希望送达回执可统计，识别渠道失败率。

### 边界场景

- EC-1 渠道发送失败：同渠道重试 2 次后降级站内信并告警。
- EC-2 偏好为空：按渠道默认组合（M1 短信+推送）发送。

## 3. 功能需求

- FR-001 MUST 消费提醒指令并按 channel_prefs 解析渠道组合。
- FR-002 MUST 免打扰客户仅发站内信。
- FR-003 MUST 多渠道适配器（短信/推送/站内信）统一送达回执落库。
- FR-004 SHOULD 单指令分发 P99 < 3s。

### 关键实体与数据

- channel_prefs（customer_id × channel × enabled）。
- 送达回执表（指令号、渠道、状态、时间）。

## 4. 验收标准

- SC-101 M1 双渠道送达；免打扰仅站内信。
- SC-102 渠道失败重试 2 次后降级且告警。
- SC-103 送达回执可按日统计失败率。

## 5. 假设与依赖

- 依赖 loan「逾期分级提醒引擎」产出指令；渠道网关由既有三方通道承接。',1,'final','2026-11-20T14:22:11.192297Z');
INSERT INTO "app_flow_specs" VALUES(15,6,11,'# 系统需求规格：持仓收益聚合接口（wealth）

**所属功能**：理财持仓收益展示
**微服务**：wealth
**文档状态**：评审中（v1）

## 1. 背景与目标

持仓页从单一昨日收益数字升级为收益聚合：昨日/本周/本月收益 + 按产品拆解，
与账务日结口径一致。净值舍入精度统一 4 位（展示层再取 2 位），消除 2/4 位混用。

## 2. 用户场景

- US-1 作为理财客户，我在持仓页看到三档周期收益与产品拆解，数字与日结单一致。
- US-2 作为客户经理，向客户解释收益构成时按产品拆解逐项可核。

### 边界场景

- EC-1 在途份额（今日申购未确认）不计入当日收益（TBD：是否计入待产品定）。
- EC-2 无持仓客户返回空聚合而非报错。

## 3. 功能需求

- FR-001 MUST GET /api/v1/wealth/holdings/{customerId} 返回 yesterday/week/month 收益与产品拆解。
- FR-002 MUST 收益计算基于 holdings × nav_history，净值统一 4 位精度。
- FR-003 MUST 与账务日结口径对齐（日终重估后一致）。
- FR-004 SHOULD 聚合接口 P99 < 300ms（缓存命中）。

### 关键实体与数据

- holdings：持仓（customer_id、product_id、units）。
- nav_history：净值历史（product_id、nav_date、nav）。

## 4. 验收标准

- SC-101 三档收益与账务日结一致。
- SC-102 产品拆解合计等于总额。
- SC-103 在途份额不计入当日收益。

## 5. 假设与依赖

- 依赖净值缓存失效（同功能另一系统需求）保障净值新鲜度。',1,'reviewing','2026-11-20T14:22:11.199637Z');
INSERT INTO "app_flow_specs" VALUES(16,6,12,'# 系统需求规格：净值缓存失效（wealth）

**所属功能**：理财持仓收益展示
**微服务**：wealth
**文档状态**：评审中（v1）

## 1. 背景与目标

净值读缓存 wealth:nav:{product_id} TTL 600s；日终重估完成后批量删除当日 key，
保障「净值更新后 10 分钟内页面刷新」。回源读 nav_history 最新快照。

## 2. 用户场景

- US-1 作为理财客户，日终重估后 10 分钟内持仓页净值已是新值。
- US-2 作为运维，我希望缓存与库内净值有对账手段，防长期漂移。

### 边界场景

- EC-1 重估批量删除部分失败：失败 key 落补偿队列，TTL 自然过期兜底（≤10 分钟）。
- EC-2 回源期间并发请求：单飞（singleflight）合并回源。

## 3. 功能需求

- FR-001 MUST 净值读缓存 TTL 600s，回源读 nav_history 最新快照。
- FR-002 MUST 日终重估完成后批量删除当日涉及 key。
- FR-003 MUST 删除失败补偿（队列重试 + TTL 兜底）。
- FR-004 SHOULD 回源单飞合并并发。

### 关键实体与数据

- wealth:nav:{product_id}（string+json）。
- nav_history 为唯一事实源。

## 4. 验收标准

- SC-101 重估后 10 分钟内读到新净值。
- SC-102 缓存与库内净值每日对账一致。
- SC-103 回源并发被单飞合并。

## 5. 假设与依赖

- 依赖日终重估任务的完成事件作为失效触发。',1,'reviewing','2026-11-20T14:22:11.199894Z');
INSERT INTO "app_flow_specs" VALUES(17,7,13,'# 系统需求规格：展期规则引擎（loan）

**所属功能**：信贷还款计划展期
**微服务**：loan
**文档状态**：定稿（v1）

## 1. 背景与目标

借据支持还款计划展期：最多 2 次、每次 3 个月，展期费 = 剩余本金 × 0.3%；
展期后还款计划重排（期次/金额/到期日），无遗漏期次。

## 2. 用户场景

- US-1 作为贷款客户，我资金紧张时申请展期，试算页看到费用与新计划再确认。
- US-2 作为信贷运营，我希望展期次数与费率由引擎硬校验，杜绝超限展期。

### 边界场景

- EC-1 已展期 2 次的借据再次申请：直接拒绝（RULE_EXCEEDED）。
- EC-2 展期与当期逾期并存：须先结清逾期再展期。
- EC-3 展期确认与扣款并发：以借据行锁串行化。

## 3. 功能需求

- FR-001 MUST 展期规则校验（≤2 次、每次 3 个月、费率 0.3%）。
- FR-002 MUST 展期费试算与实收一致（保留 2 位）。
- FR-003 MUST 展期确认后 repayments 重排（期次/金额/到期日）事务内完成。
- FR-004 MUST 展期台账留痕（次数、费率、操作渠道）。

### 关键实体与数据

- loans：展期次数字段。
- repayments：重排目标（期次、金额、到期日）。

## 4. 验收标准

- SC-101 第三次展期被拒；费用试算=实收。
- SC-102 重排后期次无遗漏、到期日顺延正确。
- SC-103 逾期借据须先结清再展期。

## 5. 假设与依赖

- 展期成功事件驱动 payment 侧扣款日调整（其「展期扣款日调整」系统需求）。',1,'final','2026-11-20T14:22:11.20284Z');
INSERT INTO "app_flow_specs" VALUES(18,7,13,'# 系统需求规格：展期规则引擎（loan）

**所属功能**：信贷还款计划展期
**微服务**：loan
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：v1 定稿后评审意见——新增线上自主展期入口（FR-105，
> 柜面+App 双渠道）、重排增加宽限期 3 天（FR-103 调整）；费率与次数规则不变。

## 1. 背景与目标

借据支持还款计划展期：最多 2 次、每次 3 个月，展期费 = 剩余本金 × 0.3%；
展期后还款计划重排（期次/金额/到期日），无遗漏期次。

## 2. 用户场景

- US-1 作为贷款客户，我资金紧张时申请展期，试算页看到费用与新计划再确认。
- US-2 作为信贷运营，我希望展期次数与费率由引擎硬校验，杜绝超限展期。
- US-3 作为 App 用户，我希望不用跑柜面就能在线完成展期申请与确认（新增，v2）。

### 边界场景

- EC-1 已展期 2 次的借据再次申请：直接拒绝（RULE_EXCEEDED）。
- EC-2 展期与当期逾期并存：须先结清逾期再展期。
- EC-3 展期确认与扣款并发：以借据行锁串行化。
- EC-4 线上入口仅开放 M1 以内逾期借据（新增，v2）。

## 3. 功能需求

- FR-101 MUST 展期规则校验（≤2 次、每次 3 个月、费率 0.3%）。
- FR-102 MUST 展期费试算与实收一致（保留 2 位）。
- FR-103 MUST 展期确认后 repayments 重排（期次/金额/到期日 + 3 天宽限期）事务内完成（v2 调整）。
- FR-104 MUST 展期台账留痕（次数、费率、操作渠道）。
- FR-105 MUST App 线上展期申请/试算/确认入口，与柜面同规则（新增，v2）。

### 关键实体与数据

- loans：展期次数字段。
- repayments：重排目标（期次、金额、到期日、宽限期标志）。

## 4. 验收标准

- SC-101 第三次展期被拒；费用试算=实收。
- SC-102 重排后期次无遗漏、到期日顺延正确、宽限期 3 天生效（v2）。
- SC-103 逾期借据须先结清再展期。
- SC-104 线上与柜面展期同规则、台账同留痕（新增，v2）。

## 5. 假设与依赖

- 展期成功事件驱动 payment 侧扣款日调整（其「展期扣款日调整」系统需求）。',2,'reviewing','2026-11-20T14:22:11.202948Z');
INSERT INTO "app_flow_specs" VALUES(19,7,14,'# 系统需求规格：展期扣款日调整（payment）

**所属功能**：信贷还款计划展期
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

展期成功后代扣协议的扣款日同步调整：消费 loan.extension_granted 事件，更新
deduction_agreements.next_due_date 并通知渠道方，保证后续代扣按新计划日执行。

## 2. 用户场景

- US-1 作为贷款客户，展期后我的代扣日自动顺延，不需要去渠道方重新签约。
- US-2 作为渠道对接运维，我希望协议更新失败有补偿与告警，而不是静默漂移。

### 边界场景

- EC-1 渠道方同步失败：协议置 pending_sync，补偿重试 3 次，仍失败转人工。
- EC-2 事件重复投递：按 (loan_id, extension_seq) 幂等。

## 3. 功能需求

- FR-001 MUST 消费 loan.extension_granted 更新 deduction_agreements.next_due_date。
- FR-002 MUST 渠道方同步通知（新扣款日），失败补偿重试 3 次。
- FR-003 MUST 消费幂等（loan_id + extension_seq）。
- FR-004 MUST 协议调整留痕（旧值/新值/事件号）。

### 关键实体与数据

- deduction_agreements：代扣协议（next_due_date、sync 状态）。
- 事件流水：extension_seq 对账。

## 4. 验收标准

- SC-101 展期后首次代扣按新计划日执行。
- SC-102 渠道同步失败 3 次后转人工并告警。
- SC-103 重复事件不产生二次调整。

## 5. 假设与依赖

- 依赖 loan「展期规则引擎」发出 extension_granted 事件。',1,'final','2026-11-20T14:22:11.203179Z');
INSERT INTO "app_flow_specs" VALUES(20,7,14,'# 系统需求规格：展期扣款日调整（payment）

**所属功能**：信贷还款计划展期
**微服务**：payment
**文档状态**：评审中（v2 修订稿）

> 修订记录（v2，评审中）：与 loan v2 联动——宽限期 3 天语义同步到代扣（FR-103
> 调整）；新增渠道同步结果查询端点（FR-105）。

## 1. 背景与目标

展期成功后代扣协议的扣款日同步调整：消费 loan.extension_granted 事件，更新
deduction_agreements.next_due_date 并通知渠道方，保证后续代扣按新计划日执行。

## 2. 用户场景

- US-1 作为贷款客户，展期后我的代扣日自动顺延，不需要去渠道方重新签约。
- US-2 作为渠道对接运维，我希望协议更新失败有补偿与告警，而不是静默漂移。

### 边界场景

- EC-1 渠道方同步失败：协议置 pending_sync，补偿重试 3 次，仍失败转人工。
- EC-2 事件重复投递：按 (loan_id, extension_seq) 幂等。
- EC-3 宽限期内到账的扣款不视为逾期失败（新增，v2）。

## 3. 功能需求

- FR-101 MUST 消费 loan.extension_granted 更新 deduction_agreements.next_due_date。
- FR-102 MUST 渠道方同步通知（新扣款日），失败补偿重试 3 次。
- FR-103 MUST 宽限期（3 天）内的代扣尝试失败不标记违约，仅顺延重试（v2 调整）。
- FR-104 MUST 消费幂等（loan_id + extension_seq）与全量留痕（旧值/新值/事件号）。
- FR-105 MUST 提供渠道同步结果查询端点（按 loan_id 查 sync 状态与重试次数，新增 v2）。

### 关键实体与数据

- deduction_agreements：代扣协议（next_due_date、sync 状态、grace_flag）。
- 事件流水：extension_seq 对账。

## 4. 验收标准

- SC-101 展期后首次代扣按新计划日执行。
- SC-102 渠道同步失败 3 次后转人工并告警。
- SC-103 重复事件不产生二次调整。
- SC-104 宽限期内失败不违约、结果可查询（新增，v2）。

## 5. 假设与依赖

- 依赖 loan「展期规则引擎」发出 extension_granted 事件（含宽限期标志）。',2,'reviewing','2026-11-20T14:22:11.203269Z');
CREATE TABLE `app_flow_sprints` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`project_id` integer,`name` text,`start_date` text,`end_date` text);
INSERT INTO "app_flow_sprints" VALUES(1,'SP0001',1,'迭代 1 · 支付账务基线','2026-10-26','2026-11-08');
INSERT INTO "app_flow_sprints" VALUES(2,'SP0002',1,'迭代 2 · 财富信贷与体验','2026-11-16','2026-11-29');
CREATE TABLE `app_flow_system_requirements` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`repo_id` integer,`requirement_id` integer,`title` text,`description` text,`sort_order` integer,`created_by` text,`assignee_id` integer,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_flow_system_requirements" VALUES(1,'SR0001',1,1,0,'余额查询与缓存失效','core-banking 提供按账户 ID 的余额查询接口；支付落账成功后失效 core:balance 缓存。',1,'demo',0,'2026-11-20T14:22:11.171004Z','2026-11-20T14:22:11.171004Z');
INSERT INTO "app_flow_system_requirements" VALUES(2,'SR0002',2,3,7,'转账限额校验','payment 转账发起前校验单笔与日累计限额，超限转人工。',1,'demo',3,'2026-11-20T14:22:11.172867Z','2026-11-20T14:22:11.172867Z');
INSERT INTO "app_flow_system_requirements" VALUES(3,'SR0003',2,5,7,'超限人工审核','risk 接收超限事件落审核工单，审批结果回写支付。',2,'demo',3,'2026-11-20T14:22:11.172945Z','2026-11-20T14:22:11.172945Z');
INSERT INTO "app_flow_system_requirements" VALUES(4,'SR0004',2,2,8,'限额参数配置','customer 提供客户等级与限额参数配置，变更次日生效。',3,'demo',3,'2026-11-20T14:22:11.173016Z','2026-11-20T14:22:11.173016Z');
INSERT INTO "app_flow_system_requirements" VALUES(5,'SR0005',3,3,0,'支付前置人工复核拦截','payment 支付创建链路前置复核拦截，挂起与放行回调。',1,'demo',8,'2026-11-20T14:22:11.1804Z','2026-11-20T14:22:11.1804Z');
INSERT INTO "app_flow_system_requirements" VALUES(6,'SR0006',3,5,0,'复核工单流转与回调','risk 承接复核工单，审批结论回写 payment。',2,'demo',8,'2026-11-20T14:22:11.180676Z','2026-11-20T14:22:11.180676Z');
INSERT INTO "app_flow_system_requirements" VALUES(7,'SR0007',4,3,0,'对账文件生成任务','payment 侧对账文件生成与门户下载接口。',1,'demo',8,'2026-11-20T14:22:11.186359Z','2026-11-20T14:22:11.186359Z');
INSERT INTO "app_flow_system_requirements" VALUES(8,'SR0008',4,1,0,'对账差异标记与流水核对','core-banking 流水与渠道订单核对，差异落补单。',2,'demo',8,'2026-11-20T14:22:11.186615Z','2026-11-20T14:22:11.186615Z');
INSERT INTO "app_flow_system_requirements" VALUES(9,'SR0009',5,6,0,'逾期分级提醒引擎','loan 侧日批扫描逾期借据，产出分级提醒指令。',1,'demo',8,'2026-11-20T14:22:11.191924Z','2026-11-20T14:22:11.191924Z');
INSERT INTO "app_flow_system_requirements" VALUES(10,'SR0010',5,4,0,'提醒渠道分发','reward 侧渠道偏好解析与多渠道分发。',2,'demo',8,'2026-11-20T14:22:11.192199Z','2026-11-20T14:22:11.192199Z');
INSERT INTO "app_flow_system_requirements" VALUES(11,'SR0011',6,7,0,'持仓收益聚合接口','wealth 收益聚合接口与产品拆解。',1,'demo',8,'2026-11-20T14:22:11.199437Z','2026-11-20T14:22:11.199437Z');
INSERT INTO "app_flow_system_requirements" VALUES(12,'SR0012',6,7,0,'净值缓存失效','净值读缓存 600s + 日终重估主动失效。',2,'demo',8,'2026-11-20T14:22:11.199713Z','2026-11-20T14:22:11.199714Z');
INSERT INTO "app_flow_system_requirements" VALUES(13,'SR0013',7,6,0,'展期规则引擎','loan 展期规则校验、费用计算与计划重排。',1,'demo',8,'2026-11-20T14:22:11.202705Z','2026-11-20T14:22:11.202705Z');
INSERT INTO "app_flow_system_requirements" VALUES(14,'SR0014',7,3,0,'展期扣款日调整','payment 代扣协议扣款日同步更新。',2,'demo',8,'2026-11-20T14:22:11.203069Z','2026-11-20T14:22:11.203069Z');
INSERT INTO "app_flow_system_requirements" VALUES(15,'SR0015',13,2,0,'收款人名单核验','customer 收款人档案与白名单核验。',1,'demo',8,'2026-11-20T14:22:11.21929Z','2026-11-20T14:22:11.21929Z');
INSERT INTO "app_flow_system_requirements" VALUES(16,'SR0016',13,5,0,'制裁名单筛查接入','risk 制裁名单服务接入与命中拦截。',2,'demo',8,'2026-11-20T14:22:11.21941Z','2026-11-20T14:22:11.21941Z');
CREATE TABLE `app_kb_archives` (`id` integer PRIMARY KEY AUTOINCREMENT,`source_type` text,`source_id` integer,`feature_id` integer,`title` text,`content` text,`checksum` text,`embedder_ver` text,`indexed_at` datetime,`created_at` datetime);
INSERT INTO "app_kb_archives" VALUES(1,'final_spec',1,1,'[对公账户余额查询] spec 定稿 v1','# 系统需求规格：余额查询与缓存失效（core-banking）

**所属功能**：对公账户余额查询
**来源需求**：PRD「对公账户余额查询」§功能要求 1/2
**微服务**：core-banking
**文档状态**：定稿（v1）

## 1. 背景与目标

对公客户在网银与柜面查询实时余额，当前余额读路径直连账务库，缓存命中率低，
高峰期 P99 已接近 500ms。本系统需求将余额查询收敛为 core-banking 的标准读接口，
并引入短 TTL 缓存与支付落账联动失效，使 P99 稳定在 200ms 以内。

## 2. 用户场景

- US-1 作为对公客户，我在网银查看账户余额时，希望 1 秒内看到与账务一致的数字，以便安排当日资金头寸。
- US-2 作为柜员，我在为客户办理业务时查询余额，希望结果标注币种与冻结金额，避免口头换算出错。
- US-3 作为运维值班，我希望余额接口有独立监控与降级开关，缓存故障时能一键回源直查。

### 边界场景

- EC-1 支付落账与缓存删除之间存在至多 1s 窗口，期间读到旧余额属可接受语义（与 PRD 验收一致）。
- EC-2 多币种账户按账户主币种返回，不做跨币种折算。
- EC-3 账户被全额冻结（holds 覆盖余额）时仍返回余额与可用额两个字段，由调用方决定展示。

## 3. 功能需求

- FR-001 MUST 提供 GET /api/v1/accounts/{id}/balance，返回 balance、currency、available_balance、held_amount，P99 < 200ms。
- FR-002 MUST 余额读缓存 key 为 core:balance:{account_id}，TTL 300s，string+json 序列化。
- FR-003 MUST 支付 saga 落账成功后删除对应缓存 key（补偿顺序：先落账、后删 key，与复式记账事务同批提交删除指令）。
- FR-004 MUST 每次查询写审计日志（账户、渠道、耗时、命中标记），保留 180 天。
- FR-005 SHOULD 缓存组件故障时自动降级为直查账务库并告警，接口不整体不可用。
- FR-006 MUST 币种集合遵循 currency 枚举（CNY/USD/HKD 起步可扩展），未知币种账户返回 ENUM_INVALID。

### 关键实体

- accounts：余额快照来源（balance 为主账余额）。
- ledger_entries：复式记账流水，冲正写反向分录；余额以流水累计值与快照对账。
- holds：在途冻结，available_balance = balance - Σ placed 冻结额。

## 4. 接口契约

### GET /api/v1/accounts/{id}/balance

| 参数 | 位置 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- | --- |
| id | path | string | 是 | 账户号 |

响应（200）：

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

错误码：ACCOUNT_NOT_FOUND（404）、ENUM_INVALID（422）。

## 5. 数据与缓存设计

| 缓存 key | TTL | 结构 | 失效触发 |
| --- | --- | --- | --- |
| core:balance:{account_id} | 300s | string(json) | 支付落账成功后主动删除 |

- 回源路径：accounts 快照 + holds 聚合，单账户 QPS 上限按 1000 设计（PRD 非功能）。
- 缓存删除失败时重试 3 次并落补偿队列，不阻塞 saga 主流程。

## 6. 验收标准

- SC-101 缓存命中与回源直查结果一致（含 available_balance 口径）。
- SC-102 支付成功后 1s 内余额刷新（旧值窗口 ≤1s）。
- SC-103 1000 QPS 压测下 P99 < 200ms，无降级。
- SC-104 每次查询可在审计日志检索到对应记录。

## 7. 假设与依赖

- 依赖 payment 的 saga 落账事件（先落账后失效的顺序约束）。
- 假设柜面与网银共用本接口，渠道差异由网关层补充请求头。
- TBD（沿自 PRD）：失效通道采用 binlog 推送还是双删，待架构评审；当前按同步删除+补偿实现。','8963b8d445b660643926a5d01d8e418e197775ff5f0651d5a2f83423e160ba31','local-v1','2026-11-20T14:22:11.172171Z','2026-11-20T14:22:11.171528Z');
INSERT INTO "app_kb_archives" VALUES(2,'release_pkg',1,1,'[对公账户余额查询] 发布 v1.0.0','Feature: 对公账户余额查询 发布 v1.0.0。余额查询接口上线，缓存 300s，支付成功即时失效。

恢复上一版本；按发布单反向执行。

## 用例执行
- 通过 0
- 失败 0
','49ac585336518b948c137cd476fae42dea5c08df541b3b32b99c5f34c6d26b73','local-v1',NULL,'2026-11-20T22:22:11.172209+08:00');
INSERT INTO "app_kb_archives" VALUES(3,'final_spec',5,3,'[大额支付人工复核] spec 定稿 v1','# 系统需求规格：支付前置人工复核拦截（payment）

**所属功能**：大额支付人工复核
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

单笔 50 万以上的支付按监管要求必须留痕复核。支付创建链路前置拦截：金额达标即落
复核工单并挂起扣账，复核结论回调后续跑或终止 saga。门槛可配置（big_payment_review_threshold），
默认 500,000。

## 2. 用户场景

- US-1 作为支付客户，我的大额支付进入人工复核时希望明确看到「复核中」状态与预计时限，而不是超时报错。
- US-2 作为复核员，我希望工单自动携带金额、渠道、收款方摘要，免去人工翻查支付单。

### 边界场景

- EC-1 恰好等于门槛金额（50 万整）触发复核（含等值）。
- EC-2 复核期间支付单挂起超 30 分钟（SLA）自动升级，不自动终止。
- EC-3 重复回调幂等：同一工单第二次 approve/reject 只留痕不重放 saga。

## 3. 功能需求

- FR-001 MUST POST /api/v1/payments 金额 ≥ 门槛值时置 status=review 并生成复核工单。
- FR-002 MUST 复核回调 approve 后从断点续跑 saga；reject 终止并通知客户。
- FR-003 MUST 工单号幂等，重复结论只留痕。
- FR-004 SHOULD 拦截切面 P99 < 10ms。

### 关键实体与数据

- payments：支付单状态机新增 review 态。
- review_orders（跨服务共管）：工单号、SLA、状态；payment 侧只写挂起与回调字段。

## 4. 验收标准

- SC-101 50 万整额触发工单且支付挂起；49.9 万直接放行。
- SC-102 复核拒绝后支付终止并通知。
- SC-103 重复回调不产生二次扣账。

## 5. 假设与依赖

- 依赖 risk 承接工单流转（其「复核工单流转」系统需求）。
- 假设门槛调整低频，走配置发布即可。','cdd39467924cbddc1736e20cf6d3166f4c5d33bebd9d3b6990cfa6e6258cfd32','local-v1','2026-11-20T14:22:11.184954Z','2026-11-20T14:22:11.184381Z');
INSERT INTO "app_kb_archives" VALUES(4,'final_spec',6,3,'[大额支付人工复核] spec 定稿 v1','# 系统需求规格：复核工单流转（risk）

**所属功能**：大额支付人工复核
**微服务**：risk
**文档状态**：定稿（v1）

## 1. 背景与目标

risk 承接大额支付复核工单：消费 payment.review_requested 事件落单，复核员给出
approve/reject 结论回调 payment；SLA 30 分钟，超时升级值班经理（升级渠道沿用工单
系统既有机制，电话或 IM 由值班侧自选）。

## 2. 用户场景

- US-1 作为复核员，我在复核队列按剩余 SLA 排序处理工单，一次看到金额、渠道、收款方摘要。
- US-2 作为值班经理，我希望超时工单自动升级到我，而不是静默过期。

### 边界场景

- EC-1 事件重复投递按 (payment_id, attempt) 幂等。
- EC-2 结论回调 payment 失败：工单置 callback_pending，补偿重试 5 次后人工介入。

## 3. 功能需求

- FR-001 MUST 消费 payment.review_requested 落 review_orders（快照齐备）。
- FR-002 MUST 结论 approve/reject 回调 payment 并落 authorizations。
- FR-003 MUST 工单 30 分钟未决自动升级（事件 + 队列置顶标记）。
- FR-004 MUST 消费与结论全链路留痕（操作人、时间、备注）。

### 关键实体与数据

- review_orders：状态机 open → decided → callback_done。
- authorizations：结论留痕（decision、操作人、时间、备注）。

## 4. 验收标准

- SC-101 事件 100% 落单，重复事件不重复建单。
- SC-102 结论正确驱动支付续跑/终止。
- SC-103 超时工单 30 分钟整点升级且可见。

## 5. 假设与依赖

- 依赖 payment 的事件契约与回调端点；升级通道沿用工单系统值班机制。','0b5c2d757948aee5063d16356833ac7e0b907007b8e2adee6eac8cb8284cedd6','local-v1','2026-11-20T14:22:11.185513Z','2026-11-20T14:22:11.185007Z');
INSERT INTO "app_kb_archives" VALUES(5,'release_pkg',3,3,'[大额支付人工复核] 发布 v1.2.0','Feature: 大额支付人工复核 发布 v1.2.0。50 万门槛拦截、复核工单 SLA 上线。

关闭 big_payment_review_enabled 开关直连扣账；工单数据保留。

## 用例执行
- 通过 3
- 失败 0
','f71d9222e487e0866a6d8226d83439ed63af0ca31b2fc5439157c95379dd8deb','local-v1','2026-11-20T14:22:11.185757Z','2026-11-20T14:22:11.185567Z');
INSERT INTO "app_kb_archives" VALUES(6,'final_spec',7,4,'[商户收单对账单下载] spec 定稿 v1','# 系统需求规格：对账文件生成（payment）

**所属功能**：商户收单对账单下载
**微服务**：payment
**文档状态**：定稿（v1）

## 1. 背景与目标

商户日对账文件由邮件改自助下载：每日 07:00 前生成 T+1 商户维度 CSV（含差异标记
列），商户门户按日期拉取与重拉；差异行自动打标并联动 core-banking 补单。

## 2. 用户场景

- US-1 作为商户财务，我每天 07:00 后在门户下载昨日对账 CSV，差异行一眼可辨。
- US-2 作为运营，我希望文件生成失败自动告警并支持按日期重跑。

### 边界场景

- EC-1 当日无交易：仍生成仅含表头的空文件（可下载）。
- EC-2 重拉按日期幂等：同日期重复下载返回同一文件签名。

## 3. 功能需求

- FR-001 MUST 日批聚合商户交易生成 CSV，截止每日 07:00。
- FR-002 MUST GET /api/v1/merchants/{id}/statements?date= 返回下载签名 URL。
- FR-003 MUST 差异行携带 diff 标记列（amount_missing / amount_mismatch）。
- FR-004 MUST 生成失败告警并支持按日期重跑（幂等覆盖）。

### 关键实体与数据

- 商户交易聚合（payments × merchants）。
- 对账文件落对象存储，签名 URL 有效期 15 分钟。

## 4. 验收标准

- SC-101 07:00 前文件可下载；差异行 100% 打标。
- SC-102 同日期重拉内容一致。
- SC-103 空交易日仍有表头文件。

## 5. 假设与依赖

- 差异判定依赖 core-banking「对账差异标记与流水核对」的核对结论回流。','f3a926b72fcdec1ba62c4ebb93a23510f5d5c7ebc049e19ee284abc3ba2d7fe8','local-v1','2026-11-20T14:22:11.190353Z','2026-11-20T14:22:11.189626Z');
INSERT INTO "app_kb_archives" VALUES(7,'final_spec',8,4,'[商户收单对账单下载] spec 定稿 v1','# 系统需求规格：对账差异标记与流水核对（core-banking）

**所属功能**：商户收单对账单下载
**微服务**：core-banking
**文档状态**：定稿（v1）

## 1. 背景与目标

渠道订单与账务流水逐笔核对：channel_orders × ledger_entries 对账，差异行落
reconcile_diffs（amount_missing / amount_mismatch）并生成补单单据，结论回流 payment
写入对账文件差异列。

## 2. 用户场景

- US-1 作为账务运营，我希望差异自动分类（缺账/金额不符）并生成补单草稿，我只做确认。
- US-2 作为商户客服，处理投诉时我能按日期查到差异明细与补单状态。

### 边界场景

- EC-1 跨日到账的渠道订单：归属按渠道完成日核对，T+1 夜批覆盖 T+2 上午补核。
- EC-2 差一分钱的金额不符：按最小记账单位比较，不做容差抹零。

## 3. 功能需求

- FR-001 MUST 渠道订单 × ledger_entries 逐笔核对，输出差异分类。
- FR-002 MUST 差异落 reconcile_diffs 并生成补单草据（待人工确认）。
- FR-003 MUST 差异结论回流 payment（差异列数据源）。
- FR-004 SHOULD 单日百万笔内 03:00 前完成核对。

### 关键实体与数据

- reconcile_diffs（diff_type、金额、两侧单号、补单状态）。
- 补单单据：草据 → 确认 → 入账，确认后写 ledger_entries 反向/正向分录。

## 4. 验收标准

- SC-101 差一分钱的金额不符 100% 打标 amount_mismatch。
- SC-102 缺账行生成补单草据并可确认入账。
- SC-103 差异明细按日期可查。

## 5. 假设与依赖

- 依赖 payment 提供渠道订单完成数据；补单入账走既有分录通道。','7e817070b0b507ab3594f369b1c2d395cb218355b62bfc2288d7e064bf08e4f6','local-v1','2026-11-20T14:22:11.19108Z','2026-11-20T14:22:11.190502Z');
INSERT INTO "app_kb_archives" VALUES(8,'release_pkg',4,4,'[商户收单对账单下载] 发布 v1.3.0','Feature: 商户收单对账单下载 发布 v1.3.0。T+1 对账文件 + 差异自动标记。

停用对账文件定时任务；门户下载入口下线。

## 用例执行
- 通过 2
- 失败 0
','18f8c75e2a23976b9d0781fc01d44bc338cf9b022c21fcb963c7013c34113a6b','local-v1','2026-11-20T14:22:11.191329Z','2026-11-20T14:22:11.191137Z');
INSERT INTO "app_kb_archives" VALUES(9,'final_spec',9,5,'[借据逾期提醒通知] spec 定稿 v1','# 系统需求规格：逾期分级提醒引擎（loan）

**所属功能**：借据逾期提醒通知
**微服务**：loan
**文档状态**：定稿（v1）

## 1. 背景与目标

逾期借据从 T+3 统一短信升级为 M1/M3 分级提醒：日批扫描 overdue 借据，按等级组装
提醒指令（M1 短信+推送、M3 加欠费明细与还款入口），M1 当日 10:00 前送达。

## 2. 用户场景

- US-1 作为逾期客户，我在 M1 期收到温和提醒（短信+推送），M3 期收到含欠费明细与还款入口的提醒。
- US-2 作为催收运营，我希望提醒指令产出可回溯（谁在何时被什么渠道触达）。

### 边界场景

- EC-1 同一借据同日只发一轮提醒，多借据合并为一条汇总。
- EC-2 借据当日结清：当日批扫描排除，不产生提醒。

## 3. 功能需求

- FR-001 MUST 日批扫描 overdue 借据并按 M1/M3 组装分级提醒指令。
- FR-002 MUST M1 提醒当日 10:00 前产出指令；M3 附欠费明细与还款链接。
- FR-003 MUST 提醒产出落 remind_logs（借据、等级、渠道组合、指令号）。
- FR-004 MUST 扫描游标可重跑（overdue_batches 语义）。

### 关键实体与数据

- loans/repayments：逾期等级判定来源（M1/M3 口径沿 overdue_level 枚举）。
- loan:overdue:{due_date}：扫描集合缓存；remind_logs 留痕。

## 4. 验收标准

- SC-101 M1 双渠道指令 10:00 前产出；M3 含明细与链接。
- SC-102 免打扰客户不产短信指令（由 reward 侧偏好过滤）。
- SC-103 同日多借据合并一条汇总提醒。

## 5. 假设与依赖

- 依赖 reward「提醒渠道分发」执行指令与偏好过滤。','b860960b71b73abb7be75aa407ed5a164826fe6e8b49ba2f1572de5c22da01a1','local-v1','2026-11-20T14:22:11.196287Z','2026-11-20T14:22:11.19572Z');
INSERT INTO "app_kb_archives" VALUES(10,'final_spec',10,5,'[借据逾期提醒通知] spec 定稿 v1','# 系统需求规格：提醒渠道分发（reward）

**所属功能**：借据逾期提醒通知
**微服务**：reward
**文档状态**：定稿（v1）

## 1. 背景与目标

reward 承接提醒指令的渠道分发：解析客户渠道偏好（短信/推送/站内信/免打扰），
按偏好组合多渠道发送并回收送达回执；免打扰客户降级站内信。

## 2. 用户场景

- US-1 作为客户，我设置的渠道偏好被尊重——免打扰时不被短信打扰，但站内信可见。
- US-2 作为运营，我希望送达回执可统计，识别渠道失败率。

### 边界场景

- EC-1 渠道发送失败：同渠道重试 2 次后降级站内信并告警。
- EC-2 偏好为空：按渠道默认组合（M1 短信+推送）发送。

## 3. 功能需求

- FR-001 MUST 消费提醒指令并按 channel_prefs 解析渠道组合。
- FR-002 MUST 免打扰客户仅发站内信。
- FR-003 MUST 多渠道适配器（短信/推送/站内信）统一送达回执落库。
- FR-004 SHOULD 单指令分发 P99 < 3s。

### 关键实体与数据

- channel_prefs（customer_id × channel × enabled）。
- 送达回执表（指令号、渠道、状态、时间）。

## 4. 验收标准

- SC-101 M1 双渠道送达；免打扰仅站内信。
- SC-102 渠道失败重试 2 次后降级且告警。
- SC-103 送达回执可按日统计失败率。

## 5. 假设与依赖

- 依赖 loan「逾期分级提醒引擎」产出指令；渠道网关由既有三方通道承接。','f8376af084514874ec119eb9b6f063be11b2ba0ea3409748dc1daaf4e50d4d5f','local-v1','2026-11-20T14:22:11.19739Z','2026-11-20T14:22:11.196365Z');
INSERT INTO "app_kb_archives" VALUES(11,'release_pkg',5,5,'[借据逾期提醒通知] 发布 v2.0.0','Feature: 借据逾期提醒通知 发布 v2.0.0。M1/M3 分级提醒、渠道偏好。

关闭分级提醒任务，回退 T+3 统一短信。

## 用例执行
- 通过 3
- 失败 0
','56b76fc4e987d9695b7842addd46ae604407e85146c96fcc2e9df59cb88b5651','local-v1','2026-11-20T14:22:11.197925Z','2026-11-20T14:22:11.197545Z');
CREATE TABLE `app_kb_docs` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`kind` text,`content` text,`created_at` datetime);
INSERT INTO "app_kb_docs" VALUES(1,1,'SUMMARY','# core-banking 结构摘要

## 目录概览

- `internal/domain`：3 个文件
- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/core-banking`：1 个文件
','2026-11-20T14:22:11.137834Z');
INSERT INTO "app_kb_docs" VALUES(2,1,'ARCHITECTURE','# core-banking 架构推断

## 入口推断

- `cmd/core-banking/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','2026-11-20T14:22:11.143577Z');
INSERT INTO "app_kb_docs" VALUES(3,1,'FILE_INDEX','# 文件索引

- `README.md`（132 bytes）
- `cmd/core-banking/main.go`（193 bytes）
- `go.mod`（35 bytes）
- `internal/domain/account.go`（186 bytes）
- `internal/domain/hold.go`（215 bytes）
- `internal/domain/ledger.go`（210 bytes）
- `internal/service/balance_query.go`（158 bytes）
- `internal/service/posting.go`（154 bytes）
','2026-11-20T14:22:11.144082Z');
INSERT INTO "app_kb_docs" VALUES(4,1,'README','# core-banking

核心账务：活期/定存、复式记账、余额、过账/冲正、资金冻结（hold/place/release/capture）

- 文件总数：8
- 总体积：1.3 KB
- 默认分支：main

## 语言构成

- Go：6 个文件
- Markdown：1 个文件
- 其他：1 个文件
','2026-11-20T14:22:11.144331Z');
INSERT INTO "app_kb_docs" VALUES(5,2,'README','# customer

客户中心：客户信息、账户关系、KYC、gRPC 查询服务

- 文件总数：6
- 总体积：0.7 KB
- 默认分支：main

## 语言构成

- Go：4 个文件
- Markdown：1 个文件
- 其他：1 个文件
','2026-11-20T14:22:11.145033Z');
INSERT INTO "app_kb_docs" VALUES(6,2,'SUMMARY','# customer 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/customer`：1 个文件
- `internal/domain`：1 个文件
','2026-11-20T14:22:11.14522Z');
INSERT INTO "app_kb_docs" VALUES(7,2,'ARCHITECTURE','# customer 架构推断

## 入口推断

- `cmd/customer/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','2026-11-20T14:22:11.145389Z');
INSERT INTO "app_kb_docs" VALUES(8,2,'FILE_INDEX','# 文件索引

- `README.md`（81 bytes）
- `cmd/customer/main.go`（142 bytes）
- `go.mod`（31 bytes）
- `internal/domain/customer.go`（205 bytes）
- `internal/service/customer_reader.go`（133 bytes）
- `internal/service/kyc.go`（87 bytes）
','2026-11-20T14:22:11.145558Z');
INSERT INTO "app_kb_docs" VALUES(9,3,'ARCHITECTURE','# payment 架构推断

## 入口推断

- `cmd/payment/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','2026-11-20T14:22:11.146228Z');
INSERT INTO "app_kb_docs" VALUES(10,3,'FILE_INDEX','# 文件索引

- `README.md`（101 bytes）
- `cmd/payment/main.go`（162 bytes）
- `go.mod`（30 bytes）
- `internal/domain/merchant.go`（123 bytes）
- `internal/domain/payment.go`（299 bytes）
- `internal/service/authorize.go`（138 bytes）
- `internal/service/reconciliation.go`（149 bytes）
- `internal/service/saga.go`（136 bytes）
','2026-11-20T14:22:11.146405Z');
INSERT INTO "app_kb_docs" VALUES(11,3,'README','# payment

支付：转账、商户、消费、durable 支付工作流引擎（saga 前向+补偿）

- 文件总数：8
- 总体积：1.1 KB
- 默认分支：main

## 语言构成

- Go：6 个文件
- Markdown：1 个文件
- 其他：1 个文件
','2026-11-20T14:22:11.146575Z');
INSERT INTO "app_kb_docs" VALUES(12,3,'SUMMARY','# payment 结构摘要

## 目录概览

- `internal/service`：3 个文件
- `(根目录)`：2 个文件
- `internal/domain`：2 个文件
- `cmd/payment`：1 个文件
','2026-11-20T14:22:11.146744Z');
INSERT INTO "app_kb_docs" VALUES(13,4,'README','# reward

权益：积分、优惠券、活动

- 文件总数：5
- 总体积：0.4 KB
- 默认分支：main

## 语言构成

- Go：3 个文件
- Markdown：1 个文件
- 其他：1 个文件
','2026-11-20T14:22:11.147247Z');
INSERT INTO "app_kb_docs" VALUES(14,4,'SUMMARY','# reward 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `cmd/reward`：1 个文件
- `internal/domain`：1 个文件
- `internal/service`：1 个文件
','2026-11-20T14:22:11.147412Z');
INSERT INTO "app_kb_docs" VALUES(15,4,'ARCHITECTURE','# reward 架构推断

## 入口推断

- `cmd/reward/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','2026-11-20T14:22:11.147719Z');
INSERT INTO "app_kb_docs" VALUES(16,4,'FILE_INDEX','# 文件索引

- `README.md`（47 bytes）
- `cmd/reward/main.go`（108 bytes）
- `go.mod`（29 bytes）
- `internal/domain/points.go`（140 bytes）
- `internal/service/earning.go`（121 bytes）
','2026-11-20T14:22:11.14795Z');
INSERT INTO "app_kb_docs" VALUES(17,5,'README','# risk

风控：规则、事件、黑名单、支付授权（authorize/void）

- 文件总数：6
- 总体积：0.7 KB
- 默认分支：main

## 语言构成

- Go：4 个文件
- Markdown：1 个文件
- 其他：1 个文件
','2026-11-20T14:22:11.148672Z');
INSERT INTO "app_kb_docs" VALUES(18,5,'SUMMARY','# risk 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/risk`：1 个文件
- `internal/domain`：1 个文件
','2026-11-20T14:22:11.148897Z');
INSERT INTO "app_kb_docs" VALUES(19,5,'ARCHITECTURE','# risk 架构推断

## 入口推断

- `cmd/risk/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','2026-11-20T14:22:11.149074Z');
INSERT INTO "app_kb_docs" VALUES(20,5,'FILE_INDEX','# 文件索引

- `README.md`（80 bytes）
- `cmd/risk/main.go`（141 bytes）
- `go.mod`（27 bytes）
- `internal/domain/rule.go`（151 bytes）
- `internal/service/authorization.go`（132 bytes）
- `internal/service/scoring.go`（164 bytes）
','2026-11-20T14:22:11.149249Z');
INSERT INTO "app_kb_docs" VALUES(21,6,'README','# loan

信贷：借据、还款、逾期、余额快照

- 文件总数：7
- 总体积：0.8 KB
- 默认分支：main

## 语言构成

- Go：5 个文件
- Markdown：1 个文件
- 其他：1 个文件
','2026-11-20T14:22:11.14984Z');
INSERT INTO "app_kb_docs" VALUES(22,6,'SUMMARY','# loan 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/domain`：2 个文件
- `internal/service`：2 个文件
- `cmd/loan`：1 个文件
','2026-11-20T14:22:11.150025Z');
INSERT INTO "app_kb_docs" VALUES(23,6,'ARCHITECTURE','# loan 架构推断

## 入口推断

- `cmd/loan/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','2026-11-20T14:22:11.150192Z');
INSERT INTO "app_kb_docs" VALUES(24,6,'FILE_INDEX','# 文件索引

- `README.md`（57 bytes）
- `cmd/loan/main.go`（118 bytes）
- `go.mod`（27 bytes）
- `internal/domain/loan.go`（192 bytes）
- `internal/domain/repayment.go`（152 bytes）
- `internal/service/approval.go`（121 bytes）
- `internal/service/overdue.go`（140 bytes）
','2026-11-20T14:22:11.150359Z');
INSERT INTO "app_kb_docs" VALUES(25,7,'README','# wealth

财富：产品、净值、持仓、订单、收益

- 文件总数：6
- 总体积：0.6 KB
- 默认分支：main

## 语言构成

- Go：4 个文件
- Markdown：1 个文件
- 其他：1 个文件
','2026-11-20T14:22:11.15083Z');
INSERT INTO "app_kb_docs" VALUES(26,7,'SUMMARY','# wealth 结构摘要

## 目录概览

- `(根目录)`：2 个文件
- `internal/service`：2 个文件
- `cmd/wealth`：1 个文件
- `internal/domain`：1 个文件
','2026-11-20T14:22:11.150995Z');
INSERT INTO "app_kb_docs" VALUES(27,7,'ARCHITECTURE','# wealth 架构推断

## 入口推断

- `cmd/wealth/main.go`

## 模块清单

- `go.mod`

## 分层建议

基于目录结构：internal / cmd
','2026-11-20T14:22:11.151298Z');
INSERT INTO "app_kb_docs" VALUES(28,7,'FILE_INDEX','# 文件索引

- `README.md`（62 bytes）
- `cmd/wealth/main.go`（123 bytes）
- `go.mod`（29 bytes）
- `internal/domain/holding.go`（180 bytes）
- `internal/service/order.go`（110 bytes）
- `internal/service/pricing.go`（154 bytes）
','2026-11-20T14:22:11.1515Z');
CREATE TABLE `app_material_databases` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`repo_id` integer,`name` text,`db_type` text,`dsn_enc` text,`created_at` datetime);
INSERT INTO "app_material_databases" VALUES(1,'DB0001',1,'core_db','sqlite','wv/CZSnySxCCBVUncxsQvEV7ZxifP0oH2/TU4O2YCrmIPf0L81vWIUX8z7c1mWUxu0gmYqHbZ/lM3lox2CGwhtNcUgYfkSi22RvC4foJ53UQ8TDZ5LhmvORwjrY3ZoaJoXqVPvQNdICgfLjU38Wa31JpOpQ6kqrwQOFzVGA=','2026-11-20T14:22:11.159253Z');
INSERT INTO "app_material_databases" VALUES(2,'DB0002',2,'cust_db','sqlite','3u46R8z04o0eCENVuKTYbu3wcP5VnbX+rO/sTqZL9+PpxD95EbJxn9y1WDxWJmsMZUySlgtvdr6gyU+nomKYJiZgETQ+etHHooJj5ozi7oGZJRz6uErsJzileAXP+LNItw2kCB4i0xPH285ibweq4DxVEtqQuR0uMjHQ9rE=','2026-11-20T14:22:11.160165Z');
INSERT INTO "app_material_databases" VALUES(3,'DB0003',3,'pay_db','sqlite','oPeTxCEr8n8celjf9svkRuOwp0SxneWyvcL0FWVg51JX1ySHQjNyQu9NOFmaOG9DOrdLhVu7+aaqlFjj7+tV39emZuQtwDX/xENdhkih08KO72kDR5jynZ3was+iRkMu1OVml4qMbCw3bP4yUW1/ZnbqUd5H5PISl2khVQ==','2026-11-20T14:22:11.161082Z');
INSERT INTO "app_material_databases" VALUES(4,'DB0004',5,'risk_db','sqlite','iQF0lB+O9Q+S3gpFq8mItSPOjZc60ma4PPrFo/91G+rZMbiJRM+oEo+j73SEUMfL6V957IClJDheMjcePX+0XYbgCS2o/V85JojNZuivecO1JYWa71Z2fgwp6m/C+DAqNp1NIMZM+Vy5ItsxWK1V7GvX7bj2GCJLNtVazXk=','2026-11-20T14:22:11.162239Z');
INSERT INTO "app_material_databases" VALUES(5,'DB0005',6,'loan_db','sqlite','Tf3MX0mdCJ4aJXmlE2NNUL8KDr8Rn2mTnLkfP7wGpIWZb3ou/Km2l7GgRx2045rda0dqwVpTyCLgdd53dYzNoiqcYUQtZdZd6XS+Zp7R+Dc3L39vhW/fj9smF7sumDJ0TW1W7QUsQP9i6YIRrYgi18bSBbFHsl4zAY7D9BY=','2026-11-20T14:22:11.163555Z');
INSERT INTO "app_material_databases" VALUES(6,'DB0006',4,'reward_db','sqlite','RXdce3hCcRqIaBlbVj0JCFhPAlHqGD9YukV4epZ2xaDuPKG6m18+4ttIfRChmWAYJQYulmHRyJdUX6yOl/PiRaQze1rqQMKD30XL/E4hwV6i4I//s7984noil97OJbqbbkZUKwJSiU93Ou+WtxHZlybAaP1QLQucffHfOxbuQA==','2026-11-20T14:22:11.164456Z');
INSERT INTO "app_material_databases" VALUES(7,'DB0007',7,'wealth_db','sqlite','Q5gup7zNHmZlVtq5Nh+VjYZIhwY+xKUjYvXR8WH+Zry6rRVH2M7VDbv0A1Re/mdEx925kqSl33kC4/oyO114RqzXXiZkjWtL6VmkQgwluEZh3LQljuURHEkgUlz+CmTn7XsW6Thdkgky6b2vp57wDs/wTtswfqy21IAgQhjUlA==','2026-11-20T14:22:11.165106Z');
CREATE TABLE `app_material_perception_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`kinds` text,`status` text,`result` text,`batch_id` integer,`created_at` datetime,`started_at` datetime,`finished_at` datetime);
INSERT INTO "app_material_perception_tasks" VALUES(1,7,'enum,database','done','{"drafts":{"database":[7],"enum":[7]},"kinds":"enum,database","model_calls":6,"repo_id":7,"tool_calls":14}',0,'2026-11-02T10:00:00Z','2026-11-02T10:00:00Z','2026-11-02T10:00:00Z');
INSERT INTO "app_material_perception_tasks" VALUES(2,1,'enum,database','done','{"drafts":{"database":[1],"enum":[1,2]},"kinds":"enum,database","model_calls":6,"repo_id":1,"tool_calls":14}',0,'2026-11-02T10:00:00Z','2026-11-02T10:00:00Z','2026-11-02T10:00:00Z');
INSERT INTO "app_material_perception_tasks" VALUES(3,2,'enum,database','done','{"drafts":{"database":[2],"enum":[4]},"kinds":"enum,database","model_calls":6,"repo_id":2,"tool_calls":14}',0,'2026-11-02T10:00:00Z','2026-11-02T10:00:00Z','2026-11-02T10:00:00Z');
INSERT INTO "app_material_perception_tasks" VALUES(4,3,'enum,database','done','{"drafts":{"database":[3],"enum":[3,8]},"kinds":"enum,database","model_calls":6,"repo_id":3,"tool_calls":14}',0,'2026-11-02T10:00:00Z','2026-11-02T10:00:00Z','2026-11-02T10:00:00Z');
INSERT INTO "app_material_perception_tasks" VALUES(5,4,'enum,database','done','{"drafts":{"database":[6]},"kinds":"enum,database","model_calls":6,"repo_id":4,"tool_calls":14}',0,'2026-11-02T10:00:00Z','2026-11-02T10:00:00Z','2026-11-02T10:00:00Z');
INSERT INTO "app_material_perception_tasks" VALUES(6,5,'enum,database','done','{"drafts":{"database":[4],"enum":[5]},"kinds":"enum,database","model_calls":6,"repo_id":5,"tool_calls":14}',0,'2026-11-02T10:00:00Z','2026-11-02T10:00:00Z','2026-11-02T10:00:00Z');
INSERT INTO "app_material_perception_tasks" VALUES(7,6,'enum,database','done','{"drafts":{"database":[5],"enum":[6,9]},"kinds":"enum,database","model_calls":6,"repo_id":6,"tool_calls":14}',0,'2026-11-02T10:00:00Z','2026-11-02T10:00:00Z','2026-11-02T10:00:00Z');
CREATE TABLE `app_material_probes` (`id` integer PRIMARY KEY AUTOINCREMENT,`kind` text,`name` text,`path` text,`version` text,`detail_json` text,`discovered_at` datetime);
CREATE TABLE `app_material_repo_calls` (`from_repo_id` integer,`to_repo_id` integer,`kind` text,`note` text,PRIMARY KEY (`from_repo_id`,`to_repo_id`,`kind`));
INSERT INTO "app_material_repo_calls" VALUES(2,1,'grpc','CustomerQueryService 只读查询');
INSERT INTO "app_material_repo_calls" VALUES(3,1,'grpc','AccountQueryService 余额/冻结查询');
INSERT INTO "app_material_repo_calls" VALUES(3,2,'grpc','CustomerReader 客户校验');
INSERT INTO "app_material_repo_calls" VALUES(3,5,'mq','bank.commands 支付授权（saga forward）');
INSERT INTO "app_material_repo_calls" VALUES(3,1,'mq','bank.commands saga 前向 + 冲正补偿');
INSERT INTO "app_material_repo_calls" VALUES(4,2,'grpc','CustomerReader');
INSERT INTO "app_material_repo_calls" VALUES(4,3,'mq','bank.events payment.completed 消费');
INSERT INTO "app_material_repo_calls" VALUES(5,2,'grpc','CustomerReader 黑名单/评分');
INSERT INTO "app_material_repo_calls" VALUES(5,3,'mq','bank.events risk.* 结果事件');
INSERT INTO "app_material_repo_calls" VALUES(6,2,'grpc','CustomerReader');
INSERT INTO "app_material_repo_calls" VALUES(7,2,'grpc','CustomerReader');
INSERT INTO "app_material_repo_calls" VALUES(1,3,'mq','bank.events core.* 结果事件');
CREATE TABLE `app_material_repo_files` (`repo_id` integer,`path` text,`size` integer,`content_hash` text,PRIMARY KEY (`repo_id`,`path`));
INSERT INTO "app_material_repo_files" VALUES(1,'README.md',132,'d14c644c');
INSERT INTO "app_material_repo_files" VALUES(1,'cmd/core-banking/main.go',193,'de961bea');
INSERT INTO "app_material_repo_files" VALUES(1,'go.mod',35,'6e618695');
INSERT INTO "app_material_repo_files" VALUES(1,'internal/domain/account.go',186,'f8ff95e1');
INSERT INTO "app_material_repo_files" VALUES(1,'internal/domain/hold.go',215,'12192a66');
INSERT INTO "app_material_repo_files" VALUES(1,'internal/domain/ledger.go',210,'2e922be0');
INSERT INTO "app_material_repo_files" VALUES(1,'internal/service/balance_query.go',158,'ae13b1a5');
INSERT INTO "app_material_repo_files" VALUES(1,'internal/service/posting.go',154,'409bc924');
INSERT INTO "app_material_repo_files" VALUES(2,'README.md',81,'ef35aa7a');
INSERT INTO "app_material_repo_files" VALUES(2,'cmd/customer/main.go',142,'5736ddc6');
INSERT INTO "app_material_repo_files" VALUES(2,'go.mod',31,'7d85ab8e');
INSERT INTO "app_material_repo_files" VALUES(2,'internal/domain/customer.go',205,'fef81b02');
INSERT INTO "app_material_repo_files" VALUES(2,'internal/service/customer_reader.go',133,'c0cfde12');
INSERT INTO "app_material_repo_files" VALUES(2,'internal/service/kyc.go',87,'9846810e');
INSERT INTO "app_material_repo_files" VALUES(3,'README.md',101,'a0452128');
INSERT INTO "app_material_repo_files" VALUES(3,'cmd/payment/main.go',162,'285b0fe5');
INSERT INTO "app_material_repo_files" VALUES(3,'go.mod',30,'a69228d3');
INSERT INTO "app_material_repo_files" VALUES(3,'internal/domain/merchant.go',123,'b8c8f754');
INSERT INTO "app_material_repo_files" VALUES(3,'internal/domain/payment.go',299,'8be72361');
INSERT INTO "app_material_repo_files" VALUES(3,'internal/service/authorize.go',138,'4a505f8f');
INSERT INTO "app_material_repo_files" VALUES(3,'internal/service/reconciliation.go',149,'12c19e24');
INSERT INTO "app_material_repo_files" VALUES(3,'internal/service/saga.go',136,'abcd0575');
INSERT INTO "app_material_repo_files" VALUES(4,'README.md',47,'f257c26f');
INSERT INTO "app_material_repo_files" VALUES(4,'cmd/reward/main.go',108,'da93cfab');
INSERT INTO "app_material_repo_files" VALUES(4,'go.mod',29,'1e8afc8f');
INSERT INTO "app_material_repo_files" VALUES(4,'internal/domain/points.go',140,'73fc5f0b');
INSERT INTO "app_material_repo_files" VALUES(4,'internal/service/earning.go',121,'3f5ce617');
INSERT INTO "app_material_repo_files" VALUES(5,'README.md',80,'cac34880');
INSERT INTO "app_material_repo_files" VALUES(5,'cmd/risk/main.go',141,'17b52b07');
INSERT INTO "app_material_repo_files" VALUES(5,'go.mod',27,'119ec0e4');
INSERT INTO "app_material_repo_files" VALUES(5,'internal/domain/rule.go',151,'281536b6');
INSERT INTO "app_material_repo_files" VALUES(5,'internal/service/authorization.go',132,'48ec7715');
INSERT INTO "app_material_repo_files" VALUES(5,'internal/service/scoring.go',164,'00a44bd5');
INSERT INTO "app_material_repo_files" VALUES(6,'README.md',57,'672678e1');
INSERT INTO "app_material_repo_files" VALUES(6,'cmd/loan/main.go',118,'0569c848');
INSERT INTO "app_material_repo_files" VALUES(6,'go.mod',27,'6df1b734');
INSERT INTO "app_material_repo_files" VALUES(6,'internal/domain/loan.go',192,'dbc63237');
INSERT INTO "app_material_repo_files" VALUES(6,'internal/domain/repayment.go',152,'0f8ae8c6');
INSERT INTO "app_material_repo_files" VALUES(6,'internal/service/approval.go',121,'6307c0d4');
INSERT INTO "app_material_repo_files" VALUES(6,'internal/service/overdue.go',140,'c892ed45');
INSERT INTO "app_material_repo_files" VALUES(7,'README.md',62,'62d553cf');
INSERT INTO "app_material_repo_files" VALUES(7,'cmd/wealth/main.go',123,'94563fd6');
INSERT INTO "app_material_repo_files" VALUES(7,'go.mod',29,'7a4c82e7');
INSERT INTO "app_material_repo_files" VALUES(7,'internal/domain/holding.go',180,'fe1220c4');
INSERT INTO "app_material_repo_files" VALUES(7,'internal/service/order.go',110,'0e0bbd32');
INSERT INTO "app_material_repo_files" VALUES(7,'internal/service/pricing.go',154,'dc096032');
CREATE TABLE `app_material_repo_groups` (`repo_id` integer,`group_id` integer,PRIMARY KEY (`repo_id`,`group_id`));
INSERT INTO "app_material_repo_groups" VALUES(1,2);
INSERT INTO "app_material_repo_groups" VALUES(2,6);
INSERT INTO "app_material_repo_groups" VALUES(3,1);
INSERT INTO "app_material_repo_groups" VALUES(4,5);
INSERT INTO "app_material_repo_groups" VALUES(5,4);
INSERT INTO "app_material_repo_groups" VALUES(6,3);
INSERT INTO "app_material_repo_groups" VALUES(7,7);
CREATE TABLE `app_material_repos` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`project_id` integer,`name` text,`url` text,`local_path` text,`last_head` text,`token_enc` text,`branch_strategy` text,`default_branch` text DEFAULT "main",`description` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_material_repos" VALUES(1,'RP0001',1,'core-banking','{{SENTIA_IT_HOME}}/demo-repos/core-banking','','','','trunk-based','main','核心账务：活期/定存、复式记账、余额、过账/冲正、资金冻结（hold/place/release/capture）','2026-11-20T14:22:11.103192Z','2026-11-20T14:22:11.103192Z');
INSERT INTO "app_material_repos" VALUES(2,'RP0002',1,'customer','{{SENTIA_IT_HOME}}/demo-repos/customer','','','','trunk-based','main','客户中心：客户信息、账户关系、KYC、gRPC 查询服务','2026-11-20T14:22:11.108282Z','2026-11-20T14:22:11.108282Z');
INSERT INTO "app_material_repos" VALUES(3,'RP0003',1,'payment','{{SENTIA_IT_HOME}}/demo-repos/payment','','','','trunk-based','main','支付：转账、商户、消费、durable 支付工作流引擎（saga 前向+补偿）','2026-11-20T14:22:11.112601Z','2026-11-20T14:22:11.112601Z');
INSERT INTO "app_material_repos" VALUES(4,'RP0004',1,'reward','{{SENTIA_IT_HOME}}/demo-repos/reward','','','','trunk-based','main','权益：积分、优惠券、活动','2026-11-20T14:22:11.117409Z','2026-11-20T14:22:11.117409Z');
INSERT INTO "app_material_repos" VALUES(5,'RP0005',1,'risk','{{SENTIA_IT_HOME}}/demo-repos/risk','','','','trunk-based','main','风控：规则、事件、黑名单、支付授权（authorize/void）','2026-11-20T14:22:11.123303Z','2026-11-20T14:22:11.123303Z');
INSERT INTO "app_material_repos" VALUES(6,'RP0006',1,'loan','{{SENTIA_IT_HOME}}/demo-repos/loan','','','','trunk-based','main','信贷：借据、还款、逾期、余额快照','2026-11-20T14:22:11.128055Z','2026-11-20T14:22:11.128055Z');
INSERT INTO "app_material_repos" VALUES(7,'RP0007',1,'wealth','{{SENTIA_IT_HOME}}/demo-repos/wealth','','','','trunk-based','main','财富：产品、净值、持仓、订单、收益','2026-11-20T14:22:11.132776Z','2026-11-20T14:22:11.132776Z');
CREATE TABLE `app_material_schema_diffs` (`id` integer PRIMARY KEY AUTOINCREMENT,`database_id` integer,`from_version` integer,`to_version` integer,`diff_json` text,`created_at` datetime);
CREATE TABLE `app_material_schema_snapshots` (`id` integer PRIMARY KEY AUTOINCREMENT,`database_id` integer,`version` integer,`schema_json` text,`created_at` datetime);
CREATE TABLE `app_org_project_members` (`project_id` integer,`user_id` integer,`role` text DEFAULT "member",`lead_group` text NOT NULL DEFAULT "",PRIMARY KEY (`project_id`,`user_id`),CONSTRAINT `fk_app_org_project_members_user` FOREIGN KEY (`user_id`) REFERENCES `sys_auth_users`(`id`));
INSERT INTO "app_org_project_members" VALUES(1,3,'maintainer','development');
INSERT INTO "app_org_project_members" VALUES(1,6,'maintainer','');
INSERT INTO "app_org_project_members" VALUES(1,4,'member','testing');
INSERT INTO "app_org_project_members" VALUES(1,5,'member','operations');
INSERT INTO "app_org_project_members" VALUES(1,8,'member','');
INSERT INTO "app_org_project_members" VALUES(1,9,'member','');
INSERT INTO "app_org_project_members" VALUES(1,2,'owner','product');
CREATE TABLE `app_org_projects` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`name` text,`description` text,`group_name` text,`start_date` text,`end_date` text,`created_at` datetime);
INSERT INTO "app_org_projects" VALUES(1,'P0001','Jiade 银行微缩系统','预置 7 微服务银行系统，演示 Sentia 感知一家公司','development','','','2026-11-20T14:22:10.737312Z');
CREATE TABLE `app_quality_defect_comments` (`id` integer PRIMARY KEY AUTOINCREMENT,`defect_id` integer,`author_id` integer,`author` text,`body` text,`attachments` text,`edited` numeric,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_quality_defect_comments" VALUES(1,3,8,'王浩然','当日累计窗口跨零点重置的边界问题，修复中。','',0,'2026-11-20T14:22:11.223913Z','2026-11-20T14:22:11.223913Z');
INSERT INTO "app_quality_defect_comments" VALUES(2,4,8,'王浩然','千分位分隔符解析错误，已修复待验证。','',0,'2026-11-20T14:22:11.224366Z','2026-11-20T14:22:11.224366Z');
INSERT INTO "app_quality_defect_comments" VALUES(3,5,9,'陈思远','回归通过，关闭。','',0,'2026-11-20T14:22:11.224932Z','2026-11-20T14:22:11.224932Z');
INSERT INTO "app_quality_defect_comments" VALUES(4,6,8,'王浩然','重估窗口 23:50-00:10 属正常批处理，退回注册人确认。','',0,'2026-11-20T14:22:11.225326Z','2026-11-20T14:22:11.225326Z');
INSERT INTO "app_quality_defect_comments" VALUES(5,7,9,'陈思远','与短信平台确认，渠道侧已修复。','',0,'2026-11-20T14:22:11.225968Z','2026-11-20T14:22:11.225968Z');
CREATE TABLE `app_quality_defect_events` (`id` integer PRIMARY KEY AUTOINCREMENT,`defect_id` integer,`from_status` text,`to_status` text,`actor` text,`note` text,`at` datetime);
INSERT INTO "app_quality_defect_events" VALUES(1,3,'open','in_progress','demo','','2026-11-20T14:22:11.2238Z');
INSERT INTO "app_quality_defect_events" VALUES(2,4,'open','in_progress','demo','','2026-11-20T14:22:11.22411Z');
INSERT INTO "app_quality_defect_events" VALUES(3,4,'in_progress','fixed','demo','','2026-11-20T14:22:11.224259Z');
INSERT INTO "app_quality_defect_events" VALUES(4,5,'open','in_progress','demo','','2026-11-20T14:22:11.224547Z');
INSERT INTO "app_quality_defect_events" VALUES(5,5,'in_progress','fixed','demo','','2026-11-20T14:22:11.224686Z');
INSERT INTO "app_quality_defect_events" VALUES(6,5,'fixed','verified','demo','','2026-11-20T14:22:11.22483Z');
INSERT INTO "app_quality_defect_events" VALUES(7,6,'open','rejected','demo','','2026-11-20T14:22:11.22511Z');
INSERT INTO "app_quality_defect_events" VALUES(8,7,'open','wont_fix','demo','','2026-11-20T14:22:11.225828Z');
CREATE TABLE `app_quality_defects` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`title` text,`severity` text,`status` text DEFAULT "open",`source` text,`feature_id` integer,`repo_id` integer,`description` text,`preconditions` text,`steps` text,`expected` text,`pipeline_run_id` integer,`test_case_id` integer,`assignee_id` integer,`reject_reason` text,`created_by` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "app_quality_defects" VALUES(1,'DF0001','支付回调重复入账','blocker','open','manual',8,3,'演示种子缺陷：支付回调重复入账','-','-','-',0,0,8,'','陈思远','2026-11-17T10:00:00Z','2026-11-17T10:00:00Z');
INSERT INTO "app_quality_defects" VALUES(2,'DF0002','余额多币种小数位显示不一致','minor','open','manual',1,1,'演示种子缺陷：余额多币种小数位显示不一致','-','-','-',0,0,0,'','陈思远','2026-11-18T10:00:00Z','2026-11-18T10:00:00Z');
INSERT INTO "app_quality_defects" VALUES(3,'DF0003','限额校验误拦日累计未超限转账','major','in_progress','manual',2,3,'演示种子缺陷：限额校验误拦日累计未超限转账','-','-','-',0,0,8,'','吴倩文','2026-11-19T10:00:00Z','2026-11-19T10:00:00Z');
INSERT INTO "app_quality_defects" VALUES(4,'DF0004','对账单 CSV 金额列错位','major','fixed','manual',4,3,'演示种子缺陷：对账单 CSV 金额列错位','-','-','-',0,0,8,'','陈思远','2026-11-17T10:00:00Z','2026-11-17T10:00:00Z');
INSERT INTO "app_quality_defects" VALUES(5,'DF0005','KYC 材料重复提交未幂等','minor','verified','manual',13,2,'演示种子缺陷：KYC 材料重复提交未幂等','-','-','-',0,0,8,'','陈思远','2026-11-18T10:00:00Z','2026-11-18T10:00:00Z');
INSERT INTO "app_quality_defects" VALUES(6,'DF0006','持仓收益夜间重估金额跳变','major','rejected','manual',6,7,'演示种子缺陷：持仓收益夜间重估金额跳变','-','-','-',0,0,0,'预期行为：日终重估窗口内收益滚动刷新，非缺陷；建议在页面加时间戳说明。','陈思远','2026-11-19T10:00:00Z','2026-11-19T10:00:00Z');
INSERT INTO "app_quality_defects" VALUES(7,'DF0007','积分过期提醒短信重复两条','minor','wont_fix','manual',10,4,'演示种子缺陷：积分过期提醒短信重复两条','-','-','-',0,0,0,'渠道侧重试机制导致，短信平台已修复重试策略，本系统不修。','吴倩文','2026-11-17T10:00:00Z','2026-11-17T10:00:00Z');
INSERT INTO "app_quality_defects" VALUES(8,'DF0008','结清证明金额大小写不一致','major','open','manual',9,6,'演示种子缺陷：结清证明金额大小写不一致','-','-','-',0,0,0,'','陈思远','2026-11-18T10:00:00Z','2026-11-18T10:00:00Z');
CREATE TABLE `app_quality_test_cases` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`requirement_id` integer,`system_requirement_id` integer,`title` text,`preconditions` text,`steps` text,`expected` text,`env_runtime` text,`result` text,`created_at` datetime);
INSERT INTO "app_quality_test_cases" VALUES(1,'TC0001',2,7,2,'[P1][US1] 转账限额校验 — 单笔未超限放行','Given 客户单笔限额 50 万','When 转账 30 万','Then 转账正常发起','预发','pass','2026-11-20T14:22:11.17377Z');
INSERT INTO "app_quality_test_cases" VALUES(2,'TC0002',2,7,2,'[P2][US1] 转账限额校验 — 单笔超限转人工','Given 客户单笔限额 50 万','When 转账 60 万','Then 生成人工审核工单，支付挂起','预发','pass','2026-11-20T14:22:11.173858Z');
INSERT INTO "app_quality_test_cases" VALUES(3,'TC0003',2,7,3,'[P1][US1] 超限人工审核 — 拒绝后终止支付','Given 存在待审核超限工单','When 审核员拒绝','Then 支付终止并通知客户','预发','pass','2026-11-20T14:22:11.17393Z');
INSERT INTO "app_quality_test_cases" VALUES(4,'TC0004',2,8,4,'[P1][US2] 限额参数配置 — 变更次日生效','Given 金卡客户日累计限额 100 万','When 调整为 200 万当日转账','Then 当日仍按 100 万校验，次日按 200 万','预发','pass','2026-11-20T14:22:11.174859Z');
INSERT INTO "app_quality_test_cases" VALUES(5,'TC0005',2,8,4,'[P2][US2] 限额参数配置 — 等级缺失回退默认','Given 客户等级字段为空','When 查询限额','Then 回退普通客户默认限额并告警','预发','','2026-11-20T14:22:11.175046Z');
INSERT INTO "app_quality_test_cases" VALUES(6,'TC0006',3,0,6,'[P1][US1] 大额支付人工复核 — 50 万整额触发工单','Given 客户单笔无免复核额度','When 支付 50 万','Then 生成复核工单且支付挂起','预发','pass','2026-11-20T14:22:11.180954Z');
INSERT INTO "app_quality_test_cases" VALUES(7,'TC0007',3,0,6,'[P2][US1] 大额支付人工复核 — 复核拒绝终止支付','Given 存在待复核工单','When 复核员拒绝','Then 支付终止并通知客户','预发','pass','2026-11-20T14:22:11.18103Z');
INSERT INTO "app_quality_test_cases" VALUES(8,'TC0008',3,0,6,'[P1][US1] 大额支付人工复核 — 49.9 万直接放行','Given 客户普通等级','When 支付 49.9 万','Then 不生成工单，支付直连扣账','预发','pass','2026-11-20T14:22:11.181098Z');
INSERT INTO "app_quality_test_cases" VALUES(9,'TC0009',4,0,8,'[P1][US1] 商户对账单 — T+1 文件按日生成','Given 昨日有交易','When 日批执行','Then 07:00 前生成 CSV 可下载','预发','pass','2026-11-20T14:22:11.186859Z');
INSERT INTO "app_quality_test_cases" VALUES(10,'TC0010',4,0,8,'[P1][US1] 商户对账单 — 金额不一致行打标','Given 渠道金额与账务金额差 1 分','When 对账执行','Then 该行 amount_mismatch 打标并生成补单','预发','pass','2026-11-20T14:22:11.186932Z');
INSERT INTO "app_quality_test_cases" VALUES(11,'TC0011',5,0,10,'[P1][US1] 逾期提醒 — M1 短信+推送双渠道','Given 借据逾期 5 天且未设偏好','When 日批执行','Then 短信与推送各一条','预发','pass','2026-11-20T14:22:11.192443Z');
INSERT INTO "app_quality_test_cases" VALUES(12,'TC0012',5,0,10,'[P1][US1] 逾期提醒 — M3 含欠费明细','Given 借据逾期 95 天','When 日批执行','Then 提醒含欠费明细与还款链接','预发','pass','2026-11-20T14:22:11.192605Z');
INSERT INTO "app_quality_test_cases" VALUES(13,'TC0013',5,0,10,'[P2][US2] 逾期提醒 — 免打扰降级站内信','Given 客户设免打扰','When 日批执行','Then 不发短信，仅站内信','预发','','2026-11-20T14:22:11.192708Z');
INSERT INTO "app_quality_test_cases" VALUES(14,'TC0014',8,0,0,'[P1][US1] 失败码治理 — 标准码映射查询','Given 字典已配置','When 查询渠道码 BAL_003','Then 返回标准码 BALANCE_INSUFFICIENT 与文案','预发','','2026-11-20T14:22:11.207614Z');
INSERT INTO "app_quality_test_cases" VALUES(15,'TC0015',8,0,0,'[P2][US1] 失败码治理 — 未映射码降级','Given 渠道新增未知码','When 查询该码','Then 返回「其他」并触发告警','预发','','2026-11-20T14:22:11.207696Z');
INSERT INTO "app_quality_test_cases" VALUES(16,'TC0016',8,0,0,'[P1][US2] 失败码治理 — 商户侧文案输出','Given 商户拉取支付结果','When 结果含失败码','Then 响应携带可读文案字段','预发','','2026-11-20T14:22:11.207768Z');
CREATE TABLE `knot_apis` (`id` integer PRIMARY KEY AUTOINCREMENT,`group_id` integer NOT NULL,`name` text NOT NULL,`endpoint` text NOT NULL,`method` varchar(10),`type` text NOT NULL,`order` integer DEFAULT 0,`note` text,`created_at` integer,`updated_at` integer,CONSTRAINT `fk_knot_groups_apis` FOREIGN KEY (`group_id`) REFERENCES `knot_groups`(`id`) ON DELETE CASCADE);
INSERT INTO "knot_apis" VALUES(1,1,'网关路由转发','/api/v1/**','ANY','HTTP',0,'分组: 网关
统一入口，按路径前缀路由到下游服务。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(2,2,'查询余额','/api/v1/accounts/{id}/balance','GET','HTTP',1,'分组: 账户
查询账户余额，支持多币种。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(3,2,'账户开户','/api/v1/accounts','POST','HTTP',2,'分组: 账户
对公/对私账户开户。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(4,2,'冻结账户','/api/v1/accounts/{id}/freeze','POST','HTTP',3,'分组: 账户
风控命中后冻结账户。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(5,1,'创建支付单','/api/v1/payments','POST','HTTP',4,'分组: 支付
收单主流程。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(6,1,'支付回调','/api/v1/payments/callback','POST','HTTP',5,'分组: 支付/回调
渠道回调，幂等处理。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(7,3,'贷款申请','/api/v1/loans','POST','HTTP',6,'分组: 贷款
贷款申请受理，TBD 额度上限待确认。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(8,3,'贷款审批','/api/v1/loans/{id}/approve','POST','HTTP',7,'分组: 贷款
审批流，调用风控评分。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(9,4,'风控评分','/api/v1/risk/score','POST','HTTP',8,'分组: 风控
实时评分，RPC 供贷款/支付调用。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(10,4,'黑名单检查','/api/v1/risk/blacklist','POST','HTTP',9,'分组: 风控
名单筛查。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(11,5,'积分发放','/api/v1/notifications','POST','HTTP',10,'分组: 通知
异步通知下发。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(12,6,'客户详情','/api/v1/customers/{id}','GET','HTTP',11,'分组: 客户
客户 360 视图。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(13,6,'KYC 提交','/api/v1/customers/{id}/kyc','POST','HTTP',12,'分组: 客户
KYC 材料提交与核验。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(14,7,'理财产品列表','/api/v1/wealth/products','GET','HTTP',20,'分组: 理财
在售理财产品分页列表，含风险等级与期限。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(15,7,'持仓查询','/api/v1/wealth/holdings/{customerId}','GET','HTTP',21,'分组: 理财
客户持仓与昨日收益聚合。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(16,7,'申赎下单','/api/v1/wealth/orders','POST','HTTP',22,'分组: 理财
申购/赎回下单，T+1 确认。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(17,7,'最新净值','/api/v1/wealth/nav/{productId}','GET','HTTP',23,'分组: 理财
产品最新单位净值与累计净值。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(18,3,'还款计划查询','/api/v1/loans/{id}/repayment-schedule','GET','HTTP',24,'分组: 贷款
借据还款计划（期次/应还/剩余）。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(19,3,'提前还款','/api/v1/loans/{id}/repay','POST','HTTP',25,'分组: 贷款
提前还款试算与提交。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(20,3,'结清证明开具','/api/v1/loans/{id}/settlement-certificate','GET','HTTP',26,'分组: 贷款
结清后自动开具 PDF 证明（电子签）。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(21,1,'行内转账','/api/v1/transfers','POST','HTTP',27,'分组: 转账
行内转账发起，限额校验前置。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(22,1,'支付单状态查询','/api/v1/payments/{id}','GET','HTTP',28,'分组: 支付
支付单状态与失败原因码。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(23,1,'商户对账单下载','/api/v1/merchants/{id}/statements','GET','HTTP',29,'分组: 对账
T+1 商户对账单文件下载。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(24,6,'风险测评提交','/api/v1/customers/{id}/risk-assessment','PUT','HTTP',30,'分组: 客户
测评问卷提交，问卷版本化。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(25,6,'客户限额查询','/api/v1/customers/{id}/limits','GET','HTTP',31,'分组: 客户
客户等级 × 限额类型查询。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(26,4,'风控事件上报','/api/v1/risk/events','POST','HTTP',32,'分组: 风控
业务侧风控事件上报（异步评审）。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(27,4,'规则列表','/api/v1/risk/rules','GET','HTTP',33,'分组: 风控
风控规则分页列表（启用态过滤）。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(28,2,'账户流水查询','/api/v1/accounts/{id}/statements','GET','HTTP',34,'分组: 账户
月度账户流水分页（借贷方向）。',1795184531,1795184531);
INSERT INTO "knot_apis" VALUES(29,5,'积分余额查询','/api/v1/rewards/points/{customerId}','GET','HTTP',35,'分组: 权益
积分余额与最近过期批次。',1795184531,1795184531);
CREATE TABLE `knot_groups` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text NOT NULL,`order` integer DEFAULT 0,`created_at` integer,`updated_at` integer,CONSTRAINT `uni_knot_groups_name` UNIQUE (`name`));
INSERT INTO "knot_groups" VALUES(1,'payment',0,1795184531,1795184531);
INSERT INTO "knot_groups" VALUES(2,'core-banking',1,1795184531,1795184531);
INSERT INTO "knot_groups" VALUES(3,'loan',2,1795184531,1795184531);
INSERT INTO "knot_groups" VALUES(4,'risk',3,1795184531,1795184531);
INSERT INTO "knot_groups" VALUES(5,'reward',4,1795184531,1795184531);
INSERT INTO "knot_groups" VALUES(6,'customer',5,1795184531,1795184531);
INSERT INTO "knot_groups" VALUES(7,'wealth',6,1795184531,1795184531);
CREATE TABLE `knot_parameters` (`id` integer PRIMARY KEY AUTOINCREMENT,`api_id` integer NOT NULL,`parent_id` integer,`name` text NOT NULL,`type` text NOT NULL,`description` text,`required` numeric DEFAULT false,`param_type` text NOT NULL,`order` integer NOT NULL,`created_at` integer,`updated_at` integer,CONSTRAINT `fk_knot_parameters_children` FOREIGN KEY (`parent_id`) REFERENCES `knot_parameters`(`id`),CONSTRAINT `fk_knot_apis_parameters` FOREIGN KEY (`api_id`) REFERENCES `knot_apis`(`id`) ON DELETE CASCADE);
INSERT INTO "knot_parameters" VALUES(1,1,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(2,1,1,'path','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(3,1,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(4,2,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(5,2,4,'currency','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(6,2,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(7,2,6,'balance','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(8,2,6,'currency','string',NULL,0,'response',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(9,3,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(10,3,9,'customer_id','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(11,3,9,'type','string',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(12,3,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(13,3,12,'account_id','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(14,4,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(15,4,14,'reason','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(16,4,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(17,5,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(18,5,17,'account_id','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(19,5,17,'amount','string',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(20,5,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(21,5,20,'payment_id','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(22,6,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(23,6,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(24,7,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(25,7,24,'amount','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(26,7,24,'customer_id','string',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(27,7,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(28,7,27,'loan_id','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(29,8,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(30,8,29,'decision','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(31,8,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(32,9,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(33,9,32,'customer_id','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(34,9,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(35,9,34,'score','number',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(36,10,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(37,10,36,'id_card','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(38,10,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(39,10,38,'hit','boolean',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(40,11,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(41,11,40,'channel','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(42,11,40,'content','string',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(43,11,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(44,12,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(45,12,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(46,12,45,'kyc_status','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(47,12,45,'name','string',NULL,0,'response',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(48,13,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(49,13,48,'materials','array',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(50,13,49,'item','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(51,13,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(52,14,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(53,14,52,'risk_level','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(54,14,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(55,14,54,'items','array',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(56,15,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(57,15,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(58,15,57,'total_units','number',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(59,15,57,'yesterday_profit','string',NULL,0,'response',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(60,16,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(61,16,60,'amount','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(62,16,60,'direction','string',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(63,16,60,'product_id','string',NULL,0,'request',2,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(64,16,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(65,16,64,'order_id','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(66,17,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(67,17,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(68,17,67,'cumulative_nav','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(69,17,67,'nav','string',NULL,0,'response',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(70,18,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(71,18,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(72,18,71,'schedule','array',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(73,19,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(74,19,73,'amount','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(75,19,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(76,19,75,'fee','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(77,20,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(78,20,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(79,20,78,'certificate_url','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(80,21,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(81,21,80,'amount','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(82,21,80,'from_account','string',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(83,21,80,'to_account','string',NULL,0,'request',2,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(84,21,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(85,21,84,'transfer_id','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(86,22,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(87,22,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(88,22,87,'fail_code','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(89,22,87,'status','string',NULL,0,'response',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(90,23,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(91,23,90,'date','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(92,23,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(93,23,92,'file_url','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(94,24,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(95,24,94,'answers','array',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(96,24,94,'version','string',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(97,24,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(98,24,97,'level','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(99,25,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(100,25,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(101,25,100,'daily_limit','string',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(102,25,100,'single_limit','string',NULL,0,'response',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(103,26,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(104,26,103,'kind','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(105,26,103,'payload','object',NULL,0,'request',1,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(106,26,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(107,27,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(108,27,107,'enabled','boolean',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(109,27,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(110,27,109,'items','array',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(111,28,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(112,28,111,'month','string',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(113,28,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(114,28,113,'entries','array',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(115,29,NULL,'body','object',NULL,0,'request',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(116,29,NULL,'body','object',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(117,29,116,'balance','number',NULL,0,'response',0,1795184531,1795184531);
INSERT INTO "knot_parameters" VALUES(118,29,116,'expiring','number',NULL,0,'response',1,1795184531,1795184531);
CREATE TABLE `sys_auth_sessions` (`token` text,`user_id` integer,`created_at` datetime,`expires_at` datetime,PRIMARY KEY (`token`));
CREATE TABLE `sys_auth_users` (`id` integer PRIMARY KEY AUTOINCREMENT,`email` text,`name` text,`password_hash` text,`is_admin` numeric,`credential_state` text DEFAULT "normal",`initial_password` text,`active_group` text DEFAULT "产品",`created_at` datetime);
INSERT INTO "sys_auth_users" VALUES(1,'admin@sentia.local','系统管理员','$2a$10$Nv9FRY.mdKTowI0G3si4memG20D21PPKOYvdzgHv8BKT2CPQPDisq',1,'normal','','product','2026-11-20T14:22:10.736261Z');
INSERT INTO "sys_auth_users" VALUES(2,'pm@jiade.demo','林晓岚','$2a$10$wUWqDZlRwPmDf5p/OSbpYeDTMVLKdIBLffCKaLb0i/k.KsCVxnF52',0,'normal','','product','2026-11-20T14:22:10.782172Z');
INSERT INTO "sys_auth_users" VALUES(3,'dev@jiade.demo','周明远','$2a$10$WDsltb7t9m7G34PI5W2pWOE76p.R.eErx7v2sc09Ku0KZhwNVyW0.',0,'normal','','development','2026-11-20T14:22:10.826726Z');
INSERT INTO "sys_auth_users" VALUES(4,'qa@jiade.demo','吴倩文','$2a$10$1ffmuMTdOTLIUpdQRUS4u.LsgWLEWuWqdy7nz6Y7joc7JjNBaW18C',0,'normal','','testing','2026-11-20T14:22:10.871863Z');
INSERT INTO "sys_auth_users" VALUES(5,'ops@jiade.demo','郑凯','$2a$10$TQIkQC8PcmWe6l9aF.IL.uDtgJmwZxeCMgI7Ee2AvU6hEeE8iqSNu',0,'normal','','operations','2026-11-20T14:22:10.919177Z');
INSERT INTO "sys_auth_users" VALUES(6,'arch@jiade.demo','沈立群','$2a$10$CaTFQW7ztOdyiCMXXPqGLeGk/euQbWanQUBONp4pT7tHsImi95tD2',0,'normal','','architect','2026-11-20T14:22:10.964082Z');
INSERT INTO "sys_auth_users" VALUES(7,'padmin@jiade.demo','方雨桐','$2a$10$ldZrh.Oqu7.YmCB2hSlAyOkSu7Xm2bRT8mnlC9Ojv7wXOK/Gq4vly',0,'normal','','project_admin','2026-11-20T14:22:11.008907Z');
INSERT INTO "sys_auth_users" VALUES(8,'dev2@jiade.demo','王浩然','$2a$10$6GiE3H2uz/jMpQb0GsiPi.U/pV1bFfGAsV3mRdgaWkaDPKJBNn2Fm',0,'normal','','development','2026-11-20T14:22:11.054115Z');
INSERT INTO "sys_auth_users" VALUES(9,'qa2@jiade.demo','陈思远','$2a$10$guBi.MoTb2GbaM6ycSDY.u/.wkCNwJviH6/ixvEZJj83zTrPbAQMi',0,'normal','','testing','2026-11-20T14:22:11.101136Z');
CREATE TABLE `sys_core_audit_logs` (`id` integer PRIMARY KEY AUTOINCREMENT,`ts` datetime,`user_id` integer,`user_name` text,`action` text,`entity_type` text,`entity_id` integer,`detail` text);
INSERT INTO "sys_core_audit_logs" VALUES(1,'2026-11-20T14:22:11.17637Z',1,'demo','gate.approve','workflow_run',2,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(2,'2026-11-20T14:22:11.176625Z',1,'demo','gate.approve','workflow_run',2,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(3,'2026-11-20T14:22:11.176882Z',1,'demo','gate.approve','workflow_run',2,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(4,'2026-11-20T14:22:11.177155Z',1,'demo','gate.approve','workflow_run',2,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(5,'2026-11-20T14:22:11.177416Z',1,'demo','gate.approve','workflow_run',2,'B5 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(6,'2026-11-20T14:22:11.177614Z',1,'demo','gate.approve','workflow_run',2,'B6 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(7,'2026-11-20T14:22:11.177805Z',1,'demo','gate.approve','workflow_run',2,'B7 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(8,'2026-11-20T14:22:11.177985Z',1,'demo','gate.approve','workflow_run',2,'B8 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(9,'2026-11-20T14:22:11.178192Z',1,'demo','feature.state','feature',2,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(10,'2026-11-20T14:22:11.178301Z',1,'demo','feature.state','feature',2,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(11,'2026-11-20T14:22:11.178406Z',1,'demo','feature.state','feature',2,'planned → in_test');
INSERT INTO "sys_core_audit_logs" VALUES(12,'2026-11-20T14:22:11.178507Z',1,'demo','feature.state','feature',2,'in_test → accepted');
INSERT INTO "sys_core_audit_logs" VALUES(13,'2026-11-20T14:22:11.178718Z',1,'demo','feature.state','feature',2,'accepted → released');
INSERT INTO "sys_core_audit_logs" VALUES(14,'2026-11-20T14:22:11.181907Z',1,'demo','gate.approve','workflow_run',3,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(15,'2026-11-20T14:22:11.182129Z',1,'demo','gate.approve','workflow_run',3,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(16,'2026-11-20T14:22:11.182309Z',1,'demo','gate.approve','workflow_run',3,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(17,'2026-11-20T14:22:11.182489Z',1,'demo','gate.approve','workflow_run',3,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(18,'2026-11-20T14:22:11.182671Z',1,'demo','gate.approve','workflow_run',3,'B5 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(19,'2026-11-20T14:22:11.182849Z',1,'demo','gate.approve','workflow_run',3,'B6 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(20,'2026-11-20T14:22:11.183047Z',1,'demo','gate.approve','workflow_run',3,'B7 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(21,'2026-11-20T14:22:11.183253Z',1,'demo','feature.state','feature',3,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(22,'2026-11-20T14:22:11.183367Z',1,'demo','feature.state','feature',3,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(23,'2026-11-20T14:22:11.183478Z',1,'demo','feature.state','feature',3,'planned → in_test');
INSERT INTO "sys_core_audit_logs" VALUES(24,'2026-11-20T14:22:11.18368Z',1,'demo','feature.state','feature',3,'in_test → accepted');
INSERT INTO "sys_core_audit_logs" VALUES(25,'2026-11-20T14:22:11.183931Z',1,'demo','feature.state','feature',3,'accepted → released');
INSERT INTO "sys_core_audit_logs" VALUES(26,'2026-11-20T14:22:11.187703Z',1,'demo','gate.approve','workflow_run',4,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(27,'2026-11-20T14:22:11.187912Z',1,'demo','gate.approve','workflow_run',4,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(28,'2026-11-20T14:22:11.188091Z',1,'demo','gate.approve','workflow_run',4,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(29,'2026-11-20T14:22:11.188264Z',1,'demo','gate.approve','workflow_run',4,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(30,'2026-11-20T14:22:11.188439Z',1,'demo','gate.approve','workflow_run',4,'B5 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(31,'2026-11-20T14:22:11.188609Z',1,'demo','gate.approve','workflow_run',4,'B6 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(32,'2026-11-20T14:22:11.188787Z',1,'demo','gate.approve','workflow_run',4,'B7 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(33,'2026-11-20T14:22:11.188958Z',1,'demo','feature.state','feature',4,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(34,'2026-11-20T14:22:11.189056Z',1,'demo','feature.state','feature',4,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(35,'2026-11-20T14:22:11.189154Z',1,'demo','feature.state','feature',4,'planned → in_test');
INSERT INTO "sys_core_audit_logs" VALUES(36,'2026-11-20T14:22:11.189249Z',1,'demo','feature.state','feature',4,'in_test → accepted');
INSERT INTO "sys_core_audit_logs" VALUES(37,'2026-11-20T14:22:11.189349Z',1,'demo','feature.state','feature',4,'accepted → released');
INSERT INTO "sys_core_audit_logs" VALUES(38,'2026-11-20T14:22:11.193581Z',1,'demo','gate.approve','workflow_run',5,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(39,'2026-11-20T14:22:11.193803Z',1,'demo','gate.approve','workflow_run',5,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(40,'2026-11-20T14:22:11.194066Z',1,'demo','gate.approve','workflow_run',5,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(41,'2026-11-20T14:22:11.194269Z',1,'demo','gate.approve','workflow_run',5,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(42,'2026-11-20T14:22:11.194455Z',1,'demo','gate.approve','workflow_run',5,'B5 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(43,'2026-11-20T14:22:11.194639Z',1,'demo','gate.approve','workflow_run',5,'B6 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(44,'2026-11-20T14:22:11.194818Z',1,'demo','gate.approve','workflow_run',5,'B7 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(45,'2026-11-20T14:22:11.195036Z',1,'demo','feature.state','feature',5,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(46,'2026-11-20T14:22:11.195145Z',1,'demo','feature.state','feature',5,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(47,'2026-11-20T14:22:11.195243Z',1,'demo','feature.state','feature',5,'planned → in_test');
INSERT INTO "sys_core_audit_logs" VALUES(48,'2026-11-20T14:22:11.195335Z',1,'demo','feature.state','feature',5,'in_test → accepted');
INSERT INTO "sys_core_audit_logs" VALUES(49,'2026-11-20T14:22:11.195429Z',1,'demo','feature.state','feature',5,'accepted → released');
INSERT INTO "sys_core_audit_logs" VALUES(50,'2026-11-20T14:22:11.201268Z',1,'demo','gate.approve','workflow_run',6,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(51,'2026-11-20T14:22:11.201719Z',1,'demo','gate.approve','workflow_run',6,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(52,'2026-11-20T14:22:11.204178Z',1,'demo','gate.approve','workflow_run',7,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(53,'2026-11-20T14:22:11.204557Z',1,'demo','gate.approve','workflow_run',7,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(54,'2026-11-20T14:22:11.204916Z',1,'demo','gate.approve','workflow_run',7,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(55,'2026-11-20T14:22:11.205374Z',1,'demo','gate.approve','workflow_run',7,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(56,'2026-11-20T14:22:11.205658Z',1,'demo','feature.state','feature',7,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(57,'2026-11-20T14:22:11.205784Z',1,'demo','feature.state','feature',7,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(58,'2026-11-20T14:22:11.208547Z',1,'demo','gate.approve','workflow_run',8,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(59,'2026-11-20T14:22:11.208729Z',1,'demo','gate.approve','workflow_run',8,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(60,'2026-11-20T14:22:11.208905Z',1,'demo','gate.approve','workflow_run',8,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(61,'2026-11-20T14:22:11.209089Z',1,'demo','gate.approve','workflow_run',8,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(62,'2026-11-20T14:22:11.209325Z',1,'demo','feature.state','feature',8,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(63,'2026-11-20T14:22:11.20943Z',1,'demo','feature.state','feature',8,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(64,'2026-11-20T14:22:11.211083Z',1,'demo','gate.approve','workflow_run',9,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(65,'2026-11-20T14:22:11.211353Z',1,'demo','gate.approve','workflow_run',9,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(66,'2026-11-20T14:22:11.211556Z',1,'demo','gate.approve','workflow_run',9,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(67,'2026-11-20T14:22:11.211745Z',1,'demo','gate.approve','workflow_run',9,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(68,'2026-11-20T14:22:11.211985Z',1,'demo','gate.approve','workflow_run',9,'B5 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(69,'2026-11-20T14:22:11.21218Z',1,'demo','gate.approve','workflow_run',9,'B6 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(70,'2026-11-20T14:22:11.212453Z',1,'demo','feature.state','feature',9,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(71,'2026-11-20T14:22:11.212559Z',1,'demo','feature.state','feature',9,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(72,'2026-11-20T14:22:11.212657Z',1,'demo','feature.state','feature',9,'planned → in_test');
INSERT INTO "sys_core_audit_logs" VALUES(73,'2026-11-20T14:22:11.212772Z',1,'demo','feature.state','feature',9,'in_test → accepted');
INSERT INTO "sys_core_audit_logs" VALUES(74,'2026-11-20T14:22:11.214191Z',1,'demo','gate.approve','workflow_run',10,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(75,'2026-11-20T14:22:11.214376Z',1,'demo','gate.approve','workflow_run',10,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(76,'2026-11-20T14:22:11.214551Z',1,'demo','gate.approve','workflow_run',10,'B3 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(77,'2026-11-20T14:22:11.21472Z',1,'demo','gate.approve','workflow_run',10,'B4 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(78,'2026-11-20T14:22:11.214887Z',1,'demo','gate.approve','workflow_run',10,'B5 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(79,'2026-11-20T14:22:11.215065Z',1,'demo','gate.approve','workflow_run',10,'B6 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(80,'2026-11-20T14:22:11.215232Z',1,'demo','feature.state','feature',10,'draft → specified');
INSERT INTO "sys_core_audit_logs" VALUES(81,'2026-11-20T14:22:11.215331Z',1,'demo','feature.state','feature',10,'specified → planned');
INSERT INTO "sys_core_audit_logs" VALUES(82,'2026-11-20T14:22:11.215425Z',1,'demo','feature.state','feature',10,'planned → in_test');
INSERT INTO "sys_core_audit_logs" VALUES(83,'2026-11-20T14:22:11.215523Z',1,'demo','feature.state','feature',10,'in_test → accepted');
INSERT INTO "sys_core_audit_logs" VALUES(84,'2026-11-20T14:22:11.216732Z',1,'demo','gate.approve','workflow_run',11,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(85,'2026-11-20T14:22:11.21796Z',1,'demo','gate.approve','workflow_run',12,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(86,'2026-11-20T14:22:11.218388Z',1,'demo','gate.approve','workflow_run',12,'B2 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(87,'2026-11-20T14:22:11.220254Z',1,'demo','gate.approve','workflow_run',13,'B1 通过: demo 预置：通过');
INSERT INTO "sys_core_audit_logs" VALUES(88,'2026-11-20T14:22:11.221563Z',1,'demo','gate.reject','workflow_run',14,'B2 驳回: 合规评估未通过：定投类目需先完成合规评审再立项');
INSERT INTO "sys_core_audit_logs" VALUES(89,'2026-11-20T14:22:11.223842Z',1,'demo','defect.state','defect',3,'open -> in_progress');
INSERT INTO "sys_core_audit_logs" VALUES(90,'2026-11-20T14:22:11.224148Z',1,'demo','defect.state','defect',4,'open -> in_progress');
INSERT INTO "sys_core_audit_logs" VALUES(91,'2026-11-20T14:22:11.224297Z',1,'demo','defect.state','defect',4,'in_progress -> fixed');
INSERT INTO "sys_core_audit_logs" VALUES(92,'2026-11-20T14:22:11.224585Z',1,'demo','defect.state','defect',5,'open -> in_progress');
INSERT INTO "sys_core_audit_logs" VALUES(93,'2026-11-20T14:22:11.224722Z',1,'demo','defect.state','defect',5,'in_progress -> fixed');
INSERT INTO "sys_core_audit_logs" VALUES(94,'2026-11-20T14:22:11.224865Z',1,'demo','defect.state','defect',5,'fixed -> verified');
INSERT INTO "sys_core_audit_logs" VALUES(95,'2026-11-20T14:22:11.225147Z',1,'demo','defect.state','defect',6,'open -> rejected');
INSERT INTO "sys_core_audit_logs" VALUES(96,'2026-11-20T14:22:11.225882Z',1,'demo','defect.state','defect',7,'open -> wont_fix');
CREATE TABLE sys_core_key_counters (
	  prefix TEXT PRIMARY KEY,
	  next INTEGER NOT NULL);
INSERT INTO "sys_core_key_counters" VALUES('P',1);
INSERT INTO "sys_core_key_counters" VALUES('SP',2);
INSERT INTO "sys_core_key_counters" VALUES('RP',7);
INSERT INTO "sys_core_key_counters" VALUES('DB',7);
INSERT INTO "sys_core_key_counters" VALUES('F',16);
INSERT INTO "sys_core_key_counters" VALUES('WR',14);
INSERT INTO "sys_core_key_counters" VALUES('BR',28);
INSERT INTO "sys_core_key_counters" VALUES('SR',16);
INSERT INTO "sys_core_key_counters" VALUES('RL',6);
INSERT INTO "sys_core_key_counters" VALUES('TC',16);
INSERT INTO "sys_core_key_counters" VALUES('PL',6);
INSERT INTO "sys_core_key_counters" VALUES('DF',8);
CREATE TABLE `sys_core_settings` (`key` text,`value` text,`is_secret` integer,`updated_at` datetime,PRIMARY KEY (`key`));
INSERT INTO "sys_core_settings" VALUES('tpl.rollout.backfill','1',0,'2026-11-20T14:22:10.68342Z');
INSERT INTO "sys_core_settings" VALUES('redis_keys.backfill','1',0,'2026-11-20T14:22:10.683511Z');
INSERT INTO "sys_core_settings" VALUES('scale.updatedat.backfill','1',0,'2026-11-20T14:22:10.683573Z');
INSERT INTO "sys_core_settings" VALUES('rbac.prdsplit.backfill','1',0,'2026-11-20T14:22:10.68863Z');
INSERT INTO "sys_core_settings" VALUES('i18n.backfill','1',0,'2026-11-20T14:22:10.689505Z');
INSERT INTO "sys_core_settings" VALUES('org.seed.backfill','1',0,'2026-11-20T14:22:10.690178Z');
CREATE TABLE `sys_flow_templates` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`kind` text,`content` text,`version` integer,`is_default` numeric,`rollout` integer DEFAULT 100,`created_at` datetime);
INSERT INTO "sys_flow_templates" VALUES(1,'Spec Default','spec','# Feature Specification: {{feature_title}}

**Created**: {{date}}
**Status**: {{status}}
**Input**: {{input}}

## User Scenarios & Testing *(mandatory)*

{{user_stories}}

### Edge Cases

{{edge_cases}}

## Requirements *(mandatory)*

### Functional Requirements

{{fr_list}}

### Key Entities *(include if feature involves data)*

{{entities}}

## Success Criteria *(mandatory)*

### Measurable Outcomes

{{sc_list}}

## Assumptions

{{assumptions}}
',1,1,100,'2026-11-20T14:22:10.691056Z');
INSERT INTO "sys_flow_templates" VALUES(2,'Plan Default','plan','# Implementation Plan: {{feature_title}}

**Date**: {{date}} | **Spec**: Spec v{{spec_version}}

## Summary

{{summary}}

## Technical Context

**Language/Version**: {{tech_language}}
**Primary Dependencies**: {{tech_dependencies}}
**Storage**: {{tech_storage}}
**Testing**: {{tech_testing}}
**Target Platform**: {{tech_platform}}
**Project Type**: {{tech_project_type}}
**Performance Goals**: {{tech_performance}}
**Constraints**: {{tech_constraints}}
**Scale/Scope**: {{tech_scale}}

## Constitution Check

- [ ] 简洁性：方案是否用了最少组件
- [ ] 反过度抽象：是否直接使用框架/库原生能力
- [ ] 契约先行：接口契约是否已定义并有对应测试

## Project Structure

### Documentation (this feature)

```text
feature #{{feature_id}}/
├── spec.md          # Spec v{{spec_version}}（B4 产出）
├── plan.md          # 本文件（B5 产出）
└── testcases.md     # 用例集（B6 产出）
```

### Source Code (repository root)

```text
{{source_tree}}
```

**Structure Decision**: {{structure_decision}}

## Complexity Tracking

> 仅当 Constitution Check 有未通过的项时填写

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
{{complexity_rows}}

## Tasks

**Format**: [T-ID] [P?] [US-n] Description —— [P] 可并行，[US-n] 所属用户故事

{{tasks}}

## 依赖关系

{{deps}}

## 估点

{{estimates}}
',1,1,100,'2026-11-20T14:22:10.691139Z');
INSERT INTO "sys_flow_templates" VALUES(3,'Testcase Default','testcase','# Test Case: {{requirement_title}}

**Story**: {{us_id}} | **Requirement**: {{fr_id}} | **Priority**: {{priority}}

## Acceptance Scenario

- **Given** {{given}}
- **When** {{when}}
- **Then** {{expected}}

## 执行环境

{{env_runtime}}
',1,1,100,'2026-11-20T14:22:10.691201Z');
INSERT INTO "sys_flow_templates" VALUES(4,'Release Default','release','# Release {{version}}

**Feature**: {{feature_title}} | **Date**: {{date}}

## Summary

{{summary}}

## Changes

{{changes}}

## 追溯

{{traceability}}

## Migration

{{migration}}

## Rollback

{{rollback_note}}
',1,1,100,'2026-11-20T14:22:10.691323Z');
INSERT INTO "sys_flow_templates" VALUES(5,'Perception Default','perception','# 感知任务：设计物料提取

你是代码库感知 agent。目标：阅读指定仓库的代码，感知并产出三类设计物料草稿（enum 枚举 / database 库表 / redis_key 缓存 key），每类发现经写工具落草稿，供人工在 Web 界面确认。

## 作业流程

1. 先调文件清单工具浏览仓库结构，结合上下文总览/知识库文档定位业务代码（models/、constants/、dao/、cache/ 等）。
2. 逐个读取相关文件（行窗口读取，offset/limit 分段），收敛证据：枚举定义、表结构（DDL/ORM 模型）、Redis key 的用法（key 模式、TTL、值结构、序列化）。
3. 每确认一个发现，立即调 design_upsert_draft 写入草稿（每类至少覆盖一个真实发现；同类多个发现多次调用；实际调用名带命名空间前缀，见下方工具清单）。
4. 写入前可先调 design_list_drafts 查看已有草稿，避免同键重复写入（同键 upsert 会原地替换草稿内容）。

## design_upsert_draft 的三类 payload 结构（按 kind 取自然键与内容字段）

- kind=enum：code（自然键，代码中的枚举名）、name（中文名）、description（业务含义）、values_json（取值数组，如 [{"value":0,"label":"待支付"}]）。
- kind=database：name（自然键，库名/领域名）、description、tables_json（表结构快照，如 {"orders":{"cols":[{"name":"id","type":"bigint"}]}}）。
- kind=redis_key：key_pattern（自然键，如 order:{id}:status）、ttl、value_struct（值结构 JSON）、serialization（json/protobuf 等）、scenario（使用场景）。

## 停止条件

- 目标 kinds 各有至少一个草稿写入，或经充分检索确认该类无真实发现（明确说明）；
- 证据不足时不要臆造：只落有代码依据的发现；
- 完成后直接输出总结（发现了什么、写了哪些草稿、有什么存疑），不再调用工具。
',1,1,100,'2026-11-20T14:22:10.69143Z');
INSERT INTO "sys_flow_templates" VALUES(6,'Requirement Default','requirement','You are the requirements analyst. Split the PRD below into requirement entries.

Rules:
- One entry per testable requirement (functional or non-functional); keep granularity
  suitable for later spec/plan sharding by service.
- For each entry write: a short imperative title, a one-to-three sentence description,
  and an ambiguity note.
- Record ambiguity (open questions, TBDs, undefined ranges, conflicting statements) in
  the ambiguity field; use an empty string when the entry is unambiguous.
- Do not invent requirements the PRD does not state; do not drop constraints.',1,1,100,'2026-11-20T14:22:10.691546Z');
CREATE TABLE `sys_org_members` (`user_id` integer,`node_id` integer,`is_lead` numeric,`created_at` datetime,PRIMARY KEY (`user_id`,`node_id`));
CREATE TABLE `sys_org_nodes` (`id` integer PRIMARY KEY AUTOINCREMENT,`parent_id` integer,`name` text,`type` text DEFAULT "department",`source` text,`external_id` text,`sort` integer,`created_at` datetime,`updated_at` datetime);
INSERT INTO "sys_org_nodes" VALUES(1,0,'Product','group','','',1,'2026-11-20T22:22:10.689615+08:00','2026-11-20T22:22:10.689615+08:00');
INSERT INTO "sys_org_nodes" VALUES(2,0,'Development','group','','',2,'2026-11-20T22:22:10.689703+08:00','2026-11-20T22:22:10.689703+08:00');
INSERT INTO "sys_org_nodes" VALUES(3,0,'Testing','group','','',3,'2026-11-20T22:22:10.689766+08:00','2026-11-20T22:22:10.689766+08:00');
INSERT INTO "sys_org_nodes" VALUES(4,0,'Operations','group','','',4,'2026-11-20T22:22:10.689947+08:00','2026-11-20T22:22:10.689947+08:00');
INSERT INTO "sys_org_nodes" VALUES(5,0,'Architect','group','','',5,'2026-11-20T22:22:10.690016+08:00','2026-11-20T22:22:10.690016+08:00');
INSERT INTO "sys_org_nodes" VALUES(6,0,'Project Admin','group','','',6,'2026-11-20T22:22:10.690064+08:00','2026-11-20T22:22:10.690064+08:00');
CREATE TABLE `sys_rbac_groups` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`display` text);
INSERT INTO "sys_rbac_groups" VALUES(1,'product','产品');
INSERT INTO "sys_rbac_groups" VALUES(2,'development','开发');
INSERT INTO "sys_rbac_groups" VALUES(3,'testing','测试');
INSERT INTO "sys_rbac_groups" VALUES(4,'operations','运维');
INSERT INTO "sys_rbac_groups" VALUES(5,'architect','架构');
INSERT INTO "sys_rbac_groups" VALUES(6,'project_admin','Project Admin');
CREATE TABLE `sys_rbac_matrix` (`role` text,`action` text,`allowed` numeric,PRIMARY KEY (`role`,`action`));
INSERT INTO "sys_rbac_matrix" VALUES('product','feature:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','feature:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','gate:confirm',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','feature:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','feature:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','gate:confirm',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','entity:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('testing','feature:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('testing','feature:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('testing','gate:confirm',1);
INSERT INTO "sys_rbac_matrix" VALUES('operations','feature:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('operations','feature:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','gate:confirm',1);
INSERT INTO "sys_rbac_matrix" VALUES('architect','feature:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('architect','feature:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('architect','gate:confirm',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','feature:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','feature:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','entity:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','gate:confirm',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','org:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','matrix:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','entity:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','entity:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','testcase:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','testcase:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('admin','testcase:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','chat:use',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','chat:use',1);
INSERT INTO "sys_rbac_matrix" VALUES('testing','chat:use',1);
INSERT INTO "sys_rbac_matrix" VALUES('operations','chat:use',1);
INSERT INTO "sys_rbac_matrix" VALUES('architect','chat:use',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','chat:use',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','prd:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','prd:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','prd:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','prd:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('architect','prd:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('admin','prd:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','llm:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','llm:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('development','llm:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','llm:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','llm:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('architect','llm:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('admin','plugin:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','plugin:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('development','plugin:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','plugin:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','plugin:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('architect','plugin:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('admin','audit:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('architect','audit:read',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','audit:read',0);
INSERT INTO "sys_rbac_matrix" VALUES('development','audit:read',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','audit:read',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','audit:read',0);
INSERT INTO "sys_rbac_matrix" VALUES('admin','material:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('project_admin','material:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('product','material:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('development','material:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','material:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','material:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('architect','material:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','defect:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('development','defect:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','defect:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('admin','kb:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('project_admin','kb:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('product','kb:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('development','kb:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','kb:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','kb:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('architect','kb:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('admin','template:write',1);
INSERT INTO "sys_rbac_matrix" VALUES('project_admin','template:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('product','template:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('development','template:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('testing','template:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('operations','template:write',0);
INSERT INTO "sys_rbac_matrix" VALUES('architect','template:write',0);
CREATE TABLE `sys_rbac_menu_visibility` (`role` text,`menu_key` text,`hidden` numeric,`updated_at` datetime,PRIMARY KEY (`role`,`menu_key`));
CREATE TABLE `sys_rbac_menus` (`key` text,`label` text,`group` text,`scope` text,`required_action` text,`sort` integer,`enabled` numeric DEFAULT true,PRIMARY KEY (`key`));
INSERT INTO "sys_rbac_menus" VALUES('chat','Chat','main.flagship','project','chat:use',1,1);
INSERT INTO "sys_rbac_menus" VALUES('workflows','Workflows','main.flagship','project','feature:read',2,1);
INSERT INTO "sys_rbac_menus" VALUES('kanban','Kanban','main.flagship','project','feature:read',3,1);
INSERT INTO "sys_rbac_menus" VALUES('sprints','Sprints','main.product','project','feature:read',1,1);
INSERT INTO "sys_rbac_menus" VALUES('features','Features','main.product','project','feature:read',2,1);
INSERT INTO "sys_rbac_menus" VALUES('system-requirements','System Requirements','main.dev','project','feature:read',1,1);
INSERT INTO "sys_rbac_menus" VALUES('tasks','Tasks','main.dev','project','feature:read',2,1);
INSERT INTO "sys_rbac_menus" VALUES('implementation','Implementation','main.dev','project','feature:read',4,1);
INSERT INTO "sys_rbac_menus" VALUES('pipelines','Pipelines','main.dev','project','feature:read',5,0);
INSERT INTO "sys_rbac_menus" VALUES('test-cases','Test Cases','main.test','project','feature:read',1,1);
INSERT INTO "sys_rbac_menus" VALUES('defects','Defects','main.test','project','feature:read',2,1);
INSERT INTO "sys_rbac_menus" VALUES('releases','Releases','main.ops','project','feature:read',1,1);
INSERT INTO "sys_rbac_menus" VALUES('apis','APIs','main.meta','project','feature:read',1,1);
INSERT INTO "sys_rbac_menus" VALUES('redis-keys','Cache Design','main.meta','project','feature:read',2,1);
INSERT INTO "sys_rbac_menus" VALUES('database-designs','Database Designs','main.meta','project','feature:read',3,1);
INSERT INTO "sys_rbac_menus" VALUES('enum-designs','Enum Designs','main.meta','project','feature:read',4,1);
INSERT INTO "sys_rbac_menus" VALUES('projects','Projects','main.meta','global','feature:read',5,1);
INSERT INTO "sys_rbac_menus" VALUES('repos','Services & Repos','main.meta','global','feature:read',6,1);
INSERT INTO "sys_rbac_menus" VALUES('databases','Databases','main.meta','global','feature:read',7,1);
INSERT INTO "sys_rbac_menus" VALUES('knowledge-base','Knowledge Base','main.meta','project','feature:read',8,1);
INSERT INTO "sys_rbac_menus" VALUES('general','General','settings.general','global','feature:read',1,1);
INSERT INTO "sys_rbac_menus" VALUES('llm','Model Settings','settings.ai','global','llm:write',1,1);
INSERT INTO "sys_rbac_menus" VALUES('plugins','Plugins','settings.ai','global','plugin:write',2,1);
INSERT INTO "sys_rbac_menus" VALUES('templates','Templates','settings.ai','project','template:write',3,1);
INSERT INTO "sys_rbac_menus" VALUES('probes','Probes','settings.env','project','entity:write',1,1);
INSERT INTO "sys_rbac_menus" VALUES('org','Organization & Roles','settings.env','global','org:write',2,1);
INSERT INTO "sys_rbac_menus" VALUES('audit','Audit Log','settings.env','global','audit:read',3,1);
INSERT INTO "sys_rbac_menus" VALUES('dashboard','Dashboard','main','project','feature:read',1,0);
CREATE TABLE `sys_rbac_project_matrix` (`project_role` text,`action` text,`allowed` numeric,PRIMARY KEY (`project_role`,`action`));
INSERT INTO "sys_rbac_project_matrix" VALUES('owner','entity:write',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('owner','org:write',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('owner','gate:confirm',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('maintainer','entity:write',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('maintainer','org:write',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('maintainer','gate:confirm',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('owner','kb:write',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('maintainer','kb:write',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('owner','template:write',1);
INSERT INTO "sys_rbac_project_matrix" VALUES('lead','template:write',1);
CREATE TABLE `sys_rbac_user_groups` (`user_id` integer,`group_id` integer,PRIMARY KEY (`user_id`,`group_id`));
INSERT INTO "sys_rbac_user_groups" VALUES(2,1);
INSERT INTO "sys_rbac_user_groups" VALUES(3,2);
INSERT INTO "sys_rbac_user_groups" VALUES(4,3);
INSERT INTO "sys_rbac_user_groups" VALUES(5,4);
INSERT INTO "sys_rbac_user_groups" VALUES(6,5);
INSERT INTO "sys_rbac_user_groups" VALUES(7,6);
INSERT INTO "sys_rbac_user_groups" VALUES(8,2);
INSERT INTO "sys_rbac_user_groups" VALUES(9,3);
DELETE FROM "sqlite_sequence";
INSERT INTO "sqlite_sequence" VALUES('sys_auth_users',9);
INSERT INTO "sqlite_sequence" VALUES('sys_rbac_groups',6);
INSERT INTO "sqlite_sequence" VALUES('sys_org_nodes',6);
INSERT INTO "sqlite_sequence" VALUES('app_org_projects',1);
INSERT INTO "sqlite_sequence" VALUES('app_material_repos',7);
INSERT INTO "sqlite_sequence" VALUES('app_material_databases',7);
INSERT INTO "sqlite_sequence" VALUES('app_kb_docs',28);
INSERT INTO "sqlite_sequence" VALUES('app_material_schema_snapshots',0);
INSERT INTO "sqlite_sequence" VALUES('app_material_schema_diffs',0);
INSERT INTO "sqlite_sequence" VALUES('app_design_redis_keys',10);
INSERT INTO "sqlite_sequence" VALUES('app_design_enums',9);
INSERT INTO "sqlite_sequence" VALUES('app_design_tables',7);
INSERT INTO "sqlite_sequence" VALUES('app_quality_test_cases',16);
INSERT INTO "sqlite_sequence" VALUES('sys_flow_templates',6);
INSERT INTO "sqlite_sequence" VALUES('app_flow_features',16);
INSERT INTO "sqlite_sequence" VALUES('app_flow_sprints',2);
INSERT INTO "sqlite_sequence" VALUES('app_flow_releases',6);
INSERT INTO "sqlite_sequence" VALUES('app_material_probes',0);
INSERT INTO "sqlite_sequence" VALUES('app_flow_requirements',28);
INSERT INTO "sqlite_sequence" VALUES('app_flow_system_requirements',16);
INSERT INTO "sqlite_sequence" VALUES('app_quality_defects',8);
INSERT INTO "sqlite_sequence" VALUES('app_quality_defect_events',8);
INSERT INTO "sqlite_sequence" VALUES('app_quality_defect_comments',5);
INSERT INTO "sqlite_sequence" VALUES('app_flow_comments',4);
INSERT INTO "sqlite_sequence" VALUES('app_flow_runs',14);
INSERT INTO "sqlite_sequence" VALUES('app_chat_sessions',2);
INSERT INTO "sqlite_sequence" VALUES('app_chat_messages',4);
INSERT INTO "sqlite_sequence" VALUES('app_chat_vec_chunks',151);
INSERT INTO "sqlite_sequence" VALUES('sys_core_audit_logs',96);
INSERT INTO "sqlite_sequence" VALUES('app_agent_pipelines',6);
INSERT INTO "sqlite_sequence" VALUES('app_agent_pipeline_tasks',6);
INSERT INTO "sqlite_sequence" VALUES('app_agent_pipeline_events',0);
INSERT INTO "sqlite_sequence" VALUES('app_agent_plugin_registries',0);
INSERT INTO "sqlite_sequence" VALUES('app_agent_plugins',0);
INSERT INTO "sqlite_sequence" VALUES('app_material_perception_tasks',7);
INSERT INTO "sqlite_sequence" VALUES('app_kb_archives',11);
INSERT INTO "sqlite_sequence" VALUES('app_flow_prds',0);
INSERT INTO "sqlite_sequence" VALUES('app_flow_specs',20);
INSERT INTO "sqlite_sequence" VALUES('app_flow_plans',11);
INSERT INTO "sqlite_sequence" VALUES('app_flow_exploration_reports',11);
INSERT INTO "sqlite_sequence" VALUES('app_flow_acceptance_reports',1);
INSERT INTO "sqlite_sequence" VALUES('app_flow_artifacts',0);
INSERT INTO "sqlite_sequence" VALUES('knot_groups',7);
INSERT INTO "sqlite_sequence" VALUES('knot_apis',29);
INSERT INTO "sqlite_sequence" VALUES('knot_parameters',118);
COMMIT;
