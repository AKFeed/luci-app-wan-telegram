package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

// Cache only the interface -> device mapping in tmpfs. Speed, carrier,
// tracking state and the active policy must be sampled on every request.
const devicesFile = runtimeDir + "devices.json"

type deviceCache struct {
	Files   [3]fileStamp
	Names   [maxChannels]string
	Devices [maxChannels]string
}

func networkFiles() [3]fileStamp {
	return [3]fileStamp{stamp("/etc/config/network"), stamp("/tmp/.uci/network"), stamp("/var/state/network")}
}
func (d deviceCache) matches(files [3]fileStamp, names [maxChannels]string) bool {
	if files[0].Size == 0 || d.Files != files || d.Names != names {
		return false
	}
	for i, name := range names {
		if name != "" && !identifier(d.Devices[i], true) {
			return false
		}
	}
	return true
}

func parseDevices(output string, names [maxChannels]string) [maxChannels]string {
	var devices [maxChannels]string
	for line := range strings.SplitSeq(output, "\n") {
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		val = strings.Trim(val, "'")
		if !identifier(val, true) {
			continue
		}
		for i, name := range names {
			if name != "" && key == "network."+name+".device" {
				devices[i] = val
				break
			}
		}
	}
	return devices
}

func (n network) devices() [maxChannels]string {
	var names, dev [maxChannels]string
	var batch strings.Builder
	for i, p := range n.Ports {
		if p.Device != "" {
			dev[i] = p.Device
			continue
		}
		names[i] = p.Name
		batch.WriteString("show network." + p.Name + ".device\n")
	}
	if batch.Len() == 0 {
		return dev
	}
	files := networkFiles()
	var cached deviceCache
	b, _ := os.ReadFile(devicesFile)
	if json.Unmarshal(b, &cached) != nil || !cached.matches(files, names) {
		cmd := exec.Command("/sbin/uci", "-q", "batch")
		cmd.Stdin = strings.NewReader(batch.String())
		// An absent interface must not shift other results to the wrong port.
		out, _ := cmd.Output()
		cached = deviceCache{files, names, parseDevices(string(out), names)}
		if cached.matches(files, names) && files == networkFiles() {
			saveJSON(devicesFile, cached)
		}
	}
	for i, name := range names {
		if name != "" {
			dev[i] = cached.Devices[i]
		}
	}
	return dev
}
