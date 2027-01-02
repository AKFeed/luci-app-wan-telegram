package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const botFile = configDir + "bot"
const routeFile = configDir + "routes"
const liveConfig = "/etc/tachyon-core/config.json"
const methods = `{"status":{},"poll":{"revision":""},"clear_history":{},"trim_history":{},"language":{"lang":""},"alert_language":{"lang":""},"update":{"operation":""},"save":{"enabled":true,"backup":true,"token":"","chat":"","label":"","channels":"","startup":true,"delay":"","reserve_delay":"","direct":true,"scan_hours":"","network":"","summary":true,"night":true},"rescan":{},"check":{},"test":{}}`

type obj = map[string]any
type Settings struct {
	Network                 network
	Alerts                  alertLocale
	Token, Chat             string
	Label                   string
	Channels                string
	Enabled, Backup, Direct bool
	Startup                 bool
	Summary                 bool
	Night                   bool
	Delay, ReserveDelay     int64
	ScanHours               int64
}

func (s Settings) valid() bool { return validPair(s.Token, s.Chat) }
func config() Settings {
	var s = Settings{Network: defaultNetwork(), Alerts: alertLocale(readLanguage(alertLanguageFile, "ru")), Enabled: true, Backup: hasVPN(), Channels: "auto", Delay: defaultDelay, ReserveDelay: defaultReserveDelay, ScanHours: defaultScanHours}
	data, e := os.ReadFile(botFile)
	if e != nil {
		if os.IsNotExist(e) {
			_, e = os.Stat(liveConfig)
			s.Direct = os.IsNotExist(e)
			s.Backup = !s.Direct && hasVPN()
		}
		return s
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) >= 2 {
		s.Token = lines[0]
		s.Chat = lines[1]
	}
	for i := 2; i < len(lines); i++ {
		if text, ok := strings.CutPrefix(lines[i], "network="); ok {
			if n, ok := parseNetwork(text); ok {
				s.Network = n
			}
		}
		if name, ok := strings.CutPrefix(lines[i], "label="); ok && goodName(name) {
			s.Label = name
		}
		if text, ok := strings.CutPrefix(lines[i], "delay="); ok {
			if seconds, valid := parseDelay(text); valid {
				s.Delay = seconds
			}
		}
		if text, ok := strings.CutPrefix(lines[i], "reserve_delay="); ok {
			if seconds, valid := parseDelay(text); valid {
				s.ReserveDelay = seconds
			}
		}
		if text, ok := strings.CutPrefix(lines[i], "scan_hours="); ok {
			if hours, valid := parseScanHours(text); valid {
				s.ScanHours = hours
			}
		}
		switch lines[i] {
		case "summary":
			s.Summary = true
		case "night":
			s.Night = true
		case "startup":
			s.Startup = true
		case "channels=single", "channels=dual":
			s.Channels = strings.TrimPrefix(lines[i], "channels=")
		case "paused":
			s.Enabled = false
		case "direct":
			s.Direct = true
			s.Backup = false
		case "primary-only":
			s.Backup = false
		}
	}
	if s.Label == "" && s.valid() {
		s.Label = "AX3000T"
	}
	return s
}
func atomic(name string, b []byte) bool {
	if old, e := os.ReadFile(name); e == nil && bytes.Equal(old, b) {
		return true
	}
	f, e := os.CreateTemp(filepath.Dir(name), ".wtg-")
	if e != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	if f.Close() != nil || e != nil {
		return false
	}
	return os.Rename(f.Name(), name) == nil
}
func (s Settings) save() bool {
	txt := s.Token + "\n" + s.Chat + "\n"
	txt += "label=" + s.Label + "\n"
	raw, err := json.Marshal(s.Network)
	if err != nil {
		return false
	}
	txt += "network=" + string(raw) + "\n"
	if s.Channels != "auto" {
		txt += "channels=" + s.Channels + "\n"
	}
	if !s.Enabled {
		txt += "paused\n"
	}
	if s.Direct {
		txt += "direct\n"
	}
	if !s.Backup || s.Direct {
		txt += "primary-only\n"
	}
	if s.Summary {
		txt += "summary\n"
	}
	if s.Night {
		txt += "night\n"
	}
	if s.Startup {
		txt += "startup\n"
	}
	if s.Delay != defaultDelay {
		txt += fmt.Sprintf("delay=%d\n", s.Delay)
	}
	if s.ReserveDelay != defaultReserveDelay {
		txt += fmt.Sprintf("reserve_delay=%d\n", s.ReserveDelay)
	}
	if s.ScanHours != defaultScanHours {
		txt += fmt.Sprintf("scan_hours=%d\n", s.ScanHours)
	}
	return atomic(botFile, []byte(txt))
}
func deliver(s Settings, method, message string, backupOnly bool) (int, string) {
	if !s.valid() {
		return 400, "invalid"
	}
	if s.Direct {
		code, _ := request(&directNode, method, s.Token, s.Chat, withName(s.Label, message, false), 5*time.Second)
		return code, "direct"
	}
	if !backupOnly || !s.Backup {
		code, stage := request(nil, method, s.Token, s.Chat, withName(s.Label, message, false), 3500*time.Millisecond)
		if code != 0 || !s.Backup || (method == "sendMessage" && stage == "uncertain") {
			return code, "tachyon"
		}
	}
	candidates := available(routes(routeFile))
	if len(candidates) == 0 {
		candidates = available(routes(liveConfig))
	}
	if len(candidates) == 0 {
		candidates = available(routes(routeFile + ".previous"))
	}
	if len(candidates) == 0 {
		return 0, "missing"
	}
	message = withName(s.Label, message, true)
	first := 0
	if backupOnly && method == "sendMessage" && len(candidates) > 3 {
		first = 3
	}
	for i := 0; i < len(candidates) && i < 3; i++ {
		n := &candidates[(first+i)%len(candidates)]
		code, stage := request(n, method, s.Token, s.Chat, message, 3400*time.Millisecond)
		if code != 0 || stage == "uncertain" {
			return code, "backup"
		}
	}
	return 0, "backup"
}
func status(s Settings, x snapshot) obj {
	return fullStatus(s, x, x.ports(), s.Backup && !s.Direct && scanActive(), lockBusy("upgrade"))
}
func fullStatus(s Settings, x snapshot, ports []port, scanning, upgrading bool) obj {
	l := x.links
	tail := ""
	if s.valid() && len(s.Chat) > 4 {
		tail = s.Chat[len(s.Chat)-4:]
	}
	q, _ := os.ReadFile(runtimeDir + "queue")
	var info obj
	last, _ := os.ReadFile(runtimeDir + "delivery")
	json.Unmarshal(last, &info)
	m := loadMonitor(s.Channels)
	v := m.observe(l)
	queued := bytes.Count(q, []byte("\n"))
	if s.Startup && bootWaiting() {
		queued++
	}
	var pool obj
	count := 0
	if s.Backup && !s.Direct {
		set := selected(routeFile)
		pool = publicPool(set, s.ScanHours, scanning)
		count = len(set.Outbounds)
	}
	return obj{"night": s.Night, "summary": s.Summary, "network": s.Network, "live": liveStatus(x, v, ports), "alert_language": s.Alerts, "language": uiLanguage(), "updates": currentUpdate(upgrading), "vpn_installed": hasVPN(), "direct": s.Direct, "pool": pool, "ok": true, "configured": s.valid(), "label": s.Label, "pair": s.pairID(), "tail": tail, "enabled": s.Enabled, "backup": s.Backup, "startup": s.Startup, "channels": s.Channels, "delay": strconv.FormatInt(s.Delay, 10), "reserve_delay": strconv.FormatInt(s.ReserveDelay, 10), "scan_hours": strconv.FormatInt(s.ScanHours, 10), "reserve": v.Reserve, "monitored": v.Dual, "policy": v.Active, "queued": queued, "last": info, "nodes": count}
}
func record(code int, route string, test bool, label, body string) {
	logEvent(deliveryEntry(code, route, test, label, body))
	b, _ := json.Marshal(obj{"code": code, "route": route, "test": test, "time": time.Now().Unix()})
	atomic(runtimeDir+"delivery", b)
}
func lock(name string) *os.File {
	return lockFile(runtimeDir + name + ".lock")
}
func lockFile(path string) *os.File {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		return nil
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil
	}
	return f
}
func lockBusy(name string) bool {
	f := lock(name)
	if f == nil {
		return true
	}
	f.Close()
	return false
}
func rpc(action string) obj {
	if action == "status" || action == "poll" {
		return pollStatus(action == "poll")
	}
	// A separate method prevents older backends from ignoring a keep option.
	if action == "clear_history" || action == "trim_history" {
		if !clearHistory(journalFile, action == "trim_history") {
			return obj{"error": "io"}
		}
		return obj{"ok": true}
	}
	if action == "language" || action == "alert_language" {
		file := languageFile
		if action == "alert_language" {
			file = alertLanguageFile
		}
		var input struct{ Lang string }
		if json.NewDecoder(io.LimitReader(os.Stdin, 128)).Decode(&input) != nil || !knownLanguage(input.Lang) {
			return obj{"error": "invalid"}
		}
		if os.MkdirAll(configDir, 0700) != nil || !atomic(file, []byte(input.Lang+"\n")) {
			return obj{"error": "io"}
		}
		return obj{"ok": true, "language": input.Lang}
	}
	if action == "update" {
		var input struct{ Operation string }
		if json.NewDecoder(io.LimitReader(os.Stdin, 2048)).Decode(&input) != nil {
			return obj{"error": "invalid"}
		}
		return launchUpdate(input.Operation)
	}
	if action == "rescan" {
		if !config().usePool() {
			return obj{"error": "mode"}
		}
		if !startScan() {
			return obj{"error": "busy"}
		}
		return obj{"ok": true}
	}
	if action != "save" && action != "check" && action != "test" {
		return obj{"error": "unknown"}
	}
	l := lock("send")
	if l == nil {
		return obj{"error": "busy"}
	}
	defer l.Close()
	s := config()
	switch action {
	case "save":
		var input struct {
			Token, Chat             string
			Label                   *string
			Channels                *string
			Network                 *string
			Startup                 *bool
			Summary                 *bool
			Night                   *bool
			Delay                   *string
			ReserveDelay            *string `json:"reserve_delay"`
			ScanHours               *string `json:"scan_hours"`
			Enabled, Backup, Direct *bool
		}
		if json.NewDecoder(io.LimitReader(os.Stdin, 4096)).Decode(&input) != nil || input.Enabled == nil || input.Backup == nil {
			return obj{"error": "invalid"}
		}
		next := s
		if input.Night != nil {
			next.Night = *input.Night
		}
		if input.Summary != nil {
			next.Summary = *input.Summary
		}
		if input.ScanHours != nil {
			hours, ok := parseScanHours(*input.ScanHours)
			if !ok {
				return obj{"error": "scan_hours"}
			}
			next.ScanHours = hours
		}
		if input.Delay != nil {
			d, ok := parseDelay(*input.Delay)
			if !ok {
				return obj{"error": "delay"}
			}
			next.Delay = d
		}
		if input.ReserveDelay != nil {
			d, ok := parseDelay(*input.ReserveDelay)
			if !ok {
				return obj{"error": "delay"}
			}
			next.ReserveDelay = d
		}
		if input.Startup != nil {
			next.Startup = *input.Startup
		}
		if input.Channels != nil {
			switch *input.Channels {
			case "auto", "single", "dual":
				next.Channels = *input.Channels
			default:
				return obj{"error": "channels"}
			}
		}
		if input.Network != nil {
			n, ok := parseNetwork(*input.Network)
			if !ok {
				return obj{"error": "network"}
			}
			next.Network = n
		}
		if next.Channels == "dual" && len(next.Network.Ports) < 2 {
			return obj{"error": "network"}
		}
		if input.Label != nil {
			next.Label = strings.TrimSpace(*input.Label)
		}
		if !goodName(next.Label) {
			return obj{"error": "name"}
		}
		next.Enabled = *input.Enabled
		if input.Direct != nil {
			next.Direct = *input.Direct
		}
		next.Backup = *input.Backup && !next.Direct
		if next.Backup && !hasVPN() {
			return obj{"error": "module"}
		}
		if t := strings.TrimSpace(input.Token); t != "" {
			next.Token = t
		}
		if c := strings.TrimSpace(input.Chat); c != "" {
			next.Chat = c
		}
		if !next.valid() {
			return obj{"error": "invalid"}
		}
		changed := next.Token != s.Token || next.Chat != s.Chat
		if changed || s.Direct != next.Direct || (s.Backup && !next.Backup) {
			code, route := deliver(next, "getChat", "", false)
			if code != 200 {
				return obj{"error": "chat", "code": code, "route": route}
			}
		}
		state := lock("state")
		if state == nil {
			return obj{"error": "busy"}
		}
		defer state.Close()
		if os.MkdirAll(configDir, 0700) != nil {
			return obj{"error": "io"}
		}
		if next.Startup && (!s.Startup || changed) && !bootHook("arm") {
			return obj{"error": "io"}
		}
		pending := runtimeDir + "queue"
		held := runtimeDir + "queue.previous"
		moved := false
		if changed || !next.Enabled {
			if e := os.Rename(pending, held); e == nil {
				moved = true
			} else if !os.IsNotExist(e) {
				return obj{"error": "io"}
			}
		}
		if !next.save() {
			if moved {
				os.Rename(held, pending)
			}
			return obj{"error": "io"}
		}
		if moved {
			os.Remove(held)
		}
		if changed || !next.Night || !next.Enabled && !next.Startup {
			os.Remove(nightFile)
		} else if s.Enabled && !next.Enabled || s.Startup && !next.Startup {
			d := loadNight(nightFile)
			d.filter(next)
			if d.Counts == (nightCounts{}) || !saveJSON(nightFile, d) {
				os.Remove(nightFile)
			}
		}
		if changed || !next.Startup || s.Startup != next.Startup {
			os.Remove(bootPending)
		}
		if !next.Startup && s.Startup {
			os.Remove(bootMarker)
		}
		// Share one policy snapshot between the baseline and the LuCI response.
		current := next.snapshot()
		if changed || !s.Network.sameLinks(next.Network) || s.Channels != next.Channels || s.Enabled != next.Enabled {
			os.Remove(runtimeDir + "last")
			os.Remove(monitorFile)
			if next.Enabled {
				m := monitor{Mode: next.Channels}
				m.collect(current, current.ports(), monotonicMS(), time.Now(), next)
				m.store()
			}
		}
		if s.Summary != next.Summary && next.Enabled {
			m := loadMonitor(next.Channels)
			if m.Burst.Start != 0 {
				m.Burst = burst{}
				m.store()
			}
		}
		if next.usePool() && (!s.usePool() || changed) {
			startScan()
		}
		if changed {
			os.Remove(runtimeDir + "delivery")
			writeJournal(journalFile, func(j *journal) bool { *j = journal{}; return true })
		}
		return obj{"ok": true, "status": status(next, current)}
	case "check":
		code, route := deliver(s, "getChat", "", s.Backup)
		return obj{"ok": code == 200, "route": route, "code": code}
	case "test":
		x := s.snapshot()
		msg := x.render(s.Alerts.testMessage(loadMonitor(s.Channels).observe(x.links).Active, time.Now()), x.Selected)
		code, route := deliver(s, "sendMessage", msg, false)
		record(code, route, true, s.Label, msg)
		return obj{"ok": code == 200, "route": route, "code": code, "status": status(s, x)}
	}
	return obj{"error": "unknown"}
}
func dispatch() {
	syscall.Umask(0077)
	if os.Args[1] == "list" {
		fmt.Println(methods)
		return
	}
	os.MkdirAll(runtimeDir, 0700)
	switch os.Args[1] {
	case "migrate-journal":
		if !writeJournal(journalFile, func(*journal) bool { return false }) {
			os.Exit(1)
		}
	case "maintain":
		if len(os.Args) == 3 {
			maintain(os.Args[2])
		}
	case "boot", "shutdown", "install":
		s := config()
		if s.Startup && s.valid() && !bootHook(os.Args[1]) {
			os.Exit(1)
		}
	case "night-send":
		s := config()
		code, route := dispatchNight(nightFile, s, time.Now(), func(s Settings, method, body string, backup bool) (int, string) {
			code, route := deliver(s, method, body, backup)
			record(code, route, false, s.Label, body)
			return code, route
		})
		if route != "" {
			fmt.Println(code, route)
		}
	case "boot-send":
		code, route := sendBoot(config(), deliver)
		if code != 0 || route != "" {
			fmt.Println(code, route)
		}
	case "sample":
		if !sample(len(os.Args) > 2 && os.Args[2] == "check") {
			os.Exit(1)
		}
	case "policy":
		s := config()
		v := loadMonitor(s.Channels).observe(s.snapshot().links)
		if v.Active == "wan" || v.Active == "wan2" {
			fmt.Println(v.Active)
		}
	case "preview":
		text, _ := io.ReadAll(io.LimitReader(os.Stdin, 4096))
		fmt.Println(withName(config().Label, string(text), false))
	case "call":
		if len(os.Args) == 3 {
			json.NewEncoder(os.Stdout).Encode(rpc(os.Args[2]))
		}
	case "watch", "scan-now":
		runScan(os.Args[1] == "scan-now")
	case "validate":
		code, path := deliver(config(), "getChat", "", false)
		fmt.Println(code, path)
	case "notify", "retry":
		s := config()
		if !s.Enabled {
			os.Exit(2)
		}
		text, err := io.ReadAll(io.LimitReader(os.Stdin, 4096))
		if err != nil || len(text) == 0 {
			os.Exit(1)
		}
		if due := s.deferRetry(string(text), time.Now()); due != 0 {
			if !holdNight(runtimeDir, s, due, earlierAlerts) {
				os.Exit(1)
			}
			os.Exit(4)
		}
		code, route := deliver(s, "sendMessage", string(text), os.Args[1] == "retry" && s.Backup)
		record(code, route, false, s.Label, string(text))
		fmt.Println(strconv.Itoa(code), route)
		switch code {
		case 200:
			return
		case 400, 401, 403, 404:
			os.Exit(2)
		case 429:
			os.Exit(3)
		default:
			os.Exit(1)
		}
	}
}
