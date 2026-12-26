package openapi

import (
	"go/ast"
	"go/parser"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

func testSchemas(t *testing.T, src string) *schemas {
	t.Helper()
	expr, err := parser.ParseExpr(strings.ReplaceAll(src, "'", "`"))
	if err != nil {
		t.Fatal(err)
	}
	return &schemas{types: map[string]ast.Expr{"Item": expr}, definitions: map[string]*huma.Schema{}, inputs: map[string]bool{}}
}

func TestSharedDTO(t *testing.T) {
	b := testSchemas(t, `struct {
		ID uint64 'json:"id,string" binding:"required"'
		Optional int 'json:"optional,omitempty"'
		Tags []string 'json:"tags" binding:"omitempty,dive,required"'
		Index map[string]*Item 'json:"index"'
		Blob []byte 'json:"blob"'
		External uuid.UUID 'json:"external"'
	}`)
	for _, input := range []bool{true, false} {
		r, err := b.named("Item", input)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(r.Ref, "#/components/schemas/")
		s := b.definitions[name]
		want := []string{"id"}
		if !input {
			want = []string{"id", "tags", "index", "blob", "external"}
		}
		if !slices.Equal(s.Required, want) {
			t.Fatal(s.Required)
		}
		props := s.Properties
		if props["id"].Type != "string" || props["blob"].ContentEncoding != "base64" || props["external"].Extensions["x-go-type"] != "uuid.UUID" {
			t.Fatal(props)
		}
		if props["index"].AdditionalProperties.(*huma.Schema).AnyOf[0].Ref != r.Ref {
			t.Fatal("recursive reference changed direction")
		}
	}
	if len(b.definitions) != 2 {
		t.Fatal("request and response incorrectly share required fields")
	}
}

func TestInvalidDTO(t *testing.T) {
	for _, src := range []string{
		`struct{ ID uint 'json:"id"'; Other uint 'json:"id"' }`,
		`struct{ Name Unknown }`,
		`struct{ Embedded }`,
	} {
		if _, err := testSchemas(t, src).named("Item", true); err == nil {
			t.Fatalf("accepted %s", src)
		}
	}
}
