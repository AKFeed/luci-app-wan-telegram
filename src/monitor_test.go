package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var mainUp = links{"wan", "online", "online"}
var noSpare = links{"wan", "online", "offline"}
var lost = links{"offline", "offline", "offline"}
var spare = links{"wan2", "offline", "online"}
var startMSK = time.Date(2026, 12, 29, 23, 59, 0, 0, moscow)

func event(t *testing.T, m *monitor, l links, sec int64, icon string, words ...string) string {
	t.Helper()
	got := m.step(l, 1000+sec, startMSK.Add(time.Duration(sec)*time.Second))
	if (icon == "" && got != "") || !strings.HasPrefix(got, icon) {
		t.Fatalf("at %d wanted %q, got %q", sec, icon, got)
	}
	for _, w := range words {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %q", w, got)
		}
	}
	if got != "" {
		if strings.Contains(got, "|") || strings.Contains(got, "<nil>") {
			t.Error(got)
		}
		h := withName("Дача <2>", got, false)
		if !strings.HasPrefix(h, icon+" <b>Дача &lt;2&gt;</b>\n<b>") {
			t.Error(h)
		}
	}
	return got
}

func TestSingleRecovery(t *testing.T) {
	for _, mode := range []string{"single", "auto"} {
		t.Run(mode, func(t *testing.T) {
			m := monitor{Mode: mode}
			event(t, &m, noSpare, 0, "")
			event(t, &m, lost, 10, "")
			event(t, &m, lost, 60, "")
			event(t, &m, links{}, 70, "")
			r := event(t, &m, noSpare, 100, "🔴", "29.12 · 23:59:10", "30.12 · 00:00:40", "1 мин 30 с", "(WAN)")
			if strings.Contains(r, "LAN2") || strings.Contains(r, "резерв") {
				t.Error(r)
			}
			event(t, &m, noSpare, 105, "")
		})
	}
}
func TestOnlyWANNoFailoverTable(t *testing.T) {
	m := monitor{Mode: "single"}
	event(t, &m, links{"", "online", ""}, 1, "")
	event(t, &m, links{"", "offline", ""}, 10, "")
	event(t, &m, links{"", "online", ""}, 41, "🔴", "31 с")
	event(t, &m, mainUp, 42, "")
	event(t, &m, noSpare, 45, "")
	event(t, &m, mainUp, 49, "")
	if m.SeenReserve {
		t.Fatal("LAN2 in single mode")
	}
}
func TestAutoDoesNotInventSpare(t *testing.T) {
	m := monitor{Mode: "auto"}
	event(t, &m, noSpare, 0, "")
	event(t, &m, noSpare, 60, "")
	event(t, &m, mainUp, 100, "")
	event(t, &m, noSpare, 120, "🟡", "LAN2", "WAN работает")
	event(t, &m, noSpare, 160, "")
	event(t, &m, mainUp, 170, "🔵", "50 с")
	event(t, &m, mainUp, 171, "")
}
func TestRegularSwitch(t *testing.T) {
	m := monitor{Mode: "dual"}
	event(t, &m, mainUp, 0, "")
	event(t, &m, spare, 10, "🟠", "WAN → LAN2")
	event(t, &m, spare, 23, "")
	event(t, &m, mainUp, 90, "🟢", "1 мин 20 с", "LAN2 → WAN")
}
func TestTwoFailuresExcludeBlackout(t *testing.T) {
	for _, back := range []links{spare, mainUp, noSpare} {
		t.Run(back.Policy+"-"+back.LAN, func(t *testing.T) {
			m := monitor{Mode: "auto"}
			event(t, &m, mainUp, 0, "")
			event(t, &m, spare, 10, "🟠")
			event(t, &m, lost, 40, "")
			event(t, &m, lost, 100, "")
			ch := "(WAN)"
			if back == spare {
				ch = "(LAN2)"
			}
			event(t, &m, back, 170, "🔴", "2 мин 10 с", "До сбоя резерв работал <b>30 с</b>", ch)
			event(t, &m, back, 173, "")
			if back == spare {
				event(t, &m, mainUp, 190, "🟢", "20 с")
			}
			if back == noSpare {
				event(t, &m, mainUp, 190, "🔵")
			}
		})
	}
}
func TestColdBoot(t *testing.T) {
	m := monitor{Mode: "dual"}
	event(t, &m, links{}, 0, "")
	event(t, &m, lost, 1, "")
	event(t, &m, mainUp, 12, "")
	event(t, &m, links{"", "offline", "offline"}, 15, "")
	event(t, &m, mainUp, 20, "")
	event(t, &m, links{"offline", "online", "offline"}, 30, "")
	event(t, &m, mainUp, 31, "")
}
func TestFullLossFromMain(t *testing.T) {
	for _, dest := range []links{spare, mainUp} {
		t.Run(dest.Policy, func(t *testing.T) {
			m := monitor{Mode: "dual"}
			event(t, &m, mainUp, 0, "")
			event(t, &m, lost, 61, "")
			event(t, &m, dest, 86466, "🔴", "1 д 5 с")
			event(t, &m, dest, 86467, "")
		})
	}
}
func TestParse(t *testing.T) {
	if parsePolicy("-A mwan3_policy_wan_failover -m comment --comment default -j MARK --set-xmark 0x3f00/0x3f00") != "offline" {
		t.Fatal("unquoted fallback")
	}
	for _, name := range []string{"wan 1 1", "wan2 1 1", "out wan2 lan2", "default", "unreachable", "blackhole"} {
		got := parsePolicy(fmt.Sprintf("-A mwan3_policy_wan_failover -m comment --comment \"%s\" -j MARK --set-xmark 0x100/0x3f00", name))
		want := map[string]string{"wan 1 1": "wan", "wan2 1 1": "wan2", "default": "offline", "unreachable": "offline", "blackhole": "offline"}[name]
		if got != want {
			t.Errorf("%q => %q", name, got)
		}
	}
}
func TestClockAdjustment(t *testing.T) {
	m := monitor{Mode: "single"}
	event(t, &m, noSpare, 0, "")
	event(t, &m, lost, 5, "")
	got := m.step(noSpare, 1065, startMSK.Add(-time.Hour))
	if !strings.Contains(got, "1 мин") || !strings.Contains(got, "22:58:00") {
		t.Error(got)
	}
}
