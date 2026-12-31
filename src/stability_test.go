package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestStabilityOrder(t *testing.T) {
	stable, spiky, missing, unreachable := candidate(1), candidate(2), candidate(3), candidate(4)
	samples := []measured{
		{Node: spiky, Times: []int64{50, 800, 50}},
		{Node: stable, Times: []int64{151, 149, 150}},
		{Node: missing, Times: []int64{5, 0, 6}},
		{Node: unreachable, Times: []int64{10, 11, 12, 100, 0, 0}},
	}
	ranked := order(samples, nil)
	if len(ranked) != 3 || ranked[0].Grade != "high" || ranked[0].MS != 150 || ranked[1].MS != 50 || ranked[1].Grade != "low" || ranked[2].Hits != 2 || ranked[2].Grade != "low" {
		t.Fatal(ranked)
	}
	if !reflect.DeepEqual(samples[0].Times, []int64{50, 800, 50}) {
		t.Fatal("sorting rewrote graph order")
	}
	set, state := pick(ranked, func(*Node) int { return 200 })
	if state != "ok" || set.Outbounds[0].Server != stable.Server || set.Results[2].Hits != 2 {
		t.Fatal("delivery order or last round hit count")
	}
}

func TestStabilityHistory(t *testing.T) {
	a, b, c := candidate(1), candidate(2), candidate(3)
	prior := map[string][]int64{
		historyKey(a): {100, 0, 100},
		historyKey(b): {100, 800, 100},
		historyKey(c): {110, 112, 111},
	}
	a.Tag = "Renamed"
	samples := []measured{{Node: b, Times: []int64{100, 100, 100}}, {Node: c, Times: []int64{112, 110, 111}}, {Node: a, Times: []int64{95, 95, 95}}}
	extendHistory(samples, prior)
	ranked := order(samples, nil)
	if ranked[0].Node.Server != c.Server || ranked[0].Hits != 3 || ranked[0].MS != 111 || ranked[1].Grade != "medium" || ranked[2].Grade != "low" {
		t.Fatal("past misses and spikes must influence the next selection", ranked)
	}
	if samples[2].Times[1] != 0 || len(samples[2].Times) != 6 {
		t.Fatal("lost gap or mixed up nodes")
	}
	x := a
	x.UUID = "replacement"
	if historyKey(x) == historyKey(a) {
		t.Fatal("reused history for a new identity")
	}
}

func TestStabilityCutoff(t *testing.T) {
	// With the old single spread penalty, the spiky incumbent won the
	// final place by one millisecond (415 + 150 versus 546 + 20).
	spiky, steady := candidate(6), candidate(7)
	samples := []measured{
		{Node: spiky, Times: []int64{360, 415, 810}},
		{Node: steady, Times: []int64{516, 546, 576}},
	}
	for i := 1; i < scanLimit; i++ {
		samples = append(samples, measured{Node: candidate(i), Times: []int64{400, 400, 400}})
	}
	ranked := order(samples, []Node{spiky})
	if ranked[5].Cost != 586 || ranked[6].Cost != 715 {
		t.Fatal("expected double spread penalty", ranked)
	}
	for _, unavailable := range []bool{false, true} {
		checked := 0
		set, state := pick(ranked, func(n *Node) int {
			checked++
			if unavailable && n.Server == steady.Server {
				return 0
			}
			return 200
		})
		want, calls := steady, 6
		if unavailable {
			want, calls = spiky, 7
		}
		if state != "ok" || len(set.Outbounds) != scanLimit || set.Outbounds[5].Server != want.Server || checked != calls {
			t.Fatal("fill only confirmed places", unavailable, state, checked, set.Results)
		}
	}
}

func TestStabilityPriority(t *testing.T) {
	low, recovered, high := candidate(1), candidate(2), candidate(3)
	samples := []measured{
		{Node: low, Times: []int64{10, 10, 40}},
		{Node: recovered, Times: []int64{20, 0, 20, 20, 20, 20}},
		{Node: high, Times: []int64{900, 900, 900}},
	}
	// Even a very fast low cannot displace a medium with a past miss.
	ranked := order(samples, []Node{low, recovered})
	if ranked[0].Grade != "high" || ranked[1].Grade != "medium" || ranked[2].Grade != "low" {
		t.Fatal("reliability tiers", ranked)
	}
}

