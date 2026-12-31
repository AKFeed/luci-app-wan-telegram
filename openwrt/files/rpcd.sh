#!/bin/sh
ulimit -c 0
exec /usr/libexec/wan-tg "$@" 2>/dev/null
