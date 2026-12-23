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

Already working in a Go module? Preview a migration with `go-start make migration add_status --source orders_mysql --dry-run`. No project bootstrap is required. Docker, GitOps and cloud credentials are optional.
