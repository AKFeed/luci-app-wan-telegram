package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDelayBoundary(t *testing.T) {
	m := monitor{Mode: "dual"}
	ms := int64(10000301)
	m.update(mainUp, ms-9000, startMSK, 300, 0)
	tick := func(offset, expected int64, alert bool) {
		t.Helper()
		text, wait := m.update(spare, ms+offset, startMSK.Add(time.Duration(offset)*time.Millisecond), 300, 0)
		if wait != expected || alert != (text != "") {
			t.Fatalf("offset=%d wait=%d text=%q", offset, wait, text)
		}
		if alert && (!strings.Contains(text, "5 мин") || !strings.Contains(text, "29.12 · 23:59:00") || !strings.HasPrefix(text, "🟠")) {
			t.Error(text)
		}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		m = monitor{}
		if err = json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
	}
	tick(0, 300, false)
	tick(30000, 270, false)
	tick(299999, 1, false)
	tick(300000, 0, true)
	tick(300000, 0, false)
	tick(340000, 0, false)
	body, wait := m.update(mainUp, ms+385000, startMSK.Add(385*time.Second), 300, 0)
	if wait != 0 || !strings.HasPrefix(body, "🟢") || !strings.Contains(body, "6 мин 25 с") {
		t.Errorf("duration %q", body)
	}
	body, _ = m.update(mainUp, ms+386000, startMSK, 300, 0)
	if body != "" {
		t.Fatal("duplicate return")
	}
}
func TestDelayReplay(t *testing.T) {
	for _, mode := range []string{"auto", "dual"} {
		t.Run(mode, func(t *testing.T) {
			m := monitor{Mode: mode}
			const day = int64(200000000)
			for _, at := range [][2]int64{{0, 146}, {7127, 267}, {7500, 144}} {
				start := day + at[0]*1000
				if text, _ := m.update(mainUp, start-1, startMSK, 300, 0); text != "" {
					t.Fatal(text)
				}
				for sec := int64(0); sec < at[1]; sec++ {
					text, wait := m.update(spare, start+sec*1000, startMSK, 300, 0)
					if text != "" || wait != 300-sec {
						t.Fatal("unexpected event", text, wait)
					}
				}
				text, wait := m.update(mainUp, start+at[1]*1000, startMSK, 300, 0)
				if text != "" || wait != 0 || m.PendingMS != 0 {
					t.Fatal("orphaned return")
				}
			}
		})
	}
}
func TestDelayRestartAndClockChange(t *testing.T) {
	m := monitor{Mode: "auto"}
	m.update(mainUp, 1000, startMSK, 300, 0)
	m.update(spare, 2000, startMSK, 300, 0)
	if msg, w := m.update(mainUp, 301999, startMSK.Add(time.Hour), 300, 0); msg != "" || w != 0 {
		t.Fatal(msg, w)
	}
	m.update(spare, 302500, startMSK, 300, 0)
	if msg, w := m.update(spare, 303000, startMSK.Add(2*time.Hour), 300, 0); msg != "" || w != 300 {
		t.Fatal(msg, w)
	}
	if msg, w := m.update(links{}, 602500, startMSK, 300, 0); msg != "" || w != 0 {
		t.Fatal("unknown route must not trigger")
	}
	if msg, w := m.update(mainUp, 603000, startMSK, 300, 0); msg != "" || w != 0 {
		t.Fatal("late sample must not send an expired event")
	}
}
func TestDelayOutage(t *testing.T) {
	m := monitor{Mode: "auto"}
	m.update(mainUp, 1000, startMSK, 300, 0)
	m.update(spare, 2000, startMSK, 300, 0)
	if msg, w := m.update(lost, 42000, startMSK, 300, 0); msg != "" || w != 0 || m.PendingMS != 0 {
		t.Fatal("did not cancel")
	}
	msg, _ := m.update(mainUp, 54000, startMSK, 300, 0)
	if !strings.HasPrefix(msg, "🔴") || !strings.Contains(msg, "12 с") || !strings.Contains(msg, "40 с") {
		t.Fatal(msg)
	}
	msg, _ = m.update(noSpare, 58000, startMSK, 300, 0)
	if !strings.HasPrefix(msg, "🟡") {
		t.Fatal(msg)
	}
	msg, _ = m.update(mainUp, 66000, startMSK, 300, 0)
	if !strings.HasPrefix(msg, "🔵") {
		t.Fatal(msg)
	}
}
func TestDelayOptions(t *testing.T) {
	for _, s := range []string{"0", "30", "60", "120", "300", "600", "900"} {
		v, ok := parseDelay(s)
		if !ok {
			t.Fatal(s)
		}
		m := monitor{Mode: "auto"}
		m.update(mainUp, 1000, startMSK, v, 0)
		msg, w := m.update(spare, 2000, startMSK, v, 0)
		if w != v || (v == 0) != strings.HasPrefix(msg, "🟠") {
			t.Fatal(s, msg, w)
		}
	}
	for _, s := range []string{"-1", "", "5m", "301", "10", "1\npaused"} {
		if _, ok := parseDelay(s); ok {
			t.Fatal(s)
		}
	}
}

