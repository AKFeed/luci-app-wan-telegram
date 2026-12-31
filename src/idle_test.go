package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"local/wan-telegram/internal/wire"
	"strings"
	"testing"
)

func TestDeviceBatch(t *testing.T) {
	names := [maxChannels]string{"fiber", "lte", "sat"}
	data := "network.sat.device='eth1.2'\nnetwork.fiber.device='wan'\nnetwork.unknown.device='other'\nnetwork.lte.device='../bad'\n"
	got := parseDevices(data, names)
	if got != [maxChannels]string{"wan", "", "eth1.2"} {
		t.Fatal(got)
	}
	files := [3]fileStamp{{Ino: 1, Size: 32}}
	d := deviceCache{files, names, got}
	if d.matches(files, names) {
		t.Fatal("cached unresolved name")
	}
	d.Devices[1] = "lan2"
	if !d.matches(files, names) {
		t.Fatal("valid mapping missed")
	}
	for i := range files {
		other := files
		other[i].Changed++
		if d.matches(other, names) {
			t.Fatal("stale network file", i)
		}
	}
	names[0] = "isp"
	if d.matches(files, names) || (deviceCache{}).matches([3]fileStamp{}, [maxChannels]string{}) {
		t.Fatal("wrong network")
	}
}

func TestJournalDeadline(t *testing.T) {
	f := fileStamp{Ino: 1, Size: 100}
	p := port{Device: "wan", Speed: 1000}
	h := journalHint{f, 100, p.Device, p.Speed}
	if !h.valid(f, p, 99) || h.valid(f, p, 100) || h.valid(f, port{Device: "wan", Speed: 100}, 99) || h.valid(f, port{Device: "eth1", Speed: 1000}, 99) {
		t.Fatal("bad skip")
	}
	h.Next = 0
	if !h.valid(f, p, 500) {
		t.Fatal("no pending expiry")
	}
	f.Ino++
	if h.valid(f, p, 99) || h.valid(fileStamp{}, p, 99) {
		t.Fatal("external change")
	}
}
func TestPollInvalidation(t *testing.T) {
	x := defaultNetwork().resolve("wan", [maxChannels]string{"online", "online"})
	ports := []port{{Device: "wan", Speed: 1000}, {Device: "lan2", Speed: 100}}
	k := pollKey{Version: "first"}
	token := k.revision(x, ports)
	if len(token) != 32 || k.revision(x, ports) != token {
		t.Fatal("unstable revision")
	}
	for i := range k.Files {
		other := k
		other.Files[i].Changed++
		if other.revision(x, ports) == token {
			t.Fatal("stale file", i)
		}
	}
	for _, change := range []func(*pollKey, *snapshot, []port){
		func(k *pollKey, x *snapshot, p []port) { k.Scan = true },
		func(k *pollKey, x *snapshot, p []port) { k.Boot++ },
		func(k *pollKey, x *snapshot, p []port) { k.Upgrade = true },
		func(k *pollKey, x *snapshot, p []port) { x.Selected = 1 },
		func(k *pollKey, x *snapshot, p []port) { x.States[1] = "offline" },
		func(k *pollKey, x *snapshot, p []port) { p[0].Speed = 100 },
		func(k *pollKey, x *snapshot, p []port) { p[0].Device = "eth0" },
	} {
		c, y, p := k, x, append([]port(nil), ports...)
		change(&c, &y, p)
		if c.revision(y, p) == token {
			t.Fatal("stale poll")
		}
	}
}

func TestStreamLegacyID(t *testing.T) {
	nodes := []Node{candidate(1), candidate(2)}
	h := sha256.New()
	json.NewEncoder(h).Encode(nodes)
	h.Write([]byte("last_updated_unix: 5\nlast_updated_unix: 6\n"))
	yaml := "   last_updated_unix: 5\r\n" + strings.Repeat("x", 70000) + "\n" + strings.Repeat(" ", 9000) + "last_updated_unix: 6"
	if sourceID(nodes, []byte(yaml)) != fmt.Sprintf("%x", h.Sum(nil)) {
		t.Fatal("legacy digest changed")
	}
	n := candidate(1)
	if historyKey(n) != fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s\x00%s", strings.ToLower(n.Server), n.Port, strings.ToLower(n.TLS.Name), n.UUID)))) {
		t.Fatal("history incompatible")
	}
	calls := 0
	_, state := pick([]measured{{Node: n}, {Node: candidate(2)}}, func(n *Node) int { calls++; return confirmationCanceled })
	if calls != 1 || state != "changed" {
		t.Fatal("continued after bot change")
	}
}

func TestTransportConfirmation(t *testing.T) {
	var b wire.BotResult
	b.OK = true
	b.Result.Type = "private"
	b.Result.ID = 123
	if code, _ := b.Confirm("getChat", "123"); code != 200 {
		t.Fatal("valid private chat")
	}
	if code, _ := b.Confirm("getChat", "456"); code != 400 {
		t.Fatal("wrong chat")
	}
	b.Result.Type = "group"
	if code, _ := b.Confirm("getChat", "123"); code != 400 {
		t.Fatal("group")
	}
	if code, stage := b.Confirm("sendMessage", "123"); code != 0 || stage != "uncertain" {
		t.Fatal("no receipt")
	}
	b.Result.MessageID = 1
	if code, _ := b.Confirm("sendMessage", "123"); code != 200 {
		t.Fatal("valid receipt")
	}
	b.OK = false
	if code, _ := b.Confirm("sendMessage", "123"); code != 0 {
		t.Fatal("failure")
	}
}
