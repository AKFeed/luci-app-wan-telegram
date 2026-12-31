package main

import (
	"golang.org/x/sys/unix"
	"strconv"
	"time"
)

const defaultDelay int64 = 300
const defaultReserveDelay int64 = 300

func parseDelay(text string) (int64, bool) {
	switch text {
	case "0", "30", "60", "120", "300", "600", "900":
		v, e := strconv.ParseInt(text, 10, 64)
		return v, e == nil
	}
	return 0, false
}

func monotonicMS() int64 {
	var ts unix.Timespec
	if unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts) == nil {
		return ts.Nano() / 1e6
	}
	return uptime() * 1000
}

// Keep the real transition time. A pending failover has no queue record
// until a fresh policy sample confirms the same uninterrupted use of WAN2.
func (m *monitor) update(l links, ms int64, wall time.Time, delay, reserveDelay int64) (string, int64) {
	v := m.observe(l)
	if v.Active == "" {
		return "", 0
	}
	prev := m.Active
	oldReserve := m.Reserve
	pending := m.PendingMS != 0
	msg := m.step(l, ms/1000, wall)
	// Total loss and actual failover take priority over a standby-only alert.
	if v.Active != "wan" || !v.Dual {
		m.ReservePendingMS = 0
	}
	if v.Active != "wan2" {
		m.PendingMS = 0
		quietReturn := pending && prev == "wan2" && v.Active == "wan"
		if quietReturn {
			msg = ""
		}
		if v.Active == "wan" && v.Dual && (prev == "wan" || quietReturn) {
			if oldReserve == "online" && v.Reserve == "offline" {
				if reserveDelay > 0 {
					m.ReservePendingMS = ms
				} else if quietReturn {
					msg = m.locale.reserveLoss(wall, 0)
				}
			}
			if m.ReservePendingMS != 0 {
				return m.checkReserve(v.Reserve, ms, wall, reserveDelay)
			}
		}
		return msg, 0
	}
	// Restoration following total loss already identifies the recovered link.
	if prev == "offline" || prev == "" {
		m.PendingMS = 0
		return msg, 0
	}
	if prev == "wan" && delay > 0 {
		m.PendingMS = ms
		pending = true
	}
	if !pending {
		return msg, 0
	}
	passed := elapsed(ms, m.PendingMS)
	if left := delay*1000 - passed; left > 0 {
		return "", (left + 999) / 1000
	}
	m.PendingMS = 0
	return m.locale.failover(wall, passed), 0
}

func (m *monitor) checkReserve(state string, ms int64, wall time.Time, delay int64) (string, int64) {
	switch state {
	case "online":
		// No outage was announced. Suppress the matching recovery too.
		m.ReservePendingMS = 0
	case "offline":
		passed := elapsed(ms, m.ReservePendingMS)
		if left := delay*1000 - passed; left > 0 {
			return "", (left + 999) / 1000
		}
		m.ReservePendingMS = 0
		return m.locale.reserveLoss(wall, passed), 0
	}
	// An unknown state must not confirm a failure.
	return "", 0
}
