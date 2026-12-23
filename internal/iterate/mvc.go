package iterate

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The bundled users module already has a singular Go name. Do not guess
// English plurals for new modules.
func mvcType(group string) string {
	if group == "users" {
		return "User"
	}
	return exported(group)
}

func serviceAction(file string) string {
	return "internal/service/" + filepath.Base(file)
}

func planned(p Plan, path string) ([]byte, error) {
	for _, c := range p {
		if c.Path == path {
			return c.content, nil
		}
	}
	return read(path)
}

func mvcAction(p Plan, mod string, r Route) (Plan, string, error) {
	typ := mvcType(r.Group)
	method := strings.TrimPrefix(r.Action, exported(r.Group))
	if method == "" || method[0] < 'A' || method[0] > 'Z' {
		return nil, "", fmt.Errorf("无效的动作方法名 %s", method)
	}
	if r.Group == "user" {
		return nil, "", fmt.Errorf("已有 users 模块，请使用 users/动作")
	}
	// Validate method names independently of paths. A custom path must not
	// hide a collision with a handwritten controller or service method.
	for _, layer := range []string{"controller", "service"} {
		dir := "internal/" + layer
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, "", err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			path := dir + "/" + entry.Name()
			b, err := read(path)
			if err != nil {
				return nil, "", err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, b, parser.SkipObjectResolution)
			if err != nil {
				return nil, "", err
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || fn.Name.Name != method {
					continue
				}
				recv := fn.Recv.List[0].Type
				if ptr, ok := recv.(*ast.StarExpr); ok {
					recv = ptr.X
				}
				if fmt.Sprint(recv) == typ+exported(layer) {
					return nil, "", fmt.Errorf("%s 已定义 %s，拒绝重复生成", path, method)
				}
			}
		}
	}
	svc := "ctrl.service"
	failure := "response.Fail"
	if r.Group == "users" {
		failure = "writeUserError"
		// Older official layouts injected the aggregate service.
		src, e := read("internal/controller/user.go")
		if e != nil && !errors.Is(e, fs.ErrNotExist) {
			return nil, "", e
		}
		if bytes.Contains(src, []byte("*service.Service")) {
			svc += ".User"
		}
	} else {
		// The module constructor belongs to the application. Subsequent actions
		// only reference it, preserving handwritten dependency injection.
		ctor := "internal/controller/" + r.Group + "_controller.go"
		base := "internal/service/" + r.Group + "_service.go"
		if _, e := planned(p, ctor); errors.Is(e, fs.ErrNotExist) {
			if err := p.create(base, []byte(fmt.Sprintf(`package service
type %[1]sService struct{}
func New%[1]sService()*%[1]sService{return &%[1]sService{}}
`, typ))); err != nil {
				return nil, "", err
			}
			if err := p.create(ctor, []byte(fmt.Sprintf(`package controller
import %[2]q
type %[1]sController struct{service *service.%[1]sService}
func New%[1]sController(s *service.%[1]sService)*%[1]sController{return &%[1]sController{service:s}}
func new%[1]sController()*%[1]sController{return New%[1]sController(service.New%[1]sService())}
`, typ, mod+"/internal/service"))); err != nil {
				return nil, "", err
			}
		} else if e != nil {
			return nil, "", e
		}
	}
	dto := "internal/dto/" + strings.TrimSuffix(filepath.Base(r.File), "_action.go") + ".go"
	if err := p.create(dto, []byte(fmt.Sprintf(`package dto
type %[1]sRequest struct{}
type %[1]sResponse struct{}
`, r.Action))); err != nil {
		return nil, "", err
	}
	const pendingFile = "internal/service/action_pending.go"
	if _, e := planned(p, pendingFile); errors.Is(e, fs.ErrNotExist) {
		if err := p.create(pendingFile, []byte(`package service
 // pendingAction implements the public status error contract of the MVC layout.
 type pendingAction struct{}
 func(pendingAction) Error()string{return "action pending"}
 func(pendingAction) Code()int32{return 20003}
 func(pendingAction) Msg()string{return "接口尚未实现"}
 func(pendingAction) IsAffectStability()bool{return false}
 `)); err != nil {
			return nil, "", err
		}
	} else if e != nil {
		return nil, "", e
	}
	if err := p.create(serviceAction(r.File), []byte(fmt.Sprintf(`package service
 import(
 "context"
 "%[1]s/internal/dto"
 )
 func(s *%[2]sService) %[3]s(ctx context.Context,req *dto.%[4]sRequest)(*dto.%[4]sResponse,error){
 // TODO(go-start): implement the use case and return the public response.
 return nil,pendingAction{}
 }
`, mod, typ, method, r.Action))); err != nil {
		return nil, "", err
	}
	handler := fmt.Sprintf(`package controller
 import(
 "github.com/gin-gonic/gin"
 "%[1]s/internal/dto"
 "%[1]s/pkg/httpx/response"
 )
 // go-start:route %[2]s POST %[3]s
 func(ctrl *%[4]sController) %[5]s(ctx *gin.Context){
 var req dto.%[6]sRequest
 if err:=ctx.ShouldBindJSON(&req);err!=nil{response.BadRequest(ctx,"参数错误");return}
 resp,err:=%[7]s.%[5]s(ctx.Request.Context(),&req)
 if err!=nil{%[8]s(ctx,err);return}
 response.Success(ctx,resp)
 }
`, mod, r.Group, r.Path, typ, method, r.Action, svc, failure)
	return p, handler, nil
}

