package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestEnglishAlerts(t *testing.T) {
	l := alertLocale("en")
	m := monitor{Mode: "dual", locale: l}
	cases := []struct {
		link links
		at   int64
		want string
	}{
		{mainUp, 0, ""},
		{spare, 1, "Switched to backup"},
		{mainUp, 63, "Time on backup · <b>1 min 2 s</b>"},
		{noSpare, 68, "LAN2 has no internet access."},
		{mainUp, 132, "LAN2 was offline for <b>1 min 4 s</b>"},
		{spare, 153, "Switched to backup"},
		{lost, 178, ""},
		{noSpare, 182, "Time on backup before the outage · <b>25 s</b>"},
		{lost, 210, ""},
		{spare, 240, "Back online via backup link (LAN2)"},
		{noSpare, 250, "Backup is currently offline."},
	}
	for _, c := range cases {
		body := m.step(c.link, c.at+1000, startMSK.Add(time.Duration(c.at)*time.Second))
		checkBody(t, body, c.want)
	}
	checkBody(t, l.testMessage("wan", startMSK), "The primary WAN is active.")
	msg := withName("Lab & Co", l.testMessage("wan2", startMSK), true)
	checkBody(t, msg, "Sent via the standalone VPN without Tachyon.")
	if !strings.Contains(msg, "Lab &amp; Co") || !strings.Contains(msg, "LAN2") {
		t.Fatal(msg)
	}
	if !strings.Contains(l.testMessage("wan", startMSK), "29 Dec · 23:59:00 MSK") {
		t.Fatal("time")
	}
}
func checkBody(t *testing.T, body, part string) {
	t.Helper()
	if (part == "" && body != "") || !strings.Contains(body, part) || strings.Contains(body, "|") || strings.ContainsAny(body, "АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯабвгдеёжзийклмнопрстуфхцчшщъыьэюя") {
		t.Fatalf("expected %q in English alert %q", part, body)
	}
}
func TestEnglishBootAndUnits(t *testing.T) {
	l := alertLocale("en")
	for kind, want := range map[string]string{"clean": "Clean reboot", "panic": "Linux kernel panic", "unexpected": "Unexpected shutdown"} {
		checkBody(t, l.bootMessage(kind, "wan", startMSK, 140, true), want)
		checkBody(t, l.bootMessage(kind, "wan2", startMSK, 145, false), "The clock has not synced yet.")
	}
	if l.duration(0) != "less than 1 s" || l.duration(90061) != "1 d 1 h 1 min 1 s" {
		t.Fatal("duration")
	}
}
func TestLocaleDuringDelayedEvents(t *testing.T) {
	for _, c := range []struct {
		link links
		want string
	}{{spare, "On backup for <b>5 min</b>"}, {noSpare, "LAN2 has been offline for <b>5 min</b>"}} {
		m := monitor{Mode: "dual"}
		m.update(mainUp, 1000, startMSK, 300, 300)
		body, wait := m.update(c.link, 2000, startMSK, 300, 300)
		if body != "" || wait != 300 {
			t.Fatal("timer")
		}
		m.locale = "en"
		body, wait = m.update(c.link, 302000, startMSK.Add(5*time.Minute), 300, 300)
		if wait != 0 || !strings.Contains(body, "Since 29 Dec · 23:59:00 MSK") {
			t.Fatal(body)
		}
		checkBody(t, body, c.want)
	}
}
func TestIndependentLanguageFiles(t *testing.T) {
	dir := t.TempDir()
	ui, msg := dir+"/language", dir+"/alert-language"
	if readLanguage(msg, "ru") != "ru" || readLanguage(ui, "") != "" {
		t.Fatal("defaults")
	}
	for _, lang := range []string{"ru", "en"} {
		os.WriteFile(ui, []byte(lang), 0600)
		for _, alert := range []string{"ru", "en"} {
			os.WriteFile(msg, []byte(alert+"\n"), 0600)
			if readLanguage(msg, "ru") != alert || readLanguage(ui, "") != lang {
				t.Fatal(lang, alert)
			}
		}
	}
	os.WriteFile(msg, []byte("de"), 0600)
	if readLanguage(msg, "ru") != "ru" {
		t.Fatal("fallback")
	}
}
