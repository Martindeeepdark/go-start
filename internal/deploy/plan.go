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
	"regexp"
	"sort"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"
)

const State = ".go-start-deploy.yaml"
const templates = "templates/service/"

type Spec struct {
	Project      string
	Service      string
	Profile      string
	Environments []string
	Tag          string
	Port         int
	Health       string
	Ingress      bool
}
type profile struct {
	Port   int
	Health string
	Config string
}
type settings struct {
	Registry   string
	Prefix     string
	PullSecret string `yaml:"pullSecret"`
	Domain     string
	Profiles   map[string]profile
}
type Plan struct {
	Spec
	Repo     string
	defaults settings
	config   string
	Files    map[string][]byte
}

var label = regexp.MustCompile("^[a-z][a-z0-9-]{0,61}[a-z0-9]$|^[a-z]$")
var tag = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}$")

func run(ctx context.Context, dir, cmd string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, cmd, args...)
	c.Dir = dir
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w %s", cmd, args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

func Load() (Spec, error) {
	var spec Spec
	data, err := os.ReadFile(State)
	if err != nil {
		return spec, fmt.Errorf("请先执行 deploy init: %w", err)
	}
	err = yaml.Unmarshal(data, &spec)
	return spec, err
}

func New(repo string, s Spec) (*Plan, error) {
	root, err := filepath.Abs(repo)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("找不到部署仓，请用 --repo 指定本地目录: %w", err)
	}
	p := &Plan{Repo: root, Spec: s, Files: map[string][]byte{}}
	data, err := p.read(templates + "defaults.yaml")
	if err != nil {
		return nil, err
	}
	if err = yaml.Unmarshal(data, &p.defaults); err != nil {
		return nil, err
	}
	if !label.MatchString(s.Service) || !label.MatchString(s.Project) || s.Project == "templates" || s.Project == "argocd" || s.Project == "dns" || s.Project == "base-images" || (s.Profile == "mvc" || s.Profile == "ddd") && len(s.Service) > 56 {
		return nil, errors.New("项目或服务名不合法，须为非保留 Kubernetes 名称")
	}
	if !tag.MatchString(s.Tag) || s.Tag == "latest" {
		return nil, errors.New("请指定已构建的镜像标签 --tag，禁止 latest")
	}
	if len(s.Environments) == 0 {
		return nil, errors.New("至少指定一个环境")
	}
	seen := map[string]bool{}
	for _, env := range s.Environments {
		if (env != "dev" && env != "test" && env != "prod") || seen[env] {
			return nil, fmt.Errorf("环境无效或重复: %q", env)
		}
		if s.Ingress && len(env+"-"+s.Service) > 63 {
			return nil, errors.New("Ingress 域名首段超过 63 字符")
		}
		seen[env] = true
	}
	d, ok := p.defaults.Profiles[s.Profile]
	if !ok {
		return nil, fmt.Errorf("部署模板没有 profile %q", s.Profile)
	}
	if s.Ingress && s.Profile == "worker" {
		return nil, errors.New("worker 不提供 Ingress")
	}
	if p.Port == 0 {
		p.Port = d.Port
	}
	if p.Health == "" {
		p.Health = d.Health
	}
	p.config = d.Config
	if p.Port < 1 || p.Port > 65535 || !strings.HasPrefix(p.Health, "/") || strings.ContainsAny(p.Health, " \r\n\t") {
		return nil, errors.New("端口或探针路径无效")
	}
	if p.defaults.Registry == "" || p.defaults.PullSecret == "" || s.Ingress && p.defaults.Domain == "" {
		return nil, errors.New("部署仓默认配置不完整")
	}
	return p, nil
}

func (p *Plan) path(rel string) (string, error) {
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("无效路径 %s", rel)
	}
	path := p.Repo
	for _, part := range strings.Split(filepath.Clean(rel), string(filepath.Separator)) {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("拒绝符号链接 %s", path)
		}
	}
	return path, nil
}

func (p *Plan) read(rel string) ([]byte, error) {
	path, err := p.path(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (p *Plan) apps() string { return p.Project + "/apps/" }

func (p *Plan) overlay(env string) string { return p.apps() + "overlays/" + env + "/" }

func (p *Plan) image(env string) string {
	return p.defaults.Registry + "/" + p.defaults.Prefix + env + "/" + p.Service
}

func (p *Plan) render(name, out, env string) error {
	source, err := p.read(templates + name + ".yaml.tmpl")
	if err != nil {
		return err
	}
	t, err := template.New(name).Option("missingkey=error").Parse(string(source))
	if err != nil {
		return err
	}
	var b bytes.Buffer
	args := struct {
		Spec
		Env, Domain, Config, PullSecret string
	}{p.Spec, env, p.defaults.Domain, p.config, p.defaults.PullSecret}
	if err = t.Execute(&b, args); err != nil {
		return err
	}
	old, err := p.read(out)
	if err == nil && !bytes.Equal(old, b.Bytes()) {
		return fmt.Errorf("%s 已存在且内容不同，未覆盖", out)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	p.Files[out] = b.Bytes()
	return nil
}

// Append to existing YAML nodes to keep unrelated fields, comments and image pins.

func sequence(root *yaml.Node, key string) (*yaml.Node, error) {
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			s := root.Content[i+1]
			if s.Kind != yaml.SequenceNode {
				return nil, fmt.Errorf("%s 必须是列表", key)
			}
			return s, nil
		}
	}
	s := &yaml.Node{Kind: yaml.SequenceNode}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, s)
	return s, nil
}

