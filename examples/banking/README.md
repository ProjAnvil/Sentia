# banking — Jiade 银行演示场景

对公银行的一套完整研发世界:从 PRD 到工作流交付。

## 内容(seed 后)

- 1 个项目(演示项目)· 7 个 Go 微服务仓库(core-banking / customer / payment / loan / risk / wealth / reward,全部可 `go build`)
- 13 个 API 文档(Knot 管理,按服务分组)、6 个 SQLite 业务库(schema 快照可看)
- 6 组成员角色(pm / dev / qa / ops / arch / project_admin,密码均 `demo123`)+ 系统管理员(`admin@sentia.local`)
- 一条挂起中的「对公账户余额查询」工作流(仪表盘待办可直接演示 gate 评审)

## 跑法

```bash
make example TEMPLATE=banking        # 灌到 .examples/banking/
make example-serve TEMPLATE=banking  # :8322 打开演示
# 或最短路径:
make demo   # 默认英文种子；LANG=zhcn 灌全中文世界
```

## 演示脚本

按 `docs/runbooks/production-demo.md` 第 4 节走完整故事线;带图 PRD 样例在 `tests/integration/fixtures/prd-sample.docx`。
