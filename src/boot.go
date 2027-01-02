package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const bootMarker = configDir + "boot.json"
const bootPending = runtimeDir + "boot.pending"

type bootState struct {
	ID     string
	Clean  bool
	Panics []string
}
type bootNotice struct {
	ID   string
	Kind string
}

func bootID() string {
	raw, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	id := strings.TrimSpace(string(raw))
	if !validBootID(id) {
		return ""
	}
	return id
}

// Only kernel-generated panic headers count. Never send or store dump text.
// Keep fingerprints so that old pstore records cannot trigger a second alert.
func panicIDs(dir string) []string {
	var ids []string
	paths, _ := filepath.Glob(filepath.Join(dir, "dmesg-ramoops-*"))
	for _, p := range paths {
		info, e := os.Lstat(p)
		if e != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			continue
		}
		data, e := os.ReadFile(p)
		if e == nil && panicHeader(data) {
			ids = append(ids, fmt.Sprintf("%x", sha256.Sum256(data)))
		}
	}
	return ids
}
func classifyBoot(old, cur bootState) string {
	if !validBootID(old.ID) || old.ID == cur.ID || !validBootID(cur.ID) {
		return ""
	}
	for _, now := range cur.Panics {
		known := false
		for _, prior := range old.Panics {
			if prior == now {
				known = true
				break
			}
		}
		if !known {
			return "panic"
		}
	}
	if old.Clean {
		return "clean"
	}
	return "unexpected"
}

func writeMarker(path string, s bootState) bool {
	data, err := json.Marshal(s)
	if err != nil || !atomic(path, data) {
		return false
	}
	// Persist the rename as well as the contents before power-off.
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return false
	}
	defer d.Close()
	return d.Sync() == nil
}

// Invoked with state.lock held. 'arm' and 'install' never synthesize boots.
// A package upgrade, service restart or duplicated hook retains the boot ID.
func markBoot(action, id, marker, pending, dir string) bool {
	if !validBootID(id) {
		return false
	}
	var prev bootState
	b, e := os.ReadFile(marker)
	if e != nil && !os.IsNotExist(e) {
		return false
	}
	if json.Unmarshal(b, &prev) != nil {
		prev = bootState{}
	}
	if action == "shutdown" {
		if prev.ID != id || prev.Clean {
			return true
		}
		prev.Clean = true
		return writeMarker(marker, prev)
	}
	if prev.ID == id && action != "arm" {
		return true
	}
	cur := bootState{ID: id, Panics: panicIDs(dir)}
	kind := classifyBoot(prev, cur)
	if action == "boot" && kind != "" {
		data, e := json.Marshal(bootNotice{ID: id, Kind: kind})
		if e != nil || !atomic(pending, data) {
			return false
		}
	}
	return writeMarker(marker, cur)
}
func bootHook(action string) bool {
	return markBoot(action, bootID(), bootMarker, bootPending, "/sys/fs/pstore")
}
func bootWaiting() bool {
	f, e := os.Stat(bootPending)
	return e == nil && f.Size() > 0
}

type notificationTransport func(Settings, string, string, bool) (int, string)

// send.lock serializes the boot slot with tests, settings and the WAN queue.
// A temporary delivery failure is retried by the next hotplug or cron event.
func sendBoot(s Settings, transport notificationTransport) (int, string) {
	if !s.Startup || !s.valid() {
		return 0, ""
	}
	x := s.snapshot()
	l := loadMonitor(s.Channels).observe(x.links)
	_, syncErr := os.Stat("/var/state/dnsmasqsec")
	var preview string
	code, route := dispatchBoot(bootPending, s, bootID(), l.Active, time.Now(), uptime(), syncErr == nil, func(s Settings, method, body string, backup bool) (int, string) {
		body = x.render(body, x.Selected)
		preview = body
		return transport(s, method, body, backup)
	})
	if route != "" {
		record(code, route, false, s.Label, preview)
	}
	return code, route
}
func dispatchBoot(path string, s Settings, id, active string, wall time.Time, up int64, synced bool, send notificationTransport) (int, string) {
	var n bootNotice
	raw, e := os.ReadFile(path)
	if !s.Startup || !s.valid() || e != nil || json.Unmarshal(raw, &n) != nil || id == "" || n.ID != id {
		return 0, ""
	}
	if s.Night && n.Kind == "clean" && wall.Year() < 2024 {
		// Hold a routine startup until the clock can identify the night.
		return 0, ""
	}
	body := s.Alerts.bootMessage(n.Kind, active, wall, up, synced)
	if body == "" {
		return 0, ""
	}
	if due := s.morning(wall); due != 0 && n.Kind == "clean" {
		if holdNight(filepath.Dir(path), s, due, cleanRestart) {
			os.Remove(path)
		}
		return 0, ""
	}
	code, route := send(s, "sendMessage", body, false)
	switch code {
	case 200, 400, 401, 403, 404:
		os.Remove(path)
	}
	return code, route
}
