package iterate

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/version"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	apiDir    = "internal/httpapi"
	indexPath = apiDir + "/routes_gen.go"
	directive = "// go-start:route"
	pending   = "// TODO(go-start): implement"
)

var nameRE = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

type Route struct {
	Group   string `json:"group"`
	Action  string `json:"action"`
	Method  string `json:"method"`
	Path    string `json:"path"`
	File    string `json:"file"`
	Pending bool   `json:"pending"`

	mvcHandler string // Resolved controller method, for offline contract export.
}

func (r Route) pattern() string { return r.Method + " " + r.Path }

// healthPattern 是脚手架自带的健康探查路由，随路由表一起生成，供容器探针调用。
// 它属于框架能力，不受「业务路由只允许 POST」的约束。
const healthPattern = "GET /health"

// healthRegistration 是写进路由表的健康探查注册语句。
const healthRegistration = `mux.HandleFunc("GET /health", health)` + "\n"

// healthHandler 是写进路由表的健康探查处理函数。
const healthHandler = `
// health 是脚手架自带的健康探查接口，供容器探针调用。
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte("{\"status\":\"ok\"}"))
}
`

// 业务路由只允许 POST。两条路由是否重叠、通配符改名后是否等价，
// 仍交给 ServeMux 自己判定。
func validate(routes []Route) (err error) {
	mux := http.NewServeMux()
	var file string
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%s 路由冲突或格式错误: %v", file, v)
		}
	}()
	mux.HandleFunc(healthPattern, func(http.ResponseWriter, *http.Request) {})
	for _, r := range routes {
		file = r.File
		if !strings.HasPrefix(r.Path, "/") || strings.ContainsAny(r.Path, " \t\r\n?#") {
			return fmt.Errorf("%s: 无效路由 %q", file, r.pattern())
		}
		if r.Method != http.MethodPost {
			return fmt.Errorf("%s: 业务路由只允许 POST，收到 %q", file, r.pattern())
		}
		mux.HandleFunc(r.pattern(), func(http.ResponseWriter, *http.Request) {})
	}
	return nil
}

func scanFile(path, group string, b []byte) ([]Route, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, b, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var routes []Route
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Doc == nil {
			continue
		}
		for _, comment := range fn.Doc.List {
			if !strings.HasPrefix(comment.Text, directive) {
				continue
			}
			parts := strings.Fields(comment.Text)
			if len(parts) != 4 || parts[1] != "go-start:route" || fn.Recv == nil || !fn.Name.IsExported() || f.Name.Name != group || !nameRE.MatchString(group) {
				return nil, fmt.Errorf("%s: 路由须标注在 %s 包的公开 Handler 方法上，格式为 %s POST /path", path, group, directive)
			}
			ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok || fmt.Sprint(ptr.X) != "Handler" || fn.Type.Params.NumFields() != 2 || fn.Type.Results.NumFields() != 0 {
				return nil, fmt.Errorf("%s: 需要 func (*Handler) %s(http.ResponseWriter, *http.Request)", path, fn.Name)
			}
			routes = append(routes, Route{Group: group, Action: fn.Name.Name, Method: parts[2], Path: parts[3], File: path, Pending: bytes.Contains(b, []byte(pending)) || bytes.Contains(b, []byte("http.StatusNotImplemented")) || bytes.Contains(b, []byte("response.CodeNotImplemented"))})
		}
	}
	if len(routes) != bytes.Count(b, []byte(directive)) {
		return nil, fmt.Errorf("%s: 有未绑定到方法的路由声明", path)
	}
	return routes, nil
}

