package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
		Short: "从 Git 或本地模板创建项目，默认使用 go-template 的 DDD 骨架",
		Example: `  go-start new order-api
  go-start new order-api --repo https://github.com/Martindeeepdark/kratos_template.git --ref main
  go-start new order-api --local ../layouts/ddd --module example.org/order-api
  go-start new order-api --template ddd@v1.2.0 --dry-run --json`,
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
			return printProject(cmd, p, asJSON)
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

func lookupTemplate(file, alias string) (scaffold.Source, error) {
	var source scaffold.Source
	useDefaults := file == ""
	if useDefaults {
		dir, err := os.UserConfigDir()
		if err != nil {
			return source, err
		}
		file = filepath.Join(dir, "go-start", "templates.yaml")
	}
	var catalog map[string]scaffold.Source
	data, err := os.ReadFile(file)
	if err == nil {
		if err := yaml.Unmarshal(data, &catalog); err != nil {
			return source, err
		}
	} else if !useDefaults || !os.IsNotExist(err) {
		return source, err
	}
	name, version, hasVersion := strings.Cut(alias, "@")
	source, found := catalog[name]
	if useDefaults && !found {
		switch name {
		case "ddd":
			source.Repository = "https://github.com/Martindeeepdark/go-template.git"
		case "kratos":
			source.Repository = "https://github.com/Martindeeepdark/kratos_template.git"
		}
	}
	if name == "" || source.Repository == "" {
		return source, fmt.Errorf("模板列表 %s 中缺少 %q 的 repository", file, name)
	}
	source.Name = name
	if hasVersion {
		if version == "" {
			return source, fmt.Errorf("模板版本不能为空")
		}
		source.Ref = version
	}
	return source, nil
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
