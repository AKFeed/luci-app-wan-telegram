## WAN Pulse 3.2.0

- Роутер запоминает состояние канала в начале обрыва. В журнале и уведомлении видно, что удалось проверить.
- Включи **Сводку коротких сбоев** в настройках уведомлений, чтобы получать один отчёт за 30 минут при трёх и более кратких сбоях.
- Проверка серверов уступает приоритет отправке уведомлений и ждёт стабилизации соединения. Успешные проверки больше не занимают место в истории. Время последней проверки осталось на вкладке **Серверы**.
- Перед обновлением WAN Pulse сохраняет проверенные пакеты для отката. При ошибке установки или проверки запуска он пытается вернуть предыдущую версию. Для перехода с 3.1 с этой защитой используй новый установщик через SSH.
- Исправлено определение архитектуры APK. Установка и откат проверены на OpenWrt 24.10.6 с IPK и в изолированной среде 25.12.7 ARM64 с APK. Поддержка APK пока экспериментальная.

## English

- View link diagnostics captured when connectivity failed.
- Turn on **Brief outage summary** for one report after three or more brief interruptions during a 30-minute window.
- Server checks yield to delivery and wait for the connection to stabilize. Successful checks now appear only on the **Servers** tab.
- The updater stages signed packages for automatic recovery after a failed upgrade or local health check. Use the new SSH installer for this protection when upgrading from 3.1.
- Fixed APK architecture detection. Tested IPK installation and recovery on 24.10.6 and APK transactions in an isolated 25.12.7 ARM64 userland. APK support remains experimental.
