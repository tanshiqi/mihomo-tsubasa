#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOOS=linux GOARCH=arm64
mkdir -p bin
target=bin/mihomo-tsubasa-linux-arm64
go build -mod=readonly -trimpath -tags with_gvisor -ldflags "-s -w -X github.com/metacubex/mihomo/constant.Version=v1.19.36-tsubasa.1 -X github.com/metacubex/mihomo/constant.BuildTime=$(date -u +%FT%TZ)" -o "$target" .
shasum -a 256 "$target" > "$target.sha256"
