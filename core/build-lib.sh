#!/bin/bash
# Compila el motor como librería estática universal para la app de Mac: build/libtallybridge.a
# (arm64 + x86_64). La de Windows se arma aparte (paso 4 del plan).
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p build
for arch in arm64 amd64; do
  CGO_ENABLED=1 GOOS=darwin GOARCH=$arch MACOSX_DEPLOYMENT_TARGET=14.0 \
    CGO_CFLAGS="-mmacosx-version-min=14.0" \
    go build -trimpath -buildmode=c-archive -o build/libtallybridge-$arch.a ./capi
done
lipo -create build/libtallybridge-arm64.a build/libtallybridge-amd64.a -output build/libtallybridge.a
rm -f build/libtallybridge-arm64.h build/libtallybridge-amd64.h build/libtallybridge-arm64.a build/libtallybridge-amd64.a
echo "build/libtallybridge.a: $(lipo -archs build/libtallybridge.a)"
