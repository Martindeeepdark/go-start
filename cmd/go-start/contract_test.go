package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOfflineContract(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("go.mod", []byte("module example.org/shop\n\ngo 1.24\n"), 0644); err != nil {
		t.Fatal(err)
	}
	exercise(t, newMakeCmd(), true, "action", "orders/show", "--path", "/orders/{id}")
	exercise(t, newOpenAPICmd(), true)
	exercise(t, newOpenAPICmd(), true, "--check")
	b, err := os.ReadFile("docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct{ Parameters []struct{ Name string } }
	}
	if err = json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	ps := doc.Paths["/orders/{id}"]["post"].Parameters
	if len(ps) != 1 || ps[0].Name != "id" {
		t.Fatal(doc)
	}
	if err = os.WriteFile("docs/openapi.json", []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}
	exercise(t, newOpenAPICmd(), false, "--check")
	if b, _ := os.ReadFile("docs/openapi.json"); string(b) != "stale" {
		t.Fatal("check overwrote contract")
	}
}

func TestMVCContractTracksDTOsOffline(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOPROXY", "off")
	t.Setenv("PATH", t.TempDir()) // No Go executable available to run project code.
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/shop\n\ngo 1.24.0\n")
	write("cmd/server/main.go", "package main\nfunc newRouter(){ c.RegisterRoutes(r) }\n")
	write("internal/controller/controller.go", `package controller
func (c *Controller) RegisterRoutes(r *gin.Engine) {
    users := r.Group("/api/v1/users")
    users.POST("/delete",c.User.Delete)
}
`)
	write("internal/controller/user.go", `package controller
import (
    "example.org/shop/internal/dto"
    "example.org/shop/pkg/httpx/response"
)
func(ctrl *UserController) Delete(c *gin.Context){
    var req dto.IDRequest
    if err:=c.ShouldBindJSON(&req);err!=nil{return}
    if err:=ctrl.service.Delete(c.Request.Context(),req.ID);err!=nil{return}
    response.Success(c,nil)
}
`)
	write("internal/dto/user.go", strings.ReplaceAll(`package dto
import "time"
type IDRequest struct{ ID uint }
type UserResponse struct{
  Name string 'json:"name"'
  Secret string 'json:"-"'
  hidden string
  Created time.Time
  Reports []*UserResponse
}
func init(){panic("must not run")}
`, "'", "`"))
	exercise(t, newMakeCmd(), true, "action", "users/disable", "--path", "/api/v1/users/disable")
	exercise(t, newOpenAPICmd(), true)
	if !strings.Contains(fileContent(t, "docs/openapi.json"), `"501"`) {
		t.Fatal("missing placeholder response")
	}
	const dto = "internal/dto/users_disable.go"
	const service = "internal/service/users_disable_action.go"
	request := "package dto\ntype UsersDisableRequest struct { ID uint `json:\"id\" binding:\"required\"` }\ntype UsersDisableResponse = UserResponse\n"
	write(dto, request)
	write(service, `package service
import "example.org/shop/internal/dto"
func (s *UserService) Disable(ctx context.Context, req *dto.UsersDisableRequest) (*dto.UsersDisableResponse, error) {
    return &dto.UsersDisableResponse{}, nil
}
`)
	exercise(t, newOpenAPICmd(), true)
	exercise(t, newOpenAPICmd(), true, "--check")
	const output = "docs/openapi.json"
	raw := fileContent(t, output)
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string
				Properties map[string]struct {
					Type   any
					Format string
				}
			}
		}
		Paths map[string]map[string]struct {
			RequestBody struct {
				Required bool
				Content  map[string]struct {
					Schema struct {
						Ref string `json:"$ref"`
					}
				}
			}
			Responses map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	op := doc.Paths["/api/v1/users/disable"]["post"]
	if !op.RequestBody.Required || op.RequestBody.Content["application/json"].Schema.Ref != "#/components/schemas/UsersDisableRequest" || op.Responses["501"] != nil {
		t.Fatal(raw)
	}
	req := doc.Components.Schemas["UsersDisableRequest"]
	user := doc.Components.Schemas["UserResponse"].Properties
	if !slices.Equal(req.Required, []string{"id"}) || req.Properties["id"].Type != "integer" || user["name"].Type != "string" || user["Created"].Format != "date-time" || len(user) != 3 {
		t.Fatal(raw)
	}
	for _, field := range []string{"UsersDisableResponse", `"trace_id"`, `"data"`, `"code"`, `"message"`} {
		if !strings.Contains(string(op.Responses["200"]), field) {
			t.Fatal(raw)
		}
	}
	del := doc.Paths["/api/v1/users/delete"]["post"]
	if !del.RequestBody.Required || !strings.Contains(string(del.Responses["200"]), `"type": "null"`) || strings.Contains(raw, "$schema") {
		t.Fatal(raw)
	}
	for _, edited := range []string{
		strings.Replace(request, `"id"`, `"user_id"`, 1),
		strings.Replace(request, "required", "omitempty", 1),
		strings.Replace(request, "UserResponse", "struct{ OK bool }", 1),
	} {
		write(dto, edited)
		exercise(t, newOpenAPICmd(), false, "--check")
		if fileContent(t, output) != raw {
			t.Fatal("check overwrote contract")
		}
	}

	// An unknown type is a broken contract. Never publish a partial file.
	write(dto, strings.Replace(request, "UserResponse", "RemovedResponse", 1))
	exercise(t, newOpenAPICmd(), false)
	if fileContent(t, output) != raw {
		t.Fatal("failed export overwrote contract")
	}
	write(dto, request)

	// A hand-written projection must not inherit the service response type.
	const controller = "internal/controller/users_disable_action.go"
	original := fileContent(t, controller)
	for _, projection := range []string{"response.Success(ctx, redact(resp))", "resp = redact(resp); response.Success(ctx, resp)"} {
		modified := strings.Replace(original, "response.Success(ctx, resp)", projection, 1)
		write(controller, modified)
		exercise(t, newOpenAPICmd(), true)
		if got := fileContent(t, output); !strings.Contains(got, "/api/v1/users/disable") || strings.Contains(got, "UsersDisableResponse") {
			t.Fatal(got)
		}
		if fileContent(t, controller) != modified {
			t.Fatal("export changed handler")
		}
	}
}

func TestLegacyExporterHealthRoute(t *testing.T) {
	root := t.TempDir()
	if err := generateMVCProject(root, "shop", "example.org/shop"); err != nil {
		t.Fatal(err)
	}
	route := fileContent(t, filepath.Join(root, "internal/controller/controller.go"))
	exporter := fileContent(t, filepath.Join(root, "cmd/openapi/main.go"))
	if !strings.Contains(route, `r.GET("/health"`) || !strings.Contains(exporter, `"/health"`) {
		t.Fatal("legacy exporter must publish the same health path as Gin")
	}
}
