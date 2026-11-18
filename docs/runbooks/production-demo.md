# 生产商演示 Runbook(Sentia 端到端故事线)

一条从安装到交付的完整演示路径。目标读者:给客户/生产商做 demo 的实施者。
每一步都对应仓库里可复跑的命令或测试——demo 翻车时,同一条命令就是排查命令。

> 时间线参考:全流程约 30-40 分钟(其中 PRD→B8 全链 workflow 真实 LLM 约 15-20 分钟)。

## 0. 演示物料(仓库自带)

| 物料 | 位置 | 用途 |
| --- | --- | --- |
| 六平台单二进制 | `make release VERSION=demo` → `dist-release/` | Linux/Windows/macOS 免安装 |
| 多微服务示例工程 | `sentia demo` 生成(7 个 Go 服务,可 `go build`) | 代码库感知/挂靠演示 |
| PRD 样例(带图 docx/md) | `tests/integration/fixtures/prd-sample.*` | 上传→转录→workflow 演示 |
| 全量回归 | `make integration-test FRESH=1`(26 用例,含存储逐字节校验+chat RAG) | 演示前自检 |

## 1. 安装与启动(自定义 HOME)

```bash
make release VERSION=demo
# 目标机(Linux 示例;Windows 同一命令产物为 .exe):
./dist-release/sentia-demo-linux-amd64 version
./dist-release/sentia-demo-linux-amd64 serve --addr :8321 --data /var/lib/sentia-demo
```

- HOME 三态:不传默认 `$HOME/.sentia` / `%USERPROFILE%\.sentia`;`--data <绝对路径>` 或环境变量 `SENTIA_DATA` 指到任意自定义目录(演示机建议显式给,卸载即删目录)。
- 首次启动自动创建系统管理员 `admin@sentia.local`(密码默认 `sentia-admin`,可用 `SENTIA_ADMIN_PASSWORD` 覆盖)——**生产演示必须用环境变量改掉默认密码**。
- 数据目录自包含:sqlite + 向量索引 + 上传原件(`prd-files/`)+ 日志(`logs/`),备份=拷目录。

## 2. 生产配置:走 Settings,不是环境变量

**这是与测试套件的关键区别**:`.env` 只存在于 `tests/integration`;生产配置的唯一入口是产品内设置页。

1. `admin@sentia.local` 登录 → 侧栏底部「设置」。
2. **大模型设置**(`settings/integrations`):Base URL / 模型 / API Key → 保存。
   - Key 经内置保险库加密落库(`llm.key` 存 `enc:` 密文),界面不复显;
   - 「测试连接」按钮当场验证端点(等价套件的 `POST /api/settings/test-llm`)。
3. 其余按需:探测开关、存储目录迁移、嵌入模型下载。

演示话术:「配置项与测试套件的 `.env.template` 一一对应(见该文件注释),但生产上密钥从不落明文文件,只在设置页保存。」

## 3. 演示数据两种开法

- **快开(推荐)**:`sentia demo --data /var/lib/sentia-demo` —— Jiade 银行全套:1 项目 / 7 微服务(可构建)/ 13 API 文档 / 6 数据库 / 多角色成员 / 一条待办工作流。
- **从零(讲给开发者)**:界面新建项目 → 邀请成员(pm/dev/qa)→ 逐个注册微服务仓库 → 感知扫描。

## 4. 故事线:PRD 到交付

以 pm@jiade.demo 登录(demo 数据密码 `demo123`):

1. **上传 PRD 开工**:功能详情 → 「上传 PRD」→ 传 `prd-sample.docx`(带嵌入图)。
   演示点:即时解析出 字/表/图 统计;文档列表出现「转录中 images_done/images」进度(deepseek 无视觉时优雅降级为占位,仍可继续);原件可预览(docx 高保真)/下载;`.it-home` 式落盘可现场 `ls prd-files/`。
2. **启动 Workflow**:B1 自动拆需求条目(LLM 真拆,现场看到 5 条→1 条的差异取决于 PRD 篇幅)。
3. **逐 gate 评审**:B2 挂靠推荐 → B3 探索 → **B4 spec 生成(耗时主段:每分片 1-4 分钟,喝茶环节,正好讲架构)** → B5 plan → B6 用例 → B7 汇总 → B8 归档。
   每个 gate 用对应角色账号确认(pm/dev/qa 各自登录演示 RBAC;admin 全能)。
4. **交付档案**:功能页「交付档案」tab 展示冻结 spec/plan/用例/发布单;问答(Chat)用自然语言问 PRD 内容,演示 RAG 命中引用。
5. **收尾演示**:审计日志全程留痕(设置→审计);成品知识归档自动入库。

## 5. 演示后清理与复验

```bash
# 复验(在演示机上):
cd <repo> && make integration-test FRESH=1        # 26 用例全绿 = 平台健康(含 7 微服务可构建/存储逐字节/全链 workflow)

# 清空演示世界:
sentia demo --data /var/lib/sentia-demo   # 重灌
rm -rf /var/lib/sentia-demo               # 彻底卸载(目录自包含的兑现)
```

## 6. 常见演示问题

| 现象 | 处置 |
| --- | --- |
| B4 长时间无响应 | 正常:分片×LLM 顺序生成,一句话 PRD 全链 15-20 分钟;赶时间用单行 PRD 的功能先走一遍 |
| 转录全部「未转录」 | 所配模型无视觉能力——设计内降级;换视觉模型或讲降级机制本身 |
| 上传 415 | 老格式 .doc:引导「另存为 .docx」提示即为此设计 |
| Windows 演示 | 同二进制 .exe;数据目录 `%USERPROFILE%\.sentia` 或 `--data D:\sentia-data` |
