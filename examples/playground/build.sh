#!/bin/sh
# Builds the playground into the directory dist.
set -eu
cd "$(dirname "$0")"

rm -rf dist
mkdir -p dist/examples
cp web/* dist/
cp ../diagrams/*.mmd dist/examples/
cp ../../docs/images/icon.svg dist/

GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o dist/pele.wasm .

# wasm_exec.js must be from the Go version that compiled pele.wasm.
goroot=$(go env GOROOT)
cp "$goroot/lib/wasm/wasm_exec.js" dist/
cp "$goroot/LICENSE" dist/LICENSE-go.txt
cp ../../LICENSE dist/LICENSE.txt
