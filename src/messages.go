package main

import (
	"fmt"
	"strings"
	"time"
)

// A zero value keeps the original Russian wording on existing installations.
type alertLocale string

func (l alertLocale) text(ru, en string) string {
	if l == "en" {
		return en
	}
	return ru
}
func (l alertLocale) duration(seconds int64) string {
	units := []string{"д", "ч", "мин", "с"}
	if l == "en" {
		units = []string{"d", "h", "min", "s"}
	}
	var parts []string
	for i, unit := range []int64{86400, 3600, 60, 1} {
		if n := seconds / unit; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, units[i]))
		}
		seconds %= unit
	}
	if len(parts) == 0 {
		return l.text("менее 1 с", "less than 1 s")
	}
	return strings.Join(parts, " ")
}
func (l alertLocale) stamp(t time.Time) string {
	return t.In(moscow).Format(l.text("02.01 · 15:04:05", "02 Jan · 15:04:05"))
}
func (l alertLocale) local(t time.Time) string { return l.stamp(t) + l.text(" МСК", " MSK") }
func (l alertLocale) footer(t time.Time, since bool) string {
	prefix := ""
	if since {
		prefix = l.text("С ", "Since ")
	}
	return "\n<i>" + prefix + l.local(t) + "</i>"
}
func (l alertLocale) failover(now time.Time, passedMS int64) string {
	body := "🟠 <b>" + l.text("Переход на резерв", "Switched to backup") + "</b>"
	if passedMS > 0 {
		body += "\n" + l.text("Резерв работает ", "On backup for ") + "<b>" + l.duration(passedMS/1000) + "</b>"
	}
	start := now.Add(-time.Duration(passedMS) * time.Millisecond)
	return body + "\n\n<code>WAN → LAN2</code>" + l.footer(start, passedMS > 0)
}
func (l alertLocale) primaryBack(now time.Time, seconds int64, backupDown bool) string {
	body := "🟢 <b>" + l.text("Основной канал снова в сети", "Primary WAN restored") + "</b>\n" +
		l.text("Резерв работал ", "Time on backup · ") + "<b>" + l.duration(seconds) + "</b>"
	if backupDown {
		body += l.text("\nРезерв сейчас недоступен", "\nBackup is currently offline.")
	}
	return body + "\n\n<code>LAN2 → WAN</code>" + l.footer(now, false)
}
func (l alertLocale) reserveLoss(wall time.Time, passedMS int64) string {
	body := "🟡 <b>" + l.text("Резервный канал недоступен", "Backup link offline") + "</b>\n"
	if passedMS == 0 {
		body += l.text("Нет интернета на LAN2.", "LAN2 has no internet access.")
	} else {
		body += l.text("На LAN2 нет интернета уже ", "LAN2 has been offline for ") + "<b>" + l.duration(passedMS/1000) + "</b>."
	}
	start := wall.Add(-time.Duration(passedMS) * time.Millisecond)
	return body + l.text("\nОсновной WAN работает.\n", "\nPrimary WAN is online.\n") + l.footer(start, passedMS > 0)
}
func (l alertLocale) reserveBack(wall time.Time, seconds int64) string {
	return "🔵 <b>" + l.text("Резервный канал снова в сети", "Backup link restored") + "</b>\n" +
		l.text("LAN2 был недоступен ", "LAN2 was offline for ") + "<b>" + l.duration(seconds) + "</b>." +
		l.text("\nОсновной WAN работает.\n", "\nPrimary WAN is online.\n") + l.footer(wall, false)
}
func (l alertLocale) outageHeader() string {
	return "🔴 <b>" + l.text("Интернет был недоступен", "Internet outage") + "</b>"
}

func (l alertLocale) restored(wall time.Time, seconds int64, v view, before string, backupRun int64) string {
	start := wall.Add(-time.Duration(seconds) * time.Second)
	channel := l.text("основной канал (WAN)", "primary WAN")
	if v.Active == "wan2" {
		channel = l.text("резервный канал (LAN2)", "backup link (LAN2)")
	}
	body := l.outageHeader() + "\n\n" +
		l.text("Начало · ", "Started · ") + l.stamp(start) + "\n" +
		l.text("Связь вернулась · ", "Restored · ") + l.stamp(wall) + "\n" +
		l.text("Без интернета · ", "Downtime · ") + "<b>" + l.duration(seconds) + "</b>"
	if before == "wan2" {
		body += l.text("\nДо сбоя резерв работал ", "\nTime on backup before the outage · ") + "<b>" + l.duration(backupRun) + "</b>"
	}
	body += l.text("\n\n🟢 Восстановлен ", "\n\n🟢 Back online via ") + channel
	if v.Active == "wan" && v.Reserve == "offline" && v.Dual {
		body += l.text("\nРезерв пока недоступен", "\nBackup is still offline.")
	}
	return body + l.text("\n<i>Время по Москве</i>", "\n<i>All times in Moscow time (MSK)</i>")
}

func (l alertLocale) bootMessage(kind, active string, wall time.Time, up int64, synced bool) string {
	var body string
	switch kind {
	case "clean":
		body = l.text("🔄 <b>Штатная перезагрузка</b>", "🔄 <b>Clean reboot</b>")
	case "unexpected":
		body = l.text("⚡ <b>Нештатное завершение работы</b>\nВозможна потеря питания, зависание или принудительный сброс.", "⚡ <b>Unexpected shutdown</b>\nPossible power loss, system freeze or forced reset.")
	case "panic":
		body = l.text("🔴 <b>Сбой ядра Linux</b>\nПри запуске обнаружена новая запись об аварии ядра.", "🔴 <b>Linux kernel panic</b>\nA new crash record was found at startup.")
	default:
		return ""
	}
	ch := map[string]string{"wan": l.text("Основной · WAN", "Primary · WAN"), "wan2": l.text("Резерв · LAN2", "Backup · LAN2")}[active]
	if ch == "" {
		return ""
	}
	if synced && wall.Year() >= 2024 {
		body += l.text("\n\nЗапуск · ", "\n\nStarted · ") + l.local(wall.Add(-time.Duration(up)*time.Second))
	} else {
		if up < 120 {
			return ""
		}
		body += l.text("\n\nПосле запуска · ", "\n\nUptime · ") + l.duration(up) + l.text("\nЧасы ещё не синхронизированы.", "\nThe clock has not synced yet.")
	}
	return body + l.text("\nИнтернет · <b>", "\nInternet · <b>") + ch + "</b>"
}
func (l alertLocale) testMessage(active string, now time.Time) string {
	body := "✅ <b>" + l.text("Проверка уведомлений", "Notification test") + "</b>"
	switch active {
	case "wan":
		body += l.text("\nСейчас активен основной канал (WAN).", "\nThe primary WAN is active.")
	case "wan2":
		body += l.text("\nСейчас активен резервный канал (LAN2).", "\nThe backup link (LAN2) is active.")
	}
	return body + "\n" + l.footer(now, false)
}
