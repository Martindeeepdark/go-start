package scaffold

import (
	"archive/zip"
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"gopkg.in/yaml.v3"
)

const metadata = ".go-start.yaml"

type Options struct {
	Source          Source
	Local           string
	Module          string
	Offline, DryRun bool
}

type Project struct {
	Version  int      `yaml:"version" json:"version"`
	Template Source   `yaml:"template" json:"template"`
	Module   string   `yaml:"-" json:"module"`
	Files    []string `yaml:"-" json:"files,omitempty"`
	DryRun   bool     `yaml:"-" json:"dry_run,omitempty"`
}

// New renders a single Go module in a sibling directory before publishing it.
func New(ctx context.Context, dest string, opts Options) (*Project, error) {
	if err := module.CheckImportPath(opts.Module); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("目标已存在，未覆盖 %s", dest)
	}
	p := &Project{Version: 1, Template: opts.Source, Module: opts.Module, DryRun: opts.DryRun}
	var tree fs.FS
	var localRoot string
	if opts.Source.Name == "minimal" && opts.Source.Repository == "" && opts.Local == "" {
		if opts.Source.Ref != "" || opts.Source.Path != "" {
			return nil, fmt.Errorf("内置 minimal 模板不使用 Git 引用或子目录")
		}
	} else if opts.Local != "" {
		if p.Template.Repository != "" || opts.Offline || p.Template.Ref != "" {
			return nil, fmt.Errorf("本地目录不能同时指定 Git 参数")
		}
		root, err := filepath.Abs(opts.Local)
		if err != nil {
			return nil, err
		}
		localRoot, err = filepath.EvalSymlinks(root)
		if err != nil {
			return nil, err
		}
		tree = os.DirFS(localRoot)
		p.Template.Name = filepath.Base(localRoot)
	} else {
		tmp, err := os.MkdirTemp("", "go-start-archive-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		filename := filepath.Join(tmp, "template.zip")
		if err := p.Template.snapshot(ctx, opts.Offline, filename); err != nil {
			return nil, err
		}
		archive, err := zip.OpenReader(filename)
		if err != nil {
			return nil, err
		}
		defer archive.Close()
		tree = archive
	}
	tree, err := subdir(tree, p.Template.Path)
	if err != nil {
		return nil, err
	}
	if localRoot != "" {
		parent, err := filepath.Abs(filepath.Dir(dest))
		if err != nil {
			return nil, err
		}
		parent, err = filepath.EvalSymlinks(parent)
		if err != nil {
			return nil, err
		}
		if rel, err := filepath.Rel(filepath.Join(localRoot, filepath.FromSlash(p.Template.Path)), parent); err == nil && filepath.IsLocal(rel) {
			return nil, fmt.Errorf("不能在模板目录内创建项目")
		}
	}
	var stage string
	if !opts.DryRun {
		stage, err = os.MkdirTemp(filepath.Dir(dest), ".go-start-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(stage)
	}
	if tree == nil {
		err = p.minimal(stage)
	} else {
		err = p.render(ctx, tree, stage)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !opts.DryRun {
		if err := os.Rename(stage, dest); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (p *Project) render(ctx context.Context, tree fs.FS, stage string) error {
	// Inspect the directory entry before opening go.mod (including local symlinks).
	entries, err := fs.ReadDir(tree, ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == "go.mod" && !e.Type().IsRegular() {
			return fmt.Errorf("go.mod 必须为普通文件")
		}
	}
	data, err := fs.ReadFile(tree, "go.mod")
	if err != nil {
		return fmt.Errorf("模板需要 go.mod: %w", err)
	}
	mod, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return err
	}
	if mod.Module == nil {
		return fmt.Errorf("go.mod 缺少 module 声明")
	}
	old := mod.Module.Mod.Path
	if err := mod.AddModuleStmt(p.Module); err != nil {
		return err
	}
	err = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		base := d.Name()
		if strings.EqualFold(base, ".git") || base == ".idea" || base == ".DS_Store" || name == metadata ||
			(base == ".env" || strings.HasPrefix(base, ".env.")) && base != ".env.example" && base != ".env.sample" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("不支持链接或特殊文件 %s", name)
		}
		if base == "go.mod" && name != "go.mod" {
			return fmt.Errorf("发现嵌套模块 %s，请用 --path 选择单个模板", name)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		switch {
		case name == "go.mod":
			b, err = mod.Format()
		case strings.HasSuffix(name, ".go"):
			b, err = rewriteImports(name, b, old, p.Module)
		case strings.HasSuffix(name, ".proto"):
			b = goPackage.ReplaceAllFunc(b, func(line []byte) []byte {
				parts := goPackage.FindSubmatch(line)
				return []byte(string(parts[1]) + renamePath(string(parts[2]), old, p.Module))
			})
		}
		if err != nil {
			return err
		}
		return p.write(stage, name, b, info.Mode())
	})
	if err != nil {
		return err
	}
	return p.writeMetadata(stage)
}

func (p *Project) write(stage, name string, content []byte, mode fs.FileMode) error {
	p.Files = append(p.Files, name)
	if p.DryRun {
		return nil
	}
	local, err := filepath.Localize(name)
	if err != nil {
		return err
	}
	path := filepath.Join(stage, local)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := file.Write(content); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
func (p *Project) writeMetadata(stage string) error {
	b, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	return p.write(stage, metadata, b, 0644)
}

var goPackage = regexp.MustCompile(`(?m)^([ \t]*option[ \t]+go_package[ \t]*=[ \t]*["'])([^"';]+)`)

func renamePath(path, old, next string) string {
	if path == old || strings.HasPrefix(path, old+"/") {
		return next + path[len(old):]
	}
	return path
}

// Replace import literals only. Preserve comments, strings, aliases and original formatting.
func rewriteImports(name string, b []byte, old, next string) ([]byte, error) {
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, name, b, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var out []byte
	start := 0
	for _, imp := range f.Imports {
		literal := imp.Path
		path, err := strconv.Unquote(literal.Value)
		if err != nil {
			return nil, err
		}
		if newPath := renamePath(path, old, next); newPath != path {
			out = append(out, b[start:set.PositionFor(literal.Pos(), false).Offset]...)
			out = strconv.AppendQuote(out, newPath)
			start = set.PositionFor(literal.End(), false).Offset
		}
	}
	if start == 0 {
		return b, nil
	}
	return append(out, b[start:]...), nil
}

func Inspect(dir string) (*Project, error) {
	data, err := os.ReadFile(filepath.Join(dir, metadata))
	if err != nil {
		return nil, err
	}
	var p Project
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if p.Version != 1 {
		return nil, fmt.Errorf("不支持的项目元数据版本 %d", p.Version)
	}
	data, err = os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return nil, err
	}
	p.Module = modfile.ModulePath(data)
	if p.Module == "" {
		return nil, fmt.Errorf("go.mod 缺少 module 声明")
	}
	return &p, nil
}
