package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
)

func newOpenAPICmd() *cobra.Command {
	var outPath string
	var checkOnly bool

	cmd := &cobra.Command{
		Use:   "openapi",
		Short: "基于 go-common/httpx 导出项目的 OpenAPI 3.1 文档",
		Example: `  go-start openapi
  go-start openapi --out docs/openapi.json --check`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			entry := filepath.Join("cmd", "openapi", "main.go")
			if _, err := os.Stat(entry); err != nil {
				return fmt.Errorf("未找到 %s，请先确认项目已接入 go-common/httpx 导出入口", entry)
			}
			gen := exec.CommandContext(cmd.Context(), "go", "run", "./cmd/openapi", "-out", outPath)
			gen.Stdout = cmd.OutOrStdout()
			gen.Stderr = cmd.ErrOrStderr()
			if err := gen.Run(); err != nil {
				return fmt.Errorf("导出 OpenAPI 文档失败: %w", err)
			}
			if checkOnly {
				diff := exec.CommandContext(cmd.Context(), "git", "diff", "--exit-code", outPath)
				diff.Stdout = cmd.OutOrStdout()
				diff.Stderr = cmd.ErrOrStderr()
				if err := diff.Run(); err != nil {
					return fmt.Errorf("检测到 %s 存在未提交漂移，请重新生成并提交", outPath)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&outPath, "out", "o", "docs/openapi.json", "OpenAPI 输出文件路径")
	cmd.Flags().BoolVar(&checkOnly, "check", false, "导出后检查 git diff 是否存在未同步漂移")
	return cmd
}