func TestStandbyFilter(t *testing.T) {
	for _, mode := range []string{"auto", "dual"} {
		t.Run(mode, func(t *testing.T) {
			m := monitor{Mode: mode}
			tick := func(l links, ms, wantWait int64, icon string, words ...string) {
				t.Helper()
				body, wait := m.update(l, 8500000+ms, startMSK.Add(time.Duration(ms)*time.Millisecond), 30, 300)
				if wait != wantWait || (icon == "" && body != "") || !strings.HasPrefix(body, icon) {
					t.Fatalf("at %d wanted %s/%d, got %q/%d", ms, icon, wantWait, body, wait)
				}
				for _, w := range words {
					if !strings.Contains(body, w) {
						t.Fatalf("missing %q in %q", w, body)
					}
				}
				raw, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				m = monitor{}
				if err = json.Unmarshal(raw, &m); err != nil {
					t.Fatal(err)
				}
			}
			tick(noSpare, 0, 0, "")
			tick(noSpare, 320000, 0, "")
			tick(mainUp, 321000, 0, "")
			tick(noSpare, 330000, 300, "")
			tick(mainUp, 370000, 0, "") // real 40 s interruption
			tick(noSpare, 400000, 300, "")
			tick(noSpare, 630000, 70, "") // wake from first timer
			tick(noSpare, 699999, 1, "")
			tick(noSpare, 700000, 0, "🟡", "5 мин", "WAN работает", "30.12 · 00:05:40")
			tick(noSpare, 700000, 0, "")
			tick(noSpare, 770000, 0, "")
			tick(mainUp, 790000, 0, "🔵", "6 мин 30 с")
			tick(mainUp, 790001, 0, "")
			tick(noSpare, 800000, 300, "")
			tick(links{"wan", "online", ""}, 1100000, 0, "")
			tick(links{}, 1100100, 0, "")
			tick(mainUp, 1101100, 0, "")
			tick(noSpare, 1120000, 300, "")
			tick(lost, 1140000, 0, "")
			tick(mainUp, 1160000, 0, "🔴", "20 с")
			tick(noSpare, 1170000, 300, "")
			tick(spare, 1180000, 30, "")
			tick(spare, 1210000, 0, "🟠")
			tick(mainUp, 1220000, 0, "🟢")
			tick(spare, 1240000, 30, "")
			tick(noSpare, 1250000, 300, "")
			tick(mainUp, 1260000, 0, "")
			tick(mainUp, 1600000, 0, "")
		})
	}
}
func TestStandbyOptions(t *testing.T) {
	for _, d := range []int64{0, 30, 60, 120, 300, 600, 900} {
		m := monitor{Mode: "dual"}
		m.update(mainUp, 1000, startMSK, 300, d)
		body, wait := m.update(noSpare, 2500, startMSK, 300, d)
		if wait != d || (d == 0) != strings.HasPrefix(body, "🟡") {
			t.Fatal(d, body, wait)
		}
		body, wait = m.update(noSpare, 2500+d*1000, startMSK.Add(time.Hour), 300, d)
		if wait != 0 || (d != 0) != strings.HasPrefix(body, "🟡") {
			t.Fatal(d, body, wait)
		}
		body, _ = m.update(mainUp, 3000+d*1000, startMSK, 300, d)
		if !strings.HasPrefix(body, "🔵") {
			t.Fatal(d, body)
		}
	}
	m := monitor{Mode: "single"}
	m.update(mainUp, 1000, startMSK, 300, 300)
	if body, wait := m.update(noSpare, 2000, startMSK, 300, 300); body != "" || wait != 0 {
		t.Fatal(body, wait)
	}
	// An existing outage already reported by a previous version must not be announced twice.
	m = monitor{Mode: "auto", Active: "wan", SeenReserve: true, Reserve: "offline", ReserveLost: 20}
	if body, wait := m.update(noSpare, 500000, startMSK, 300, 300); body != "" || wait != 0 {
		t.Fatal(body, wait)
	}
	if body, _ := m.update(mainUp, 530000, startMSK, 300, 300); !strings.HasPrefix(body, "🔵") {
		t.Fatal(body)
	}
}
