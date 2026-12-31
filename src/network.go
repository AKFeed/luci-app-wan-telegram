package main

import (
	"encoding/json"
	"html"
	"os/exec"
	"strings"
	"unicode/utf8"
)

const maxChannels = 6

type channel struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Device   string `json:"device"`
	Expected int    `json:"expected"`
}
type network struct {
	Policy string    `json:"policy"`
	Ports  []channel `json:"ports"`
}

func defaultNetwork() network {
	return network{"wan_failover", []channel{{Name: "wan", Label: "WAN"}, {Name: "wan2", Label: "LAN2"}}}
}
func identifier(s string, device bool) bool {
	if len(s) == 0 || len(s) > 15 || s == "." || s == ".." {
		return false
	}
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || device && (c == '.' || c == '-') {
			continue
		}
		return false
	}
	return true
}
func parseNetwork(raw string) (network, bool) {
	var n network
	if !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &n) != nil || !identifier(n.Policy, false) || len(n.Ports) < 1 || len(n.Ports) > maxChannels {
		return network{}, false
	}
	for i, p := range n.Ports {
		if !identifier(p.Name, false) || p.Device != "" && !identifier(p.Device, true) || !goodName(p.Label) || strings.Contains(p.Label, "|") || utf8.RuneCountInString(p.Label) > 24 {
			return network{}, false
		}
		switch p.Name {
		case "offline", "default", "blackhole", "unreachable":
			return network{}, false
		}
		switch p.Expected {
		case 0, 10, 100, 1000, 2500, 5000, 10000, 25000, 40000, 100000:
		default:
			return network{}, false
		}
		for _, prev := range n.Ports[:i] {
			if p.Name == prev.Name || strings.EqualFold(prev.Label, p.Label) {
				return network{}, false
			}
		}
	}
	return n, true
}
func (n network) sameLinks(other network) bool {
	if n.Policy != other.Policy || len(n.Ports) != len(other.Ports) {
		return false
	}
	for i, p := range n.Ports {
		if p.Name != other.Ports[i].Name {
			return false
		}
	}
	return true
}
func (n network) member(name string) int {
	for i, p := range n.Ports {
		if p.Name == name {
			return i
		}
	}
	return -1
}
func (n network) label(i int) string {
	if i >= 0 && i < len(n.Ports) {
		return n.Ports[i].Label
	}
	return ""
}
func (n network) render(body string, spare int) string {
	if body == "" {
		return ""
	}
	if spare < 1 {
		spare = 1
	}
	return strings.NewReplacer("WAN", html.EscapeString(n.label(0)), "LAN2", html.EscapeString(n.label(spare))).Replace(body)
}

type snapshot struct {
	links
	network
	States   [maxChannels]string
	Selected int // index in Ports, -1 if unknown or offline
}

func (s Settings) snapshot() snapshot {
	n := s.Network
	if s.Channels == "single" {
		n.Ports = n.Ports[:1]
	}
	var policy string
	if len(n.Ports) > 1 {
		b, err := exec.Command("/usr/sbin/iptables", "-w", "2", "-t", "mangle", "-S", "mwan3_policy_"+n.Policy).Output()
		if err == nil {
			policy = n.parsePolicy(string(b))
		}
	}
	var states [maxChannels]string
	for i, p := range n.Ports {
		states[i] = iface(p.Name)
	}
	return n.resolve(policy, states)
}

// Keep the original primary/backup roles for the queue, update guard and
// timers. Resolve the real active member independently for display and alerts.
func (n network) resolve(policy string, states [maxChannels]string) snapshot {
	x := snapshot{network: n, States: states, Selected: n.member(policy)}
	x.WAN = states[0]
	if len(n.Ports) > 1 {
		x.LAN = "offline"
		for i := 1; i < len(n.Ports); i++ {
			if states[i] == "online" {
				x.LAN = "online"
				break
			}
			if states[i] == "" {
				x.LAN = ""
			}
		}
	}
	switch {
	case policy == "offline" && (len(n.Ports) <= 2 || x.LAN == "offline"):
		x.links.Policy = "offline"
	case x.Selected == 0:
		x.links.Policy = "wan"
	case x.Selected > 0 && states[x.Selected] != "offline":
		x.links.Policy = "wan2"
		x.LAN = "online"
	}
	return x
}
func (x snapshot) ports() []port {
	out := make([]port, len(x.Ports))
	for i, c := range x.Ports {
		if c.Device != "" {
			out[i] = portSpeed("/sys/class/net", c.Device)
		} else {
			out[i] = readPort(c.Name)
		}
	}
	return out
}
func (x snapshot) activeIndex(v view) int {
	switch v.Active {
	case "wan":
		return 0
	case "wan2":
		return x.Selected
	}
	return -1
}
