package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func nightSettings() Settings {
	return Settings{
		Network: defaultNetwork(), Channels: "dual", Alerts: "ru",
		Token: "123456:" + strings.Repeat("x", 32), Chat: "12345",
		Enabled: true, Startup: true, Summary: true, Night: true,
		Delay: 300, ReserveDelay: 300,
	}
}

func TestNightClock(t *testing.T) {
	s := nightSettings()
	start := time.Date(2026, 12, 31, 23, 0, 0, 0, moscow).UTC()
	end := start.Add(9 * time.Hour)
	for _, test := range []struct {
		wall time.Time
		want int64
	}{
		{start.Add(-time.Nanosecond), 0}, {start, end.Unix()},
		{start.Add(time.Hour), end.Unix()}, {end.Add(-time.Nanosecond), end.Unix()},
		{end, 0}, {end.Add(time.Hour), 0},
	} {
		if got := s.morning(test.wall); got != test.want {
			t.Errorf("%s: morning=%d, want %d", test.wall, got, test.want)
		}
	}
	s.Night = false
	if s.morning(start) != 0 {
		t.Error("opt-in required")
	}
}

func TestNightTransitions(t *testing.T) {
	s := nightSettings()
	m := monitor{Mode: s.Channels}
	at := func(seconds int64, link links) changes {
		t.Helper()
		x := s.Network.resolve(link.Policy, [maxChannels]string{link.WAN, link.LAN})
		return m.collect(x, []port{{}, {}}, seconds*1000, startMSK.Add(time.Duration(seconds)*time.Second), s)
	}
	silent := func(sec int64, l links, want nightCounts) changes {
		t.Helper()
		c := at(sec, l)
		if len(c.bodies) != 0 || c.night != want {
			t.Fatalf("at %d: %+v, want %v", sec, c, want)
		}
		return c
	}
	silent(1, mainUp, nightCounts{})
	c := silent(10, spare, nightCounts{})
	if c.wait != 300 || len(c.events) != 1 || c.events[0].Kind != "wan2" {
		t.Fatal("night mode changed delay or history", c)
	}
	silent(309, spare, nightCounts{})
	silent(310, spare, nightCounts{toBackup: 1})
	silent(311, spare, nightCounts{})
	silent(312, mainUp, nightCounts{toPrimary: 1})
	silent(320, noSpare, nightCounts{})
	silent(620, noSpare, nightCounts{standbyLost: 1})
	silent(624, mainUp, nightCounts{standbyRestored: 1})
	silent(630, lost, nightCounts{})
	c = at(637, spare)
	if len(c.bodies) != 1 || !strings.HasPrefix(c.bodies[0], s.Alerts.outageHeader()) || c.night != (nightCounts{}) {
		t.Fatal("total loss was silenced or counted twice", c)
	}
	silent(638, mainUp, nightCounts{toPrimary: 1})
	// A suppressed short failover can end with an immediate standby loss.
	s.ReserveDelay = 0
	silent(640, spare, nightCounts{})
	silent(642, noSpare, nightCounts{standbyLost: 1})
}

func TestNightBriefAndSpeed(t *testing.T) {
	s := nightSettings()
	m := monitor{Mode: s.Channels}
	s.Network.Ports[0].Expected = 1000
	tick := func(sec int64, link links, speed int) changes {
		t.Helper()
		x := s.Network.resolve(link.Policy, [maxChannels]string{link.WAN, link.LAN})
		c := m.collect(x, []port{{Speed: speed, Device: "wan"}, {}}, sec*1000, startMSK.Add(time.Duration(sec)*time.Second), s)
		if len(c.bodies) > 0 {
			t.Fatal("unexpected message", c)
		}
		return c
	}
	tick(1, mainUp, 1000)
	for i, link := range []links{spare, noSpare, spare} {
		sec := int64(10 + i*20)
		tick(sec, link, 1000)
		if tick(sec+5, mainUp, 1000).night != (nightCounts{}) {
			t.Fatal("unconfirmed event counted")
		}
	}
	tick(80, mainUp, 100)
	if tick(140, mainUp, 100).night != (nightCounts{speedReduced: 1}) {
		t.Fatal("downshift")
	}
	tick(145, mainUp, 1000)
	if tick(205, mainUp, 1000).night != (nightCounts{speedNormal: 1}) {
		t.Fatal("speed recovery")
	}
	if c := tick(1815, mainUp, 1000); c.night != (nightCounts{briefOutages: 3}) || len(c.events) != 1 || c.events[0].Kind != "summary" {
		t.Fatal(c)
	}
	if c := tick(1816, mainUp, 1000); c.night != (nightCounts{}) {
		t.Fatal("duplicate summary")
	}
}

func TestNightRetryAndCritical(t *testing.T) {
	s := nightSettings()
	for _, l := range []alertLocale{"ru", "en"} {
		body := l.restored(startMSK, 95, view{Active: "wan"}, "wan", 0) + "\n\n🔎 <b>Details</b>\n• DNS"
		if s.deferRetry(body, startMSK) != 0 {
			t.Fatal("critical retry delayed")
		}
		body = l.failover(startMSK, 300000)
		if s.deferRetry(body, startMSK) == 0 || s.deferRetry(body, startMSK.Add(10*time.Hour)) != 0 {
			t.Fatal("retry crossed quiet hours")
		}
	}
}

