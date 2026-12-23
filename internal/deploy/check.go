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

	"gopkg.in/yaml.v3"
)

func build(ctx context.Context, dir string) (string, error) {
	if _, err := exec.LookPath("kustomize"); err == nil {
		return run(ctx, dir, "kustomize", "build", ".")
	}
	return run(ctx, dir, "kubectl", "kustomize", ".")
}

// Validate a copy before writing. Never execute plugins or follow symlinks.
func (p *Plan) Preview(ctx context.Context, out io.Writer) error {
	tmp, err := os.MkdirTemp("", "go-start-deploy-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src, err := p.path(p.apps())
	if err != nil {
		return err
	}
	dst := filepath.Join(tmp, p.apps())
	if _, err = os.Stat(src); err == nil {
		if err = filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("拒绝部署目录内的符号链接 %s", path)
			}
			return nil
		}); err != nil {
			return err
		}
		if err = os.CopyFS(dst, os.DirFS(src)); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for rel, data := range p.Files {
		name := filepath.Join(tmp, rel)
		if err = os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		if err = os.WriteFile(name, data, 0644); err != nil {
			return err
		}
	}
	preview := *p
	preview.Repo = tmp
	return preview.check(ctx, out, false)
}

type resource struct {
	Kind     string
	Metadata struct{ Name, Namespace string }
	Spec     struct {
		Rules    []struct{ Host string }
		Ports    []struct{ Port int }
		Template struct {
			Spec struct {
				Containers []struct {
					Name, Image string
					Ports       []struct {
						Port int `yaml:"containerPort"`
					}
					Liveness struct {
						HTTP struct{ Path string } `yaml:"httpGet"`
					} `yaml:"livenessProbe"`
					Readiness struct {
						HTTP struct{ Path string } `yaml:"httpGet"`
					} `yaml:"readinessProbe"`
				}
			}
		}
	}
}

func (p *Plan) check(ctx context.Context, out io.Writer, remote bool) error {
	seen := map[string]string{}
	for _, env := range p.Environments {
		dir, err := p.path(p.overlay(env))
		if err != nil {
			return err
		}
		raw, err := build(ctx, dir)
		if err != nil {
			return fmt.Errorf("渲染 %s 失败: %w", env, err)
		}
		dec := yaml.NewDecoder(strings.NewReader(raw))
		image := ""
		ingressOK := !p.Ingress
		serviceOK := p.Profile == "worker"
		for {
			var obj resource
			err = dec.Decode(&obj)
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if obj.Kind == "Service" && obj.Metadata.Name == p.Service && obj.Metadata.Namespace == env {
				for _, port := range obj.Spec.Ports {
					if port.Port == p.Port {
						serviceOK = true
					}
				}
			}
			if obj.Kind == "Ingress" {
				for _, rule := range obj.Spec.Rules {
					if rule.Host == "" {
						if env != "dev" {
							return fmt.Errorf("%s 存在未限定域名的 Ingress", env)
						}
						continue
					}
					if prior := seen[rule.Host]; prior != "" && prior != env {
						return fmt.Errorf("%s 与 %s 域名冲突: %s", prior, env, rule.Host)
					}
					if env != "dev" && strings.HasPrefix(rule.Host, "dev-") {
						return fmt.Errorf("%s 继承了 dev 域名 %s", env, rule.Host)
					}
					seen[rule.Host] = env
					if obj.Metadata.Name == p.Service && rule.Host == env+"-"+p.Service+"."+p.defaults.Domain {
						ingressOK = true
					}
				}
			}
			if obj.Kind != "Deployment" {
				continue
			}
			for _, c := range obj.Spec.Template.Spec.Containers {
				if !strings.Contains(c.Image, "/") && !strings.Contains(c.Image, ":") {
					return fmt.Errorf("%s 仍有未替换的占位镜像 %s", env, c.Image)
				}
				if obj.Metadata.Name != p.Service || c.Name != p.Service {
					continue
				}
				if obj.Metadata.Namespace != env {
					return fmt.Errorf("命名空间不匹配: %s", env)
				}
				portOK := false
				for _, port := range c.Ports {
					if port.Port == p.Port {
						portOK = true
					}
				}
				if !portOK || c.Readiness.HTTP.Path != p.Health || c.Liveness.HTTP.Path != p.Health {
					return fmt.Errorf("%s 端口或探针不匹配", env)
				}
				image = c.Image
			}
		}
		if !serviceOK {
			return fmt.Errorf("%s 缺少匹配的 Service 或端口", env)
		}
		if !ingressOK {
			return fmt.Errorf("%s Ingress 未匹配预期域名", env)
		}
		pin := strings.TrimPrefix(image, p.image(env)+":")
		if pin == image || !tag.MatchString(pin) || pin == "latest" {
			return fmt.Errorf("%s 镜像缺失或不匹配: %s", env, image)
		}
		if remote {
			if _, err = run(ctx, ".", "docker", "manifest", "inspect", image); err != nil {
				return fmt.Errorf("镜像不可访问 %s: %w", image, err)
			}
		}
		fmt.Fprintf(out, "%s OK  %s  :%d%s\n", env, image, p.Port, p.Health)
	}
	return nil
}

func (p *Plan) Doctor(ctx context.Context, out io.Writer, remote bool) error {
	if err := p.check(ctx, out, remote); err != nil {
		return err
	}
	file := "Dockerfile"
	if _, err := os.Stat(file); os.IsNotExist(err) {
		file = "build/Dockerfile"
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("请从业务仓根目录运行，找不到 Dockerfile: %w", err)
	}
	if !bytes.Contains(data, []byte("FROM ")) {
		return errors.New("Dockerfile 缺少 FROM")
	}
	if p.Profile == "ddd" || p.Profile == "mvc" {
		if !bytes.Contains(data, []byte("ARG GO_IMAGE")) || !bytes.Contains(data, []byte("ARG RUNTIME_IMAGE")) {
			return errors.New("缺少基础镜像构建参数")
		}
	}
	fmt.Fprintf(out, "Actions Variables: IMAGE_REGISTRY=%s IMAGE_NAMESPACE_PREFIX=%s DEPLOY_PROJECT=%s IMAGE_NAME=%s\n", p.defaults.Registry, p.defaults.Prefix, p.Project, p.Service)
	fmt.Fprintf(out, "需准备镜像拉取 Secret %s", p.defaults.PullSecret)
	if p.config != "" {
		fmt.Fprintf(out, " 和 %s-config (config.yaml → %s)", p.Service, p.config)
	}
	fmt.Fprintln(out)
	if !remote {
		fmt.Fprintln(out, "离线检查完成，未查询 GitHub、镜像仓或集群")
		return nil
	}
	if _, err = run(ctx, ".", "gh", "repo", "view", "--json", "nameWithOwner"); err != nil {
		return err
	}
	names, err := run(ctx, ".", "gh", "secret", "list", "--json", "name", "--jq", ".[].name")
	if err != nil {
		return err
	}
	for _, name := range []string{"ACR_USERNAME", "ACR_PASSWORD", "DEPLOY_TOKEN"} {
		if !contains(strings.Fields(names), name) {
			return fmt.Errorf("缺少 GitHub Secret %s", name)
		}
	}
	return nil
}
