## WAN Pulse 3.1.1

- Роутер реже запускает вспомогательные процессы. Минутная проверка по-прежнему контролирует связь и скорость портов. Список серверов проверяется по прежнему расписанию и после обновления подписки.
- LuCI запрашивает полный журнал и список серверов только при изменениях или ручном обновлении. Страница стала меньше примерно на 16 КБ.
- При подборе серверов приложение читает подписку построчно. Проверка прекращается, если во время подтверждения доступа меняется бот или чат.

Настройки, журнал и пороги скорости сохраняются при обновлении. Проверено на Xiaomi AX3000T с OpenWrt 24.10. Остальные платформы и APK пока экспериментальные. [Установка и настройка](https://github.com/AKFeed/luci-app-wan-telegram#quick-start).

---

## English

- Fewer helper processes run on idle ticks. Link and port checks still run every minute. VPN scans keep their existing schedule and subscription triggers.
- LuCI reuses unchanged history and server data during polling. The dashboard script is about 16 KB smaller.
- The scanner reads subscription metadata one line at a time and stops confirming servers if the bot or chat changes.

The update preserves settings, history and speed thresholds. Hardware testing covers the Xiaomi AX3000T on OpenWrt 24.10. Other targets and APKs are experimental. [Installation guide](https://github.com/AKFeed/luci-app-wan-telegram/blob/main/README_EN.md#quick-start).
