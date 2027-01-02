package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNoScanReceipts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	entries := []entry{{Kind: "scan"}, {Kind: "scan-failed"}, {Kind: "sent"}, {Kind: "scan"}, {Kind: "wan"}, {Kind: "summary"}, {Kind: "offline"}, {Kind: "speed"}}
	if !saveJSON(path, journal{Entries: entries, Speed: 1000, Device: "wan"}) || !clearHistory(path, true) {
		t.Fatal("migration")
	}
	j := readJournal(path)
	j.add(entry{Kind: "scan"})
	if len(j.Entries) != 6 || j.Entries[0].Kind != "scan-failed" || j.Entries[5].Kind != "speed" || j.Speed != 1000 {
		t.Fatal(j)
	}
	for _, e := range j.Entries {
		if e.Kind == "scan" {
			t.Fatal(e)
		}
	}
}
func TestBriefOutages(t *testing.T) {
	for _, test := range []struct {
		count          int
		enabled, spare bool
		reports        int
	}{{1, true, false, 0}, {2, true, true, 0}, {3, true, false, 1}, {5, true, true, 1}, {3, false, true, 0}} {
		s := Settings{Channels: "dual", Network: defaultNetwork(), Summary: test.enabled, Delay: 300, ReserveDelay: 300}
		m := monitor{Mode: "dual"}
		step := func(ms int64, link links) changes {
			x := s.Network.resolve(link.Policy, [maxChannels]string{link.WAN, link.LAN})
			return m.collect(x, []port{{}, {}}, ms, startMSK.Add(time.Duration(ms)*time.Millisecond), s)
		}
		step(1000, mainUp)
		for n := 0; n < test.count; n++ {
			ms := int64(10000 + 20000*n)
			drop := spare
			if test.spare {
				drop = noSpare
			}
			if len(step(ms, drop).bodies) > 0 || len(step(ms+8000, mainUp).bodies) > 0 {
				t.Fatal("short interruption alerted")
			}
		}
		if len(step(18000+burstWindowMS-1, mainUp).bodies) > 0 {
			t.Fatal("too soon")
		}
		got := step(18000+burstWindowMS, mainUp)
		if len(got.bodies) != test.reports || m.Burst.count() != 0 {
			t.Fatal(test, got)
		}
		if test.reports == 1 && (got.events[0].Kind != "summary" || got.events[0].From != test.count || strings.Contains(got.bodies[0], "|")) {
			t.Fatal(got)
		}
		if len(step(18000+2*burstWindowMS, mainUp).bodies) > 0 {
			t.Fatal("duplicate")
		}
	}
}
func TestBurstLimits(t *testing.T) {
	b := burst{}
	b.add(0, 1000, 301000, 300)
	b.add(0, 1000, 1000, 0)
	b.add(1, 0, 2000, 300)
	if b.count() != 0 {
		t.Fatal(b)
	}
	s := Settings{Summary: true, Delay: 300, ReserveDelay: 300}
	m := monitor{Active: "wan"}
	prev := monitor{Active: "offline", PendingMS: 100}
	x := defaultNetwork().resolve("wan", [maxChannels]string{"online", "online"})
	x.Ports = append(x.Ports, channel{Label: "Test & LTE"})
	x.States[2] = "online"
	var c changes
	m.summarize(&c, prev, x, 1000, time.Now(), s)
	if m.Burst.count() != 0 {
		t.Fatal("counted full outage")
	}
	prev.Active = "wan"
	prev.Members[2] = channelState{State: "offline", LostMS: 500}
	for i := range 3 {
		m.summarize(&c, prev, x, int64(i+1)*1000, time.Now(), s)
	}
	if m.Burst.Count[2] != 3 || !strings.Contains(m.Burst.report(x, "en", time.Now()), "Test &amp; LTE") {
		t.Fatal(m.Burst)
	}
}
func TestDiagnostics(t *testing.T) {
	down := false
	d := lineStatus{Up: &down, Proto: "pppoe"}
	if physicalReason("0", port{}, 0, d) != "carrier" || physicalReason("1", port{}, 0, d) != "ppp" || physicalReason("1", port{Speed: 100}, 1000, lineStatus{}) != "slow" {
		t.Fatal("diagnosis order")
	}
	for _, lang := range []alertLocale{"ru", "en"} {
		text := lang.explain("gateway dns icmp proxy ppp carrier down slow")
		if strings.ContainsAny(text, "<>|") || !strings.Contains(text, "PPPoE") || !strings.Contains(text, "DNS") {
			t.Fatal(text)
		}
		m := monitor{}
		m.Findings[0] = "ppp"
		c := changes{}
		c.notifyLink("message", 0)
		x := defaultNetwork().resolve("wan", [maxChannels]string{"online", "online"})
		m.inspect(&c, monitor{}, x, []port{{}, {}}, Settings{Alerts: lang})
		if !strings.Contains(c.bodies[0], "PPPoE") || m.Findings[0] != "" {
			t.Fatal(c, m)
		}
	}
}
func TestSelectorLocks(t *testing.T) {
	dir := t.TempDir() + "/"
	one, ok := regionLocks(dir, []string{"twitch-region"})
	if !ok {
		t.Fatal("first lock")
	}
	if _, ok = regionLocks(dir, []string{"yt-region", "twitch-region"}); ok {
		t.Fatal("overlap")
	}
	two, ok := regionLocks(dir, []string{"yt-region"})
	if !ok {
		t.Fatal("orphaned lock")
	}
	releaseRegions(one)
	releaseRegions(two)
	if e := os.Symlink(dir+"yt-region.lock", dir+"bad.lock"); e == nil {
		if _, ok = regionLocks(dir, []string{"bad"}); ok {
			t.Fatal("followed symlink")
		}
	}
	m := monitor{QuietUntil: 200}
	if !m.settling(145) || m.settling(200) || m.settling(10) {
		t.Fatal("settle")
	}
	report := scanReport{State: "deferred", Retry: 130, Inputs: &scanInputs{}}
	if !report.unchanged(scanInputs{}, 0, 101) || report.unchanged(scanInputs{}, 0, 131) || !scanDue(selection{Fingerprint: "a", Results: []nodeResult{{}}, History: map[string][]int64{"one": {1}}}, report, "a", 0, 200, 132) {
		t.Fatal("deferred forever")
	}
}
func TestUpgradeRecovery(t *testing.T) {
	for _, v := range []struct{ fail, health, want, steps string }{
		{"", "", "updated", "simulate commit"},
		{"simulate", "", "opkg", "simulate"},
		{"commit", "", "rolled_back", "simulate commit restore"},
		{"", "new", "rolled_back", "simulate commit restore"},
		{"restore", "new", "restore_failed", "simulate commit restore"},
		{"", "both", "restore_failed", "simulate commit restore"},
		{"", "old", "unhealthy", ""},
	} {
		var calls []string
		apply := func(op string, p []string) bool {
			calls = append(calls, op)
			if (op == "restore") != (p[0] == "old") {
				t.Fatal("wrong package set")
			}
			return op != v.fail
		}
		check := func(s string, vpn bool) bool {
			if !vpn {
				t.Fatal("lost module")
			}
			if len(calls) == 0 {
				return v.health != "old"
			}
			return v.health != "both" && (s == version || v.health != "new")
		}
		got := upgradeTransaction([]string{"new", "vpn"}, []string{"old", "vpn"}, "99.0.0-r1", apply, check)
		if got != v.want || strings.Join(calls, " ") != v.steps {
			t.Fatal(v, got, calls)
		}
	}
	if upgradeTransaction([]string{"new"}, nil, "99.0.0-r1", nil, nil) != "no_backup" {
		t.Fatal("unsafe start")
	}
}
