package main

import (
	"encoding/json"
	"html"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The journal lives on tmpfs. State sampling, the scanner and the Telegram
// worker have separate locks. Never take any of them inside writeJournal.
const journalFile = runtimeDir + "journal.json"
const (
	journalKeep    = 6
	journalAge     = 24 * 60 * 60
	journalLimit   = 128 // Bound tmpfs and RPC use during a burst of events.
	journalMaxSize = 1 << 20
)

type entry struct {
	Detail string `json:"detail,omitempty"`
	Label  string `json:"label,omitempty"`
	Kind   string `json:"kind"`
	Time   int64  `json:"time"`
	Up     int64  `json:"up"`
	Route  string `json:"route,omitempty"`
	Text   string `json:"text,omitempty"`
	Code   int    `json:"code,omitempty"`
	Delay  int64  `json:"delay,omitempty"`
	From   int    `json:"from,omitempty"`
	To     int    `json:"to,omitempty"`
}

type journal struct {
	Entries []entry
	Device  string
	Speed   int
	Prior   int
}

func readJournal(path string) journal {
	var j journal
	if b, err := os.ReadFile(path); err != nil || len(b) > journalMaxSize || json.Unmarshal(b, &j) != nil || len(j.Entries) > journalLimit {
		return journal{}
	}
	return j
}

func writeJournal(path string, update func(*journal) bool) bool {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return false
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		return false
	}
	j := readJournal(path)
	migrated := j.prune(uptime())
	changed := update(&j)
	// The existing minute check also takes this path with no new event.
	if j.prune(uptime()) || migrated || changed {
		return saveJSON(path, j)
	}
	return true
}

func clearHistory(path string, keepRecent bool) bool {
	return writeJournal(path, func(j *journal) bool {
		// Keep the link baseline so the next sample only logs real changes.
		if keepRecent {
			if len(j.Entries) <= journalKeep {
				return false
			}
			j.Entries = j.Entries[:journalKeep]
		} else {
			j.Entries = nil
		}
		return true
	})
}

// Entries are newest first. Keep a minimum of six, not six additional
// old events once the current day has enough entries. Uptime ignores NTP.
func (j *journal) prune(up int64) bool {
	before := len(j.Entries)
	// Migrate old scan receipts even when fewer than six real events remain.
	kept := j.Entries[:0]
	for _, e := range j.Entries {
		if e.Kind != "scan" {
			kept = append(kept, e)
		}
	}
	j.Entries = kept
	for len(j.Entries) > journalKeep && up-j.Entries[len(j.Entries)-1].Up >= journalAge {
		j.Entries = j.Entries[:len(j.Entries)-1]
	}
	return len(j.Entries) != before
}

func (j *journal) add(e entry) {
	// Keep the first failure visible without letting retries fill the journal.
	if e.Kind == "scan" {
		return
	}
	if e.Kind == "failure" && len(j.Entries) > 0 {
		prev := j.Entries[0]
		if prev.Kind == e.Kind && prev.Code == e.Code && prev.Route == e.Route {
			return
		}
	}
	// Preserve the wall second across refreshes, even at a minute boundary.
	e.Time = time.Now().Unix()
	if len(j.Entries) < journalLimit {
		j.Entries = append(j.Entries, entry{})
	}
	copy(j.Entries[1:], j.Entries)
	j.Entries[0] = e
}

func (j journal) recent(nowMS, upMS int64) []entry {
	// Subtract before truncation. sysinfo rounds uptime up to a whole second.
	// Older records have only this rounded uptime, no wall timestamp.
	boot := (nowMS - upMS) / 1000
	up := (upMS + 999) / 1000
	// Hide expired entries immediately between two periodic cleanups.
	j.prune(up)
	out := make([]entry, 0, len(j.Entries))
	for _, e := range j.Entries {
		if e.Up > up {
			continue
		}
		// Reconstruct after an NTP correction or an upgrade from 2.3.0.
		estimated := boot + e.Up
		if e.Time == 0 || e.Time < estimated-1 || e.Time > estimated+1 {
			e.Time = estimated
		}
		out = append(out, e)
	}
	return out
}

func logEvent(e entry) {
	e.Up = uptime()
	writeJournal(journalFile, func(j *journal) bool { j.add(e); return true })
}

// Read physical link speed separately from the mwan3 reachability result.
// UCI points to the underlying Ethernet device even for PPPoE on OpenWrt.
type port struct {
	Device   string `json:"-"`
	Speed    int    `json:"speed"`
	Previous int    `json:"previous,omitempty"`
}

