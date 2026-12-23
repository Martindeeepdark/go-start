#!/usr/bin/env sh
# Install without changing shell profiles, proxy settings or Go's module cache policy.
set -eu
command -v go >/dev/null 2>&1 || { echo 'Install Go 1.24+ from https://go.dev/dl/' >&2; exit 1; }
version="${GO_START_VERSION:-main}"
go install "github.com/Martindeeepdark/go-start/cmd/go-start@$version"
bin=$(go env GOBIN)
if [ -z "$bin" ]; then
  go_path=$(go env GOPATH)
  bin="${go_path%%:*}/bin"
fi
"$bin/go-start" --version
case ":$PATH:" in
  *":$bin:"*) ;;
  *) printf 'Add this directory to PATH: %s\n' "$bin" ;;
esac
echo 'Try: go-start new hello -t minimal'
