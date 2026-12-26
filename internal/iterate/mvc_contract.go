package iterate

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"strings"
)

// MVCContract describes the native template's JSON boundary. An empty
// Response denotes an explicit response.Success(ctx, nil).
type MVCContract struct {
	Request, Response string
}

// MVCContracts returns contracts by POST path and the local DTO declarations.
// Only follow known controller methods. Never import or run the target module.
func MVCContracts(routes []Route) (map[string]MVCContract, map[string]ast.Expr, error) {
	handlers := map[string][]string{}
	for _, r := range routes {
		if r.mvcHandler != "" {
			handlers[r.mvcHandler] = append(handlers[r.mvcHandler], r.Path)
		}
	}
	if len(handlers) == 0 {
		return nil, nil, nil
	}
	mod, err := modulePath()
	if err != nil {
		return nil, nil, err
	}
	controllers, err := mvcMethods(mod, "controller")
	if err != nil {
		return nil, nil, err
	}
	services, err := mvcMethods(mod, "service")
	if err != nil {
		return nil, nil, err
	}
	contracts := map[string]MVCContract{}
	for method, paths := range handlers {
		fn := controllers[method]
		if fn == nil {
			continue
		}
		controller, _, _ := strings.Cut(method, ".")
		service := strings.TrimSuffix(controller, "Controller") + "Service"
		c, ok := controllerContract(fn, service, services)
		if !ok {
			continue
		}
		for _, path := range paths {
			contracts[path] = c
		}
	}
	if len(contracts) == 0 {
		return nil, nil, nil
	}
	dtos := map[string]ast.Expr{}
	err = scanMVCFiles("dto", func(f *ast.File) error {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, s := range g.Specs {
				spec := s.(*ast.TypeSpec)
				name := spec.Name.Name
				if name == "_" {
					continue
				}
				if dtos[name] != nil {
					return fmt.Errorf("internal/dto 中重复定义 %s", name)
				}
				dtos[name] = spec.Type
			}
		}
		return nil
	})
	return contracts, dtos, err
}

func scanMVCFiles(pkg string, visit func(*ast.File) error) error {
	dir := "internal/" + pkg
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := dir + "/" + name
		b, err := read(path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, b, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if f.Name.Name == pkg {
			if err := visit(f); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
	}
	return nil
}

func mvcMethods(mod, pkg string) (map[string]*ast.FuncDecl, error) {
	methods := map[string]*ast.FuncDecl{}
	err := scanMVCFiles(pkg, func(f *ast.File) error {
		if !importsAs(f, mod+"/internal/dto", "dto") || (pkg == "controller" && !importsAs(f, mod+"/pkg/httpx/response", "response")) {
			return nil
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil {
				continue
			}
			ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			key := types.ExprString(ptr.X) + "." + fn.Name.Name
			if methods[key] != nil {
				return fmt.Errorf("无法确定 %s 的唯一定义", key)
			}
			methods[key] = fn
		}
		return nil
	})
	return methods, err
}

func importsAs(f *ast.File, path, alias string) bool {
	for _, i := range f.Imports {
		if p, ok := literal(i.Path); ok && p == path && (i.Name == nil || i.Name.Name == alias) {
			return true
		}
	}
	return false
}

func dtoName(expr ast.Expr) string {
	if p, ok := expr.(*ast.StarExpr); ok {
		expr = p.X
	}
	if s, ok := expr.(*ast.SelectorExpr); ok && types.ExprString(s.X) == "dto" {
		return s.Sel.Name
	}
	return ""
}

// Follow the two local values in ShouldBindJSON(&req) and response.Success(c,
// resp). Fall back to a route-only entry for shadowed or transformed results.
func controllerContract(fn *ast.FuncDecl, service string, methods map[string]*ast.FuncDecl) (MVCContract, bool) {
	if len(fn.Recv.List[0].Names) != 1 || fn.Type.Params.NumFields() != 1 || len(fn.Type.Params.List[0].Names) != 1 {
		return MVCContract{}, false
	}
	ctx := fn.Type.Params.List[0].Names[0].Name
	receiver := fn.Recv.List[0].Names[0].Name + ".service"
	vars := map[string]string{}
	results := map[string]string{}
	writes := map[string]int{}
	var request, response string
	for node := range ast.Preorder(fn.Body) {
		switch x := node.(type) {
		case *ast.FuncLit:
			return MVCContract{}, false
		case *ast.ValueSpec:
			for _, id := range x.Names {
				writes[id.Name]++
				vars[id.Name] = dtoName(x.Type)
			}
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				writes[types.ExprString(lhs)]++
			}
			if len(x.Lhs) != 2 || len(x.Rhs) != 1 {
				continue
			}
			call, ok := x.Rhs[0].(*ast.CallExpr)
			if !ok {
				continue
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || types.ExprString(sel.X) != receiver {
				continue
			}
			method := methods[service+"."+sel.Sel.Name]
			if method == nil {
				continue
			}
			out := method.Type.Results
			if out.NumFields() == 2 && len(out.List) == 2 && types.ExprString(out.List[1].Type) == "error" {
				results[types.ExprString(x.Lhs[0])] = dtoName(out.List[0].Type)
			}
		case *ast.CallExpr:
			switch types.ExprString(x.Fun) {
			case ctx + ".ShouldBindJSON":
				if request != "" || len(x.Args) != 1 {
					return MVCContract{}, false
				}
				addr, ok := x.Args[0].(*ast.UnaryExpr)
				if !ok || addr.Op != token.AND {
					return MVCContract{}, false
				}
				request = types.ExprString(addr.X)
			case "response.Success":
				if response != "" || len(x.Args) != 2 || types.ExprString(x.Args[0]) != ctx {
					return MVCContract{}, false
				}
				response = types.ExprString(x.Args[1])
			}
		}
	}
	c := MVCContract{Request: vars[request], Response: results[response]}
	valid := writes[request] == 1 && c.Request != "" && (response == "nil" || (writes[response] == 1 && c.Response != ""))
	return c, valid
}
