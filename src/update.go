package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed release.pub
var publicKey string

//go:embed VERSION
var versionFile string
var version = strings.TrimSpace(versionFile)

const repository = "AKFeed/luci-app-wan-telegram"
const releaseURL = "https://github.com/" + repository + "/releases/"
const arch = "aarch64_cortex-a53"
const corePackage = "luci-app-wan-telegram"
const vpnPackage = "wan-telegram-vpn"
const autoFile = configDir + "auto-update"
const updateFile = runtimeDir + "updates.json"

type asset struct {
	Size      int64  `json:"bytes"`
	Installed int64  `json:"installed"`
	Hash      string `json:"sha256"`
}
type targets map[string]map[string]map[string]asset
type release struct {
	Targets  targets `json:"targets,omitempty"`
	format   string
	Repo     string           `json:"repo"`
	Arch     string           `json:"arch"`
	Version  string           `json:"version"`
	Packages map[string]asset `json:"packages"`
}
type updateState struct {
	Action  string `json:"action"`
	Result  string `json:"result"`
	Latest  string `json:"latest"`
	Checked int64  `json:"checked"`
}

func parseVersion(s string) (parts [4]int, ok bool) {
	for i, sep := range [...]string{".", ".", "-r", ""} {
		part := s
		if sep != "" {
			part, s, ok = strings.Cut(s, sep)
			if !ok {
				return parts, false
			}
		}
		if len(part) > 6 || !digits(part) || (len(part) > 1 && part[0] == '0') {
			return parts, false
		}
		parts[i], _ = strconv.Atoi(part)
	}
	return parts, true
}

