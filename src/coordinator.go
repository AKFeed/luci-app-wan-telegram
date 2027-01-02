package main

import (
	"os"
	"syscall"
)

// Cooperate only with installed region selectors. These are the same
// nonblocking flock locks the helpers take before doing network work.
func regionLocks(dir string, names []string) ([]*os.File, bool) {
	var held []*os.File
	for _, name := range names {
		f, err := os.OpenFile(dir+name+".lock", os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
		if err == nil {
			if st, e := f.Stat(); e == nil && st.Mode().IsRegular() && syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
				held = append(held, f)
				continue
			}
			f.Close()
		}
		releaseRegions(held)
		return nil, false
	}
	return held, true
}

func releaseRegions(held []*os.File) {
	for _, f := range held {
		f.Close()
	}
}
func selectors() []string {
	var names []string
	for _, name := range []string{"yt-region", "twitch-region"} {
		if st, e := os.Stat("/usr/sbin/" + name); e == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 {
			names = append(names, name)
		}
	}
	return names
}

func (m monitor) settling(up int64) bool {
	return m.QuietUntil > up && m.QuietUntil-up <= 60
}

func pendingDelivery() bool {
	return stamp(runtimeDir+"queue").Size > 0 || stamp(bootPending).Size > 0 || lockBusy("send")
}

// Never hold the sender lock during probes. Give delivery priority before
// launching each next probe, and discard results spanning a link switch.
func scanInterrupted(mode string) func() bool {
	var last fileStamp
	var quiet bool
	return func() bool {
		stampNow := stamp(monitorFile)
		if last != stampNow {
			quiet = loadMonitor(mode).settling(uptime())
			last = stampNow
		}
		return quiet || pendingDelivery()
	}
}
