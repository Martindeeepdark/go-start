package iterate

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

const codeDir = "internal/errcode"
const common = "github.com/Martindeeepdark/go-common"

type BusinessCode struct {
	Name string `json:"name"`
	Code int32  `json:"code"`
	File string `json:"file"`
}

func validateCode(code int32) error {
	switch code {
	case 10001, 10002, 10003, 10004, 10005, 10006, 10008, 20001, 20002, 20003:
		return fmt.Errorf("错误码 %d 为通用响应保留", code)
	}
	if code <= 0 || (code >= 100 && code <= 599) {
		return fmt.Errorf("业务码必须是正整数，且不得占用 HTTP 状态码范围")
	}
	return nil
}

// One literal constant per generated file keeps merge conflicts local. The
// scanner also checks hand-written integer literals in the same package.
func BusinessCodes() ([]BusinessCode, error) {
	codes := []BusinessCode{}
	entries, err := os.ReadDir(codeDir)
	if errors.Is(err, fs.ErrNotExist) {
		return codes, nil
	}
	if err != nil {
		return nil, err
	}
	byName := map[string]string{}
	byCode := map[int32]string{}
	for _, d := range entries {
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			continue
		}
		path := codeDir + "/" + d.Name()
		b, err := read(path)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, b, 0)
		if err != nil {
			return nil, err
		}
		start := len(codes)
		for _, decl := range f.Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, spec := range g.Specs {
				v := spec.(*ast.ValueSpec)
				for i, value := range v.Values {
					n, ok := value.(*ast.BasicLit)
					if !ok || n.Kind != token.INT || i >= len(v.Names) {
						continue
					}
					num, err := strconv.ParseInt(n.Value, 0, 32)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", path, err)
					}
					c := BusinessCode{v.Names[i].Name, int32(num), path}
					if err = validateCode(c.Code); err != nil {
						return nil, fmt.Errorf("%s: %w", path, err)
					}
					if old := byCode[c.Code]; old != "" {
						return nil, fmt.Errorf("业务码 %d 重复 (%s, %s)", c.Code, old, path)
					}
					if old := byName[c.Name]; old != "" {
						return nil, fmt.Errorf("业务码名称 %s 重复 (%s, %s)", c.Name, old, path)
					}
					byCode[c.Code], byName[c.Name] = path, path
					codes = append(codes, c)
				}
			}
		}
		if strings.HasSuffix(path, "_code.go") && len(codes) != start+1 {
			return nil, fmt.Errorf("%s 应定义一个整数常量业务码", path)
		}
	}
	return codes, nil
}

func MakeError(name string, code int32, message string) (Plan, error) {
	if _, err := modulePath(); err != nil {
		return nil, err
	}
	group, slug, _ := strings.Cut(name, "/")
	if !nameRE.MatchString(group) || !nameRE.MatchString(slug) || strings.TrimSpace(message) == "" {
		return nil, fmt.Errorf("请指定领域/错误名和公开错误消息")
	}
	if err := validateCode(code); err != nil {
		return nil, err
	}
	path := codeDir + "/" + group + "_" + slug + "_code.go"
	ident := exported(group) + exported(slug)
	codes, err := BusinessCodes()
	if err != nil {
		return nil, err
	}
	for _, old := range codes {
		if old.Code == code || old.Name == ident {
			return nil, fmt.Errorf("%s 已定义 %s=%d", old.File, old.Name, old.Code)
		}
	}
	mod, err := read("go.mod")
	if err != nil {
		return nil, err
	}
	m, err := modfile.ParseLax("go.mod", mod, nil)
	if err != nil {
		return nil, err
	}
	useCommon := false
	for _, req := range m.Require {
		if req.Mod.Path == common && !req.Indirect {
			useCommon = true
		}
	}
	p := Plan{}
	var src string
	if useCommon {
		src = fmt.Sprintf(`package errcode

import "%[1]s/errorx"

const %[2]s = %[3]d

func init() { errorx.Register(%[2]s,%[4]q,errorx.WithAffectStability(false)) }

func New%[2]s() error { return errorx.New(%[2]s) }
`, common, ident, code, message)
	} else {
		const helper = codeDir + "/business.go"
		if _, e := read(helper); errors.Is(e, fs.ErrNotExist) {
			if e = p.create(helper, []byte(nativeError)); e != nil {
				return nil, e
			}
		} else if e != nil {
			return nil, e
		}
		src = fmt.Sprintf(`package errcode

const %[1]s = %[2]d
func New%[1]s() error {return &businessError{%[1]s,%[3]q}}
`, ident, code, message)
	}
	if err = p.create(path, []byte(src)); err != nil {
		return nil, err
	}
	return p, nil
}

const nativeError = `package errcode

type businessError struct{code int32;msg string}
func (e *businessError) Error()string{return e.msg}
func (e *businessError) Code()int32{return e.code}
func (e *businessError) Msg()string{return e.msg}
func (e *businessError) IsAffectStability()bool{return false}
`
