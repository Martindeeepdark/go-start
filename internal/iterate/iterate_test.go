package iterate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func project(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	write(t, "go.mod", "module example.org/shop\n\ngo 1.24.0\n")
}

func write(t *testing.T, path, b string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b), 0644); err != nil {
		t.Fatal(err)
	}
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func apply(t *testing.T) func(Plan, error) {
	t.Helper()
	return func(p Plan, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err = p.apply(); err != nil {
			t.Fatal(err)
		}
	}
}

func command(t *testing.T, program string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), program, args...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", program, args, err, out)
	}
}

func TestTwoIterations(t *testing.T) {
	project(t)
	apply(t)(Action("orders/show", "POST", "/orders/{id}"))
	if issues := Check("").Issues; len(issues) != 2 {
		t.Fatalf("expected unwired and unfinished: %v", issues)
	}
	const dir = "internal/httpapi/orders/"
	write(t, dir+"handler.go", `package orders
type Handler struct { State map[string]string }
`)
	implement := func(name, logic, fixture, expected string) {
		fn := dir + name + "_endpoint.go"
		b := content(t, fn)
		write(t, fn, b[:strings.Index(b, pending)]+logic+"\n}\n")
		tf := dir + name + "_endpoint_test.go"
		b = strings.ReplaceAll(content(t, tf), "&Handler{}", fixture)
		b = strings.ReplaceAll(b, "http.StatusNotImplemented", expected)
		b = strings.ReplaceAll(b, "response.CodeNotImplemented", "response.CodeSuccess")
		write(t, tf, b)
	}
	fixture := `&Handler{State:map[string]string{"42":"paid"}}`
	implement("show", `response.Write(w,r,h.State[r.PathValue("id")],nil)`, fixture, "http.StatusOK")
	write(t, "app.go", `package shop
import (
 "net/http"
 api "example.org/shop/internal/httpapi"
 "example.org/shop/internal/httpapi/response"
 "example.org/shop/internal/httpapi/orders"
)
func Router() http.Handler {return response.Routes(api.New(&orders.Handler{State:map[string]string{"42":"paid"}}))}
`)
	if issues := Check("").Issues; len(issues) != 0 {
		t.Fatal(issues)
	}
	before := map[string]string{}
	for _, f := range []string{"app.go", dir + "handler.go", dir + "show_endpoint.go", dir + "show_endpoint_test.go"} {
		before[f] = content(t, f)
	}
	apply(t)(Action("orders/cancel", "POST", "/orders/{id}/cancel"))
	implement("cancel", `h.State[r.PathValue("id")]="cancelled"; response.Write(w,r,nil,nil)`, fixture, "http.StatusOK")
	for f, expect := range before {
		if content(t, f) != expect {
			t.Errorf("overwritten: %s", f)
		}
	}
	if p, err := Action("orders/show", "POST", "/orders/{id}"); err != nil || len(p) != 0 {
		t.Fatal(p, err)
	}
	write(t, "app_test.go", `package shop
import ("net/http/httptest";"testing";"encoding/json";"example.org/shop/internal/httpapi/response")
func TestHTTP(t *testing.T) {
 router:=Router()
 for _,tc:=range []struct{method,path string;code int;body string}{
  {"POST","/orders/42",200,"paid"},
  {"POST","/orders/42/cancel",200,""},
  {"POST","/orders/42",200,"cancelled"},
  {"GET","/orders/42",405,""},
  {"GET","/orders/42/cancel",405,""},
 }{
  w:=httptest.NewRecorder()
  router.ServeHTTP(w,httptest.NewRequest(tc.method,tc.path,nil))
  if w.Code!=tc.code{t.Fatalf("%v: %d",tc,w.Code)}
  var body response.Response
  if json.Unmarshal(w.Body.Bytes(),&body)!=nil || body.TraceID==""{t.Fatal(w.Body)}
  if tc.code==405{
   if body.Code!=10008{t.Fatal(body)}
  }else if body.Code!=0 || (tc.body!="" && body.Data!=tc.body){t.Fatal(body)}
 }
 // 健康探查由脚手架的路由表自带，响应体是固定 JSON。
 w:=httptest.NewRecorder()
 router.ServeHTTP(w,httptest.NewRequest("GET","/health",nil))
 if w.Code!=200 || w.Body.String()!="{\"status\":\"ok\"}"{t.Fatalf("health: %d %s",w.Code,w.Body)}
}
`)
	command(t, "go", "test", "-count=1", "./...")
	if issues := Check("").Issues; len(issues) != 0 {
		t.Fatal(issues)
	}
	// Only changing the declaration must make CI fail until sync.
	path := dir + "show_endpoint.go"
	write(t, path, strings.Replace(content(t, path), "/orders/", "/v2/orders/", 1))
	if issues := Check("").Issues; len(issues) != 1 || !strings.Contains(issues[0], "sync") {
		t.Fatal(issues)
	}
	apply(t)(Sync())
	if issues := Check("").Issues; len(issues) != 0 {
		t.Fatal(issues)
	}
	if err := os.Remove(dir + "show_endpoint_test.go"); err != nil {
		t.Fatal(err)
	}
	if issues := Check("").Issues; len(issues) != 1 {
		t.Fatal(issues)
	}
}

