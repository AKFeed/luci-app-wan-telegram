package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func candidate(i int) Node {
	n := Node{Type: "vless", Flow: "xtls-rprx-vision", UUID: "private", Server: fmt.Sprintf("server-%d.invalid", i), Tag: fmt.Sprintf("Сервер %d", i), Port: 443}
	n.TLS.Name = "edge.invalid"
	n.TLS.Enabled = true
	return n
}
func TestEligible(t *testing.T) {
	a, b, c, d := candidate(1), candidate(2), candidate(3), candidate(4)
	a.TLS.Insecure = true
	b.Type = "selector"
	c.TLS.Reality = &struct{ Enabled bool }{true}
	other := d
	other.Tag = "Alias"
	if r := available([]Node{a, b, c, d, other}); len(r) != 1 || r[0].Tag != d.Tag {
		t.Fatal(r)
	}
}
func sourceID(nodes []Node, yaml []byte) string {
	id, err := sourceFingerprint(nodes, bytes.NewReader(yaml))
	if err != nil {
		panic(err)
	}
	return id
}
func TestSourceID(t *testing.T) {
	a := []Node{candidate(1)}
	source := []byte("   last_updated_unix: 5\n")
	prev := sourceID(a, source)
	if prev != sourceID(a, append(source, []byte("other: true")...)) {
		t.Fatal("unrelated change")
	}
	if prev == sourceID(a, []byte("last_updated_unix: 6")) {
		t.Fatal("refresh undetected")
	}
	a[0].UUID = "different"
	if prev == sourceID(a, source) {
		t.Fatal("credential change undetected")
	}
}
func TestOrderAndValidation(t *testing.T) {
	data := []measured{{Node: candidate(1), Times: []int64{10}}, {Node: candidate(2), Times: []int64{9, 7}}, {Node: candidate(3), Times: []int64{92, 1000, 90}}, {Node: candidate(4), Times: []int64{98, 91, 92}}}
	list := order(data, nil)
	if len(list) != 3 || list[0].Node.Tag != candidate(4).Tag || list[0].MS != 92 || list[2].MS != 8 {
		t.Fatal(list)
	}
	result, state := pick(list, func(n *Node) int {
		if n.Tag == candidate(4).Tag {
			return 0
		}
		return 200
	})
	if state != "ok" || len(result.Outbounds) != 2 || result.Outbounds[0].Tag != candidate(3).Tag || result.Results[0].Hits != 3 {
		t.Fatal(state)
	}
	for code, expected := range map[int]string{0: "unreachable", 401: "chat", 429: "limit"} {
		result, state := pick(list, func(*Node) int { return code })
		if state != expected || len(result.Outbounds) != 0 {
			t.Fatal(state)
		}
	}
}
func TestSixDistinct(t *testing.T) {
	var data []measured
	for i := 0; i < 11; i++ {
		data = append(data, measured{Node: candidate(i / 2), Times: []int64{12, 30, 11}})
	}
	result, state := pick(order(data, nil), func(*Node) int { return 200 })
	if state != "ok" || len(result.Outbounds) != 6 || len(result.Results) != 6 || result.Outbounds[5].Tag != candidate(5).Tag {
		t.Fatal(state)
	}
}
func TestPublicNames(t *testing.T) {
	for _, name := range []string{"", "vless://key@host", "some private info", "one\ntwo", "s?secret", "key:123"} {
		n := candidate(0)
		n.Tag = name
		if safeName(n, 1) != "Сервер 2" {
			t.Fatal("unsafe name")
		}
	}
}
func TestExplicitModes(t *testing.T) {
	s := Settings{Token: "123456:" + strings.Repeat("x", 32), Chat: "1", Backup: true}
	if !s.usePool() {
		t.Fatal("no VPN pool")
	}
	s.Direct = true
	if s.usePool() {
		t.Fatal("direct must not scan")
	}
	s.Direct = false
	s.Backup = false
	if s.usePool() {
		t.Fatal("Tachyon only must not scan")
	}
}
