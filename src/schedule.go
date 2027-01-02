package main

import (
	"strconv"
	"syscall"
)

// Volatile hints only. Any uncertainty falls back to the full fingerprint
// and the normal deadline calculation. Atomic replacements change the inode.
type fileStamp struct {
	Dev, Ino                uint64
	Size, Modified, Changed int64
}
type scanInputs [3]fileStamp

func stamp(path string) fileStamp {
	var s syscall.Stat_t
	if syscall.Stat(path, &s) != nil || s.Mode&syscall.S_IFMT != syscall.S_IFREG || s.Size <= 0 {
		return fileStamp{}
	}
	return fileStamp{uint64(s.Dev), uint64(s.Ino), s.Size, s.Mtim.Nano(), s.Ctim.Nano()}
}

func inputs() scanInputs {
	return scanInputs{stamp(liveConfig), stamp(sourceYAML), stamp(routeFile)}
}

func (r scanReport) unchanged(files scanInputs, hours, up int64) bool {
	if r.State == "deferred" && r.Retry > up && r.Retry-up <= 30 && r.Inputs != nil && *r.Inputs == files {
		return true
	}
	if r.State != "ok" || r.Inputs == nil || *r.Inputs != files || r.CompletedUp <= 0 || up < r.CompletedUp {
		return false
	}
	for _, file := range files {
		if file.Size <= 0 {
			return false
		}
	}
	return hours == 0 || up-r.CompletedUp < hours*3600
}

const defaultScanHours = 3

func parseScanHours(text string) (int64, bool) {
	switch text {
	case "0", "1", "3", "6", "12", "24":
		n, _ := strconv.ParseInt(text, 10, 64)
		return n, true
	}
	return 0, false
}

// scan.json is on tmpfs. Use uptime within a boot so an NTP correction
// cannot create a burst of probes. After reboot, use the saved route time.
func scanRemaining(old selection, prior scanReport, hours, now, up int64) int64 {
	age := now - old.Checked
	if prior.State == "ok" && prior.Source == old.Fingerprint && prior.CompletedUp > 0 && prior.CompletedUp <= up {
		age = up - prior.CompletedUp
	} else if age < 0 {
		// The clock may not have synchronized yet. Bound the wait by uptime.
		age = up
	}
	return max(0, hours*3600-age)
}

func scanDue(old selection, prior scanReport, id string, hours, now, up int64) bool {
	// A deferred manual check must also resume in subscription-only mode.
	// unchanged() already filters the debounce for matching input files.
	if prior.State == "deferred" {
		return true
	}
	if prior.Source == id && prior.Retry > up {
		return false
	}
	if old.Fingerprint != id || len(old.Results) == 0 || len(old.History) == 0 ||
		(prior.Source == id && prior.State != "" && prior.State != "ok") {
		return true
	}
	return hours > 0 && (old.Checked <= 0 || scanRemaining(old, prior, hours, now, up) == 0)
}

// The existing watchdog runs at minute boundaries. A subscription refresh
// or a manual scan can move this estimate forward.
func nextScanTime(old selection, prior scanReport, hours, now, up int64) int64 {
	if hours == 0 || old.Checked <= 0 || (prior.State != "" && prior.State != "ok") {
		return 0
	}
	remaining := scanRemaining(old, prior, hours, now, up)
	return (now + max(1, remaining) + 59) / 60 * 60
}

// Turn the common minute tick into a metadata check in the existing sampler.
// The asynchronous worker still takes scan.lock and rechecks every condition.
func (s Settings) needsWatch() bool {
	if !s.usePool() || !hasVPN() {
		return false
	}
	files := inputs()
	return files[0].Size > 0 && !scanStatus().unchanged(files, s.ScanHours, uptime())
}
