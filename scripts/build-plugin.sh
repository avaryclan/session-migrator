#!/bin/sh
# Builds the plugin with its programs into build/marketplace, ready to install.
set -eu
cd "$(dirname "$0")/.."
out=build/marketplace
bin=$out/plugins/session-migrator/tools
rm -rf build/marketplace
mkdir -p "$out"
cp -R marketplace/. "$out/"
build() {
  CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-s -w" -o "$bin/session-migrator-$1-$2$3" ./cmd/session-migrator
}
build windows amd64 .exe & w=$!
build darwin arm64 "" & a=$!
build darwin amd64 "" & i=$!
wait $w; wait $a; wait $i
chmod +x "$bin"/*
echo "Готово: $out"
