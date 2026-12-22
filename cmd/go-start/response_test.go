package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Martindeeepdark/go-start/pkg/gen"
)

// 两套生成路径（create 与 gen db）产出的控制器都用假仓储走一遍真实的 HTTP 请求，
// 复用 CLI 已固定的依赖，不需要数据库和网络。
func TestGeneratedResponses(t *testing.T) {
	for _, kind := range []string{"mvc", "db"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			write := func(file, body string) {
				t.Helper()
				path := filepath.Join(root, file)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			const mod = "example.org/shop"
			if kind == "mvc" {
				if err := generateMVCProject(root, "shop", mod); err != nil {
					t.Fatal(err)
				}
				write("internal/controller/setup_test.go", `package controller
import(
 "context"
 "github.com/gin-gonic/gin"
 "example.org/shop/internal/model"
 "example.org/shop/internal/service"
 "example.org/shop/internal/repository"
)
type repo struct{repository.UserRepository;err error}
func(r repo)FindByID(context.Context,uint)(*model.User,error){return nil,r.err}
func router(err error)*gin.Engine{
 g:=gin.New()
 New(service.New(&repository.Repository{User:repo{err:err}})).RegisterRoutes(g)
 return g
}
`)
				// create 生成的路由：健康探查可用，业务路由只响应 POST。
				write("internal/controller/routes_test.go", `package controller
import(
 "net/http/httptest"
 "testing"
)
func TestHealth(t *testing.T){
 w:=httptest.NewRecorder()
 router(nil).ServeHTTP(w,httptest.NewRequest("GET","/health",nil))
 if w.Code!=200 || w.Body.String()!="{\"status\":\"ok\"}"{t.Fatal(w.Code,w.Body)}
}
`)
			} else {
				g := gen.NewDatabaseGenerator(gen.Config{Output: root, Module: mod})
				table := gen.TableInfo{Name: "users"}
				if err := g.GenerateSupportPackages(); err != nil {
					t.Fatal(err)
				}
				if err := g.GenerateService(table, gen.ServiceConfig{ModelName: "User", ModulePath: mod}); err != nil {
					t.Fatal(err)
				}
				if err := g.GenerateController(table, gen.ControllerConfig{ModelName: "User", ModulePath: mod}); err != nil {
					t.Fatal(err)
				}
				if err := g.GenerateApplicationPackage(mod, []string{"User"}); err != nil {
					t.Fatal(err)
				}
				if err := g.GenerateRoutes([]gen.TableInfo{table}, mod); err != nil {
					t.Fatal(err)
				}
				write("internal/model/user.go", "package model\ntype User struct{ID uint}\n")
				write("internal/repository/user.go", `package repository
import ("context";"gorm.io/gorm";"example.org/shop/internal/model")
type UserRepository struct{Err error}
func NewUserRepository(*gorm.DB)*UserRepository{return &UserRepository{}}
func(r *UserRepository)GetByID(context.Context,uint)(*model.User,error){return nil,r.Err}
func(r *UserRepository)Create(context.Context,*model.User)error{return r.Err}
func(r *UserRepository)Update(context.Context,*model.User)error{return r.Err}
func(r *UserRepository)Delete(context.Context,uint)error{return r.Err}
func(r *UserRepository)List(context.Context,int,int)([]*model.User,int64,error){return nil,0,r.Err}
`)
				write("internal/controller/setup_test.go", `package controller
import (
 "github.com/gin-gonic/gin"
 "example.org/shop/internal/service"
 "example.org/shop/internal/repository"
 "example.org/shop/pkg/httpx/response"
)
func router(err error)*gin.Engine{
 g:=gin.New()
 response.RegisterHTTPFailures(g)
 c:=NewUserController(service.NewUserService(&repository.UserRepository{Err:err}))
 g.POST("/api/v1/users/detail",c.GetByID)
 return g
}
`)
				// gen db 生成的路由表：健康探查可用，业务路由只响应 POST。
				write("internal/routes/http_test.go", `package routes_test
import(
 "encoding/json"
 "net/http/httptest"
 "testing"
 "github.com/gin-gonic/gin"
 "example.org/shop/internal/routes"
 "example.org/shop/pkg/httpx/response"
)
func TestRoutes(t *testing.T){
 g:=gin.New()
 routes.RegisterRoutes(g)
 w:=httptest.NewRecorder()
 g.ServeHTTP(w,httptest.NewRequest("GET","/health",nil))
 if w.Code!=200 || w.Body.String()!="{\"status\":\"ok\"}"{t.Fatal(w.Code,w.Body)}
 w=httptest.NewRecorder()
 g.ServeHTTP(w,httptest.NewRequest("GET","/api/v1/users/list",nil))
 var b response.Response
 if w.Code!=405 || json.Unmarshal(w.Body.Bytes(),&b)!=nil || b.Code!=10008{t.Fatal(w.Code,w.Body)}
}
`)
			}
			// 业务参数全部从 JSON 请求体读取，ID 由路径参数改为请求体字段。
			write("internal/controller/http_test.go", `package controller
import(
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 "net/http/httptest"
 "strings"
 "testing"
 "gorm.io/gorm"
 "example.org/shop/pkg/httpx/response"
)
func TestHTTP(t *testing.T){
 for _,tc:=range []struct{id string;err error;status,code int}{
  {"bad",nil,200,10001},
  {"0",nil,200,10001},
  {"42",fmt.Errorf("private: %w",gorm.ErrRecordNotFound),200,10005},
  {"43",errors.New("private db connection"),500,20001},
 }{
  w:=httptest.NewRecorder()
  router(tc.err).ServeHTTP(w,httptest.NewRequest("POST","/api/v1/users/detail",bytes.NewBufferString("{\"id\":"+tc.id+"}")))
  var b response.Response
  if json.Unmarshal(w.Body.Bytes(),&b)!=nil || w.Code!=tc.status || b.Code!=tc.code || b.TraceID=="" || strings.Contains(w.Body.String(),"private"){t.Fatal(tc.id,w.Code,w.Body)}
 }
 // 业务路由只允许 POST：GET 得到 405 与业务码 10008。
 w:=httptest.NewRecorder()
 router(nil).ServeHTTP(w,httptest.NewRequest("GET","/api/v1/users/detail",nil))
 var b response.Response
 if w.Code!=405 || json.Unmarshal(w.Body.Bytes(),&b)!=nil || b.Code!=10008{t.Fatal(w.Code,w.Body)}
}
`)
			for _, name := range []string{"go.mod", "go.sum"} {
				b, err := os.ReadFile(filepath.Join("../..", name))
				if err != nil {
					t.Fatal(err)
				}
				if name == "go.mod" {
					b = bytes.Replace(b, []byte("github.com/Martindeeepdark/go-start"), []byte(mod), 1)
				}
				write(name, string(b))
			}
			packages := []string{"./internal/controller"}
			if kind == "db" {
				packages = append(packages, "./internal/routes", "./internal/application")
			}
			cmd := exec.CommandContext(t.Context(), "go", append([]string{"test", "-mod=readonly", "-count=1"}, packages...)...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", kind, err, out)
			}
		})
	}
}
