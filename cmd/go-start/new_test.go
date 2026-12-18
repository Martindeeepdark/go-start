package main

import (
	"bytes"
	"encoding/json"
	"os"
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
		{"demo"}, {"demo", "--repo", "foo", "--local", "."},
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
