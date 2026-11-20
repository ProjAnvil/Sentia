# ADR: 全库表名三段式 `<scope>_<domain>_<entity>`（2026-11-20）

背景：52 张 GORM/裸 SQL 表命名混杂（`groups_`/`databases_` 尾巴下划线规避 SQLite 保留字、单复数不一、无域前缀平铺、`settings` 两段名无域）。应用未发布、无兼容包袱——现在是不需要数据迁移的最后时机。

## 规则（封闭，新增域须走 ADR）

1. 三段强制：`<scope>_<domain>_<entity>`。scope ∈ {`sys`(平台自治理), `app`(用户业务产出)}；domain 封闭 11 词，与侧栏 IA 同构：`auth / org / rbac / core / material / design / kb / flow / quality / agent / chat`；entity ≤2 词。
2. 单复数统一复数；完形名词例外（`sys_rbac_matrix`、`sys_core_settings`）。全小写 snake_case。
3. 撞保留字改用词（`groups`→如 `teams`），禁止尾巴下划线补丁——加前缀后裸关键字冲突消失，`groups_`/`databases_` 尾巴已删。
4. `knot_*` 前缀是嵌入式引擎自有命名空间，等价自带 scope，不动。
5. 单一事实源：`internal/model/table.go` 导出全部表名常量（含裸 SQL 表与 vec0 虚表）；`TableName()` 与原生 SQL 一律引常量，keys registry 的 `Table` 字段同样引常量。

## 映射（58 行：52 常规模 + 5 裸 SQL 表 + 1 虚表）

| 域 | 旧 → 新 |
|---|---|
| auth | users→sys_auth_users；sessions→sys_auth_sessions |
| org | org_nodes→sys_org_nodes；user_org_nodes→sys_org_members；projects→app_org_projects；project_members→app_org_project_members |
| rbac | groups_→sys_rbac_groups；user_groups→sys_rbac_user_groups；role_matrix→sys_rbac_matrix；project_role_matrix→sys_rbac_project_matrix；menu_registry→sys_rbac_menus；menu_visibility→sys_rbac_menu_visibility |
| core | settings→sys_core_settings；key_counters→sys_core_key_counters；audit_logs→sys_core_audit_logs |
| material | repos→app_material_repos；repo_groups→app_material_repo_groups；repo_files→app_material_repo_files；repo_calls→app_material_repo_calls；databases_→app_material_databases；schema_snapshots→app_material_schema_snapshots；schema_diffs→app_material_schema_diffs；probes→app_material_probes；perception_tasks→app_material_perception_tasks |
| design | redis_keys→app_design_redis_keys；enum_designs→app_design_enums；database_designs→app_design_tables（避开 app_material_databases 一字之差） |
| kb | kb_docs→app_kb_docs；knowledge_records→app_kb_archives |
| flow | features→app_flow_features；sprints→app_flow_sprints；releases→app_flow_releases；requirements→app_flow_requirements；requirement_repos→app_flow_requirement_repos；feature_repos→app_flow_feature_repos；system_requirements→app_flow_system_requirements；workflow_runs→app_flow_runs；workflow_nodes→app_flow_nodes；prd_documents→app_flow_prds；templates→**sys**_flow_templates（生成引擎配置资产：全局共享+template:write 治理+run 版本 pin，判据是治理模式非内容形态）；裸 SQL：specs→app_flow_specs；plans→app_flow_plans；exploration_reports→app_flow_exploration_reports；acceptance_reports→app_flow_acceptance_reports；artifacts→app_flow_artifacts |
| quality | test_cases→app_quality_test_cases；defects→app_quality_defects；defect_comments→app_quality_defect_comments；defect_events→app_quality_defect_events |
| agent | agent_pipelines→app_agent_pipelines；agent_pipeline_tasks→app_agent_pipeline_tasks；agent_pipeline_events→app_agent_pipeline_events；plugin_registries→app_agent_plugin_registries；plugin_items→app_agent_plugins |
| chat | chat_sessions→app_chat_sessions；chat_messages→app_chat_messages；vec_chunks→app_chat_vec_chunks（跨源派生索引，归属唯一消费者 chat）；虚表 vec_chunks_vec→app_chat_vec_chunks_vec（store DDL 自控名，影子表由引擎派生） |

灰区裁决要点：执行数据（agent/perception）按「有状态机/心跳」判 app 不判 sys；schema_snapshots 无人工确认环归 material 不归 design；knowledge_records 是合规归档判 app。

## 实施记录

- `internal/model/table.go` 常量 + 全部 `TableName()` 改引常量；keys registry `Table` 字段引常量。
- 原生 SQL 上下文限定替换（FROM/JOIN/INTO/UPDATE/TABLE/EXISTS/ON/`.Table("x")`/`.Table("x AS a")`/`HasColumn`/sqlite_master 比对），约 45 文件；`users/settings/features` 等通用词严禁裸词替换（会误伤 `/api/users` 路由与菜单键——实操中确实踩到并回滚重放：菜单键 `specs/plans`、`settings.general` 组名曾被子串误伤）。
- fixture 再生（`gen_fixture.py`，vec0 排除前缀同步新名）而非字符串替换；旧开发库直接删文件重建（AutoMigrate 不 DROP 旧表）；索引名内嵌旧词（idx_specs_sr 等）留作后续清理。
- 全套验证：go ./... 全绿、GOOS=windows 过、e2e 167+1skip、integration 30/30。

## 否决的替代方案

- 保持现状+文档约定：无法阻止腐化，grep 不可判域。
- GORM NamingStrategy 程序化派生：虚表/关联表失控，字面量不可 grep。
- 按技术层分域（audit/config/data）：按实现而非产品语义切，域随实现漂移。
