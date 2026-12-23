package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Version can be set by a release build. go install records its module version.
var Version = "dev"

func versionString() string {
	if Version != "dev" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 8 {
				return "dev-" + s.Value[:8]
			}
		}
	}
	return "dev"
}

func main() {
	Version = versionString()
	var rootCmd = &cobra.Command{
		Use:   "go-start",
		Short: "Go Web 项目脚手架 & 代码生成器",
		Long:  `从模板创建 Go 服务，给现有模块增加接口、测试和迁移。`,
		Example: `  go-start new hello -t minimal
  cd hello
  go-start run
  go-start template list`,
		SilenceUsage:  true,
		Version:       Version,
		SilenceErrors: true,
	}

	// Cobra's Print helpers default to stderr. Keep normal output usable in pipelines.
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
	rootCmd.AddCommand(newProjectCmd(), newRunCmd(), newTemplateCmd(), newInspectCmd())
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
