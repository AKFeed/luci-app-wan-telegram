package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPortAndDownshift(t *testing.T) {
	root := t.TempDir()
	d := filepath.Join(root, "wan")
	os.Mkdir(d, 0700)
	os.WriteFile(d+"/carrier", []byte("1\n"), 0600)
	os.WriteFile(d+"/speed", []byte("1000\n"), 0600)
	var j journal
	p := portSpeed(root, "wan")
	if p.Speed != 1000 || !j.observeSpeed(p, 10, "WAN") || j.observeSpeed(p, 20, "WAN") || len(j.Entries) != 0 {
		t.Fatal(j, p)
	}
	os.WriteFile(d+"/carrier", []byte("0\n"), 0600)
	if j.observeSpeed(portSpeed(root, "wan"), 30, "WAN") || j.Speed != 1000 {
		t.Fatal(j)
	}
	if !j.observeSpeed(port{"wan", 100, 0}, 40, "WAN") || j.Prior != 1000 || j.Entries[0].To != 100 {
		t.Fatal(j)
	}
	j.observeSpeed(port{"other", 100, 0}, 50, "WAN")
	if j.Prior != 0 || len(j.Entries) != 1 {
		t.Fatal(j)
	}
	for _, x := range []string{"", "..", "../wan", "wan.1/../../wan", "@wan", "wan wan2"} {
		if portSpeed(root, x).Device != "" {
			t.Fatal(x)
		}
	}
}
func TestJournalTmp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "j")
	var group sync.WaitGroup
	for i := 0; i < journalLimit+2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			writeJournal(path, func(j *journal) bool { j.add(entry{Kind: "sent", Up: uptime()}); return true })
		}()
	}
	group.Wait()
	j := readJournal(path)
	if len(j.Entries) != journalLimit {
		t.Fatal(j)
	}
	j.add(entry{Kind: "failure"})
	j.add(entry{Kind: "failure"})
	if j.Entries[1].Kind != "sent" {
		t.Fatal("duplicate retry")
	}
	if f, err := os.Stat(path); err != nil || f.Mode().Perm() != 0600 {
		t.Fatal("permissions")
	}
}
func TestTimeline(t *testing.T) {
	m := monitor{Mode: "dual"}
	m.step(mainUp, 5, startMSK)
	before := m
	m.update(spare, 10000, startMSK, 300, 300)
	if e := transition(before, m, Settings{Delay: 300}); e.Kind != "wan2" || e.Delay != 300 {
		t.Fatal(e)
	}
	before = m
	m.update(mainUp, 20000, startMSK, 300, 300)
	if e := transition(before, m, Settings{}); e.Kind != "wan" {
		t.Fatal(e)
	}
	before = m
	m.update(noSpare, 30000, startMSK, 300, 300)
	if e := transition(before, m, Settings{ReserveDelay: 300}); e.Kind != "reserve-down" || e.Delay != 300 {
		t.Fatal(e)
	}
	e := deliveryEntry(200, "backup", true, "Home & test", alertLocale("en").testMessage("wan", startMSK))
	if !strings.Contains(e.Text, "Home & test") || strings.Contains(e.Text, "<b>") || !strings.Contains(e.Text, "standalone VPN") {
		t.Fatal(e)
	}
	b, _ := json.Marshal(deliveryEntry(403, "direct", false, "secret", "private"))
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "private") {
		t.Fatal(string(b))
	}
}

func TestJournalMinuteBoundary(t *testing.T) {
	// Boot at 940.750. A v2.3.0 event at uptime 20 falls at 16:00.
	j := journal{Entries: []entry{{Up: 20}, {Up: 20, Time: 959}}}
	for _, ms := range []int64{0, 240, 260, 999, 1000} {
		got := j.recent(1000750+ms, 60000+ms)
		if len(got) != 2 || got[0].Time != 960 || got[1].Time != 959 {
			t.Fatalf("refresh at %d ms changed the minute: %+v", ms, got)
		}
	}
	// The boot clock may initially be wrong until NTP becomes available.
	if got := j.recent(1060750, 60000); got[1].Time != 1020 {
		t.Fatal(got)
	}
}

