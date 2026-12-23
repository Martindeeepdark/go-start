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

现在有 6 条业务路由。生成的测试从真实路由入口发送 POST 请求，断言 HTTP 501。此时 `check` 应报未完成。按下表替换示例中的两个文件，保留方法上的路由注释。使用其他模块名时同步修改 import。

| 生成位置 | 示例 |
| --- | --- |
| `internal/controller/users_disable_action.go` | [读取用户、修改状态并保存](../testdata/mvc/users_disable_action.go) |
| `cmd/server/users_disable_action_test.go` | [验证创建、禁用、回查、重复禁用和用户不存在](../testdata/mvc/users_disable_action_test.go) |

```sh
go test -v ./cmd/server -run TestUsersDisableRoute
go-start check
go-start openapi
go-start openapi --check
```

在实际业务中按需加入授权、并发更新保护和审计。这个例子只演示路由和状态变化。

## 路由注册和接口文档

- MVC 复用 `RegisterRoutes` 中的 Gin 引擎。首次写入会增加一次 `c.registerActions(r)` 调用。新接口直接注册到根引擎。路径前缀相同不会自动继承某个 Gin 分组的中间件，需要显式配置鉴权。
- DDD 在 `cmd/userservice/command.go` 中显式注入 `handler.Actions{Users: appSvc}`。业务方法放在 `internal/server/handler`，测试放在 `cmd/userservice`。可在 `actions.go` 增加依赖并在入口传入。
- `go-start route list` 读取官方模板中可静态识别的 Gin 分组和 DDD 注册语句，以及生成方法的路由注释。业务路径使用静态 POST，保留 GET /health。动态拼接、通配符和自定义注册函数超出扫描范围。旧版 `go-start create` 不使用这套接线。原生项目中如已有 `internal/httpapi/routes_gen.go`，需先人工迁移旧接口，确认请求与测试通过后再清理旧表。
- 修改路由注释后执行 `go-start route sync`。不要手改 `actions_gen.go`。可用 `go-start check --base origin/main` 对比本地已有的基线。
- `go-start openapi` 优先执行项目的 `cmd/openapi/main.go`。没有导出器时，通过 go-common/httpx 生成 OpenAPI 3.1，覆盖路由、健康检查和可识别的路径参数。详细的请求和响应结构由项目导出器描述。提交 `docs/openapi.json` 后，CI 可用 `go-start openapi --check` 比较内容，文件保持不变。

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

在 `internal/jobs/users_notify_job.go` 中实现幂等的 Handle 方法，替换占位错误和 TODO。默认队列为 default，最多尝试 3 次，退避时间为 1 秒和 5 秒，超时为 30 秒。用 `go-start check` 确认未完成项。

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
