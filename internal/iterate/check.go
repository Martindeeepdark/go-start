package iterate

import (
	"fmt"
	"strings"
)

type Report struct {
	Codes      []BusinessCode `json:"codes"`
	Routes     []Route        `json:"routes"`
	Migrations []Migration    `json:"migrations"`
	Issues     []string       `json:"issues"`
}

func Check(base string) Report {
	report := Report{Issues: []string{}}
	issue := func(err error) {
		if err != nil {
			report.Issues = append(report.Issues, err.Error())
		}
	}
	routes, err := Routes()
	report.Routes = routes
	issue(err)
	if err == nil {
		l, _ := detectLayout()
		plan, e := syncRoutes(routes)
		issue(e)
		if len(plan) > 0 {
			issue(fmt.Errorf("路由表与源码不一致，请运行 go-start route sync"))
		}
		if len(routes) > 0 && l == nil {
			issue(checkMount())
		}
		for _, r := range routes {
			if r.Pending {
				issue(fmt.Errorf("%s 仍为待实现的接口", r.File))
			}
			test := strings.TrimSuffix(r.File, ".go") + "_test.go"
			if l != nil {
				if !l.managed(r) {
					continue
				}
				test = l.testPath(r.File)
			}
			if data, err := read(test); err != nil {
				issue(fmt.Errorf("%s 配套测试缺失: %w", r.File, err))
			} else if l != nil && !r.Pending && strings.Contains(string(data), "TODO(go-start): replace") {
				issue(fmt.Errorf("%s 仍在断言占位响应", test))
			}
		}
	}
	report.Issues = append(report.Issues, checkJobs()...)
	report.Codes, err = BusinessCodes()
	issue(err)
	report.Migrations, err = Migrations()
	issue(err)
	for _, m := range report.Migrations {
		if m.Pending {
			issue(fmt.Errorf("迁移 %s/%06d_%s 缺少 up 或 down 内容", m.Source, m.Version, m.Name))
		}
	}
	if base != "" {
		report.Issues = append(report.Issues, history(base, routes)...)
	}
	return report
}
