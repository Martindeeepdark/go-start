package iterate

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Recognize the two public layouts by their actual wiring, never by a
// repository URL or a module name. Other modules keep the ServeMux adapter.
type layout struct {
	mvc               bool
	dir, entry, tests string
}

var ginLayout = layout{true, "internal/controller", "internal/controller/controller.go", "cmd/server"}
var dddLayout = layout{false, "internal/server/handler", "cmd/userservice/command.go", "cmd/userservice"}

func detectLayout() (*layout, error) {
	for _, l := range []layout{ginLayout, dddLayout} {
		b, err := read(l.entry)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if l.mvc {
			if !bytes.Contains(b, []byte("RegisterRoutes(")) || !bytes.Contains(b, []byte("*gin.Engine")) {
				continue
			}
			main, e := read("cmd/server/main.go")
			if e != nil || !bytes.Contains(main, []byte("func newRouter(")) || !bytes.Contains(main, []byte(".RegisterRoutes(")) {
				continue
			}
		} else if !bytes.Contains(b, []byte("func newServer(")) || !bytes.Contains(b, []byte("handler.NewUserHandler(")) {
			continue
		}
		if _, err := read(indexPath); err == nil {
			return nil, fmt.Errorf("检测到已有 %s，请先将旧的增量接口迁入原生路由，避免同时维护两套路由表", indexPath)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return &l, nil
	}
	for _, l := range []layout{ginLayout, dddLayout} {
		if _, e := read(l.index()); e == nil {
			return nil, fmt.Errorf("找不到 %s 对应的服务入口，拒绝另建路由表", l.index())
		}
	}
	return nil, nil
}

func (l layout) index() string        { return l.dir + "/actions_gen.go" }
func (l layout) managed(r Route) bool { return strings.HasSuffix(r.File, "_action.go") }
func (l layout) testPath(file string) string {
	return l.tests + "/" + strings.TrimSuffix(filepath.Base(file), ".go") + "_test.go"
}

func literal(e ast.Expr) (string, bool) {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(b.Value)
	return s, err == nil
}

// Follow literal Gin group prefixes in lexical scope. Never evaluate code
// from the module just to list its routes or check for collisions.
func (l layout) declared(file string, b []byte) ([]Route, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, b, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var routes []Route
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Recv == nil {
			continue
		}
		if strings.HasSuffix(file, "_action.go") && bytes.Contains(b, []byte(directive)) {
			if fn.Doc == nil {
				continue
			}
			for _, c := range fn.Doc.List {
				if !strings.HasPrefix(c.Text, directive) {
					continue
				}
				parts := strings.Fields(c.Text)
				if len(parts) != 5 || parts[1] != "go-start:route" || !nameRE.MatchString(parts[2]) || !fn.Name.IsExported() {
					return nil, fmt.Errorf("%s 路由注释格式错误", file)
				}
				ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
				want := "Actions"
				if l.mvc {
					want = "Controller"
					if ok && fmt.Sprint(ptr.X) == mvcType(parts[2])+"Controller" {
						want = fmt.Sprint(ptr.X)
					}
				}
				if !ok || fmt.Sprint(ptr.X) != want || fn.Type.Results.NumFields() != 0 {
					return nil, fmt.Errorf("%s 需要 *%s 的方法", file, want)
				}
				action := fn.Name.Name
				r := Route{Group: parts[2], Action: action, Method: parts[3], Path: parts[4], File: file,
					Pending: bytes.Contains(b, []byte(pending)) || bytes.Contains(b, []byte("http.StatusNotImplemented"))}
				if l.mvc && want != "Controller" {
					r.Action = exported(parts[2]) + action
					r.mvcHandler = want + "." + action
				}
				routes = append(routes, r)
			}
			continue
		}
		if (l.mvc && fn.Name.Name != "RegisterRoutes") || (!l.mvc && fn.Name.Name != "Register") {
			continue
		}
		if len(fn.Type.Params.List) != 1 || len(fn.Type.Params.List[0].Names) != 1 {
			continue
		}
		root := fn.Type.Params.List[0].Names[0].Name
		prefixes := map[string]string{root: ""}
		var scanErr error
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if scanErr != nil {
				return false
			}
			if a, ok := n.(*ast.AssignStmt); ok && len(a.Rhs) == 1 && len(a.Lhs) == 1 {
				if call, ok := a.Rhs[0].(*ast.CallExpr); ok && len(call.Args) > 0 {
					if sel, args, ok := groupCall(call); ok && len(args) > 0 {
						prefix, known := prefixes[fmt.Sprint(sel.X)]
						v, ok := literal(args[0])
						key := fmt.Sprint(a.Lhs[0])
						_, dup := prefixes[key]
						if !known || !ok || dup {
							scanErr = fmt.Errorf("%s 含动态或重复的路由分组，无法安全推断", file)
							return false
						}
						prefixes[key] = strings.TrimSuffix(prefix, "/") + "/" + strings.TrimPrefix(v, "/")
					}
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			prefix, known := prefixes[fmt.Sprint(sel.X)]
			method := sel.Sel.Name
			if l.mvc && known {
				switch method {
				case "GET", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS", "Any", "Handle":
					v, ok := literal(call.Args[0])
					if method != "GET" || !ok || prefix != "" || v != "/health" {
						scanErr = fmt.Errorf("%s 业务路由只允许 POST", file)
					}
					return false
				}
			}
			if !known || !(l.mvc && method == "POST" || !l.mvc && method == "HandleFunc") {
				return true
			}
			v, ok := literal(call.Args[0])
			if !ok {
				scanErr = fmt.Errorf("%s 含动态路由，无法验证冲突", file)
				return false
			}
			path := strings.TrimSuffix(prefix, "/") + "/" + strings.TrimPrefix(v, "/")
			if !l.mvc {
				var present bool
				method, path, present = strings.Cut(v, " ")
				if !present || method != "POST" {
					scanErr = fmt.Errorf("%s 仅支持明确的 POST 业务路由", file)
					return false
				}
			}
			action := "handler"
			if name, ok := call.Args[len(call.Args)-1].(*ast.SelectorExpr); ok {
				action = name.Sel.Name
			}
			group := strings.Trim(prefix, "/")
			if group == "" {
				group = strings.Trim(path, "/")
			}
			if idx := strings.LastIndex(group, "/"); idx >= 0 {
				group = group[idx+1:]
			}
			r := Route{Group: group, Action: action, Method: method, Path: path, File: file}
			// The stock MVC layout registers c.User.<method>. A different
			// handler at the same URL must not inherit the user DTOs.
			if l.mvc && len(fn.Recv.List[0].Names) == 1 {
				target := fn.Recv.List[0].Names[0].Name + ".User." + action
				if types.ExprString(call.Args[len(call.Args)-1]) == target {
					r.mvcHandler = "UserController." + action
				}
			}
			routes = append(routes, r)
			return false
		})
		if scanErr != nil {
			return nil, scanErr
		}
	}
	if strings.HasSuffix(file, "_action.go") && (bytes.Contains(b, []byte(directive)) || bytes.Contains(b, []byte(pending))) && len(routes) != 1 {
		return nil, fmt.Errorf("%s 需要一条 go-start:route 声明", file)
	}
	return routes, nil
}

