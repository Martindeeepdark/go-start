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

permissions:
  contents: write

concurrency:
  group: publish-${{"{{"}} github.ref {{"}}"}}
  cancel-in-progress: false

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

  # 仅在 test 与 publish 均成功时回写 deploy 仓，防止把未推送成功的镜像写入集群
  bump-deploy:
    needs: publish
    if: github.event_name != 'pull_request'
    runs-on: ubuntu-latest
    steps:
      - name: Check DEPLOY_TOKEN
        id: tok
        env:
          DEPLOY_TOKEN: ${{"{{"}} secrets.DEPLOY_TOKEN {{"}}"}}
        run: |
          if [ -z "${DEPLOY_TOKEN}" ]; then
            echo "skip=true" >> "$GITHUB_OUTPUT"
            echo "::notice::DEPLOY_TOKEN 未配置，跳过部署仓回写"
          else
            echo "skip=false" >> "$GITHUB_OUTPUT"
          fi
      - name: Checkout deploy repo
        if: steps.tok.outputs.skip != 'true'
        uses: actions/checkout@v4
        with:
          repository: Martindeeepdark/deploy
          ref: main
          token: ${{"{{"}} secrets.DEPLOY_TOKEN {{"}}"}}
          path: deploy
      - name: Install kustomize
        if: steps.tok.outputs.skip != 'true'
        run: go install sigs.k8s.io/kustomize/kustomize/v5@v5.7.1
      - name: Pin overlay image tag
        if: steps.tok.outputs.skip != 'true'
        run: |
          cd "deploy/{{.ProjectName}}/apps/overlays/${NS}" || exit 0
          kustomize edit set image "{{.ProjectName}}=${REGISTRY}/martindeep-${NS}/{{.ProjectName}}:${TAG}"
      - name: Commit and push deploy repo
        if: steps.tok.outputs.skip != 'true'
        run: |
          cd deploy
          git config user.name "github-actions[bot]"
          git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
          git add -A
          if git diff --cached --quiet; then
            echo "部署仓无变化，跳过提交"
            exit 0
          fi
          git commit -m "ci({{.ProjectName}}/${NS}): bump {{.ProjectName}} to ${TAG}"
          for attempt in 1 2 3; do
            if git pull --rebase origin main && git push origin main; then
              exit 0
            fi
            echo "第 ${attempt} 次推送被拒，重试"
          done
          echo "部署仓推送失败" >&2
          exit 1

  # 无论成功或失败均发送飞书通知（各项目可独立配置不同群的 FEISHU_WEBHOOK）
  notify:
    needs: [test, publish, bump-deploy]
    if: always() && github.event_name != 'pull_request'
    runs-on: ubuntu-latest
    steps:
      - name: 推送飞书 CI 通知
        env:
          FEISHU_WEBHOOK: ${{"{{"}} secrets.FEISHU_WEBHOOK {{"}}"}}
        run: |
          if [ -z "$FEISHU_WEBHOOK" ]; then
            echo "::notice::FEISHU_WEBHOOK 未配置，跳过飞书通知"
            exit 0
          fi
          test_result="${{"{{"}} needs.test.result {{"}}"}}"
          publish_result="${{"{{"}} needs.publish.result {{"}}"}}"
          bump_result="${{"{{"}} needs.bump-deploy.result {{"}}"}}"
          if [ "$test_result" != "success" ] || { [ "$publish_result" != "success" ] && [ "$publish_result" != "skipped" ]; } || { [ "$bump_result" != "success" ] && [ "$bump_result" != "skipped" ]; }; then
            icon="❌"; label="失败"
          else
            icon="✅"; label="成功"
          fi
          text="${icon} [{{.ProjectName}}] CI 流水线${label} (${NS} 环境)
          提交 ${GITHUB_SHA:0:7} · 镜像 ${TAG}
          ${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID}"
          curl -fsSL -o /dev/null -X POST "$FEISHU_WEBHOOK" \
            -H 'Content-Type: application/json' \
            -d "$(jq -n --arg t "$text" '{msg_type:"text",content:{text:$t}}')"