// Route groups carry middleware. Passing the actual Gin group preserves it.
// Do not reconstruct groups from path strings or accept ambiguous scopes.
type mvcGroup struct {
	name, path string
	block      *ast.BlockStmt
	mounted    bool
}

func groupCall(call *ast.CallExpr) (*ast.SelectorExpr, []ast.Expr, bool) {
	for {
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return nil, nil, false
		}
		if sel.Sel.Name == "Group" {
			return sel, call.Args, true
		}
		if sel.Sel.Name != "Use" {
			return nil, nil, false
		}
		call, ok = sel.X.(*ast.CallExpr)
		if !ok {
			return nil, nil, false
		}
	}
}

func mvcGroups(src []byte) ([]*mvcGroup, []byte, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "controller.go", src, 0)
	if err != nil {
		return nil, nil, err
	}
	var root *ast.BlockStmt
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "RegisterRoutes" || fn.Body == nil || fn.Recv == nil || len(fn.Recv.List[0].Names) != 1 || fn.Recv.List[0].Names[0].Name != "c" || fn.Type.Params.NumFields() != 1 || len(fn.Type.Params.List[0].Names) != 1 || fn.Type.Params.List[0].Names[0].Name != "r" {
			continue
		}
		root = fn.Body
	}
	if root == nil {
		return nil, nil, fmt.Errorf("无法识别 RegisterRoutes(c, r) 装配入口")
	}
	groups := []*mvcGroup{{"r", "/", root, false}}
	names := map[string]*mvcGroup{"r": groups[0]}
	paths := map[string]bool{"/": true}
	var walk func(*ast.BlockStmt) error
	walk = func(block *ast.BlockStmt) error {
		for _, stmt := range block.List {
			switch st := stmt.(type) {
			case *ast.BlockStmt:
				if err := walk(st); err != nil {
					return err
				}
				continue
			case *ast.AssignStmt:
				if len(st.Lhs) == 1 && len(st.Rhs) == 1 {
					if call, ok := st.Rhs[0].(*ast.CallExpr); ok {
						if sel, args, ok := groupCall(call); ok && len(args) > 0 {
							parent := names[fmt.Sprint(sel.X)]
							id, idOK := st.Lhs[0].(*ast.Ident)
							suffix, static := literal(args[0])
							if parent == nil || !idOK || !static || st.Tok != token.DEFINE || names[id.Name] != nil || id.Name == "_" || strings.ContainsAny(suffix, "{}:*%") {
								return fmt.Errorf("无法安全识别 Gin 分组")
							}
							prefix := strings.TrimSuffix(parent.path, "/") + "/" + strings.TrimPrefix(suffix, "/")
							if paths[prefix] || strings.HasSuffix(prefix, "/") || strings.Contains(prefix, "//") || strings.Contains(prefix, "/..") || strings.Contains(prefix, "/.") {
								return fmt.Errorf("Gin 分组 %s 的权限边界不明确，请显式拆分路由", prefix)
							}
							g := &mvcGroup{id.Name, prefix, block, false}
							names[id.Name] = g
							paths[prefix] = true
							groups = append(groups, g)
							continue
						}
					}
				}
			case *ast.ExprStmt:
				if call, ok := st.X.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						if sel.Sel.Name == "registerActions" && fmt.Sprint(sel.X) == "c" && len(call.Args) == 1 {
							g := names[fmt.Sprint(call.Args[0])]
							if g == nil || g.mounted || block != g.block {
								return fmt.Errorf("生成路由挂载重复或作用域不匹配")
							}
							g.mounted = true
							continue
						}
						if g := names[fmt.Sprint(sel.X)]; sel.Sel.Name == "Use" && g != nil && g.mounted {
							return fmt.Errorf("请在 %s 的 registerActions 之前添加中间件", g.name)
						}
					}
				}
			}
			unsupported := false
			ast.Inspect(stmt, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && (s.Sel.Name == "Group" || s.Sel.Name == "registerActions") {
					unsupported = true
				}
				return !unsupported
			})
			if unsupported {
				return fmt.Errorf("无法安全推断动态 Gin 分组，请显式注册")
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, nil, err
	}
	type edit struct {
		offset int
		name   string
	}
	var edits []edit
	for _, g := range groups {
		if !g.mounted {
			edits = append(edits, edit{fs.Position(g.block.Rbrace).Offset, g.name})
		}
	}
	if len(edits) == 0 {
		return groups, nil, nil
	}
	slices.SortStableFunc(edits, func(a, b edit) int { return b.offset - a.offset })
	next := string(src)
	for _, e := range edits {
		off := e.offset
		indent := next[strings.LastIndex(next[:off], "\n")+1 : off]
		if strings.TrimSpace(indent) != "" {
			indent = ""
			next = next[:off] + "\n" + next[off:]
			off++
		}
		next = next[:off] + "\tc.registerActions(" + e.name + ")\n" + indent + next[off:]
	}
	if _, e := parser.ParseFile(token.NewFileSet(), "controller.go", next, 0); e != nil {
		return nil, nil, e
	}
	return groups, []byte(next), nil
}

