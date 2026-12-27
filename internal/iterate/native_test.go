package iterate

import (
	"os"
	"strings"
	"testing"
)

func nativeProject(t *testing.T, l layout) {
	t.Helper()
	project(t)
	if l.mvc {
		write(t, l.entry, `package controller
func(c *Controller)RegisterRoutes(r *gin.Engine){
 v:=r.Group("/api/v1")
 users:=v.Group("/users")
 users.POST("/list",c.User.List)
}
`)
		write(t, "cmd/server/main.go", "package main\nfunc newRouter(){c.RegisterRoutes(r)}\n")
	} else {
		write(t, l.entry, `package userservice
func newServer() any {
 appSvc := build()
 user:=handler.NewUserHandler(appSvc)
 srv.Register(user)
 return srv
}
`)
		write(t, l.dir+"/user_handler.go", `package handler
func(h *UserHandler)Register(mux *http.ServeMux){mux.HandleFunc("POST /users",h.create)}
`)
	}
}

func TestNativeIteration(t *testing.T) {
	for _, l := range []layout{ginLayout, dddLayout} {
		t.Run(l.dir, func(t *testing.T) {
			nativeProject(t, l)
			rs, err := Routes()
			if err != nil || len(rs) != 1 {
				t.Fatal(rs, err)
			}
			want := "/users"
			if l.mvc {
				want = "/api/v1/users/list"
			}
			if rs[0].Path != want {
				t.Fatal(rs)
			}
			if _, err := Action("users/dup", "POST", want); err == nil {
				t.Fatal("collision")
			}
			before := content(t, l.entry)
			preview, err := Run(true, func() (Plan, error) { return Action("users/disable", "POST", "/api/v1/users/disable") })
			if err != nil || len(preview) == 0 || before != content(t, l.entry) {
				t.Fatal(preview, err)
			}
			if _, err = os.Stat(l.index()); !os.IsNotExist(err) {
				t.Fatal("preview created index")
			}
			apply(t)(Action("users/disable", "POST", "/api/v1/users/disable"))
			if _, err = os.Stat(apiDir); !os.IsNotExist(err) {
				t.Fatal("parallel HTTP router created")
			}
			if p, e := Action("users/disable", "POST", "/api/v1/users/disable"); e != nil || len(p) != 0 {
				t.Fatal(p, e)
			}
			if report := Check(""); len(report.Routes) != 2 || len(report.Issues) != 1 {
				t.Fatal(report)
			}
			if _, err := Resource("batch", "/users"); l.mvc && err != nil {
				t.Fatal(err)
			}
			if _, err := Resource("batch", "/api/v1/users"); l.mvc && err == nil {
				t.Fatal("late collision accepted")
			}
			if _, err = os.Stat(l.dir + "/batch_create_action.go"); !os.IsNotExist(err) {
				t.Fatal("partial batch")
			}
			entry := content(t, l.entry)
			apply(t)(Resource("coupons", ""))
			if entry != content(t, l.entry) {
				t.Fatal("second mount")
			}
			if report := Check(""); len(report.Routes) != 7 || len(report.Issues) != 6 {
				t.Fatal(report)
			}
			command(t, "git", "init", "-q")
			command(t, "git", "add", ".")
			command(t, "git", "-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			file := l.dir + "/users_disable_action.go"
			write(t, file, strings.Replace(content(t, file), "/api/v1/users/disable", "/api/v1/users/ban", 1))
			apply(t)(Sync())
			if !strings.Contains(strings.Join(Check("HEAD").Issues, " "), "POST /api/v1/users/disable") {
				t.Fatal("removed route not found")
			}
			write(t, l.index(), content(t, l.index())+"// edited\n")
			if _, err := Action("users/more", "POST", "/more"); err == nil {
				t.Fatal("overwriting a handwritten registry")
			}
		})
	}
}

func TestCommonGeneration(t *testing.T) {
	project(t)
	orig := content(t, "go.mod")
	if _, err := MakeJob("../oops"); err == nil {
		t.Fatal("bad path")
	}
	p, err := MakeJob("users/notify")
	if err != nil {
		t.Fatal(err)
	}
	if content(t, "go.mod") != orig {
		t.Fatal("preview changed module")
	}
	write(t, "go.mod", orig+"// concurrent edit\n")
	if p.apply() == nil {
		t.Fatal("lost concurrent change")
	}
	if _, err := os.Stat(workerFile); !os.IsNotExist(err) {
		t.Fatal("partial worker")
	}
	apply(t)(MakeEvent("users/disabled"))
	apply(t)(MakeJob("users/notify"))
	apply(t)(MakeJob("orders/expire"))
	if !strings.Contains(content(t, jobsIndex), "OrdersExpire{}, UsersNotify{}") || !strings.Contains(content(t, "go.mod"), common+" v0.2.1") {
		t.Fatal("registry")
	}
	if len(Check("").Issues) != 2 {
		t.Fatal(Check(""))
	}
	if _, err := MakeJob("users/notify"); err == nil {
		t.Fatal("overwrote job")
	}
	write(t, "go.mod", orig+"require "+common+" v0.1.0\n")
	if _, err := MakeEvent("users/created"); err == nil {
		t.Fatal("old dependency silently upgraded")
	}
}

func TestJobStubGeneration(t *testing.T) {
	project(t)
	apply(t)(MakeJob("catalog/refresh"))
	file := jobsDir + "/catalog_refresh_job.go"
	job := content(t, file)
	for _, want := range []string{
		"type CatalogRefreshProcessor interface",
		"func WithCatalogRefreshProcessor(ctx context.Context, p CatalogRefreshProcessor) context.Context",
		"func (j CatalogRefresh) Handle(ctx context.Context) error",
		"func (j CatalogRefresh) Failed(ctx context.Context, cause error) error",
	} {
		if !strings.Contains(job, want) {
			t.Fatal(job)
		}
	}
	edited := job + "// custom processing\n"
	write(t, file, edited)
	apply(t)(MakeJob("orders/expire"))
	if content(t, file) != edited {
		t.Fatal("second job overwrote the first job")
	}
	if !strings.Contains(content(t, jobsIndex), "CatalogRefresh{}, OrdersExpire{}") {
		t.Fatal(content(t, jobsIndex))
	}
}

func TestMVCGroupsAndServices(t *testing.T) {
	nativeProject(t, ginLayout)
	entry := ginLayout.entry
	original := content(t, entry)
	write(t, entry, strings.Replace(original, "users:=v.Group(\"/users\")", "users:=v.Group(\"/users\").Use(auth)", 1))
	if _, err := Action("users/disable", "POST", "/api/v1/outside"); err == nil {
		t.Fatal("escaped users middleware")
	}
	apply(t)(Action("users/disable", "POST", "/api/v1/users/disable"))
	if !strings.Contains(content(t, entry), "c.registerActions(users)") || !strings.Contains(content(t, ginLayout.index()), `r.POST("/disable", c.User.Disable)`) {
		t.Fatal(content(t, entry), content(t, ginLayout.index()))
	}
	if !strings.Contains(content(t, "internal/controller/users_disable_action.go"), "ctrl.service.Disable(") || !strings.Contains(content(t, "internal/service/users_disable_action.go"), "*dto.UsersDisableResponse") {
		t.Fatal("typed service")
	}
	if _, err := Action("users/disable", "POST", "/api/v1/users/again"); err == nil {
		t.Fatal("duplicate method")
	}
	write(t, entry, strings.Replace(original, "users.POST", "other:=v.Group(\"/users\"); users.POST", 1))
	if _, err := Sync(); err == nil {
		t.Fatal("ambiguous groups accepted")
	}
	write(t, entry, strings.Replace(original, "users.POST", "if ok { x:=users.Group(\"/disabled\");_ = x };users.POST", 1))
	if _, err := Sync(); err == nil {
		t.Fatal("conditional group accepted")
	}
}
func TestUpgradeRootRegistration(t *testing.T) {
	nativeProject(t, ginLayout)
	entry := ginLayout.entry
	src := content(t, entry)
	write(t, entry, src[:strings.LastIndex(src, "}")]+" c.registerActions(r)\n}\n")
	write(t, ginLayout.index(), string(signed([]byte("package controller\n"))))
	write(t, "internal/controller/users_disable_action.go", `package controller
// go-start:route users POST /api/v1/users/disable
func(c *Controller) UsersDisable(ctx *gin.Context){}
`)
	apply(t)(Sync())
	if strings.Count(content(t, entry), "c.registerActions(r)") != 1 || !strings.Contains(content(t, ginLayout.index()), `r.POST("/disable", c.UsersDisable)`) {
		t.Fatal(content(t, entry), content(t, ginLayout.index()))
	}
	if p, e := Sync(); e != nil || len(p) != 0 {
		t.Fatal(p, e)
	}
}

func TestMVCProjectStubs(t *testing.T) {
	nativeProject(t, ginLayout)
	write(t, ".go-start/stubs/mvc_dto.go.tmpl", `package dto
type {{.Action}}Request struct{ Reason string }
type {{.Action}}Response struct{ OK bool }
`)
	apply(t)(Action("users/disable", "POST", "/api/v1/users/disable"))
	file := "internal/dto/users_disable.go"
	if !strings.Contains(content(t, file), "Reason string") {
		t.Fatal("project override ignored")
	}
	write(t, ".go-start/stubs/mvc_controller.go.tmpl", "package controller\n")
	if _, err := Action("users/promote", "POST", "/api/v1/users/promote"); err == nil {
		t.Fatal("lost group annotation")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := Routes(); err == nil {
		t.Fatal("missing DTO")
	}
}
