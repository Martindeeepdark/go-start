# 业务错误与 HTTP 响应

在 Go 模块根目录执行。新项目首次执行 make action 会生成标准库响应包，已有服务也可以单独添加。不会重写已存在的业务 Handler。

```bash
go-start make response
go-start make error order/not_found --code 1001001 --message '订单不存在'
go-start make error order/already_shipped --code 1001002 --message '订单已发货，无法取消'
go-start check --json
```

业务层使用当前模块的 internal/errcode。若已直接依赖 github.com/Martindeeepdark/go-common，生成文件会在包初始化时调用 errorx.Register 并指定 WithAffectStability(false)。也可以直接调用 errorx.New(errcode.OrderAlreadyShipped)。其他项目使用项目内的普通 Go 错误，无需引入新依赖。两种模式都可以写以下代码。

```go
if order.IsShipped() {
    return errcode.NewOrderAlreadyShipped()
}
```

HTTP 层只做一次转换。标准库接口导入当前模块的 internal/httpapi/response。业务服务返回的错误可以用 fmt.Errorf 和 %w 包装。

```go
func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
    response.Write(w, r, nil, h.App.Cancel(r.PathValue("id")))
}
```

已发货时的 HTTP 状态为 200。

```json
{"code":1001002,"message":"订单已发货，无法取消","data":null,"trace_id":"00f0930896aa91adbc9b5c94fdf1653d"}
```

| 情况 | HTTP | code |
| --- | --- | --- |
| 成功，含幂等重复取消 | 200 | 0 |
| 参数错误、通用记录不存在、记录重复 | 200 | 10001、10005、10006 |
| 订单不存在、已发货 | 200 | 1001001、1001002 |
| 未登录、无权限、限流 | 401、403、429 | 10002、10003、10004 |
| 路由不存在 | 404 | 无业务码，保留框架原生响应 |
| 请求方法不支持 | 405 | 10008 |
| 未知错误、影响稳定性的普通错误 | 500 | 20001 |
| 服务不可用、未实现的占位接口 | 503、501 | 20002、20003 |

- 未匹配路由时，Gin 保留原有 NoRoute 行为，response.Routes 透传 ServeMux 的 404。客户端不应假设 404 响应体是 JSON。方法不匹配时仍返回 405 和业务码 10008。父路由、网关、第三方中间件自己返回的错误仍由它们处理。HEAD 响应只有状态和响应头。
- create 和 gen db 生成的 Gin 代码从当前项目的 pkg/httpx/response 导入。业务实现使用 response.Fail(c, err) 或 response.Success(c, data)。只向 Error 和 WriteCode 传入可公开的消息。对于未知错误、序列化失败和系统错误，响应中不会回传原始错误文本或部分业务数据。
- 新响应包兼容 errorx 的 Code、Msg、IsAffectStability 方法。errors.As 能读取包装后的状态。鉴权、限流等使用明确的保留码，其余影响稳定性的错误按 500 处理。外部已注册业务错误也要明确设置 WithAffectStability(false)。
- make error 校验正 int32，排除 100 到 599、10001 到 10006、10008 和 20001 到 20003。check 复查 internal/errcode 下 Go 常量的整数字面值，包括合并后重复的名称和数值。它无法覆盖其他包的动态注册和表达式计算的常量。
- 服务端中间件可预设响应头 X-Trace-ID，Gin 也可设置上下文键 trace_id。缺失时生成随机请求关联 ID。它本身不创建分布式追踪 span。5xx 通过 slog 记录关联 ID、方法、状态和码。可以通过 response.WithObserver(ctx, func(o response.Outcome) { ... }) 把回调绑定到请求上下文，将状态、业务码和稳定性分类交给现有指标系统。

## 升级已有项目

已有业务逻辑不会因 CLI 升级自动变化。老的标准库 Handler 需要改用 response.Write 并更新断言。老的 Gin 项目应在审查差异后一起更新 core.go 和 response.go，确认原有自定义响应字段和分页结构。客户端先处理 HTTP 404 等协议状态，再对业务 JSON 检查 code，成功用 0 判断。迁移前请检查依赖 204、404、409 或旧版数字码的调用方。