func (l layout) syncMVC(plan Plan, actions []Route) (Plan, error) {
	entry, err := read(l.entry)
	if err != nil {
		return nil, err
	}
	groups, next, err := mvcGroups(entry)
	if err != nil {
		return nil, err
	}
	byGroup := map[string][]Route{}
	for _, r := range actions {
		best := groups[0]
		for _, g := range groups[1:] {
			if (r.Path == g.path || strings.HasPrefix(r.Path, g.path+"/")) && len(g.path) > len(best.path) {
				best = g
			}
		}
		var known, matches bool
		for _, g := range groups[1:] {
			if strings.HasSuffix(g.path, "/"+r.Group) {
				known = true
				if best.path == g.path || strings.HasPrefix(best.path, g.path+"/") {
					matches = true
				}
			}
		}
		if known && !matches {
			return nil, fmt.Errorf("%s 不能脱离已有 %s 路由组", r.Path, r.Group)
		}
		byGroup[best.path] = append(byGroup[best.path], r)
	}
	var buf strings.Builder
	buf.WriteString(`package controller
import "github.com/gin-gonic/gin"
type actionRouter interface{
 gin.IRoutes
 BasePath()string
}
func(c *Controller)registerActions(r actionRouter){
 switch r.BasePath(){
`)
	for _, g := range groups {
		rs := byGroup[g.path]
		if len(rs) == 0 {
			continue
		}
		fmt.Fprintf(&buf, "case %q:\n", g.path)
		created := map[string]bool{}
		for _, r := range rs {
			src, err := planned(plan, r.File)
			if err != nil {
				return nil, err
			}
			typ := mvcType(r.Group)
			target := "c." + r.Action
			typed, err := typedReceiver(src, typ)
			if err != nil {
				return nil, err
			}
			if typed {
				method := strings.TrimPrefix(r.Action, exported(r.Group))
				if r.Group == "users" {
					target = "c.User." + method
				} else {
					if !created[typ] {
						fmt.Fprintf(&buf, "ctrl%s:=new%sController()\n", typ, typ)
						created[typ] = true
					}
					target = "ctrl" + typ + "." + method
				}
			}
			relative := strings.TrimPrefix(r.Path, strings.TrimSuffix(g.path, "/"))
			fmt.Fprintf(&buf, "r.POST(%q,%s)\n", relative, target)
		}
	}
	buf.WriteString("}\n}\n")
	body, err := format.Source([]byte(buf.String()))
	if err != nil {
		return nil, err
	}
	if err := plan.generatedFile(l.index(), body); err != nil {
		return nil, err
	}
	if next != nil {
		plan = append(plan, Change{Path: l.entry, Action: "update", before: entry, content: next})
	}
	return plan, nil
}

func typedReceiver(src []byte, typ string) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "action.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Doc == nil {
			continue
		}
		for _, c := range fn.Doc.List {
			if strings.HasPrefix(c.Text, directive) {
				ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
				return ok && fmt.Sprint(ptr.X) == typ+"Controller", nil
			}
		}
	}
	return false, fmt.Errorf("缺少 MVC 路由注释")
}
