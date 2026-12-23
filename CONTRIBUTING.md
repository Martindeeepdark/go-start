# Contributing to go-start

## Reproduce a change

Use Go 1.24+ and Git. Install Kustomize or kubectl to include deployment rendering tests. Work in a feature branch and run these checks at the repository root.

```sh
go build -o ./bin/go-start ./cmd/go-start
go vet ./...
go test -race ./...
```

To check the generated application, run the binary from a temporary directory outside the repository. Generate a minimal project and run its tests with GOPROXY=off. The DDD path additionally needs Git and Go 1.25.4 or newer. CI starts the minimal, DDD and Gin MVC servers and builds the legacy MVC container. Update the pinned layout commits after verifying template changes.

## Pull requests

- Include the command, expected result, actual result and regression test. Keep unrelated formatting changes separate.
- For generators, test preview mode, repeated runs and preservation of handwritten code.
- For CLI changes, update help and both README files. Keep machine-readable stdout free of progress text when --json is set.
- Remove connection strings, tokens, private hostnames and real customer data from logs and fixtures.

## 中文反馈

请附上 `go-start version`、`go version`、操作系统、最小复现命令、预期结果和实际输出。涉及生成器时，请说明是在新目录还是已有项目里执行。请勿上传真实连接串和密钥。
