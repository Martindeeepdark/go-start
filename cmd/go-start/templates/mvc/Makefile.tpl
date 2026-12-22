.PHONY: run build test openapi openapi-check

run:
	go run ./cmd/server

build:
	go build -o bin/{{.ProjectName}} ./cmd/server

test:
	go test ./...

openapi:
	go run ./cmd/openapi -out docs/openapi.json

openapi-check: openapi
	git diff --exit-code docs/openapi.json
