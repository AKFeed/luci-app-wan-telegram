#!/bin/sh
# Exercise the packaged command with mock opkg, dummy data and private paths.
set -eu
source_file=$PWD/openwrt/files/wan-telegram
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
tmp=$PWD
sed -n '/^uninstall_pulse() (/,/^)/p' "$source_file" >function.sh
. ./function.sh
cfg="$tmp/etc"
run="$tmp/run"
core=luci-app-wan-telegram
addon=wan-telegram-vpn
opkg() {
    case "$1" in
        status) [ -e "$tmp/$2" ] && echo 'Status: install ok installed' || return 1;;
        remove)
            echo "$2" >>"$tmp/removed"
            [ ! -f "$tmp/fail-$2" ] || return 1
            [ ! -f "$tmp/stuck-$2" ] || return 0
            rm "$tmp/$2";;
        *) return 1;;
    esac
}
invoke() (
    cd "$run"
    uninstall_pulse "$@"
)
seed() {
    mkdir -p "$cfg" "$run"
    touch "$tmp/$core" "$tmp/$addon"
    printf 'ru\n' >"$cfg/language"
    for file in bot routes routes.previous alert-language auto-update boot.json .wtg-123; do
        echo dummy >"$cfg/$file"
    done
    for file in journal.json monitor.json night.json devices.json delivery last next scan.json updates.json next-check queue.previous .wtg-453 delay.lock reserve-delay.lock; do
        echo dummy >"$run/$file"
    done
    rm -f "$tmp/removed"
}
seed
# Unknown options must fail before reading confirmation or touching data.
invalid() {
    rc=0
    echo DELETE | invoke "$@" >/dev/null 2>&1 || rc=$?
    [ "$rc" = 2 ] && [ ! -e removed ] && [ -f "$cfg/bot" ] || exit 1
}
invalid --other
invalid --purge --other
invalid --other --purge
invalid --purge --purge
invalid --purge:bad
invalid ''
if invoke --purge </dev/null >/dev/null 2>&1; then exit 1; fi
echo n | invoke >/dev/null
for answer in '' y yes delete 'DELETE '; do
    echo "$answer" | invoke --purge >/dev/null
done
[ ! -e removed ] && [ -f "$cfg/bot" ] && [ ! -e "$run/send.lock" ] || exit 1
for slot in queue boot.pending; do
    echo pending >"$run/$slot"
    if echo DELETE | invoke --purge >/dev/null 2>&1; then exit 1; fi
    [ ! -e removed ] && [ -f "$cfg/bot" ] || exit 1
    rm "$run/$slot"
done
# The app can be updating or sending an alert even without a queue file.
if [ "$(command -v flock)" != flock ]; then
    (
        exec 4>>"$run/upgrade.lock"
        flock -n 4
        if echo DELETE | invoke --purge >/dev/null 2>&1; then exit 1; fi
        [ ! -e removed ] && [ -f "$cfg/bot" ] || exit 1
    )
fi
# A failed or partial uninstall must not purge data.
for fail in "fail-$addon" "fail-$core" "stuck-$core"; do
    seed
    touch "$fail"
    if echo DELETE | invoke --purge >/dev/null 2>&1; then exit 1; fi
    [ -s "$cfg/bot" ] && [ -s "$cfg/routes.previous" ] && [ -f "$core" ] || exit 1
    rm "$fail"
done
seed
echo en >"$cfg/language"
echo y | invoke >result
grep -q 'Settings and bot token will remain' result
[ "$(cat removed)" = "$(printf '%s\n' "$addon" "$core")" ]
[ -s "$cfg/bot" ] && [ -s "$cfg/routes" ] || exit 1
seed
rm "$addon"
echo DELETE | invoke --purge >result
[ "$(cat removed)" = "$core" ]
[ ! -d "$cfg" ] && [ ! -d "$run" ] || exit 1
seed
echo backup >"$cfg/mwan3.user.before"
touch "$cfg/.wtg-123-notours" "$run/custom"
mkdir "$cfg/archive"
echo private >outside
if ln -s "$tmp/outside" "$cfg/link" 2>/dev/null && [ -L "$cfg/link" ]; then
    mv "$cfg" "$tmp/saved"
    ln -s "$tmp/saved" "$cfg"
    if echo DELETE | invoke --purge >/dev/null 2>&1; then exit 1; fi
    [ ! -e removed ]
    rm "$cfg"
    mv "$tmp/saved" "$cfg"
    ln -s "$tmp/outside" "$run/scan.lock"
    if echo DELETE | invoke --purge >/dev/null 2>&1; then exit 1; fi
    [ ! -e removed ]
    rm "$run/scan.lock" "$cfg/routes"
    ln -s "$tmp/outside" "$cfg/routes"
fi
echo en >"$cfg/language"
echo DELETE | invoke --purge >result
grep -q 'and its settings were removed' result
[ "$(cat removed)" = "$(printf '%s\n' "$addon" "$core")" ]
[ ! -e "$cfg/bot" ] && [ ! -e "$cfg/routes" ] && [ ! -e "$run/journal.json" ] || exit 1
[ "$(cat "$cfg/mwan3.user.before")" = backup ] && [ -f "$cfg/.wtg-123-notours" ] || exit 1
[ -d "$cfg/archive" ] && [ -f "$run/custom" ] && [ "$(cat outside)" = private ] || exit 1
echo 'PASS arguments, confirmations, busy state, partial failures, regular uninstall, purge and unrelated files'
