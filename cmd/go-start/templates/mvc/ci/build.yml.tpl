name: Go service
on:
  push:
    branches: [main]
    tags: ['v*']
  pull_request:
    branches: [main]
  workflow_dispatch:
    inputs:
      target:
        type: choice
        options: [dev, test, prod]
        default: dev
permissions:
  contents: read
jobs:
  service:
    uses: Martindeeepdark/go-start-layout-mvc/.github/workflows/build.yml@fd070c5b2d685e9f480a4932650c72031fffc8a0
    with:
      dockerfile: Dockerfile
      target: ${{"{{"}} inputs.target || '' {{"}}"}}
    secrets:
      ACR_USERNAME: ${{"{{"}} secrets.ACR_USERNAME {{"}}"}}
      ACR_PASSWORD: ${{"{{"}} secrets.ACR_PASSWORD {{"}}"}}
      DEPLOY_TOKEN: ${{"{{"}} secrets.DEPLOY_TOKEN {{"}}"}}
      CI_WEBHOOK: ${{"{{"}} secrets.CI_WEBHOOK {{"}}"}}
      FEISHU_WEBHOOK: ${{"{{"}} secrets.FEISHU_WEBHOOK {{"}}"}}