func (l layout) routes() ([]Route, error) {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return nil, err
	}
	routes := []Route{}
	for _, e := range entries {
		path := l.dir + "/" + e.Name()
		if e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || path == l.index() {
			continue
		}
		b, err := read(path)
		if err != nil {
			return nil, err
		}
		list, err := l.declared(path, b)
		if err != nil {
			return nil, err
		}
		for i := range list {
			if l.mvc && l.managed(list[i]) && !list[i].Pending {
				typed, err := typedReceiver(b, mvcType(list[i].Group))
				if err != nil {
					return nil, err
				}
				if !typed {
					continue
				}
				if _, err := read(dtoAction(path)); err != nil {
					return nil, fmt.Errorf("缺少接口 DTO: %w", err)
				}
				svc, err := read(serviceAction(path))
				if err != nil {
					return nil, fmt.Errorf("缺少业务方法文件: %w", err)
				}
				list[i].Pending = bytes.Contains(svc, []byte(pending)) || bytes.Contains(svc, []byte("pendingAction{"))
			}
		}
		routes = append(routes, list...)
	}
	return routes, l.validate(routes)
}

func (l layout) validate(routes []Route) error {
	seen := map[string]bool{}
	for _, r := range routes {
		if r.Path == "/health" || strings.ContainsAny(r.Path, "{}:*%") || path.Clean(r.Path) != r.Path || strings.HasSuffix(r.Path, "/") {
			return fmt.Errorf("%s 原生模板仅支持无通配符的静态业务路径，/health 已保留", r.Path)
		}
		if l.managed(r) {
			if seen[r.Action] {
				return fmt.Errorf("动作 %s 重名", r.Action)
			}
			seen[r.Action] = true
		}
	}
	return validate(routes)
}

