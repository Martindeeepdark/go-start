# go-start

在 Go 模块中新增接口、同步路由、维护 SQL 迁移，也可以从 Git 或本地模板新建项目。可运行 `go install github.com/Martindeeepdark/go-start/cmd/go-start@v1.5.0` 安装，也可从源码构建。

```bash
go build -o bin/go-start ./cmd/go-start
export PATH="$PWD/bin:$PATH"
```

## 接入部署仓

业务仓与包含 templates/service 的部署仓放在同级目录，或设置 GO_START_DEPLOY_DIR。模板、镜像仓地址及环境规则由独立部署仓管理。

```bash
go-start deploy init --project shop --service orders --ingress --dry-run
go-start deploy init --project shop --service orders --ingress
go-start deploy doctor
go-start deploy pr --dry-run
```

详见[部署接入、模板格式与远端检查](docs/deploy.md)。

## 已有项目

在服务的 go.mod 所在目录执行，无需先运行 new。

```bash
go-start make action orders/show --path '/v1/orders/{id}'
go-start make action orders/cancel --path '/v1/orders/{id}/cancel'
go-start route list
go-start make migration add_cancelled_at --source orders_mysql
go-start check
```

新建接口默认返回 501。接入服务入口、实现业务、改写断言并补全迁移前，check 会报错。跨版本检查可以加 `--base origin/main`。[两轮迭代示例、Kratos 接入和 CI 检查](docs/iteration.md)

| 需求 | 命令 | 写入范围 |
| --- | --- | --- |
| 新增 HTTP 动作 | make action | 新方法、测试和首次创建的 Handler，更新生成路由表 |
| 新增业务码 | make error | 生成错误常量和构造函数，检查重复定义 |
| 为已有模块补充响应包 | make response | 仅在缺失时创建标准库响应文件 |
| 改路由或删除接口 | route sync | 仅重建路由表，手改过的生成文件会触发保护 |
| 按数据源添加迁移 | make migration | 每个数据源独立的 up/down 文件 |
| 复用项目自己的开发约定 | make recipe | 按项目 YAML 模板创建一组新 Go 文件 |
| 从数据库导出整套 CRUD | gen db | 仅允许空目录或新目录，默认 ./generated |

业务路由只允许 POST，`make action` 的 `--method` 缺省为 POST，传其他值在写入前报错；健康探查 `GET /health` 由生成的路由表自带，供容器探针调用。业务失败按 HTTP 200 和独立业务码返回。鉴权、限流和系统错误保留相应 HTTP 状态。详见[响应格式与接入步骤](docs/responses.md)。

上述写入型 make 命令与 route sync 均支持 `--dry-run --json`。旧的 create 只允许新目录。现有服务不要反复执行全量 CRUD 生成，先在独立目录导出并审查差异。

### 从已有模板创建项目

