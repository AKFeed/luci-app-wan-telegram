package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const monitorFile = runtimeDir + "monitor.json"

var moscow = time.FixedZone("MSK", 10800)

// Uptime intervals remain correct when the wall clock is synchronized after
// a loss of connectivity. State is boot-local, like the delivery queue.
func uptime() int64 {
	var sys syscall.Sysinfo_t
	if syscall.Sysinfo(&sys) == nil {
		return int64(sys.Uptime)
	}
	return 0
}

type links struct{ Policy, WAN, LAN string }
type view struct {
	Active, Reserve string
	Dual            bool
}
type monitor struct {
	locale           alertLocale // rendering only, never persisted in monitor state
	Journal          journalHint
	Members          [maxChannels]channelState
	BackupIndex      int
	Mode             string
	Active           string
	Since            int64
	SeenReserve      bool
	Reserve          string
	ReserveLost      int64
	Before           string
	BackupRun        int64
	Burst            burst               `json:",omitzero"`
	Findings         [maxChannels]string `json:",omitzero"`
	QuietUntil       int64               `json:",omitempty"`
	PendingMS        int64               `json:",omitempty"`
	ReservePendingMS int64               `json:",omitempty"`
}

func parsePolicy(data string) string { return defaultNetwork().parsePolicy(data) }
func (n network) parsePolicy(data string) string {
	p := ""
	for _, line := range strings.Split(data, "\n") {
		if !strings.HasPrefix(line, "-A mwan3_policy_"+n.Policy+" ") || !strings.Contains(line, "-j MARK") {
			continue
		}
		_, tail, ok := strings.Cut(line, "--comment ")
		if !ok {
			continue
		}
		// xtables quotes multi-word members ("wan 1 1") but can emit
		// the single-token last-resort name without quotes.
		name, _, _ := strings.Cut(tail, " ")
		name = strings.Trim(name, "\"")
		switch name {
		case "default", "unreachable", "blackhole":
			name = "offline"
		default:
			if n.member(name) < 0 {
				return ""
			}
		}
		if p != "" {
			return ""
		}
		p = name
	}
	return p
}

func iface(which string) string {
	for _, path := range []string{"/var/run/mwan3/iface_state/" + which, "/var/run/mwan3track/" + which + "/STATUS"} {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		switch strings.TrimSpace(string(b)) {
		case "online":
			return "online"
		case "offline", "disabled":
			return "offline"
		}
	}
	return ""
}

// A missing or ambiguous chain is not a two-line outage. Single-WAN
// installations can use the confirmed WAN state even without this chain.
func (m monitor) observe(l links) view {
	dual := m.Mode == "dual" || (m.Mode == "auto" && (m.SeenReserve || l.LAN == "online" || l.Policy == "wan2"))
	v := view{Dual: dual}
	if !dual {
		switch l.WAN {
		case "online":
			v.Active = "wan"
		case "offline":
			v.Active = "offline"
		default:
			if l.Policy == "wan" {
				v.Active = "wan"
			}
		}
		return v
	}
	v.Reserve = l.LAN
	switch l.Policy {
	case "wan":
		if l.WAN != "offline" {
			v.Active = "wan"
		}
	case "wan2":
		if l.LAN != "offline" {
			v.Active = "wan2"
			v.Reserve = "online"
		}
	case "offline":
		if l.WAN == "offline" && l.LAN != "online" {
			v.Active = "offline"
		}
	}
	return v
}

