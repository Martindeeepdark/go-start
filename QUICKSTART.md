# 从第一个请求到第二个接口

## 安装与排错

安装需要 Go 1.24+。当前指南使用 main 上的新命令。首次安装会下载 CLI 的依赖。

```sh
go install github.com/Martindeeepdark/go-start/cmd/go-start@main
go-start version
go-start doctor --verbose
```

找不到 go-start 时检查 `go env GOBIN`，为空时使用 GOPATH 第一项的 bin 目录。macOS 和 Linux 可在当前终端执行

```sh
bin=$(go env GOBIN)
go_path=$(go env GOPATH)
export PATH="${bin:-${go_path%%:*}/bin}:$PATH"
```

Windows 可在 PowerShell 执行

```powershell
$bin = go env GOBIN
if (-not $bin) { $bin = Join-Path ((go env GOPATH).Split(';')[0]) 'bin' }
$env:Path = "$bin;$env:Path"
```

## 运行示例

```sh
go-start new hello -t minimal
cd hello
go test ./...
go-start run
```

另开终端，检查健康状态和业务响应。

```sh
curl http://127.0.0.1:8080/health
curl -H 'Content-Type: application/json' -d '{"name":"Go"}' http://127.0.0.1:8080/hello
```

预期分别返回 `{"status":"ok"}` 和 `{"message":"Hello, Go!"}`。PowerShell 可用 `Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/hello -ContentType application/json -Body '{"name":"Go"}'`。

8080 被占用时运行 `go-start run -- -port 8081`，请求端口也改成 8081。按 Ctrl+C 停止。程序入口可以是 main.go、cmd/main.go 或 cmd/server/main.go，也可以手动指定 `go-start run --entry ./cmd/api`。

## 完成第二个接口

1. 在 hello 目录执行以下命令。如果已按首页生成过，可以直接进入下一步。

```sh
go-start make action hello/wave --path /hello/wave
go-start route list
```

2. 将 `internal/httpapi/hello/wave_endpoint.go` 替换为以下实现。保留方法上的路由声明。

```go
package hello

import "net/http"

// go-start:route POST /hello/wave
func (h *Handler) Wave(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"message":"Hi!"}`))
}
```

3. 将 `internal/httpapi/hello/wave_endpoint_test.go` 替换为以下测试，然后验证。

```go
package hello

import (
	"net/http/httptest"
	"testing"
)

func TestWave(t *testing.T) {
	w := httptest.NewRecorder()
	(&Handler{}).Wave(w, httptest.NewRequest("POST", "/hello/wave", nil))
	if w.Code != 200 || w.Body.String() != `{"message":"Hi!"}` {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
}
```

```sh
go test ./...
go-start check
go-start run
```

此时应显示两条业务路由、零个问题。另开终端执行 `curl -X POST http://127.0.0.1:8080/hello/wave`，应返回 `{"message":"Hi!"}`。

下一步可以尝试[已有项目增量开发](docs/iteration.md)或[使用自己的 Git 模板](docs/templates.md)。