func TestStabilityMediumThresholdAndDelivery(t *testing.T) {
	medium, high := candidate(1), candidate(2)
	// 100 + 2*20 = 140. Exactly 20% lower than 175 still favors high.
	for _, latency := range []int64{175, 176} {
		ranked := order([]measured{
			{Node: medium, Times: []int64{100, 100, 160}},
			{Node: high, Times: []int64{latency, latency, latency}},
		}, nil)
		if (ranked[0].Grade == "high") != (latency == 175) {
			t.Fatal("admission threshold", ranked)
		}
		set, state := pick(ranked, func(*Node) int { return 200 })
		if state != "ok" || len(set.Outbounds) != 2 || set.Outbounds[0].Server != high.Server ||
			set.Results[0].MS != latency || set.Outbounds[1].Server != medium.Server || set.Results[1].MS != 100 {
			t.Fatal("delivery order and timings", set)
		}
	}
}

func TestStabilityRetention(t *testing.T) {
	old := candidate(1)
	renamed := old
	renamed.Tag = "new name"
	for _, tt := range []struct {
		ms      int64
		changed bool
		keep    bool
	}{{99, false, true}, {95, false, true}, {94, false, false}, {99, true, false}} {
		current := renamed
		if tt.changed {
			current.UUID = "new credentials"
		}
		ranked := order([]measured{
			{Node: candidate(2), Times: []int64{tt.ms, tt.ms, tt.ms}},
			{Node: current, Times: []int64{100, 100, 100}},
		}, []Node{old})
		if (ranked[0].Node.Server == old.Server) != tt.keep {
			t.Fatal("retention threshold or identity", tt, ranked)
		}
	}
}

func TestStabilityWindowAndPrivacy(t *testing.T) {
	var history map[string][]int64
	n := candidate(1)
	var set selection
	for cycle := 1; cycle <= 7; cycle++ {
		samples := []measured{{Node: n, Times: []int64{int64(cycle), 0, 100}}}
		extendHistory(samples, history)
		set, _ = pick(order(samples, set.Outbounds), func(*Node) int { return 200 })
		history = retainHistory(samples, set.Outbounds)
		set.History = history
	}
	file := t.TempDir() + "/routes"
	if !saveJSON(file, set) {
		t.Fatal("save")
	}
	nodes := publicNodes(selected(file))
	if len(nodes) != 1 || len(nodes[0].Samples) != sampleLimit || nodes[0].Samples[0] != 3 || nodes[0].Samples[1] != 0 || nodes[0].Stability != "low" || nodes[0].Hits != 2 {
		t.Fatal(nodes)
	}
	out, _ := json.Marshal(nodes)
	for _, secret := range []string{n.Server, n.UUID, n.TLS.Name, historyKey(n)} {
		if strings.Contains(string(out), secret) {
			t.Fatal("leaked internal node data")
		}
	}
	for _, bad := range [][]int64{nil, {}, {1, 2}, {-1, 1, 1}, {100000, 1, 1}, make([]int64, sampleLimit+3)} {
		history[historyKey(n)] = bad
		if p := publicNodes(set)[0]; len(p.Samples) != 0 || p.Stability != "" || p.MS != 53 {
			t.Fatal("invalid or legacy history", p)
		}
	}
}

func TestBoundedCandidateHistory(t *testing.T) {
	samples := make([]measured, historyLimit+5)
	for i := range samples {
		samples[i] = measured{Node: candidate(i), Times: []int64{100, 100, 100}}
	}
	last := samples[len(samples)-1].Node
	h := retainHistory(samples, []Node{last})
	if len(h) != historyLimit || len(h[historyKey(last)]) != probeRounds {
		t.Fatal("must keep selected servers within storage cap")
	}
}