func (l layout) sync(plan Plan, routes []Route) (Plan, error) {
	if err := l.validate(routes); err != nil {
		return nil, err
	}
	var actions []Route
	for _, r := range routes {
		if l.managed(r) {
			actions = append(actions, r)
		}
	}
	slices.SortFunc(actions, func(a, b Route) int { return strings.Compare(a.Path, b.Path) })
	_, err := read(l.index())
	fresh := errors.Is(err, fs.ErrNotExist)
	if err != nil && !fresh {
		return nil, err
	}
	if fresh && len(actions) == 0 {
		return plan, nil
	}
	if l.mvc {
		return l.syncMVC(plan, actions)
	}
	var buf strings.Builder
	buf.WriteString("package handler\nimport \"net/http\"\nfunc (h *Actions) Register(mux *http.ServeMux){\n")
	for _, r := range actions {
		fmt.Fprintf(&buf, "mux.HandleFunc(%q,h.%s)\n", r.pattern(), r.Action)
	}
	buf.WriteString("}\n")
	body, err := format.Source([]byte(buf.String()))
	if err != nil {
		return nil, err
	}
	if err := plan.generatedFile(l.index(), body); err != nil {
		return nil, err
	}
	entry, err := read(l.entry)
	if err != nil {
		return nil, err
	}
	next, err := l.mount(entry)
	if err != nil {
		return nil, err
	}
	if next != nil {
		if !fresh {
			return nil, fmt.Errorf("%s 缺少生成路由的挂载，请恢复入口调用", l.entry)
		}
		plan = append(plan, Change{Path: l.entry, Action: "update", before: entry, content: next})
	}
	return plan, nil
}

// Insert one registration in the known composition root. Subsequent updates
// are confined to the signed registry. Reject unfamiliar composition roots.
func (l layout) mount(src []byte) ([]byte, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, l.entry, src, 0)
	if err != nil {
		return nil, err
	}
	wanted := "newServer"
	call := "srv.Register(&handler.Actions{Users: appSvc})"

	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != wanted || fn.Body == nil {
			continue
		}

		if len(fn.Body.List) == 0 {
			continue
		}
		last, ok := fn.Body.List[len(fn.Body.List)-1].(*ast.ReturnStmt)
		if !ok || len(last.Results) != 1 || fmt.Sprint(last.Results[0]) != "srv" || !bytes.Contains(src, []byte("appSvc :=")) {
			continue
		}
		pos := last.Pos()
		for _, stmt := range fn.Body.List {
			expr, ok := stmt.(*ast.ExprStmt)
			if !ok {
				continue
			}
			invoke, ok := expr.X.(*ast.CallExpr)
			if !ok || len(invoke.Args) != 1 {
				continue
			}
			sel, ok := invoke.Fun.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			if fmt.Sprint(sel.X) == "srv" && sel.Sel.Name == "Register" {
				arg := invoke.Args[0]
				if bytes.Contains(src[fs.Position(arg.Pos()).Offset:fs.Position(arg.End()).Offset], []byte("&handler.Actions{")) {
					return nil, nil
				}
			}
		}
		offset := fs.Position(pos).Offset
		insert := call + "\n\t"
		next := []byte(string(src[:offset]) + insert + string(src[offset:]))
		if _, err := parser.ParseFile(token.NewFileSet(), l.entry, next, 0); err != nil {
			return nil, err
		}
		return next, nil
	}
	return nil, fmt.Errorf("%s 的装配入口已自定义，无法安全挂载", l.entry)
}

func (l layout) action(group, slug, method, path string) (Plan, error) {
	mod, err := modulePath()
	if err != nil {
		return nil, err
	}
	routes, err := l.routes()
	if err != nil {
		return nil, err
	}
	name := exported(group) + exported(slug)
	file := l.dir + "/" + group + "_" + slug + "_action.go"
	r := Route{Group: group, Action: name, Method: method, Path: path, File: file, Pending: true}
	test := l.testPath(file)
	for _, old := range routes {
		if old.File == file && old.Action == name && old.pattern() == r.pattern() {
			if _, err := read(test); err != nil {
				return nil, err
			}
			return l.sync(Plan{}, routes)
		}
	}
	routes = append(routes, r)
	if err := l.validate(routes); err != nil {
		return nil, err
	}
	plan, err := l.actionFiles(mod, r, test, nil)
	if err != nil {
		return nil, err
	}
	return l.sync(plan, routes)
}

