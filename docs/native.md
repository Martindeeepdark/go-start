# 从一个接口到后台任务

在项目根目录运行命令。下文的 MVC 例子使用内存仓储，本地跑接口和测试无需配置数据库或 Redis。

## 给用户模块加禁用操作

```sh
go-start new shop -t mvc --module example.org/shop
cd shop
go-start route list
go-start make action users/disable --path /api/v1/users/disable --dry-run --json
go-start make action users/disable --path /api/v1/users/disable
go test ./...
go-start check
```

现在有 6 条业务路由。生成的测试从真实路由入口发送 POST 请求，断言 HTTP 501。此时 `check` 应报未完成。保留生成的 Controller 及路由注释，按下表补上 DTO、业务逻辑和测试。使用其他模块名时同步修改 import。

| 生成位置 | 示例 |
| --- | --- |
| `internal/controller/users_disable_action.go` | [生成器直接产出的 Controller](../testdata/mvc/users_disable_action.go) |
| `internal/dto/users_disable.go` | [校验 ID，沿用原有用户响应字段](../testdata/mvc/dto/users_disable.go) |
| `internal/service/users_disable_action.go` | [仅更新状态，返回业务数据](../testdata/mvc/service/users_disable_action.go) |
| `internal/service/users_disable_test.go` | [验证并发修改邮箱、重复禁用和软删除](../testdata/mvc/service/users_disable_test.go) |
| `cmd/server/users_disable_action_test.go` | [验证创建、禁用、回查、重复禁用和用户不存在](../testdata/mvc/users_disable_action_test.go) |

```sh
go test -race ./cmd/server ./internal/service
go-start check
go-start openapi
go-start openapi --check
```

Controller 负责绑定参数、调用服务和统一响应。Service 返回业务数据及错误，Repository 只写入显式指定的列。HTTP 响应沿用用户详情的字段。对于没有返回数据的操作，也可以像模板的 Delete 一样只返回 error。

新领域第一次生成会创建控制器构造函数与 Service。需要仓储时，在对应的构造函数中显式注入。后续生成保留手写的构造函数。普通接口默认生成一对请求和响应类型，业务方法初始返回未实现错误。新增资源仍需自行定义存储模型。

## 路由注册和接口文档

- MVC 在 `RegisterRoutes` 里把现有 Gin 分组传给 `registerActions`。按完整路径段匹配最深的静态分组，复用该组的中间件。模板默认不启用鉴权。应在注册前调用 `users.Use(...)`，单独绑在旧接口上的中间件不会传递给其他接口。动态分组或同路径多套权限需要手动接入。[验证拒绝访问的测试](../testdata/mvc/guard_test.go)要求为用户组配置统一返回 403 的中间件。
- 升级旧项目时先运行 `go-start route sync --dry-run`，确认变更后执行 `go-start route sync` 和 `go test ./...`。旧 Controller 方法会保留，检查权限并自行迁移旧业务实现。这里的 Disable 示例依赖新版 MVC 模板中的 UserPatch 和 UserResponse。
- DDD 在 `cmd/userservice/command.go` 中显式注入 `handler.Actions{Users: appSvc}`。业务方法放在 `internal/server/handler`，测试放在 `cmd/userservice`。可在 `actions.go` 增加依赖并在入口传入。
- `go-start route list` 读取官方模板中可静态识别的 Gin 分组和 DDD 注册语句，以及生成方法的路由注释。业务路径使用静态 POST，保留 GET /health。动态拼接、通配符和自定义注册函数超出扫描范围。旧版 `go-start create` 不使用这套接线。原生项目中如已有 `internal/httpapi/routes_gen.go`，需先人工迁移旧接口，确认请求与测试通过后再清理旧表。
- 修改路由注释后执行 `go-start route sync`。不要手改 `actions_gen.go`。可用 `go-start check --base origin/main` 对比本地已有的基线。
- `go-start openapi` 优先执行项目的 `cmd/openapi/main.go`。没有导出器时，通过 go-common/httpx 生成 OpenAPI 3.1，覆盖路由、健康检查和可识别的路径参数。详细的请求和响应结构由项目导出器描述。提交 `docs/openapi.json` 后，CI 可用 `go-start openapi --check` 比较内容，文件保持不变。

## 使用团队自己的 MVC 模板

将需要改动的文件从 [内置模板目录](../internal/iterate/stubs) 复制到业务项目的 `.go-start/stubs/` 并提交。可单独覆盖 `mvc_dto.go.tmpl`、`mvc_controller.go.tmpl` 和 `mvc_service.go.tmpl`。下一次执行 `make action` 或 `make resource` 就会使用新模板，已有文件保持原样。

