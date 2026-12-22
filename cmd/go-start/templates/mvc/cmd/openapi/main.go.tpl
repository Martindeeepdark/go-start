package main

import (
	"context"
	"flag"
	"log"
	"net/http"

	"github.com/Martindeeepdark/go-common/httpx"
	"github.com/danielgtaylor/huma/v2"
)

type healthOutput struct {
	Body struct {
		Status string `json:"status" doc:"服务状态"`
	}
}

// 离线导出 OpenAPI 3.1 契约文件，供前端生成 TypeScript 类型与 CI 漂移检查。
func main() {
	out := flag.String("out", "docs/openapi.json", "OpenAPI 输出文件路径")
	flag.Parse()

	srv := httpx.New(httpx.Config{
		Title:   "{{.ProjectName}} API",
		Version: "1.0.0",
	})

	httpx.Register(srv, huma.Operation{
		OperationID: "health-check",
		Method:      http.MethodGet,
		Path:        "/api/v1/health",
		Summary:     "健康检查",
		Tags:        []string{"system"},
	}, func(_ context.Context, _ *struct{}) (*healthOutput, error) {
		out := &healthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})

	if err := srv.WriteOpenAPIFile(*out); err != nil {
		log.Fatalf("导出 OpenAPI 文档失败: %v", err)
	}
	log.Printf("OpenAPI 文档已生成: %s", *out)
}
