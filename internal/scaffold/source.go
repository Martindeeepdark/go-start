package scaffold

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Source describes one template, independent of the application's runtime configuration.
type Source struct {
	Name       string `yaml:"name,omitempty" json:"name,omitempty"`
	Repository string `yaml:"repository,omitempty" json:"repository,omitempty"`
	Ref        string `yaml:"ref,omitempty" json:"ref,omitempty"`
	Path       string `yaml:"path,omitempty" json:"path,omitempty"`
	Commit     string `yaml:"commit,omitempty" json:"commit,omitempty"`
}

// ValidateRepository rejects embedded credentials before a source is listed or fetched.
func ValidateRepository(remote string) error {
	if strings.HasPrefix(remote, "git@") && strings.Contains(remote, ":") {
		remote = "ssh://" + strings.Replace(remote, ":", "/", 1)
	}
	u, err := url.Parse(remote)
	if err != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "ssh") || (u.User != nil && (u.Scheme != "ssh" || u.User.String() != "git")) {
		return fmt.Errorf("请使用不含凭据的 HTTPS 或 Git SSH 仓库地址")
	}
	return nil
}

// Use an isolated bare repository per source. No checkout or template scripts run.
func (s *Source) snapshot(ctx context.Context, offline bool, output string) error {
	if err := ValidateRepository(s.Repository); err != nil {
		return err
	}
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("Git 不可用。安装 Git，或使用 go-start new hello -t minimal 创建离线示例")
	}
	if s.Ref == "" {
		s.Ref = "HEAD"
	}
	if strings.HasPrefix(s.Ref, "-") || strings.ContainsAny(s.Ref, ": *?[]^~\\\t\r\n") {
		return fmt.Errorf("无效的 Git 引用 %q", s.Ref)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "go-start", "git", fmt.Sprintf("%x", sha256.Sum256([]byte(s.Repository+"\x00"+s.Ref))))
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "--git-dir=."}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, e := cmd.Output()
		if e != nil {
			return "", fmt.Errorf("git %s: %w %s", args[0], e, strings.TrimSpace(stderr.String()))
		}
		return strings.TrimSpace(string(out)), nil
	}
	const cached = "refs/go-start/template"
	if !offline {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		if _, err := git("init", "--bare", "--quiet"); err != nil {
			return err
		}
		if _, err := git("fetch", "--quiet", "--no-tags", "--depth=1", "--no-recurse-submodules", "--", s.Repository, "+"+s.Ref+":"+cached); err != nil {
			return err
		}
	}
	commit, err := git("rev-parse", "--verify", cached+"^{commit}")
	if err != nil {
		return fmt.Errorf("找不到模板缓存，请先联网获取 %q: %w", s.Ref, err)
	}
	s.Commit = commit
	// Archive the resolved commit to avoid racing with another fetch of the same branch.
	_, err = git("archive", "--format=zip", "--output="+output, commit)
	return err
}

func subdir(tree fs.FS, path string) (fs.FS, error) {
	if path == "" || path == "." {
		return tree, nil
	}
	if !fs.ValidPath(path) || strings.Contains(path, "\\") {
		return nil, fmt.Errorf("模板子目录无效 %q", path)
	}
	for _, part := range strings.Split(path, "/") {
		// A local symlink must not redirect a selected subdirectory outside the template.
		entries, err := fs.ReadDir(tree, ".")
		if err != nil {
			return nil, err
		}
		found := false
		for _, e := range entries {
			if e.Name() == part && e.IsDir() && !strings.EqualFold(part, ".git") {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("找不到模板子目录 %q", path)
		}
		tree, err = fs.Sub(tree, part)
		if err != nil {
			return nil, err
		}
	}
	return tree, nil
}
