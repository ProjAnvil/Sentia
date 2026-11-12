// zh-CN dictionary (i18n spec 2026-11-11-i18n): display-layer Chinese translations keyed off the English DB baseline.
export default {
  menu: {
    dashboard: '仪表盘', features: '业务需求', pipelines: '执行流水线', apis: 'API 接口',
    'redis-keys': '缓存设计', 'enum-designs': '枚举设计', 'database-designs': '数据库设计',
    'test-cases': '测试用例', sprints: '版本规划', releases: '发布记录',
    chat: '问答', llm: '大模型设置', repos: '服务与代码库', databases: '数据库',
    probes: '环境探测', templates: '模板', plugins: '插件中心', org: '组织与权限',
    projects: '项目管理', audit: '审计日志',
    // sidebar IA (2026-11-12) new visible strings: logo aria-label, group labels, accordion parents
    home: 'Sentia 首页',
    design: '设计管理', materials: '物料管理',
    group: { flow: '研发流程', design: '设计管理', materials: '物料管理', env: '组织与环境' },
    // S6-S10 page strings pre-landed: routes wire up in their own tasks (Layout filters via MENU_PATHS; keys without routes never dead-link)
    'system-requirements': '系统需求', 'knowledge-base': '知识库', defects: '缺陷管理',
  },
  group: { product: '产品', development: '开发', testing: '测试', operations: '运维', architect: '架构', project_admin: '项目管理' },
  action: {
    'feature:read': '查看功能', 'feature:write': '编辑功能与流程', 'prd:write': '编辑 PRD 与规格',
    'entity:write': '管理物料配置', 'gate:confirm': '审批 gate', 'testcase:write': '管理用例',
    'org:write': '管理人员', 'matrix:write': '调整权限矩阵', 'chat:use': '使用问答',
    'llm:write': '配置大模型', 'plugin:write': '管理插件中心', 'audit:read': '查看审计日志',
    // sidebar IA §11: defect write action (S9 seed grants it to testing/development/admin; consumed by the rbacDeniedText button tooltip)
    'defect:write': '管理缺陷',
  },
  setting: {
    'llm.base': 'LLM 端点地址', 'llm.key': 'LLM API Key', 'llm.model': 'LLM 模型',
    'llm.mask': 'LLM 出站脱敏（每行一条正则）', 'ci.webhook': 'CI Webhook 地址',
    'probe.disabled': '关闭的探测项', 'agent.cli_path': 'Claude CLI 路径',
    'agent.model': '执行模型', 'agent.max_budget_usd': '单次执行预算 USD',
  },
  common: {
    login: '登录', email: '邮箱', password: '密码', logout: '退出', settings: '设置',
    allProjects: '全部项目', manageProjects: '管理项目 →', projectScope: '全局项目范围',
    settingsSections: '设置分区', noSections: '当前角色无可访问的设置分区，如需配置请联系系统管理员。',
    language: '语言', openNav: '打开导航', activeGroup: '当前用户组',
    collapseSidebar: '收起侧栏', expandSidebar: '展开侧栏',
    requestFailed: '请求失败',
  },
  // Error-code namespace (error-code spec §5.2): keys = backend errcode registry codes verbatim;
  // zh values = the Chinese hardcodes each site used before Task 2, or accurate translations (the
  // the zh value of AUTH_INVALID_CREDENTIALS is the e2e auth.spec assertion baseline — do not change. en-US covers the same set.
  // Parameterized templates ({err}/{action} etc.) are recorded with their static semantics: a no-arg vue-i18n call drops
  // interpolation placeholders, and a verbatim template would render dangling punctuation.
  // T8 full coverage: all 50 registry codes (internal/errcode/codes.go) recorded one by one; the two files share the same key set.
  err: {
    AUTH_UNAUTHENTICATED: '未登录或会话过期',
    AUTH_INVALID_CREDENTIALS: '邮箱或密码错误',
    PERM_DENIED: '无权限执行该操作',
    VALIDATION_INVALID_BODY: '请求体格式错误',
    VALIDATION_MISSING_PARAM: '缺少必填参数',
    VALIDATION_INVALID_PARAM: '参数不合法',
    NOT_FOUND: '资源不存在',
    INTERNAL_ERROR: '服务器内部错误',
    UPSTREAM_UNAVAILABLE: '上游服务不可用',
    FEATURE_NOT_FOUND: '功能不存在',
    REPO_NOT_FOUND: '代码库不存在',
    PIPELINE_NOT_FOUND: '流水线不存在',
    PERCEPTION_RUNNING: '该仓库已有感知任务排队或执行中',
    DESIGN_NOT_FOUND: '设计不存在',
    DESIGN_DUPLICATE_KEY: '同代码库下已存在同键设计',
    DEFECT_NOT_FOUND: '未找到该缺陷', DEFECT_STATE_INVALID: '缺陷状态不允许该操作',
    GATE_ROLE_REQUIRED: 'gate 节点需要指定角色组确认',
    CONFLICT: '资源冲突',
    RATE_LIMITED: '请求过于频繁',
    FEATURE_STATE_INVALID: '功能当前状态不允许该流转',
    REPO_FILE_NOT_FOUND: '文件不存在',
    REPO_FILE_PATH_TRAVERSAL: '路径超出代码库根目录',
    REPO_FILE_BINARY: '不支持读取二进制文件',
    REPO_FILE_TOO_LARGE: '文件超过 10MB 限制',
    PIPELINE_ALREADY_RUNNING: '该代码库已有运行中的流水线',
    PIPELINE_STATE_INVALID: '流水线当前状态不允许该操作',
    PIPELINE_STAGE_ADVANCE_FAILED: '流水线已推进，但功能阶段更新失败',
    PERCEPTION_NOT_FOUND: '该代码库暂无感知任务',
    KB_NOT_FOUND: '该代码库暂无知识库文档（请先执行感知）',
    TEMPLATE_NOT_FOUND: '模板不存在',
    SPRINT_NOT_FOUND: '迭代不存在',
    SYSREQ_NOT_FOUND: '系统需求不存在',
    SPEC_VERSION_NOT_FOUND: '规格版本不存在',
    SPEC_NOT_FROZEN: '分片暂无冻结的规格',
    ARTIFACT_REPORT_MISSING: '缺少阶段报告',
    ARTIFACT_SPEC_MISSING: '缺少规格制品',
    ARTIFACT_PLAN_MISSING: '缺少计划制品',
    RUN_NOT_FOUND: '运行或 gate 节点不存在',
    RUN_STATE_INVALID: '运行当前状态不可暂停',
    GATE_NOT_WAITING: '节点不处于 gate 等待状态',
    GATE_REASON_REQUIRED: '驳回必须填写原因',
    SNAPSHOT_NOT_FOUND: '快照不存在',
    PRD_NOT_FOUND: 'PRD 不存在',
    PLUGIN_REGISTRY_NOT_FOUND: '插件注册表不存在',
    PLUGIN_NOT_FOUND: '插件不存在',
    PLUGIN_MARKETPLACE_INVALID: 'marketplace.json 无效',
    GROUP_NOT_FOUND: '用户组不存在',
    SETTING_UNKNOWN_KEY: '未知的设置项',
    GRAY_PERCENT_INVALID: '灰度百分比必须在 0-100 之间',
  },
  // Code-browsing drawer (Task 4A: Shiki highlighting / file tree / truncation notice)
  repoBrowser: {
    browse: '浏览代码', fileTree: '文件树', fileCount: '{n} 个文件',
    empty: '暂无文件索引，请先执行「感知索引」', noFileSelected: '在左侧选择文件查看内容',
    truncated: '文件超过 1MB，仅显示前 1MB 内容', close: '关闭', lines: '{n} 行',
    loadFailed: '加载失败',
  },
  // Enum/database design pages (design materials v2 Task 7): CRUD/JSON validation/draft confirmation
  designs: {
    createEnum: '新建枚举设计', editEnum: '编辑枚举设计',
    createDatabase: '新建数据库设计', editDatabase: '编辑数据库设计',
    name: '名称', code: '代码标识', description: '说明',
    values: '枚举值', valuesJson: '枚举值 JSON',
    tables: '表结构', tablesJson: '表结构 JSON',
    repo: '代码库', database: '关联数据库', noDatabase: '不关联', status: '状态',
    draft: '草稿', confirmed: '已确认', aiGenerated: 'AI 生成',
    edit: '编辑', del: '删除', confirmBtn: '确认', rejectBtn: '拒绝',
    cancel: '取消', save: '保存', register: '注册', clearSearch: '清除搜索',
    requiredHint: '* 为必填',
    namePh: '如：账户状态', codePh: '如：AccountStatus', dbNamePh: '如：core_banking',
    searchEnum: '搜索名称 / 标识 / 说明', searchDatabase: '搜索名称 / 说明',
    emptyEnum: '还没有枚举设计', emptyDatabase: '还没有数据库设计',
    emptyFiltered: '没有匹配的设计，可能已被删除',
    errName: '请输入名称', errCode: '请输入代码标识', errRepo: '请选择所属代码库', errJson: 'JSON 格式不正确',
    rejectTitle: '拒绝设计', rejectText: '拒绝后将删除该设计：{name}',
    deleteTitle: '删除设计', deleteTextEnum: '删除枚举设计 {name}？', deleteTextDatabase: '删除数据库设计 {name}？',
  },
  // AI perception design (Task 10): Repos inline dispatch + latest polling + draft jump
  perceive: {
    action: 'AI 感知设计', running: 'AI 感知中…', viewDrafts: '查看草稿',
    doneToast: '感知完成：设计草稿已生成', goConfirm: '去确认',
    failed: '感知失败', timeout: '感知任务长时间未结束，已停止轮询，可稍后重试',
  },
  // Stat cards (Dashboard/Pipelines stats-ification): metric titles
  stats: {
    featureTotal: '功能总数', running: '运行中', waitingReview: '等审核',
    failedToday: '今日失败', doneToday: '今日完成',
  },
  // System requirements page + Feature executions tab (sidebar IA S6, spec §4/§5): list columns/filters/empty states/executions view
  sysreq: {
    filterAll: '全部', filterRunning: '执行中',
    colFeature: 'Feature', colRepo: 'Repo', colTitle: 'SR 标题', colSource: '来源',
    colVersions: '分片版本数', colRunning: '在跑数',
    searchPh: '搜索 Feature / Repo / 标题',
    emptyGuide: '还没有系统需求——在业务需求详情中拆分系统需求（需求条目 × 微服务）。',
    goFeatures: '去业务需求',
    emptyFiltered: '当前过滤条件下没有系统需求',
    execTab: '执行',
    execNew: '新建流水线',
    execColPipeline: '流水线', execColStage: '阶段进度', execColStatus: '状态', execColTime: '时间',
    execEmpty: '该功能还没有执行流水线——把定稿 spec 派发给 Agent，自动完成编码、测试与报告。',
    execLoadFailed: '执行列表加载失败', retry: '重试',
  },
  // Knowledge base page (sidebar IA §5, S7)
  kb: {
    emptyGuide: '还没有知识库文档——在代码库页对代码库执行感知索引，生成 README / SUMMARY / ARCHITECTURE / FILE_INDEX 四件套。',
    goRepos: '去代码库',
    repoList: '代码库列表',
    docTabs: '文档类型',
    docUnit: '篇',
  },
  // Defects domain (sidebar IA S6-S10): source/transition button strings are consumed by the S10 page; severity/status badge strings live in labels.ts (single display source).
  // flow.wont_fix and status.wont_fix key names aligned (both underscored, matching the status values).
  defect: {
    severity: { blocker: '阻塞', major: '严重', minor: '一般' },
    status: { open: '待处理', in_progress: '处理中', fixed: '已修复', verified: '已验证', wont_fix: '不予修复' },
    source: { manual: '手动', pipeline: '流水线' },
    flow: { start: '开始处理', fix: '标记修复', verify: '验证通过', reopen: '打回重开', wont_fix: '不予修复' },
  },
  // Org page (sidebar IA §12): the menuvis tab is new code and i18n'd from day one;
  // the two pre-existing tab labels (人员/角色 × 动作矩阵) stay hardcoded per §14.7 i18n debt batch.
  org: {
    menuVisTab: '菜单可见性',
  },
}
