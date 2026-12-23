package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	// Version is set by build flags or git tag
	// If not set, defaults to "dev"
	Version = "v1.6.1"
)

func main() {
	var rootCmd = &cobra.Command{
		Use:           "go-start",
		Short:         "Go Web 项目脚手架 & 代码生成器",
		Long:          `从模板创建 Go 项目，在已有模块中新增 HTTP 接口、维护路由和检查 SQL 迁移。`,
		Version:       Version,
		SilenceErrors: true,
	}

	rootCmd.AddCommand(newProjectCmd(), newInspectCmd())
	rootCmd.AddCommand(newMakeCmd(), newRouteCmd(), newCheckCmd())
	rootCmd.AddCommand(newCreateCmd())
	rootCmd.AddCommand(newGenCmd())
	rootCmd.AddCommand(newOpenAPICmd())
	rootCmd.AddCommand(newDoctorCmd(), newDeployCmd())
	rootCmd.AddCommand(newVersionCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "显示版本号",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("go-start 版本 %s\n", Version)
			fmt.Println("GitHub: https://github.com/Martindeeepdark/go-start")
			fmt.Println("文档: https://github.com/Martindeeepdark/go-start#readme")
		},
	}
}
