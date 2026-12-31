package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSpeedWindow(t *testing.T) {
	for _, lang := range []alertLocale{"ru", "en"} {
		var d channelState
		p := channel{Name: "wan", Label: "ISP <1>", Expected: 1000}
		tick := func(ms int64, rate int, wait int64, icon string) {
			t.Helper()
			var c changes
			d.speed(&c, p, port{Device: "eth0", Speed: rate}, lang, ms, startMSK)
			if c.speedWait != wait || (icon == "" && len(c.bodies) != 0) || (icon != "" && (len(c.bodies) != 1 || !strings.HasPrefix(c.bodies[0], icon) || !strings.Contains(c.bodies[0], "ISP &lt;1&gt;") || strings.Contains(c.bodies[0], "|"))) {
				t.Fatalf("%d: %+v", ms, c)
			}
		}
		tick(1, 1000, 0, "")
		tick(2, 100, 60, "")
		tick(11000, 0, 0, "")
		tick(12000, 100, 60, "")
		tick(71999, 100, 1, "")
		tick(72000, 100, 0, "🟡")
		tick(73200, 10, 0, "")
		tick(80000, 0, 0, "")
		tick(85000, 1000, 60, "")
		tick(90000, 100, 0, "")
		tick(100000, 1000, 60, "")
		tick(160000, 2500, 0, "🟢")
		tick(230000, 1000, 0, "")
		p.Expected = 0
		tick(250000, 100, 0, "")
		tick(500000, 100, 0, "")
	}
}
func TestNetworkInput(t *testing.T) {
	n := defaultNetwork()
	n.Ports[0].Device = "eth0.100"
	for i := 0; i < 8; i++ {
		v := defaultNetwork()
		switch i {
		case 0:
			v.Policy = "../policy"
		case 1:
			v.Ports[1].Device = "../bad"
		case 2:
			v.Ports[1].Name = v.Ports[0].Name
		case 3:
			v.Ports[1].Label = "name|text"
		case 4:
			v.Ports[1].Expected = -1
		case 5:
			v.Ports = nil
		case 6:
			v.Ports[1].Name = "default"
		case 7:
			v = n
		}
		raw, _ := json.Marshal(v)
		if _, ok := parseNetwork(string(raw)); ok != (i == 7) {
			t.Fatal(i)
		}
	}
}
func TestThreeProviders(t *testing.T) {
	n := network{"isp_order", []channel{{Name: "fiber", Label: "Fiber", Expected: 1000}, {Name: "lte", Label: "LTE"}, {Name: "sat", Label: "Sat"}}}
	rule := func(s string) string {
		return "-A mwan3_policy_isp_order -m comment --comment \"" + s + " 1 1\" -j MARK"
	}
	if n.parsePolicy(rule("fiber")+"\n"+rule("other")) != "" || n.parsePolicy(rule("sat")) != "sat" {
		t.Fatal("policy")
	}
	m := monitor{Mode: "auto"}
	s := Settings{Network: n, Channels: "auto", Delay: 300, ReserveDelay: 300, Alerts: "en"}
	sample := func(sec int64, member string, up [3]bool, want string) changes {
		t.Helper()
		var states [maxChannels]string
		for i, on := range up {
			states[i] = "offline"
			if on {
				states[i] = "online"
			}
		}
		x := n.resolve(member, states)
		out := m.collect(x, []port{{Speed: 1000, Device: "eth0"}, {}, {}}, 1000*sec, time.Now(), s)
		if (want == "" && len(out.bodies) != 0) || (want != "" && (len(out.bodies) != 1 || !strings.Contains(out.bodies[0], want))) {
			t.Fatalf("%d: %s %+v", sec, want, out)
		}
		return out
	}
	all := [3]bool{true, true, true}
	sample(1, "fiber", all, "")
	if sample(2, "fiber", [3]bool{true, true, false}, "").wait != 300 {
		t.Fatal("standby timer")
	}
	sample(302, "fiber", [3]bool{true, true, false}, "Sat has been offline")
	sample(305, "fiber", all, "Sat was offline")
	sample(307, "lte", [3]bool{false, true, true}, "")
	sample(400, "sat", [3]bool{false, false, true}, "")
	sample(607, "sat", [3]bool{false, false, true}, "Fiber → Sat")
	sample(700, "lte", [3]bool{false, true, true}, "Sat → LTE")
	sample(710, "fiber", all, "LTE → Fiber")
	sample(730, "offline", [3]bool{}, "")
	sample(740, "sat", [3]bool{false, false, true}, "backup link (Sat)")
	sample(770, "fiber", all, "Sat → Fiber")
}
func TestSignedTargets(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	a := asset{1024, 4096, strings.Repeat("0", 64)}
	packages := map[string]asset{corePackage: a, vpnPackage: a}
	m := release{Repo: repository, Version: version, Arch: arch, Packages: packages, Targets: targets{"apk": {"x86_64": packages}, "ipk": {arch: packages}}}
	raw, _ := json.Marshal(m)
	sig := ed25519.Sign(key, raw)
	if v, ok := authenticateFor(raw, sig, pub, "apk", "x86_64"); !ok || v.Arch != "x86_64" || v.format != "apk" {
		t.Fatal("APK")
	}
	if _, ok := authenticateFor(raw, sig, pub, "ipk", "x86_64"); ok {
		t.Fatal("mismatched format")
	}
	if _, ok := authenticateFor(raw, sig, pub, "apk", arch); ok {
		t.Fatal("mismatched architecture")
	}
	if opkgArch("arch all 1\narch mips_24kc 15\narch x86_64 5\n") != "mips_24kc" {
		t.Fatal("architecture priority")
	}
}
