## WAN Pulse 3.3.0

### Ночной режим

Включи **Настройки → Уведомления → Ночной режим**, если хочешь получать ночью только срочные сообщения. После обновления режим по умолчанию выключен.

- С **23:00 до 08:00 МСК** бот сообщит о полной потере интернета, как только связь вернётся. Если включён **Запуск роутера**, ночью также придут уведомления о внезапной перезагрузке и сбое ядра.
- В 08:00 при первой проверке с доступом в интернет бот пришлёт одну сводку остальных уведомлений. После спокойной ночи сообщения не будет. Счётчики хранятся в оперативной памяти и сбрасываются при перезагрузке.
- В диагностике у каждой проверки теперь своя строка. В сводке коротких сбоев у каждого канала отдельный блок с количеством сбоев и их общей длительностью.

## English

### Quiet hours

Enable **Settings → Notifications → Quiet hours** to limit overnight alerts. This option is off by default.

- From **23:00 to 08:00 Moscow time** the bot reports a total internet outage as soon as connectivity returns. If **Router startup** is enabled, unexpected restarts and kernel panics also trigger overnight alerts.
- At the first connected check from 08:00, the bot sends one digest of other alerts. A quiet night produces no message. The counters live in RAM and reset on reboot.
- Telegram diagnostics now show one finding per line. Brief interruption reports group counts and total duration by link.