func Routes() ([]Route, error) {
	if _, err := modulePath(); err != nil {
		return nil, err
	}
	if layout, err := detectLayout(); err != nil {
		return nil, err
	} else if layout != nil {
		return layout.routes()
	}
	routes := []Route{}
	err := filepath.WalkDir(apiDir, func(path string, d fs.DirEntry, err error) error {
		if path == apiDir && errors.Is(err, os.ErrNotExist) {
			return filepath.SkipDir
		}
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("不支持链接 %s", path)
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || path == indexPath {
			return nil
		}
		b, err := read(filepath.ToSlash(path))
		if err != nil {
			return err
		}
		if !bytes.Contains(b, []byte(directive)) {
			if strings.HasSuffix(path, "_endpoint.go") {
				return fmt.Errorf("%s 缺少路由声明 %s", path, directive)
			}
			return nil
		}
		if filepath.Dir(filepath.Dir(path)) != apiDir {
			return fmt.Errorf("%s: 路由文件须位于 %s/<领域>/", path, apiDir)
		}
		found, err := scanFile(path, filepath.Base(filepath.Dir(path)), b)
		routes = append(routes, found...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return routes, validate(routes)
}

// Compile a deterministic, ordinary Go constructor. Adding a domain changes
// its signature, so missing dependencies fail at build time.
func registry(routes []Route) ([]byte, error) {
	mod, err := modulePath()
	if err != nil {
		return nil, err
	}
	data, err := read("go.mod")
	if err != nil {
		return nil, err
	}
	file, err := modfile.ParseLax("go.mod", data, nil)
	if err != nil {
		return nil, err
	}
	if file.Go == nil || version.Compare("go"+file.Go.Version, "go1.22") < 0 {
		return nil, fmt.Errorf("HTTP 路由使用 ServeMux 的方法和路径参数，go.mod 需要声明 go 1.22 或更高版本")
	}
	return renderRegistry(mod, routes)
}

// InitialIndex uses the same signed registry as route sync, before the module exists on disk.
func InitialIndex(mod string, routes []Route) ([]byte, error) {
	body, err := renderRegistry(mod, routes)
	if err != nil {
		return nil, err
	}
	return signed(body), nil
}

func renderRegistry(mod string, routes []Route) ([]byte, error) {
	if err := validate(routes); err != nil {
		return nil, err
	}
	slices.SortFunc(routes, func(a, b Route) int {
		if a.Group != b.Group {
			return strings.Compare(a.Group, b.Group)
		}
		return strings.Compare(a.pattern(), b.pattern())
	})
	var b bytes.Buffer
	b.WriteString("package httpapi\n\nimport (\n\"net/http\"\n\n")
	var params []string
	aliases := map[string]string{}
	used := map[string]bool{}
	for _, r := range routes {
		if _, ok := aliases[r.Group]; ok {
			continue
		}
		alias := "api" + exported(r.Group)
		if used[alias] {
			return nil, fmt.Errorf("领域名 %s 对应的 Go 标识符有冲突", r.Group)
		}
		used[alias] = true
		aliases[r.Group] = alias
		fmt.Fprintf(&b, "%s %q\n", alias, mod+"/"+apiDir+"/"+r.Group)
		params = append(params, "h"+exported(r.Group)+" *"+alias+".Handler")
	}
	fmt.Fprintf(&b, ")\n\nfunc New(%s) *http.ServeMux {\nmux:=http.NewServeMux()\n", strings.Join(params, ", "))
	b.WriteString(healthRegistration)
	for _, r := range routes {
		fmt.Fprintf(&b, "mux.HandleFunc(%q, h%s.%s)\n", r.pattern(), exported(r.Group), r.Action)
	}
	fmt.Fprintln(&b, "return mux\n}")
	b.WriteString(healthHandler)
	return format.Source(b.Bytes())
}

func Sync() (Plan, error) {
	routes, err := Routes()
	if err != nil {
		return nil, err
	}
	return syncRoutes(routes)
}

func syncRoutes(routes []Route) (Plan, error) {
	if l, err := detectLayout(); err != nil {
		return nil, err
	} else if l != nil {
		return l.sync(Plan{}, routes)
	}
	if len(routes) == 0 {
		if _, e := read(indexPath); errors.Is(e, fs.ErrNotExist) {
			return Plan{}, nil
		}
	}
	body, err := registry(routes)
	if err != nil {
		return nil, err
	}
	plan := Plan{}
	err = plan.index(body)
	return plan, err
}
