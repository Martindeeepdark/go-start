package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// Only inspect files selected for this build. A main package may contain
// helpers, tests or methods named main without an executable entry point.
func isCommand(dir string, requireMainFile bool) bool {
	pkg, err := build.ImportDir(dir, 0)
	if err != nil || pkg.Name != "main" {
		return false
	}
	files := append(pkg.GoFiles, pkg.CgoFiles...)
	if requireMainFile && !slices.Contains(files, "main.go") {
		return false
	}
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Name.Name == "main" && fn.Recv == nil && fn.Body != nil &&
				fn.Type.TypeParams == nil && fn.Type.Params.NumFields() == 0 && fn.Type.Results.NumFields() == 0 {
				return true
			}
		}
	}
	return false
}

var errNoEntry = errors.New("没有默认服务入口。库项目可直接运行 go test ./...")

// Prefer conventional main.go locations before looking one level below cmd.
// Never interpret a command from template metadata.
func entrypoint(root string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return "", fmt.Errorf("请先进入包含 go.mod 的项目目录")
	}
	if isCommand(root, true) {
		return ".", nil
	}
	cmd := filepath.Join(root, "cmd")
	if _, err := os.Stat(filepath.Join(cmd, "go.mod")); !os.IsNotExist(err) {
		return "", errNoEntry
	}
	if isCommand(cmd, true) {
		return "./cmd", nil
	}
	dirs, err := os.ReadDir(cmd)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	var entries []string
	for _, d := range dirs {
		name := d.Name()
		if !d.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "vendor" {
			continue
		}
		dir := filepath.Join(cmd, name)
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); !os.IsNotExist(err) {
			continue
		}
		if name == "server" && isCommand(dir, true) {
			return "./cmd/server", nil
		}
		if isCommand(dir, false) {
			entries = append(entries, "./cmd/"+name)
		}
	}
	switch len(entries) {
	case 0:
		return "", errNoEntry
	case 1:
		return entries[0], nil
	default:
		const prefix = "\n  go-start run --entry "
		return "", fmt.Errorf("找到多个入口，请指定其中一个：%s%s", prefix, strings.Join(entries, prefix))
	}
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
	cmd.Flags().StringVar(&entry, "entry", "", "指定入口包，默认依次查找 .、./cmd、./cmd/server 下的 main.go，再查找 ./cmd 下唯一的可执行包")
	return cmd
}
