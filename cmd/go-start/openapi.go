package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Martindeeepdark/go-common/httpx"
	"github.com/Martindeeepdark/go-start/internal/iterate"
	"github.com/Martindeeepdark/go-start/internal/openapi"
	"github.com/danielgtaylor/huma/v2"
	"github.com/spf13/cobra"
)

func newOpenAPICmd() *cobra.Command {
	var outPath string
	var checkOnly bool

	cmd := &cobra.Command{
		Use:   "openapi",
		Short: "导出 OpenAPI 3.1 路由及可识别的 MVC 请求和响应结构",
		Example: `  go-start openapi
  go-start openapi --out docs/openapi.json --check`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			entry := filepath.Join("cmd", "openapi", "main.go")
			if _, err := os.Stat(entry); os.IsNotExist(err) {
				return exportRoutes(outPath, checkOnly)
			} else if err != nil {
				return err
			}
			dest := outPath
			if checkOnly {
				dir, err := os.MkdirTemp("", "go-start-contract-*")
				if err != nil {
					return err
				}
				defer os.RemoveAll(dir)
				dest = filepath.Join(dir, "openapi.json")
			}
			gen := exec.CommandContext(cmd.Context(), "go", "run", "./cmd/openapi", "-out", dest)
			gen.Stdout = cmd.OutOrStdout()
			gen.Stderr = cmd.ErrOrStderr()
			if err := gen.Run(); err != nil {
				return fmt.Errorf("导出 OpenAPI 文档失败: %w", err)
			}
			if checkOnly {
				got, err := os.ReadFile(dest)
				if err != nil {
					return err
				}
				return compareContract(outPath, got)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&outPath, "out", "o", "docs/openapi.json", "OpenAPI 输出文件路径")
	cmd.Flags().BoolVar(&checkOnly, "check", false, "检查路由及可识别的 DTO 是否与已有契约一致，不写入文件")
	return cmd
}

// Existing typed exporters take precedence. For a plain service, publish only
// the routes and path parameters we know, without guessing request DTOs.
func exportRoutes(path string, check bool) error {
	routes, err := iterate.Routes()
	if err != nil {
		return err
	}
	if len(routes) == 0 {
		return fmt.Errorf("没有可导出的路由，请提供 cmd/openapi/main.go 或注册业务接口")
	}
	if plan, err := iterate.Sync(); err != nil {
		return err
	} else if len(plan) > 0 {
		return fmt.Errorf("路由表未同步，请运行 go-start route sync")
	}
	srv := httpx.New(httpx.Config{Title: "Service API", Version: "1.0.0"})
	api := srv.API().OpenAPI()
	routes = append(routes, iterate.Route{Method: "GET", Path: "/health", Group: "system", Action: "Health"})
	for _, r := range routes {
		op := &huma.Operation{Path: strings.TrimSuffix(r.Path, "{$}"), Method: r.Method, Tags: []string{r.Group}, Summary: r.Action, Responses: map[string]*huma.Response{"default": {Description: "Service response"}}}
		if r.Pending {
			op.Summary += " (pending)"
		}
		parts := strings.Split(op.Path, "/")
		for i, p := range parts {
			if strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}") {
				name := strings.TrimSuffix(p[1:len(p)-1], "...")
				parts[i] = "{" + name + "}"
				op.Parameters = append(op.Parameters, &huma.Param{Name: name, In: "path", Required: true, Schema: &huma.Schema{Type: "string"}})
			}
		}
		op.Path = strings.Join(parts, "/")
		api.AddOperation(op)
	}
	if err := openapi.AddMVC(api, routes); err != nil {
		return err
	}
	if check {
		data, err := srv.OpenAPIJSON()
		if err != nil {
			return err
		}
		return compareContract(path, append(data, '\n'))
	}
	return srv.WriteOpenAPIFile(path)
}

func compareContract(path string, data []byte) error {
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(old, data) {
		return fmt.Errorf("%s 与当前接口契约不一致，请运行 go-start openapi", path)
	}
	return nil
}