func newer(a, b string) bool {
	x, ok := parseVersion(a)
	y, valid := parseVersion(b)
	if !ok || !valid {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
func authenticate(raw, sig []byte, pub ed25519.PublicKey) (release, bool) {
	return authenticateFor(raw, sig, pub, "ipk", arch)
}
func authenticateFor(raw, sig []byte, pub ed25519.PublicKey, format, cpu string) (release, bool) {
	var m release
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, raw, sig) || json.Unmarshal(raw, &m) != nil || m.Repo != repository || m.Arch != arch {
		return release{}, false
	}
	if _, ok := parseVersion(m.Version); !ok {
		return release{}, false
	}
	if format != "apk" && format != "ipk" || cpu == "" || strings.Trim(cpu, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" {
		return release{}, false
	}
	if m.Targets != nil {
		m.Packages = m.Targets[format][cpu]
	} else if format != "ipk" || cpu != arch {
		return release{}, false
	}
	m.Arch = cpu
	m.format = format
	for _, name := range []string{corePackage, vpnPackage} {
		a := m.Packages[name]
		sum, e := hex.DecodeString(a.Hash)
		if e != nil || len(sum) != 32 || a.Size < 1024 || a.Size > 12<<20 || a.Installed <= 0 || a.Installed > 32<<20 {
			return release{}, false
		}
	}
	return m, true
}
func autoEnabled() bool {
	b, e := os.ReadFile(autoFile)
	return e == nil && strings.TrimSpace(string(b)) == "yes"
}
func updateInfo() updateState {
	var u updateState
	b, _ := os.ReadFile(updateFile)
	json.Unmarshal(b, &u)
	return u
}
func updateStatus() obj { return currentUpdate(lockBusy("upgrade")) }
func currentUpdate(busy bool) obj {
	u := updateInfo()
	return obj{"version": version, "auto": autoEnabled(), "info": u, "available": newer(u.Latest, version), "busy": busy}
}
func download(path, target string, limit int64) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/curl", "-q", "--proto", "=https", "--proto-redir", "=https", "-4fsSL", "--max-redirs", "6", "--connect-timeout", "8", "--max-time", "75", "--max-filesize", strconv.FormatInt(limit, 10), "-o", target, releaseURL+path)
	if cmd.Run() != nil {
		return false
	}
	file, e := os.Stat(target)
	return e == nil && file.Size() <= limit
}
func getRelease(dir, prefix string) (release, string) {
	raw, sig := dir+"/manifest.json", dir+"/manifest.sig"
	if !download(prefix+"manifest.json", raw, 16384) || !download(prefix+"manifest.sig", sig, 128) {
		return release{}, "network"
	}
	r, _ := os.ReadFile(raw)
	s, _ := os.ReadFile(sig)
	k, _ := hex.DecodeString(strings.TrimSpace(publicKey))
	format, cpu := packageTarget()
	m, valid := authenticateFor(r, s, k, format, cpu)
	if !valid {
		return release{}, "signature"
	}
	return m, "ok"
}
func freeSpace(path string) int64 {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return 0
	}
	return int64(st.Bavail) * int64(st.Bsize)
}
func sameFile(path string, a asset) bool {
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	size, e := io.Copy(h, io.LimitReader(f, a.Size+1))
	return e == nil && size == a.Size && hex.EncodeToString(h.Sum(nil)) == a.Hash
}
func fetchPackages(dir string, m release, packages []string) ([]string, string) {
	var sizes, flash int64
	for _, p := range packages {
		sizes += m.Packages[p].Size
		flash += m.Packages[p].Installed
	}
	if freeSpace(dir) < sizes+(4<<20) || freeSpace("/overlay") < flash+(1<<20) {
		return nil, "space"
	}
	var paths []string
	for _, p := range packages {
		a := m.Packages[p]
		file := p + "_" + m.Version + "_" + m.Arch + "." + m.format
		path := filepath.Join(dir, file)
		if !download("download/v"+m.Version+"/"+file, path, a.Size) {
			return nil, "network"
		}
		if !sameFile(path, a) {
			return nil, "hash"
		}
		paths = append(paths, path)
	}
	return paths, "ok"
}
func opkgArch(data string) string {
	var best string
	high := 0
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[0] != "arch" || f[1] == "all" || f[1] == "noarch" {
			continue
		}
		if priority, err := strconv.Atoi(f[2]); err == nil && priority > high {
			best = f[1]
			high = priority
		}
	}
	return best
}
func packageTarget() (string, string) {
	if _, err := exec.LookPath("opkg"); err == nil {
		b, err := exec.Command("opkg", "print-architecture").Output()
		if err == nil {
			return "ipk", opkgArch(string(b))
		}
	} else if _, err := exec.LookPath("apk"); err == nil {
		if raw, e := os.ReadFile("/etc/apk/arch"); e == nil && len(raw) > 0 {
			return "apk", strings.TrimSpace(string(raw))
		}
		if b, e := exec.Command("apk", "--print-arch").Output(); e == nil {
			return "apk", strings.TrimSpace(string(b))
		}
	}
	return "", ""
}
func runPackage(op string, paths []string) bool {
	format, cpu := packageTarget()
	if cpu == "" {
		return false
	}
	for _, p := range paths {
		if !strings.HasSuffix(p, "_"+cpu+"."+format) {
			return false
		}
	}
	run := func(name string, args ...string) bool { return exec.Command(name, args...).Run() == nil }
	if format == "apk" {
		if op == "remove" {
			return run("apk", "del", vpnPackage)
		}
		args := append([]string{"add", "--no-network", "--repositories-file", "/dev/null", "--allow-untrusted"}, paths...)
		if op == "restore" {
			args = append(args, "--force-reinstall")
		}
		if op != "commit" && !run("apk", append(args, "--simulate")...) {
			return false
		}
		return op == "simulate" || run("apk", args...)
	}
	if op == "remove" {
		return run("opkg", "remove", vpnPackage)
	}
	args := []string{"install"}
	if op == "restore" {
		args = []string{"--force-downgrade", "install"}
	}
	args = append(args, paths...)
	if op != "commit" && !run("opkg", append([]string{"--noaction"}, args...)...) {
		return false
	}
	return op == "simulate" || run("opkg", args...)
}
func launchUpdate(op string) obj {
	switch op {
	case "enable", "disable":
		if err := os.MkdirAll(configDir, 0700); err != nil {
			return obj{"error": "io"}
		}
		if op == "enable" {
			if !atomic(autoFile, []byte("yes\n")) {
				return obj{"error": "io"}
			}
		} else if err := os.Remove(autoFile); err != nil && !os.IsNotExist(err) {
			return obj{"error": "io"}
		}
		return obj{"ok": true, "updates": updateStatus()}
	case "check", "upgrade", "install", "remove":
	default:
		return obj{"error": "invalid"}
	}
	if op == "remove" && config().Backup && config().valid() {
		return obj{"error": "inuse"}
	}
	if lockBusy("upgrade") {
		return obj{"error": "busy"}
	}
	bin, e := os.Executable()
	if e != nil {
		return obj{"error": "io"}
	}
	cmd := exec.Command(bin, "maintain", op)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() != nil {
		return obj{"error": "io"}
	}
	cmd.Process.Release()
	return obj{"ok": true}
}

