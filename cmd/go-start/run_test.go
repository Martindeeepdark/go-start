package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeEntryFile(t *testing.T, file, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverCommandEntry(t *testing.T) {
	t.Chdir(t.TempDir())
	const main = "package main\nfunc main() {}\n"
	writeEntryFile(t, "go.mod", "module example.test/worker\n")
	writeEntryFile(t, "cmd/example/worker.go", main)
	writeEntryFile(t, "cmd/server/main.go", "//go:build ignore\n\n"+main)
	writeEntryFile(t, "cmd/nested/go.mod", "module example.test/nested\n")
	writeEntryFile(t, "cmd/nested/main.go", main)
	writeEntryFile(t, "cmd/library/main.go", "package library\n")
	writeEntryFile(t, "cmd/test/only_test.go", main)
	writeEntryFile(t, "cmd/helper/main.go", "package main\ntype T int\nfunc (T) main() {}\n")
	writeEntryFile(t, "cmd/deep/sub/main.go", main)
	otherOS := "windows"
	if runtime.GOOS == otherOS {
		otherOS = "linux"
	}
	writeEntryFile(t, "cmd/other/main_"+otherOS+".go", main)
	if got, err := entrypoint("."); err != nil || got != "./cmd/example" {
		t.Fatal(got, err)
	}
	if out := exercise(t, newDoctorCmd(), true); !strings.Contains(out, "./cmd/example") {
		t.Fatal(out)
	}

	writeEntryFile(t, "cmd/server/main.go", main)
	if got, err := entrypoint("."); err != nil || got != "./cmd/server" {
		t.Fatal(got, err)
	}
	writeEntryFile(t, "cmd/go.mod", "module example.test/commands\n")
	if got, err := entrypoint("."); err == nil || got != "" {
		t.Fatal(got, err)
	}
}

func TestAmbiguousCommandEntries(t *testing.T) {
	t.Chdir(t.TempDir())
	writeEntryFile(t, "go.mod", "module example.test/tools\n")
	for _, name := range []string{"worker", "api"} {
		writeEntryFile(t, "cmd/"+name+"/main.go", "package main\nfunc main() {}\n")
	}
	for _, out := range []string{
		exercise(t, newDoctorCmd(), true),
		exercise(t, newRunCmd(), false),
	} {
		api := strings.Index(out, "--entry ./cmd/api")
		worker := strings.Index(out, "--entry ./cmd/worker")
		if api < 0 || worker <= api {
			t.Fatal(out)
		}
	}
}
