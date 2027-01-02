package main

import (
	"fmt"
	"html"
	"strings"
	"time"
)

// Each port has its own confirmation window. All timestamps are boot-local.
type channelState struct {
	State     string `json:",omitempty"`
	LostMS    int64  `json:",omitempty"`
	Reported  bool   `json:",omitempty"`
	Device    string `json:",omitempty"`
	Expected  int    `json:",omitempty"`
	Pending   int64  `json:",omitempty"`
	Slow      int    `json:",omitempty"`
	LastSpeed int    `json:",omitempty"`
}
type changes struct {
	morning         int64
	night           nightCounts
	bodies          []string
	related         []linkMessage
	events          []entry
	wait, speedWait int64
}

func earlier(wait *int64, ms int64) {
	if seconds := (ms + 999) / 1000; seconds > 0 && (*wait == 0 || seconds < *wait) {
		*wait = seconds
	}
}
func (c *changes) notify(body string) {
	if body != "" {
		c.bodies = append(c.bodies, body)
	}
}

type linkMessage struct{ position, channel int }

func (c *changes) notifyLink(body string, i int) {
	if body != "" {
		c.related = append(c.related, linkMessage{len(c.bodies), i})
		c.notify(body)
	}
}
func (l alertLocale) rate(speed int) string {
	if speed >= 1000 && speed%100 == 0 {
		rate := fmt.Sprintf("%g", float64(speed)/1000)
		if l != "en" {
			rate = strings.ReplaceAll(rate, ".", ",")
		}
		return rate + l.text(" Гбит/с", " Gbps")
	}
	return fmt.Sprint(speed) + l.text(" Мбит/с", " Mbps")
}

const speedDelayMS = 60000

func (d *channelState) speed(c *changes, p channel, link port, l alertLocale, ms int64, wall time.Time) {
	if d.Expected != p.Expected || link.Device != "" && d.Device != link.Device {
		d.Expected = p.Expected
		d.Device = link.Device
		d.Pending = 0
		d.Slow = 0
	}
	// No carrier or an unavailable reading is not a reduction to zero.
	// An already announced slow link can only recover on a positive reading.
	low := link.Speed < p.Expected
	if p.Expected == 0 || link.Speed <= 0 || low == (d.Slow != 0) {
		d.Pending = 0
		return
	}
	if d.Pending == 0 {
		d.Pending = ms
	}
	if left := speedDelayMS - elapsed(ms, d.Pending); left > 0 {
		earlier(&c.speedWait, left)
		return
	}
	kind := speedReduced
	title := l.text("Скорость порта снизилась", "Link speed dropped")
	from := p.Expected
	if !low {
		kind = speedNormal
		title = l.text("Скорость порта восстановлена", "Link speed restored")
		from = d.Slow
	}
	icon := "🟢"
	d.Slow = 0
	if low {
		icon = "🟡"
		d.Slow = link.Speed
	}
	if c.bundle(kind, 1) {
		d.Pending = 0
		return
	}
	body := icon + " <b>" + title + "</b>\n" + html.EscapeString(p.Label) + " · <code>" + l.rate(from) + " → " + l.rate(link.Speed) + "</code>"
	c.notify(body + "\n" + l.footer(wall.Add(-time.Duration(ms-d.Pending)*time.Millisecond), true))
	d.Pending = 0
}

