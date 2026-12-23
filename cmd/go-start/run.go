package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// Look for conventional Go entry points. Never interpret a command from template metadata.
func entrypoint(root string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return "", fmt.Errorf("请先进入包含 go.mod 的项目目录")
	}
	for _, pkg := range []string{".", "./cmd", "./cmd/server"} {
		file := filepath.Join(root, pkg, "main.go")
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.PackageClauseOnly)
		if err == nil && f.Name.Name == "main" {
			return pkg, nil
		}
	}
	return "", fmt.Errorf("未找到 main.go、cmd/main.go 或 cmd/server/main.go，可用 go-start run --entry ./cmd/api")
}

func newRunCmd() *cobra.Command {
	var entry string
	cmd := &cobra.Command{Use: "run [-- 服务参数...]", Short: "在项目根目录运行 Go 服务", Example: "  go-start run\n  go-start run -- -port 8090\n  go-start run --entry ./cmd/api", RunE: func(cmd *cobra.Command, args []string) error {
		if entry == "" {
			var err error
			entry, err = entrypoint(".")
			if err != nil {
				return err
			}
		}
		if entry != "." && (!strings.HasPrefix(entry, "./") || !filepath.IsLocal(entry)) {
			return fmt.Errorf("--entry 必须是当前模块内的包路径，例如 ./cmd/api")
		}
		if info, err := os.Stat(entry); err != nil || !info.IsDir() {
			return fmt.Errorf("找不到入口目录 %s", entry)
		}
		child := exec.CommandContext(cmd.Context(), "go", append([]string{"run", entry}, args...)...)
		child.Stdin = cmd.InOrStdin()
		child.Stdout = cmd.OutOrStdout()
		child.Stderr = cmd.ErrOrStderr()
		return child.Run()
	}}
	cmd.Flags().StringVar(&entry, "entry", "", "指定入口包，默认自动检测")
	return cmd
}
