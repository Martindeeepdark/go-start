# go-start

[English](README.en.md) · [快速上手](QUICKSTART.md) · [模板](docs/templates.md) · [贡献指南](CONTRIBUTING.md)

用 Go 快速启动一个 HTTP 服务，之后在同一个项目里新增接口、生成测试、同步路由和检查迁移。最小示例只有标准库，生成后可以脱离 CLI 独立运行。

## 先跑通一个请求

安装 CLI 需要 Go 1.24+。以下命令使用 main 分支，适用于尚未进入正式版本的新功能。

```sh
go install github.com/Martindeeepdark/go-start/cmd/go-start@main
go-start new hello -t minimal
cd hello
go-start run
```

在另一个终端执行

```sh
curl -H 'Content-Type: application/json' -d '{"name":"Go"}' http://127.0.0.1:8080/hello
```

```json
{"message":"Hello, Go!"}
```

现在试试把名字换成自己的。修改 `internal/httpapi/hello/greet_endpoint.go` 就能改变返回内容。按 Ctrl+C 停止服务，运行 `go test ./...`，再用 `go run .` 启动。

在已有模块中，`go-start doctor` 和 `go-start run` 依次检查 `main.go`、`cmd/main.go` 和 `cmd/server/main.go`。找不到约定入口时，两者会在 `cmd` 的直接子目录中查找当前构建可用的可执行包，跳过嵌套模块。只有一个候选时自动选择。多个候选时列出各自的运行命令，请用 `go-start run --entry ./cmd/worker` 这样的命令选择入口。

遇到命令找不到或端口占用，见[安装与排错](QUICKSTART.md)。

## 给项目加一个接口

在刚创建的 hello 目录执行

```sh
go-start make action hello/wave --path /hello/wave --dry-run
go-start make action hello/wave --path /hello/wave
go-start route list
go-start check
```

第一次预览，第二次写入。路由表会多出 `POST /hello/wave`，已有的问候逻辑保持不变。新接口暂时返回 501，所以最后一条检查会指出未完成的文件。[按三步完成它](QUICKSTART.md#完成第二个接口)。

## 选一个合适的起点

| 需求 | 命令 | 运行条件 |
| --- | --- | --- |
| 最小 HTTP 服务 | `go-start new hello -t minimal` | 安装 CLI 后可离线生成，仅标准库 |
| DDD 分层服务 | `go-start new orders` | Git、Go 1.25.4+，内存演示，MySQL 可选。[模板仓](https://github.com/Martindeeepdark/go-start-layout-ddd) |
| Gin MVC 服务 | `go-start new shop -t mvc` | Git、Go 1.24+，内存演示，可接 MySQL 或 PostgreSQL。[模板仓](https://github.com/Martindeeepdark/go-start-layout-mvc) |
| 团队模板 | `go-start new billing --local ../layout` | 本地 Go 模块，也可用 `--repo` 指定 Git 地址 |
| 旧版 MVC 离线生成 | `go-start create shop` | 运行时配置 MySQL 或 PostgreSQL |

`go-start template list` 可查看可用模板。Git 模板会记录实际提交，可用 `--ref` 固定版本。只运行可信模板生成的代码。

## 在 MVC 或 DDD 服务里继续开发

从空目录创建一个 Gin 项目，再给已有用户模块加一个接口。

```sh
go-start new shop -t mvc --module example.org/shop
cd shop
go-start route list
go-start make action users/disable --path /api/v1/users/disable
go test ./...
go-start openapi
go-start check
```

路由从 5 条增加到 6 条。测试会通过项目入口请求新接口，确认它已注册并返回 501。最后的检查会报告未完成的业务逻辑。生成的 UserController 直接调用 UserService。参照[请求响应类型](testdata/mvc/dto/users_disable.go)、[业务实现](testdata/mvc/service/users_disable_action.go)和[入口测试](testdata/mvc/users_disable_action_test.go)完成示例，再导出文档并检查。

```sh
go-start make resource coupons --dry-run
go-start make job users/notify
go-start make event users/disabled
go mod tidy
go test ./...
```

`resource` 生成五个接口和测试。Job 和事件分别接入 [go-common](https://github.com/Martindeeepdark/go-common) 的队列和进程内事件总线。[查看如何注入依赖、投递任务和启动 Worker](docs/native.md)。

## 已有 Go 服务

无需重新创建项目。在 go.mod 所在目录预览改动。

```sh
go-start make migration add_order_status --source orders_mysql --dry-run
go-start make action orders/cancel --path /orders/cancel --dry-run --json
```

| 场景 | 使用指南 |
| --- | --- |
| 增量开发 | [在现有服务接入路由、测试和 SQL 迁移](docs/iteration.md) |
| 统一响应 | [定义业务码与错误响应](docs/responses.md) |
| 团队模板 | [自定义别名、固定版本和离线缓存](docs/templates.md) |
| 数据库 | [从测试库生成 CRUD](docs/database-quickstart.md) |
| 容器部署 | [可选的 GitOps 清单生成与检查](docs/deploy.md) |

CLI 管理的业务路由使用 POST，健康检查使用 GET /health。使用标准库增量模板时，新增领域需要在入口显式传入 Handler。现有服务的自定义路由不由 CLI 接管。

## 参与项目

[报告问题](https://github.com/Martindeeepdark/go-start/issues) · [贡献指南](CONTRIBUTING.md) · [MIT](LICENSE)

感谢 [Nunu](https://github.com/go-nunu/nunu) 和 [Kratos](https://github.com/go-kratos/kratos) 提供的脚手架设计参考。
