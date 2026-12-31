#!/bin/sh
# Runs only in the disposable x86_64 packaging container.
set -eux
version=$(cat src/VERSION)
[ "$(apk --print-arch)" = x86_64 ]
# Stub only OpenWrt dependencies. Never run router hooks on the builder.
dir=$(mktemp -d)
mkdir -p "$dir/root"
for dep in libc busybox ca-bundle curl mwan3 luci-base rpcd; do
    apk mkpkg --info "name:$dep" --info version:1-r0 --info arch:x86_64 --output "$dir/$dep.apk"
done
test_apk() {
    apk --root "$dir/root" --no-network --repositories-file /dev/null "$@"
}
# --simulate opens an existing database read-only, even with --initdb.
test_apk add --no-scripts --allow-untrusted --initdb "$dir"/*.apk
test_apk add --no-scripts --allow-untrusted --simulate /out/*_x86_64.apk
test_apk add --no-scripts --allow-untrusted /out/*_x86_64.apk
test_apk info -e wan-telegram-vpn
test_apk list --installed --manifest luci-app-wan-telegram | grep -Fx "luci-app-wan-telegram $version"
[ "$(apk version -t "$version" 3.0.0-r1)" = '>' ]
cmp build/amd64/wan-tg "$dir/root/usr/libexec/wan-tg"
cmp build/amd64/wan-tg-vless "$dir/root/usr/libexec/wan-tg-vless"
test_apk del --no-scripts wan-telegram-vpn
test_apk del --no-scripts luci-app-wan-telegram
test ! -e "$dir/root/usr/libexec/wan-tg"
