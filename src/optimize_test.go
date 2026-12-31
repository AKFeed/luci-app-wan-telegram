package main

import (
	"encoding/json"
	"local/wan-telegram/internal/wire"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestWatchCache(t *testing.T) {
	files := scanInputs{{Size: 1}, {Size: 2}, {Size: 3}}
	r := scanReport{State: "ok", CompletedUp: 100, Inputs: &files}
	if !r.unchanged(files, 3, 10899) || r.unchanged(files, 3, 10900) || !r.unchanged(files, 0, 50000) || r.unchanged(files, 3, 99) {
		t.Fatal("interval")
	}
	for i := range files {
		changed := files
		changed[i].Ino++
		if r.unchanged(changed, 0, 200) {
			t.Fatal("replacement", i)
		}
		changed = files
		changed[i].Changed++
		if r.unchanged(changed, 3, 200) {
			t.Fatal("same-size update", i)
		}
	}
	r.State = "running"
	if r.unchanged(files, 0, 200) {
		t.Fatal("interrupted scan")
	}
	if (scanReport{State: "ok", CompletedUp: 100}).unchanged(files, 3, 200) {
		t.Fatal("legacy report")
	}
	empty := scanInputs{}
	r = scanReport{State: "ok", CompletedUp: 100, Inputs: &empty}
	if r.unchanged(empty, 0, 200) {
		t.Fatal("missing files")
	}
}

func TestValidationParity(t *testing.T) {
	token := regexp.MustCompile(`^[0-9]{5,16}:[A-Za-z0-9_-]{25,96}$`)
	chat := regexp.MustCompile(`^[1-9][0-9]{0,15}$`)
	versionRE := regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})-r(0|[1-9][0-9]{0,5})$`)
	boot := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	panicRE := regexp.MustCompile(`^Panic#[0-9]+ Part[0-9]+\r?\n`)
	good := "12345:" + strings.Repeat("_", 25)
	for _, s := range []string{"", good, "1234567890123456:" + strings.Repeat("x", 96), "1234567890123456", "1", "0", "0.0.0-r0", "999999.0.10-r123456", version, sampleID("a"), "Panic#42 Part5\r\ntext", "Panic#0 Part3\n"} {
		for i := 0; i <= len(s); i++ {
			for _, extra := range []string{"0", "1", "\r", "\n", ":", "-", " ", ".", "_", "Я", "Z", "/", "", "+"} {
				v := s[:i] + extra + s[i:]
				_, ok := parseVersion(v)
				if validPair(v, "1") != token.MatchString(v) || validPair(good, v) != chat.MatchString(v) || ok != versionRE.MatchString(v) || validBootID(v) != boot.MatchString(v) || panicHeader([]byte(v)) != panicRE.MatchString(v) {
					t.Fatal("validation mismatch", i, extra)
				}
			}
		}
	}
	if !newer("3.0.0-r1", "2.5.2-r1") {
		t.Fatal("upgrade")
	}
}

// Test subprocess simulates an old helper, a streaming helper or a crash.
func TestProbePeer(t *testing.T) {
	mode := os.Getenv("WAN_PULSE_TEST_PEER")
	if mode == "" {
		return
	}
	d := json.NewDecoder(os.Stdin)
	e := json.NewEncoder(os.Stdout)
	for i := 1; ; i++ {
		var q wire.Query
		if d.Decode(&q) != nil {
			os.Exit(0)
		}
		if mode == "crash" || !q.Stream || q.Method != "probe" || q.Token+q.Chat+q.Text != "" {
			os.Exit(2)
		}
		e.Encode(wire.Result{Code: 200 + i, Stream: mode == "stream"})
		if mode != "stream" {
			os.Exit(0)
		}
	}
}

func TestProbeWorker(t *testing.T) {
	var w probeWorker
	defer w.close()
	for _, mode := range []string{"legacy", "crash", "stream"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestProbePeer$")
		cmd.Env = append(os.Environ(), "WAN_PULSE_TEST_PEER="+mode)
		if !w.start(cmd) {
			t.Fatal("start helper")
		}
		got := w.probe(candidate(1))
		if mode == "crash" {
			if got != 0 || w.cmd != nil {
				t.Fatal("failed helper")
			}
		} else if got != 201 {
			t.Fatal(got)
		}
		if mode == "legacy" && w.cmd != nil {
			t.Fatal("legacy helper reused")
		}
		if mode == "stream" && (w.cmd != cmd || w.probe(candidate(2)) != 202) {
			t.Fatal("process not reused")
		}
	}
}
