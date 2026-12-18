package iterate

import (
	"bytes"
	"fmt"
	"go/token"
	"io/fs"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"
)

// Recipes travel with the project. A job, repository or command can follow
// the team's own conventions without importing the framework in go-start.
func Recipe(kind, name string) (Plan, error) {
	group, slug, _ := strings.Cut(name, "/")
	if !nameRE.MatchString(kind) || !nameRE.MatchString(group) || token.IsKeyword(group) || !nameRE.MatchString(slug) {
		return nil, fmt.Errorf("请使用小写蛇形命名，例如 make recipe job orders/expire_order")
	}
	mod, err := modulePath()
	if err != nil {
		return nil, err
	}
	b, err := read(".go-start/recipes/" + kind + ".yaml")
	if err != nil {
		return nil, err
	}
	var spec struct {
		Files []struct {
			Path string `yaml:"path"`
			Body string `yaml:"body"`
		} `yaml:"files"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if err = decoder.Decode(&spec); err != nil {
		return nil, err
	}
	if len(spec.Files) == 0 {
		return nil, fmt.Errorf("%s 缺少 files", kind)
	}
	data := struct{ Module, Group, Name, Type string }{mod, group, slug, exported(slug)}
	render := func(src string) (string, error) {
		tpl, e := template.New(kind).Option("missingkey=error").Parse(src)
		if e != nil {
			return "", e
		}
		var out strings.Builder
		e = tpl.Execute(&out, data)
		return out.String(), e
	}
	p := Plan{}
	seen := map[string]bool{}
	for _, f := range spec.Files {
		path, err := render(f.Path)
		if err != nil {
			return nil, err
		}
		if !fs.ValidPath(path) || strings.HasPrefix(path, ".") || strings.Contains(path, "/.") || !strings.HasSuffix(path, ".go") || path == indexPath || seen[path] {
			return nil, fmt.Errorf("重复或非法的 Go 文件路径 %q", path)
		}
		seen[path] = true
		body, err := render(f.Body)
		if err != nil {
			return nil, err
		}
		if err = p.create(path, []byte(body)); err != nil {
			return nil, err
		}
	}
	return p, nil
}