// Resource plans all HTTP entry points together. One collision rejects the whole set.
func Resource(group, prefix string) (Plan, error) {
	if !nameRE.MatchString(group) || token.IsKeyword(group) {
		return nil, fmt.Errorf("资源名使用小写蛇形命名")
	}
	l, err := detectLayout()
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, fmt.Errorf("make resource 需要原生 MVC 或 DDD 模板，其他项目请使用 make action")
	}
	if prefix == "" {
		prefix = "/" + group
		if l.mvc {
			prefix = "/api/v1" + prefix
		}
	}
	mod, err := modulePath()
	if err != nil {
		return nil, err
	}
	routes, err := l.routes()
	if err != nil {
		return nil, err
	}
	plan := Plan{}
	for _, slug := range []string{"create", "detail", "list", "update", "delete"} {
		file := l.dir + "/" + group + "_" + slug + "_action.go"
		r := Route{Group: group, Action: exported(group) + exported(slug), Method: "POST", Path: prefix + "/" + slug, File: file, Pending: true}
		routes = append(routes, r)
		if err = l.validate(routes); err != nil {
			return nil, err
		}
		plan, err = l.actionFiles(mod, r, l.testPath(file), plan)
		if err != nil {
			return nil, err
		}
	}
	return l.sync(plan, routes)
}

func (l layout) actionFiles(mod string, r Route, test string, plan Plan) (Plan, error) {
	group, path, name, file := r.Group, r.Path, r.Action, r.File
	var src, setup string
	if l.mvc {
		var err error
		plan, src, err = mvcAction(plan, mod, r)
		if err != nil {
			return nil, err
		}
		setup = fmt.Sprintf("package main\nimport %q\nfunc Test%sRoute(t *testing.T){\n app:=newRouter(repository.NewMemory())\n", mod+"/internal/repository", name)
	} else {
		if _, e := read(l.dir + "/actions.go"); errors.Is(e, fs.ErrNotExist) && len(plan) == 0 {
			b := fmt.Sprintf("package handler\nimport application %q\ntype Actions struct{ Users *application.AppService }\n", mod+"/internal/application/user")
			if e := plan.create(l.dir+"/actions.go", []byte(b)); e != nil {
				return nil, e
			}
		} else if e != nil && !errors.Is(e, fs.ErrNotExist) {
			return nil, e
		}
		src = fmt.Sprintf(`package handler
 import "net/http"
 // go-start:route %s POST %s
 func (h *Actions) %s(w http.ResponseWriter,r *http.Request){
 // TODO(go-start): implement
 w.Header().Set("Content-Type","application/json")
 w.WriteHeader(http.StatusNotImplemented)
 _,_ = w.Write([]byte("{\"code\":20003,\"message\":\"not implemented\",\"data\":null}"))
 }
 `, group, path, name)
		setup = fmt.Sprintf("package userservice\nimport %q\nfunc Test%sRoute(t *testing.T){\n app:=newServer(\"127.0.0.1:0\",infrastructure.NewMemoryUserRepository())\n", mod+"/infrastructure", name)
	}
	if err := plan.create(file, []byte(src)); err != nil {
		return nil, err
	}
	setup = strings.Replace(setup, "\nimport ", "\nimport (\"net/http\";\"net/http/httptest\";\"strings\";\"testing\")\nimport ", 1)
	setup += fmt.Sprintf(`w:=httptest.NewRecorder()
 req:=httptest.NewRequest("POST",%q,strings.NewReader("{}"))
 req.Header.Set("Content-Type","application/json")
 app.ServeHTTP(w,req)
 // TODO(go-start): replace with the expected business response.
 if w.Code!=http.StatusNotImplemented{t.Fatalf("expected registered placeholder, got %%d %%s",w.Code,w.Body)}
 }
 `, path)
	if err := plan.create(test, []byte(setup)); err != nil {
		return nil, err
	}
	return plan, nil
}
