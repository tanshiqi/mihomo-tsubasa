#!/bin/sh
# Build both personal-use packages and verify the resulting Go build metadata.
set -eu
cd "$(dirname "$0")/.."
: "${VERSION:?Set VERSION before packaging}"
export VERSION
out=bin/release
mkdir -p "$out"
stage=$(mktemp -d)
trap 'rm -r "$stage"' EXIT
dep=$(go list -mod=readonly -m -f '{{.Dir}}' github.com/AFK-in-RL/tsubasa)
test -n "$dep"
cp LICENSE TSUBASA.md examples/tsubasa.yaml "$stage/"
cp "$dep/LICENSE" "$stage/LICENSE-tsubasa"
cp "$dep/NOTICE" "$stage/NOTICE-tsubasa"
for os in linux darwin; do
  ./scripts/build-tsubasa.sh "$os"
  name=mihomo-tsubasa-$os-arm64
  shasum -a 256 -c "bin/$name.sha256"
  go version -m "bin/$name" > "$stage/BUILD.txt"
  grep -Fq "GOOS=$os" "$stage/BUILD.txt"
  grep -Fq 'GOARCH=arm64' "$stage/BUILD.txt"
  grep -Fq 'github.com/AFK-in-RL/tsubasa' "$stage/BUILD.txt"
  cp "bin/$name" "$stage/mihomo"
  COPYFILE_DISABLE=1 tar -C "$stage" -czf "$out/$name-$VERSION.tar.gz" \
    mihomo BUILD.txt LICENSE LICENSE-tsubasa NOTICE-tsubasa TSUBASA.md tsubasa.yaml
done
cd "$out"
shasum -a 256 "mihomo-tsubasa-linux-arm64-$VERSION.tar.gz" \
  "mihomo-tsubasa-darwin-arm64-$VERSION.tar.gz" > "SHA256SUMS-$VERSION"
shasum -a 256 -c "SHA256SUMS-$VERSION"
