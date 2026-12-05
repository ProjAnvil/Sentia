// Table-name registry (2026-11-20 naming ADR): every physical table is named in three
// segments <scope>_<domain>_<entity> — scope in {sys, app}, domain in the closed 11-word
// vocabulary (auth/org/rbac/core/material/design/kb/flow/quality/agent/chat, aligned with the
// sidebar IA), entity a <=2-word plural. TableName() methods and every raw-SQL table
// reference import from here, making this file the single source of truth for renames.
package model

const (
	TableAppAgentPipelineEvents     = "app_agent_pipeline_events"
	TableAppAgentPipelineTasks      = "app_agent_pipeline_tasks"
	TableAppAgentPipelines          = "app_agent_pipelines"
	TableAppAgentPluginRegistries   = "app_agent_plugin_registries"
	TableAppAgentPlugins            = "app_agent_plugins"
	TableAppChatAttachments         = "app_chat_attachments"
	TableAppChatMessages            = "app_chat_messages"
	TableAppChatNotifications       = "app_chat_notifications"
	TableAppChatToolPolicies        = "app_chat_tool_policies"
	TableAppChatSessions            = "app_chat_sessions"
	TableAppChatVecChunks           = "app_chat_vec_chunks"
	TableAppDesignEnums             = "app_design_enums"
	TableAppDesignRedisKeys         = "app_design_redis_keys"
	TableAppDesignTables            = "app_design_tables"
	TableAppFlowFeatureRepos        = "app_flow_feature_repos"
	TableAppFlowFeatures            = "app_flow_features"
	TableAppFlowNodes               = "app_flow_nodes"
	TableAppFlowPrds                = "app_flow_prds"
	TableAppFlowReleases            = "app_flow_releases"
	TableAppFlowRequirementRepos    = "app_flow_requirement_repos"
	TableAppFlowRequirements        = "app_flow_requirements"
	TableAppFlowRuns                = "app_flow_runs"
	TableAppFlowSprints             = "app_flow_sprints"
	TableAppFlowSystemRequirements  = "app_flow_system_requirements"
	TableAppFlowComments            = "app_flow_comments"
	TableAppKBBases                 = "app_kb_bases"
	TableAppKBChanges               = "app_kb_changes"
	TableAppKBIndexes               = "app_kb_indexes"
	TableAppKBMaterialized          = "app_kb_materialized"
	TableAppKBSchedules             = "app_kb_schedules"
	TableAppKBSettings              = "app_kb_settings"
	TableAppKbArchives              = "app_kb_archives"
	TableAppKbDocs                  = "app_kb_docs"
	TableAppMaterialDatabases       = "app_material_databases"
	TableAppMaterialPerceptionTasks = "app_material_perception_tasks"
	TableAppMaterialProbes          = "app_material_probes"
	TableAppMaterialRepoCalls       = "app_material_repo_calls"
	TableAppMaterialRepoFiles       = "app_material_repo_files"
	TableAppMaterialRepoGroups      = "app_material_repo_groups"
	TableAppMaterialRepos           = "app_material_repos"
	TableAppMaterialSchemaDiffs     = "app_material_schema_diffs"
	TableAppMaterialSchemaSnapshots = "app_material_schema_snapshots"
	TableAppOrgProjectMembers       = "app_org_project_members"
	TableAppOrgProjects             = "app_org_projects"
	TableAppQualityDefectComments   = "app_quality_defect_comments"
	TableAppQualityDefectEvents     = "app_quality_defect_events"
	TableAppQualityDefects          = "app_quality_defects"
	TableAppQualityTestCases        = "app_quality_test_cases"
	TableSysAuthSessions            = "sys_auth_sessions"
	TableSysAuthUsers               = "sys_auth_users"
	TableSysCoreAuditLogs           = "sys_core_audit_logs"
	TableSysCoreKeyCounters         = "sys_core_key_counters"
	TableSysCoreSettings            = "sys_core_settings"
	TableSysLLMProviders            = "sys_llm_providers"
	TableSysLLMProviderBindings     = "sys_llm_provider_bindings"
	TableSysFlowTemplates           = "sys_flow_templates"
	TableSysOrgMembers              = "sys_org_members"
	TableSysOrgNodes                = "sys_org_nodes"
	TableSysRbacGroups              = "sys_rbac_groups"
	TableSysRbacMatrix              = "sys_rbac_matrix"
	TableSysRbacMenuVisibility      = "sys_rbac_menu_visibility"
	TableSysRbacMenus               = "sys_rbac_menus"
	TableSysRbacProjectMatrix       = "sys_rbac_project_matrix"
	TableSysRbacUserGroups          = "sys_rbac_user_groups"
	TableAppChatVecChunksVec        = "app_chat_vec_chunks_vec"      // sqlite-vec virtual table (store/index.go DDL
	TableAppFlowAcceptanceReports   = "app_flow_acceptance_reports"  // raw-SQL table (store/store.go DDL, no GORM model)
	TableAppFlowArtifacts           = "app_flow_artifacts"           // raw-SQL table (store/store.go DDL, no GORM model)
	TableAppFlowExplorationReports  = "app_flow_exploration_reports" // raw-SQL table (store/store.go DDL, no GORM model)
	TableAppFlowPlans               = "app_flow_plans"               // raw-SQL table (store/store.go DDL, no GORM model)
	TableAppFlowSpecs               = "app_flow_specs"               // raw-SQL table (store/store.go DDL, no GORM model)
)
