package iterate

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/token"
	"io/fs"
	"regexp"
	"strings"
	"text/template"

	"github.com/Martindeeepdark/go-start/pkg/httpx"
)

//go:embed stubs/*.tmpl
var stubs embed.FS

func exported(name string) string {
	parts := strings.Split(name, "_")
	for i, part := range parts {
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, "")
}

var wildcard = regexp.MustCompile(`\{[^}]+\}`)

// Teams can version their own handler, action and test stubs in a template
// repository. Existing projects keep their own copy after go-start new.
func renderStub(name string, r Route) ([]byte, error) {
	example := wildcard.ReplaceAllString(strings.TrimSuffix(r.Path, "{$}"), "42")
	mod, err := modulePath()
	if err != nil {
		return nil, err
	}
	return renderProjectStub(name, struct {
		Route
		Pattern, Example, Module string
	}{r, r.pattern(), example, mod})
}

func renderProjectStub(name string, data any) ([]byte, error) {
	file := "stubs/" + name + ".go.tmpl"
	b, err := read(".go-start/" + file)
	if errors.Is(err, fs.ErrNotExist) {
		b, err = stubs.ReadFile(file)
	}
	if err != nil {
		return nil, err
	}
	t, err := template.New(file).Option("missingkey=error").Parse(string(b))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = t.Execute(&out, data)
	return out.Bytes(), err
}

func Action(name, method, path string) (Plan, error) {
	group, slug, _ := strings.Cut(name, "/")
	if !nameRE.MatchString(group) || token.IsKeyword(group) || group == "response" || !nameRE.MatchString(slug) || slug == "handler" || strings.HasSuffix(slug, "_test") {
		return nil, fmt.Errorf("接口名应为 orders/show 或 orders/cancel_order，使用小写蛇形命名")
	}
	if layout, err := detectLayout(); err != nil {
		return nil, err
	} else if layout != nil {
		return layout.action(group, slug, strings.ToUpper(method), path)
	}
	prefix := apiDir + "/" + group + "/"
	// Suffix avoids GOOS/GOARCH file names like linux.go.
	file := prefix + slug + "_endpoint.go"
	test := prefix + slug + "_endpoint_test.go"
	r := Route{Group: group, Action: exported(slug), Method: strings.ToUpper(method), Path: path, File: file}
	routes, err := Routes()
	if err != nil {
		return nil, err
	}
	for _, old := range routes {
		if old.Group == group && old.Action == r.Action {
			if old.File == file && old.pattern() == r.pattern() {
				if _, err = read(test); err != nil {
					return nil, err
				}
				return Sync()
			}
			return nil, fmt.Errorf("%s 已定义 %s，修改原方法的路由注释后执行 go-start route sync", old.File, r.Action)
		}
	}
	body, err := registry(append(routes, r))
	if err != nil {
		return nil, err
	}
	p, err := Response()
	if err != nil {
		return nil, err
	}
	for _, target := range []struct{ stub, path string }{
		{"handler", prefix + "handler.go"}, {"action", file}, {"action_test", test},
	} {
		if target.stub == "handler" {
			if _, e := read(target.path); e == nil {
				continue
			} else if !errors.Is(e, fs.ErrNotExist) {
				return nil, e
			}
		}
		b, e := renderStub(target.stub, r)
		if e != nil {
			return nil, e
		}
		if e = p.create(target.path, b); e != nil {
			return nil, e
		}
		if target.stub == "action" {
			found, e := scanFile(file, group, p[len(p)-1].content)
			if e != nil {
				return nil, e
			}
			if len(found) != 1 || found[0].Action != r.Action || found[0].pattern() != r.pattern() {
				return nil, fmt.Errorf("action 模板没有生成指定的路由和方法")
			}
		}
	}
	if err = p.index(body); err != nil {
		return nil, err
	}
	return p, nil
}

// Response also lets existing modules adopt the boundary without adding a route.
func Response() (Plan, error) {
	if _, err := modulePath(); err != nil {
		return nil, err
	}
	const file = apiDir + "/response/core.go"
	p := Plan{}
	if _, err := read(file); err == nil {
		return p, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := p.create(file, []byte(httpx.Core)); err != nil {
		return nil, err
	}
	return p, nil
}