禁用用户示例中，`{{.Type}}` 为 User，`{{.Operation}}` 为 Disable，`{{.Action}}` 为 UsersDisable。`{{.Module}}` 是 go.mod 里的模块路径。保留 Controller 的路由注释、方法签名和生成文件路径。先运行 `--dry-run` 检查改动范围，写入后运行 `go test ./...` 验证编译及实际请求。

## 批量创建接口

```sh
go-start make resource coupons --dry-run
go-start make resource coupons
go-start route list
```

生成 create、detail、list、update、delete 五个 POST 接口及测试。MVC 默认前缀为 `/api/v1/coupons`，DDD 为 `/coupons`，可用 `--prefix` 指定。命令先检查整组路径，冲突时中止。表结构、仓储和业务规则由项目定义。需要从已有表生成代码时，参考[数据库指南](database-quickstart.md)。

## 接入 go-common

```sh
go-start make job users/notify
go-start make event users/disabled
go-start make error users/already_disabled --code 1001002 --message "用户已禁用"
go mod tidy
go test ./...
go test -tags=nootel ./internal/jobs
```

生成 Job 或事件要求 go.mod 声明 Go 1.24+。项目尚未引用 go-common 时会加入 v0.2.1。已有更高版本会保留，更低版本需先自行升级。生成过程不运行包管理器。

### 进程内事件

在应用入口创建 eventbus，注册订阅者，再将同一实例传入业务代码。使用 `github.com/Martindeeepdark/go-common/eventbus` 和当前项目的 `internal/events`。

```go
bus := eventbus.NewEventBus()
err := events.OnUsersDisabled(bus, func(e events.UsersDisabled) {
    log.Printf("disabled user %s", e.ID)
})
if err != nil {
    return err
}
events.UsersDisabled{ID: "42"}.Publish(bus)
```

进程内事件不持久化。需要跨进程执行的任务可以投递到队列。

### 队列和 Worker

以 `go-start make job users/notify` 为例，消息只携带业务 ID。Worker 反序列化消息后，从自己的根上下文获取处理器。应用入口手动构造依赖并在调用 Run 前绑定。处理器接口随任务生成，任务文件由 `stubs/job.go.tmpl` 渲染，项目可以在 `.go-start/stubs/job.go.tmpl` 放自己的模板覆盖。原来的 Job 不会被批量改写。

```go
// 在 cmd/worker 中实现 jobs.UsersNotifyProcessor。
// 由入口把通知服务和失败记录的写入方法传给处理器。
type notifyProcessor struct {
    send func(context.Context, string) error
    recordFailure func(context.Context, string, error) error
}

func (p notifyProcessor) Handle(ctx context.Context, job jobs.UsersNotify) error {
    return p.send(ctx, job.ID)
}

func (p notifyProcessor) Failed(ctx context.Context, job jobs.UsersNotify, cause error) error {
    return p.recordFailure(ctx, job.ID, cause)
}
```

在 `cmd/worker/main.go` 启动消费前，用应用服务的方法完成绑定。例如 `ctx = jobs.WithUsersNotifyProcessor(ctx, notifyProcessor{send: svc.Send, recordFailure: svc.RecordFailure})`。多个任务依次绑定到同一 Worker 上下文。仅在 Handle 中间件里注入的依赖无法传递到 Failed。投递端无需绑定处理器。

默认队列为 default，最多尝试 3 次，退避时间为 1 秒和 5 秒，超时为 30 秒。处理和失败写回都需要按业务引用保证幂等。未绑定时 Handle 和 Failed 都返回错误，消息会等待失败写回。请在启动消费前完成绑定、验证持久化结果，再移除任务文件中的 TODO 并运行 `go-start check`。

`TestWorkerRoundTrip` 用示例消息检查队列连通性，使用隔离的 Redis 模拟器。任务的业务测试由项目自己编写，在 `internal/jobs` 或应用层断言持久化的结果。

生产端和 Worker 共用 `internal/jobs/registry_gen.go`。将 go-redis/v9 客户端和相同的服务前缀传给 go-common/queue/redisqueue。可以给 jobs.New 追加队列中间件。

```go
q, err := jobs.New(redisqueue.New(client, prefix))
if err != nil {
    return err
}
id, err := (jobs.UsersNotify{ID: "42"}).Dispatch(ctx, q)
if err != nil {
    return err
}
log.Printf("queued %v", id)
```

测试使用 miniredis 在本地验证投递和消费。运行独立 Worker 时需要可连接的 Redis。在开发环境中可以这样启动。

```sh
REDIS_URL=redis://localhost:6379/0 QUEUE_PREFIX=shop-dev go run ./cmd/worker
```

Worker 默认并发为 4，使用 queue.Observe 记录任务名、尝试次数、耗时和失败状态。收到中断信号或 SIGTERM 时取消运行上下文。