func TestJournalRetention(t *testing.T) {
	const now = journalAge + 600
	var j journal
	for i := 0; i < 40; i++ {
		j.add(entry{Kind: "sent", Up: int64(580 + i)})
	}
	fresh := j.recent(123456000, now*1000)
	if len(fresh) != 19 || fresh[0].Up != 619 || fresh[18].Up != 601 {
		t.Fatalf("wrong boundary: %+v", fresh)
	}
	if len(j.Entries) != 40 || !j.prune(now) || len(j.Entries) != 19 || j.prune(now) {
		t.Fatal("read must not mutate disk state and repeated cleanup must be a no-op")
	}
	if !j.prune(now+16) || len(j.Entries) != 6 || j.Entries[5].Up != 614 {
		t.Fatal("keep six newest across the cutoff")
	}
	if j.prune(now+2*journalAge) || len(j.Entries) != 6 {
		t.Fatal("quiet days must keep the six latest")
	}
	j.add(entry{Kind: "port", Up: now + 2*journalAge})
	if !j.prune(now+2*journalAge) || len(j.Entries) != 6 || j.Entries[5].Up != 615 {
		t.Fatal("new event must displace the oldest retained event")
	}
	if len(j.recent(123456000, 1000)) != 0 {
		t.Fatal("discard events from a different boot")
	}
}

func TestClearHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal")
	j := journal{Device: "wan", Speed: 100, Prior: 1000}
	for i := 0; i < journalKeep+2; i++ {
		j.add(entry{Kind: "sent", Text: "old message", Up: uptime()})
	}
	if !saveJSON(path, j) || !clearHistory(path, false) || !clearHistory(path, false) {
		t.Fatal("clear must also succeed for an empty journal")
	}
	got := readJournal(path)
	if len(got.Entries) != 0 || got.Speed != 100 || got.Prior != 1000 || got.Device != "wan" {
		t.Fatal("clear must remove every event and preserve the port baseline", got)
	}
	if got.observeSpeed(port{Device: "wan", Speed: 100}, 20, "WAN") {
		t.Fatal("unchanged speed must not repopulate history")
	}
	if !writeJournal(path, func(j *journal) bool {
		return j.observeSpeed(port{Device: "wan", Speed: 1000}, 30, "WAN")
	}) {
		t.Fatal("write after clear")
	}
	events := readJournal(path).Entries
	if len(events) != 1 || events[0].From != 100 || events[0].To != 1000 {
		t.Fatal("expected only the new speed change", events)
	}
	if clearHistory(filepath.Join(path, "missing"), true) || clearHistory(t.TempDir(), false) {
		t.Fatal("lock and write failures must reach the caller")
	}
}

func TestTrimHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal")
	for _, count := range []int{0, 1, journalKeep, journalKeep + 1, journalLimit} {
		j := journal{Device: "wan", Speed: 100, Prior: 1000}
		for i := 0; i < count; i++ {
			// Several events may share a timestamp. Preserve their actual order.
			j.add(entry{Kind: "sent", Text: "notice", Code: i, Up: uptime()})
		}
		if !saveJSON(path, j) || !clearHistory(path, true) || !clearHistory(path, true) {
			t.Fatal("trim failed", count)
		}
		got := readJournal(path)
		if len(got.Entries) != min(count, journalKeep) || got.Device != j.Device || got.Speed != j.Speed || got.Prior != j.Prior {
			t.Fatal("wrong number of events or lost port data", count, got)
		}
		for i, e := range got.Entries {
			if e != j.Entries[i] {
				t.Fatal("newest entries changed", count, i)
			}
		}
	}
	if !clearHistory(path, false) || len(readJournal(path).Entries) != 0 {
		t.Fatal("full clear must still remove the retained entries")
	}
}

func TestJournalIdleSweep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal")
	var j journal
	for i := 0; i < 9; i++ {
		j.add(entry{Kind: "sent", Up: uptime() - journalAge - 30})
	}
	j.Speed = 1000
	if !saveJSON(path, j) {
		t.Fatal("seed journal")
	}
	writeJournal(path, func(*journal) bool { return false })
	got := readJournal(path)
	if len(got.Entries) != journalKeep || got.Speed != 1000 {
		t.Fatal("idle cleanup did not persist or lost link state")
	}
}
