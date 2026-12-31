package main

import "testing"

func TestScanIntervals(t *testing.T) {
	if defaultScanHours != 3 {
		t.Fatal("upgraded routers must default to three hours")
	}
	for raw, expected := range map[string]int64{"0": 0, "1": 1, "3": 3, "6": 6, "12": 12, "24": 24} {
		if got, ok := parseScanHours(raw); !ok || got != expected {
			t.Fatal(raw, got)
		}
	}
	for _, bad := range []string{"", "03", "+3", "-3", "2", "25", "3600", "3.0", "3\npaused"} {
		if _, ok := parseScanHours(bad); ok {
			t.Fatal("accepted invalid interval", bad)
		}
	}
}

func scheduledPool() selection {
	return selection{Fingerprint: "a", Checked: 1800000019, Results: []nodeResult{{MS: 150, Hits: 3}}, History: map[string][]int64{"one": {150, 150, 150}}}
}

func TestScanSchedule(t *testing.T) {
	old := scheduledPool()
	for _, hours := range []int64{1, 3, 6, 12, 24} {
		due := old.Checked + hours*3600
		if scanDue(old, scanReport{}, "a", hours, due-1, 5) || !scanDue(old, scanReport{}, "a", hours, due, 6) {
			t.Fatal("restart boundary", hours)
		}
		if next := nextScanTime(old, scanReport{}, hours, old.Checked, 50); next != due+41 {
			t.Fatal("wrong cron minute", next)
		}
	}
	ok := scanReport{State: "ok", Source: "a", CompletedUp: 100}
	if scanDue(old, ok, "a", 3, old.Checked+86400, 10899) || !scanDue(old, ok, "a", 3, old.Checked-7200, 10900) {
		t.Fatal("wall clock changes must not affect a running timer")
	}
	if !scanDue(old, ok, "a", 1, old.Checked, 3700) || scanDue(old, ok, "a", 6, old.Checked, 3700) {
		t.Fatal("interval changes must use the last completion")
	}
	if scanDue(old, scanReport{}, "a", 3, 0, 20) || !scanDue(old, scanReport{}, "a", 3, 0, 10800) {
		t.Fatal("unsynchronized clock after reboot")
	}
	if scanDue(old, ok, "a", 0, old.Checked+864000, 99999) || nextScanTime(old, ok, 0, old.Checked, 100) != 0 {
		t.Fatal("subscription-only mode started a scheduled scan")
	}
	for _, hours := range []int64{0, 3} {
		if !scanDue(old, ok, "b", hours, old.Checked, 100) || !scanDue(selection{}, scanReport{}, "a", hours, old.Checked, 100) {
			t.Fatal("new subscription or empty list must still scan")
		}
		failed := scanReport{State: "unreachable", Source: "a", Retry: 700}
		if scanDue(old, failed, "a", hours, old.Checked+86400, 699) || !scanDue(old, failed, "a", hours, old.Checked, 700) || !scanDue(old, failed, "b", hours, old.Checked, 101) {
			t.Fatal("retry backoff must apply only to the same subscription")
		}
	}
	// One successful manual or subscription-driven scan also satisfies an expired timer.
	old.Checked += 10800
	ok.CompletedUp += 10800
	if scanDue(old, ok, "a", 3, old.Checked+60, ok.CompletedUp+60) {
		t.Fatal("duplicate scan")
	}
}
