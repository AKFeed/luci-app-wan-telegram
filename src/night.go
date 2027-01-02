package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	nightName  = "night.json"
	nightFile  = runtimeDir + nightName
	nightStart = 23
	nightEnd   = 8
)

// Zero means normal delivery. A night is identified by the following 08:00
// in the same fixed time zone as Telegram timestamps, regardless of router TZ.
func (s Settings) morning(wall time.Time) int64 {
	if !s.Night {
		return 0
	}
	t := wall.In(moscow)
	if t.Hour() >= nightEnd && t.Hour() < nightStart {
		return 0
	}
	if t.Hour() >= nightStart {
		t = t.AddDate(0, 0, 1)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), nightEnd, 0, 0, 0, moscow).Unix()
}

type nightKind int

const (
	toBackup nightKind = iota
	toPrimary
	changeBackup
	standbyLost
	standbyRestored
	speedReduced
	speedNormal
	briefOutages
	cleanRestart
	earlierAlerts
	nightKinds
)

type nightCounts [nightKinds]int

type nightDigest struct {
	Due    int64
	Pair   string
	Counts nightCounts
}

// Keep one fixed-size record in tmpfs. Count only notifications that have
// already passed their own thresholds. The journal keeps the event details.
func (c *changes) bundle(kind nightKind, n int) bool {
	if c.morning == 0 {
		return false
	}
	c.night[kind] += n
	return true
}

func loadNight(path string) nightDigest {
	var d nightDigest
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &d) != nil {
		return nightDigest{}
	}
	return d
}

// Caller holds state.lock, including when a sender defers a retry or reboot.
func addNight(path string, s Settings, due int64, extra nightCounts) bool {
	if due == 0 || extra == (nightCounts{}) {
		return true
	}
	d := loadNight(path)
	pair := s.pairID()
	if d.Due != due || d.Pair != pair {
		d = nightDigest{Due: due, Pair: pair}
	}
	for i, n := range extra {
		d.Counts[i] += n
	}
	return saveJSON(path, d)
}

func holdNight(dir string, s Settings, due int64, kind nightKind) bool {
	state := lockFile(filepath.Join(dir, "state.lock"))
	if state == nil {
		return false
	}
	defer state.Close()
	var counts nightCounts
	counts[kind] = 1
	return addNight(filepath.Join(dir, nightName), s, due, counts)
}

// The queue also contains daytime deliveries awaiting a retry, possibly
// rendered by an earlier release or in the other language.
func (s Settings) deferRetry(body string, wall time.Time) int64 {
	if due := s.morning(wall); due != 0 {
		title, _, _ := strings.Cut(body, "\n")
		if title != alertLocale("ru").outageHeader() && title != alertLocale("en").outageHeader() {
			return due
		}
	}
	return 0
}

func (d *nightDigest) filter(s Settings) {
	if !s.Enabled {
		d.Counts = nightCounts{cleanRestart: d.Counts[cleanRestart]}
	}
	if !s.Startup {
		d.Counts[cleanRestart] = 0
	}
}

func (d nightDigest) report(l alertLocale) string {
	names := [nightKinds]string{
		toBackup:        l.text("Переходы на резерв", "Switches to backup"),
		toPrimary:       l.text("Возвраты на основной канал", "Returns to primary"),
		changeBackup:    l.text("Смены резервного канала", "Backup switches"),
		standbyLost:     l.text("Потери резерва", "Backup outages"),
		standbyRestored: l.text("Восстановления резерва", "Backup recoveries"),
		speedReduced:    l.text("Снижения скорости порта", "Link speed drops"),
		speedNormal:     l.text("Восстановления скорости", "Speed recoveries"),
		briefOutages:    l.text("Краткие сбои", "Brief interruptions"),
		cleanRestart:    l.text("Штатные перезагрузки", "Clean restarts"),
		earlierAlerts:   l.text("Отложенные дневные уведомления", "Pending daytime alerts"),
	}
	var lines strings.Builder
	for i, n := range d.Counts {
		if n > 0 {
			fmt.Fprintf(&lines, "\n• %s — <b>%d</b>", names[i], n)
		}
	}
	if lines.Len() == 0 {
		return ""
	}
	end := time.Unix(d.Due, 0).In(moscow)
	format := l.text("02.01", "02 Jan")
	return "🌅 <b>" + l.text("Сводка за ночь", "Overnight summary") + "</b>\n<i>" +
		end.Add(-(24-nightStart+nightEnd)*time.Hour).Format(format+" 15:04") + " – " + end.Format(format+" 15:04") +
		l.text(" МСК", " MSK") + "</i>\n" + lines.String()
}

// Run under send.lock like startup delivery. A temporary failure keeps the
// same digest for the next connected sample, never a queue of individual alerts.
func dispatchNight(path string, s Settings, wall time.Time, send notificationTransport) (int, string) {
	if !s.Night || !s.valid() || s.morning(wall) != 0 {
		return 0, ""
	}
	d := loadNight(path)
	if d.Due > wall.Unix() {
		return 0, ""
	}
	d.filter(s)
	body := d.report(s.Alerts)
	if d.Pair != s.pairID() || wall.Unix()-d.Due >= 86400 || body == "" {
		os.Remove(path)
		return 0, ""
	}
	code, route := send(s, "sendMessage", body, false)
	switch code {
	case 200, 400, 401, 403, 404:
		if loadNight(path).Due == d.Due {
			os.Remove(path)
		}
	}
	return code, route
}
