package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func fileContent(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestIncrementalCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("go.mod", []byte("module example.com/shop\n\ngo 1.24.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	invoke := func(c *cobra.Command, ok bool, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		c.SetOut(&out)
		c.SetErr(&bytes.Buffer{})
		c.SetArgs(args)
		err := c.Execute()
		if ok != (err == nil) {
			t.Fatalf("%v: %v %s", args, err, out.String())
		}
		if !json.Valid(out.Bytes()) {
			t.Fatalf("not JSON: %s", out.String())
		}
		return out.String()
	}
	args := []string{"action", "orders/show", "--path", "/orders/{id}", "--json"}
	invoke(newMakeCmd(), true, append(args, "--dry-run")...)
	if _, err := os.Stat("internal"); !os.IsNotExist(err) {
		t.Fatal("dry run created files")
	}
	invoke(newMakeCmd(), true, args...)
	if out := invoke(newMakeCmd(), true, args...); !strings.Contains(out, `"changes":[]`) {
		t.Fatal(out)
	}
	if out := invoke(newMakeCmd(), true, "action", "orders/cancel", "--method", "POST", "--path", "/orders/{id}/cancel", "--json"); !strings.Contains(out, `"path":"internal/httpapi/routes_gen.go"`) {
		t.Fatal(out)
	}
	// 业务路由只允许 POST：其他方法在写入前被拒绝，也不产生任何文件。
	for _, method := range []string{"GET", "HEAD", "PUT", "PATCH", "DELETE", "OPTIONS", "get"} {
		var out bytes.Buffer
		cmd := newMakeCmd()
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs([]string{"action", "orders/remove", "--method", method, "--path", "/orders/{id}", "--json"})
		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "只允许 POST") {
			t.Fatalf("%s: %v %s", method, err, out.String())
		}
		if _, err := os.Stat("internal/httpapi/orders/remove_endpoint.go"); !os.IsNotExist(err) {
			t.Fatal("rejected route wrote files")
		}
	}
	invoke(newMakeCmd(), true, "migration", "add_state", "--source", "orders_mysql", "--json")
	if out := invoke(newRouteCmd(), true, "list", "--json"); !strings.Contains(out, `"action":"Show"`) || !strings.Contains(out, `"method":"POST"`) {
		t.Fatal(out)
	}
	invoke(newRouteCmd(), true, "sync", "--dry-run", "--json")
	if routes := fileContent(t, "internal/httpapi/routes_gen.go"); !strings.Contains(routes, `mux.HandleFunc("GET /health", health)`) || strings.Contains(routes, `"GET /orders`) {
		t.Fatal(routes)
	}
	if out := invoke(newCheckCmd(), false, "--json"); !strings.Contains(out, "httpapi.New") || !strings.Contains(out, "orders_mysql") {
		t.Fatal(out)
	}
}

func TestLegacyCommandsProtectExistingWork(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("shop", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("shop/go.mod", []byte("module shop\n"), 0644); err != nil {
		t.Fatal(err)
	}
	oldModule := module
	t.Cleanup(func() { module = oldModule })
	for _, c := range []*cobra.Command{newCreateCmd(), newGenCmd()} {
		c.SetOut(&bytes.Buffer{})
		c.SetErr(&bytes.Buffer{})
		if c.Name() == "create" {
			c.SetArgs([]string{"shop"})
		} else {
			c.SetArgs([]string{"db", "--output", "shop", "--dsn", "not-a-dsn", "--tables", "orders"})
		}
		err := c.Execute()
		if err == nil || (c.Name() == "gen" && !strings.Contains(err.Error(), "非空")) {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile("shop/go.mod"); err != nil || string(b) != "module shop\n" {
		t.Fatal("overwrote module")
	}
}