// In a policy with several backups, a healthy standby must not mask a
// different standby going offline. A switch itself takes precedence.
func (m *monitor) standbys(c *changes, x snapshot, ms int64, wall time.Time, s Settings, prev monitor) {
	for i := 1; i < len(x.Ports); i++ {
		d := &m.Members[i]
		state := x.States[i]
		name := x.label(i)
		if state == "" {
			continue
		}
		if d.State != "" && state != d.State && m.Active == "wan" && prev.Active == "wan" {
			e := entry{Kind: "reserve-up", Label: name}
			if state == "offline" {
				e.Kind = "reserve-down"
				e.Delay = s.ReserveDelay
			}
			c.events = append(c.events, e)
		}
		if m.Active != "wan" || prev.Active != "wan" {
			d.LostMS = 0
			d.Reported = false
		} else if state == "online" {
			if d.Reported && !c.bundle(standbyRestored, 1) {
				c.notifyLink(x.render(s.Alerts.reserveBack(wall, elapsed(ms, d.LostMS)/1000), i), i)
			}
			d.LostMS = 0
			d.Reported = false
		} else {
			if d.State == "online" {
				d.LostMS = ms
			}
			if d.LostMS != 0 && !d.Reported {
				passed := elapsed(ms, d.LostMS)
				if left := s.ReserveDelay*1000 - passed; left > 0 {
					earlier(&c.wait, left)
				} else {
					if !c.bundle(standbyLost, 1) {
						c.notifyLink(x.render(s.Alerts.reserveLoss(wall, passed), i), i)
					}
					d.Reported = true
				}
			}
		}
		d.State = state
	}
}

func (m *monitor) collect(x snapshot, ports []port, ms int64, wall time.Time, s Settings) changes {
	c := changes{morning: s.morning(wall)}
	m.locale = s.Alerts
	prev := *m
	v := m.observe(x.links)
	multi := len(x.Ports) > 2
	if v.Active != "" {
		body, wait := m.update(x.links, ms, wall, s.Delay, s.ReserveDelay)
		e := transition(prev, *m, s)
		if v.Active == "wan2" {
			m.BackupIndex = x.Selected
		}
		if multi {
			// Standby timers are per member. Retain the single failover timer
			// across a change of backup, including a change before confirmation.
			if v.Active == "wan" {
				m.ReservePendingMS = 0
				wait = 0
				if prev.Active == "wan" || prev.PendingMS != 0 {
					body = ""
					e = entry{}
				}
			}
			m.standbys(&c, x, ms, wall, s, prev)
			if v.Active == "wan2" && prev.Active == "wan2" && prev.BackupIndex > 0 && prev.BackupIndex != x.Selected {
				e = entry{Kind: "backup-switch"}
				if prev.PendingMS == 0 && !c.bundle(changeBackup, 1) {
					from, to := html.EscapeString(x.label(prev.BackupIndex)), html.EscapeString(x.label(x.Selected))
					c.notify("🟠 <b>" + s.Alerts.text("Смена резервного канала", "Backup link changed") + "</b>\n<code>" + from + " → " + to + "</code>" + s.Alerts.footer(wall, false))
				}
			}
		}
		earlier(&c.wait, wait*1000)
		affected := 0
		if prev.Active == "offline" && prev.Before == "wan2" {
			affected = prev.BackupIndex
		} else if v.Active == "wan" && (prev.Active == "wan" || prev.PendingMS != 0) {
			affected = 1
		}
		// Restoration after total loss always goes straight to the queue.
		if body != "" && prev.Active != "offline" && c.morning != 0 {
			switch {
			case v.Active == "wan2":
				c.bundle(toBackup, 1)
			case prev.Active == "wan2" && prev.PendingMS == 0:
				c.bundle(toPrimary, 1)
			case v.Reserve == "offline":
				c.bundle(standbyLost, 1)
			default:
				c.bundle(standbyRestored, 1)
			}
		} else {
			c.notifyLink(x.render(body, m.BackupIndex), affected)
		}
		if e.Kind != "" {
			e.Label = x.label(x.activeIndex(v))
			if strings.HasPrefix(e.Kind, "reserve-") {
				e.Label = x.label(1)
			}
			c.events = append(c.events, e)
		}
	}
	for i, p := range x.Ports {
		d := &m.Members[i]
		link := ports[i]
		if i > 0 && link.Speed > 0 {
			if d.LastSpeed > 0 && d.LastSpeed != link.Speed && link.Device == d.Device {
				c.events = append(c.events, entry{Kind: "speed", Label: p.Label, From: d.LastSpeed, To: link.Speed})
			}
			d.LastSpeed = link.Speed
		}
		d.speed(&c, p, link, s.Alerts, ms, wall)
	}
	m.summarize(&c, prev, x, ms, wall, s)
	return c
}
