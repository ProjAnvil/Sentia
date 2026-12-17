# tests/integration — fixture 集成套件(发版预检)

Python(uv,零第三方依赖)+ 单二进制 sentia,在**项目内虚拟 HOME**(默认 `<repo>/.it-home`,gitignored)里固化一套完整世界,按顺序跑完全部功能域并校验存储真值。

## 快速开始

```bash
cp ../../.env.template ../../.env   # 填 LLM_API_KEY(留空则降级路径,仍全绿)
cd ../.. && make integration-test FRESH=1           # 清空 .it-home → 灌 fixture → 30 用例全量
```

- `make integration-test`:复用已灌 home 直跑(不清数据,便于连跑定位)
- `make integration-serve`:`sentia serve --addr :8322 --data .it-home/data`——用测试灌好的世界**人工上线验证**(即生产演示的现场翻版,runbook 见 `docs/runbooks/production-demo.md`)
- 裸跑:`uv run run_fixture_tests.py [--fresh] [--only <关键词>] [--home <dir>] [--port N]`

## 组成

| 文件 | 作用 |
| --- | --- |
| `gen_fixture.py` | 生成 fixture:`sentia demo` 世界 → SQL(vec0 表剔除)+ `.secret_key` + 7 微服务源码 + 每服务 schema DB + 真实 PRD 样例(md/带图 docx);路径以 `{{SENTIA_IT_HOME}}` 占位保证可移植 |
| `run_fixture_tests.py` | 套件主体:灌 home → 起临时 serve → 30 用例 → storage report(逐文件 sha256 对照 fixture) |
| `fixtures/` | 上述生成物(提交入库;demo schema/功能变化后 `uv run gen_fixture.py` 再生) |

## 覆盖(30 用例)

auth(401 信封/Bearer)· settings+.env 注入(**等价生产 Settings 页保存**,见 `.env.template` 头注)· test-llm 连通 · feature/PRD 全链(md+docx 上传/解析/转录终态/逐字节原件/415/dedupe/删除)· **workflow B1..B8 全链逐 gate approve 到 done** · sysreq 物料链 · spec/plan 版本 · 用例/缺陷状态机/迭代 · 7 微服务 `go build` · API 文档(Knot 13 条)· chat SSE RAG · RBAC · **角色矩阵**(六组账户登录/菜单可见性分化/PM-越权缺陷 403/project_admin 建删项目但功能写 403/QA 缺陷全周期/开发·运维·架构只读面)· **跨组审计视角**(dev 可见 PM 的上传审计)· 审计 · **存储真值**(文件系统布局/sqlite 行/`prd` 向量写入/级联删除)

## 耗时预期

真 LLM 下 B4 spec 生成分片×模型调用,一句话 PRD 全链 15-20 分钟;`--only "flow:"` 可单跑全链用例。无 key(降级)全量约 1 分钟。

## 边界

- `.env` 仅测试注入用;生产配置走产品内 Settings(设置→大模型设置,Key 加密落库)——两者的键位映射写在 `.env.template` 注释里。
- `databases_.dsn_enc` 为密文不可移植:数据库快照功能不在断言内(文件随 fixture 附带,页面可看)。
- home 复用语义:实体带时间戳唯一,重复跑累积无害;要确定性现场就 `--fresh`。
