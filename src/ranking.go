package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
)

const sourceYAML = "/etc/tachyon/tachyon.yaml"
const scanFile = runtimeDir + "scan.json"
const scanLimit = 6
const confirmationCanceled = -1
const probeRounds = 3
const probeTimeoutMS = 3400
const sampleLimit = 5 * probeRounds
const historyLimit = 128

type nodeResult struct {
	Name string `json:"name"`
	MS   int64  `json:"ms"`
	Hits int    `json:"hits"`
}
type publicNode struct {
	nodeResult
	Samples   []int64 `json:"samples,omitempty"`
	Stability string  `json:"stability,omitempty"`
}
type selection struct {
	Outbounds   []Node
	Results     []nodeResult
	Fingerprint string
	Checked     int64
	Candidates  int
	History     map[string][]int64 `json:",omitempty"`
}
type scanReport struct {
	State       string      `json:"state"`
	Time        int64       `json:"time"`
	Candidates  int         `json:"candidates"`
	Done        int         `json:"done"`
	Retry       int64       `json:"retry,omitempty"`
	CompletedUp int64       `json:"completed_up,omitempty"`
	Source      string      `json:"source,omitempty"`
	Inputs      *scanInputs `json:"inputs,omitempty"`
}
type measured struct {
	Node  Node
	Times []int64
	quality
	retained bool
}

func available(nodes []Node) []Node {
	type endpoint struct {
		server    string
		port      int
		tls, uuid string
	}
	var result []Node
	seen := make(map[endpoint]bool)
	for _, n := range nodes {
		if !n.Compatible() {
			continue
		}
		key := endpoint{n.Server, n.Port, n.TLS.Name, n.UUID}
		if !seen[key] {
			result = append(result, n)
			seen[key] = true
		}
	}
	return result
}