func TestConflictAndRollback(t *testing.T) {
	project(t)
	p, err := Action("orders/show", "POST", "/orders/{id}")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat("internal"); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	write(t, p[2].Path, "user file")
	if p.apply() == nil {
		t.Fatal("expected conflict")
	}
	if _, e := os.Stat(p[0].Path); !os.IsNotExist(e) {
		t.Fatal("partial generation")
	}
	if content(t, p[2].Path) != "user file" {
		t.Fatal("lost user edits")
	}
	if err = os.Remove(p[2].Path); err != nil {
		t.Fatal(err)
	}
	apply(t)(Action("orders/show", "POST", "/orders/{id}"))
	for _, tc := range [][3]string{
		{"orders/get", "POST", "/orders/{number}"}, {"orders/show", "POST", "/other"},
		{"../outside", "POST", "/test"}, {"orders/bad", "POST", "/{"}, {"orders/show", "bad", "/"},
		{"orders/list", "GET", "/orders"}, {"orders/show", "GET", "/orders/{id}"},
	} {
		if _, e := Action(tc[0], tc[1], tc[2]); e == nil {
			t.Fatal(tc)
		}
	}
	write(t, indexPath, content(t, indexPath)+"// hand edit\n")
	if _, e := Action("orders/cancel", "POST", "/cancel"); e == nil {
		t.Fatal("overwriting index")
	}
	if _, e := Sync(); e == nil {
		t.Fatal("sync must protect user edits")
	}
}

func TestProjectStubsAndSymlink(t *testing.T) {
	project(t)
	write(t, ".go-start/stubs/handler.go.tmpl", "package {{.Group}}\ntype Handler struct{ DB string }")
	apply(t)(Action("inventory/get", "POST", "/inventory"))
	if !strings.Contains(content(t, "internal/httpapi/inventory/handler.go"), "DB string") {
		t.Fatal("stub not applied")
	}
	write(t, ".go-start/stubs/action.go.tmpl", "package bad")
	if _, err := Action("inventory/add", "POST", "/inventory"); err == nil {
		t.Fatal("broken template")
	}
	if err := os.Symlink(t.TempDir(), "migrations"); err != nil {
		t.Skip(err)
	}
	if _, err := MakeMigration("orders", "bad"); err == nil {
		t.Fatal("unsafe link")
	}
}

