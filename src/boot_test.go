package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleID(c string) string {
	return strings.Repeat(c, 8) + "-" + strings.Repeat(c, 4) + "-" + strings.Repeat(c, 4) + "-" + strings.Repeat(c, 4) + "-" + strings.Repeat(c, 12)
}
func TestBootTransitions(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(dir, "boot.json")
	pending := filepath.Join(dir, "pending")
	a, b, c, d := sampleID("a"), sampleID("b"), sampleID("c"), sampleID("d")
	hook := func(action, id string) {
		t.Helper()
		if !markBoot(action, id, mark, pending, dir) {
			t.Fatalf("hook %s failed", action)
		}
	}
	expect := func(kind string) {
		t.Helper()
		data, e := os.ReadFile(pending)
		if kind == "" {
			if !os.IsNotExist(e) {
				t.Fatalf("unwanted pending %s", data)
			}
			return
		}
		var n bootNotice
		if e != nil || json.Unmarshal(data, &n) != nil || n.Kind != kind {
			t.Errorf("want %s, have %s", kind, data)
		}
		os.Remove(pending)
	}
	hook("install", a)
	expect("")
	hook("arm", a)
	hook("boot", a)
	expect("")
	hook("shutdown", a)
	hook("shutdown", a)
	hook("boot", b)
	expect("clean")
	hook("boot", b)
	hook("install", b)
	expect("")
	hook("boot", c)
	expect("unexpected")
	hook("shutdown", b)
	hook("boot", d)
	expect("unexpected")
	if markBoot("boot", "", mark, pending, dir) {
		t.Fatal("empty ID")
	}
	if f, e := os.Stat(mark); e != nil || f.Mode().Perm() != 0600 {
		t.Fatal("marker permissions")
	}
	if e := os.WriteFile(mark, []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	hook("boot", a)
	expect("")
}
func TestPstoreEvidence(t *testing.T) {
	dir := t.TempDir()
	dump := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	dump("dmesg-ramoops-0", "Panic#1 Part1\nprivate old data")
	dump("console-ramoops-1", "Panic#1 Part2\nold console")
	dump("dmesg-ramoops-1", "Oops#1 Part2\nsome kernel issue\nPanic#1 Part1\n")
	dump("dmesg-ramoops-2", "Poweroff#1 Part1\n")
	x := panicIDs(dir)
	if len(x) != 1 || strings.Contains(x[0], "private") {
		t.Fatal("expected a single fingerprint")
	}
	old := bootState{ID: sampleID("a"), Panics: x}
	cur := bootState{ID: sampleID("b"), Panics: panicIDs(dir)}
	if classifyBoot(old, cur) != "unexpected" {
		t.Fatal("stale dump")
	}
	old.Clean = true
	if classifyBoot(old, cur) != "clean" {
		t.Fatal("stale dump overrides shutdown")
	}
	dump("dmesg-ramoops-0", "Panic#2 Part1\nprivate new data")
	cur.Panics = panicIDs(dir)
	if classifyBoot(old, cur) != "panic" {
		t.Fatal("new crash record")
	}
	if classifyBoot(bootState{}, cur) != "" {
		t.Fatal("first run")
	}
}
func TestBootDelivery(t *testing.T) {
	s := Settings{Enabled: false, Startup: true, Backup: true, Label: "Дача", Token: "1234567:" + strings.Repeat("x", 36), Chat: "12345"}
	id := sampleID("c")
	path := filepath.Join(t.TempDir(), "pending")
	b, _ := json.Marshal(bootNotice{ID: id, Kind: "clean"})
	if !atomic(path, b) {
		t.Fatal("pending file")
	}
	n := 0
	attempt := func(s Settings, task, text string, backupOnly bool) (int, string) {
		n++
		if task != "sendMessage" || backupOnly || !strings.Contains(text, "Штатная") || !strings.Contains(text, "LAN2") {
			t.Error(text)
		}
		if n == 1 {
			return 429, "tachyon"
		}
		if n == 2 {
			return 0, "backup"
		}
		return 200, "backup"
	}
	run := func(key, channel string) { dispatchBoot(path, s, key, channel, startMSK, 70, true, attempt) }
	run(id, "offline")
	run(sampleID("a"), "wan")
	s.Startup = false
	run(id, "wan")
	s.Startup = true
	if n != 0 {
		t.Fatal("unexpected message")
	}
	run(id, "wan2")
	run(id, "wan2")
	run(id, "wan2")
	run(id, "wan2")
	if n != 3 {
		t.Fatalf("%d sends", n)
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Error("confirmed event is still pending")
	}
}
func TestBootLayout(t *testing.T) {
	for _, c := range []struct{ kind, icon, word string }{{"clean", "🔄", "Штатная"}, {"unexpected", "⚡", "Возможна потеря питания"}, {"panic", "🔴", "Сбой ядра Linux"}} {
		t.Run(c.kind, func(t *testing.T) {
			s := alertLocale("ru").bootMessage(c.kind, "wan", startMSK.Add(2*time.Minute), 180, true)
			name := withName("Дача <1>", s, false)
			if !strings.HasPrefix(name, c.icon+" <b>Дача &lt;1&gt;</b>\n") || !strings.Contains(s, c.word) || !strings.Contains(s, "29.12 · 23:58:00 МСК") || !strings.Contains(s, "WAN") {
				t.Error(name)
			}
		})
	}
	if alertLocale("ru").bootMessage("clean", "wan", startMSK, 119, false) != "" {
		t.Error("no time sync")
	}
	s := alertLocale("ru").bootMessage("unexpected", "wan", startMSK, 120, false)
	if strings.Contains(s, "МСК") || !strings.Contains(s, "2 мин") {
		t.Error(s)
	}
	if alertLocale("ru").bootMessage("panic", "offline", startMSK, 130, true) != "" {
		t.Fatal("must wait for recovery")
	}
}