从源码构建 CLI 需要 Go 1.24+。Git 模板还需要本机的 Git 命令。
`new` 默认从 [go-template](https://github.com/Martindeeepdark/go-template) 拉取完整的 DDD 项目，包含 Dockerfile、镜像发布、部署回写和 Webhook 配置。`create` 保留离线生成 Gin MVC 的用法，生成的 CI 调用固定版本的公共工作流。

```bash
go-start new order-api --module example.org/order-api
go-start new catalog-api --template kratos
# 也可以指定任意 Git 模板
go-start new another-api --repo https://github.com/Martindeeepdark/kratos_template.git \
  --branch main --module example.org/another-api
go-start inspect order-api --json
```

先预览可加 `--dry-run --json`。本地模板可以直接传 `--local ../layouts --path ddd`。
[模板别名、版本固定、缓存与文件处理规则](docs/templates.md)

### 手动安装

如果一键安装脚本无法使用,可以手动安装:

```bash
# 1. 安装
go install github.com/Martindeeepdark/go-start/cmd/go-start@latest

# 2. 添加到 PATH (只需一次)
echo 'export PATH=$PATH:$(go env GOPATH)/bin' >> ~/.zshrc
source ~/.zshrc

# 3. 验证
go-start --version
```

### 1 分钟体验

```bash
# 创建新项目
go-start create my-api

# 进入项目
cd my-api

# 配置数据库
cp config.yaml.example config.yaml
# 编辑 config.yaml 配置数据库连接

# 运行
go mod tidy
go run cmd/server/main.go

# 测试 API（业务接口全部为 POST，参数放在 JSON 请求体里）
curl -X POST http://localhost:8080/api/v1/users/list -H 'Content-Type: application/json' -d '{}'
```

### 详细教程

- 📚 **[5 分钟快速开始](QUICKSTART.md)** - 新手必读
- 📖 **[详细教程](docs/TUTORIAL.md)** - 进阶功能
- ⚙️ **[配置参考](docs/CONFIGURATION.md)** - 完整参数说明

---

## ✨ 核心功能

### 🎨 自动生成完整分层架构

```
internal/
├── dal/              # GORM Gen 生成的类型安全查询 API
│   ├── query/
│   └── model/
├── repository/       # 数据访问层（CRUD + 索引查询）
├── service/          # 业务逻辑层（内置缓存）
├── controller/       # HTTP 处理层（接口全部为 POST）
└── routes/           # 路由自动注册
```

### 🔒 类型安全的查询 API

```go
// ✅ 类型安全，IDE 自动补全，编译时检查
user, err := r.q.User.WithContext(ctx).
    Where(r.q.User.Username.Eq("alice")).  // 无魔法字符串
    Where(r.q.User.Age.Gte(18)).
    First()
```

### ⚡ 索引查询自动生成

```go
// 如果有 idx_username 索引，自动生成
func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*User, error) {
    return r.q.User.WithContext(ctx).
        Where(r.q.User.Username.Eq(username)).
        First()
}
```

### 💾 内置缓存支持

```go
// Service 层自动包含缓存逻辑
user, err := userService.GetByID(ctx, 1)
// 首次查询数据库，后续从缓存读取（10 分钟过期）
```

---

## 构建要求

从源码构建以 go.mod 中的版本为准。只有从数据库导出 CRUD 需要准备数据库。增量路由要求目标项目使用 Go 1.22+ 的 ServeMux 语义。

### 从源码安装

```bash
git clone https://github.com/Martindeeepdark/go-start.git
cd go-start
go build -o bin/go-start ./cmd/go-start/
sudo mv bin/go-start /usr/local/bin/
```

### 使用 go install

```bash
go install github.com/Martindeeepdark/go-start/cmd/go-start@latest
```

### 验证安装

```bash
go-start --version
go-start gen db --help
```

---

## 📖 使用示例

### 基础用法

```bash
# 从 MySQL 生成代码
go-start gen db \
  --dsn="root:pass@tcp(localhost:3306)/mydb" \
  --tables=users,posts,comments

# 从 PostgreSQL 生成代码
go-start gen db \
  --dsn="host=localhost user=root password=secret dbname=mydb" \
  --tables=users

# 使用通配符
go-start gen db \
  --dsn="..." \
  --tables="user*"

# 交互式选择表（推荐）
go-start gen db \
  --dsn="..." \
  --interactive
```

### 高级用法

```bash
# 指定模块路径
go-start gen db \
  --dsn="..." \
  --tables=users \
  --module=github.com/username/my-api

# 使用本地 DDD 项目模板
go-start new order-api --local ../layouts/ddd --module example.org/order-api

# 指定输出目录
go-start gen db \
  --dsn="..." \
  --tables=users \
  --output=./my-api
```

---

## 🏗️ 生成的代码结构

### MVC 架构（默认）

```
my-api/
├── cmd/
│   └── server/
│       └── main.go              # 应用入口（自动生成）
├── internal/
│   ├── dal/                     # GORM Gen 查询 API
│   │   ├── query/
│   │   │   ├── gen.go
│   │   │   └── users.go
│   │   └── model/
│   │       └── users.gen.go
│   ├── repository/              # 数据访问层
│   │   └── users.go
│   ├── service/                 # 业务逻辑层
│   │   └── users.go
│   ├── controller/              # HTTP 处理层
│   │   └── users.go
│   ├── routes/                  # 路由注册
│   │   └── auto_routes.go
│   └── model/                   # 领域模型
│       └── user.go
├── config/
│   └── config.yaml.example      # 配置文件示例
├── go.mod                       # Go 模块文件（自动生成）
└── README.md                    # 项目说明
```

### DDD 项目示例（目录由所选模板决定）

```
my-api/
├── internal/
│   ├── domain/                  # 领域层
│   │   └── user/
│   │       ├── User.go          # 实体
│   │       ├── repository.go    # 仓储接口
│   │       └── service.go       # 领域服务
│   ├── application/             # 应用层
│   │   └── user/
│   │       └── service.go       # 应用服务
│   ├── infrastructure/          # 基础设施层
│   │   └── persistence/
│   │       └── UserRepositoryImpl.go
│   └── interface/               # 接口层
│       └── http/
│           └── user/
│               └── controller.go
```

---

## 🔧 配置说明

### 环境变量

生成的项目支持以下环境变量：

| 变量名 | 说明 | 示例 |
|--------|------|------|
| `DATABASE_DSN` | 数据库连接字符串 | `root:pass@tcp(localhost:3306)/mydb` |
| `REDIS_ADDR` | Redis 地址 | `localhost:6379` |
| `SERVER_PORT` | 服务器端口 | `8080` |

### 数据库支持

- ✅ MySQL 5.7+
- ✅ PostgreSQL 12+
- 🟡 SQLite 3+（计划中）
- 🟡 MongoDB（计划中）

---

## 📚 文档

- 📖 **[5 分钟快速开始](QUICKSTART.md)** - 新手必读教程
- 🎓 **[详细教程](docs/TUTORIAL.md)** - 进阶功能和最佳实践
- ⚙️ **[配置参考](docs/CONFIGURATION.md)** - 完整参数说明
- 🏗️ **[架构设计](docs/ARCHITECTURE.md)** - 技术架构详解
- ❓ **[常见问题](docs/FAQ.md)** - 问题解答

---

## 🤝 参与贡献

欢迎贡献代码、报告问题或提出建议！

1. Fork 本仓库
2. 创建特性分支 (`git checkout -b feature/AmazingFeature`)
3. 提交更改 (`git commit -m 'Add some AmazingFeature'`)
4. 推送到分支 (`git push origin feature/AmazingFeature`)
5. 开启 Pull Request

详见 [贡献指南](CONTRIBUTING.md)

---

## 🙏 致谢

- [GORM](https://github.com/go-gorm/gorm) - 强大的 Go ORM 库
- [GORM Gen](https://github.com/go-gorm/gen) - 类型安全的 DAO 生成器
- [Gin](https://github.com/gin-gonic/gin) - 高性能 Go Web 框架
- [nunu](https://github.com/go-nunu/nunu) - 优秀的 Go 项目脚手架工具
- [Cobra](https://github.com/spf13/cobra) - 强大的 CLI 应用框架

---

## 📄 开源协议

本项目基于 [MIT License](LICENSE) 开源。

---

## 📮 联系方式

- **问题反馈**: [GitHub Issues](https://github.com/Martindeeepdark/go-start/issues)
- **功能建议**: [GitHub Discussions](https://github.com/Martindeeepdark/go-start/discussions)

---

<div align="center">

**⭐ 如果这个项目对你有帮助，请给个 Star 支持一下！**

Made with ❤️ by [Martindeeepdark](https://github.com/Martindeeepdark)

</div>
