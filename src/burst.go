package main

import (
	"fmt"
	"html"
	"time"
)

const burstWindowMS int64 = 30 * 60 * 1000

type burst struct {
	Start    int64
	Count    [maxChannels]int
	Duration [maxChannels]int64
}

func (b *burst) add(i int, start, now, limit int64) {
	if start <= 0 || now < start || now-start >= limit*1000 {
		return
	}
	if b.Start == 0 {
		b.Start = now
	}
	b.Count[i]++
	b.Duration[i] += now - start
}

func (b burst) count() int {
	n := 0
	for _, c := range b.Count {
		n += c
	}
	return n
}
func (l alertLocale) interruptions(n int) string {
	word := "сбоев"
	if l == "en" {
		word = "interruptions"
		if n == 1 {
			word = "interruption"
		}
	} else if n%100 < 11 || n%100 > 14 {
		switch n % 10 {
		case 1:
			word = "сбой"
		case 2, 3, 4:
			word = "сбоя"
		}
	}
	return fmt.Sprint(n) + " " + word
}

func (b burst) report(x snapshot, l alertLocale, wall time.Time) string {
	body := "🟡 <b>" + l.text("Краткие сбои связи", "Brief interruptions") + "</b>\n" +
		l.text("За 30 минут · ", "Over 30 minutes · ") + fmt.Sprint(b.count())
	for i, p := range x.Ports {
		if b.Count[i] > 0 {
			body += "\n" + html.EscapeString(p.Label) + " · " + l.interruptions(b.Count[i]) + " · " + l.duration(b.Duration[i]/1000)
		}
	}
	return body + "\n" + l.footer(wall, false)
}

// Count only silent recoveries, never full outages or confirmed alerts.
// The existing minute sampler closes the window even if there are no events.
func (m *monitor) summarize(c *changes, prev monitor, x snapshot, ms int64, wall time.Time, s Settings) {
	b := &m.Burst
	if !s.Summary {
		*b = burst{}
		return
	}
	if b.Start > 0 && elapsed(ms, b.Start) >= burstWindowMS {
		if b.count() >= 3 {
			end := wall.Add(-time.Duration(ms-b.Start-burstWindowMS) * time.Millisecond)
			c.notify(b.report(x, s.Alerts, end))
			c.events = append(c.events, entry{Kind: "summary", From: b.count()})
		}
		*b = burst{}
	}
	if m.Active != "wan" || x.WAN == "offline" {
		return
	}
	if prev.Active == "wan2" {
		b.add(0, prev.PendingMS, ms, s.Delay)
	}
	if prev.Active != "wan" {
		return
	}
	if len(x.Ports) == 2 && x.LAN == "online" {
		b.add(1, prev.ReservePendingMS, ms, s.ReserveDelay)
	}
	if len(x.Ports) > 2 {
		for i := 1; i < len(x.Ports); i++ {
			d := prev.Members[i]
			if x.States[i] == "online" && !d.Reported {
				b.add(i, d.LostMS, ms, s.ReserveDelay)
			}
		}
	}
}