// Keep exactly the legacy fingerprint while reading the YAML one line
// at a time. Only an unusually long line needs a separate allocation.
func sourceFingerprint(nodes []Node, yaml io.Reader) (string, error) {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(nodes); err != nil {
		return "", err
	}
	reader := bufio.NewReader(yaml)
	for {
		line, err := reader.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			line = bytes.Clone(line)
			for err == bufio.ErrBufferFull {
				var more []byte
				more, err = reader.ReadSlice('\n')
				line = append(line, more...)
			}
		}
		if err != nil && err != io.EOF {
			return "", err
		}
		if p := bytes.TrimSpace(line); bytes.HasPrefix(p, []byte("last_updated_unix:")) {
			h.Write(p)
			h.Write([]byte{'\n'})
		}
		if err == io.EOF {
			break
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func source() ([]Node, string) {
	nodes := available(routes(liveConfig))
	var stream io.Reader = bytes.NewReader(nil)
	if file, err := os.Open(sourceYAML); err == nil {
		defer file.Close()
		stream = file
	}
	id, err := sourceFingerprint(nodes, stream)
	if err != nil {
		return nil, ""
	}
	return nodes, id
}
func safeName(n Node, index int) string {
	tag := strings.TrimSpace(n.Tag)
	if tag == "" || len(tag) > 100 || strings.ContainsAny(tag, "@:/?=\\") || (n.UUID != "" && strings.Contains(strings.ToLower(tag), strings.ToLower(n.UUID))) || strings.IndexFunc(tag, func(r rune) bool { return !unicode.IsPrint(r) }) != -1 {
		return fmt.Sprintf("Сервер %d", index+1)
	}
	return tag
}
func selected(path string) selection {
	var set selection
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &set) != nil {
		return selection{}
	}
	return set
}
func saveJSON(path string, value any) bool {
	b, e := json.Marshal(value)
	return e == nil && atomic(path, b)
}
func scanStatus() scanReport {
	var r scanReport
	b, _ := os.ReadFile(scanFile)
	if json.Unmarshal(b, &r) != nil {
		return scanReport{}
	}
	return r
}
func scanActive() bool { return lockBusy("scan") }
func publicNodes(active selection) []publicNode {
	results := make([]publicNode, 0, min(scanLimit, len(active.Outbounds)))
	for i, n := range active.Outbounds {
		if i >= scanLimit {
			break
		}
		item := publicNode{nodeResult: nodeResult{Name: safeName(n, i)}}
		if i < len(active.Results) {
			item.MS = active.Results[i].MS
			item.Hits = active.Results[i].Hits
			if series := active.History[historyKey(n)]; validSeries(series) {
				item.Samples = series
				item.Stability = assess(series).Grade
			}
		}
		results = append(results, item)
	}
	return results
}
func publicPool(active selection, hours int64, running bool) obj {
	results := publicNodes(active)
	r := scanStatus()
	next := nextScanTime(active, r, hours, time.Now().Unix(), uptime())
	r.Source = ""
	r.Inputs = nil
	if !running && r.State == "running" {
		r.State = "interrupted"
	}
	return obj{"nodes": results, "checked": active.Checked, "candidates": active.Candidates, "scan": r, "running": running, "next": next}
}
func order(samples []measured, previous []Node) []measured {
	existing := make(map[string]bool, len(previous))
	for _, n := range previous {
		existing[historyKey(n)] = true
	}
	good := make([]measured, 0, len(samples))
	for _, s := range samples {
		s.quality = assess(s.Times)
		if s.Hits < 2 {
			continue
		}
		s.retained = existing[historyKey(s.Node)]
		good = append(good, s)
	}
	sort.SliceStable(good, func(i, j int) bool {
		a, b := good[i], good[j]
		if a.Hits != b.Hits {
			return a.Hits > b.Hits
		}
		if a.tier() != b.tier() {
			return a.tier() < b.tier()
		}
		if ac, bc := a.rankCost(), b.rankCost(); ac != bc {
			return ac < bc
		}
		if a.Grade != b.Grade {
			return a.Grade == "high"
		}
		if a.retained != b.retained {
			return a.retained
		}
		if a.MS != b.MS {
			return a.MS < b.MS
		}
		return a.Peak < b.Peak
	})
	return good
}
func pick(ranked []measured, confirm func(*Node) int) (selection, string) {
	var set selection
	confirmed := make([]measured, 0, min(scanLimit, len(ranked)))
	seen := map[string]bool{}
	for _, s := range ranked {
		k := fmt.Sprintf("%s|%d", strings.ToLower(s.Node.Server), s.Node.Port)
		if seen[k] {
			continue
		}
		code := confirm(&s.Node)
		if code == confirmationCanceled {
			return selection{}, "changed"
		}
		if code == 429 {
			return selection{}, "limit"
		}
		if code == 400 || code == 401 || code == 403 || code == 404 {
			return selection{}, "chat"
		}
		if code != 200 {
			continue
		}
		seen[k] = true
		confirmed = append(confirmed, s)
		if len(confirmed) == scanLimit {
			break
		}
	}
	if len(confirmed) == 0 {
		return set, "unreachable"
	}
	// A fast medium can earn a place, but try the most stable routes first.
	sort.SliceStable(confirmed, func(i, j int) bool {
		return confirmed[i].Grade == "high" && confirmed[j].Grade != "high"
	})
	for _, s := range confirmed {
		set.Outbounds = append(set.Outbounds, s.Node)
		set.Results = append(set.Results, nodeResult{MS: s.MS, Hits: s.Hits})
	}
	return set, "ok"
}
func (s Settings) usePool() bool { return s.valid() && !s.Direct && s.Backup }
func measure(nodes []Node, progress func(int), stop func() bool) []measured {
	results := make([]measured, len(nodes))
	for i, n := range nodes {
		results[i].Node = n
		results[i].Times = make([]int64, 0, probeRounds)
	}
	// Two concurrent TLS connections, one sample per node in each pass.
	var workers [2]probeWorker
	for i := range workers {
		defer workers[i].close()
	}
	for round := 0; round < probeRounds; round++ {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for w := range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					begin := time.Now()
					code := workers[w].probe(nodes[i])
					var ms int64 // Zero marks a missed probe in its original slot.
					if code == 200 || code == 301 || code == 302 || code == 307 || code == 308 {
						ms = max(1, time.Since(begin).Milliseconds())
					}
					results[i].Times = append(results[i].Times, ms)
					time.Sleep(90 * time.Millisecond)
				}
			}()
		}
		for i := range nodes {
			if stop() {
				close(jobs)
				wg.Wait()
				return nil
			}
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		progress(round + 1)
		if !config().usePool() {
			return nil
		}
	}
	return results
}

