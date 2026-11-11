// zh-CN 字典（i18n 规格 2026-11-11-i18n）：DB 英文基准的展示层中文翻译。
export default {
  menu: {
    dashboard: '仪表盘', features: '功能', pipelines: '执行流水线', apis: 'API 接口',
    'redis-keys': '缓存设计', 'test-cases': '测试用例', sprints: '迭代', releases: '发布记录',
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
    language: '语言',
  },
}
