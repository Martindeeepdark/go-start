package iterate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"strconv"
	"strings"
)

// The committed routing index is the public method/path snapshot. Comparing
// this instead of file names allows moving or renaming an implementation.
func history(base string, routes []Route) []string {
	rev, err := exec.Command("git", "rev-parse", "--verify", "--end-of-options", base+"^{commit}").Output()
	if err != nil {
		return []string{fmt.Sprintf("找不到 Git 基线 %q: %v", base, err)}
	}
	commit := strings.TrimSpace(string(rev))
	out, err := exec.Command("git", "diff", "--no-ext-diff", "--no-renames", "--diff-filter=MDT", "--name-only", commit, "--", "migrations/*/*.sql").Output()
	if err != nil {
		return []string{err.Error()}
	}
	var issues []string
	for _, path := range strings.Fields(string(out)) {
		issues = append(issues, "禁止改写或删除历史迁移 "+path)
	}
	if l, e := detectLayout(); e == nil && l != nil {
		return append(issues, l.history(commit, routes)...)
	}
	files, err := exec.Command("git", "ls-tree", "--name-only", commit, "--", indexPath).Output()
	if err != nil {
		return append(issues, err.Error())
	}
	if len(files) == 0 {
		return issues
	}
	b, err := exec.Command("git", "show", commit+":./"+indexPath).Output()
	if err != nil {
		return append(issues, err.Error())
	}
	f, err := parser.ParseFile(token.NewFileSet(), indexPath, b, 0)
	if err != nil {
		return append(issues, err.Error())
	}
	// 健康探查路由由脚手架维护，始终视为在用。
	active := map[string]bool{healthPattern: true}
	for _, r := range routes {
		active[r.pattern()] = true
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HandleFunc" {
			return true
		}
		literal, ok := call.Args[0].(*ast.BasicLit)
		if !ok {
			return true
		}
		pattern, err := strconv.Unquote(literal.Value)
		if err == nil && !active[pattern] {
			issues = append(issues, "基线路由已移除或改名 "+pattern)
		}
		return false
	})
	return issues
}

func (l layout) history(commit string, routes []Route) []string {
	files, err := exec.Command("git", "ls-tree", "-z", "--name-only", commit, "--", l.dir+"/").Output()
	if err != nil {
		return []string{err.Error()}
	}
	active := map[string]bool{}
	for _, r := range routes {
		active[r.pattern()] = true
	}
	var issues []string
	for _, path := range strings.Split(string(files), "\x00") {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || path == l.index() {
			continue
		}
		src, err := exec.Command("git", "show", commit+":./"+path).Output()
		if err != nil {
			return append(issues, err.Error())
		}
		old, err := l.declared(path, src)
		if err != nil {
			return append(issues, err.Error())
		}
		for _, r := range old {
			if !active[r.pattern()] {
				issues = append(issues, "基线路由已移除或改名 "+r.pattern())
			}
		}
	}
	return issues
}