func elapsed(now, then int64) int64 {
	if now < then {
		return 0
	}
	return now - then
}
func (m *monitor) step(l links, now int64, wall time.Time) string {
	v := m.observe(l)
	if v.Active == "" {
		return ""
	}
	previous := m.Active
	delta := elapsed(now, m.Since)
	oldReserve := m.Reserve
	downSince := m.ReserveLost
	if v.Dual && v.Reserve != "" {
		if v.Reserve == "online" {
			m.SeenReserve = true
			m.ReserveLost = 0
		}
		if v.Reserve == "offline" && oldReserve == "online" {
			m.ReserveLost = now
		}
		m.Reserve = v.Reserve
	}
	if v.Active != previous {
		// First usable connection is a baseline. No outage is inferred at boot.
		if previous == "" && v.Active == "offline" {
			return ""
		}
		m.Active = v.Active
		m.Since = now
	}
	if previous == "" {
		return ""
	}
	if v.Active == "offline" {
		if previous != "offline" {
			m.Before = previous
			m.BackupRun = 0
			if previous == "wan2" {
				m.BackupRun = delta
			}
		}
		return ""
	}
	if previous == "offline" {
		body := m.locale.restored(wall, delta, v, m.Before, m.BackupRun)
		m.Before = ""
		m.BackupRun = 0
		return body
	}
	if previous != v.Active {
		if v.Active == "wan2" {
			return m.locale.failover(wall, 0)
		}
		return m.locale.primaryBack(wall, delta, v.Reserve == "offline")
	}
	if v.Dual && v.Active == "wan" {
		if v.Reserve == "offline" && oldReserve == "online" {
			return m.locale.reserveLoss(wall, 0)
		}
		if v.Reserve == "online" && oldReserve == "offline" && downSince > 0 {
			return m.locale.reserveBack(wall, elapsed(now, downSince))
		}
	}
	return ""
}
func loadMonitor(mode string) monitor {
	var m monitor
	b, err := os.ReadFile(monitorFile)
	if err == nil && json.Unmarshal(b, &m) == nil && m.Mode == mode {
		return m
	}
	return monitor{Mode: mode}
}
func (m monitor) store() bool {
	b, err := json.Marshal(m)
	return err == nil && atomic(monitorFile, b)
}

// Called by the shell with state.lock held. Keep the existing line-based
// queue format, including its creation time, during upgrades.
func sample(watch bool) bool {
	s := config()
	if !s.valid() {
		return true
	}
	x := s.snapshot()
	ports := x.ports()
	wall := time.Now()
	// Wake the sender for a due digest even if no link changed. Avoid a
	// separate timer or a new process on every quiet minute.
	digest := s.Night && s.morning(wall) == 0 && stamp(nightFile).Size > 0
	if digest {
		fmt.Print("digest ")
	}
	if !s.Enabled {
		var hint journalHint
		hint.record(ports[0], uptime(), x.label(0), nil)
		if watch && s.needsWatch() {
			fmt.Print("watch ")
		}
		if digest || s.Startup && bootWaiting() {
			fmt.Println(loadMonitor(s.Channels).observe(x.links).Active)
		}
		return true
	}
	m := loadMonitor(s.Channels)
	m.locale = s.Alerts
	previous := m
	nowMS := monotonicMS()
	now := nowMS / 1000
	l := x.links
	if m.Active == "" {
		// A v1.0 upgrade can occur during a live failover.
		if b, err := os.ReadFile(runtimeDir + "last"); err == nil {
			fields := strings.Fields(string(b))
			if len(fields) >= 2 && fields[0] == "wan2" && m.observe(l).Active == "wan2" {
				if ts, err := strconv.ParseInt(fields[1], 10, 64); err == nil && ts >= wall.Unix()-now && ts <= wall.Unix() {
					m.Active = "wan2"
					m.Since = now - (wall.Unix() - ts)
				}
			}
		}
	}
	c := m.collect(x, ports, nowMS, wall, s)
	m.inspect(&c, previous, x, ports, s)
	// A failed counter write must never block a simultaneous outage report.
	if !addNight(nightFile, s, c.morning, c.night) {
		fmt.Fprintln(os.Stderr, "Unable to update night counters")
	}
	if previous.Active != "" && (m.Active != previous.Active || m.BackupIndex != previous.BackupIndex) {
		m.QuietUntil = now + 60
	}
	if len(c.bodies) > 0 {
		f, err := os.OpenFile(runtimeDir+"queue", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return false
		}
		var batch strings.Builder
		for _, body := range c.bodies {
			fmt.Fprintf(&batch, "%d|%s\n", wall.Unix(), strings.ReplaceAll(body, "\n", "|"))
		}
		_, err = f.WriteString(batch.String())
		if f.Close() != nil || err != nil {
			return false
		}
	}
	m.Journal.record(ports[0], uptime(), x.label(0), c.events)
	// Most periodic checks find no change. Avoid marshalling and rereading
	// the same record on each tick, including while a timer is pending.
	if previous != m && !m.store() {
		return false
	}
	active := m.observe(l).Active
	if watch && (active == "wan" || active == "wan2") && !m.settling(now) && s.needsWatch() {
		fmt.Print("watch ")
	}
	if previous.Active == "" {
		os.Remove(runtimeDir + "last")
	}
	if c.wait > 0 || c.speedWait > 0 {
		fmt.Printf("%s:%d:%d\n", active, c.wait, c.speedWait)
	} else {
		fmt.Println(active)
	}
	return true
}
