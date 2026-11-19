# examples/

Sentia 演示场景目录(惯例:仓库根 `examples/`,一场景一子目录,同 [docker/awesome-compose](https://github.com/docker/awesome-compose) / [golang-standards/project-layout](https://github.com/golang-standards/project-layout))。

一个「场景」=一套可 seed 的完整世界:项目/微服务仓库/API 文档/成员角色/一条待办工作流。

## 可用模板

| 模板 | 内容 | 一键 |
| --- | --- | --- |
| [`banking/`](banking/) | Jiade 银行:7 个 Go 微服务、13 个 API、6 库、6 组角色成员、对公账户余额查询工作流 | `make demo` |

## 命令

```bash
make example TEMPLATE=banking        # 灌场景到 .examples/banking/(gitignored,不启动)
make example-serve TEMPLATE=banking  # 用该场景起 :8322
make demo                            # banking 的 seed+前台启动(最短路径,默认英文)
make demo LANG=zhcn                  # 同上,全中文种子
```

## 新增一个模板

1. `examples/<name>/README.md` 描述场景;
2. 数据生成器落在 `internal/demo`(或后续模板化重构);
3. Makefile 的 `example` 目标按目录存在性自动收录,无需改命令。

集成测试的 fixture(`tests/integration/fixtures/`)即由 `banking` 场景固化而来——场景是给人看的,fixture 是给机器跑的(见 `tests/integration/README.md`)。
