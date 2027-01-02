package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Store only observed conditions. Interface addresses, SSIDs, provider
// responses and the contents of resolver output never enter the journal.
type lineStatus struct {
	Up    *bool
	Proto string
	L3    string `json:"l3_device"`
	Route []struct {
		Target  string
		Mask    int
		Nexthop string
	}
}

func (d lineStatus) gateway() string {
	if !identifier(d.L3, true) || strings.HasPrefix(d.L3, "-") {
		return ""
	}
	for _, r := range d.Route {
		if r.Target != "0.0.0.0" || r.Mask != 0 {
			continue
		}
		ip, err := netip.ParseAddr(r.Nexthop)
		if err == nil && ip.Is4() && !ip.IsUnspecified() && !ip.IsMulticast() && !ip.IsLoopback() {
			return ip.String()
		}
	}
	return ""
}

func (l alertLocale) findings(codes string) []string {
	var parts []string
	for _, code := range strings.Fields(codes) {
		var text string
		switch code {
		case "carrier":
			text = l.text("Нет физического соединения", "No physical link")
		case "ppp":
			text = l.text("Сессия PPPoE не поднята", "PPPoE session is down")
		case "down":
			text = l.text("Интерфейс отключён", "Interface is down")
		case "icmp":
			text = l.text("Шлюз не ответил на ping", "No ping response from the gateway")
		case "gateway":
			text = l.text("Шлюз ответил на ping", "Gateway responded to ping")
		case "dns":
			text = l.text("DNS роутера не вернул адрес Telegram", "Router DNS did not resolve Telegram")
		case "proxy":
			text = l.text("Локальный прокси Tachyon не отвечает", "Local Tachyon proxy unavailable")
		case "slow":
			text = l.text("Скорость порта ниже нормы", "Link speed below expected")
		case "unknown":
			text = l.text("Причину установить не удалось", "Cause undetermined")
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	return parts
}

// Keep the event list compact. Telegram gets one bullet per observation.
func (l alertLocale) explain(codes string) string {
	return strings.Join(l.findings(codes), " · ")
}

func probeCommand(ctx context.Context, cmd string, args ...string) string {
	if ctx.Err() != nil {
		return ""
	}
	task := exec.CommandContext(ctx, cmd, args...)
	if err := task.Run(); err == nil {
		return "ok"
	} else if task.ProcessState != nil && (task.ProcessState.ExitCode() == 1 || ctx.Err() != nil) {
		return "failed"
	}
	return ""
}

func proxyDown() bool {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	if unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_SNDTIMEO, &unix.Timeval{Usec: 80000}) != nil {
		return false
	}
	err = unix.Connect(fd, &unix.SockaddrInet4{Port: 4536, Addr: [4]byte{127, 0, 0, 1}})
	return err == unix.ECONNREFUSED
}

func physicalReason(carrier string, p port, expected int, d lineStatus) string {
	if carrier == "0" {
		return "carrier"
	}
	if d.Up != nil && !*d.Up {
		if d.Proto == "pppoe" {
			return "ppp"
		}
		return "down"
	}
	if p.Speed > 0 && expected > p.Speed {
		return "slow"
	}
	return ""
}

// One bounded budget per transition batch. Check the router's DNS path
// separately from the affected uplink's device-bound gateway probe.
func diagnose(ctx context.Context, ch channel, p port, proxy bool) string {
	var codes []string
	carrier := ""
	if identifier(p.Device, true) {
		data, _ := os.ReadFile("/sys/class/net/" + p.Device + "/carrier")
		carrier = strings.TrimSpace(string(data))
	}
	if carrier == "0" {
		return "carrier"
	}
	var d lineStatus
	if identifier(ch.Name, false) {
		raw, err := exec.CommandContext(ctx, "ubus", "call", "network.interface."+ch.Name, "status").Output()
		if err == nil {
			json.Unmarshal(raw, &d)
		}
	}
	if reason := physicalReason(carrier, p, ch.Expected, d); reason != "" {
		codes = append(codes, reason)
	}
	if proxy && ctx.Err() == nil && proxyDown() {
		codes = append(codes, "proxy")
	}
	if d.Up != nil && *d.Up {
		dns := make(chan string, 1)
		go func() { dns <- probeCommand(ctx, "nslookup", "api.telegram.org", "127.0.0.1") }()
		if gw := d.gateway(); gw != "" {
			switch probeCommand(ctx, "ping", "-I", d.L3, "-c", "1", "-W", "1", gw) {
			case "ok":
				codes = append(codes, "gateway")
			case "failed":
				codes = append(codes, "icmp")
			}
		}
		if <-dns == "failed" {
			codes = append(codes, "dns")
		}
	}
	if len(codes) == 0 {
		return "unknown"
	}
	return strings.Join(codes, " ")
}

func (m *monitor) inspect(c *changes, prev monitor, x snapshot, ports []port, s Settings) {
	if len(c.events) == 0 && len(c.related) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	for j, e := range c.events {
		i := 0
		switch e.Kind {
		case "wan2":
			if prev.Active != "wan" {
				continue
			}
		case "offline":
			if prev.Active == "wan2" {
				i = prev.BackupIndex
			}
		case "reserve-down":
			for k := 1; k < len(x.Ports); k++ {
				if x.label(k) == e.Label {
					i = k
					break
				}
			}
			if i == 0 {
				continue
			}
		default:
			continue
		}
		if i < 0 || i >= len(ports) {
			continue
		}
		codes := diagnose(ctx, x.Ports[i], ports[i], !s.Direct)
		m.Findings[i] = codes
		c.events[j].Detail = codes
	}
	for _, msg := range c.related {
		i := msg.channel
		if i < 0 || i >= len(x.Ports) {
			continue
		}
		info := s.Alerts.findings(m.Findings[i])
		if len(info) > 0 {
			c.bodies[msg.position] += fmt.Sprintf("\n\n🔎 <b>%s</b>\n• %s", s.Alerts.text("В начале сбоя", "At the start of the outage"), strings.Join(info, "\n• "))
		}
	}
	for i := range x.Ports {
		if x.States[i] == "online" {
			m.Findings[i] = ""
		}
	}
}
