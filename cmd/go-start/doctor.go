package main

import (
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"strings"

	"github.com/Martindeeepdark/go-start/pkg/check"
	"github.com/spf13/cobra"
	"golang.org/x/mod/modfile"
)

func newDoctorCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{Use: "doctor", Short: "检查 Go 环境和项目入口，按需显示可选工具", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		info := check.CheckGoVersion()
		if !info.Valid {
			return fmt.Errorf("%s", strings.Join(info.Warnings, "\n"))
		}
		cmd.Println(info.Version)
		data, err := os.ReadFile("go.mod")
		switch {
		case err == nil:
			m, err := modfile.ParseLax("go.mod", data, nil)
			if err != nil {
				return err
			}
			if m.Module == nil {
				return fmt.Errorf("go.mod 缺少 module 声明")
			}
			if m.Go != nil && version.Compare(fmt.Sprintf("go%d.%d.%d", info.Major, info.Minor, info.Patch), "go"+m.Go.Version) < 0 {
				return fmt.Errorf("该项目需要 Go %s 或更高版本", m.Go.Version)
			}
			cmd.Println("模块", m.Module.Mod.Path)
			if entry, err := entrypoint("."); err == nil {
				cmd.Println("入口", entry, "· 运行 go-start run")
			} else {
				cmd.Println("没有默认服务入口。库项目可直接运行 go test ./...")
			}
		case os.IsNotExist(err):
			cmd.Println("当前目录没有 Go 模块。运行 go-start new hello -t minimal 创建示例")
		default:
			return err
		}
		if _, err := exec.LookPath("git"); err != nil {
			cmd.Println("未找到 Git，远程模板不可用。可使用 -t minimal 或 --local")
		}
		if verbose {
			for _, name := range []string{"git", "docker", "gh", "kustomize", "kubectl", "golangci-lint"} {
				path, err := exec.LookPath(name)
				if err != nil {
					path = "未找到（可选）"
				}
				cmd.Printf("%-16s%s\n", name, path)
			}
		}
		return nil
	}}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "显示可选工具路径")
	return cmd
}