func TestNightStartupAndDigest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, nightName)
	pending := filepath.Join(dir, "boot.pending")
	s := nightSettings()
	due := s.morning(startMSK)
	id := sampleID("a")
	var sent []string
	code := 200
	send := func(_ Settings, method, body string, backup bool) (int, string) {
		if method != "sendMessage" || backup {
			t.Fatal("wrong delivery")
		}
		sent = append(sent, body)
		return code, "tachyon"
	}
	for i, kind := range []string{"clean", "unexpected", "panic"} {
		if !saveJSON(pending, bootNotice{ID: id, Kind: kind}) {
			t.Fatal("boot slot")
		}
		dispatchBoot(pending, s, id, "wan", startMSK, 200, true, send)
		if len(sent) != i {
			t.Fatalf("%s: sent %d", kind, len(sent))
		}
		if _, err := os.Stat(pending); !os.IsNotExist(err) {
			t.Fatal("boot slot still pending")
		}
	}
	if !strings.HasPrefix(sent[0], "⚡") || !strings.HasPrefix(sent[1], "🔴") {
		t.Fatal(sent)
	}
	sent = nil
	if !addNight(path, s, due, nightCounts{toBackup: 1, briefOutages: 4}) ||
		!addNight(path, s, due, nightCounts{toPrimary: 1, briefOutages: 3}) ||
		!holdNight(dir, s, due, earlierAlerts) {
		t.Fatal("aggregate")
	}
	morning := time.Unix(due, 0)
	dispatchNight(path, s, morning.Add(-time.Second), send)
	if len(sent) != 0 {
		t.Fatal("too soon")
	}
	code = 429
	dispatchNight(path, s, morning, send)
	if len(sent) != 1 || loadNight(path).Due != due {
		t.Fatal("digest lost on rate limit")
	}
	code = 200
	dispatchNight(path, s, morning.Add(time.Minute), send)
	dispatchNight(path, s, morning.Add(2*time.Minute), send)
	if len(sent) != 2 || sent[0] != sent[1] || loadNight(path).Due != 0 {
		t.Fatal("unexpected retry", sent)
	}
	for _, part := range []string{"Сводка за ночь", "29.12 23:00 – 30.12 08:00 МСК", "Штатные перезагрузки — <b>1</b>", "Краткие сбои — <b>7</b>", "Переходы на резерв", "Возвраты на основной канал", "Отложенные дневные уведомления"} {
		if !strings.Contains(sent[0], part) {
			t.Fatal(part, sent[0])
		}
	}
	if strings.Contains(sent[0], "скорости") || !strings.HasPrefix(withName("Home", sent[0], false), "🌅 <b>Home</b>") {
		t.Fatal(sent[0])
	}
}

func TestNightPrivacyAndExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), nightName)
	s := nightSettings()
	s.Alerts = "en"
	due := s.morning(startMSK)
	morning := time.Unix(due, 0)
	send := func(_ Settings, _ string, body string, _ bool) (int, string) {
		t.Fatalf("should not send %s", body)
		return 0, ""
	}
	dispatchNight(path, s, morning, send)
	addNight(path, s, due, nightCounts{speedReduced: 1})
	s.Chat = "23456"
	dispatchNight(path, s, morning, send)
	addNight(path, s, due, nightCounts{speedReduced: 1})
	dispatchNight(path, s, morning.Add(24*time.Hour), send)
	addNight(path, s, due, nightCounts{speedReduced: 1, cleanRestart: 1})
	s.Enabled = false
	calls := 0
	dispatchNight(path, s, morning, func(_ Settings, _ string, body string, _ bool) (int, string) {
		calls++
		if !strings.Contains(body, "Clean restarts") || strings.Contains(body, "speed") || !strings.Contains(body, "Overnight summary") {
			t.Fatal(body)
		}
		return 200, "direct"
	})
	if calls != 1 {
		t.Fatal("startup-only delivery")
	}
}

func TestNightSingleWAN(t *testing.T) {
	s := nightSettings()
	s.Channels = "single"
	s.Network.Ports = s.Network.Ports[:1]
	m := monitor{Mode: s.Channels}
	tick := func(sec int64, state string) changes {
		x := s.Network.resolve("", [maxChannels]string{state})
		return m.collect(x, []port{{}}, sec*1000, startMSK.Add(time.Duration(sec)*time.Second), s)
	}
	tick(1, "online")
	if c := tick(2, "offline"); len(c.bodies) != 0 || c.night != (nightCounts{}) {
		t.Fatal(c)
	}
	if c := tick(65, "online"); len(c.bodies) != 1 || !strings.HasPrefix(c.bodies[0], s.Alerts.outageHeader()) || c.night != (nightCounts{}) {
		t.Fatal(c)
	}
}

func TestNightMultipleBackups(t *testing.T) {
	s := nightSettings()
	s.Delay, s.ReserveDelay = 0, 0
	s.Network.Ports = append(s.Network.Ports, channel{Name: "wan3", Label: "LTE"})
	m := monitor{Mode: s.Channels}
	step := func(sec int64, active string, states [maxChannels]string, want nightCounts) {
		t.Helper()
		x := s.Network.resolve(active, states)
		c := m.collect(x, []port{{}, {}, {}}, sec*1000, startMSK.Add(time.Duration(sec)*time.Second), s)
		if len(c.bodies) != 0 || c.night != want {
			t.Fatal(sec, c)
		}
	}
	all := [maxChannels]string{"online", "online", "online"}
	step(1, "wan", all, nightCounts{})
	step(2, "wan", [maxChannels]string{"online", "offline", "offline"}, nightCounts{standbyLost: 2})
	step(3, "wan", all, nightCounts{standbyRestored: 2})
	step(4, "wan2", [maxChannels]string{"offline", "online", "online"}, nightCounts{toBackup: 1})
	step(5, "wan3", [maxChannels]string{"offline", "offline", "online"}, nightCounts{changeBackup: 1})
	step(6, "wan", all, nightCounts{toPrimary: 1})
}
