package main

import (
	"encoding/json"
	"fmt"

	"github.com/Martindeeepdark/go-start/internal/iterate"
	"github.com/spf13/cobra"
)

func changeCmd(use, short string, arity int, build func([]string) (iterate.Plan, error)) *cobra.Command {
	var dry, jsonOut bool
	c := &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(arity), SilenceUsage: true,
		RunE: func(c *cobra.Command, args []string) error {
			plan, err := iterate.Run(dry, func() (iterate.Plan, error) { return build(args) })
			if err != nil {
				return err
			}
			if jsonOut {
				return json.NewEncoder(c.OutOrStdout()).Encode(struct {
					Dry     bool         `json:"dry_run"`
					Changes iterate.Plan `json:"changes"`
				}{dry, plan})
			}
			if dry {
				c.Println("仅预览，未写入文件")
			}
			if len(plan) == 0 {
				c.Println("无变更")
			}
			for _, item := range plan {
				c.Printf("%-7s %s\n", item.Action, item.Path)
			}
			if !dry && (c.Name() == "event" || c.Name() == "job") {
				c.Println("运行 go mod tidy 拉取依赖，再执行 go test ./...")
			}
			return nil
		}}
	c.Flags().BoolVar(&dry, "dry-run", false, "只预览文件变更")
	c.Flags().BoolVar(&jsonOut, "json", false, "输出 JSON")
	return c
}

func newMakeCmd() *cobra.Command {
	c := &cobra.Command{Use: "make", Short: "在当前模块中增量开发"}
	var method, path, source string
	action := changeCmd("action <领域/动作>", "新增 HTTP 方法、测试并同步路由表", 1, func(args []string) (iterate.Plan, error) {
		return iterate.Action(args[0], method, path)
	})
	action.Example = "  go-start make action orders/show --path '/orders/{id}'"
	// 业务路由只允许 POST：method 缺省即 POST，传其他值在写入前报错。
	action.Flags().StringVar(&method, "method", "POST", "HTTP 方法，业务路由只允许 POST")
	action.Flags().StringVar(&path, "path", "", "MVC 和 DDD 使用静态路径，标准库模板支持 Go 1.22+ 路径参数")
	_ = action.MarkFlagRequired("path")
	migration := changeCmd("migration <名称>", "按数据源新建 up/down SQL 文件", 1, func(args []string) (iterate.Plan, error) {
		return iterate.MakeMigration(source, args[0])
	})
	migration.Flags().StringVar(&source, "source", "", "逻辑数据源名，例如 orders_mysql")
	_ = migration.MarkFlagRequired("source")
	recipe := changeCmd("recipe <模板名> <领域/名称>", "按项目 .go-start/recipes 中的约定新增一组 Go 文件", 2, func(args []string) (iterate.Plan, error) {
		return iterate.Recipe(args[0], args[1])
	})
	recipe.Example = "  go-start make recipe job orders/expire_order"
	response := changeCmd("response", "为已有服务添加标准库响应包", 0, func([]string) (iterate.Plan, error) { return iterate.Response() })
	var code int32
	var msg string
	business := changeCmd("error <领域/错误名>", "生成业务错误码和错误构造函数", 1, func(args []string) (iterate.Plan, error) { return iterate.MakeError(args[0], code, msg) })
	business.Flags().Int32Var(&code, "code", 0, "业务错误码")
	business.Flags().StringVar(&msg, "message", "", "可向调用方展示的消息")
	_ = business.MarkFlagRequired("code")
	_ = business.MarkFlagRequired("message")
	job := changeCmd("job <领域/动作>", "生成 go-common 队列任务、注册表与 Redis Worker", 1, func(args []string) (iterate.Plan, error) { return iterate.MakeJob(args[0]) })
	event := changeCmd("event <领域/事件>", "生成 go-common 进程内事件、订阅入口和测试", 1, func(args []string) (iterate.Plan, error) { return iterate.MakeEvent(args[0]) })
	var prefix string
	resource := changeCmd("resource <资源名>", "一次生成增删改查、列表五个路由和入口测试，业务逻辑待填", 1, func(args []string) (iterate.Plan, error) { return iterate.Resource(args[0], prefix) })
	resource.Flags().StringVar(&prefix, "prefix", "", "静态路径前缀，默认 MVC 为 /api/v1/<资源名>，DDD 为 /<资源名>")
	c.AddCommand(action, migration, recipe, response, business, job, event, resource)
	return c
}

func newRouteCmd() *cobra.Command {
	c := &cobra.Command{Use: "route", Short: "查看和同步 go-start 管理的 HTTP 路由"}
	var jsonOut bool
	list := &cobra.Command{Use: "list", Short: "从源码列出路由", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		routes, err := iterate.Routes()
		if err != nil {
			return err
		}
		if jsonOut {
			return json.NewEncoder(c.OutOrStdout()).Encode(routes)
		}
		for _, r := range routes {
			c.Printf("%-7s %-32s %s.%s   %s\n", r.Method, r.Path, r.Group, r.Action, r.File)
		}
		return nil
	}}
	list.Flags().BoolVar(&jsonOut, "json", false, "输出 JSON")
	c.AddCommand(list, changeCmd("sync", "按源码重新生成路由表", 0, func([]string) (iterate.Plan, error) { return iterate.Sync() }))
	return c
}

func newCheckCmd() *cobra.Command {
	var jsonOut bool
	var base string
	c := &cobra.Command{Use: "check", Short: "检查增量路由、占位实现、测试文件与 SQL 迁移", Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(c *cobra.Command, _ []string) error {
			report := iterate.Check(base)
			if jsonOut {
				if err := json.NewEncoder(c.OutOrStdout()).Encode(report); err != nil {
					return err
				}
			} else {
				c.Printf("%d 条路由，%d 个业务码，%d 组迁移，%d 个问题\n", len(report.Routes), len(report.Codes), len(report.Migrations), len(report.Issues))
				for _, problem := range report.Issues {
					c.Println("-", problem)
				}
			}
			if len(report.Issues) > 0 {
				return fmt.Errorf("go-start check 未通过")
			}
			return nil
		}}
	c.Flags().BoolVar(&jsonOut, "json", false, "输出 JSON")
	c.Flags().StringVar(&base, "base", "", "对比 Git 基线，检查路由移除和历史迁移改写")
	return c
}
