package deploy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// PR reproduces the plan from the remote base instead of staging a shared checkout.
func (p *Plan) PR(ctx context.Context, out io.Writer, dry bool) error {
	if err := p.Doctor(ctx, out, false); err != nil {
		return err
	}
	if err := p.Generate(); err != nil {
		return err
	}
	if dry {
		fmt.Fprintln(out, "仅预览，未联网或提交:", strings.Join(p.Paths(), ", "))
		return nil
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return err
	}
	if _, err := run(ctx, p.Repo, "gh", "auth", "status", "--active"); err != nil {
		return errors.New("请先登录 GitHub CLI")
	}
	remote, err := run(ctx, p.Repo, "git", "remote", "get-url", "origin")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(remote, "git@github.com:") && !strings.HasPrefix(remote, "https://github.com/") {
		return errors.New("部署仓 origin 需要 GitHub SSH 或 HTTPS 地址")
	}
	tmp, err := os.MkdirTemp("", "go-start-pr-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if _, err = run(ctx, tmp, "git", "clone", "--depth=1", "--branch=main", "--", remote, "."); err != nil {
		return err
	}
	clean, err := New(tmp, p.Spec)
	if err != nil {
		return err
	}
	if err = clean.Generate(); err != nil {
		return err
	}
	for _, rel := range clean.Paths() {
		local, err := p.read(rel)
		if err != nil || !bytes.Equal(local, clean.Files[rel]) {
			return fmt.Errorf("%s 与远端重建结果不同，请同步部署仓并重新预览", rel)
		}
		dest, err := clean.path(rel)
		if err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		if err = os.WriteFile(dest, local, 0644); err != nil {
			return err
		}
	}
	if err = clean.check(ctx, out, false); err != nil {
		return err
	}
	branch := "feat/deploy-" + p.Service + "-" + time.Now().UTC().Format("20060102-150405")
	title := "feat(deploy): " + p.Project + " 接入 " + p.Service
	git := func(args ...string) error { _, e := run(ctx, tmp, "git", args...); return e }
	if err = git("switch", "-c", branch); err != nil {
		return err
	}
	if err = git(append([]string{"add", "--"}, clean.Paths()...)...); err != nil {
		return err
	}
	diff, err := run(ctx, tmp, "git", "diff", "--cached", "--name-only")
	if err != nil {
		return err
	}
	if diff == "" {
		fmt.Fprintln(out, "远端已有相同配置")
		return nil
	}
	if err = git("diff", "--cached", "--check"); err != nil {
		return err
	}
	if err = git("commit", "-m", title); err != nil {
		return err
	}
	if err = git("push", "origin", "HEAD:refs/heads/"+branch); err != nil {
		return err
	}
	fmt.Fprintln(out, "已推送分支", branch)
	body := fmt.Sprintf("## 迭代背景\n%s 服务接入 GitOps\n\n## 迭代目标\n部署到 %s\n\n## 改动范围\n%s\n\n## 测试报告\nKustomize 渲染与入口校验通过。请确认目标环境凭证和镜像可用。", p.Service, strings.Join(p.Environments, ", "), diff)
	link, err := run(ctx, filepath.Clean(tmp), "gh", "pr", "create", "--base", "main", "--head", branch, "--title", title, "--body", body)
	if err == nil {
		fmt.Fprintln(out, link)
	}
	return err
}
