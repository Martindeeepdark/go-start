# go-start

[简体中文](README.md) · [Contributing](CONTRIBUTING.md) · [MIT](LICENSE)

Start a Go HTTP service, then add handlers, tests and migrations as it grows. The minimal project uses only the Go standard library. It runs independently of the CLI.

## First request

Use Go 1.24 or newer to install the CLI. The commands below use the main branch for features that may not be in a tagged release yet.

```sh
go install github.com/Martindeeepdark/go-start/cmd/go-start@main
go-start new hello -t minimal
cd hello
go-start run
```

If the binary is missing from PATH, check `go env GOBIN`. When empty, look under the first GOPATH entry's bin directory. Run this request in a second terminal.

```sh
curl -H 'Content-Type: application/json' -d '{"name":"Go"}' http://127.0.0.1:8080/hello
```

```json
{"message":"Hello, Go!"}
```

Stop with Ctrl+C. Run `go test ./...` and restart with `go run .`. To change the port, run `go-start run -- -port 8081`.

In an existing module, `go-start doctor` and `go-start run` check `main.go`, `cmd/main.go` and `cmd/server/main.go` in that order. If none provides an entry point, they look for executable packages directly under `cmd`, respecting build constraints and skipping nested modules. They select a single candidate automatically. If several qualify, both commands list the choices. Pick one with a command such as `go-start run --entry ./cmd/worker`.

## Add an endpoint

```sh
go-start make action hello/wave --path /hello/wave --dry-run
go-start make action hello/wave --path /hello/wave
go-start route list
go-start check
```

The last command intentionally flags the new 501 stub. Implement the handler in `internal/httpapi/hello/wave_endpoint.go`, replace the placeholder assertion in its test, and run the checks again. Business actions use POST. The health probe is GET /health. New handler groups require explicit wiring in the call to httpapi.New.

## Choose a layout

| Command | Result |
| --- | --- |
| `go-start new hello -t minimal` | Offline starter, standard library only |
| `go-start new orders` | [DDD template](https://github.com/Martindeeepdark/go-start-layout-ddd), Git and Go 1.25.4+, in-memory demo on port 8010 |
| `go-start new shop -t mvc` | [Gin MVC template](https://github.com/Martindeeepdark/go-start-layout-mvc), Git and Go 1.24+, in-memory demo on port 8080 |
| `go-start new billing --local ../layout` | Copy a local Go module and rewrite imports |
| `go-start create shop` | Legacy offline generator for Gin MVC with MySQL or PostgreSQL |

Use `go-start template list --json` to inspect sources. Pin Git templates with `--ref` and inspect the resolved commit with `go-start inspect orders`. Review third-party code before running it.

## Extend an MVC or DDD project

```sh
go-start new shop -t mvc --module example.org/shop
cd shop
go-start route list
go-start make action users/disable --path /api/v1/users/disable
go test ./...
go-start openapi
go-start check
```

The Gin router now has six business routes. The generated test exercises the application entry point and expects HTTP 501. The check flags the unfinished action. Keep the generated controller. Fill in the [DTO](testdata/mvc/dto/users_disable.go), [service](testdata/mvc/service/users_disable_action.go) and [regression test](testdata/mvc/users_disable_action_test.go). Generated routes use the deepest matching static Gin group and its middleware. On older projects, preview `go-start route sync --dry-run` to migrate root registrations. Review authorization before serving traffic. Regenerate the contract and run `go-start openapi --check` in CI. The built-in exporter describes routes and path parameters. A project exporter in `cmd/openapi/main.go` takes precedence.

```sh
go-start make resource coupons --dry-run
go-start make job users/notify
go-start make event users/disabled
go mod tidy
go test ./...
```

The resource preview covers five HTTP actions and tests. Jobs and in-process events use [go-common](https://github.com/Martindeeepdark/go-common). Bind the generated processor on the worker context and test the business effects. Then set REDIS_URL and a service-specific QUEUE_PREFIX to run `go run ./cmd/worker`. The worker test uses an isolated Redis emulator. [See the wiring examples](docs/native.md).

Already working in a Go module? Preview a migration with `go-start make migration add_status --source orders_mysql --dry-run`. No project bootstrap is required. Docker, GitOps and cloud credentials are optional.
