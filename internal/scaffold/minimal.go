package scaffold

import (
	"embed"
	"go/format"
	"strings"

	"github.com/Martindeeepdark/go-start/internal/iterate"
)

//go:embed minimal/*.tmpl
var starter embed.FS

func (p *Project) minimal(stage string) error {
	if err := p.write(stage, "go.mod", []byte("module "+p.Module+"\n\ngo 1.22\n"), 0644); err != nil {
		return err
	}
	for _, file := range []struct{ source, dest string }{
		{"main", "main.go"},
		{"handler", "internal/httpapi/hello/handler.go"},
		{"hello", "internal/httpapi/hello/greet_endpoint.go"},
		{"hello_test", "internal/httpapi/hello/greet_endpoint_test.go"},
		{"readme", "README.md"},
	} {
		data, err := starter.ReadFile("minimal/" + file.source + ".tmpl")
		if err != nil {
			return err
		}
		data = []byte(strings.ReplaceAll(string(data), "{{module}}", p.Module))
		if strings.HasSuffix(file.dest, ".go") {
			data, err = format.Source(data)
			if err != nil {
				return err
			}
		}
		if err = p.write(stage, file.dest, data, 0644); err != nil {
			return err
		}
	}
	routes, err := iterate.InitialIndex(p.Module, []iterate.Route{{Method: "POST", Path: "/hello", Group: "hello", Action: "Greet"}})
	if err != nil {
		return err
	}
	if err = p.write(stage, "internal/httpapi/routes_gen.go", routes, 0644); err != nil {
		return err
	}
	return p.writeMetadata(stage)
}
