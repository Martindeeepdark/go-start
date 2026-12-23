# 在已有 Go 服务中迭代

使用 `go-start new shop -t mvc` 或 `go-start new orders` 创建的项目，请先看[原生路由、任务和事件](native.md)。这两个模板会在现有服务入口注册新接口，当前支持静态业务路径。

以下接口示例使用标准库 ServeMux，适用于 minimal 和手动接入 `internal/httpapi` 的服务。

在服务的 go.mod 所在目录运行命令。已有项目无需重新初始化，也不要求有 .go-start.yaml。构建工具需要 Go 1.24+。HTTP 功能依赖服务自身的 go.mod 声明 Go 1.22+ 并启用新版 ServeMux 语义。项目不会引入 go-start、Wire 或 Fx 运行时依赖。

响应约定和已有项目接入步骤见[业务错误与 HTTP 响应](responses.md)。

## 第一个需求：按 ID 查询订单

```bash
go-start make action orders/show --path '/v1/orders/{id}' --dry-run --json
go-start make action orders/show --path '/v1/orders/{id}'
go-start make error order/not_found --code 1001001 --message "订单不存在"
go-start route list
go-start check
```

此时 check 应当失败。新接口只会响应 501，入口也还没有调用生成的构造函数。第一次需要开发者决定授权边界和挂载位置。

业务路由只允许 POST，参数从 JSON 请求体或路径变量读取。`--method` 缺省为 POST，传其他值在写入前报错。健康探查 `GET /health` 由生成的路由表自带，响应 `{"status":"ok"}`，供容器探针调用，不属于业务路由，也不会出现在 route list 中。方法上方的路由注释写成 GET、PUT 等其他方法时，route list 和 check 会报告「业务路由只允许 POST」，改成 POST 后执行 go-start route sync。

| 文件 | 首次生成后的维护方式 |
| --- | --- |
| internal/httpapi/orders/handler.go | 自行给 Handler 加依赖和构造函数，可按用途显式注入不同仓储 |
| internal/httpapi/orders/show_endpoint.go | 实现查询，保留方法上的路由注释，删除占位注释与 501 响应 |
| internal/httpapi/orders/show_endpoint_test.go | 用真实的业务断言替换示例，按需要注入假仓储 |
| internal/httpapi/routes_gen.go | 工具维护，随业务代码提交。手改导致校验值不符时拒绝覆盖 |

例如，给 Handler 注入一个查询函数，方便替换查询实现。在 handler.go 中定义 `type Handler struct { Lookup func(string) (string, bool) }`，在 show_endpoint.go 中导入当前模块的 internal/errcode、internal/httpapi/response 和 net/http，使用以下方法。

```go
// go-start:route POST /v1/orders/{id}
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
    state, ok := h.Lookup(r.PathValue("id"))
    if !ok {
        response.Write(w, r, nil, errcode.NewOrderNotFound())
        return
    }
    response.Write(w, r, state, nil)
}
```

由现有装配点传入 `lookup`。实际访问外部存储时应按项目约定传递请求上下文和错误。以下两种接法选其一，导入路径以当前模块为前缀。

```go
api := response.Routes(httpapi.New(&orders.Handler{Lookup: lookup}))

// 标准库服务，挂在已有的父路由下
root.Handle("/v1/orders/", api)

// Kratos HTTP Server，保留完整 URL
srv.HandlePrefix("/v1/orders/", api)
```

Kratos 的原生 HTTP 挂载不会自动生成 Proto、gRPC、OpenAPI 或套用业务 RPC 中间件。按服务实际需要包装鉴权、恢复和日志，并用真实入口验证。多个领域可以共用一个前缀，也可以逐一挂载到互不重叠的前缀。未纳入这套路由表的 Gin、Kratos 和手写路由不会出现在 route list 中。

## 第二个需求：取消订单

```bash
go-start make error order/already_shipped --code 1001002 --message "订单已发货，无法取消"
go-start make action orders/cancel --path '/v1/orders/{id}/cancel'
go-start route list --json
```

