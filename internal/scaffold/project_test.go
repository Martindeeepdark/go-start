package scaffold

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, dir, path, body string) {
	t.Helper()
	dst := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLocalTemplate(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "templates"), filepath.Join(root, "result")
	put(t, src, "ddd/go.mod", "module example.net/foo\n\ngo 1.24.0\n")
	put(t, src, "ddd/internal/order/order.go", "package order\nconst Name = \"order\"\n")
	put(t, src, "ddd/main.go", `package main
import aliased "example.net/foo/internal/order"
func main(){println(aliased.Name,"example.net/foo")}
`)
	put(t, src, "ddd/item.proto", `option go_package = "example.net/foo/api;v1";`)
	put(t, src, "ddd/.git/config", "internal")
	put(t, src, "ddd/.env", "secret")
	put(t, src, "ddd/.env.example", "EXAMPLE=1")
	put(t, src, "ddd/.go-start.yaml", "old: true")
	const config = "sources: [mysql, mysql_replica, postgres, mongodb, elasticsearch]\n"
	put(t, src, "ddd/config.yaml", config)
	opts := Options{Local: src, Source: Source{Path: "ddd"}, Module: "example.com/order", DryRun: true}
	plan, err := New(t.Context(), dst, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("preview created output")
	}
	opts.DryRun = false
	p, err := New(t.Context(), dst, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Files, plan.Files) || len(p.Files) != 7 {
		t.Fatalf("unexpected files: %v", p.Files)
	}
	if read(t, dst, "config.yaml") != config || read(t, dst, ".env.example") != "EXAMPLE=1" {
		t.Fatal("runtime config changed")
	}
	for _, name := range []string{".env", ".git"} {
		if _, err := os.Stat(filepath.Join(dst, name)); !os.IsNotExist(err) {
			t.Fatalf("copied %s", name)
		}
	}
	meta := read(t, dst, metadata)
	if strings.Contains(meta, "mysql") || strings.Contains(meta, root) || strings.Contains(meta, "old:") {
		t.Fatal(meta)
	}
	if got := read(t, dst, "item.proto"); got != `option go_package = "example.com/order/api;v1";` {
		t.Fatal(got)
	}
	if !strings.Contains(read(t, dst, "main.go"), `aliased.Name,"example.net/foo"`) {
		t.Fatal("changed string literal")
	}
	if !strings.Contains(read(t, src, "ddd/main.go"), "example.net/foo/internal/") {
		t.Fatal("changed source")
	}
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dst
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated project: %v: %s", err, out)
	}
	put(t, dst, "main.go", "user edits")
	if _, err := New(t.Context(), dst, opts); err == nil || read(t, dst, "main.go") != "user edits" {
		t.Fatal("must protect existing destination")
	}
	put(t, dst, "go.mod", "module example.com/renamed\n")
	info, err := Inspect(dst)
	if err != nil || info.Module != "example.com/renamed" || info.Template.Path != "ddd" {
		t.Fatalf("inspect: %+v %v", info, err)
	}
}

func TestRewriteImports(t *testing.T) {
	src := []byte("package demo\nimport (\n. \"old\"\n_ `old/api`\nother \"older/api\"\n)\n// old/api\n")
	expected := bytes.Replace(src, []byte(`"old"`), []byte(`"new"`), 1)
	expected = bytes.Replace(expected, []byte("`old/api`"), []byte(`"new/api"`), 1)
	got, err := rewriteImports("demo.go", src, "old", "new")
	if err != nil || !bytes.Equal(got, expected) {
		t.Fatalf("%v: %s", err, got)
	}
}

func TestRejectInvalidTemplate(t *testing.T) {
	for _, name := range []string{"missing", "nested", "traversal", "symlink", "bad-import", "invalid-module", "recursive", "canceled"} {
		t.Run(name, func(t *testing.T) {
			src := t.TempDir()
			parent := t.TempDir()
			opts := Options{Local: src, Module: "test-api"}
			if name != "missing" {
				put(t, src, "go.mod", "module sample\n")
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch name {
			case "nested":
				put(t, src, "another/go.mod", "module sample\n")
			case "traversal":
				opts.Source.Path = "../other"
			case "symlink":
				if runtime.GOOS == "windows" {
					t.Skip("symlink privilege required")
				}
				if err := os.Symlink(parent, filepath.Join(src, "link")); err != nil {
					t.Fatal(err)
				}
			case "bad-import":
				put(t, src, "z.go", "package\n")
			case "invalid-module":
				opts.Module = "bad module"
			case "recursive":
				opts.Local = parent
				put(t, parent, "go.mod", "module sample\n")
			case "canceled":
				cancel()
			}
			if _, err := New(ctx, filepath.Join(parent, "dest"), opts); err == nil {
				t.Fatal("expected error")
			}
			entries, err := os.ReadDir(parent)
			if err != nil || len(entries) > 0 && name != "recursive" {
				t.Fatalf("leftover staging files: %v %v", entries, err)
			}
		})
	}
}

func TestGitRefAndCache(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	repo := t.TempDir()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)
	t.Setenv("LocalAppData", cache)
	const remote = "https://example.invalid/template.git"
	// Use real Git transport and a local fixture, without network access.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+filepath.ToSlash(repo)+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", remote)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	git("config", "user.email", "test@example.invalid")
	git("config", "user.name", "test")
	put(t, repo, "layout/go.mod", "module example.org/demo\n")
	put(t, repo, "layout/feature", "one")
	git("add", ".")
	git("commit", "-m", "one")
	git("tag", "-a", "v1.0.0", "-m", "first")
	first := git("rev-parse", "HEAD")
	render := func(ref string, offline bool, want, sha string) {
		t.Helper()
		dst := filepath.Join(t.TempDir(), "dest")
		opts := Options{Module: "svc", Source: Source{Repository: remote, Ref: ref, Path: "layout"}, Offline: offline}
		p, err := New(t.Context(), dst, opts)
		if err != nil {
			t.Fatal(err)
		}
		if p.Template.Commit != sha || read(t, dst, "feature") != want {
			t.Fatalf("%+v", p)
		}
	}
	render("main", false, "one", first)
	put(t, repo, "layout/feature", "two")
	git("commit", "-am", "two")
	second := git("rev-parse", "HEAD")
	render("main", true, "one", first)
	render("main", false, "two", second)
	render("", false, "two", second)
	render("v1.0.0", false, "one", first)
	render(first, false, "one", first)
	t.Setenv("GIT_ALLOW_PROTOCOL", "")
	render("v1.0.0", true, "one", first)
	if _, err := New(t.Context(), filepath.Join(t.TempDir(), "dst"), Options{Source: Source{Repository: remote, Ref: "missing"}, Module: "svc", Offline: true}); err == nil {
		t.Fatal("offline cache miss must fail")
	}
}