func portSpeed(root, name string) port {
	if name == "" || len(name) > 15 || name == "." || name == ".." || strings.ContainsAny(name, "/ \t\n@") {
		return port{}
	}
	dir := root + "/" + name
	p := port{Device: name}
	if b, err := os.ReadFile(dir + "/carrier"); err == nil && strings.TrimSpace(string(b)) == "1" {
		if b, err := os.ReadFile(dir + "/speed"); err == nil {
			n, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err == nil && n > 0 && n <= 1000000 {
				p.Speed = n
			}
		}
	}
	return p
}
func (j *journal) observeSpeed(p port, up int64, label string) bool {
	if p.Device == "" {
		return false
	}
	if p.Device != j.Device {
		j.Device = p.Device
		j.Prior = 0
		j.Speed = 0
	}
	if p.Speed <= 0 || p.Speed == j.Speed {
		return false
	}
	if j.Speed > 0 {
		j.add(entry{Kind: "speed", Up: up, Label: label, From: j.Speed, To: p.Speed})
		j.Prior = j.Speed
	}
	j.Speed = p.Speed
	return true
}

func transition(prev, cur monitor, s Settings) entry {
	if cur.Active == "" {
		return entry{}
	}
	if cur.Active != prev.Active {
		e := entry{Kind: cur.Active}
		if prev.Active == "" {
			e.Kind = "start-" + cur.Active
		}
		if cur.PendingMS != 0 {
			e.Delay = s.Delay
		}
		return e
	}
	if cur.Active == "wan" && prev.Reserve != "" && prev.Reserve != cur.Reserve {
		if cur.Reserve == "online" {
			return entry{Kind: "reserve-up"}
		}
		if cur.Reserve == "offline" {
			e := entry{Kind: "reserve-down"}
			if cur.ReservePendingMS != 0 {
				e.Delay = s.ReserveDelay
			}
			return e
		}
	}
	return entry{}
}

// Only skip an idle sample if every writer left the journal untouched and
// no event can have aged out. Missing or replaced files take the full path.
type journalHint struct {
	File   fileStamp
	Next   int64
	Device string
	Speed  int
}

func (h journalHint) valid(f fileStamp, p port, up int64) bool {
	return f.Size > 0 && f == h.File && h.Device == p.Device && (p.Speed == 0 || p.Speed == h.Speed) && (h.Next == 0 || up < h.Next)
}
func (h *journalHint) record(p port, up int64, label string, events []entry) {
	if len(events) == 0 && h.valid(stamp(journalFile), p, up) {
		return
	}
	writeJournal(journalFile, func(j *journal) bool {
		changed := j.observeSpeed(p, up, label)
		// Capture the stamp under the journal lock. Any write below changes it
		// atomically, so the next observation will refresh the hint.
		*h = journalHint{File: stamp(journalFile), Device: p.Device, Speed: j.Speed}
		if len(j.Entries) > journalKeep {
			h.Next = j.Entries[len(j.Entries)-1].Up + journalAge
		}
		if changed && len(j.Entries) == 0 && len(events) == 0 {
			events = []entry{{Kind: "port", Label: label, To: p.Speed}}
		}
		for _, e := range events {
			e.Up = up
			j.add(e)
			changed = true
		}
		return changed
	})
}

func deliveryEntry(code int, route string, test bool, label, body string) entry {
	e := entry{Kind: "failure", Route: route, Code: code}
	if test {
		e.Kind = "test-failure"
	}
	if code != 200 {
		return e
	}
	e.Kind = "sent"
	if test {
		e.Kind = "test"
	}
	// Strip only our formatting tags before decoding an escaped device label.
	plain := strings.NewReplacer("<b>", "", "</b>", "", "<i>", "", "</i>", "", "<code>", "", "</code>", "").Replace(withName(label, body, route == "backup"))
	plain = html.UnescapeString(plain)
	if len(plain) <= 1024 {
		e.Text = plain
	}
	return e
}
func liveStatus(x snapshot, v view, ports []port) obj {
	j := readJournal(journalFile)
	primary := ports[0]
	if primary.Device == j.Device && primary.Speed > 0 {
		if primary.Speed == j.Speed {
			primary.Previous = j.Prior
		} else {
			primary.Previous = j.Speed
		}
	}
	var standby port
	if v.Dual && len(ports) > 1 {
		i := 1
		if x.Selected > 0 {
			i = x.Selected
		}
		standby = ports[i]
	}
	entries := j.recent(time.Now().UnixMilli(), monotonicMS())
	locale := alertLocale(uiLanguage())
	for i, e := range entries {
		if e.Detail != "" {
			entries[i].Detail = locale.explain(e.Detail)
		}
	}
	return obj{"ports": ports, "states": x.States[:len(ports)], "selected": x.activeIndex(v), "wan": x.WAN, "primary": primary, "standby": standby, "events": entries}
}
