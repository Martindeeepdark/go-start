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

func TestNewAndInspectCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("layout", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("layout/go.mod", []byte("module old\n"), 0644); err != nil {
		t.Fatal(err)
	}
	invoke := func(cmd *cobra.Command, args ...string) map[string]any {
		t.Helper()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	args := []string{"order-api", "--local", "layout", "--json", "--module", "example.org/order"}
	plan := invoke(newProjectCmd(), append(args, "--dry-run")...)
	if plan["dry_run"] != true || plan["files"] == nil {
		t.Fatal(plan)
	}
	created := invoke(newProjectCmd(), args...)
	info := invoke(newInspectCmd(), "order-api", "--json")
	if created["module"] != "example.org/order" || info["module"] != created["module"] {
		t.Fatal(created, info)
	}
}

func TestTemplateCatalog(t *testing.T) {
	file := filepath.Join(t.TempDir(), "templates.yaml")
	if err := os.WriteFile(file, []byte("ddd:\n  repository: https://example.org/layouts.git\n  path: layouts/ddd\n  ref: main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"ddd": "main", "ddd@v1.2.0": "v1.2.0"} {
		source, err := lookupTemplate(file, name)
		if err != nil || source.Name != "ddd" || source.Path != "layouts/ddd" || source.Ref != want {
			t.Fatalf("%+v %v", source, err)
		}
	}
	for _, name := range []string{"missing", "ddd@"} {
		if _, err := lookupTemplate(file, name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestNewRejectsAmbiguousOrUnsafeInput(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"demo", "--template="}, {"demo", "--local="}, {"demo", "--repo="}, {"demo", "--repo", "foo", "--local", "."},
		{"demo", "--repo", "foo", "--branch", "main", "--ref", "tag"},
		{"../escape", "--local", "."},
		{"demo", "--repo", "https://user:private@example.org/layout"},
		{"demo", "--repo", "https://example.org/layout", "--ref", "a:b"},
		{"demo", "--repo", "https://example.org/layout?token=private"},
	} {
		cmd := newProjectCmd()
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs(args)
		_, err := cmd.ExecuteC()
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid arguments accepted or credentials exposed")
		}
	}
}

func TestDefaultGitTemplate(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData"} {
		t.Setenv(key, root)
	}
	const remote = "https://github.com/Martindeeepdark/go-start-layout-ddd.git"
	repo := filepath.Join(root, "template")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+filepath.ToSlash(repo)+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", remote)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	if err := os.MkdirAll(filepath.Join(repo, ".github", "workflows"), 0755); err != nil {
		t.Fatal(err)
	}
	const workflow = ".github/workflows/build.yml"
	for file, body := range map[string]string{"go.mod": "module go-start-layout-ddd\n", workflow: "name: delivery\n", "Dockerfile": "FROM scratch\n"} {
		if err := os.WriteFile(filepath.Join(repo, file), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-b", "main"}, {"add", "."}, {"-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-m", "template"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git: %v %s", err, out)
		}
	}
	cmd := newProjectCmd()
	cmd.SetArgs([]string{"orders", "--module", "example.org/orders"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"go.mod": "module example.org/orders", workflow: "name: delivery", "Dockerfile": "FROM scratch", ".go-start.yaml": remote} {
		data, err := os.ReadFile(filepath.Join("orders", file))
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("%s: %v %s", file, err, data)
		}
	}
	other, err := lookupTemplate("", "mvc@v1")
	if err != nil || other.Ref != "v1" || other.Repository != "https://github.com/Martindeeepdark/go-start-layout-mvc.git" {
		t.Fatal(other, err)
	}
	if _, err := lookupTemplate("", "kratos"); err == nil {
		t.Fatal("unexpected built-in template")
	}
	if _, err := lookupTemplate("missing.yaml", "ddd"); err == nil {
		t.Fatal("explicit catalog was ignored")
	}
}
