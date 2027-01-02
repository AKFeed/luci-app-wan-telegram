package main

import (
	"fmt"
	"html"
	"strings"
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

func (l alertLocale) burstPeriod(end time.Time) string {
	end = end.In(moscow)
	start := end.Add(-time.Duration(burstWindowMS) * time.Millisecond)
	date := l.text("02.01", "02 Jan")
	zone := l.text(" МСК", " MSK")
	if start.Day() != end.Day() {
		return start.Format(date+" 15:04") + " – " + end.Format(date+" 15:04") + zone
	}
	return start.Format(date+" · 15:04") + "–" + end.Format("15:04") + zone
}

func (b burst) report(x snapshot, l alertLocale, wall time.Time) string {
	var body strings.Builder
	body.WriteString("🟡 <b>" + l.text("Краткие сбои связи", "Brief interruptions") + "</b>")
	total := b.count()
	period := l.text(" за 30 минут", " in 30 minutes")
	// With one affected link its count is already the total.
	for _, n := range b.Count {
		if n > 0 && n < total {
			body.WriteString("\n<b>" + l.interruptions(total) + "</b>" + period)
			break
		}
	}
	for i, p := range x.Ports {
		n := b.Count[i]
		if n == 0 {
			continue
		}
		body.WriteString("\n\n<b>" + html.EscapeString(p.Label) + "</b> · " + l.interruptions(n))
		if n == total {
			body.WriteString(period)
		}
		label := l.text("Простой резерва", "Backup downtime")
		if i == 0 {
			label = l.text("На резерве", "Time on backup")
		}
		body.WriteString("\n" + label + " — <b>" + l.duration(b.Duration[i]/1000) + "</b>")
	}
	body.WriteString("\n\n<i>" + l.burstPeriod(wall) + "</i>")
	return body.String()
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
			if !c.bundle(briefOutages, b.count()) {
				c.notify(b.report(x, s.Alerts, end))
			}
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