func TestMigrationHistory(t *testing.T) {
	project(t)
	for _, pair := range [][2]string{{"orders_mysql", "create_orders"}, {"audit_pg", "create_orders"}, {"orders_mysql", "add_state"}} {
		p, err := MakeMigration(pair[0], pair[1])
		apply(t)(p, err)
		if len(Check("").Issues) == 0 {
			t.Fatal("accepted empty SQL")
		}
		for _, c := range p {
			write(t, c.Path, "SELECT 1;\n")
		}
	}
	all, err := Migrations()
	if err != nil || len(all) != 3 || all[0].Version != 1 || all[1].Version != 1 || all[2].Version != 2 {
		t.Fatal(all, err)
	}
	if p, err := MakeMigration("orders_mysql", "create_orders"); err != nil || len(p) != 0 {
		t.Fatal(p, err)
	}
	command(t, "git", "init", "-q")
	command(t, "git", "add", ".")
	command(t, "git", "-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "base")
	if issues := Check("HEAD").Issues; len(issues) > 0 {
		t.Fatal(issues)
	}
	path := "migrations/orders_mysql/000001_create_orders.up.sql"
	write(t, path, "SELECT 2;\n")
	if !strings.Contains(strings.Join(Check("HEAD").Issues, " "), path) {
		t.Fatal("missed changed migration")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if len(Check("HEAD").Issues) < 2 {
		t.Fatal("missed orphaned down or deletion")
	}
}

func TestSourceValidation(t *testing.T) {
	project(t)
	for _, s := range []string{"", "..", "../db", "foo/bar", "bad name"} {
		if _, e := MakeMigration(s, "test"); e == nil {
			t.Fatal(s)
		}
	}
	write(t, "migrations/db/000001_one.up.sql", "select 1;")
	write(t, "migrations/db/000001_one.down.sql", "select 2;")
	write(t, "migrations/db/000001_two.up.sql", "select 3;")
	if _, err := Migrations(); err == nil {
		t.Fatal("duplicate id")
	}
}

func TestBaselineDetectsRouteRemovalAfterSync(t *testing.T) {
	project(t)
	apply(t)(Action("orders/show", "POST", "/orders/{id}"))
	command(t, "git", "init", "-q")
	command(t, "git", "add", ".")
	command(t, "git", "-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "v1")
	if issues := history("HEAD", Check("").Routes); len(issues) > 0 {
		t.Fatal(issues)
	}
	path := "internal/httpapi/orders/show_endpoint.go"
	write(t, path, strings.Replace(content(t, path), "/orders/", "/v2/orders/", 1))
	apply(t)(Sync())
	if issues := Check("HEAD").Issues; !strings.Contains(strings.Join(issues, " "), "POST /orders/{id}") {
		t.Fatal(issues)
	}
}

func TestBusinessRoutesArePostOnly(t *testing.T) {
	project(t)
	for _, method := range []string{"GET", "HEAD", "PUT", "PATCH", "DELETE", "OPTIONS", ""} {
		if _, err := Action("orders/show", method, "/orders/{id}"); err == nil || !strings.Contains(err.Error(), "只允许 POST") {
			t.Fatalf("%q: %v", method, err)
		}
	}
	if _, err := os.Stat("internal"); !os.IsNotExist(err) {
		t.Fatal("rejected route wrote files")
	}
	apply(t)(Action("orders/show", "POST", "/orders/{id}"))
	// 手改路由注释为 GET 后，route list 与 check 都要报告。
	path := "internal/httpapi/orders/show_endpoint.go"
	write(t, path, strings.Replace(content(t, path), "// go-start:route POST", "// go-start:route GET", 1))
	routes, err := Routes()
	if err == nil || !strings.Contains(err.Error(), "只允许 POST") {
		t.Fatal(routes, err)
	}
	if issues := Check("").Issues; len(issues) == 0 || !strings.Contains(issues[0], "只允许 POST") {
		t.Fatal(issues)
	}
}

func TestRecipe(t *testing.T) {
	job := content(t, "../../examples/recipes/job.yaml")
	project(t)
	write(t, ".go-start/recipes/job.yaml", job)
	apply(t)(Recipe("job", "orders/expire_order"))
	command(t, "go", "test", "./...")
	if _, err := Recipe("job", "orders/expire_order"); err == nil {
		t.Fatal("overwrote existing files")
	}
	for _, path := range []string{"../outside.go", ".git/hooks/evil.go", "internal/httpapi/routes_gen.go", "/tmp/external.go"} {
		write(t, ".go-start/recipes/bad.yaml", "files:\n  - path: "+path+"\n    body: package orders\n")
		if _, err := Recipe("bad", "orders/expire_order"); err == nil {
			t.Fatal(path)
		}
	}
}

func TestVersionAndLock(t *testing.T) {
	project(t)
	write(t, "go.mod", "module example.com/shop\n\ngo 1.21\n")
	if _, e := Action("orders/show", "POST", "/orders/{id}"); e == nil {
		t.Fatal("requires Go 1.22 ServeMux")
	}
	write(t, ".go-start.lock", "")
	build := func() (Plan, error) { return MakeMigration("orders", "add_user") }
	if _, e := Run(false, build); e == nil {
		t.Fatal("expected repo lock")
	}
	if _, e := Run(true, build); e != nil {
		t.Fatal(e)
	}
}

func TestBusinessCodeCLIOutput(t *testing.T) {
	project(t)
	apply(t)(MakeError("order/not_found", 1001001, "订单不存在"))
	apply(t)(MakeError("order/already_shipped", 1001002, "订单已发货"))
	for _, id := range []int32{0, -1, 409, 10002, 20001, 1001002} {
		if _, err := MakeError("order/other", id, "other"); err == nil {
			t.Fatal("accepted invalid or duplicate code", id)
		}
	}
	apply(t)(Response())
	if p, err := Response(); err != nil || len(p) != 0 {
		t.Fatal(p, err)
	}
	write(t, "boundary_test.go", `package shop
import (
 "testing"
 "fmt"
 "example.org/shop/internal/errcode"
 "example.org/shop/internal/httpapi/response"
)
func TestBusiness(t *testing.T){
 status,body:=response.Resolve(fmt.Errorf("private: %w",errcode.NewOrderAlreadyShipped()))
 if status!=200 || body.Code!=1001002 || body.Message!="订单已发货"{t.Fatal(status,body)}
}
`)
	command(t, "go", "test", "./...")
	if report := Check(""); len(report.Issues) != 0 || len(report.Codes) != 2 {
		t.Fatal(report)
	}
	write(t, "internal/errcode/other_code.go", "package errcode\nconst Other int32=1001001\n")
	if !strings.Contains(strings.Join(Check("").Issues, " "), "重复") {
		t.Fatal("duplicate after merge")
	}
}

func TestGoCommonRegistration(t *testing.T) {
	project(t)
	apply(t)(Action("orders/show", "POST", "/orders/{id}"))
	command(t, "go", "test", "./...")
	write(t, "go.mod", "module example.org/shop\n\ngo 1.24.0\nrequire github.com/Martindeeepdark/go-common v0.1.0\n")
	apply(t)(MakeError("order/not_found", 1001001, "缺失"))
	if !strings.Contains(content(t, "internal/errcode/order_not_found_code.go"), "errorx.WithAffectStability(false)") {
		t.Fatal("missing registration")
	}
}
