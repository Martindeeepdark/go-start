// Package httpx embeds the tested response implementation for generated modules.
package httpx

import (
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed response/core.go
var Core string

//go:embed response/response.go
var ginAdapter string

func WriteGin(root string) error {
	dir := filepath.Join(root, "pkg", "httpx", "response")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for path, src := range map[string]string{"core.go": Core, "response.go": ginAdapter} {
		f, err := os.OpenFile(filepath.Join(dir, path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = f.WriteString(src)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