func maintain(op string) {
	switch op {
	case "check", "daily", "upgrade", "install", "remove":
	default:
		return
	}
	guard := lock("upgrade")
	if guard == nil {
		return
	}
	defer guard.Close()
	u := updateInfo()
	u.Action = op
	u.Result = "io"
	defer func() {
		saveJSON(updateFile, u)
		if op == "daily" || op == "check" || op == "upgrade" {
			wait := int64(3600)
			switch u.Result {
			case "current", "available", "updated", "rolled_back", "quarantined", "restore_failed":
				wait = 86400
			}
			atomic(runtimeDir+"next-check", []byte(fmt.Sprintf("%d\n", uptime()+wait)))
		}
	}()
	if op == "remove" {
		if !hasVPN() {
			u.Result = "removed"
			return
		}
		u.Result = applyUpdate(op, nil, nil, "")
		return
	}
	dir, e := os.MkdirTemp(runtimeDir, "update-")
	if e != nil {
		return
	}
	defer os.RemoveAll(dir)
	prefix := "latest/download/"
	if op == "install" {
		if hasVPN() {
			u.Result = "installed"
			return
		}
		prefix = "download/v" + version + "/"
	}
	m, result := getRelease(dir, prefix)
	if result != "ok" {
		u.Result = result
		return
	}
	packages := []string{corePackage}
	if op == "install" {
		if m.Version != version {
			u.Result = "signature"
			return
		}
		packages = []string{vpnPackage}
	} else {
		u.Latest = m.Version
		u.Checked = time.Now().Unix()
		if !newer(m.Version, version) {
			u.Result = "current"
			return
		}
		if op != "upgrade" && quarantined(m.Version) {
			u.Result = "quarantined"
			return
		}
		if op == "check" || (op == "daily" && !autoEnabled()) {
			u.Result = "available"
			return
		}
		if hasVPN() {
			packages = append(packages, vpnPackage)
		}
	}
	paths, result := fetchPackages(dir, m, packages)
	if result != "ok" {
		u.Result = result
		return
	}
	var previous []string
	if op != "install" {
		previous, result = recoverySet(dir, m, packages)
		if result != "ok" {
			u.Result = result
			return
		}
	}
	u.Result = applyUpdate(op, paths, previous, m.Version)
	switch u.Result {
	case "rolled_back", "restore_failed":
		if !atomic(rejectedFile, []byte(m.Version+"\n")) {
			os.Remove(autoFile)
		}
	case "updated":
		os.Remove(rejectedFile)
	}
}

func applyUpdate(op string, paths, previous []string, target string) string {
	for _, name := range []string{"send", "scan"} {
		guard := lock(name)
		if guard == nil {
			return "busy"
		}
		defer guard.Close()
	}
	s := config()
	if op == "remove" {
		if s.valid() && s.Backup {
			return "inuse"
		}
		if !runPackage("remove", nil) || hasVPN() {
			return "opkg"
		}
		return "removed"
	}
	for _, p := range []string{runtimeDir + "queue", bootPending} {
		if f, e := os.Stat(p); e == nil && f.Size() > 0 {
			return "busy"
		}
	}
	if op == "daily" {
		if !autoEnabled() {
			return "available"
		}
		if loadMonitor(s.Channels).observe(s.snapshot().links).Active != "wan" {
			return "busy"
		}
	}
	if op != "install" && hasVPN() != (len(paths) == 2) {
		return "busy"
	}
	if op == "install" {
		if !runPackage(op, paths) || !hasVPN() {
			return "opkg"
		}
		return "installed"
	}
	return upgradeTransaction(paths, previous, target, runPackage, healthy)
}
