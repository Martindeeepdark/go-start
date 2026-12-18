package iterate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

// This checks for a wiring site, not reachability at runtime. Projects should
// still exercise their real server in an integration test.
func checkMount() error {
	mod, err := modulePath()
	if err != nil {
		return err
	}
	found := false
	err = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor" || d.Name() == "testdata" || d.Name() == "node_modules" || filepath.ToSlash(path) == apiDir) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			value, _ := strconv.Unquote(imp.Path.Value)
			if value != mod+"/"+apiDir {
				continue
			}
			alias := "httpapi"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			src, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(src, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == "New" && fmt.Sprint(sel.X) == alias {
					found = true
				}
				return !found
			})
			if found {
				return filepath.SkipAll
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("未发现业务代码调用 httpapi.New，请将生成的 ServeMux 接入服务入口")
	}
	return nil
}