func (p *Plan) index(dir, env string) error {
	path := dir + "kustomization.yaml"
	raw, err := p.read(path)
	fresh := os.IsNotExist(err)
	if err != nil && !fresh {
		return err
	}
	if fresh {
		raw = []byte("apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\n")
		if env != "" {
			raw = append(raw, []byte("namespace: "+env+"\nresources: [../../base]\n")...)
		}
	}
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	if err = dec.Decode(&doc); err != nil {
		return err
	}
	if dec.Decode(new(yaml.Node)) != io.EOF || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s 必须是单个 Kustomization", path)
	}
	root := doc.Content[0]
	var meta struct {
		Kind, Namespace string
		Resources       []string
	}
	if err = root.Decode(&meta); err != nil {
		return err
	}
	if meta.Kind != "Kustomization" || env != "" && meta.Namespace != env {
		return fmt.Errorf("%s 类型或命名空间不匹配", path)
	}
	changed := fresh
	resources, err := sequence(root, "resources")
	if err != nil {
		return err
	}
	add := func(name string) {
		for _, v := range resources.Content {
			if v.Value == name {
				return
			}
		}
		resources.Content = append(resources.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: name})
		changed = true
	}
	if env == "" {
		add(p.Service + ".yaml")
	} else {
		if p.Ingress {
			add(p.Service + "-ingress.yaml")
		}
		images, err := sequence(root, "images")
		if err != nil {
			return err
		}
		found := false
		for _, item := range images.Content {
			var image struct{ Name string }
			if err = item.Decode(&image); err != nil {
				return err
			}
			if image.Name == p.Service {
				found = true
			}
		}
		if !found {
			var entry yaml.Node
			if err = entry.Encode(map[string]string{"name": p.Service, "newName": p.image(env), "newTag": p.Tag}); err != nil {
				return err
			}
			images.Content = append(images.Content, &entry)
			changed = true
		}
	}
	if changed {
		var b bytes.Buffer
		enc := yaml.NewEncoder(&b)
		enc.SetIndent(2)
		if err = enc.Encode(&doc); err != nil {
			return err
		}
		raw = b.Bytes()
	}
	p.Files[path] = raw
	return nil
}

func (p *Plan) Generate() error {
	// Shared base is applied to every existing environment, even if it wasn't requested.
	folder, err := p.path(p.apps() + "overlays")
	if err != nil {
		return err
	}
	list, err := os.ReadDir(folder)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, item := range list {
		if !item.IsDir() {
			continue
		}
		if !contains(p.Environments, item.Name()) {
			return fmt.Errorf("共享 base 也影响 %s，请显式列出全部已有环境", item.Name())
		}
	}
	base := p.apps() + "base/"
	if err = p.render("workload", base+p.Service+".yaml", ""); err != nil {
		return err
	}
	if err = p.index(base, ""); err != nil {
		return err
	}
	for _, env := range p.Environments {
		dir := p.overlay(env)
		if p.Ingress {
			if err = p.render("ingress", dir+p.Service+"-ingress.yaml", env); err != nil {
				return err
			}
		}
		if err = p.index(dir, env); err != nil {
			return err
		}
	}
	return nil
}

func contains(values []string, s string) bool {
	for _, v := range values {
		if v == s {
			return true
		}
	}
	return false
}

func (p *Plan) Paths() []string {
	var paths []string
	for path := range p.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func (p *Plan) Write(dry bool, out io.Writer) error {
	state, err := yaml.Marshal(p.Spec)
	if err != nil {
		return err
	}
	if info, e := os.Lstat(State); e == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s 不是普通文件", State)
		}
		old, err := os.ReadFile(State)
		if err != nil || !bytes.Equal(old, state) {
			return fmt.Errorf("%s 已存在，拒绝覆盖不同的配置", State)
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	for _, rel := range p.Paths() {
		file, err := p.path(rel)
		if err != nil {
			return err
		}
		before, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if bytes.Equal(before, p.Files[rel]) {
			continue
		}
		fmt.Fprintln(out, rel)
		if dry {
			continue
		}
		if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			return err
		}
		if err = os.WriteFile(file, p.Files[rel], 0644); err != nil {
			return err
		}
	}
	if dry {
		return nil
	}
	return os.WriteFile(State, state, 0644)
}
