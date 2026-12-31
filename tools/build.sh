#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
export CGO_ENABLED=0
cd src
go mod download
go mod verify
go vet -mod=readonly ./...
go test -gcflags=fmt=-l -mod=readonly ./...
export GOOS=linux GOARM=7,softfloat GOMIPS=softfloat
for GOARCH in arm64 arm mips mipsle amd64; do
    export GOARCH
    go build -gcflags=fmt=-l -mod=readonly -trimpath -buildvcs=false -ldflags '-s -w' -o "../build/$GOARCH/wan-tg" .
    go build -gcflags=fmt=-l -mod=readonly -trimpath -buildvcs=false -ldflags '-s -w' -o "../build/$GOARCH/wan-tg-vless" ./cmd/vpn
done
cd ..
export SOURCE_DATE_EPOCH="$(git log -1 --format=%ct)"
sh -n install.sh
for script in openwrt/files/* openwrt/control/*; do sh -n "$script"; done
sh tests/test_installer.sh
sh tests/test_uninstall.sh
mkdir -p dist
docker run --rm -v "$PWD:/src:ro" -v "$PWD/dist:/out" -w /src -e SOURCE_DATE_EPOCH alpine:3.23 sh -ec '
    apk add --no-cache python3
    python3 tools/package.py /out --all
    sh tests/test_apk.sh
'
