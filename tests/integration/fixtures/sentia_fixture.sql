-- Sentia integration fixture (generated; do not hand-edit)
-- source: `sentia demo` snapshot, vec0 tables excluded (5 tables)
-- regen: cd tests/integration && uv run gen_fixture.py
BEGIN TRANSACTION;
CREATE TABLE acceptance_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL);
CREATE TABLE `agent_pipeline_events` (`id` integer PRIMARY KEY AUTOINCREMENT,`pipeline_id` integer,`seq` integer,`channel` text,`payload` text,`created_at` datetime);
CREATE TABLE `agent_pipeline_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`pipeline_id` integer,`repo_id` integer,`system_requirement_id` integer,`branch_name` text,`dispatch_status` text);
CREATE TABLE `agent_pipelines` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`repo_id` integer,`system_requirement_id` integer,`spec_version` integer,`spec_snapshot` text,`plan_snapshot` text,`plugin_snapshot` text,`base_branch` text,`branch_name` text,`executor` text,`repo_head` text,`session_id` text,`status` text,`stage` text,`error` text,`review_comment` text,`review_by` text,`test_report` text,`diff_stat` text,`pushed` numeric,`budget_usd` real,`created_by` text,`heartbeat_at` datetime,`created_at` datetime,`started_at` datetime,`finished_at` datetime);
CREATE TABLE artifacts (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  key TEXT NOT NULL,
		  content TEXT NOT NULL,
		  updated_at TEXT NOT NULL,
		  UNIQUE(feature_id, key));
CREATE TABLE `audit_logs` (`id` integer PRIMARY KEY AUTOINCREMENT,`ts` datetime,`user_id` integer,`user_name` text,`action` text,`entity_type` text,`entity_id` integer,`detail` text);
CREATE TABLE `chat_messages` (`id` integer PRIMARY KEY AUTOINCREMENT,`session_id` integer,`role` text,`content` text,`created_at` datetime);
CREATE TABLE `chat_sessions` (`id` integer PRIMARY KEY AUTOINCREMENT,`user_id` integer,`title` text,`last_message_id` integer,`summary` text,`created_at` datetime);
CREATE TABLE `database_designs` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`database_id` integer,`name` text,`description` text,`tables_json` text,`status` text,`source` text,`created_at` datetime,`updated_at` datetime);
CREATE TABLE `databases_` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`repo_id` integer,`name` text,`db_type` text,`dsn_enc` text,`created_at` datetime);
INSERT INTO "databases_" VALUES(1,'DB0001',1,'core_db','sqlite','5oHirD46yNSkrdbu+ic5CI5HUgc111CF9sQmnngPQTqgCaXLzI4U50Yd3W50pO0/FPxYJm+OA6PijvuCbz6CvCjOjPHwfzPr7yVciIVGZuljCvMzRs4EfYC6zi/O5vSoUFhsNasMKBFvepmfn+r5OECBnddl7hT6byfL4EE=','2026-11-18T03:30:31.905878Z');
INSERT INTO "databases_" VALUES(2,'DB0002',2,'cust_db','sqlite','lUA/UcI3g0REwrLwbiKIn4ZdzGXqGx3zQ/VF/HbyHJjyeCHqiBYMIhEeFNr6EdPtOeHvkl/Wb9aBsMgda4Tu708E4nqP8n4QCdHN6XLjWkFCwRnz/KFdcSrnq12VSNWrW9ymg8cvq/KZK+JTOLBg0MoZb3Y7c+DQRMhd4L0=','2026-11-18T03:30:31.90697Z');
INSERT INTO "databases_" VALUES(3,'DB0003',3,'pay_db','sqlite','O6C0u1VLOUmgCJmzd+JfB7rDcFOP/i7s/fP5ual8/01yptPsVUQhAvff7OsB1rE7lSPGSvJYLY8p8yAFThh6RzHbgLxQ8nDxLEnpss7bMzbMTfwJ3avs+igBYuNKBxqF3o8RRClJLpedAA0gfnnGbuWmDDy3XEz1VjiKDQ==','2026-11-18T03:30:31.907953Z');
INSERT INTO "databases_" VALUES(4,'DB0004',5,'risk_db','sqlite','b48pGHsKHobDM3gNygzCGuFbS45G3qztOjwmOyQtMO1i0MUjlTn5KqExhuoHCsNOuj6AXi8MoItPCyI0zFhGvgBZmq446Ru3M0G2QbB+wM9gdBNEK1P1V9ifhdNVjdGeVcu6YSMFpPEb8C1BAtSdeqpTl9n4weqiePu/JEo=','2026-11-18T03:30:31.909131Z');
INSERT INTO "databases_" VALUES(5,'DB0005',6,'loan_db','sqlite','mlE52Yil2U9fgmiPlo/Ui1LBRKhTEhof3Fy8Id3IF1QCW7UU+YQgPoPAvzBMw4bd1GCzViND+5dJEO3THnY0y8vneyuPc5orSyLdqa6G65f9aHqSIurWgeB2+A5l2YYLc52Aa5nxhdiXTQw+qMaqi2Lqt77uEvEKotp11t8=','2026-11-18T03:30:31.910297Z');
INSERT INTO "databases_" VALUES(6,'DB0006',4,'reward_db','sqlite','2DruBO6pLf05Oev25x1Va/peT5snQjsx/yxxHyKCK17YT0r4q2lgwLwG4/ZCHU3nJuIoZ0QFJokD/HT6fPrsBUv5u3WrJ76+dDcHEqmZ66nVuFI9/GQuMsbivZvVUMFxQcef0L355tp6rhaLrLydlN4926fLB+UNk3rUWX5fSA==','2026-11-18T03:30:31.910995Z');
INSERT INTO "databases_" VALUES(7,'DB0007',7,'wealth_db','sqlite','5C+iuMfvpI3YyqFWdZz9RbLN2fDz4wk1QyxFejMagxXQdCJsV/f0bkisC90QmECveTzKZGkqmbygJifgMnVU/vPoEMH2zI1l7dnqKrwWT4033Sl8pHl3FFfeL4bRJ8lSTFPqythfNn7OfzGZ0yNPur9hUaXLMCtqVXlpD6mRTw==','2026-11-18T03:30:31.911628Z');
CREATE TABLE `defect_events` (`id` integer PRIMARY KEY AUTOINCREMENT,`defect_id` integer,`from_status` text,`to_status` text,`actor` text,`at` datetime);
CREATE TABLE `defects` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`title` text,`severity` text,`status` text DEFAULT "open",`source` text,`feature_id` integer,`repo_id` integer,`description` text,`preconditions` text,`steps` text,`expected` text,`pipeline_run_id` integer,`test_case_id` integer,`created_by` text,`created_at` datetime,`updated_at` datetime);
CREATE TABLE `enum_designs` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`project_id` integer,`name` text,`code` text,`description` text,`values_json` text,`status` text,`source` text,`created_at` datetime,`updated_at` datetime);
CREATE TABLE exploration_reports (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  content TEXT NOT NULL,
		  created_at TEXT NOT NULL);
CREATE TABLE `feature_repos` (`feature_id` integer,`repo_id` integer,PRIMARY KEY (`feature_id`,`repo_id`));
CREATE TABLE `features` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`project_id` integer,`title` text,`description` text,`state` text DEFAULT "draft",`iteration_id` integer,`created_by` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "features" VALUES(1,'F0001',1,'对公账户余额查询','# 对公账户余额查询（PRD 示例）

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
- 支付后 1s 内余额刷新','draft',1,'demo','2026-11-18T03:30:31.912711Z','2026-11-18T03:30:31.912711Z');
CREATE TABLE `groups_` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`display` text);
INSERT INTO "groups_" VALUES(1,'product','产品');
INSERT INTO "groups_" VALUES(2,'development','开发');
INSERT INTO "groups_" VALUES(3,'testing','测试');
INSERT INTO "groups_" VALUES(4,'operations','运维');
INSERT INTO "groups_" VALUES(5,'architect','架构');
INSERT INTO "groups_" VALUES(6,'project_admin','Project Admin');
CREATE TABLE `kb_docs` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`kind` text,`content` text,`created_at` datetime);
CREATE TABLE key_counters (
	  prefix TEXT PRIMARY KEY,
	  next INTEGER NOT NULL);
INSERT INTO "key_counters" VALUES('P',1);
INSERT INTO "key_counters" VALUES('SP',1);
INSERT INTO "key_counters" VALUES('RP',7);
INSERT INTO "key_counters" VALUES('DB',7);
INSERT INTO "key_counters" VALUES('F',1);
INSERT INTO "key_counters" VALUES('WR',1);
INSERT INTO "key_counters" VALUES('BR',6);
INSERT INTO "key_counters" VALUES('SR',1);
INSERT INTO "key_counters" VALUES('RL',1);
CREATE TABLE `knot_apis` (`id` integer PRIMARY KEY AUTOINCREMENT,`group_id` integer NOT NULL,`name` text NOT NULL,`endpoint` text NOT NULL,`method` varchar(10),`type` text NOT NULL,`order` integer DEFAULT 0,`note` text,`created_at` integer,`updated_at` integer,CONSTRAINT `fk_knot_groups_apis` FOREIGN KEY (`group_id`) REFERENCES `knot_groups`(`id`) ON DELETE CASCADE);
INSERT INTO "knot_apis" VALUES(1,1,'网关路由转发','/api/v1/**','ANY','HTTP',0,'分组: 网关
统一入口，按路径前缀路由到下游服务。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(2,2,'查询余额','/api/v1/accounts/{id}/balance','GET','HTTP',1,'分组: 账户
查询账户余额，支持多币种。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(3,2,'账户开户','/api/v1/accounts','POST','HTTP',2,'分组: 账户
对公/对私账户开户。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(4,2,'冻结账户','/api/v1/accounts/{id}/freeze','POST','HTTP',3,'分组: 账户
风控命中后冻结账户。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(5,1,'创建支付单','/api/v1/payments','POST','HTTP',4,'分组: 支付
收单主流程。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(6,1,'支付回调','/api/v1/payments/callback','POST','HTTP',5,'分组: 支付/回调
渠道回调，幂等处理。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(7,3,'贷款申请','/api/v1/loans','POST','HTTP',6,'分组: 贷款
贷款申请受理，TBD 额度上限待确认。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(8,3,'贷款审批','/api/v1/loans/{id}/approve','POST','HTTP',7,'分组: 贷款
审批流，调用风控评分。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(9,4,'风控评分','/api/v1/risk/score','POST','HTTP',8,'分组: 风控
实时评分，RPC 供贷款/支付调用。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(10,4,'黑名单检查','/api/v1/risk/blacklist','POST','HTTP',9,'分组: 风控
名单筛查。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(11,5,'积分发放','/api/v1/notifications','POST','HTTP',10,'分组: 通知
异步通知下发。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(12,6,'客户详情','/api/v1/customers/{id}','GET','HTTP',11,'分组: 客户
客户 360 视图。',1794972631,1794972631);
INSERT INTO "knot_apis" VALUES(13,6,'KYC 提交','/api/v1/customers/{id}/kyc','POST','HTTP',12,'分组: 客户
KYC 材料提交与核验。',1794972631,1794972631);
CREATE TABLE `knot_groups` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text NOT NULL,`order` integer DEFAULT 0,`created_at` integer,`updated_at` integer,CONSTRAINT `uni_knot_groups_name` UNIQUE (`name`));
INSERT INTO "knot_groups" VALUES(1,'payment',0,1794972631,1794972631);
INSERT INTO "knot_groups" VALUES(2,'core-banking',1,1794972631,1794972631);
INSERT INTO "knot_groups" VALUES(3,'loan',2,1794972631,1794972631);
INSERT INTO "knot_groups" VALUES(4,'risk',3,1794972631,1794972631);
INSERT INTO "knot_groups" VALUES(5,'reward',4,1794972631,1794972631);
INSERT INTO "knot_groups" VALUES(6,'customer',5,1794972631,1794972631);
INSERT INTO "knot_groups" VALUES(7,'wealth',6,1794972631,1794972631);
CREATE TABLE `knot_parameters` (`id` integer PRIMARY KEY AUTOINCREMENT,`api_id` integer NOT NULL,`parent_id` integer,`name` text NOT NULL,`type` text NOT NULL,`description` text,`required` numeric DEFAULT false,`param_type` text NOT NULL,`order` integer NOT NULL,`created_at` integer,`updated_at` integer,CONSTRAINT `fk_knot_parameters_children` FOREIGN KEY (`parent_id`) REFERENCES `knot_parameters`(`id`),CONSTRAINT `fk_knot_apis_parameters` FOREIGN KEY (`api_id`) REFERENCES `knot_apis`(`id`) ON DELETE CASCADE);
INSERT INTO "knot_parameters" VALUES(1,1,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(2,1,1,'path','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(3,1,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(4,2,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(5,2,4,'currency','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(6,2,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(7,2,6,'balance','string',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(8,2,6,'currency','string',NULL,0,'response',1,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(9,3,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(10,3,9,'customer_id','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(11,3,9,'type','string',NULL,0,'request',1,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(12,3,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(13,3,12,'account_id','string',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(14,4,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(15,4,14,'reason','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(16,4,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(17,5,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(18,5,17,'account_id','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(19,5,17,'amount','string',NULL,0,'request',1,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(20,5,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(21,5,20,'payment_id','string',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(22,6,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(23,6,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(24,7,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(25,7,24,'amount','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(26,7,24,'customer_id','string',NULL,0,'request',1,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(27,7,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(28,7,27,'loan_id','string',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(29,8,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(30,8,29,'decision','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(31,8,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(32,9,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(33,9,32,'customer_id','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(34,9,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(35,9,34,'score','number',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(36,10,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(37,10,36,'id_card','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(38,10,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(39,10,38,'hit','boolean',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(40,11,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(41,11,40,'channel','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(42,11,40,'content','string',NULL,0,'request',1,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(43,11,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(44,12,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(45,12,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(46,12,45,'kyc_status','string',NULL,0,'response',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(47,12,45,'name','string',NULL,0,'response',1,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(48,13,NULL,'body','object',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(49,13,48,'materials','array',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(50,13,49,'item','string',NULL,0,'request',0,1794972631,1794972631);
INSERT INTO "knot_parameters" VALUES(51,13,NULL,'body','object',NULL,0,'response',0,1794972631,1794972631);
CREATE TABLE `knowledge_records` (`id` integer PRIMARY KEY AUTOINCREMENT,`source_type` text,`source_id` integer,`feature_id` integer,`title` text,`content` text,`checksum` text,`embedder_ver` text,`indexed_at` datetime,`created_at` datetime);
INSERT INTO "knowledge_records" VALUES(1,'frozen_spec',1,1,'[对公账户余额查询] spec 冻结 v1','# core-banking 分片：余额查询与缓存失效

## 接口
- GET /api/v1/accounts/{id}/balance：返回 balance/currency，P99 < 200ms。

## 缓存
- key：core:balance:{account_id}，TTL 300s，string+json。
- 支付落账成功后删除该 key（saga 补偿顺序：先落账后删 key）。

## 数据
- accounts：余额快照来源；ledger_entries 复式记账；holds 冻结扣减可用余额。','f442c4f7ead59e325fce0e8122a611dc54133ce52eaddfe9d1ad1ba56c9179ea','local-v1','2026-11-18T03:30:31.918609Z','2026-11-18T03:30:31.918397Z');
INSERT INTO "knowledge_records" VALUES(2,'frozen_spec',0,1,'[对公账户余额查询] spec 冻结 v1','# 对公账户余额查询 技术方案

## 背景
对公客户在网银与柜面查询实时余额。余额来自 core-banking，缓存命中率低，支付成功后存在短暂脏读窗口。

## 方案
1. core-banking 提供 GET /api/v1/accounts/{id}/balance，多币种（CNY/USD/HKD），P99 < 200ms。
2. 余额写 core:balance:{account_id}（TTL 300s）；支付 saga 落账成功后删除该 key（TBD：binlog 推送或双删，待架构评审）。
3. 查询回源走复式记账余额快照；审计日志记录每次查询。

## 非功能
- 并发 1000 QPS 不降级；审计日志全量落盘。','910d2a048b1229da6ec7c235e2d9ae0f7ca8b1e6a67b72f42ff96c0f3aa0a236','local-v1',NULL,'2026-11-18T11:30:31.918642+08:00');
INSERT INTO "knowledge_records" VALUES(3,'release_pkg',1,1,'[对公账户余额查询] 发布 v1.0.0','Feature: 对公账户余额查询 发布 v1.0.0。余额查询接口上线，缓存 300s，支付成功即时失效。

恢复上一版本；按发布单反向执行。

## 用例执行
- 通过 0
- 失败 0
','49ac585336518b948c137cd476fae42dea5c08df541b3b32b99c5f34c6d26b73','local-v1','2026-11-18T03:30:31.918901Z','2026-11-18T03:30:31.918715Z');
CREATE TABLE `menu_registry` (`key` text,`label` text,`group` text,`scope` text,`required_action` text,`sort` integer,`enabled` numeric DEFAULT true,PRIMARY KEY (`key`));
INSERT INTO "menu_registry" VALUES('sprints','Sprints','main.flow','project','feature:read',1,1);
INSERT INTO "menu_registry" VALUES('features','Features','main.flow','project','feature:read',2,1);
INSERT INTO "menu_registry" VALUES('system-requirements','System Requirements','main.flow','project','feature:read',3,1);
INSERT INTO "menu_registry" VALUES('test-cases','Test Cases','main.flow','project','feature:read',4,1);
INSERT INTO "menu_registry" VALUES('defects','Defects','main.flow','project','feature:read',5,1);
INSERT INTO "menu_registry" VALUES('releases','Releases','main.flow','project','feature:read',6,1);
INSERT INTO "menu_registry" VALUES('pipelines','Pipelines','main.flow','project','feature:read',7,0);
INSERT INTO "menu_registry" VALUES('chat','Chat','main.flow','project','chat:use',8,1);
INSERT INTO "menu_registry" VALUES('workflows','Workflows','main.flow','project','feature:read',9,1);
INSERT INTO "menu_registry" VALUES('apis','APIs','main.design','project','feature:read',1,1);
INSERT INTO "menu_registry" VALUES('redis-keys','Cache Design','main.design','project','feature:read',2,1);
INSERT INTO "menu_registry" VALUES('database-designs','Database Designs','main.design','project','feature:read',3,1);
INSERT INTO "menu_registry" VALUES('enum-designs','Enum Designs','main.design','project','feature:read',4,1);
INSERT INTO "menu_registry" VALUES('knowledge-base','Knowledge Base','main.kb','project','feature:read',1,1);
INSERT INTO "menu_registry" VALUES('projects','Projects','main.materials','global','material:write',1,1);
INSERT INTO "menu_registry" VALUES('repos','Services & Repos','main.materials','global','material:write',2,1);
INSERT INTO "menu_registry" VALUES('databases','Databases','main.materials','global','material:write',3,1);
INSERT INTO "menu_registry" VALUES('general','General','settings.general','global','feature:read',1,1);
INSERT INTO "menu_registry" VALUES('llm','Model Settings','settings.ai','global','llm:write',1,1);
INSERT INTO "menu_registry" VALUES('plugins','Plugins','settings.ai','global','plugin:write',2,1);
INSERT INTO "menu_registry" VALUES('templates','Templates','settings.ai','project','entity:write',3,1);
INSERT INTO "menu_registry" VALUES('probes','Probes','settings.env','project','entity:write',1,1);
INSERT INTO "menu_registry" VALUES('org','Organization & Roles','settings.env','global','org:write',2,1);
INSERT INTO "menu_registry" VALUES('audit','Audit Log','settings.env','global','audit:read',3,1);
INSERT INTO "menu_registry" VALUES('dashboard','Dashboard','main','project','feature:read',1,0);
CREATE TABLE `menu_visibility` (`role` text,`menu_key` text,`hidden` numeric,`updated_at` datetime,PRIMARY KEY (`role`,`menu_key`));
CREATE TABLE `perception_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`kinds` text,`status` text,`result` text,`batch_id` integer,`created_at` datetime,`started_at` datetime,`finished_at` datetime);
CREATE TABLE plans (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  created_at TEXT NOT NULL);
CREATE TABLE `plugin_items` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`registry_id` integer,`source_type` text,`version` text,`rev` text,`enabled` numeric,`installed_by` text,`origin_run_id` integer,`created_at` datetime,`updated_at` datetime);
CREATE TABLE `plugin_registries` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`git_url` text,`added_by` text,`created_at` datetime);
CREATE TABLE `prd_documents` (`id` integer PRIMARY KEY AUTOINCREMENT,`feature_id` integer NOT NULL,`original_name` text NOT NULL,`ext` text NOT NULL,`mime_type` text NOT NULL,`size` integer,`sha256` text NOT NULL,`source` text NOT NULL,`status` text NOT NULL DEFAULT "parsing",`parsed_markdown` text,`chars` integer,`tables` integer,`images` integer,`images_done` integer,`degraded` text,`created_by` text,`created_at` datetime,`updated_at` datetime);
CREATE TABLE `probes` (`id` integer PRIMARY KEY AUTOINCREMENT,`kind` text,`name` text,`path` text,`version` text,`detail_json` text,`discovered_at` datetime);
CREATE TABLE `project_members` (`project_id` integer,`user_id` integer,`role` text DEFAULT "member",PRIMARY KEY (`project_id`,`user_id`),CONSTRAINT `fk_project_members_user` FOREIGN KEY (`user_id`) REFERENCES `users`(`id`));
INSERT INTO "project_members" VALUES(1,2,'owner');
INSERT INTO "project_members" VALUES(1,3,'maintainer');
INSERT INTO "project_members" VALUES(1,6,'maintainer');
INSERT INTO "project_members" VALUES(1,4,'member');
INSERT INTO "project_members" VALUES(1,5,'member');
CREATE TABLE `project_role_matrix` (`project_role` text,`action` text,`allowed` numeric,PRIMARY KEY (`project_role`,`action`));
INSERT INTO "project_role_matrix" VALUES('owner','entity:write',1);
INSERT INTO "project_role_matrix" VALUES('owner','org:write',1);
INSERT INTO "project_role_matrix" VALUES('owner','gate:confirm',1);
INSERT INTO "project_role_matrix" VALUES('maintainer','entity:write',1);
INSERT INTO "project_role_matrix" VALUES('maintainer','org:write',1);
INSERT INTO "project_role_matrix" VALUES('maintainer','gate:confirm',1);
INSERT INTO "project_role_matrix" VALUES('owner','kb:write',1);
INSERT INTO "project_role_matrix" VALUES('maintainer','kb:write',1);
CREATE TABLE `projects` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`name` text,`description` text,`group_name` text,`start_date` text,`end_date` text,`created_at` datetime);
INSERT INTO "projects" VALUES(1,'P0001','Jiade 银行微缩系统','预置 7 微服务银行系统，演示 Sentia 感知一家公司','development','','','2026-11-18T03:30:31.570805Z');
CREATE TABLE `redis_keys` (`id` integer PRIMARY KEY AUTOINCREMENT,`repo_id` integer,`feature_id` integer,`key_pattern` text,`ttl` text,`value_struct` text,`serialization` text,`scenario` text,`status` text,`source` text,`created_at` datetime);
INSERT INTO "redis_keys" VALUES(1,1,0,'core:balance:{account_id}','300s','string','json','余额缓存，支付/查询共用','confirmed','manual','2026-11-18T03:30:31.911733Z');
INSERT INTO "redis_keys" VALUES(2,1,0,'core:hold:{account_id}','-1','string','json','冻结标记','confirmed','manual','2026-11-18T03:30:31.912006Z');
INSERT INTO "redis_keys" VALUES(3,3,0,'pay:idemp:{order_no}','24h','string','json','支付幂等键','confirmed','manual','2026-11-18T03:30:31.912196Z');
INSERT INTO "redis_keys" VALUES(4,5,0,'risk:score:{customer_id}','600s','hash','json','评分缓存','confirmed','manual','2026-11-18T03:30:31.912368Z');
INSERT INTO "redis_keys" VALUES(5,6,0,'loan:limit:{customer_id}','3600s','string','json','贷款额度缓存','confirmed','manual','2026-11-18T03:30:31.912535Z');
CREATE TABLE `releases` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`version` text,`release_note` text,`rollback_note` text,`status` text DEFAULT "draft",`webhook_status` text,`payload_json` text,`created_at` datetime);
INSERT INTO "releases" VALUES(1,'RL0001',1,'v1.0.0','Feature: 对公账户余额查询 发布 v1.0.0。余额查询接口上线，缓存 300s，支付成功即时失效。','恢复上一版本；按发布单反向执行。','archived','','','2026-11-18T03:30:31.918154Z');
CREATE TABLE `repo_calls` (`from_repo_id` integer,`to_repo_id` integer,`kind` text,`note` text,PRIMARY KEY (`from_repo_id`,`to_repo_id`,`kind`));
INSERT INTO "repo_calls" VALUES(1,3,'mq','bank.events core.* 结果事件');
INSERT INTO "repo_calls" VALUES(2,1,'grpc','CustomerQueryService 只读查询');
INSERT INTO "repo_calls" VALUES(3,1,'grpc','AccountQueryService 余额/冻结查询');
INSERT INTO "repo_calls" VALUES(3,2,'grpc','CustomerReader 客户校验');
INSERT INTO "repo_calls" VALUES(3,5,'mq','bank.commands 支付授权（saga forward）');
INSERT INTO "repo_calls" VALUES(3,1,'mq','bank.commands saga 前向 + 冲正补偿');
INSERT INTO "repo_calls" VALUES(4,2,'grpc','CustomerReader');
INSERT INTO "repo_calls" VALUES(4,3,'mq','bank.events payment.completed 消费');
INSERT INTO "repo_calls" VALUES(5,2,'grpc','CustomerReader 黑名单/评分');
INSERT INTO "repo_calls" VALUES(5,3,'mq','bank.events risk.* 结果事件');
INSERT INTO "repo_calls" VALUES(6,2,'grpc','CustomerReader');
INSERT INTO "repo_calls" VALUES(7,2,'grpc','CustomerReader');
CREATE TABLE `repo_files` (`repo_id` integer,`path` text,`size` integer,`content_hash` text,PRIMARY KEY (`repo_id`,`path`));
CREATE TABLE `repo_groups` (`repo_id` integer,`group_id` integer,PRIMARY KEY (`repo_id`,`group_id`));
INSERT INTO "repo_groups" VALUES(1,2);
INSERT INTO "repo_groups" VALUES(2,6);
INSERT INTO "repo_groups" VALUES(3,1);
INSERT INTO "repo_groups" VALUES(4,5);
INSERT INTO "repo_groups" VALUES(5,4);
INSERT INTO "repo_groups" VALUES(6,3);
INSERT INTO "repo_groups" VALUES(7,7);
CREATE TABLE `repos` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`project_id` integer,`name` text,`url` text,`local_path` text,`last_head` text,`token_enc` text,`branch_strategy` text,`default_branch` text DEFAULT "main",`description` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "repos" VALUES(1,'RP0001',1,'core-banking','/var/folders/18/v2786l8n19566q71hxm5f4vh0000gn/T/sentia-fixture-gen-yrmkebt5/data/demo-repos/core-banking','','','','trunk-based','main','核心账务：活期/定存、复式记账、余额、过账/冲正、资金冻结（hold/place/release/capture）','2026-11-18T03:30:31.863415Z','2026-11-18T03:30:31.863415Z');
INSERT INTO "repos" VALUES(2,'RP0002',1,'customer','/var/folders/18/v2786l8n19566q71hxm5f4vh0000gn/T/sentia-fixture-gen-yrmkebt5/data/demo-repos/customer','','','','trunk-based','main','客户中心：客户信息、账户关系、KYC、gRPC 查询服务','2026-11-18T03:30:31.867693Z','2026-11-18T03:30:31.867693Z');
INSERT INTO "repos" VALUES(3,'RP0003',1,'payment','/var/folders/18/v2786l8n19566q71hxm5f4vh0000gn/T/sentia-fixture-gen-yrmkebt5/data/demo-repos/payment','','','','trunk-based','main','支付：转账、商户、消费、durable 支付工作流引擎（saga 前向+补偿）','2026-11-18T03:30:31.871499Z','2026-11-18T03:30:31.871499Z');
INSERT INTO "repos" VALUES(4,'RP0004',1,'reward','/var/folders/18/v2786l8n19566q71hxm5f4vh0000gn/T/sentia-fixture-gen-yrmkebt5/data/demo-repos/reward','','','','trunk-based','main','权益：积分、优惠券、活动','2026-11-18T03:30:31.875412Z','2026-11-18T03:30:31.875412Z');
INSERT INTO "repos" VALUES(5,'RP0005',1,'risk','/var/folders/18/v2786l8n19566q71hxm5f4vh0000gn/T/sentia-fixture-gen-yrmkebt5/data/demo-repos/risk','','','','trunk-based','main','风控：规则、事件、黑名单、支付授权（authorize/void）','2026-11-18T03:30:31.879037Z','2026-11-18T03:30:31.879037Z');
INSERT INTO "repos" VALUES(6,'RP0006',1,'loan','/var/folders/18/v2786l8n19566q71hxm5f4vh0000gn/T/sentia-fixture-gen-yrmkebt5/data/demo-repos/loan','','','','trunk-based','main','信贷：借据、还款、逾期、余额快照','2026-11-18T03:30:31.882702Z','2026-11-18T03:30:31.882702Z');
INSERT INTO "repos" VALUES(7,'RP0007',1,'wealth','/var/folders/18/v2786l8n19566q71hxm5f4vh0000gn/T/sentia-fixture-gen-yrmkebt5/data/demo-repos/wealth','','','','trunk-based','main','财富：产品、净值、持仓、订单、收益','2026-11-18T03:30:31.886217Z','2026-11-18T03:30:31.886217Z');
CREATE TABLE `requirement_repos` (`requirement_id` integer,`repo_id` integer,`reason` text,PRIMARY KEY (`requirement_id`,`repo_id`));
CREATE TABLE `requirements` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`title` text,`description` text,`ambiguity` text,`created_at` datetime);
INSERT INTO "requirements" VALUES(1,'BR0001',1,'对公账户余额查询','','','2026-11-18T03:30:31.915984Z');
INSERT INTO "requirements" VALUES(2,'BR0002',1,'对公账户余额查询（PRD 示例）','','','2026-11-18T03:30:31.916074Z');
INSERT INTO "requirements" VALUES(3,'BR0003',1,'背景','对公客户需要在网银与柜面查询实时余额。当前余额来自 core-banking，缓存命中率低。
','','2026-11-18T03:30:31.916123Z');
INSERT INTO "requirements" VALUES(4,'BR0004',1,'功能要求','1. 提供按账户 ID 查询余额的 HTTP 接口，P99 < 200ms
2. 余额缓存 300s，支付成功必须即时失效（支付走 payment 的 saga，最终扣账在 core-banking）（TBD：是否采用 binlog 推送或双删，待架构评审）
3. 多币种支持：CNY/USD/HKD，币种范围可能扩展，暂不确定
','含歧义词「TBD」; 含歧义词「可能」; 含歧义词「暂不确定」','2026-11-18T03:30:31.916169Z');
INSERT INTO "requirements" VALUES(5,'BR0005',1,'非功能','- 并发 1000 QPS 不降级
- 审计日志记录每次查询
','','2026-11-18T03:30:31.916212Z');
INSERT INTO "requirements" VALUES(6,'BR0006',1,'验收标准','- 缓存命中与回源结果一致
- 支付后 1s 内余额刷新
','','2026-11-18T03:30:31.91625Z');
CREATE TABLE `role_matrix` (`role` text,`action` text,`allowed` numeric,PRIMARY KEY (`role`,`action`));
INSERT INTO "role_matrix" VALUES('product','feature:read',1);
INSERT INTO "role_matrix" VALUES('product','feature:write',1);
INSERT INTO "role_matrix" VALUES('product','gate:confirm',1);
INSERT INTO "role_matrix" VALUES('development','feature:read',1);
INSERT INTO "role_matrix" VALUES('development','feature:write',1);
INSERT INTO "role_matrix" VALUES('development','gate:confirm',1);
INSERT INTO "role_matrix" VALUES('development','entity:write',1);
INSERT INTO "role_matrix" VALUES('testing','feature:read',1);
INSERT INTO "role_matrix" VALUES('testing','feature:write',1);
INSERT INTO "role_matrix" VALUES('testing','gate:confirm',1);
INSERT INTO "role_matrix" VALUES('operations','feature:read',1);
INSERT INTO "role_matrix" VALUES('operations','feature:write',0);
INSERT INTO "role_matrix" VALUES('operations','gate:confirm',1);
INSERT INTO "role_matrix" VALUES('architect','feature:read',1);
INSERT INTO "role_matrix" VALUES('architect','feature:write',0);
INSERT INTO "role_matrix" VALUES('architect','gate:confirm',1);
INSERT INTO "role_matrix" VALUES('admin','feature:read',1);
INSERT INTO "role_matrix" VALUES('admin','feature:write',1);
INSERT INTO "role_matrix" VALUES('admin','entity:write',1);
INSERT INTO "role_matrix" VALUES('admin','gate:confirm',1);
INSERT INTO "role_matrix" VALUES('admin','org:write',1);
INSERT INTO "role_matrix" VALUES('admin','matrix:write',1);
INSERT INTO "role_matrix" VALUES('product','entity:write',0);
INSERT INTO "role_matrix" VALUES('testing','entity:write',0);
INSERT INTO "role_matrix" VALUES('testing','testcase:write',1);
INSERT INTO "role_matrix" VALUES('development','testcase:write',0);
INSERT INTO "role_matrix" VALUES('admin','testcase:write',1);
INSERT INTO "role_matrix" VALUES('product','chat:use',1);
INSERT INTO "role_matrix" VALUES('development','chat:use',1);
INSERT INTO "role_matrix" VALUES('testing','chat:use',1);
INSERT INTO "role_matrix" VALUES('operations','chat:use',1);
INSERT INTO "role_matrix" VALUES('architect','chat:use',1);
INSERT INTO "role_matrix" VALUES('admin','chat:use',1);
INSERT INTO "role_matrix" VALUES('product','prd:write',1);
INSERT INTO "role_matrix" VALUES('development','prd:write',0);
INSERT INTO "role_matrix" VALUES('testing','prd:write',0);
INSERT INTO "role_matrix" VALUES('operations','prd:write',0);
INSERT INTO "role_matrix" VALUES('architect','prd:write',0);
INSERT INTO "role_matrix" VALUES('admin','prd:write',1);
INSERT INTO "role_matrix" VALUES('admin','llm:write',1);
INSERT INTO "role_matrix" VALUES('product','llm:write',0);
INSERT INTO "role_matrix" VALUES('development','llm:write',0);
INSERT INTO "role_matrix" VALUES('testing','llm:write',0);
INSERT INTO "role_matrix" VALUES('operations','llm:write',0);
INSERT INTO "role_matrix" VALUES('architect','llm:write',0);
INSERT INTO "role_matrix" VALUES('admin','plugin:write',1);
INSERT INTO "role_matrix" VALUES('product','plugin:write',0);
INSERT INTO "role_matrix" VALUES('development','plugin:write',0);
INSERT INTO "role_matrix" VALUES('testing','plugin:write',0);
INSERT INTO "role_matrix" VALUES('operations','plugin:write',0);
INSERT INTO "role_matrix" VALUES('architect','plugin:write',0);
INSERT INTO "role_matrix" VALUES('admin','audit:read',1);
INSERT INTO "role_matrix" VALUES('architect','audit:read',1);
INSERT INTO "role_matrix" VALUES('product','audit:read',0);
INSERT INTO "role_matrix" VALUES('development','audit:read',0);
INSERT INTO "role_matrix" VALUES('testing','audit:read',0);
INSERT INTO "role_matrix" VALUES('operations','audit:read',0);
INSERT INTO "role_matrix" VALUES('admin','material:write',1);
INSERT INTO "role_matrix" VALUES('project_admin','material:write',1);
INSERT INTO "role_matrix" VALUES('product','material:write',0);
INSERT INTO "role_matrix" VALUES('development','material:write',0);
INSERT INTO "role_matrix" VALUES('testing','material:write',0);
INSERT INTO "role_matrix" VALUES('operations','material:write',0);
INSERT INTO "role_matrix" VALUES('architect','material:write',0);
INSERT INTO "role_matrix" VALUES('testing','defect:write',1);
INSERT INTO "role_matrix" VALUES('development','defect:write',1);
INSERT INTO "role_matrix" VALUES('admin','defect:write',1);
INSERT INTO "role_matrix" VALUES('admin','kb:write',1);
INSERT INTO "role_matrix" VALUES('project_admin','kb:write',0);
INSERT INTO "role_matrix" VALUES('product','kb:write',0);
INSERT INTO "role_matrix" VALUES('development','kb:write',0);
INSERT INTO "role_matrix" VALUES('testing','kb:write',0);
INSERT INTO "role_matrix" VALUES('operations','kb:write',0);
INSERT INTO "role_matrix" VALUES('architect','kb:write',0);
CREATE TABLE `schema_diffs` (`id` integer PRIMARY KEY AUTOINCREMENT,`database_id` integer,`from_version` integer,`to_version` integer,`diff_json` text,`created_at` datetime);
CREATE TABLE `schema_snapshots` (`id` integer PRIMARY KEY AUTOINCREMENT,`database_id` integer,`version` integer,`schema_json` text,`created_at` datetime);
CREATE TABLE `sessions` (`token` text,`user_id` integer,`created_at` datetime,`expires_at` datetime,PRIMARY KEY (`token`));
CREATE TABLE `settings` (`key` text,`value` text,`is_secret` integer,`updated_at` datetime,PRIMARY KEY (`key`));
INSERT INTO "settings" VALUES('tpl.rollout.backfill','1',0,'2026-11-18T03:30:31.51271Z');
INSERT INTO "settings" VALUES('redis_keys.backfill','1',0,'2026-11-18T03:30:31.512781Z');
INSERT INTO "settings" VALUES('scale.updatedat.backfill','1',0,'2026-11-18T03:30:31.512839Z');
INSERT INTO "settings" VALUES('rbac.prdsplit.backfill','1',0,'2026-11-18T03:30:31.517825Z');
INSERT INTO "settings" VALUES('i18n.backfill','1',0,'2026-11-18T03:30:31.518626Z');
CREATE TABLE specs (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  feature_id INTEGER NOT NULL,
		  system_requirement_id INTEGER,
		  content TEXT NOT NULL,
		  version INTEGER NOT NULL,
		  frozen INTEGER NOT NULL DEFAULT 0,
		  created_at TEXT NOT NULL);
INSERT INTO "specs" VALUES(1,1,NULL,'# 对公账户余额查询 技术方案

## 背景
对公客户在网银与柜面查询实时余额。余额来自 core-banking，缓存命中率低，支付成功后存在短暂脏读窗口。

## 方案
1. core-banking 提供 GET /api/v1/accounts/{id}/balance，多币种（CNY/USD/HKD），P99 < 200ms。
2. 余额写 core:balance:{account_id}（TTL 300s）；支付 saga 落账成功后删除该 key（TBD：binlog 推送或双删，待架构评审）。
3. 查询回源走复式记账余额快照；审计日志记录每次查询。

## 非功能
- 并发 1000 QPS 不降级；审计日志全量落盘。',1,1,'2026-11-18T03:30:31.917965Z');
INSERT INTO "specs" VALUES(2,1,NULL,'# 对公账户余额查询 技术方案

## 背景
对公客户在网银与柜面查询实时余额。余额来自 core-banking，缓存命中率低，支付成功后存在短暂脏读窗口。

## 方案
1. core-banking 提供 GET /api/v1/accounts/{id}/balance，多币种（CNY/USD/HKD），P99 < 200ms。
2. 余额写 core:balance:{account_id}（TTL 300s）；支付 saga 落账成功后删除该 key（TBD：binlog 推送或双删，待架构评审）。
3. 查询回源走复式记账余额快照；审计日志记录每次查询。

## 非功能
- 并发 1000 QPS 不降级；审计日志全量落盘。',2,0,'2026-11-18T03:30:31.918027Z');
INSERT INTO "specs" VALUES(3,1,1,'# core-banking 分片：余额查询与缓存失效

## 接口
- GET /api/v1/accounts/{id}/balance：返回 balance/currency，P99 < 200ms。

## 缓存
- key：core:balance:{account_id}，TTL 300s，string+json。
- 支付落账成功后删除该 key（saga 补偿顺序：先落账后删 key）。

## 数据
- accounts：余额快照来源；ledger_entries 复式记账；holds 冻结扣减可用余额。',1,1,'2026-11-18T03:30:31.918071Z');
INSERT INTO "specs" VALUES(4,1,1,'# core-banking 分片：余额查询与缓存失效

## 接口
- GET /api/v1/accounts/{id}/balance：返回 balance/currency，P99 < 200ms。

## 缓存
- key：core:balance:{account_id}，TTL 300s，string+json。
- 支付落账成功后删除该 key（saga 补偿顺序：先落账后删 key）。

## 数据
- accounts：余额快照来源；ledger_entries 复式记账；holds 冻结扣减可用余额。',2,0,'2026-11-18T03:30:31.918132Z');
CREATE TABLE `sprints` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`project_id` integer,`name` text,`start_date` text,`end_date` text);
INSERT INTO "sprints" VALUES(1,'SP0001',1,'迭代 1','2026-11-09','2026-11-22');
CREATE TABLE `system_requirements` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`repo_id` integer,`requirement_id` integer,`title` text,`description` text,`sort_order` integer,`created_by` text,`created_at` datetime,`updated_at` datetime);
INSERT INTO "system_requirements" VALUES(1,'SR0001',1,1,0,'余额查询与缓存失效','core-banking 提供按账户 ID 的余额查询接口；支付落账成功后失效 core:balance 缓存。',1,'demo','2026-11-18T03:30:31.917798Z','2026-11-18T03:30:31.917798Z');
CREATE TABLE `templates` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`kind` text,`content` text,`version` integer,`is_default` numeric,`rollout` integer DEFAULT 100,`created_at` datetime);
INSERT INTO "templates" VALUES(1,'Spec Default','spec','# Feature Specification: {{feature_title}}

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
',1,1,100,'2026-11-18T03:30:31.519375Z');
INSERT INTO "templates" VALUES(2,'Plan Default','plan','# Implementation Plan: {{feature_title}}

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
',1,1,100,'2026-11-18T03:30:31.519461Z');
INSERT INTO "templates" VALUES(3,'Testcase Default','testcase','# Test Case: {{requirement_title}}

**Story**: {{us_id}} | **Requirement**: {{fr_id}} | **Priority**: {{priority}}

## Acceptance Scenario

- **Given** {{given}}
- **When** {{when}}
- **Then** {{expected}}

## 执行环境

{{env_runtime}}
',1,1,100,'2026-11-18T03:30:31.519519Z');
INSERT INTO "templates" VALUES(4,'Release Default','release','# Release {{version}}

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
',1,1,100,'2026-11-18T03:30:31.519574Z');
INSERT INTO "templates" VALUES(5,'Perception Default','perception','# 感知任务：设计物料提取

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
',1,1,100,'2026-11-18T03:30:31.519691Z');
CREATE TABLE `test_cases` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`requirement_id` integer,`system_requirement_id` integer,`title` text,`preconditions` text,`steps` text,`expected` text,`env_runtime` text,`result` text,`created_at` datetime);
CREATE TABLE `user_groups` (`user_id` integer,`group_id` integer,PRIMARY KEY (`user_id`,`group_id`));
INSERT INTO "user_groups" VALUES(2,1);
INSERT INTO "user_groups" VALUES(3,2);
INSERT INTO "user_groups" VALUES(4,3);
INSERT INTO "user_groups" VALUES(5,4);
INSERT INTO "user_groups" VALUES(6,5);
INSERT INTO "user_groups" VALUES(7,6);
CREATE TABLE `users` (`id` integer PRIMARY KEY AUTOINCREMENT,`email` text,`name` text,`password_hash` text,`is_admin` numeric,`credential_state` text DEFAULT "normal",`initial_password` text,`active_group` text DEFAULT "产品",`created_at` datetime);
INSERT INTO "users" VALUES(1,'admin@sentia.local','系统管理员','$2a$10$6AmTQCSuthUdfeygzalK4uLL2SDbacq.7IRN2BcJTMcBWdZP6fm7u',1,'normal','','product','2026-11-18T03:30:31.568911Z');
INSERT INTO "users" VALUES(2,'pm@jiade.demo','产品经理','$2a$10$ZoHI9I.t4sOSmkIeOz2GFeuKZEe2fCjjUIcgg4ONfd0YD4cEkePB2',0,'normal','','product','2026-11-18T03:30:31.618798Z');
INSERT INTO "users" VALUES(3,'dev@jiade.demo','开发组长','$2a$10$1/a8C5RCzMI4BSm8dOsgjOziDB870fc.Bo.RkQLWR0Osb2I7g6JDK',0,'normal','','development','2026-11-18T03:30:31.66758Z');
INSERT INTO "users" VALUES(4,'qa@jiade.demo','测试工程师','$2a$10$EOjtbjiaWbPN3Fz5LY4vcuG5EO68qSiAKWxxWcByMpRfjiLRUyRiO',0,'normal','','testing','2026-11-18T03:30:31.715893Z');
INSERT INTO "users" VALUES(5,'ops@jiade.demo','运维工程师','$2a$10$8jic1PPnYkoQzBngzl4w/eOtcBSMEMMuw27IYEbtCWzl9qzA559Aa',0,'normal','','operations','2026-11-18T03:30:31.76455Z');
INSERT INTO "users" VALUES(6,'arch@jiade.demo','架构师','$2a$10$8Yhh7V8F8Bchk3TsKgjDG.08ZtJrrTP8.98i8LBXUjS1r6bsbIKoe',0,'normal','','architect','2026-11-18T03:30:31.813359Z');
INSERT INTO "users" VALUES(7,'padmin@jiade.demo','项目管理','$2a$10$8QTnu9RHhUpK1NpegYraEuoFC3UTOc0PwQQooLca34SBbWjUcY4S2',0,'normal','','project_admin','2026-11-18T03:30:31.861969Z');
CREATE TABLE `vec_chunks` (`id` integer PRIMARY KEY AUTOINCREMENT,`entity_type` text,`entity_id` integer,`title` text,`chunk_text` text,`allowed_roles` text,`embedder_ver` text,`created_at` datetime);
INSERT INTO "vec_chunks" VALUES(1,'api',1,'接口 网关路由转发','HTTP ANY /api/v1/**
统一入口，按路径前缀路由到下游服务。','[]','local-v1','2026-11-18T03:30:31.892631Z');
INSERT INTO "vec_chunks" VALUES(2,'api',2,'接口 查询余额','HTTP GET /api/v1/accounts/{id}/balance
查询账户余额，支持多币种。','[]','local-v1','2026-11-18T03:30:31.898778Z');
INSERT INTO "vec_chunks" VALUES(3,'api',3,'接口 账户开户','HTTP POST /api/v1/accounts
对公/对私账户开户。','[]','local-v1','2026-11-18T03:30:31.899296Z');
INSERT INTO "vec_chunks" VALUES(4,'api',4,'接口 冻结账户','HTTP POST /api/v1/accounts/{id}/freeze
风控命中后冻结账户。','[]','local-v1','2026-11-18T03:30:31.899654Z');
INSERT INTO "vec_chunks" VALUES(5,'api',5,'接口 创建支付单','HTTP POST /api/v1/payments
收单主流程。','[]','local-v1','2026-11-18T03:30:31.90011Z');
INSERT INTO "vec_chunks" VALUES(6,'api',6,'接口 支付回调','HTTP POST /api/v1/payments/callback
渠道回调，幂等处理。','[]','local-v1','2026-11-18T03:30:31.900412Z');
INSERT INTO "vec_chunks" VALUES(7,'api',7,'接口 贷款申请','HTTP POST /api/v1/loans
贷款申请受理，TBD 额度上限待确认。','[]','local-v1','2026-11-18T03:30:31.900899Z');
INSERT INTO "vec_chunks" VALUES(8,'api',8,'接口 贷款审批','HTTP POST /api/v1/loans/{id}/approve
审批流，调用风控评分。','[]','local-v1','2026-11-18T03:30:31.901225Z');
INSERT INTO "vec_chunks" VALUES(9,'api',9,'接口 风控评分','HTTP POST /api/v1/risk/score
实时评分，RPC 供贷款/支付调用。','[]','local-v1','2026-11-18T03:30:31.901644Z');
INSERT INTO "vec_chunks" VALUES(10,'api',10,'接口 黑名单检查','HTTP POST /api/v1/risk/blacklist
名单筛查。','[]','local-v1','2026-11-18T03:30:31.902151Z');
INSERT INTO "vec_chunks" VALUES(11,'api',11,'接口 积分发放','HTTP POST /api/v1/notifications
异步通知下发。','[]','local-v1','2026-11-18T03:30:31.902646Z');
INSERT INTO "vec_chunks" VALUES(12,'api',12,'接口 客户详情','HTTP GET /api/v1/customers/{id}
客户 360 视图。','[]','local-v1','2026-11-18T03:30:31.903074Z');
INSERT INTO "vec_chunks" VALUES(13,'api',13,'接口 KYC 提交','HTTP POST /api/v1/customers/{id}/kyc
KYC 材料提交与核验。','[]','local-v1','2026-11-18T03:30:31.903468Z');
INSERT INTO "vec_chunks" VALUES(14,'redis_key',1,'Redis key core:balance:{account_id}','key=core:balance:{account_id} ttl=300s value=string 序列化=json 场景=余额缓存，支付/查询共用','[]','local-v1','2026-11-18T03:30:31.911876Z');
INSERT INTO "vec_chunks" VALUES(15,'redis_key',2,'Redis key core:hold:{account_id}','key=core:hold:{account_id} ttl=-1 value=string 序列化=json 场景=冻结标记','[]','local-v1','2026-11-18T03:30:31.9121Z');
INSERT INTO "vec_chunks" VALUES(16,'redis_key',3,'Redis key pay:idemp:{order_no}','key=pay:idemp:{order_no} ttl=24h value=string 序列化=json 场景=支付幂等键','[]','local-v1','2026-11-18T03:30:31.912288Z');
INSERT INTO "vec_chunks" VALUES(17,'redis_key',4,'Redis key risk:score:{customer_id}','key=risk:score:{customer_id} ttl=600s value=hash 序列化=json 场景=评分缓存','[]','local-v1','2026-11-18T03:30:31.912458Z');
INSERT INTO "vec_chunks" VALUES(18,'redis_key',5,'Redis key loan:limit:{customer_id}','key=loan:limit:{customer_id} ttl=3600s value=string 序列化=json 场景=贷款额度缓存','[]','local-v1','2026-11-18T03:30:31.912631Z');
INSERT INTO "vec_chunks" VALUES(19,'feature',1,'Feature: 对公账户余额查询','对公账户余额查询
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
- 支付后 1s 内余额刷新','[]','local-v1','2026-11-18T03:30:31.91287Z');
INSERT INTO "vec_chunks" VALUES(20,'requirement',1,'需求条目 #1: 对公账户余额查询','对公账户余额查询

歧义: ','[]','local-v1','2026-11-18T03:30:31.916555Z');
INSERT INTO "vec_chunks" VALUES(21,'requirement',2,'需求条目 #2: 对公账户余额查询（PRD 示例）','对公账户余额查询（PRD 示例）

歧义: ','[]','local-v1','2026-11-18T03:30:31.916848Z');
INSERT INTO "vec_chunks" VALUES(22,'requirement',3,'需求条目 #3: 背景','背景
对公客户需要在网银与柜面查询实时余额。当前余额来自 core-banking，缓存命中率低。

歧义: ','[]','local-v1','2026-11-18T03:30:31.917026Z');
INSERT INTO "vec_chunks" VALUES(23,'requirement',4,'需求条目 #4: 功能要求','功能要求
1. 提供按账户 ID 查询余额的 HTTP 接口，P99 < 200ms
2. 余额缓存 300s，支付成功必须即时失效（支付走 payment 的 saga，最终扣账在 core-banking）（TBD：是否采用 binlog 推送或双删，待架构评审）
3. 多币种支持：CNY/USD/HKD，币种范围可能扩展，暂不确定

歧义: 含歧义词「TBD」; 含歧义词「可能」; 含歧义词「暂不确定」','[]','local-v1','2026-11-18T03:30:31.91719Z');
INSERT INTO "vec_chunks" VALUES(24,'requirement',5,'需求条目 #5: 非功能','非功能
- 并发 1000 QPS 不降级
- 审计日志记录每次查询

歧义: ','[]','local-v1','2026-11-18T03:30:31.917381Z');
INSERT INTO "vec_chunks" VALUES(25,'requirement',6,'需求条目 #6: 验收标准','验收标准
- 缓存命中与回源结果一致
- 支付后 1s 内余额刷新

歧义: ','[]','local-v1','2026-11-18T03:30:31.917506Z');
INSERT INTO "vec_chunks" VALUES(26,'archive',1,'[对公账户余额查询] spec 冻结 v1','# core-banking 分片：余额查询与缓存失效

## 接口
- GET /api/v1/accounts/{id}/balance：返回 balance/currency，P99 < 200ms。

## 缓存
- key：core:balance:{account_id}，TTL 300s，string+json。
- 支付落账成功后删除该 key（saga 补偿顺序：先落账后删 key）。

## 数据
- accounts：余额快照来源；ledger_entries 复式记账；holds 冻结扣减可用余额。','[]','local-v1','2026-11-18T03:30:31.918516Z');
INSERT INTO "vec_chunks" VALUES(27,'archive',3,'[对公账户余额查询] 发布 v1.0.0','Feature: 对公账户余额查询 发布 v1.0.0。余额查询接口上线，缓存 300s，支付成功即时失效。

恢复上一版本；按发布单反向执行。

## 用例执行
- 通过 0
- 失败 0
','[]','local-v1','2026-11-18T03:30:31.918821Z');
CREATE TABLE `workflow_nodes` (`run_id` integer,`node_id` text,`step` integer,`title` text,`status` text DEFAULT "pending",`input_json` text,`output_json` text,`snapshot_version` integer,`gate_role` text,`gate_comment` text,`reject_target` text,`error` text,`assignee` text,`updated_at` datetime,PRIMARY KEY (`run_id`,`node_id`));
INSERT INTO "workflow_nodes" VALUES(1,'B1',1,'上传产品文档','waiting_gate','{"count":6,"requirement_ids":[1,2,3,4,5,6]}','{}',2,'product','','','','','2026-11-18T03:30:31.917668Z');
INSERT INTO "workflow_nodes" VALUES(1,'B2',2,'挂靠微服务','pending','','',0,'development','','','','','2026-11-18T03:30:31.913953Z');
INSERT INTO "workflow_nodes" VALUES(1,'B3',3,'探索','pending','','',0,'development','','','','','2026-11-18T03:30:31.913995Z');
INSERT INTO "workflow_nodes" VALUES(1,'B4',4,'生成 spec','pending','','',0,'architect','','','','','2026-11-18T03:30:31.914034Z');
INSERT INTO "workflow_nodes" VALUES(1,'B5',5,'生成 plan','pending','','',0,'development','','','','','2026-11-18T03:30:31.914068Z');
INSERT INTO "workflow_nodes" VALUES(1,'B6',6,'生成测试用例','pending','','',0,'testing','','','','','2026-11-18T03:30:31.914121Z');
INSERT INTO "workflow_nodes" VALUES(1,'B7',7,'验收','pending','','',0,'product','','','','','2026-11-18T03:30:31.914188Z');
INSERT INTO "workflow_nodes" VALUES(1,'B8',8,'发布文档填写','pending','','',0,'operations','','','','','2026-11-18T03:30:31.914231Z');
CREATE TABLE `workflow_runs` (`id` integer PRIMARY KEY AUTOINCREMENT,`key` text NOT NULL DEFAULT "",`feature_id` integer,`status` text DEFAULT "running",`current_node` text DEFAULT "B1",`branch_of` integer,`created_by` text,`created_at` datetime,`updated_at` datetime,`template_versions` text);
INSERT INTO "workflow_runs" VALUES(1,'WR0001',1,'waiting_gate','B1',0,'demo','2026-11-18T03:30:31.912963Z','2026-11-18T03:30:31.917708Z','{"plan":{"name":"Plan Default","version":1},"release":{"name":"Release Default","version":1},"spec":{"name":"Spec Default","version":1},"testcase":{"name":"Testcase Default","version":1}}');
DELETE FROM "sqlite_sequence";
INSERT INTO "sqlite_sequence" VALUES('users',7);
INSERT INTO "sqlite_sequence" VALUES('groups_',6);
INSERT INTO "sqlite_sequence" VALUES('projects',1);
INSERT INTO "sqlite_sequence" VALUES('repos',7);
INSERT INTO "sqlite_sequence" VALUES('databases_',7);
INSERT INTO "sqlite_sequence" VALUES('kb_docs',0);
INSERT INTO "sqlite_sequence" VALUES('schema_snapshots',0);
INSERT INTO "sqlite_sequence" VALUES('schema_diffs',0);
INSERT INTO "sqlite_sequence" VALUES('redis_keys',5);
INSERT INTO "sqlite_sequence" VALUES('enum_designs',0);
INSERT INTO "sqlite_sequence" VALUES('database_designs',0);
INSERT INTO "sqlite_sequence" VALUES('test_cases',0);
INSERT INTO "sqlite_sequence" VALUES('templates',5);
INSERT INTO "sqlite_sequence" VALUES('features',1);
INSERT INTO "sqlite_sequence" VALUES('sprints',1);
INSERT INTO "sqlite_sequence" VALUES('releases',1);
INSERT INTO "sqlite_sequence" VALUES('probes',0);
INSERT INTO "sqlite_sequence" VALUES('requirements',6);
INSERT INTO "sqlite_sequence" VALUES('system_requirements',1);
INSERT INTO "sqlite_sequence" VALUES('defects',0);
INSERT INTO "sqlite_sequence" VALUES('defect_events',0);
INSERT INTO "sqlite_sequence" VALUES('workflow_runs',1);
INSERT INTO "sqlite_sequence" VALUES('chat_sessions',0);
INSERT INTO "sqlite_sequence" VALUES('chat_messages',0);
INSERT INTO "sqlite_sequence" VALUES('vec_chunks',27);
INSERT INTO "sqlite_sequence" VALUES('audit_logs',0);
INSERT INTO "sqlite_sequence" VALUES('agent_pipelines',0);
INSERT INTO "sqlite_sequence" VALUES('agent_pipeline_tasks',0);
INSERT INTO "sqlite_sequence" VALUES('agent_pipeline_events',0);
INSERT INTO "sqlite_sequence" VALUES('plugin_registries',0);
INSERT INTO "sqlite_sequence" VALUES('plugin_items',0);
INSERT INTO "sqlite_sequence" VALUES('perception_tasks',0);
INSERT INTO "sqlite_sequence" VALUES('knowledge_records',3);
INSERT INTO "sqlite_sequence" VALUES('prd_documents',0);
INSERT INTO "sqlite_sequence" VALUES('specs',4);
INSERT INTO "sqlite_sequence" VALUES('plans',0);
INSERT INTO "sqlite_sequence" VALUES('exploration_reports',0);
INSERT INTO "sqlite_sequence" VALUES('acceptance_reports',0);
INSERT INTO "sqlite_sequence" VALUES('artifacts',0);
INSERT INTO "sqlite_sequence" VALUES('knot_groups',7);
INSERT INTO "sqlite_sequence" VALUES('knot_apis',13);
INSERT INTO "sqlite_sequence" VALUES('knot_parameters',51);
COMMIT;
