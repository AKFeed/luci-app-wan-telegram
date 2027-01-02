#!/bin/sh
# WAN Pulse bootstrap for OpenWrt 24.10 and 25.12. No bot credentials are needed here.
# The same release key is embedded in the installed updater.
set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C

repo=AKFeed/luci-app-wan-telegram
releases=https://github.com/$repo/releases
arch=
format=
core=luci-app-wan-telegram
addon=wan-telegram-vpn
lang=
alerts=
vpn=ask
confirm=ask
check=0
work=

say() {
    if [ "$lang" = en ]; then printf '%s\n' "$2"; else printf '%s\n' "$1"; fi
}
fail() { say "$1" "$2" >&2; exit 1; }
usage() {
    echo 'WAN Pulse  |  sh install.sh [--lang ru|en] [--alerts ru|en] [--vpn|--no-vpn] [--yes] [--check]'
    echo '  --check   Download, verify and simulate installation only.'
    echo '  --yes     Skip prompts. Keep the current language and any installed VPN add-on.'
}
cleanup() {
    case "$work" in /tmp/wan-pulse-install.??????) rm -rf "$work";; esac
}
detect_target() {
    if grep -Eq "^DISTRIB_RELEASE=['\"]?24\.10([.'\"]|$)" /etc/openwrt_release && command -v opkg >/dev/null; then
        format=ipk
        arch=$(opkg print-architecture | awk '$1=="arch" && $2!="all" && $2!="noarch" && $3+0>p {p=$3+0; a=$2} END {print a}')
    elif grep -Eq "^DISTRIB_RELEASE=['\"]?25\.12([.'\"]|$)" /etc/openwrt_release && command -v apk >/dev/null; then
        format=apk
        if [ -s /etc/apk/arch ]; then
            arch=$(cat /etc/apk/arch)
        else
            arch=$(apk --print-arch)
        fi
    else
        fail 'Нужен OpenWrt 24.10 с opkg или 25.12 с apk.' 'Requires OpenWrt 24.10 with opkg or 25.12 with apk.'
    fi
    case "$arch" in ''|*[!a-zA-Z0-9_-]*) fail 'Неизвестная архитектура.' 'Unknown architecture.';; esac
    printf '%s · %s\n' "$arch" "$format"
}
newer_installed() {
    if [ "$format" = apk ]; then
        [ "$(apk version -t "$1" "$2")" = '>' ]
    else
        opkg compare-versions "$1" '>>' "$2"
    fi
}
installed() {
    if [ "$format" = apk ]; then
        apk list --installed --manifest "$1" 2>/dev/null | awk -v p="$1" '$1==p {print $2;exit}'
        return
    fi
    opkg status "$1" 2>/dev/null | awk '/^Version: / {v=$2} /^Status: .* installed$/ {ok=1} END {if (ok) print v}'
}
ask() {
    say "$1" "$2"
    printf '> '
    IFS= read -r answer || exit 1
}
get() {
    if command -v curl >/dev/null 2>&1; then
        curl -q --proto '=https' --proto-redir '=https' -4fsSL --max-redirs 6 \
            --retry 1 --connect-timeout 10 --max-time 90 --max-filesize "$3" -o "$2" "$1"
    else
        wget -4 -T 40 -O "$2" "$1"
    fi || fail 'Не удалось скачать файл с GitHub. Проверь интернет, DNS и часы роутера.' 'GitHub download failed. Check connectivity, DNS and the router clock.'
    [ "$(wc -c <"$2")" -le "$3" ] || fail 'Файл превышает лимит размера.' 'File exceeds the size limit.'
}
field() { jsonfilter -i "$work/manifest.json" -e "$1"; }
asset() {
    if [ "$format" = ipk ] && [ "$arch" = aarch64_cortex-a53 ] && [ "$(field '@.arch')" = "$arch" ]; then
        field "@.packages[\"$1\"].$2"
    else
        field "@.targets[\"$format\"][\"$arch\"][\"$1\"].$2"
    fi
}
download_package() {
    file=${1}_${version}_$arch.$format
    size=$(asset "$1" bytes)
    sum=$(asset "$1" sha256)
    printf '%s\n' "$sum" | grep -Eq '^[0-9a-f]{64}$' || exit 1
    [ "$size" -gt 1024 ] && [ "$size" -le 12582912 ] || exit 1
    get "$releases/download/v$version/$file" "$work/$file" "$size"
    [ "$(wc -c <"$work/$file")" -eq "$size" ] && \
        printf '%s  %s\n' "$sum" "$work/$file" | sha256sum -c - || \
        fail 'Файл повреждён. Установка отменена.' 'Package verification failed. Installation stopped.'
}
verify_release() {
    cat >"$work/key" <<'KEY'
untrusted comment: WAN Pulse
RWTp37OPSPzl1unfs49I/OXWiorAJWNUnWDtvuebY/kV6xcnGM6j/JfK
KEY
    get "$releases/${1:-latest/download}/manifest.json" "$work/manifest.json" 16384
    get "$releases/${1:-latest/download}/manifest.usig" "$work/manifest.usig" 512
    usign -V -q -p "$work/key" -m "$work/manifest.json" -x "$work/manifest.usig" || \
        fail 'Подпись выпуска не прошла проверку.' 'Release signature verification failed.'
    version=$(field '@.version')
    [ "$(field '@.repo')" = "$repo" ] && [ -n "$(asset "$core" sha256)" ] && \
        printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+-r[0-9]+$' || \
        fail 'Выпуск не подходит для этого роутера.' 'Incompatible release.'
}
stage_previous() (
    # Keep the new manifest intact in the parent and verify the exact old tag.
    work=$work/previous
    mkdir "$work" || exit 1
    verify_release "download/v$previous"
    [ "$version" = "$previous" ] || exit 1
    download_package "$core"
    if [ -n "$extra" ]; then download_package "$addon"; fi
)
check_install() {
    [ "$(installed "$core")" = "$1" ] || return 1
    [ -s /www/luci-static/resources/view/wan-telegram.js ] || return 1
    [ "$(/usr/libexec/rpcd/wan-telegram call status | jsonfilter -e '@.updates.version')" = "$1" ] || return 1
    if [ "$2" = yes ]; then
        [ "$(installed "$addon")" = "$1" ] || return 1
        [ "$(printf '%s\n' '{"Method":"probe","TimeoutMS":500}' | /usr/libexec/wan-tg-vless | jsonfilter -e '@.Stage')" = config ] || return 1
    fi
}
install_local() {
    if [ "$format" = apk ]; then
        apk add --no-network --repositories-file /dev/null --allow-untrusted "$@"
    else
        opkg install "$@"
    fi
}
restore_previous() {
    set -- "$work/previous/${core}_${previous}_$arch.$format"
    had_vpn=no
    if [ -n "$extra" ]; then
        set -- "$@" "$work/previous/${addon}_${previous}_$arch.$format"
        had_vpn=yes
    elif [ -n "$(installed "$addon")" ]; then
        if [ "$format" = apk ]; then apk del "$addon" || return 1
        else opkg remove "$addon" || return 1; fi
    fi
    if [ "$format" = apk ]; then
        install_local --force-reinstall "$@" || return 1
    else
        opkg --force-downgrade install "$@" || return 1
    fi
    check_install "$previous" "$had_vpn"
}
choose_language() {
    saved=
    if [ -f /etc/wan-telegram/language ]; then
        saved=$(cat /etc/wan-telegram/language)
    fi
    case "$saved" in ru|en) :;; *) saved=ru;; esac
    if [ -z "$lang" ] && [ "$confirm" = ask ] && [ -t 0 ]; then
        printf 'WAN Pulse  ·  Язык интерфейса / Interface language\n  1  Русский\n  2  English\n[%s] > ' "$saved"
        IFS= read -r answer || exit 1
        case "$answer" in 1|ru) lang=ru;; 2|en) lang=en;; '') lang=$saved;; *) usage; exit 2;; esac
    fi
    lang=${lang:-$saved}
}
choose_alerts() {
    saved=ru
    if [ -f /etc/wan-telegram/alert-language ]; then
        saved=$(cat /etc/wan-telegram/alert-language)
        case "$saved" in ru|en) :;; *) saved=ru;; esac
    fi
    if [ -z "$alerts" ] && [ "$confirm" = ask ] && [ -t 0 ]; then
        say 'Язык уведомлений в Telegram' 'Telegram notification language'
        printf '  1  Русский\n  2  English\n[%s] > ' "$saved"
        IFS= read -r answer || exit 1
        case "$answer" in 1|ru) alerts=ru;; 2|en) alerts=en;; '') alerts=$saved;; *) usage; exit 2;; esac
    fi
    alerts=${alerts:-$saved}
}
main() {
    while [ "$#" -gt 0 ]; do
        case "$1" in
            --lang) shift; case "${1:-}" in en|ru) lang=$1;; *) usage; exit 2;; esac;;
            --alerts) shift; case "${1:-}" in en|ru) alerts=$1;; *) usage; exit 2;; esac;;
            --vpn) vpn=yes;;
            --no-vpn) vpn=no;;
            --yes) confirm=yes;;
            --check) check=1; confirm=yes;;
            -h|--help) usage; exit 0;;
            *) usage; exit 2;;
        esac
        shift
    done
    choose_language
    [ "$(id -u)" = 0 ] || fail 'Войди на роутер под root.' 'Run this command as root on the router.'
    for cmd in usign sha256sum jsonfilter mktemp flock; do
        command -v "$cmd" >/dev/null || fail "Не найдена утилита $cmd." "Missing utility $cmd."
    done
    detect_target
    choose_alerts
    extra=$(installed "$addon")
    if [ -n "$extra" ]; then
        vpn=yes
        say 'Сохраню установленный модуль VPN.' 'Keeping the installed VPN add-on.'
    elif [ "$vpn" = ask ]; then
        vpn=no
        if [ -x /usr/libexec/wan-tg-vpn ] && [ -s /etc/wan-telegram/bot ] && ! grep -Eq '^(primary-only|direct)$' /etc/wan-telegram/bot; then
            vpn=yes
            say 'Сохраню резервную доставку из версии 1.6.' 'Keeping standalone fallback from version 1.6.'
        elif [ "$confirm" = ask ] && [ -t 0 ]; then
            ask 'Добавить VPN для отправки при сбое Tachyon? [y/N]' 'Add VPN fallback if Tachyon fails? [y/N]'
            case "$answer" in y|Y|yes|да|Да|д|Д) vpn=yes;; esac
        fi
    fi
    work=$(mktemp -d /tmp/wan-pulse-install.XXXXXX)
    trap cleanup EXIT
    trap 'exit 1' HUP INT TERM
    say 'Проверяю подпись последнего выпуска…' 'Checking the latest release signature…'
    verify_release
    set -- "$core"
    [ "$vpn" != yes ] || set -- "$core" "$addon"
    say "WAN Pulse $version · пакеты для установки" "WAN Pulse $version · packages to install"
    space=0
    ram=0
    for package in "$@"; do
        old=$(installed "$package")
        # opkg treats a single '>' as inclusive. Allow rechecking the same build.
        if [ -n "$old" ] && newer_installed "$old" "$version"; then
            fail "Уже установлена более новая версия $package." "A newer $package is already installed."
        fi
        printf '  %s\n' "$package"
        space=$((space + $(asset "$package" installed)))
        ram=$((ram + $(asset "$package" bytes)))
    done
    [ "$(df -k /overlay | awk 'END {print $4}')" -ge "$((space/1024+1024))" ] && \
        [ "$(df -k /tmp | awk 'END {print $4}')" -ge "$((ram/1024+4096))" ] || \
        fail 'Недостаточно места в /overlay или /tmp.' 'Not enough space on /overlay or /tmp.'
    if [ "$confirm" = ask ]; then
        [ -t 0 ] || fail 'Запусти в терминале или добавь --yes.' 'Run in a terminal or pass --yes.'
        ask 'Установить WAN Pulse и недостающие зависимости? [y/N]' 'Install WAN Pulse and any missing dependencies? [y/N]'
        case "$answer" in y|Y|yes|да|Да|д|Д) :;; *) exit 0;; esac
    fi
    for package in "$@"; do download_package "$package"; done
    set -- "$work/${core}_${version}_$arch.$format"
    [ "$vpn" != yes ] || set -- "$@" "$work/${addon}_${version}_$arch.$format"
    if [ "$check" = 0 ]; then
        for dep in curl ca-bundle mwan3 luci-base rpcd; do
            if [ -z "$(installed "$dep")" ]; then
                say 'Обновляю список пакетов для установки зависимостей…' 'Refreshing package lists for missing dependencies…'
                if [ "$format" = apk ]; then
                    apk update
                    apk add curl ca-bundle mwan3 luci-base rpcd
                else
                    opkg update
                fi
                break
            fi
        done
    fi
    if [ "$format" = apk ]; then
        # Both local files were verified against the signed manifest. Do not
        # relax trust for downloads from a repository or for dependencies.
        apk add --simulate --no-network --repositories-file /dev/null --allow-untrusted "$@"
    else
        opkg --noaction install "$@"
    fi
    if [ "$check" = 1 ]; then
        say 'Проверка пройдена. Ничего не установлено.' 'Checks passed. Nothing was installed.'
        exit 0
    fi
    previous=$(installed "$core")
    rollback=no
    if [ -n "$previous" ] && [ "$previous" != "$version" ]; then
        printf '%s\n' "$previous" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+-r[0-9]+$' || exit 1
        [ -z "$extra" ] || [ "$extra" = "$previous" ] || fail 'Версии пакетов различаются.' 'Installed package versions differ.'
        say 'Загружаю подписанные пакеты для отката…' 'Staging signed packages for rollback…'
        stage_previous
        rollback=yes
    fi
    # Let queued WAN events finish before replacing the running program.
    if [ -d /var/run/wan-telegram ]; then
        run=/var/run/wan-telegram
        exec 7>"$run/upgrade.lock" 8>"$run/send.lock" 9>"$run/scan.lock"
        flock -n 7 && flock -n 8 && flock -n 9 && [ ! -s "$run/queue" ] && [ ! -s "$run/boot.pending" ] || \
            fail 'WAN Pulse сейчас занят. Повтори попытку через минуту.' 'WAN Pulse is busy. Please try again in a minute.'
    fi
    [ "$(installed "$core")" = "$previous" ] && [ "$(installed "$addon")" = "$extra" ] || exit 1
    if ! install_local "$@" || ! check_install "$version" "$vpn"; then
        [ "$rollback" = yes ] || fail 'Проверь установленные пакеты.' 'Check the installed packages.'
        if restore_previous; then
            printf '%s\n' "$version" >/etc/wan-telegram/rejected-version
            fail 'Предыдущая версия восстановлена.' 'Previous version restored.'
        fi
        fail 'Откат не завершён. Проверь пакеты.' 'Rollback incomplete. Check your packages.'
    fi
    printf '{"lang":"%s"}\n' "$lang" | /usr/libexec/wan-tg call language | grep -q '"ok":true' || \
        fail 'Язык можно выбрать при первом открытии WAN Pulse.' 'Select your language when opening WAN Pulse.'
    printf '{"lang":"%s"}\n' "$alerts" | /usr/libexec/wan-tg call alert_language | grep -q '"ok":true' || \
        fail 'Выбери язык Telegram в разделе «Настройки → Уведомления».' 'Select the Telegram language under Settings → Notifications.'
    say 'Готово. Открой LuCI → Службы → WAN Pulse → Настройки → Бот и доставка.' 'Done. Open LuCI → Services → WAN Pulse → Settings → Bot and delivery.'
}
main "$@"
