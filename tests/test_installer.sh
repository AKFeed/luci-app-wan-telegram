#!/bin/sh
# Exercise the installer against an offline model of opkg's version rules.
set -eu
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
base=$PWD
cd "$dir"
mkdir -p tmp
# Load functions only. Redirect every router-specific path into the fixture.
sed -e '/^main "\$@"$/d' -e 's|/etc/|./etc/|g' -e 's|/tmp|./tmp|g' -e 's|/var/run/|./run/|g' \
    -e 's|/usr/libexec/|./libexec/|g' -e 's|/overlay|.|g' "$base/install.sh" > fixture.sh
mkdir -p etc
echo "DISTRIB_RELEASE='24.10.6'" > etc/openwrt_release
. ./fixture.sh

id() { echo 0; }
usign() { return 1; }
jsonfilter() { return 1; }
flock() { return 1; }
df() { echo "fs 0 0 65536"; }
verify_release() { version=3.0.0-r1; }
asset() { echo 1024; }
download_package() { echo "$1" >> downloaded; }
opkg() {
    case "$1" in
        print-architecture) echo "arch aarch64_cortex-a53 10";;
        status)
            [ -n "$installed_version" ] || return 0
            echo "Version: $installed_version"
            echo "Status: install ok installed";;
        compare-versions)
            [ "$4" = "$version" ] || return 1
            case "$3" in
                '>>') [ "$2" = 3.0.0-r2 ];;
                '>') [ "$2" = 3.0.0-r2 ] || [ "$2" = "$4" ];;
                *) return 1;;
            esac;;
        --noaction) echo simulated >> actions;;
        *) echo "Unexpected opkg action" >&2; exit 1;;
    esac
}
for installed_version in '' 2.5.2-r1 3.0.0-r1 3.0.0-r2; do
    : > downloaded
    : > actions
    if (main --lang en --check --no-vpn) > result 2>&1; then
        [ "$installed_version" != 3.0.0-r2 ]
        grep -q 'Checks passed' result
        [ "$(cat actions)" = simulated ]
        [ "$(head -n 1 downloaded)" = "$core" ]
        if [ -n "$installed_version" ]; then
            [ "$(tail -n 1 downloaded)" = "$addon" ]
        else
            [ "$(wc -l < downloaded)" -eq 1 ]
        fi
    else
        [ "$installed_version" = 3.0.0-r2 ]
        grep -q 'A newer luci-app-wan-telegram' result
        [ ! -s actions ] && [ ! -s downloaded ] || exit 1
    fi
done
echo 'PASS installer version gates, optional VPN and dry run'

echo "DISTRIB_RELEASE='25.12.0'" > etc/openwrt_release
apk() {
    case "$1" in
        --print-arch) echo x86_64;;
        list) echo "$4 3.0.0-r1";;
        version) echo '=';;
        add)
            [ "$2" = --simulate ] && [ "$3" = --no-network ] && [ "$6" = --allow-untrusted ] || exit 1
            case "$7:$8" in *"_x86_64.apk:"*"_x86_64.apk") echo simulated >> actions;; *) exit 1;; esac;;
        *) exit 1;;
    esac
}
: > actions
(main --lang en --check) > result
grep -q 'Checks passed' result
[ "$(cat actions)" = simulated ]
echo 'PASS APK detection and local-only simulation'
mkdir -p etc/apk
echo aarch64_generic > etc/apk/arch
(detect_target; test "$arch" = aarch64_generic)
echo 'PASS OpenWrt APK architecture selection'
