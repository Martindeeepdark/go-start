# 部署接入

从业务仓根目录执行。先同步独立的 GitOps 仓库，默认读取 ../deploy，也可用 --repo 指定路径或设置 GO_START_DEPLOY_DIR。所有命令都从这份本地副本读取模板，需安装 kustomize 或 kubectl。init 不会创建云资源、提交代码或访问集群。

## 首次生成

```bash
export GO_START_DEPLOY_DIR="$HOME/projects/deploy"
go-start deploy init --project shop --service orders --profile ddd --env dev --ingress --dry-run
go-start deploy init --project shop --service orders --profile ddd --env dev --ingress
go-start deploy doctor
go-start deploy doctor --remote
go-start deploy pr --dry-run
go-start deploy pr
```

初始标签默认为业务仓 sha-<HEAD>。可通过 --tag 指定已存在的镜像，禁止 latest。--env dev,test,prod 会在每个环境使用同一初始标签，请确认各目标镜像仓已推送对应版本。默认仅 dev。每个项目的 base 被全部环境共享，向已有项目追加服务时须显式选中所有已有环境。旧服务的镜像固定值会保留，新增环境不会猜测其他服务的镜像。

- init 渲染临时副本，验证后才写入 <项目>/apps/base 和 overlays/<环境>。生成的 .go-start-deploy.yaml 保存在业务侧，记录参数，供 doctor 和 pr 重用。重复运行时拒绝覆盖不同的服务清单或配置。已有手写服务可按下面示例建立本地参数后单独运行 doctor。
- doctor 检查本地 Dockerfile、Kustomize 渲染、镜像匹配、命名空间、Service、探针和跨环境 Ingress。--remote 额外使用 docker manifest inspect 验证镜像可读性，并通过 gh 检查业务仓与 Actions Secret 名称 ACR_USERNAME、ACR_PASSWORD、DEPLOY_TOKEN。不会读取密钥值或验证集群状态。
- pr --dry-run 只列出候选文件。pr 使用已登录的 GitHub CLI 和 Git，在临时目录重新克隆 GitHub origin 的 main，按相同参数生成并逐文件比对，仅提交生成范围内的差异。只创建分支和 PR，不会合并。若远端已前进，先同步部署仓并重新核对预览。务必先检查目标环境中的配置与镜像凭据。

```yaml
project: shop
service: orders
profile: ddd
environments: [dev]
tag: sha-1234
port: 8010
health: /health
ingress: true
```

## 独立部署仓契约

templates/service/defaults.yaml 包含 registry、prefix、pullSecret、domain 和 profiles。以下为最小示例，完整模板由部署仓维护。

```yaml
registry: registry.example.org
prefix: team-
pullSecret: registry-key
domain: example.org
profiles:
  ddd: {port: 8010, health: /health, config: /app/configs/config.docker.yaml}
  mvc: {port: 8080, health: /health, config: /app/config.yaml}
  api: {port: 8080, health: /healthz}
  worker: {port: 8081, health: /healthz}
  web: {port: 80, health: /}
```

同目录的 workload.yaml.tmpl 用 Go text/template 输出 Deployment 和 Service，worker 只输出 Deployment。ingress.yaml.tmpl 仅在 --ingress 时渲染。变量包括 .Service、.Project、.Profile、.Port、.Health、.PullSecret、.Config、.Domain 和 .Env（仅环境模板）。Deployment、容器和镜像占位名均取服务名。探针路径和端口可用 --health 与 --port 覆盖，应用配置也需匹配。环境域名为 <环境>-<服务>.<domain>。

配置 Actions Variables 时用 doctor 显示的 IMAGE_REGISTRY、IMAGE_NAMESPACE_PREFIX、IMAGE_NAME 和 DEPLOY_PROJECT。首次接入可先构建并推送镜像，待清单合并后再设置 DEPLOY_REPOSITORY 和 DEPLOY_TOKEN 启用回写。发布默认从 <registry>/<prefix>dev 拉取 base-go:1.25、base-alpine:3.21，或用 GO_IMAGE 与 RUNTIME_IMAGE 覆盖。CI_WEBHOOK 与 FEISHU_WEBHOOK 按需配置。
