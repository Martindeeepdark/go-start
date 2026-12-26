package openapi

import (
	"fmt"
	"go/ast"
	"go/types"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// A type used in both directions can have different required fields. Binding
// controls input, while encoding/json controls presence on output.
type schemas struct {
	types       map[string]ast.Expr
	definitions map[string]*huma.Schema
	inputs      map[string]bool
}

func ref(name string) *huma.Schema { return &huma.Schema{Ref: "#/components/schemas/" + name} }

func (b *schemas) named(name string, input bool) (*huma.Schema, error) {
	expr := b.types[name]
	if expr == nil {
		return nil, fmt.Errorf("internal/dto 中缺少类型 %s", name)
	}
	key := name
	if prev, seen := b.inputs[name]; seen && prev != input {
		if input {
			key += ".Input"
		} else {
			key += ".Output"
		}
	}
	if _, ok := b.definitions[key]; !ok {
		// Reserve the key before descending into possibly recursive structs.
		b.definitions[key] = nil
		b.inputs[key] = input
		s, err := b.schema(expr, input)
		if err != nil {
			return nil, err
		}
		b.definitions[key] = s
	}
	return ref(key), nil
}

func (b *schemas) schema(expr ast.Expr, input bool) (*huma.Schema, error) {
	switch x := expr.(type) {
	case *ast.Ident:
		if b.types[x.Name] != nil {
			return b.named(x.Name, input)
		}
		switch x.Name {
		case "bool":
			return &huma.Schema{Type: "boolean"}, nil
		case "string":
			return &huma.Schema{Type: "string"}, nil
		case "int", "int8", "int16", "int32", "int64", "rune":
			return &huma.Schema{Type: "integer"}, nil
		case "uint", "uint8", "uint16", "uint32", "uint64", "byte", "uintptr":
			zero := float64(0)
			return &huma.Schema{Type: "integer", Minimum: &zero}, nil
		case "float32", "float64":
			return &huma.Schema{Type: "number"}, nil
		case "any":
			return &huma.Schema{}, nil
		default:
			return b.named(x.Name, input)
		}
	case *ast.StructType:
		return b.object(x, input)
	case *ast.StarExpr:
		elem, err := b.schema(x.X, input)
		if err != nil {
			return nil, err
		}
		return &huma.Schema{AnyOf: []*huma.Schema{elem, {Type: "null"}}}, nil
	case *ast.ArrayType:
		if x.Len == nil && (fmt.Sprint(x.Elt) == "byte" || fmt.Sprint(x.Elt) == "uint8") {
			return &huma.Schema{Type: "string", ContentEncoding: "base64", Nullable: true}, nil
		}
		elem, err := b.schema(x.Elt, input)
		if err != nil {
			return nil, err
		}
		s := &huma.Schema{Type: "array", Items: elem, Nullable: x.Len == nil}
		if x.Len != nil {
			if n, err := strconv.Atoi(types.ExprString(x.Len)); err == nil {
				s.MinItems = &n
				s.MaxItems = &n
			}
		}
		return s, nil
	case *ast.MapType:
		value, err := b.schema(x.Value, input)
		if err != nil {
			return nil, err
		}
		return &huma.Schema{Type: "object", AdditionalProperties: value, Nullable: true}, nil
	case *ast.SelectorExpr:
		if types.ExprString(x) == "time.Time" {
			return &huma.Schema{Type: "string", Format: "date-time"}, nil
		}
	}
	// Preserve the Go spelling for external types. Their wire format cannot
	// be determined without loading the imported package or a custom codec.
	return &huma.Schema{Extensions: map[string]any{"x-go-type": types.ExprString(expr)}}, nil
}

func (b *schemas) object(x *ast.StructType, input bool) (*huma.Schema, error) {
	s := &huma.Schema{Type: "object", Properties: map[string]*huma.Schema{}}
	for _, f := range x.Fields.List {
		var tag reflect.StructTag
		if f.Tag != nil {
			raw, err := strconv.Unquote(f.Tag.Value)
			if err != nil {
				return nil, err
			}
			tag = reflect.StructTag(raw)
		}
		if tag.Get("json") == "-" {
			continue
		}
		parts := strings.Split(tag.Get("json"), ",")
		if len(f.Names) == 0 {
			return nil, fmt.Errorf("匿名嵌入字段 %s 需要项目自定义 cmd/openapi 导出器", types.ExprString(f.Type))
		}
		for _, id := range f.Names {
			if !id.IsExported() {
				continue
			}
			key := parts[0]
			if key == "" {
				key = id.Name
			}
			if _, exists := s.Properties[key]; exists {
				return nil, fmt.Errorf("JSON 字段重名 %q", key)
			}
			prop, err := b.schema(f.Type, input)
			if err != nil {
				return nil, err
			}
			if slices.Contains(parts[1:], "string") {
				prop = &huma.Schema{Type: "string"}
			}
			required := !slices.Contains(parts[1:], "omitempty") && !slices.Contains(parts[1:], "omitzero")
			if input {
				binding := tag.Get("binding")
				rules, _, _ := strings.Cut(","+binding+",", ",dive,")
				required = slices.Contains(strings.Split(rules, ","), "required")
				if binding != "" {
					if prop.Extensions == nil {
						prop.Extensions = map[string]any{}
					}
					prop.Extensions["x-gin-binding"] = binding
				}
			}
			if required {
				s.Required = append(s.Required, key)
			}
			prop.Description = tag.Get("doc")
			s.Properties[key] = prop
		}
	}
	return s, nil
}
