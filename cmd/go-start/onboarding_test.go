package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func exercise(t *testing.T, cmd *cobra.Command, success bool, args ...string) string {
	t.Helper()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if (err == nil) != success {
		t.Fatalf("%v: %v %s", args, err, buf.String())
	}
	return buf.String()
}

func TestOfflineFirstRun(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for _, k := range []string{"XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, root)
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	// On macOS UserConfigDir uses HOME. Preserve the existing build cache.
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GOCACHE") == "" {
		t.Setenv("GOCACHE", filepath.Join(cache, "go-build"))
	}
	t.Setenv("HOME", root)
	var catalog map[string]any
	if err = json.Unmarshal([]byte(exercise(t, newTemplateCmd(), true, "list", "--json")), &catalog); err != nil || catalog["minimal"] == nil {
		t.Fatal(catalog, err)
	}
	args := []string{"hello", "-t", "minimal", "--module", "example.org/hello"}
	exercise(t, newProjectCmd(), true, append(args, "--dry-run", "--json")...)
	if _, err = os.Stat("hello"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	exercise(t, newProjectCmd(), false, "hello", "-t", "minimal", "--ref", "main")
	exercise(t, newProjectCmd(), true, args...)
	exercise(t, newProjectCmd(), false, args...)
	t.Chdir("hello")
	if pkg, err := entrypoint("."); err != nil || pkg != "." {
		t.Fatal(pkg, err)
	}
	if out := exercise(t, newRouteCmd(), true, "list"); !strings.Contains(out, "/hello") {
		t.Fatal(out)
	}
	exercise(t, newCheckCmd(), true, "--json")
	exercise(t, newMakeCmd(), true, "action", "hello/wave", "--path", "/hello/wave")
	exercise(t, newCheckCmd(), false, "--json")
	if out, err := exec.Command("go", "test", "./...").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}

func TestRejectUnsafeCatalogAndEntry(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("templates.yaml", []byte("private:\n  repository: https://user:token@example.org/template\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := exercise(t, newTemplateCmd(), false, "list", "--catalog", "templates.yaml")
	if strings.Contains(out, "user:token") {
		t.Fatal("credential printed")
	}
	exercise(t, newRunCmd(), false, "--entry", "./../other")
	exercise(t, newRunCmd(), false, "--entry", "-exec=script")
	for _, name := range []string{"cmd/server", "cmd"} {
		if err := os.MkdirAll(name, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(name, "main.go"), []byte("package main\nfunc main(){}"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("go.mod", []byte("module demo\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if got, err := entrypoint("."); err != nil || got != "./"+name {
			t.Fatal(got, err)
		}
	}
}
