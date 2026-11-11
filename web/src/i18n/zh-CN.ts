// zh-CN 字典（i18n 规格 2026-11-11-i18n）：DB 英文基准的展示层中文翻译。
export default {
  menu: {
    dashboard: '仪表盘', features: '功能', pipelines: '执行流水线', apis: 'API 接口',
    'redis-keys': '缓存设计', 'enum-designs': '枚举设计', 'database-designs': '数据库设计',
    'test-cases': '测试用例', sprints: '迭代', releases: '发布记录',
    chat: '问答', llm: '大模型设置', repos: '服务与代码库', databases: '数据库',
    probes: '环境探测', templates: '模板', plugins: '插件中心', org: '组织与权限',
    projects: '项目管理', audit: '审计日志',
  },
  group: { product: '产品', development: '开发', testing: '测试', operations: '运维', architect: '架构' },
  action: {
    'feature:read': '查看功能', 'feature:write': '编辑功能与流程', 'prd:write': '编辑 PRD 与规格',
    'entity:write': '管理物料配置', 'gate:confirm': '审批 gate', 'testcase:write': '管理用例',
    'org:write': '管理人员', 'matrix:write': '调整权限矩阵', 'chat:use': '使用问答',
    'llm:write': '配置大模型', 'plugin:write': '管理插件中心', 'audit:read': '查看审计日志',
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
    language: '语言', openNav: '打开导航',
    requestFailed: '请求失败',
  },
  // 错误码命名空间（错误码规格 §5.2）：键 = 后端 errcode 注册表码原样；
  // zh 值 = Task 2 之前各站点硬编码中文或准确翻译（AUTH_INVALID_CREDENTIALS
  // 的「邮箱或密码错误」为 e2e auth.spec 断言基准，勿改）。en-US 同步收录。
  // 带参数模板（{err}/{action} 等）取其静态语义：vue-i18n 无参调用会丢弃
  // 插值占位符，逐字模板会渲染出悬空标点。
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
    GATE_ROLE_REQUIRED: 'gate 节点需要指定角色组确认',
  },
  // 代码浏览 drawer（Task 4A：Shiki 高亮 / 文件树 / 截断提示）
  repoBrowser: {
    browse: '浏览代码', fileTree: '文件树', fileCount: '{n} 个文件',
    empty: '暂无文件索引，请先执行「感知索引」', noFileSelected: '在左侧选择文件查看内容',
    truncated: '文件超过 1MB，仅显示前 1MB 内容', close: '关闭', lines: '{n} 行',
    loadFailed: '加载失败',
  },
  // 枚举/数据库设计页（设计物料 v2 Task 7）：CRUD/JSON 校验/草稿确认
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
  // AI 感知设计（Task 10）：Repos 行内派遣 + latest 轮询 + 草稿跳转
  perceive: {
    action: 'AI 感知设计', running: 'AI 感知中…', viewDrafts: '查看草稿',
    doneToast: '感知完成：设计草稿已生成', goConfirm: '去确认',
    failed: '感知失败', timeout: '感知任务长时间未结束，已停止轮询，可稍后重试',
  },
  // 统计卡（Dashboard/Pipelines stats 化）：指标标题
  stats: {
    featureTotal: '功能总数', running: '运行中', waitingReview: '等审核',
    failedToday: '今日失败', doneToday: '今日完成',
  },
}
