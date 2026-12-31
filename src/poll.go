package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"time"
)

// A client may reuse its last full status while these inputs are identical.
// Take file stamps before reading the payload, so a concurrent write can
// invalidate the next poll. No message, credential or path goes into the ID.
type pollKey struct {
	Files         [13]fileStamp
	States        [maxChannels]string
	Devices       [maxChannels]string
	Speeds        [maxChannels]int
	Policy        string
	Selected      int
	Scan, Upgrade bool
	Boot          int64
	Version       string
}

func pollInputs() pollKey {
	return pollKey{
		Files: [13]fileStamp{
			stamp(botFile), stamp(languageFile), stamp(alertLanguageFile), stamp(helper),
			stamp(routeFile), stamp(scanFile), stamp(updateFile), stamp(autoFile),
			stamp(journalFile), stamp(monitorFile), stamp(bootPending), stamp(runtimeDir + "delivery"), stamp(runtimeDir + "queue"),
		},
		Version: version,
		Boot:    (time.Now().UnixMilli() - monotonicMS()) / 1000,
	}
}
func (k *pollKey) revision(x snapshot, ports []port) string {
	k.States = x.States
	k.Policy = x.links.Policy
	k.Selected = x.Selected
	for i, p := range ports {
		k.Devices[i] = p.Device
		k.Speeds[i] = p.Speed
	}
	b, _ := json.Marshal(k)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

func pollStatus(poll bool) obj {
	var req struct{ Revision string }
	if poll && json.NewDecoder(io.LimitReader(os.Stdin, 256)).Decode(&req) != nil {
		return obj{"error": "invalid"}
	}
	k := pollInputs()
	s := config()
	x := s.snapshot()
	ports := x.ports()
	k.Scan = s.Backup && !s.Direct && scanActive()
	k.Upgrade = lockBusy("upgrade")
	revision := k.revision(x, ports)
	if poll && req.Revision == revision {
		return obj{"ok": true, "unchanged": true}
	}
	result := fullStatus(s, x, ports, k.Scan, k.Upgrade)
	result["revision"] = revision
	return result
}
