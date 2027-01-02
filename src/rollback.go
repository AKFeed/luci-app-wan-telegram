package main

import (
	"context"
	"encoding/json"
	"local/wan-telegram/internal/wire"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const rejectedFile = configDir + "rejected-version"

// Before either installed file can change, stage an authenticated copy
// of the exact current release. Neither restore nor health needs a network.
func recoverySet(dir string, target release, packages []string) ([]string, string) {
	if !newer(target.Version, version) {
		return nil, "signature"
	}
	backup := filepath.Join(dir, "previous")
	if os.Mkdir(backup, 0700) != nil {
		return nil, "io"
	}
	old, result := getRelease(backup, "download/v"+version+"/")
	if result != "ok" || old.Version != version || old.Arch != target.Arch || old.format != target.format {
		return nil, "no_backup"
	}
	paths, result := fetchPackages(backup, old, packages)
	if result != "ok" && result != "space" {
		return nil, "no_backup"
	}
	return paths, result
}

func installedVersion(format, pkg string) string {
	var cmd *exec.Cmd
	if format == "apk" {
		cmd = exec.Command("apk", "list", "--installed", "--manifest", pkg)
	} else {
		cmd = exec.Command("opkg", "status", pkg)
	}
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	if format == "apk" {
		fields := strings.Fields(string(raw))
		if len(fields) == 2 && fields[0] == pkg {
			return fields[1]
		}
		return ""
	}
	var v string
	var ok bool
	for _, line := range strings.Split(string(raw), "\n") {
		if ver, found := strings.CutPrefix(line, "Version: "); found {
			v = strings.TrimSpace(ver)
		}
		if strings.HasPrefix(line, "Status: ") && strings.HasSuffix(line, " installed") {
			ok = true
		}
	}
	if ok {
		return v
	}
	return ""
}

func healthy(want string, vpn bool) bool {
	format, _ := packageTarget()
	if format == "" || installedVersion(format, corePackage) != want || hasVPN() != vpn || vpn && installedVersion(format, vpnPackage) != want {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	var status struct {
		OK      bool
		Updates struct{ Version string }
		VPN     bool `json:"vpn_installed"`
	}
	raw, err := exec.CommandContext(ctx, "/usr/libexec/rpcd/wan-telegram", "call", "status").Output()
	if err != nil || json.Unmarshal(raw, &status) != nil || !status.OK || status.Updates.Version != want || status.VPN != vpn {
		return false
	}
	for _, file := range []string{"/usr/sbin/wan-telegram", "/www/luci-static/resources/view/wan-telegram.js", "/etc/hotplug.d/iface/97-wan-telegram"} {
		if stamp(file).Size == 0 {
			return false
		}
	}
	jobs, err := os.ReadFile("/etc/crontabs/root")
	if err != nil || !strings.Contains(string(jobs), "/usr/sbin/wan-telegram check") {
		return false
	}
	if vpn {
		// A deliberately empty node must be rejected offline by the helper.
		cmd := exec.CommandContext(ctx, helper)
		cmd.Stdin = strings.NewReader("{\"Method\":\"probe\",\"TimeoutMS\":500}\n")
		raw, err = cmd.Output()
		var r wire.Result
		if err != nil || json.Unmarshal(raw, &r) != nil || r.Code != 0 || r.Stage != "config" {
			return false
		}
	}
	return true
}

func quarantined(v string) bool {
	raw, e := os.ReadFile(rejectedFile)
	return e == nil && strings.TrimSpace(string(raw)) == v
}

// A failed simulation leaves the package database alone. Once installation
// starts, even exit code 1 can mean one of two packages was already replaced.
func upgradeTransaction(next, previous []string, target string, run func(string, []string) bool, check func(string, bool) bool) string {
	vpn := len(next) == 2
	if len(previous) != len(next) || len(next) < 1 || len(next) > 2 || !newer(target, version) {
		return "no_backup"
	}
	if !check(version, vpn) {
		return "unhealthy"
	}
	if !run("simulate", next) {
		return "opkg"
	}
	if run("commit", next) && check(target, vpn) {
		return "updated"
	}
	if run("restore", previous) && check(version, vpn) {
		return "rolled_back"
	}
	return "restore_failed"
}
