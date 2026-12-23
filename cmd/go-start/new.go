package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/Martindeeepdark/go-start/internal/scaffold"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func newProjectCmd() *cobra.Command {
	var opts scaffold.Options
	var alias, catalog string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "new <项目名称>",
		Short: "从 Git 或本地模板创建项目，默认使用 DDD，支持 -t mvc 或 -t minimal",
		Example: `  go-start new hello -t minimal
  go-start new order-api
  go-start new order-api --repo https://github.com/Martindeeepdark/go-start-layout-mvc.git --ref main
  go-start new order-api --local ../layouts/ddd --module example.org/order-api
  go-start new order-api --template mvc --dry-run --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, ".") {
				return fmt.Errorf("项目名称必须为单个非隐藏目录名")
			}
			options := opts
			if options.Module == "" {
				options.Module = name
			}
			selected := alias
			if selected == "" && catalog == "" && options.Local == "" && options.Source.Repository == "" {
				if cmd.Flags().Changed("template") || cmd.Flags().Changed("repo") || cmd.Flags().Changed("local") {
					return fmt.Errorf("模板来源不能为空")
				}
				selected = "ddd"
			}
			if selected != "" {
				source, err := lookupTemplate(catalog, selected)
				if err != nil {
					return err
				}
				if options.Source.Ref != "" {
					if strings.Contains(selected, "@") {
						return fmt.Errorf("请勿同时指定 @版本 和 --ref/--branch")
					}
					source.Ref = options.Source.Ref
				}
				if options.Source.Path != "" {
					source.Path = options.Source.Path
				}
				options.Source = source
			} else if catalog != "" {
				return fmt.Errorf("--catalog 需要 --template")
			}
			p, err := scaffold.New(cmd.Context(), name, options)
			if err != nil {
				return err
			}
			if asJSON || p.DryRun {
				return printProject(cmd, p, asJSON)
			}
			cmd.Printf("已创建 %s  ·  %d 个文件\n", p.Module, len(p.Files))
			if p.Template.Commit != "" {
				cmd.Printf("模板 %s @ %s\n", p.Template.Repository, p.Template.Commit)
			}
			cmd.Printf("\n  cd %s\n  go test ./...\n", name)
			if _, err := entrypoint(name); err == nil {
				cmd.Println("  go-start run")
			}
			if selected == "minimal" && p.Template.Repository == "" {
				cmd.Println("\n另开终端测试")
				cmd.Println("  curl -H 'Content-Type: application/json' -d '{\"name\":\"Go\"}' http://127.0.0.1:8080/hello")
			} else if p.Template.Repository == mvcRepo && p.Template.Ref == "HEAD" && p.Template.Path == "" {
				cmd.Println("\n默认演示监听 127.0.0.1:8080，体验数据保存在内存中。")
				cmd.Println("  curl -H 'Content-Type: application/json' -d '{\"username\":\"alex\",\"email\":\"alex@example.org\"}' http://127.0.0.1:8080/api/v1/users/create")
			} else if p.Template.Repository == dddRepo && p.Template.Ref == "HEAD" && p.Template.Path == "" {
				cmd.Println("\n默认演示监听 127.0.0.1:8010，体验数据保存在内存中。")
			}
			return nil
		},
	}
	flags := cmd.Flags()
	flags.StringVarP(&opts.Module, "module", "m", "", "新模块路径，默认使用项目名")
	flags.StringVarP(&opts.Source.Repository, "repo", "r", "", "HTTPS 或 Git SSH 模板仓库")
	flags.StringVar(&opts.Source.Ref, "ref", "", "分支、标签或完整提交 SHA（默认 HEAD）")
	flags.StringVarP(&opts.Source.Ref, "branch", "b", "", "指定分支，同 --ref")
	flags.StringVar(&opts.Local, "local", "", "本地模板目录")
	flags.StringVarP(&alias, "template", "t", "", "模板列表中的名称，可加 @版本")
	flags.StringVar(&catalog, "catalog", "", "模板列表 YAML 文件（默认用户配置目录下的 go-start/templates.yaml）")
	flags.StringVar(&opts.Source.Path, "path", "", "仓库或模板下的子目录")
	flags.BoolVar(&opts.Offline, "offline", false, "仅从已有的 Git 缓存读取")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "检查模板并预览文件，不创建目标项目")
	flags.BoolVar(&asJSON, "json", false, "以 JSON 输出结果")
	cmd.MarkFlagsMutuallyExclusive("repo", "local", "template")
	cmd.MarkFlagsMutuallyExclusive("branch", "ref")
	return cmd
}

const mvcRepo = "https://github.com/Martindeeepdark/go-start-layout-mvc.git"
const dddRepo = "https://github.com/Martindeeepdark/go-start-layout-ddd.git"

func catalogSources(file string) (map[string]scaffold.Source, error) {
	catalog := map[string]scaffold.Source{}
	defaults := file == ""
	if defaults {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		file = filepath.Join(dir, "go-start", "templates.yaml")
		catalog["minimal"] = scaffold.Source{Name: "minimal"}
		catalog["ddd"] = scaffold.Source{Name: "ddd", Repository: dddRepo}
		catalog["mvc"] = scaffold.Source{Name: "mvc", Repository: mvcRepo}
	}
	data, err := os.ReadFile(file)
	if defaults && os.IsNotExist(err) {
		return catalog, nil
	}
	if err != nil {
		return nil, err
	}
	var custom map[string]scaffold.Source
	if err = yaml.Unmarshal(data, &custom); err != nil {
		return nil, fmt.Errorf("读取 %s: %w", file, err)
	}
	for name, source := range custom {
		if name == "" || source.Repository == "" {
			return nil, fmt.Errorf("模板列表 %s 中缺少 %q 的 repository", file, name)
		}
		if err := scaffold.ValidateRepository(source.Repository); err != nil {
			return nil, fmt.Errorf("模板 %q: %w", name, err)
		}
		source.Name = name
		catalog[name] = source
	}
	return catalog, nil
}

func lookupTemplate(file, alias string) (scaffold.Source, error) {
	catalog, err := catalogSources(file)
	if err != nil {
		return scaffold.Source{}, err
	}
	name, version, hasVersion := strings.Cut(alias, "@")
	source, ok := catalog[name]
	if !ok {
		return source, fmt.Errorf("没有模板 %q，运行 go-start template list 查看可用模板", name)
	}
	if hasVersion {
		if version == "" {
			return source, fmt.Errorf("模板版本不能为空")
		}
		source.Ref = version
	}
	return source, nil
}

func newTemplateCmd() *cobra.Command {
	root := &cobra.Command{Use: "template", Short: "查看可用的内置和 Git 模板"}
	var file string
	var asJSON bool
	list := &cobra.Command{Use: "list", Short: "列出模板来源和版本，不拉取远端代码", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		catalog, err := catalogSources(file)
		if err != nil {
			return err
		}
		var names []string
		for name := range catalog {
			names = append(names, name)
		}
		sort.Strings(names)
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(catalog)
		}
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 3, ' ', 0)
		for _, name := range names {
			s := catalog[name]
			location := s.Repository
			if location == "" {
				location = "内置 · 标准库 HTTP 示例 · 无需 Git 或数据库"
			} else {
				if s.Ref == "" {
					s.Ref = "HEAD"
				}
				location += " @ " + s.Ref
				if s.Path != "" {
					location += " / " + s.Path
				}
			}
			fmt.Fprintf(w, "%s\t%s\n", name, location)
		}
		return w.Flush()
	}}
	list.Flags().StringVar(&file, "catalog", "", "自定义模板列表")
	list.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	root.AddCommand(list)
	return root
}

func newInspectCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "inspect [项目目录]",
		Short: "读取模板来源和当前 Go 模块路径",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 0 {
				dir = args[0]
			}
			p, err := scaffold.Inspect(dir)
			if err != nil {
				return err
			}
			return printProject(cmd, p, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "以 JSON 输出结果")
	return cmd
}

func printProject(cmd *cobra.Command, p *scaffold.Project, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(p)
	}
	content, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	cmd.Printf("Go 模块 %s\n%s", p.Module, content)
	if p.DryRun {
		cmd.Printf("预览 %d 个文件，未创建项目\n", len(p.Files))
		for _, name := range p.Files {
			cmd.Println(name)
		}
	} else if len(p.Files) > 0 {
		cmd.Printf("已生成 %d 个文件\n", len(p.Files))
	}
	return nil
}
