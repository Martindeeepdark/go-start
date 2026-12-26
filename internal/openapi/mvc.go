// Package openapi describes the JSON contracts of native MVC actions without
// compiling, importing, or executing code from the target application.
package openapi

import (
	"fmt"

	"github.com/Martindeeepdark/go-start/internal/iterate"
	"github.com/danielgtaylor/huma/v2"
)

const errorSchema = "go-start.Error"

// AddMVC enriches the inventory after AddOperation. Huma's runtime hooks
// would otherwise add a $schema field that Gin never sends.
func AddMVC(api *huma.OpenAPI, routes []iterate.Route) error {
	contracts, types, err := iterate.MVCContracts(routes)
	if err != nil || len(contracts) == 0 {
		return err
	}
	b := schemas{types: types, definitions: api.Components.Schemas.Map(), inputs: map[string]bool{}}
	one := float64(1)
	b.definitions[errorSchema] = envelope(&huma.Schema{Type: "integer", Minimum: &one}, &huma.Schema{Type: "null"})
	for _, r := range routes {
		c, ok := contracts[r.Path]
		if !ok {
			continue
		}
		op := api.Paths[r.Path].Post
		if err := b.describe(op, c, r.Pending); err != nil {
			return fmt.Errorf("%s: %w", r.Path, err)
		}
	}
	return nil
}

func (b *schemas) describe(op *huma.Operation, c iterate.MVCContract, pending bool) error {
	request, err := b.named(c.Request, true)
	if err != nil {
		return err
	}
	op.RequestBody = &huma.RequestBody{Required: true, Content: jsonContent(request)}

	// Invalid arguments and business failures can both return HTTP 200.
	failure := ref(errorSchema)
	op.Responses["500"] = &huma.Response{Description: "Internal error", Content: jsonContent(failure)}
	if pending {
		op.Responses["200"] = &huma.Response{Description: "Invalid request", Content: jsonContent(failure)}
		op.Responses["501"] = &huma.Response{Description: "Action not implemented", Content: jsonContent(failure)}
		return nil
	}

	data := &huma.Schema{Type: "null"}
	if c.Response != "" {
		data, err = b.named(c.Response, false)
		if err != nil {
			return err
		}
	}
	success := envelope(&huma.Schema{Type: "integer", Enum: []any{0}}, data)
	op.Responses["200"] = &huma.Response{
		Description: "Success (code 0) or business error",
		Content:     jsonContent(&huma.Schema{OneOf: []*huma.Schema{success, failure}}),
	}
	return nil
}

func jsonContent(schema *huma.Schema) map[string]*huma.MediaType {
	return map[string]*huma.MediaType{"application/json": {Schema: schema}}
}

func envelope(code, data *huma.Schema) *huma.Schema {
	return &huma.Schema{Type: "object", Required: []string{"code", "message", "data", "trace_id"},
		Properties: map[string]*huma.Schema{
			"code": code, "message": {Type: "string"}, "data": data, "trace_id": {Type: "string"},
		}}
}
