#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOOS="${1:-linux}" GOARCH=arm64
case "$GOOS" in linux|darwin) ;; *) echo "Expected linux or darwin" >&2; exit 2;; esac
version=${VERSION:-v1.19.36-tsubasa.1}
case "$version" in *[!a-zA-Z0-9.+-]*) echo 'Invalid version' >&2; exit 2;; esac
mkdir -p bin
target=bin/mihomo-tsubasa-$GOOS-$GOARCH
go build -mod=readonly -trimpath -tags with_gvisor \
  -ldflags "-s -w -X github.com/metacubex/mihomo/constant.Version=$version -X github.com/metacubex/mihomo/constant.BuildTime=$(date -u +%FT%TZ)" \
  -o "$target" .
shasum -a 256 "$target" > "$target.sha256"