func runScan(force bool) {
	guard := lock("scan")
	if guard == nil {
		return
	}
	defer guard.Close()
	s := config()
	if !s.usePool() {
		return
	}
	prior := scanStatus()
	files := inputs()
	if !force && prior.unchanged(files, s.ScanHours, uptime()) {
		return
	}
	deferScan := func() {
		saveJSON(scanFile, scanReport{State: "deferred", Time: time.Now().Unix(), Retry: uptime() + 30, Inputs: &files})
	}
	stop := scanInterrupted(s.Channels)
	if stop() || lockBusy("upgrade") {
		deferScan()
		return
	}
	old := selected(routeFile)
	nodes, id := source()
	if !force && !scanDue(old, prior, id, s.ScanHours, time.Now().Unix(), uptime()) {
		if prior.State == "ok" && prior.Source == id && (prior.Inputs == nil || *prior.Inputs != files) {
			prior.Inputs = &files
			saveJSON(scanFile, prior)
		}
		return
	}
	held, ok := regionLocks("/var/lock/", selectors())
	if !ok {
		deferScan()
		return
	}
	defer releaseRegions(held)
	active := loadMonitor(s.Channels).observe(s.snapshot().links).Active
	if active != "wan" && active != "wan2" {
		deferScan()
		return
	}
	r := scanReport{State: "running", Source: id, Candidates: len(nodes), Time: time.Now().Unix()}
	finish := func(state string) {
		r.State = state
		r.Time = time.Now().Unix()
		if state == "ok" {
			r.CompletedUp = uptime()
		} else if state != "changed" {
			r.Retry = uptime() + 600
		}
		saveJSON(scanFile, r)
		if state != "ok" && state != "changed" && state != "deferred" {
			logEvent(entry{Kind: "scan-failed"})
		}
	}
	if len(nodes) == 0 {
		finish("missing")
		return
	}
	if !saveJSON(scanFile, r) {
		return
	}
	samples := measure(nodes, func(round int) { r.Done = round; saveJSON(scanFile, r) }, stop)
	if len(samples) == 0 && config().usePool() {
		deferScan()
		return
	}
	if len(samples) == 0 || !config().usePool() {
		finish("changed")
		return
	}
	extendHistory(samples, old.History)
	ranked := order(samples, old.Outbounds)
	first := true
	interrupted := false
	set, state := pick(ranked, func(n *Node) int {
		if !first {
			time.Sleep(1100 * time.Millisecond)
		}
		first = false
		if stop() {
			interrupted = true
			return confirmationCanceled
		}
		if cur := config(); !cur.usePool() || cur.Token != s.Token || cur.Chat != s.Chat {
			return confirmationCanceled
		}
		code, _ := request(n, "getChat", s.Token, s.Chat, "", 3400*time.Millisecond)
		return code
	})
	if interrupted || stop() {
		deferScan()
		return
	}
	if state != "ok" {
		finish(state)
		return
	}
	// Do not race a settings change or a new subscription during the tests.
	guardState := lock("state")
	if guardState == nil {
		finish("changed")
		return
	}
	defer guardState.Close()
	cur := config()
	if stop() || loadMonitor(cur.Channels).observe(cur.snapshot().links).Active != active {
		deferScan()
		return
	}
	files = inputs()
	_, latest := source()
	if latest != id || !cur.usePool() || cur.Token != s.Token || cur.Chat != s.Chat {
		finish("changed")
		return
	}
	set.Fingerprint = id
	set.Checked = time.Now().Unix()
	set.Candidates = len(nodes)
	set.History = retainHistory(samples, set.Outbounds)
	if len(old.Outbounds) > 0 && !sameNodes(old.Outbounds, set.Outbounds) && !saveJSON(routeFile+".previous", old) {
		finish("io")
		return
	}
	if !saveJSON(routeFile, set) {
		finish("io")
		return
	}
	files[2] = stamp(routeFile)
	r.Inputs = &files
	finish("ok")
}
func sameNodes(a, b []Node) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
func startScan() bool {
	if scanActive() {
		return false
	}
	bin, err := os.Executable()
	if err != nil {
		return false
	}
	cmd := exec.Command(bin, "scan-now")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() != nil {
		return false
	}
	cmd.Process.Release()
	return true
}
