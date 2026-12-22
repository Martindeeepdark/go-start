# go-start 快速开始

已有服务请先读[增量开发指南](docs/iteration.md)。下文仅演示在新目录中使用数据库全量生成。构建本工具需要 Go 1.24+，此示例另需测试数据库。

## 第一步：构建工具

```bash
cd /path/to/go-start
go build -o bin/go-start ./cmd/go-start
```

## 第二步：准备数据库

创建一个测试表：

```sql
CREATE DATABASE testdb;
USE testdb;

CREATE TABLE users (
    id INT AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(50) NOT NULL UNIQUE,
    email VARCHAR(100) NOT NULL UNIQUE,
    age INT DEFAULT 0,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_username (username),
    INDEX idx_email (email)
);
```

## 第三步：生成代码

```bash
./bin/go-start gen db \
  --dsn="root:password@tcp(localhost:3306)/testdb" \
  --tables=users \
  --output=./myproject \
  --module=github.com/username/myproject
```

**预期输出**：

```
🔌 正在连接数据库...
📊 DSN: root:***@tcp(localhost:3306)/testdb
📋 将生成 1 张表: users
🏗️  架构模式: MVC

✅ 代码生成完成！

📦 已生成:
  ✓ Model (数据模型)
  ✓ Repository (数据访问层 + CRUD + 高级查询)
  ✓ Service (业务逻辑层 + 缓存)
  ✓ Controller (HTTP 处理器，接口全部为 POST)
  ✓ Routes (路由注册)
  ✓ pkg/cache (Redis 缓存封装)
  ✓ pkg/httpx/response (统一响应格式)
```

## 第四步：查看生成的代码

```bash
tree myproject -L 3
```

你会看到：

```
myproject/
├── cmd/
│   └── server/
│       └── main.go              # ✅ 应用入口（已生成）
├── internal/
│   ├── dal/                     # GORM Gen 查询 API
│   │   ├── query/
│   │   │   ├── gen.go
│   │   │   └── users.go
│   │   └── model/
│   │       └── users.gen.go
│   ├── model/
│   │   └── common.go            # ✅ 通用模型（已生成）
│   ├── repository/              # 数据访问层
│   │   └── users.go
│   ├── service/                 # 业务逻辑层（带缓存）
│   │   └── users.go
│   ├── controller/              # HTTP 处理层（接口全部为 POST）
│   │   └── users.go
│   └── routes/                  # 路由注册
│       └── auto_routes.go
├── pkg/
│   ├── cache/
│   │   └── cache.go             # ✅ Redis 缓存封装（已生成）
│   └── httpx/
│       └── response/
│           └── response.go      # ✅ 统一响应格式（已生成）
├── go.mod                       # ✅ Go 模块文件（已生成）
└── config.yaml.example          # ✅ 配置文件示例（已生成）
```

## 第五步：运行服务

**✅ main.go 已经生成，无需手动编写！**

```bash
cd myproject

# 设置数据库环境变量
export DATABASE_DSN="root:password@tcp(localhost:3306)/testdb"

# 运行服务
go run cmd/server/main.go
```

**预期输出**：

```
2024/12/26 15:30:00 INFO Starting github.com/username/myproject...
2024/12/26 15:30:01 INFO Database connected successfully
2024/12/26 15:30:01 INFO [GIN-debug] Listening and serving HTTP on :8080
```

## 第六步：测试 API

业务接口全部使用 POST，参数放在 JSON 请求体里；`GET /health` 是健康探查。

```bash
# 创建用户
curl -X POST http://localhost:8080/api/v1/users/create \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","email":"alice@example.com","age":25}'

# 获取列表
curl -X POST http://localhost:8080/api/v1/users/list \
  -H "Content-Type: application/json" \
  -d '{"page":1,"page_size":20}'

# 获取详情
curl -X POST http://localhost:8080/api/v1/users/detail \
  -H "Content-Type: application/json" \
  -d '{"id":1}'

# 更新
curl -X POST http://localhost:8080/api/v1/users/update \
  -H "Content-Type: application/json" \
  -d '{"id":1,"username":"alice_updated","age":26}'

# 删除
curl -X POST http://localhost:8080/api/v1/users/delete \
  -H "Content-Type: application/json" \
  -d '{"id":1}'
```

## 完成！🎉

你现在有了一套完整的 POST 接口，包括：

- ✅ 类型安全的数据库操作（GORM Gen）
- ✅ 数据访问层（Repository）
- ✅ 业务逻辑层（Service，带缓存支持）
- ✅ HTTP 处理层（Controller）
- ✅ 自动路由注册
- ✅ 详细的中文注释

**每个功能都有详细注释，专注于业务逻辑即可！**

## 下一步

- 查看完整示例：[docs/COMPLETE_EXAMPLE.md](./docs/COMPLETE_EXAMPLE.md)
- 了解技术选型：[docs/GORM_TECH_CHOICE.md](./docs/GORM_TECH_CHOICE.md)
- 查看功能清单：[docs/FEATURE_CHECKLIST.md](./docs/FEATURE_CHECKLIST.md)

---

**重点**：生成的所有代码都有详细中文注释，即使你是新人也能快速理解！
