package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Martindeeepdark/go-start/internal/deploy"
	"github.com/spf13/cobra"
)

func newDeployCmd() *cobra.Command {
	var spec deploy.Spec
	var repo string
	var dry, remote bool
	root := &cobra.Command{Use: "deploy", Short: "在独立的 GitOps 仓库生成、检查和提交部署清单"}
	dir := os.Getenv("GO_START_DEPLOY_DIR")
	if dir == "" {
		dir = "../deploy"
	}
	root.PersistentFlags().StringVar(&repo, "repo", dir, "部署仓本地路径")
	initCmd := &cobra.Command{Use: "init", Short: "先渲染检查，再写入清单与 .go-start-deploy.yaml", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if spec.Tag == "" {
			data, err := exec.CommandContext(cmd.Context(), "git", "rev-parse", "--verify", "HEAD").Output()
			if err != nil {
				return fmt.Errorf("无法读取业务仓 HEAD，请通过 --tag 指定已构建镜像")
			}
			spec.Tag = "sha-" + strings.TrimSpace(string(data))
		}
		p, err := deploy.New(repo, spec)
		if err != nil {
			return err
		}
		if err = p.Generate(); err != nil {
			return err
		}
		if err = p.Preview(cmd.Context(), cmd.OutOrStdout()); err != nil {
			return err
		}
		return p.Write(dry, cmd.OutOrStdout())
	}}
	f := initCmd.Flags()
	f.StringVar(&spec.Project, "project", "", "部署仓顶层项目名")
	f.StringVar(&spec.Service, "service", "", "服务及镜像名称")
	f.StringVar(&spec.Profile, "profile", "ddd", "部署模板，如 ddd、mvc、api、worker、web")
	f.StringSliceVar(&spec.Environments, "env", []string{"dev"}, "环境列表，逗号分隔")
	f.IntVar(&spec.Port, "port", 0, "容器端口，默认跟随模板")
	f.StringVar(&spec.Health, "health", "", "健康检查路径")
	f.StringVar(&spec.Tag, "tag", "", "初始镜像标签，默认 sha-<业务仓 HEAD>")
	f.BoolVar(&spec.Ingress, "ingress", false, "生成独立的环境域名")
	f.BoolVar(&dry, "dry-run", false, "只渲染验证")
	doctor := &cobra.Command{Use: "doctor", Short: "检查部署配置和渲染结果", Args: cobra.NoArgs}
	doctor.Flags().BoolVar(&remote, "remote", false, "同时通过 gh 与 docker 检查业务仓密钥名称与目标镜像")
	pr := &cobra.Command{Use: "pr", Short: "在临时克隆中重建变更并创建部署 PR", Args: cobra.NoArgs}
	pr.Flags().BoolVar(&dry, "dry-run", false, "仅本地检查并列出文件")
	run := func(cmd *cobra.Command, _ []string) error {
		s, err := deploy.Load()
		if err != nil {
			return err
		}
		plan, err := deploy.New(repo, s)
		if err != nil {
			return err
		}
		if cmd == doctor {
			return plan.Doctor(cmd.Context(), cmd.OutOrStdout(), remote)
		}
		return plan.PR(cmd.Context(), cmd.OutOrStdout(), dry)
	}
	doctor.RunE = run
	pr.RunE = run
	root.AddCommand(initCmd, doctor, pr)
	return root
}
