# {{.ProjectName}}

{{.ProjectName}} is a Go web application built with go-start.

## Project Structure

```
{{.ProjectName}}/
├── cmd/
│   └── server/
│       └── main.go          # Application entry point
├── internal/
│   ├── controller/          # HTTP handlers
│   ├── service/             # Business logic
│   ├── repository/          # Data access layer
│   └── model/               # Data models
├── config/
│   ├── config.go            # Configuration loading
│   └── config.yaml          # Configuration file
└── pkg/                     # Private packages
    ├── database/            # Database wrapper
    └── httpx/               # HTTP utilities
```

## Getting Started

### Prerequisites

- Go 1.21 or higher
- MySQL 5.7+ or PostgreSQL 12+

### Installation

1. Clone the repository
```bash
git clone <your-repo-url>
cd {{.ProjectName}}
```

2. Install dependencies
```bash
go mod download
```

3. Configure the application
```bash
cp config.yaml.example config.yaml
# Edit config.yaml with your settings
```

4. Run the application
```bash
go run cmd/server/main.go
```

### Build

```bash
go build -o bin/server cmd/server/main.go
./bin/server
```

## API Documentation

### Health Check

```
GET /health
```

### User APIs

业务接口全部使用 POST，参数放在 JSON 请求体里。

```
POST /api/v1/users/create   # Create user
POST /api/v1/users/list     # List users, body: {"page": 1, "page_size": 20}
POST /api/v1/users/detail   # Get user, body: {"id": 1}
POST /api/v1/users/update   # Update user, body: {"id": 1, ...}
POST /api/v1/users/delete   # Delete user, body: {"id": 1}
```

## Configuration

Edit `config.yaml` to configure:

- Server port
- Database connection

## Development

### Add New API

1. Define model in `internal/model/`
2. Create repository in `internal/repository/`
3. Create service in `internal/service/`
4. Create controller in `internal/controller/`
5. Register the POST route in `internal/controller/controller.go`

## License

MIT

## Delivery

Run `go mod tidy` and commit go.mod and go.sum before the first push.
Build with `docker build -t {{.ProjectName}} .`, then mount config.yaml read-only at /app/config.yaml (UID 10001).
The workflow verifies PRs without credentials. Set IMAGE_REGISTRY and ACR_USERNAME / ACR_PASSWORD to enable publishing.
Optional CI_WEBHOOK (JSON) and FEISHU_WEBHOOK (card) are repository secrets.
See [workflow settings](https://github.com/Martindeeepdark/go-template/tree/6ee30a6ee4c4a5a0344f3f534b6cda92f2e57354#ci镜像与通知) for GO_IMAGE, RUNTIME_IMAGE and GitOps settings.
