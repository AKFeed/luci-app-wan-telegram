## WAN Pulse 3.1

- **Скорость Ethernet в Telegram.** Выбери норму для нужного порта в «Настройки → Интерфейсы и скорость». Если скорость останется ниже нормы минуту, бот сообщит об этом. Восстановление тоже подтверждается минуту. По умолчанию предупреждения выключены.
- **До шести провайдеров.** Укажи свою политику mwan3, имена интерфейсов, подписи и при необходимости физические порты. На обзоре видно, какой канал активен. Поддерживается переключение с одним активным маршрутом.
- **Установка.** Скрипт сам выбирает архитектуру и формат пакета. Для OpenWrt 24.10 собраны IPK, для 25.12 — APK. Для новой установки рекомендуем [команду из README](https://github.com/AKFeed/luci-app-wan-telegram#quick-start). VPN-модуль по-прежнему необязателен.

На реальном роутере проверена конфигурация Xiaomi AX3000T, OpenWrt 24.10, `aarch64_cortex-a53`. Другие платформы и APK пока экспериментальные. [Список сборок](https://github.com/AKFeed/luci-app-wan-telegram/blob/v3.1.0-r1/docs/DEVELOPMENT.md#platforms).

---

## English

- **Ethernet speed alerts.** Set an expected speed per port under Settings → Interfaces and speed. Both a drop and a recovery must persist for one minute. Alerts are off by default.
- **Up to six providers.** Configure the mwan3 failover policy, interface names, labels and physical devices. The dashboard identifies the active link. Use a policy with one active member.
- **Installation.** The [installer](https://github.com/AKFeed/luci-app-wan-telegram/blob/main/README_EN.md#quick-start) selects the architecture and package format automatically. IPKs target OpenWrt 24.10 and APKs target 25.12. The VPN add-on remains optional.

Hardware testing covers the Xiaomi AX3000T running OpenWrt 24.10 on `aarch64_cortex-a53`. Other targets and APK support are experimental.
