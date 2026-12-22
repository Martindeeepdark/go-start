name: Build & Deploy

on:
  push:
    branches: [ main ]
    tags: [ 'v*' ]
    paths-ignore:
      - 'docs/**'
      - '**.md'
      - '.github/**'
  pull_request:
    branches: [ main ]
  workflow_dispatch:
    inputs:
      environment:
        description: '目标环境'
        type: choice
        options: [ dev, test, prod ]
        default: dev

env:
  NS: ${{"{{"}} github.event_name == 'workflow_dispatch' && inputs.environment || (startsWith(github.ref, 'refs/tags/') && 'test' || 'dev') {{"}}"}}
  TAG: ${{"{{"}} startsWith(github.ref, 'refs/tags/') && github.ref_name || format('sha-{0}', github.sha) {{"}}"}}
  REGISTRY: crpi-9l667k73ul010x9p.cn-beijing.personal.cr.aliyuncs.com

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - name: Run tests
        run: go test ./...
      - name: Check OpenAPI drift
        run: |
          if [ -f cmd/openapi/main.go ] && [ -f docs/openapi.json ]; then
            go run ./cmd/openapi -out docs/openapi.json
            git diff --exit-code docs/openapi.json
          fi

  publish:
    needs: test
    if: github.event_name != 'pull_request'
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: docker/setup-buildx-action@v3
      - uses: docker/login-action@v3
        with:
          registry: ${{"{{"}} env.REGISTRY {{"}}"}}
          username: ${{"{{"}} secrets.ACR_USERNAME {{"}}"}}
          password: ${{"{{"}} secrets.ACR_PASSWORD {{"}}"}}
      - uses: docker/build-push-action@v6
        with:
          context: .
          platforms: linux/amd64
          provenance: false
          push: true
          tags: ${{"{{"}} env.REGISTRY {{"}}"}}/martindeep-${{"{{"}} env.NS {{"}}"}}/{{.ProjectName}}:${{"{{"}} env.TAG {{"}}"}}

  deploy-and-notify:
    needs: [test, publish]
    if: always() && github.event_name != 'pull_request'
    uses: Martindeeepdark/deploy/.github/workflows/reusable-bump-deploy.yml@main
    with:
      project: {{.ProjectName}}
      service: {{.ProjectName}}
      image: ${{"{{"}} env.REGISTRY {{"}}"}}/martindeep-${{"{{"}} env.NS {{"}}"}}/{{.ProjectName}}:${{"{{"}} env.TAG {{"}}"}}
      environment: ${{"{{"}} env.NS {{"}}"}}
      tag: ${{"{{"}} env.TAG {{"}}"}}
    secrets:
      DEPLOY_TOKEN: ${{"{{"}} secrets.DEPLOY_TOKEN {{"}}"}}
      FEISHU_WEBHOOK: ${{"{{"}} secrets.FEISHU_WEBHOOK {{"}}"}}
