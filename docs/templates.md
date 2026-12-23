# 用 go-start new 创建项目

`new` 可以从 Git、已配置的模板别名或本地目录读取一个完整的 Go 模块。三种来源每次只选一种。输出目录位于当前目录下，不能已经存在。已有的 `create`、`gen db` 和 `gen sql` 仍使用各自原有的生成流程。

## 列出可用模板

```sh
go-start template list
go-start template list --json
go-start template list --catalog templates.yaml
go-start new hello -t minimal
```

minimal 随 CLI 分发，生成仅依赖标准库的 HTTP 项目，无需 Git。它支持 --module 和 --dry-run，不接受 Git 的版本和子目录参数。内置示例支持 go-start run 和 go-start check。

## 默认模板

```bash
go-start new orders --module example.org/orders
go-start new crm --template ddd --ref main --dry-run --json
go-start new shop --template mvc
```

省略来源等同于 `--template ddd`，每次创建从 Git 拉取最新 HEAD。内置别名 ddd 指向 [go-start-layout-ddd](https://github.com/Martindeeepdark/go-start-layout-ddd)，mvc 指向 [go-start-layout-mvc](https://github.com/Martindeeepdark/go-start-layout-mvc)。用户配置的同名别名优先，显式传入的 `--catalog` 只查该文件。用 `--ref` 固定版本。现有项目不会被静默覆盖或自动升级。

当前默认 DDD 项目可用 go-start run 启动本机内存示例，真实 MySQL 入口为 go run ./cmd user-service。DDD 项目保留模板仓的工作流和 build/Dockerfile。使用 `go-start new shop -t mvc` 从 MVC 专仓获取 Gin 项目，`go-start run` 在 8080 启动内存示例，添加 `-- -config config.yaml` 可连接 MySQL 或 PostgreSQL。两种 Git 模板均自带构建工作流。已有项目和个人模板列表不会自动改写，如果曾经配置同名别名，请用 `go-start template list` 确认实际来源。

旧版 MVC 的 `create` 仍可离线生成，根目录 Dockerfile 配合按提交固定的公共工作流。默认只验证构建。开启镜像发布、GitOps 回写、通用 CI_WEBHOOK 或飞书 FEISHU_WEBHOOK，详见 [模板配置](https://github.com/Martindeeepdark/go-start-layout-ddd#ci镜像与通知)。其他 Git 模板保留自己的交付配置。

## 从 Git 创建

```bash
go-start new order-api \
  --repo https://github.com/Martindeeepdark/go-start-layout-mvc.git \
  --ref main --module example.org/order-api --dry-run --json
```

预览会读取模板、验证导入并列出文件，也会更新 Git 缓存。去掉 `--dry-run` 即可创建项目。需要精确复现预览时，将输出中的 `template.commit` 作为 `--ref` 再运行。省略 `--module` 时使用项目名。

- `--ref` 支持分支、标签和远端可获取的完整提交 SHA，默认为远端 HEAD。`--branch` 与 `--ref` 二选一。
- 使用 HTTPS 或 SSH 地址。私有仓库请预先配置 Git 凭据或 SSH 密钥。不要将令牌写入 URL。
- 缓存按仓库地址和引用隔离，位于用户缓存目录下的 `go-start/git`。默认每次拉取，失败会报错。加 `--offline` 只读取同一地址和引用的最近一次成功拉取结果。
- 从多模板仓库取子目录时，加 `--path layouts/ddd`。选中的目录必须包含一个根 `go.mod`，不支持嵌套模块、符号链接和子模块初始化。

## 用别名选择模板

将以下内容保存为 `templates.yaml`。每个键对应一个 Git 模板，`path` 和 `ref` 可以省略。

```yaml
mvc:
  repository: https://github.com/Martindeeepdark/go-start-layout-mvc.git
  ref: main
ddd:
  repository: https://github.com/your-org/layouts.git
  path: ddd
  ref: v1.2.0
```

```bash
go-start new order-api --catalog templates.yaml --template mvc
go-start new inventory-api --catalog templates.yaml --template ddd@v1.2.0
```

第二条命令需要先换成自己的模板仓库和版本。别名后的版本覆盖列表中的 `ref`，也可改用 `--ref`。`--path` 会覆盖列表中的子目录。省略 `--catalog` 时，从 `os.UserConfigDir()` 下的 `go-start/templates.yaml` 读取。macOS 默认位置为 `~/Library/Application Support/go-start/templates.yaml`。

## 用本地模板验证改动

```bash
go-start new order-api --local ../layouts --path ddd --module example.org/order-api
go-start inspect order-api --json
```

本地目录会包含未提交文件。创建前请检查配置和敏感文件。默认忽略 `.git`、`.idea`、`.DS_Store`、`.env` 和 `.env.*`，保留 `.env.example` 和 `.env.sample`。其他文件（含 CI 工作流和配置）会复制，请先确认模板可信。

## 生成结果

- 只改写根 `go.mod` 的模块声明、指向旧模块的 Go 导入和标准单行 Proto `option go_package`。保留包别名、注释与业务字符串。README、Makefile、迁移脚本中的旧名称需自行检查。
- 生成到临时目录，全部成功后才移入目标位置。不会执行模板脚本、安装依赖、推送仓库或自动运行数据库迁移。
- 根目录的 `.go-start.yaml` 记录格式版本和模板来源。Git 来源含引用及实际提交，本地来源只记录目录名及所选子目录。`inspect` 从项目当前的 `go.mod` 读取模块名。
- 应用可以同时使用 MySQL、PostgreSQL、MongoDB 和 Elasticsearch。脚手架不枚举数据源或推断读写关系。连接配置、仓储和依赖装配沿用模板实现。`new` 不会为这些数据源生成 CRUD，也不会替换其配置。
