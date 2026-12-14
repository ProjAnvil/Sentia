# examples/

Sentia 演示场景目录(惯例:仓库根 `examples/`,一场景一子目录,同 [docker/awesome-compose](https://github.com/docker/awesome-compose) / [golang-standards/project-layout](https://github.com/golang-standards/project-layout))。

一个「场景」=一套可 seed 的完整世界:项目/微服务仓库/API 文档/成员角色/一条待办工作流。

## 可用模板

| 模板 | 内容 | 一键 |
| --- | --- | --- |
| [`banking/`](banking/) | Jiade 银行：7 个 Go 微服务、29 个 API、7 个库、17 项业务需求，5 个服务可下发 Agent | `make demo TEMPLATE=bank` |

## 命令

```bash
make bank                            # 重建中文临时银行演示并启动 Web + Agent（:8321）
make example TEMPLATE=banking        # 重建同一临时演示，不启动
make example-serve TEMPLATE=banking  # 重建并启动（:8322）
make demo DATA_DIR=./.examples/bank-dev  # 使用新的持久目录，不重置
```

## 新增一个模板

1. `examples/<name>/README.md` 描述场景;
2. 数据生成器落在 `internal/demo`(或后续模板化重构);
3. 在 Makefile 的 `example` 与 `example-serve` 目标中注册模板及对应的独立目录。

集成测试的 fixture(`tests/integration/fixtures/`)即由 `banking` 场景固化而来——场景是给人看的,fixture 是给机器跑的(见 `tests/integration/README.md`)。