同一领域只增加 cancel_endpoint.go 和配套测试，再更新路由表。仍然用原来的 Handler。实现后应从服务入口实际验证查询、取消、再次查询、重复取消和已发货拒绝取消。新增另一个领域会改变 httpapi.New 的参数，按编译器提示手动加入对应依赖。构造函数参数按领域名排序。

重复执行同名同路由命令不会重写实现。需要改路径时，直接修改源文件中方法上方的 `// go-start:route`，再执行以下命令。删除接口时应同时移除对应测试。若删掉整个领域，还需要调整装配点。

```bash
go-start route sync --dry-run --json
go-start route sync
git diff
```

使用标准库的路径匹配规则。不同参数名不会使两条等价路由变得可区分。冲突时写入前终止。每个文件按一个公开的 *Handler 方法和同名测试文件组织，避免使用按平台或构建标签拆分的路由声明。

## 多数据源迁移

```bash
go-start make migration create_orders --source orders_mysql
go-start make migration create_audit_log --source audit_pg
go-start make migration add_cancelled_at --source orders_mysql
```

每个逻辑数据源在 migrations 下单独编号，前两条分别生成各自的 000001，第三条为 orders_mysql 的 000002。每个版本含 .up.sql 和 .down.sql 两个文件，同一源下名称唯一。重复命令不改文件。并行分支分到了同一编号时，合并前为尚未执行的那组迁移重新编号。

生成器只创建 SQL 文件。检查覆盖配对、重复名称、重复编号及空白或仅含双横线注释的文件。没有 SQL 语法校验、真实数据库执行、跨库事务或回滚保证。执行与部署仍由项目现有流程管理。MongoDB 和 Elasticsearch 的变更可用项目自己的 Go 模板表达，不能拿 SQL 迁移直接执行。不要在模板元数据中写入连接串。

## 项目自有生成模板

把 [job.yaml](../examples/recipes/job.yaml) 作为 .go-start/recipes/job.yaml 提交到模板仓库或已有项目中。

```bash
go-start make recipe job orders/expire_order --dry-run --json
go-start make recipe job orders/expire_order
go test ./internal/application/orders
```

该示例生成任务处理函数和错误传递测试。队列消费、超时、幂等和重试由项目决定。路径和内容使用 Go text/template，可用字段有 Module、Group、Name、Type，本例后三项为 orders、expire_order、ExpireOrder。每个目标必须是项目内的新 .go 文件，任一已存在即整组拒绝写入。不会执行模板仓库的脚本。

HTTP 也可以使用项目自有的 [.go-start/stubs 模板](../internal/iterate/stubs)。按需复制 handler.go.tmpl、action.go.tmpl、action_test.go.tmpl。模板可读取 Module、Group、Action、Method、Path、Pattern、Example、File。只作用于后续新文件，旧实现保持原样。

## 提交前与 CI

```bash
go-start check --base origin/main --json
go vet ./...
go test -race ./...
```

CI 需要先取得指定的 Git 基线。没有基线时去掉 --base。check 失败时返回非零退出码。它检查管理范围内的声明冲突、路由表差异、默认占位实现、配套测试文件和迁移结构。挂载检查静态查找非测试源码中对 httpapi.New 的调用，支持包别名，无法确认运行时是否可达或鉴权是否生效。还需要实际执行测试。

--base 额外比较基线已提交路由表中的方法与路径，报告旧路由消失，以及历史 SQL 文件被修改或删除。不会判断请求或响应字段是否兼容。主动下线旧接口时应单独审查该差异。

写命令使用模块根目录的 .go-start.lock 串行规划和写入。可预见的冲突会在写入前报告，普通写入失败会尝试撤销本次新建的文件。进程被强杀时可能留下锁或部分文件，请在确认没有其他进程运行并检查 git status 后清理。先审查模板来源，再编译或执行生成的代码。
